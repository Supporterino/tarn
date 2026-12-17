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

// stderrContains reports whether err is a command failure whose stderr contains sub.
func stderrContains(err error, sub string) bool {
	var ee *command.ExitError
	return errors.As(err, &ee) && strings.Contains(string(ee.Result.Stderr), sub)
}

// isTimeout reports whether err is a command timeout.
func isTimeout(err error) bool { return errors.Is(err, command.ErrTimeout) }
