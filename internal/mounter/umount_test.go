package mounter

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/Supporterino/tarn/internal/command"
)

func umountExp(res command.Result) command.Expectation {
	return command.Expectation{Argv: []string{"umount", "/stage"}, Result: res}
}

func TestUmount(t *testing.T) {
	ctx := context.Background()
	t.Run("not mounted is success", func(t *testing.T) { // scenario: Not mounted is success
		m, fake, _ := newRecordingMounter(t)
		fake.Expect(umountExp(exit(32, "umount: /stage: not mounted.")))
		if err := m.Umount(ctx, "/stage", nil); err != nil {
			t.Errorf("Umount() error = %v, want nil", err)
		}
	})
	t.Run("busy with exit 32 is success", func(t *testing.T) { // scenario: Busy with exit 32 is success as upstream
		m, fake, _ := newRecordingMounter(t)
		fake.Expect(umountExp(exit(32, "umount: /stage: target is busy.")))
		if err := m.Umount(ctx, "/stage", nil); err != nil {
			t.Errorf("Umount() error = %v, want nil", err)
		}
	})
	t.Run("forced argv", func(t *testing.T) { // scenario: Forced unmount argv
		m, fake, _ := newRecordingMounter(t)
		fake.Expect(command.Expectation{Argv: []string{"umount", "--force", "--lazy", "/stage"}})
		if err := m.Umount(ctx, "/stage", UmountForceArgs()); err != nil {
			t.Errorf("Umount() error = %v, want nil", err)
		}
		if diff := cmp.Diff([]string{"--force", "--lazy"}, UmountForceArgs()); diff != "" {
			t.Errorf("UmountForceArgs changed (-want +got):\n%s", diff)
		}
	})
	t.Run("force args are not shared", func(t *testing.T) { // scenario: Force args are not shared
		a := UmountForceArgs()
		a[0] = "-x"
		if diff := cmp.Diff([]string{"--force", "--lazy"}, UmountForceArgs()); diff != "" {
			t.Errorf("UmountForceArgs() after caller write (-want +got):\n%s", diff)
		}
	})
	t.Run("other failure", func(t *testing.T) { // scenario: Other failure
		m, fake, _ := newRecordingMounter(t)
		fake.Expect(umountExp(exit(1, "boom")))
		err := m.Umount(ctx, "/stage", nil)
		var ee *command.ExitError
		if !errors.As(err, &ee) || ee.Result.ExitCode != 1 {
			t.Errorf("Umount() error = %v, want *command.ExitError with exit code 1", err)
		}
	})
	t.Run("timeout is an error", func(t *testing.T) {
		m, fake, _ := newRecordingMounter(t)
		fake.Expect(command.Expectation{
			Argv: []string{"umount", "/stage"},
			Err:  &command.ExitError{TimedOut: true, Err: command.ErrTimeout},
		})
		if err := m.Umount(ctx, "/stage", nil); !errors.Is(err, command.ErrTimeout) {
			t.Errorf("Umount() error = %v, want command.ErrTimeout", err)
		}
	})
}

var busy = exit(16, "umount: /stage: target is busy.")

