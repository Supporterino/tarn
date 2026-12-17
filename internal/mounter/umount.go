package mounter

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Supporterino/tarn/internal/command"
)

// UmountForceArgs are the extra umount options of a forced unmount. It is the only package-level
// slice of the package: never write to it, always append into a fresh slice.
//
// Ported from src/driver/index.js umount_force_extra_args.
var UmountForceArgs = []string{"--force", "--lazy"}

// umountExitNotMounted is the util-linux exit code upstream treats as success.
const umountExitNotMounted = 32

// umountAttempts and umountMinAttempt are the arguments of upstream's GeneralUtils.retry call.
const (
	umountAttempts   = 10
	umountMinAttempt = time.Second
)

// Umount runs "umount <opts…> <target>". Exit code 32 (not mounted, and also busy, as upstream
// checks only the code) counts as success; a timeout and every other failure is an error.
//
// Ported from src/utils/mount.js umount.
func (m *Mounter) Umount(ctx context.Context, target string, opts []string) error {
	args := append(append([]string(nil), opts...), target)
	_, err := m.run(ctx, m.o.Paths.Umount, args, target)
	if code, ok := exitCode(err); ok && code == umountExitNotMounted {
		return nil
	}
	return err
}

// UmountWithFallback unmounts target, retrying up to ten times, at least one second apart, while
// umount's stderr says "busy". When the final error is a timeout it inspects the mount and force
// unmounts a stale nfs or nfs4 filesystem; any other filesystem returns the timeout error.
//
// Ported from src/driver/index.js NodeUnstageVolume/NodeUnpublishVolume (GeneralUtils.retry with minExecutionTime 1000).
func (m *Mounter) UmountWithFallback(ctx context.Context, target string) error {
	err := m.umountRetry(ctx, target)
	if err == nil || !errors.Is(err, command.ErrTimeout) {
		return err
	}
	m.logger.Warn("hit timeout waiting to unmount path: " + target)
	d, derr := m.GetMountDetails(ctx, target, nil, nil)
	if derr != nil {
		return derr
	}
	if d.FsType != "nfs" && d.FsType != "nfs4" {
		return err
	}
	m.logger.Warn("detected stale nfs filesystem, attempting to force unmount: " + target)
	return m.Umount(ctx, target, UmountForceArgs)
}

// umountRetry is the busy-retry loop of UmountWithFallback.
func (m *Mounter) umountRetry(ctx context.Context, target string) error {
	for try := 1; ; try++ {
		start := time.Now()
		err := m.Umount(ctx, target, nil)
		if err == nil || try >= umountAttempts || !stderrContains(err, "busy") {
			return err
		}
		if d := umountMinAttempt - time.Since(start); d > 0 {
			t := time.NewTimer(d)
			select {
			case <-t.C:
			case <-ctx.Done():
				t.Stop()
				return fmt.Errorf("mounter: unmount %s: %w", target, ctx.Err())
			}
		}
	}
}

// stderrContains reports whether err is a command failure whose stderr contains s.
func stderrContains(err error, s string) bool {
	var ee *command.ExitError
	return errors.As(err, &ee) && strings.Contains(string(ee.Result.Stderr), s)
}
