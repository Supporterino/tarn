//go:build integration && linux

package mounter

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Supporterino/tarn/internal/command"
	"github.com/Supporterino/tarn/internal/filesystem"
)

const (
	loopInitialSize = 512 << 20 // xfsprogs 5.19 and newer refuse filesystems under 300 MB
	loopGrownSize   = 1 << 30
)

// TestIntegrationLoopDevice formats, mounts, grows and unmounts ext4 and xfs on a loop device
// over a sparse file, with the real tools. It needs root, so it only runs with
// TARN_INTEGRATION=1 (docs/testing.md layer 4).
func TestIntegrationLoopDevice(t *testing.T) {
	if os.Getenv("TARN_INTEGRATION") != "1" {
		t.Skip("set TARN_INTEGRATION=1 to run integration tests")
	}
	if os.Geteuid() != 0 {
		t.Skip("loop device test needs root")
	}
	for _, tool := range []string{"losetup", "mkfs.ext4", "mkfs.xfs", "resize2fs", "xfs_growfs", "xfs_info", "findmnt", "df", "blkid", "mount", "umount"} {
		if _, err := exec.LookPath(tool); err != nil { // LookPath only resolves the name
			t.Skipf("%s not found in PATH", tool)
		}
	}
	for _, fsType := range []string{"ext4", "xfs"} {
		t.Run(fsType, func(t *testing.T) { testLoopDevice(t, fsType) })
	}
}

