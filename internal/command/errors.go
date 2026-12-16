package command

import (
	"errors"
	"fmt"
	"strings"
)

// ErrTimeout is the cause of an [ExitError] whose command exceeded its own timeout.
var ErrTimeout = errors.New("command: timeout")

// ErrUnexpectedCall is returned by [Fake] for a call that matches no expectation.
var ErrUnexpectedCall = errors.New("command: unexpected call")

// ExitError reports a command that did not finish successfully: a non-zero exit, a timeout or
// a kill by cancellation. The Result is returned alongside it. Callers that need the exit code
// use errors.As. Its text never contains the argv or environment, which may hold secrets.
type ExitError struct {
	// Result holds the output and exit code captured before the command ended.
	Result Result
	// TimedOut reports that the command's own timeout fired.
	TimedOut bool
	// Err is ErrTimeout, the context error, or nil for a plain non-zero exit.
	Err error
}

// Error returns the text upstream shows for the failure: the timeout wording of src/utils/zfs.js
// zfsErrorStr, the kill cause, or the [CombinedErrorMessage] of the result.
func (e *ExitError) Error() string {
	switch {
	case e.TimedOut:
		return "Process killed due to timeout."
	case e.Err != nil:
		return "process killed: " + e.Err.Error()
	default:
		return CombinedErrorMessage(e.Result)
	}
}

// Unwrap returns the cause, nil for a plain non-zero exit.
func (e *ExitError) Unwrap() error { return e.Err }

// CombinedErrorMessage returns the trimmed stderr followed by " (exit code N)", or only
// "exit code N" when stderr is blank.
func CombinedErrorMessage(r Result) string {
	msg := strings.TrimSpace(string(r.Stderr))
	if msg == "" {
		return fmt.Sprintf("exit code %d", r.ExitCode)
	}
	return fmt.Sprintf("%s (exit code %d)", msg, r.ExitCode)
}
