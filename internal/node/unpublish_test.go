package node

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc/codes"

	"github.com/Supporterino/tarn/internal/command"
)

func unpublish(s *Service, target string) (*csi.NodeUnpublishVolumeResponse, error) {
	return s.NodeUnpublishVolume(context.Background(), &csi.NodeUnpublishVolumeRequest{VolumeId: "v1", TargetPath: target})
}

func TestNodeUnpublishVolumeValidation(t *testing.T) { // scenario: Unpublish
	tests := []struct {
		name string
		req  *csi.NodeUnpublishVolumeRequest
		want string
	}{
		{"Missing volume id", &csi.NodeUnpublishVolumeRequest{TargetPath: "/t"}, "missing volume_id"},
		{"Missing target path", &csi.NodeUnpublishVolumeRequest{VolumeId: "v1"}, "missing target_path"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := newPublishService(t, newHost(t))
			_, err := s.NodeUnpublishVolume(context.Background(), tc.req)
			wantStatus(t, err, codes.InvalidArgument, tc.want)
		})
	}
}

func TestNodeUnpublishVolume(t *testing.T) {
	t.Run("Mounted directory target", func(t *testing.T) { // scenario: Unpublish
		target := t.TempDir()
		h := newHost(t)
		h.Fake.Expect(
			findmntMountpoint(target, mountJSON("x:/y", target, "nfs")),
			ex("umount", target),
			ex("rmdir", target),
		)
		if _, err := unpublish(newPublishService(t, h), target); err != nil {
			t.Errorf("NodeUnpublishVolume() error = %v, want nil", err)
		}
	})
	t.Run("Block file target", func(t *testing.T) { // scenario: Unpublish
		target := filepath.Join(t.TempDir(), "v1")
		if err := os.WriteFile(target, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		h := newHost(t)
		h.Fake.Expect(findmntMountpoint(target, notFound), ex("rm", target))
		if _, err := unpublish(newPublishService(t, h), target); err != nil {
			t.Errorf("NodeUnpublishVolume() error = %v, want nil", err)
		}
	})
	t.Run("Block file rm retried", func(t *testing.T) { // scenario: Unpublish
		synctest.Test(t, func(t *testing.T) {
			target := filepath.Join(t.TempDir(), "v1")
			if err := os.WriteFile(target, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			h := newHost(t)
			h.Fake.Expect(findmntMountpoint(target, notFound), exRes(exit(1, "rm: boom"), "rm", target), ex("rm", target))
			start := time.Now()
			if _, err := unpublish(newPublishService(t, h), target); err != nil {
				t.Errorf("NodeUnpublishVolume() error = %v, want nil", err)
			}
			if d := time.Since(start); d < time.Second {
				t.Errorf("NodeUnpublishVolume() took %v, want >= 1s for one rm retry", d)
			}
		})
	})
	t.Run("Already gone", func(t *testing.T) { // scenario: Unpublish
		target := filepath.Join(t.TempDir(), "gone")
		h := newHost(t)
		h.Fake.Expect(findmntMountpoint(target, notFound))
		if _, err := unpublish(newPublishService(t, h), target); err != nil {
			t.Errorf("NodeUnpublishVolume() error = %v, want nil", err)
		}
	})
	t.Run("Findmnt error is wrapped", func(t *testing.T) { // scenario: Unpublish
		target := t.TempDir()
		h := newHost(t)
		h.Fake.Expect(findmntMountpoint(target, exit(2, "boom")))
		_, err := unpublish(newPublishService(t, h), target)
		var ee *command.ExitError
		if !errors.As(err, &ee) || ee.Result.ExitCode != 2 {
			t.Errorf("NodeUnpublishVolume() error = %v, want the exit 2 *command.ExitError", err)
		}
		if w := h.Log.Warns(); len(w) != 0 {
			t.Errorf("warn lines = %q, want none", w)
		}
	})
}

func TestNodeUnpublishVolumeStale(t *testing.T) { // scenario: Unpublish stale mount
	t.Run("Stale target", func(t *testing.T) {
		target := t.TempDir()
		h := newHost(t)
		h.Fake.Expect(
			timedOut(append([]string{"findmnt", "--mountpoint", target}, findmntTail...)...),
			ex("umount", "--force", "--lazy", target),
			ex("rmdir", target),
		)
		if _, err := unpublish(newPublishService(t, h), target); err != nil {
			t.Errorf("NodeUnpublishVolume() error = %v, want nil", err)
		}
		want := "detected stale mount, attempting to force unmount: " + target
		if w := h.Log.Warns(); len(w) != 1 || w[0] != want {
			t.Errorf("warn lines = %q, want [%q]", w, want)
		}
	})
	t.Run("Force unmount fails", func(t *testing.T) {
		target := t.TempDir()
		h := newHost(t)
		h.Fake.Expect(
			timedOut(append([]string{"findmnt", "--mountpoint", target}, findmntTail...)...),
			exRes(exit(1, "umount: boom"), "umount", "--force", "--lazy", target),
		)
		if _, err := unpublish(newPublishService(t, h), target); err == nil {
			t.Error("NodeUnpublishVolume() error = nil, want the umount failure")
		}
	})
}

func TestNodeUnpublishVolumeRmdir(t *testing.T) { // scenario: Unpublish
	busy := func(dir string) command.Result {
		return exit(1, "rmdir: failed to remove '"+dir+"': Device or resource busy")
	}
	t.Run("rmdir busy retry", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			target := t.TempDir()
			h := newHost(t)
			h.Fake.Expect(findmntMountpoint(target, notFound), exRes(busy(target), "rmdir", target), ex("rmdir", target))
			start := time.Now()
			if _, err := unpublish(newPublishService(t, h), target); err != nil {
				t.Errorf("NodeUnpublishVolume() error = %v, want nil", err)
			}
			if d := time.Since(start); d < time.Second {
				t.Errorf("NodeUnpublishVolume() took %v, want >= 1s for one busy retry", d)
			}
		})
	})
	t.Run("rmdir not empty fails at once", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			target := t.TempDir()
			h := newHost(t)
			h.Fake.Expect(findmntMountpoint(target, notFound), exRes(exit(1, "rmdir: Directory not empty"), "rmdir", target))
			_, err := unpublish(newPublishService(t, h), target)
			var ee *command.ExitError
			if !errors.As(err, &ee) {
				t.Errorf("NodeUnpublishVolume() error = %v, want a *command.ExitError", err)
			}
		})
	})
}