func testLoopDevice(t *testing.T, fsType string) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	local := command.Local{}

	// The blkid strategy: lsblk needs udev data, which VMs and containers often lack.
	fs := filesystem.New(filesystem.Options{Runner: local, DetectionStrategy: "blkid"})
	m := New(Options{Runner: local, Filesystem: fs})

	mnt := evalSymlinks(t, t.TempDir())
	bind := evalSymlinks(t, t.TempDir())

	file := filepath.Join(t.TempDir(), "disk.img")
	f, err := os.Create(file)
	if err != nil {
		t.Fatalf("create %s: %v", file, err)
	}
	if err := f.Truncate(loopInitialSize); err != nil {
		t.Fatalf("truncate %s: %v", file, err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close %s: %v", file, err)
	}

	res, err := local.Run(ctx, command.Cmd{Name: "losetup", Args: []string{"--find", "--show", file}})
	if err != nil {
		t.Fatalf("losetup --find --show %s: %v", file, err)
	}
	dev := strings.TrimSpace(string(res.Stdout))

	// Registered after the temp dirs, so it runs before their removal (LIFO).
	t.Cleanup(func() {
		cctx, ccancel := context.WithTimeout(context.WithoutCancel(t.Context()), time.Minute)
		defer ccancel()
		for _, target := range []string{bind, mnt} {
			if _, err := local.Run(cctx, command.Cmd{Name: "umount", Args: []string{target}}); err != nil {
				t.Logf("cleanup umount %s: %v", target, err) // usually already unmounted
			}
		}
		if _, err := local.Run(cctx, command.Cmd{Name: "losetup", Args: []string{"-d", dev}}); err != nil {
			t.Errorf("cleanup losetup -d %s: %v", dev, err)
		}
	})

	if err := fs.FormatDevice(ctx, dev, fsType, filesystem.FormatOptions(fsType, nil)); err != nil {
		t.Fatalf("FormatDevice(%q, %q): %v", dev, fsType, err)
	}
	if ok, err := fs.DeviceIsFormatted(ctx, dev); err != nil || !ok {
		t.Fatalf("DeviceIsFormatted(%q) = %v, %v, want true, nil", dev, ok, err)
	}

	if err := m.Mount(ctx, dev, mnt, []string{"-t", fsType}); err != nil {
		t.Fatalf("Mount(%q, %q): %v", dev, mnt, err)
	}
	assertMounted(ctx, t, m, mnt, true)

	if err := m.BindMount(ctx, mnt, bind, nil); err != nil {
		t.Fatalf("BindMount(%q, %q): %v", mnt, bind, err)
	}
	assertMounted(ctx, t, m, bind, true)

	columns := []string{"avail", "size", "used"}
	details, err := m.GetMountDetails(ctx, mnt, columns, nil)
	if err != nil {
		t.Fatalf("GetMountDetails(%q): %v", mnt, err)
	}
	if details.FsType != fsType {
		t.Errorf("GetMountDetails(%q).FsType = %q, want %q", mnt, details.FsType, fsType)
	}
	if details.Size <= 0 || details.Avail <= 0 {
		t.Errorf("GetMountDetails(%q) size %d, avail %d, want both > 0", mnt, details.Size, details.Avail)
	}
	sizeBefore := details.Size

	inodes, err := fs.GetInodeInfo(ctx, mnt)
	if err != nil {
		t.Fatalf("GetInodeInfo(%q): %v", mnt, err)
	}
	if inodes.MountPath != mnt || inodes.InodesTotal <= 0 {
		t.Errorf("GetInodeInfo(%q) = %+v, want MountPath %q and InodesTotal > 0", mnt, inodes, mnt)
	}

	var xfsBytesBefore int64
	if fsType == "xfs" {
		info, err := fs.GetXfsInfo(ctx, mnt)
		if err != nil {
			t.Fatalf("GetXfsInfo(%q): %v", mnt, err)
		}
		xfsBytesBefore = info.BlockSize * info.DataBlocks
	}

	if err := os.Truncate(file, loopGrownSize); err != nil {
		t.Fatalf("grow %s: %v", file, err)
	}
	if _, err := local.Run(ctx, command.Cmd{Name: "losetup", Args: []string{"-c", dev}}); err != nil {
		t.Fatalf("losetup -c %s: %v", dev, err)
	}

	// resize2fs grows ext4 through the device, xfs_growfs through the mount path.
	target := dev
	if fsType == "xfs" {
		target = mnt
	}
	if err := fs.ExpandFilesystem(ctx, target, fsType, nil); err != nil {
		t.Fatalf("ExpandFilesystem(%q, %q): %v", target, fsType, err)
	}

	details, err = m.GetMountDetails(ctx, mnt, columns, nil)
	if err != nil {
		t.Fatalf("GetMountDetails(%q) after expand: %v", mnt, err)
	}
	if details.Size <= sizeBefore {
		t.Errorf("GetMountDetails(%q).Size after expand = %d, want > %d", mnt, details.Size, sizeBefore)
	}
	if fsType == "xfs" {
		info, err := fs.GetXfsInfo(ctx, mnt)
		if err != nil {
			t.Fatalf("GetXfsInfo(%q) after expand: %v", mnt, err)
		}
		if got := info.BlockSize * info.DataBlocks; got <= xfsBytesBefore {
			t.Errorf("GetXfsInfo(%q) BlockSize*DataBlocks after expand = %d, want > %d", mnt, got, xfsBytesBefore)
		}
	}

	for _, target := range []string{bind, mnt} {
		if err := m.Umount(ctx, target, nil); err != nil {
			t.Fatalf("Umount(%q): %v", target, err)
		}
		assertMounted(ctx, t, m, target, false)
	}
}

func assertMounted(ctx context.Context, t *testing.T, m *Mounter, path string, want bool) {
	t.Helper()
	got, err := m.PathIsMounted(ctx, path)
	if err != nil {
		t.Fatalf("PathIsMounted(%q): %v", path, err)
	}
	if got != want {
		t.Errorf("PathIsMounted(%q) = %v, want %v", path, got, want)
	}
}

// evalSymlinks resolves dir so path comparisons match what findmnt and df report.
func evalSymlinks(t *testing.T, dir string) string {
	t.Helper()
	p, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatalf("EvalSymlinks(%q): %v", dir, err)
	}
	return p
}
