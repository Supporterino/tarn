//go:build integration && linux

package node

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/container-storage-interface/spec/lib/go/csi"

	"github.com/Supporterino/tarn/internal/command"
	"github.com/Supporterino/tarn/internal/filesystem"
	"github.com/Supporterino/tarn/internal/mounter"
)

// TestIntegrationHostpathLifecycle drives the real [Service] with the real host tools over a
// hostpath volume: stage, publish read-write and read-only, stats, unpublish, unstage. It needs
// root, so it only runs with TARN_INTEGRATION=1 (docs/testing.md layer 4).
//
// A hostpath source on a disk-backed directory makes IsBlockDevice true (upstream quirk), so
// unstage may run one lsblk and read the block device of the staging mount source, with no
// visible effect.
//
// Ported from src/driver/index.js NodeStageVolume, NodePublishVolume, NodeGetVolumeStats,
// NodeUnpublishVolume and NodeUnstageVolume.
func TestIntegrationHostpathLifecycle(t *testing.T) {
	if os.Getenv("TARN_INTEGRATION") != "1" {
		t.Skip("set TARN_INTEGRATION=1 to run integration tests")
	}
	if os.Geteuid() != 0 {
		t.Skip("hostpath lifecycle test needs root")
	}
	for _, tool := range []string{"mount", "umount", "findmnt", "df", "lsblk"} {
		if _, err := exec.LookPath(tool); err != nil { // LookPath only resolves the name
			t.Skipf("%s not found in PATH", tool)
		}
	}

	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	local := command.Local{}

	src := evalSymlinks(t, t.TempDir())
	if err := os.WriteFile(filepath.Join(src, "hello"), []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	base := evalSymlinks(t, t.TempDir())
	staging := filepath.Join(base, "staging")
	t1 := filepath.Join(base, "pods", "p1", "mount")
	t2 := filepath.Join(base, "pods", "p2", "mount")

	// Registered after the temp dirs, so it runs before their removal (LIFO).
	t.Cleanup(func() {
		cctx, ccancel := context.WithTimeout(context.WithoutCancel(t.Context()), time.Minute)
		defer ccancel()
		for _, p := range []string{t2, t1, staging} {
			// Errors are expected: the path is usually already unmounted.
			_, _ = local.Run(cctx, command.Cmd{Name: "umount", Args: []string{"--force", "--lazy", p}})
		}
	})

	svc := newIntegrationService(t)

	vc := map[string]string{"node_attach_driver": "hostpath", "path": src}
	mountCap := &csi.VolumeCapability{
		AccessType: &csi.VolumeCapability_Mount{Mount: &csi.VolumeCapability_MountVolume{}},
		AccessMode: &csi.VolumeCapability_AccessMode{Mode: csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER},
	}

	// Stage, twice (idempotent).
	stage := &csi.NodeStageVolumeRequest{VolumeId: "v1", StagingTargetPath: staging, VolumeCapability: mountCap, VolumeContext: vc}
	for range 2 {
		if _, err := svc.NodeStageVolume(ctx, stage); err != nil {
			t.Fatalf("NodeStageVolume(%q): %v", staging, err)
		}
	}
	if !findmntMounted(ctx, t, staging) {
		t.Errorf("findmnt %q: not mounted after stage", staging)
	}
	if fi, err := os.Stat(staging); err != nil || !fi.IsDir() {
		t.Errorf("Stat(%q) = %v, %v, want a directory", staging, fi, err)
	}

	// Publish read-write, twice (idempotent).
	pub1 := &csi.NodePublishVolumeRequest{VolumeId: "v1", StagingTargetPath: staging, TargetPath: t1, VolumeCapability: mountCap, VolumeContext: vc}
	for range 2 {
		if _, err := svc.NodePublishVolume(ctx, pub1); err != nil {
			t.Fatalf("NodePublishVolume(%q): %v", t1, err)
		}
	}
	if !findmntMounted(ctx, t, t1) {
		t.Errorf("findmnt %q: not mounted after publish", t1)
	}
	if opts := mountOptions(ctx, t, t1); !slices.Contains(opts, "rw") {
		t.Errorf("mount options of %q = %v, want rw", t1, opts)
	}
	if b, err := os.ReadFile(filepath.Join(t1, "hello")); err != nil || string(b) != "hello" {
		t.Errorf("ReadFile(%q) = %q, %v, want %q", filepath.Join(t1, "hello"), b, err, "hello")
	}

	// Publish read-only.
	pub2 := &csi.NodePublishVolumeRequest{VolumeId: "v1", StagingTargetPath: staging, TargetPath: t2, VolumeCapability: mountCap, VolumeContext: vc, Readonly: true}
	if _, err := svc.NodePublishVolume(ctx, pub2); err != nil {
		t.Fatalf("NodePublishVolume(%q, readonly): %v", t2, err)
	}
	if opts := mountOptions(ctx, t, t2); !slices.Contains(opts, "ro") {
		t.Errorf("mount options of %q = %v, want ro", t2, opts)
	}
	if err := os.WriteFile(filepath.Join(t2, "x"), []byte("x"), 0o600); err == nil {
		t.Errorf("WriteFile(%q) on a read-only mount succeeded, want an error", filepath.Join(t2, "x"))
	}

	// Stats. Inodes are optional, so they are not asserted.
	stats, err := svc.NodeGetVolumeStats(ctx, &csi.NodeGetVolumeStatsRequest{VolumeId: "v1", VolumePath: t1})
	if err != nil {
		t.Fatalf("NodeGetVolumeStats(%q): %v", t1, err)
	}
	var bytesTotal int64
	for _, u := range stats.GetUsage() {
		if u.GetUnit() == csi.VolumeUsage_BYTES {
			bytesTotal = u.GetTotal()
		}
	}
	if bytesTotal <= 0 {
		t.Errorf("NodeGetVolumeStats(%q) BYTES total = %d, want > 0", t1, bytesTotal)
	}

	// Unpublish both targets.
	for _, target := range []string{t1, t2} {
		if _, err := svc.NodeUnpublishVolume(ctx, &csi.NodeUnpublishVolumeRequest{VolumeId: "v1", TargetPath: target}); err != nil {
			t.Fatalf("NodeUnpublishVolume(%q): %v", target, err)
		}
		if findmntMounted(ctx, t, target) {
			t.Errorf("findmnt %q: still mounted after unpublish", target)
		}
		if _, err := os.Stat(target); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Stat(%q) after unpublish = %v, want %v", target, err, fs.ErrNotExist)
		}
	}

	// Unstage, twice (already gone).
	for range 2 {
		if _, err := svc.NodeUnstageVolume(ctx, &csi.NodeUnstageVolumeRequest{VolumeId: "v1", StagingTargetPath: staging}); err != nil {
			t.Fatalf("NodeUnstageVolume(%q): %v", staging, err)
		}
	}
	if findmntMounted(ctx, t, staging) {
		t.Errorf("findmnt %q: still mounted after unstage", staging)
	}
	if _, err := os.Stat(staging); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Stat(%q) after unstage = %v, want %v", staging, err, fs.ErrNotExist)
	}
}

