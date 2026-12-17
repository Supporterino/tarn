package nodetest

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Supporterino/tarn/internal/command"
)

func newHost(t *testing.T, u Usage) (*Host, string) {
	t.Helper()
	root := t.TempDir()
	return New(Options{Root: root, Usage: u}), root
}

func mkdir(t *testing.T, h *Host, p string) {
	t.Helper()
	if err := h.Mkdir(context.Background(), p, []string{"-p", "-m", "0750"}); err != nil {
		t.Fatalf("Mkdir(%q) = %v", p, err)
	}
}

func TestMountQueryUnmount(t *testing.T) {
	ctx := context.Background()
	h, root := newHost(t, Usage{})
	tgt := filepath.Join(root, "stage")
	mkdir(t, h, tgt)

	if err := h.Mount(ctx, "/dev/sdx", tgt, []string{"-t", "ext4", "-o", "noatime,ro"}); err != nil {
		t.Fatalf("Mount = %v", err)
	}
	if ok, _ := h.PathIsMounted(ctx, tgt); !ok {
		t.Errorf("PathIsMounted(%q) = false, want true", tgt)
	}
	if ok, _ := h.DeviceIsMountedAtPath(ctx, "/dev/sdx", tgt); !ok {
		t.Errorf("DeviceIsMountedAtPath(/dev/sdx) = false, want true")
	}
	if ok, _ := h.DeviceIsMountedAtPath(ctx, "/dev/other", tgt); ok {
		t.Errorf("DeviceIsMountedAtPath(/dev/other) = true, want false")
	}
	m, _ := h.Mounted(tgt)
	if m.Source != "/dev/sdx" || m.FsType != "ext4" || strings.Join(m.Options, ",") != "noatime,ro" {
		t.Errorf("Mounted(%q) = %+v", tgt, m)
	}
	if dev, err := h.GetMountPointDevice(ctx, tgt); err != nil || dev != "/dev/sdx" {
		t.Errorf("GetMountPointDevice = %q, %v", dev, err)
	}
	if err := h.Umount(ctx, tgt, nil); err != nil {
		t.Fatalf("Umount = %v", err)
	}
	if ok, _ := h.PathIsMounted(ctx, tgt); ok {
		t.Errorf("PathIsMounted after Umount = true, want false")
	}
	if got := h.Mounts(); len(got) != 0 {
		t.Errorf("Mounts() = %v, want empty", got)
	}
}

func TestMountTargetMustBeDir(t *testing.T) {
	h, root := newHost(t, Usage{})
	if err := h.Mount(context.Background(), "/dev/sdx", filepath.Join(root, "missing"), nil); err == nil {
		t.Error("Mount to a missing target = nil, want error")
	}
}

func TestBind(t *testing.T) {
	ctx := context.Background()
	h, root := newHost(t, Usage{})
	vol, stage, pub := filepath.Join(root, "vol"), filepath.Join(root, "stage"), filepath.Join(root, "pub")
	for _, p := range []string{vol, stage, pub} {
		mkdir(t, h, p)
	}

	// bind of a plain dir uses the dir as source
	if err := h.BindMount(ctx, vol, stage, nil); err != nil {
		t.Fatalf("BindMount(vol) = %v", err)
	}
	if m, _ := h.Mounted(stage); m.Source != vol || m.FsType != "none" {
		t.Errorf("bind of plain dir = %+v, want source %q fstype none", m, vol)
	}
	// bind of a staged mount inherits its source
	if err := h.BindMount(ctx, stage, pub, []string{"-o", "defaults,ro"}); err != nil {
		t.Fatalf("BindMount(stage) = %v", err)
	}
	m, _ := h.Mounted(pub)
	if m.Source != vol || strings.Join(m.Options, ",") != "defaults,ro" {
		t.Errorf("bind of staged path = %+v, want source %q options defaults,ro", m, vol)
	}
	if ok, _ := h.DeviceIsMountedAtPath(ctx, vol, pub); !ok {
		t.Error("DeviceIsMountedAtPath(vol, pub) = false, want true")
	}

	// bind to a file target works
	f := filepath.Join(root, "file")
	if err := h.Touch(ctx, f, nil); err != nil {
		t.Fatal(err)
	}
	if err := h.BindMount(ctx, vol, f, nil); err != nil {
		t.Errorf("BindMount to file = %v", err)
	}
	if err := h.BindMount(ctx, vol, filepath.Join(root, "missing"), nil); err == nil {
		t.Error("BindMount to a missing target = nil, want error")
	}
}

