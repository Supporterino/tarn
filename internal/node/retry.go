package node

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Supporterino/tarn/internal/command"
)

// retry calls fn up to attempts times (at least once) until it succeeds. After a failure that
// retryIf (when not nil) accepts, the attempt is padded to minAttempt before the next one. The
// last error, or one retryIf rejects, is returned as fn returned it.
//
// Ported from src/utils/general.js retry (minExecutionTime; the plain delay is not used here).
func retry(ctx context.Context, attempts int, minAttempt time.Duration, fn func() error, retryIf func(error) bool) error {
	for try := 1; ; try++ {
		start := time.Now()
		err := fn()
		if err == nil || try >= attempts || (retryIf != nil && !retryIf(err)) {
			return err
		}
		if d := minAttempt - time.Since(start); d > 0 {
			t := time.NewTimer(d)
			select {
			case <-t.C:
			case <-ctx.Done():
				t.Stop()
				return fmt.Errorf("retry: %w", ctx.Err())
			}
		}
	}
}

// retryDelay calls fn up to attempts times (at least once) until it succeeds, waiting delay after
// each failure except the last. The last error is returned unchanged; a cancelled ctx during a
// wait returns fmt.Errorf("retry: %w", ctx.Err()).
//
// Ported from src/utils/general.js retry (plain retriesDelay, no condition).
func retryDelay(ctx context.Context, attempts int, delay time.Duration, fn func() error) error {
	for try := 1; ; try++ {
		err := fn()
		if err == nil || try >= attempts {
			return err
		}
		if err := sleepCtx(ctx, delay); err != nil {
			return fmt.Errorf("retry: %w", err)
		}
	}
}

// sleepCtx waits d, or returns ctx.Err() when ctx ends first.
func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// stderrContains reports whether err is a command failure whose stderr contains sub.
func stderrContains(err error, sub string) bool {
	var ee *command.ExitError
	return errors.As(err, &ee) && strings.Contains(string(ee.Result.Stderr), sub)
}

// isTimeout reports whether err is a command timeout.
func isTimeout(err error) bool { return errors.Is(err, command.ErrTimeout) }
