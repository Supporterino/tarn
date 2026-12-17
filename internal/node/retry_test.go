package node

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Supporterino/tarn/internal/command"
)

var errBusy = &command.ExitError{Result: exit(16, "umount: target is busy.")}

func isBusy(err error) bool { return stderrContains(err, "busy") }

func TestRetry(t *testing.T) { // scenario: Retry helper
	t.Run("busy twice then success", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			var at []time.Time
			err := retry(context.Background(), 10, time.Second, func() error {
				at = append(at, time.Now())
				if len(at) < 3 {
					return errBusy
				}
				return nil
			}, isBusy)
			if err != nil {
				t.Fatalf("retry() error = %v, want nil", err)
			}
			if len(at) != 3 {
				t.Fatalf("retry() made %d calls, want 3", len(at))
			}
			for i := 1; i < len(at); i++ {
				if d := at[i].Sub(at[i-1]); d < time.Second {
					t.Errorf("retry() call %d came %v after the previous one, want >= 1s", i+1, d)
				}
			}
		})
	})
	t.Run("non matching error runs once", func(t *testing.T) { // scenario: Non-matching error
		synctest.Test(t, func(t *testing.T) {
			other := &command.ExitError{Result: exit(1, "no such file")}
			calls := 0
			err := retry(context.Background(), 10, time.Second, func() error { calls++; return other }, isBusy)
			if !errors.Is(err, other) || calls != 1 {
				t.Errorf("retry() = %v after %d calls, want the unchanged error after 1", err, calls)
			}
		})
	})
	t.Run("last error after all attempts", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			calls := 0
			start := time.Now()
			err := retry(context.Background(), 4, time.Second, func() error { calls++; return errBusy }, isBusy)
			var ee *command.ExitError
			if !errors.As(err, &ee) || ee.Result.ExitCode != 16 {
				t.Errorf("retry() error = %v, want the busy *command.ExitError", err)
			}
			if calls != 4 {
				t.Errorf("retry() made %d calls, want 4", calls)
			}
			if d := time.Since(start); d != 3*time.Second {
				t.Errorf("retry() took %v, want 3s (no wait after the last attempt)", d)
			}
		})
	})
	t.Run("nil condition retries every error", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			calls := 0
			err := retry(context.Background(), 3, 0, func() error {
				calls++
				if calls < 3 {
					return errors.New("transient")
				}
				return nil
			}, nil)
			if err != nil || calls != 3 {
				t.Errorf("retry() = %v after %d calls, want nil after 3", err, calls)
			}
		})
	})
	t.Run("always runs once", func(t *testing.T) {
		calls := 0
		if err := retry(context.Background(), 0, 0, func() error { calls++; return nil }, nil); err != nil || calls != 1 {
			t.Errorf("retry(attempts=0) = %v after %d calls, want nil after 1", err, calls)
		}
	})
	t.Run("slow attempt is not padded", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			start := time.Now()
			calls := 0
			err := retry(context.Background(), 2, time.Second, func() error {
				calls++
				time.Sleep(2 * time.Second)
				if calls == 1 {
					return errBusy
				}
				return nil
			}, isBusy)
			if err != nil || time.Since(start) != 4*time.Second {
				t.Errorf("retry() = %v after %v, want nil after 4s", err, time.Since(start))
			}
		})
	})
	t.Run("cancelled during the wait", func(t *testing.T) { // scenario: Cancelled wait
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			time.AfterFunc(500*time.Millisecond, cancel)
			calls := 0
			err := retry(ctx, 10, time.Second, func() error { calls++; return errBusy }, isBusy)
			if !errors.Is(err, context.Canceled) {
				t.Errorf("retry() error = %v, want context.Canceled", err)
			}
			if calls != 1 {
				t.Errorf("retry() made %d calls, want 1", calls)
			}
		})
	})
}

func TestStderrContainsAndIsTimeout(t *testing.T) {
	if !stderrContains(errBusy, "busy") || stderrContains(errBusy, "missing") || stderrContains(errors.New("busy"), "busy") {
		t.Error("stderrContains() must match only *command.ExitError stderr")
	}
	to := &command.ExitError{TimedOut: true, Err: command.ErrTimeout}
	if !isTimeout(to) || isTimeout(errBusy) || isTimeout(nil) {
		t.Error("isTimeout() must match only command.ErrTimeout")
	}
}

func TestRetryDelay(t *testing.T) { // scenario: Plain delay retry
	t.Run("success on the third try", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			var at []time.Time
			err := retryDelay(context.Background(), 5, 2*time.Second, func() error {
				at = append(at, time.Now())
				if len(at) < 3 {
					return errors.New("transient")
				}
				return nil
			})
			if err != nil || len(at) != 3 {
				t.Fatalf("retryDelay() = %v after %d calls, want nil after 3", err, len(at))
			}
			for i := 1; i < len(at); i++ {
				if d := at[i].Sub(at[i-1]); d != 2*time.Second {
					t.Errorf("retryDelay() call %d came %v after the previous one, want 2s", i+1, d)
				}
			}
		})
	})
	t.Run("all attempts fail", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			start := time.Now()
			calls := 0
			var last error
			err := retryDelay(context.Background(), 4, 2*time.Second, func() error {
				calls++
				last = fmt.Errorf("failure %d", calls)
				return last
			})
			if !errors.Is(err, last) || calls != 4 {
				t.Errorf("retryDelay() = %v after %d calls, want the last error after 4", err, calls)
			}
			if d := time.Since(start); d != 6*time.Second {
				t.Errorf("retryDelay() took %v, want 6s", d)
			}
		})
	})
	t.Run("cancelled during the wait", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			time.AfterFunc(time.Second, cancel)
			calls := 0
			err := retryDelay(ctx, 5, 2*time.Second, func() error { calls++; return errors.New("transient") })
			if !errors.Is(err, context.Canceled) || calls != 1 {
				t.Errorf("retryDelay() = %v after %d calls, want context.Canceled after 1", err, calls)
			}
		})
	})
	t.Run("zero attempts runs once", func(t *testing.T) {
		calls := 0
		want := errors.New("boom")
		if err := retryDelay(context.Background(), 0, time.Second, func() error { calls++; return want }); !errors.Is(err, want) || calls != 1 {
			t.Errorf("retryDelay(attempts=0) = %v after %d calls, want the error after 1", err, calls)
		}
	})
}