func TestUmountWithFallbackBusyRetry(t *testing.T) {
	t.Run("busy then success", func(t *testing.T) { // scenario: Busy then success
		synctest.Test(t, func(t *testing.T) {
			m, fake, _ := newRecordingMounter(t)
			fake.Expect(umountExp(busy), umountExp(busy), umountExp(command.Result{}))
			start := time.Now()
			if err := m.UmountWithFallback(context.Background(), "/stage"); err != nil {
				t.Fatalf("UmountWithFallback() error = %v, want nil", err)
			}
			if n := len(fake.Calls()); n != 3 {
				t.Errorf("UmountWithFallback() made %d calls, want 3", n)
			}
			if d := time.Since(start); d < 2*time.Second {
				t.Errorf("UmountWithFallback() took %v, want >= 2s", d)
			}
		})
	})
	t.Run("always busy", func(t *testing.T) { // scenario: Always busy
		synctest.Test(t, func(t *testing.T) {
			m, fake, _ := newRecordingMounter(t)
			for range 10 {
				fake.Expect(umountExp(busy))
			}
			start := time.Now()
			err := m.UmountWithFallback(context.Background(), "/stage")
			var ee *command.ExitError
			if !errors.As(err, &ee) || ee.Result.ExitCode != 16 {
				t.Errorf("UmountWithFallback() error = %v, want the busy *command.ExitError", err)
			}
			if n := len(fake.Calls()); n != 10 {
				t.Errorf("UmountWithFallback() made %d calls, want 10", n)
			}
			if d := time.Since(start); d != 9*time.Second {
				t.Errorf("UmountWithFallback() took %v, want 9s (no sleep after the last try)", d)
			}
		})
	})
	t.Run("non-busy error", func(t *testing.T) { // scenario: Non-busy error
		m, fake, _ := newRecordingMounter(t)
		fake.Expect(umountExp(exit(1, "umount: /stage: permission denied")))
		err := m.UmountWithFallback(context.Background(), "/stage")
		var ee *command.ExitError
		if !errors.As(err, &ee) || ee.Result.ExitCode != 1 {
			t.Errorf("UmountWithFallback() error = %v, want the exit 1 error", err)
		}
		if n := len(fake.Calls()); n != 1 {
			t.Errorf("UmountWithFallback() made %d calls, want 1", n)
		}
	})
	t.Run("cancelled while sleeping", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			m, fake, _ := newRecordingMounter(t)
			fake.Expect(umountExp(busy))
			ctx, cancel := context.WithCancel(context.Background())
			time.AfterFunc(500*time.Millisecond, cancel)
			if err := m.UmountWithFallback(ctx, "/stage"); !errors.Is(err, context.Canceled) {
				t.Errorf("UmountWithFallback() error = %v, want context.Canceled", err)
			}
			if n := len(fake.Calls()); n != 1 {
				t.Errorf("UmountWithFallback() made %d calls, want 1", n)
			}
		})
	})
}

func timedOutExp() command.Expectation {
	return command.Expectation{
		Argv: []string{"umount", "/stage"},
		Err:  &command.ExitError{TimedOut: true, Err: command.ErrTimeout},
	}
}

func mountpointJSON(fstype string) command.Result {
	return command.Result{Stdout: []byte(`{"filesystems":[{"source":"srv:/export","target":"/stage","fstype":"` + fstype + `","label":null,"options":"rw"}]}`)}
}

func TestUmountWithFallbackStaleNFS(t *testing.T) {
	ctx := context.Background()
	findmnt := findmntArgv("--mountpoint", "/stage")
	t.Run("stale nfs", func(t *testing.T) { // scenario: Stale NFS
		m, fake, h := newRecordingMounter(t)
		fake.Expect(timedOutExp(),
			command.Expectation{Argv: findmnt, Result: mountpointJSON("nfs4")},
			command.Expectation{Argv: []string{"umount", "--force", "--lazy", "/stage"}})
		if err := m.UmountWithFallback(ctx, "/stage"); err != nil {
			t.Fatalf("UmountWithFallback() error = %v, want nil", err)
		}
		var warns []string
		for _, r := range h.records() {
			if r.Level == slog.LevelWarn {
				warns = append(warns, r.Message)
			}
		}
		want := []string{
			"hit timeout waiting to unmount path: /stage",
			"detected stale nfs filesystem, attempting to force unmount: /stage",
		}
		if diff := cmp.Diff(want, warns); diff != "" {
			t.Errorf("UmountWithFallback() warn lines (-want +got):\n%s", diff)
		}
	})
	t.Run("stale ext4", func(t *testing.T) { // scenario: Stale ext4
		m, fake, h := newRecordingMounter(t)
		fake.Expect(timedOutExp(), command.Expectation{Argv: findmnt, Result: mountpointJSON("ext4")})
		if err := m.UmountWithFallback(ctx, "/stage"); !errors.Is(err, command.ErrTimeout) {
			t.Errorf("UmountWithFallback() error = %v, want command.ErrTimeout", err)
		}
		for _, r := range h.records() {
			if strings.Contains(r.Message, "stale nfs") {
				t.Errorf("UmountWithFallback() logged %q for ext4", r.Message)
			}
		}
	})
	t.Run("findmnt fails", func(t *testing.T) {
		m, fake, _ := newRecordingMounter(t)
		fake.Expect(timedOutExp(), command.Expectation{Argv: findmnt, Result: exit(1, "")})
		err := m.UmountWithFallback(ctx, "/stage")
		var ee *command.ExitError
		if !errors.As(err, &ee) || errors.Is(err, command.ErrTimeout) {
			t.Errorf("UmountWithFallback() error = %v, want the findmnt exit error", err)
		}
	})
}
