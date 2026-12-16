package command

import (
	"context"
	"io"
	"time"
)

// Cmd describes one program to run: Name with Args as separate argv elements. A Runner never
// passes them through a shell.
type Cmd struct {
	// Name is the program to run.
	Name string
	// Args are the arguments, one argv element each.
	Args []string
	// Stdin is the standard input; nil means empty input.
	Stdin io.Reader
	// Env holds "K=V" entries appended to the parent environment. Over ssh they are passed
	// through "env K=V" on the remote command line, so the values are visible in the remote
	// process list: never put secrets here.
	Env []string
	// Dir is the working directory; empty means the runner's default.
	Dir string
	// Sudo runs the program through sudo.
	Sudo bool
	// Timeout bounds the command when greater than zero, uses the runner default when zero
	// (Local.DefaultTimeout; none for ssh) and disables the bound when negative.
	Timeout time.Duration
}

// Result is the captured output of a finished program.
type Result struct {
	// Stdout and Stderr are the captured output streams.
	Stdout, Stderr []byte
	// ExitCode is the exit status; -1 means the program did not start, was killed or was
	// terminated by a signal.
	ExitCode int
}

// Runner runs a program and waits for it to finish. On a non-zero exit it returns the full
// Result and an [*ExitError]; implementations must be safe for concurrent use.
type Runner interface {
	Run(ctx context.Context, c Cmd) (Result, error)
}

// Output runs c on r and returns its standard output together with the error from Run, unchanged.
func Output(ctx context.Context, r Runner, c Cmd) ([]byte, error) {
	res, err := r.Run(ctx, c)
	return res.Stdout, err
}
