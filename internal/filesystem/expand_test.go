package filesystem

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/Supporterino/tarn/internal/command"
)

func TestExpandFilesystem(t *testing.T) { // scenario: ExpandFilesystem
	tests := []struct {
		name, device, fs string
		opts             []string
		want             []string
	}{
		{"ext4", "/dev/sdb", "ext4", nil, []string{"resize2fs", "/dev/sdb"}},
		{"ext4 options", "/dev/sdb", "EXT4", []string{"-f"}, []string{"resize2fs", "-f", "/dev/sdb"}},
		{"xfs", "/mnt/v", "xfs", nil, []string{"xfs_growfs", "/mnt/v"}},
		{"btrfs ignores options", "/mnt/v", "btrfs", []string{"-x"}, []string{"btrfs", "filesystem", "resize", "max", "/mnt/v"}},
		{"vfat", "/dev/sdb", "vfat", nil, []string{"fatresize", "-s", "max", "/dev/sdb"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := fmtRun(t, func(f *Filesystem) error {
				return f.ExpandFilesystem(context.Background(), tc.device, tc.fs, tc.opts)
			}, command.Expectation{Argv: tc.want})
			if err != nil {
				t.Errorf("ExpandFilesystem(%q, %q) error = %v, want nil", tc.device, tc.fs, err)
			}
		})
	}
	t.Run("exfat is a no-op", func(t *testing.T) {
		if err := fmtRun(t, func(f *Filesystem) error {
			return f.ExpandFilesystem(context.Background(), "/dev/sdb", "exfat", nil)
		}); err != nil {
			t.Errorf("ExpandFilesystem(exfat) error = %v, want nil", err)
		}
	})
	t.Run("unknown type", func(t *testing.T) {
		err := fmtRun(t, func(f *Filesystem) error {
			return f.ExpandFilesystem(context.Background(), "/dev/sdb", "zfs", nil)
		})
		if err == nil || err.Error() != "unsupported filesystem type for expand: zfs" {
			t.Errorf("ExpandFilesystem(zfs) error = %v, want unsupported filesystem type for expand: zfs", err)
		}
	})
}

func TestExpandFilesystemNTFS(t *testing.T) { // scenario: NTFS expansion sequence
	ctx := context.Background()
	t.Run("full sequence", func(t *testing.T) {
		err := fmtRun(t, func(f *Filesystem) error {
			return f.ExpandFilesystem(ctx, "/dev/sdb1", "ntfs", nil)
		},
			command.Expectation{Argv: []string{"ntfsresize", "-c", "/dev/sdb1"}},
			command.Expectation{Argv: []string{"ntfsresize", "-n", "/dev/sdb1"}},
			command.Expectation{Argv: []string{"ntfsresize", "-P", "-f", "/dev/sdb1"}},
			command.Expectation{Argv: []string{"ntfsfix", "-d", "/dev/sdb1"}})
		if err != nil {
			t.Errorf("ExpandFilesystem(ntfs) error = %v, want nil", err)
		}
	})
	t.Run("check fails", func(t *testing.T) {
		err := fmtRun(t, func(f *Filesystem) error {
			return f.ExpandFilesystem(ctx, "/dev/sdb1", "ntfs", nil)
		}, command.Expectation{Argv: []string{"ntfsresize", "-c", "/dev/sdb1"}, Result: command.Result{ExitCode: 1}})
		var ee *command.ExitError
		if !errors.As(err, &ee) {
			t.Errorf("ExpandFilesystem(ntfs) error = %v, want *command.ExitError", err)
		}
	})
}

func expPartition(growpart command.Expectation) []command.Expectation {
	blkid := command.Expectation{
		Argv:   []string{"blkid", "-p", "-o", "export", "/dev/sdb1"},
		Result: command.Result{Stdout: []byte("PART_ENTRY_NUMBER=1\n")},
	}
	part := `{"blockdevices":[{"name":"sdb1","path":"/dev/sdb1","pkname":"sdb","type":"part"}]}`
	disk := `{"blockdevices":[{"name":"sdb","path":"/dev/sdb","type":"disk"}]}`
	return []command.Expectation{
		bdRealpath("/dev/sdb1", "/dev/sdb1"), bdLsblk("/dev/sdb1", part),
		blkid,
		bdRealpath("/dev/sdb1", "/dev/sdb1"), bdLsblk("/dev/sdb1", part),
		bdRealpath("/dev/sdb", "/dev/sdb"), bdLsblk("/dev/sdb", disk),
		growpart,
	}
}

func TestExpandPartition(t *testing.T) { // scenario: ExpandPartition
	ctx := context.Background()
	newFS := func(t *testing.T, log *bytes.Buffer, e ...command.Expectation) *Filesystem {
		t.Helper()
		fake := command.NewFake(t, command.Ordered())
		fake.Expect(e...)
		return New(Options{Runner: fake, Logger: slog.New(slog.NewTextHandler(log, nil))})
	}
	grow := []string{"growpart", "/dev/sdb", "1"}
	t.Run("grow partition 1", func(t *testing.T) {
		var log bytes.Buffer
		f := newFS(t, &log, expPartition(command.Expectation{Argv: grow})...)
		if err := f.ExpandPartition(ctx, "/dev/sdb1"); err != nil {
			t.Errorf("ExpandPartition() error = %v, want nil", err)
		}
	})
	t.Run("nothing to grow", func(t *testing.T) {
		var log bytes.Buffer
		f := newFS(t, &log, expPartition(command.Expectation{Argv: grow, Result: command.Result{
			ExitCode: 1, Stdout: []byte("NOCHANGE: partition 1 could only be grown by 33 [fudge=2048]\n")}})...)
		if err := f.ExpandPartition(ctx, "/dev/sdb1"); err != nil {
			t.Errorf("ExpandPartition() error = %v, want nil", err)
		}
		if strings.Contains(log.String(), "level=WARN") {
			t.Errorf("ExpandPartition() logged a warning: %s", log.String())
		}
	})
	t.Run("growpart error swallowed", func(t *testing.T) {
		var log bytes.Buffer
		f := newFS(t, &log, expPartition(command.Expectation{Argv: grow, Result: command.Result{
			ExitCode: 2, Stderr: []byte("failed")}})...)
		if err := f.ExpandPartition(ctx, "/dev/sdb1"); err != nil {
			t.Errorf("ExpandPartition() error = %v, want nil", err)
		}
		if n := strings.Count(log.String(), "level=WARN"); n != 1 {
			t.Errorf("ExpandPartition() logged %d warnings, want 1: %s", n, log.String())
		}
	})
	t.Run("missing partition number skips growpart", func(t *testing.T) {
		var log bytes.Buffer
		e := expPartition(command.Expectation{Argv: grow})
		e[2].Result.Stdout = []byte("TYPE=ext4\n")
		f := newFS(t, &log, e[:len(e)-1]...)
		if err := f.ExpandPartition(ctx, "/dev/sdb1"); err != nil {
			t.Errorf("ExpandPartition() error = %v, want nil", err)
		}
	})
}