// newIntegrationService builds a hostpath [Service] over the real host tools.
func newIntegrationService(t *testing.T) *Service {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug}))
	lookup := func(k string) (string, bool) {
		if k == "FILESYSTEM_TYPE_DETECTION_STRATEGY" {
			return "blkid", true // lsblk needs udev data, often missing in VMs and containers
		}
		return os.LookupEnv(k)
	}
	timeouts := command.LoadTimeouts(lookup, logger)
	fsys, err := filesystem.NewHost(logger, timeouts, lookup)
	if err != nil {
		t.Fatalf("filesystem.NewHost: %v", err)
	}
	m, err := mounter.NewHost(logger, timeouts, fsys)
	if err != nil {
		t.Fatalf("mounter.NewHost: %v", err)
	}
	svc, err := New(Options{
		Base:               newTestBase(t, "driver: local-hostpath\n", "1.5.0", nil, nil),
		Mounter:            m,
		Filesystem:         HostFilesystem(fsys),
		Attachers:          FileAttachers(),
		AssertCapabilities: func([]*csi.VolumeCapability, string) (bool, string) { return true, "" },
		Logger:             logger,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return svc
}

// findmntMounted reports whether path is a mount point; findmnt exits 1 when it is not.
func findmntMounted(ctx context.Context, t *testing.T, path string) bool {
	t.Helper()
	res, err := command.Local{}.Run(ctx, command.Cmd{Name: "findmnt", Args: []string{"--mountpoint", path}})
	if err == nil {
		return true
	}
	if res.ExitCode == 1 {
		return false
	}
	t.Fatalf("findmnt --mountpoint %q: %v", path, err)
	return false
}

// mountOptions returns the mount options of the mount at path.
func mountOptions(ctx context.Context, t *testing.T, path string) []string {
	t.Helper()
	res, err := command.Local{}.Run(ctx, command.Cmd{Name: "findmnt", Args: []string{"--mountpoint", path, "-o", "OPTIONS", "-n"}})
	if err != nil {
		t.Fatalf("findmnt --mountpoint %q -o OPTIONS -n: %v", path, err)
	}
	return strings.Split(strings.TrimSpace(string(res.Stdout)), ",")
}

func evalSymlinks(t *testing.T, dir string) string {
	t.Helper()
	p, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatalf("EvalSymlinks(%q): %v", dir, err)
	}
	return p
}
