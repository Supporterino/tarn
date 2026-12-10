package oplock_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"

	"github.com/Supporterino/tarn/internal/oplock"
)

func newLocker(t *testing.T) oplock.Locker {
	t.Helper()
	l, err := oplock.New(oplock.BackendMemory)
	if err != nil {
		t.Fatalf("New(memory) error = %v", err)
	}
	return l
}

// TestMemoryDoubleRelease: releasing twice neither panics nor frees a later holder's key.
func TestMemoryDoubleRelease(t *testing.T) {
	ctx := t.Context()
	l := newLocker(t)
	release, err := l.TryLock(ctx, "a")
	if err != nil {
		t.Fatalf("TryLock(a) error = %v", err)
	}
	release()
	release()
	release2, err := l.TryLock(ctx, "a")
	if err != nil {
		t.Fatalf("TryLock(a) after double release error = %v, want nil", err)
	}
	release()
	if _, err := l.TryLock(ctx, "a"); !errors.Is(err, oplock.ErrLocked) {
		t.Errorf("TryLock(a) after stale release error = %v, want ErrLocked", err)
	}
	release2()
}

// TestMemoryTryLockSecondKeyHeld: a held key fails the whole call and nothing leaks.
func TestMemoryTryLockSecondKeyHeld(t *testing.T) {
	ctx := t.Context()
	l := newLocker(t)
	releaseB, err := l.TryLock(ctx, "b")
	if err != nil {
		t.Fatalf("TryLock(b) error = %v", err)
	}
	defer releaseB()
	if _, err := l.TryLock(ctx, "a", "b"); !errors.Is(err, oplock.ErrLocked) {
		t.Fatalf("TryLock(a, b) error = %v, want ErrLocked", err)
	}
	release, err := l.TryLock(ctx, "a")
	if err != nil {
		t.Fatalf("TryLock(a) after failed TryLock(a, b) error = %v, want nil", err)
	}
	release()
}

// TestMemoryTryLockDuplicateKeys: repeated keys are taken once.
func TestMemoryTryLockDuplicateKeys(t *testing.T) {
	l := newLocker(t)
	release, err := l.TryLock(t.Context(), "a", "a")
	if err != nil {
		t.Fatalf("TryLock(a, a) error = %v, want nil", err)
	}
	release()
}

// TestMemoryTryLockNoKeys: no keys is a no-op.
func TestMemoryTryLockNoKeys(t *testing.T) {
	l := newLocker(t)
	release, err := l.TryLock(t.Context())
	if err != nil {
		t.Fatalf("TryLock() error = %v, want nil", err)
	}
	release()
}

// TestMemoryTryLockCancelledContext: a cancelled ctx wins over a free key.
func TestMemoryTryLockCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := newLocker(t).TryLock(ctx, "a"); !errors.Is(err, context.Canceled) {
		t.Errorf("TryLock(cancelled ctx) error = %v, want context.Canceled", err)
	}
}

// TestMemoryLockWaitsUntilReleased: Lock returns only after the holder releases.
func TestMemoryLockWaitsUntilReleased(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		l := newLocker(t)
		release, err := l.TryLock(ctx, "a")
		if err != nil {
			t.Fatalf("TryLock(a) error = %v", err)
		}
		acquired := make(chan error, 1)
		go func() {
			r, err := l.Lock(ctx, "a")
			if err == nil {
				defer r()
			}
			acquired <- err
		}()
		synctest.Wait()
		select {
		case err := <-acquired:
			t.Fatalf("Lock(a) returned %v while the key was held", err)
		default:
		}
		release()
		synctest.Wait()
		select {
		case err := <-acquired:
			if err != nil {
				t.Errorf("Lock(a) after release error = %v, want nil", err)
			}
		default:
			t.Error("Lock(a) still blocked after release")
		}
	})
}

// TestMemoryLockCancellation: a cancelled waiter gets context.Canceled and the holder keeps the key.
func TestMemoryLockCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLocker(t)
		release, err := l.TryLock(t.Context(), "a")
		if err != nil {
			t.Fatalf("TryLock(a) error = %v", err)
		}
		defer release()
		ctx, cancel := context.WithCancel(t.Context())
		res := make(chan error, 1)
		go func() {
			_, err := l.Lock(ctx, "a")
			res <- err
		}()
		synctest.Wait()
		cancel()
		synctest.Wait()
		if err := <-res; !errors.Is(err, context.Canceled) {
			t.Errorf("Lock(a) error = %v, want context.Canceled", err)
		}
		if _, err := l.TryLock(t.Context(), "a"); !errors.Is(err, oplock.ErrLocked) {
			t.Errorf("TryLock(a) after cancelled waiter error = %v, want ErrLocked", err)
		}
	})
}