func TestUmountNotMountedSucceeds(t *testing.T) {
	ctx := context.Background()
	h, root := newHost(t, Usage{})
	p := filepath.Join(root, "x")
	if err := h.Umount(ctx, p, nil); err != nil {
		t.Errorf("Umount = %v", err)
	}
	if err := h.UmountWithFallback(ctx, p); err != nil {
		t.Errorf("UmountWithFallback = %v", err)
	}
}

func TestGetMountDetailsNotMounted(t *testing.T) {
	ctx := context.Background()
	h, root := newHost(t, Usage{})
	p := filepath.Join(root, "x")
	for name, err := range map[string]error{
		"GetMountDetails": func() error { _, err := h.GetMountDetails(ctx, p, nil, nil); return err }(),
		"GetMountPointDevice": func() error {
			_, err := h.GetMountPointDevice(ctx, p)
			return err
		}(),
	} {
		var ee *command.ExitError
		if !errors.As(err, &ee) || ee.Result.ExitCode != 1 {
			t.Errorf("%s(unmounted) error = %v, want *command.ExitError with exit code 1", name, err)
		}
	}
}

func TestUsage(t *testing.T) {
	ctx := context.Background()
	want := Usage{Avail: 1, Size: 3, Used: 2, InodesTotal: 30, InodesUsed: 20, InodesFree: 10}
	h, root := newHost(t, want)
	mkdir(t, h, filepath.Join(root, "m"))
	if err := h.Mount(ctx, "src", filepath.Join(root, "m"), nil); err != nil {
		t.Fatal(err)
	}
	d, err := h.GetMountDetails(ctx, filepath.Join(root, "m"), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if d.Avail != 1 || d.Size != 3 || d.Used != 2 {
		t.Errorf("GetMountDetails = %+v, want avail 1 size 3 used 2", d)
	}
	ii, err := h.GetInodeInfo(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	if ii.InodesTotal != 30 || ii.InodesUsed != 20 || ii.InodesFree != 10 {
		t.Errorf("GetInodeInfo = %+v, want 30/20/10", ii)
	}

	def := New(Options{})
	if def.o.Usage.Size == 0 || def.o.Usage.InodesTotal == 0 {
		t.Errorf("default usage = %+v, want non-zero", def.o.Usage)
	}
}

func TestRootOnlyGuardsMutations(t *testing.T) {
	ctx := context.Background()
	h, root := newHost(t, Usage{})
	outside := filepath.Join(filepath.Dir(root), "nodetest-outside-"+filepath.Base(root))

	mut := map[string]error{
		"Mkdir": h.Mkdir(ctx, outside, nil),
		"Rmdir": h.Rmdir(ctx, outside, nil),
		"Touch": h.Touch(ctx, outside, nil),
		"Rm":    h.Rm(ctx, []string{"-f", outside}),
		"Mount": h.Mount(ctx, "s", outside, nil),
		"Bind":  h.BindMount(ctx, "s", outside, nil),
	}
	for name, err := range mut {
		if err == nil {
			t.Errorf("%s outside root = nil, want error", name)
		}
	}
	if _, err := os.Stat(outside); err == nil {
		t.Errorf("%s was created outside root", outside)
	}

	if ok, err := h.PathExists("/not/a/path"); ok || err != nil {
		t.Errorf("PathExists(/not/a/path) = %v, %v, want false, nil", ok, err)
	}
	if ok, err := h.IsDir("/not/a/path"); ok || err != nil {
		t.Errorf("IsDir(/not/a/path) = %v, %v, want false, nil", ok, err)
	}
	if ok, err := h.PathIsMounted(ctx, "/not/a/path"); ok || err != nil {
		t.Errorf("PathIsMounted(/not/a/path) = %v, %v, want false, nil", ok, err)
	}
}

func TestRmdirMounted(t *testing.T) {
	ctx := context.Background()
	h, root := newHost(t, Usage{})
	p := filepath.Join(root, "m")
	mkdir(t, h, p)
	if err := h.Mount(ctx, "s", p, nil); err != nil {
		t.Fatal(err)
	}
	err := h.Rmdir(ctx, p, nil)
	if err == nil {
		t.Fatal("Rmdir(mounted) = nil, want error")
	}
	if strings.Contains(err.Error(), "busy") {
		t.Errorf("Rmdir(mounted) error %q contains busy, which the service retries", err)
	}
	if err := h.Umount(ctx, p, nil); err != nil {
		t.Fatal(err)
	}
	if err := h.Rmdir(ctx, p, nil); err != nil {
		t.Errorf("Rmdir after Umount = %v", err)
	}
}

func TestFilesAndDirs(t *testing.T) {
	ctx := context.Background()
	h, root := newHost(t, Usage{})
	f := filepath.Join(root, "a", "b", "file")
	mkdir(t, h, filepath.Dir(f))
	if err := h.Touch(ctx, f, nil); err != nil {
		t.Fatal(err)
	}
	if ok, _ := h.PathExists(f); !ok {
		t.Error("PathExists(file) = false after Touch")
	}
	if ok, _ := h.IsDir(f); ok {
		t.Error("IsDir(file) = true")
	}
	if ok, _ := h.IsDir(filepath.Dir(f)); !ok {
		t.Error("IsDir(dir) = false")
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(filepath.Dir(f), link); err != nil {
		t.Fatal(err)
	}
	if ok, _ := h.IsDir(link); ok {
		t.Error("IsDir(symlink to dir) = true, want false")
	}
	if err := h.Rm(ctx, []string{"-f", f}); err != nil {
		t.Fatal(err)
	}
	if ok, _ := h.PathExists(f); ok {
		t.Error("PathExists(file) = true after Rm")
	}
	if d, _ := h.Dirname(ctx, f); d != filepath.Dir(f) {
		t.Errorf("Dirname(%q) = %q", f, d)
	}
}

func TestDevicesAbsent(t *testing.T) {
	ctx := context.Background()
	h, _ := newHost(t, Usage{})
	if ok, _ := h.IsBlockDevice(ctx, "/dev/x"); ok {
		t.Error("IsBlockDevice = true")
	}
	if ok, _ := h.DeviceIsFormatted(ctx, "/dev/x"); ok {
		t.Error("DeviceIsFormatted = true")
	}
	if ok, _ := h.IsDeviceMapperDevice(ctx, "/dev/x"); ok {
		t.Error("IsDeviceMapperDevice = true")
	}
	if _, err := h.GetBlockDevice(ctx, "/dev/x"); err == nil {
		t.Error("GetBlockDevice = nil error")
	}
	if _, err := h.GetDeviceFilesystemInfo(ctx, "/dev/x"); err == nil {
		t.Error("GetDeviceFilesystemInfo = nil error")
	}
	if err := h.RescanDevice(ctx, "/dev/x"); err != nil {
		t.Errorf("RescanDevice = %v", err)
	}
	if err := h.ExpandFilesystem(ctx, "/dev/x", "ext4", nil); err != nil {
		t.Errorf("ExpandFilesystem = %v", err)
	}
	if s, err := h.GetDeviceMapperDeviceSlaves(ctx, "/dev/x"); s != nil || err != nil {
		t.Errorf("GetDeviceMapperDeviceSlaves = %v, %v", s, err)
	}
}

func TestIsBindMountedBlockDevice(t *testing.T) {
	ctx := context.Background()
	h, root := newHost(t, Usage{})
	p := filepath.Join(root, "dev")
	mkdir(t, h, p)
	if ok, _ := h.IsBindMountedBlockDevice(ctx, p); ok {
		t.Error("IsBindMountedBlockDevice(unmounted) = true")
	}
	if err := h.Mount(ctx, "devtmpfs", p, []string{"-t", "devtmpfs"}); err != nil {
		t.Fatal(err)
	}
	if ok, _ := h.IsBindMountedBlockDevice(ctx, p); !ok {
		t.Error("IsBindMountedBlockDevice(devtmpfs) = false")
	}
}

func TestConcurrentMountUmount(t *testing.T) {
	ctx := context.Background()
	h, root := newHost(t, Usage{})
	var wg sync.WaitGroup
	for i := range 16 {
		p := filepath.Join(root, string(rune('a'+i)))
		mkdir(t, h, p)
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 50 {
				_ = h.Mount(ctx, "src", p, nil)
				_, _ = h.PathIsMounted(ctx, p)
				_ = h.Mounts()
				_ = h.Umount(ctx, p, nil)
			}
		}()
	}
	wg.Wait()
	if got := h.Mounts(); len(got) != 0 {
		t.Errorf("Mounts() after parallel Mount/Umount = %v, want empty", got)
	}
}
