//go:build integration && linux

package node

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/container-storage-interface/spec/lib/go/csi"

	"github.com/Supporterino/tarn/internal/command"
	"github.com/Supporterino/tarn/internal/filesystem"
	"github.com/Supporterino/tarn/internal/iscsi"
	"github.com/Supporterino/tarn/internal/mounter"
)

// iscsiNoSessionsExit is the iscsiadm exit code for "no records/targets/sessions/portals found".
const iscsiNoSessionsExit = 21

// TestIntegrationISCSILoopback stages an ext4 volume from a loopback iSCSI target with the real
// [Service] and host tools, writes and reads a file, unstages it and asserts that no iSCSI
// session remains (iscsiadm -m session exits 21). scenario: iSCSI integration test;
// scenario: Loopback round trip; scenario: Skipped by default (it skips without TARN_INTEGRATION=1).
//
// It needs root, TARN_INTEGRATION=1, targetcli (with the kernel LIO modules), iscsid, udev
// (/dev/disk/by-path) and the mount and ext4 tools, and it skips when one is missing or when the
// host already has an iSCSI session. The target is removed in cleanup.
//
// Ported from src/driver/index.js NodeStageVolume and NodeUnstageVolume (iSCSI paths).
func TestIntegrationISCSILoopback(t *testing.T) {
	if os.Getenv("TARN_INTEGRATION") != "1" {
		t.Skip("set TARN_INTEGRATION=1 to run integration tests")
	}
	if os.Geteuid() != 0 {
		t.Skip("iSCSI loopback test needs root")
	}
	for _, tool := range []string{"targetcli", "iscsiadm", "mount", "umount", "findmnt", "lsblk", "blkid", "mkfs.ext4", "resize2fs", "realpath"} {
		if _, err := exec.LookPath(tool); err != nil { // LookPath only resolves the name
			t.Skipf("%s not found in PATH", tool)
		}
	}
	if _, err := os.Stat("/run/udev"); err != nil {
		t.Skipf("/run/udev: %v; the attacher waits for the /dev/disk/by-path link", err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	local := command.Local{}

	// A session left from elsewhere would make the final assertion meaningless.
	res, err := local.Run(ctx, command.Cmd{Name: "iscsiadm", Args: []string{"-m", "session"}})
	if err == nil {
		t.Skipf("host already has iSCSI sessions:\n%s", res.Stdout)
	}
	if res.ExitCode != iscsiNoSessionsExit {
		t.Fatalf("iscsiadm -m session: %v (exit %d), want exit %d", err, res.ExitCode, iscsiNoSessionsExit)
	}

	const portal = "127.0.0.1:3260"
	pid := os.Getpid()
	iqn := fmt.Sprintf("iqn.2026-12.io.tarn:it-%d", pid)
	backstore := fmt.Sprintf("tarn-it-%d", pid)
	image := filepath.Join(t.TempDir(), "lun0.img")
	staging := filepath.Join(evalSymlinks(t, t.TempDir()), "staging")

	// Registered before the target exists, so a half-built target is removed too (LIFO: this runs
	// before the temp dirs go). Errors are only logged: most steps are no-ops after a clean unstage.
	t.Cleanup(func() {
		cctx, ccancel := context.WithTimeout(context.WithoutCancel(t.Context()), time.Minute)
		defer ccancel()
		for _, c := range []command.Cmd{
			{Name: "umount", Args: []string{"--force", "--lazy", staging}},
			{Name: "iscsiadm", Args: []string{"-m", "node", "-T", iqn, "-u"}},
			{Name: "iscsiadm", Args: []string{"-m", "node", "-T", iqn, "-o", "delete"}},
			{Name: "targetcli", Args: []string{"/iscsi", "delete", iqn}},
			{Name: "targetcli", Args: []string{"/backstores/fileio", "delete", backstore}},
		} {
			if r, err := local.Run(cctx, c); err != nil {
				t.Logf("cleanup %s %v: %v (exit %d)", c.Name, c.Args, err, r.ExitCode)
			}
		}
	})

	for _, args := range [][]string{
		{"/backstores/fileio", "create", "name=" + backstore, "file_or_dev=" + image, "size=64M"},
		{"/iscsi", "create", iqn},
		{"/iscsi/" + iqn + "/tpg1/luns", "create", "/backstores/fileio/" + backstore},
		{"/iscsi/" + iqn + "/tpg1", "set", "attribute", "generate_node_acls=1", "cache_dynamic_acls=1", "demo_mode_write_protect=0", "authentication=0"},
	} {
		if r, err := local.Run(ctx, command.Cmd{Name: "targetcli", Args: args}); err != nil {
			t.Fatalf("targetcli %v: %v (exit %d)\n%s%s", args, err, r.ExitCode, r.Stdout, r.Stderr)
		}
	}

	svc := newISCSIIntegrationService(t)
	mountCap := &csi.VolumeCapability{
		AccessType: &csi.VolumeCapability_Mount{Mount: &csi.VolumeCapability_MountVolume{FsType: "ext4"}},
		AccessMode: &csi.VolumeCapability_AccessMode{Mode: csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER},
	}
	vc := map[string]string{"node_attach_driver": "iscsi", "portal": portal, "iqn": iqn, "lun": "0"}

	if _, err := svc.NodeStageVolume(ctx, &csi.NodeStageVolumeRequest{
		VolumeId: "it-iscsi", StagingTargetPath: staging, VolumeCapability: mountCap, VolumeContext: vc,
	}); err != nil {
		t.Fatalf("NodeStageVolume(%q): %v", staging, err)
	}
	if !findmntMounted(ctx, t, staging) {
		t.Fatalf("findmnt %q: not mounted after stage", staging)
	}

	file := filepath.Join(staging, "hello")
	if err := os.WriteFile(file, []byte("hello iscsi"), 0o600); err != nil {
		t.Fatalf("WriteFile(%q): %v", file, err)
	}
	if b, err := os.ReadFile(file); err != nil || string(b) != "hello iscsi" {
		t.Errorf("ReadFile(%q) = %q, %v, want %q", file, b, err, "hello iscsi")
	}

	if _, err := svc.NodeUnstageVolume(ctx, &csi.NodeUnstageVolumeRequest{VolumeId: "it-iscsi", StagingTargetPath: staging}); err != nil {
		t.Fatalf("NodeUnstageVolume(%q): %v", staging, err)
	}
	if findmntMounted(ctx, t, staging) {
		t.Errorf("findmnt %q: still mounted after unstage", staging)
	}
	if _, err := os.Stat(staging); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Stat(%q) after unstage = %v, want %v", staging, err, fs.ErrNotExist)
	}

	res, err = local.Run(ctx, command.Cmd{Name: "iscsiadm", Args: []string{"-m", "session"}})
	if res.ExitCode != iscsiNoSessionsExit {
		t.Errorf("iscsiadm -m session after unstage = exit %d (%v), want %d; unstage did not log out:\n%s",
			res.ExitCode, err, iscsiNoSessionsExit, res.Stdout)
	}
}

// newISCSIIntegrationService builds an iSCSI [Service] over the real host tools.
func newISCSIIntegrationService(t *testing.T) *Service {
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
	o := ISCSIOptions{
		Client:     iscsi.New(iscsi.Options{Runner: command.Local{}, Timeout: timeouts.ISCSI, Logger: logger}),
		Filesystem: HostFilesystem(fsys),
		Mounter:    m,
		Logger:     logger,
	}
	att, err := NewISCSIAttacher(o)
	if err != nil {
		t.Fatalf("NewISCSIAttacher: %v", err)
	}
	det, err := NewISCSIDetacher(o)
	if err != nil {
		t.Fatalf("NewISCSIDetacher: %v", err)
	}
	svc, err := New(Options{
		Base:               newTestBase(t, "driver: zfs-generic-iscsi\n", "1.5.0", nil, nil),
		Mounter:            m,
		Filesystem:         HostFilesystem(fsys),
		Attachers:          append(FileAttachers(), att),
		Detachers:          map[string]BlockDetacher{"iscsi": det},
		AssertCapabilities: func([]*csi.VolumeCapability, string) (bool, string) { return true, "" },
		Logger:             logger,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return svc
}
