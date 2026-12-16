package command

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

const defaultKillGrace = 5 * time.Second

// Local runs programs on the machine Tarn runs on, as an argv through [exec.Cmd] and never
// through a shell. The zero value is ready to use and Local is safe for concurrent use.
//
// Ported from src/utils/mount.js, iscsi.js and controller-client-common/index.js exec
// (options.sudo, options.paths.sudo, options.timeout).
type Local struct {
	// SudoPath is the sudo binary used when Cmd.Sudo is set; empty means "sudo".
	SudoPath string
	// DefaultTimeout bounds a Cmd whose Timeout is zero; zero means no bound.
	DefaultTimeout time.Duration
	// KillGrace is the time between SIGTERM and SIGKILL of a timed out or cancelled
	// command; zero means 5 seconds.
	KillGrace time.Duration
}

var _ Runner = Local{}

// argv returns the program and arguments to execute for c, prefixed with "sudo -n" when
// c.Sudo is set. The -n makes a password prompt fail instead of hanging.
func (l Local) argv(c Cmd) []string {
	argv := make([]string, 0, len(c.Args)+3)
	if c.Sudo {
		sudo := l.SudoPath
		if sudo == "" {
			sudo = "sudo"
		}
		argv = append(argv, sudo, "-n")
	}
	argv = append(argv, c.Name)
	return append(argv, c.Args...)
}

// effectiveTimeout returns the bound for a command: cmd when positive, none (0) when
// negative and def when cmd is zero.
func effectiveTimeout(cmd, def time.Duration) time.Duration {
	switch {
	case cmd > 0:
		return cmd
	case cmd < 0:
		return 0
	default:
		return max(def, 0)
	}
}

// hasNUL reports whether any part of c cannot be passed to exec.
func hasNUL(c Cmd) bool {
	if strings.ContainsRune(c.Name, 0) || strings.ContainsRune(c.Dir, 0) {
		return true
	}
	for _, s := range [][]string{c.Args, c.Env} {
		for _, v := range s {
			if strings.ContainsRune(v, 0) {
				return true
			}
		}
	}
	return false
}

// Run runs c and waits for it to finish. Failures to start the program (including a NUL byte
// in the command) are plain errors with ExitCode -1; a non-zero exit, a timeout and a
// cancellation return an [*ExitError].
func (l Local) Run(ctx context.Context, c Cmd) (Result, error) {
	fail := Result{ExitCode: -1}
	if hasNUL(c) {
		return fail, errors.New("command: argument contains a NUL byte")
	}
	if err := ctx.Err(); err != nil {
		return fail, fmt.Errorf("command: run %s: %w", c.Name, err)
	}

	runCtx := ctx
	if d := effectiveTimeout(c.Timeout, l.DefaultTimeout); d > 0 {
		var cancel context.CancelFunc
		runCtx, cancel = context.WithTimeoutCause(ctx, d, ErrTimeout)
		defer cancel()
	}

	argv := l.argv(c)
	cmd := exec.CommandContext(runCtx, argv[0], argv[1:]...)
	if len(c.Env) > 0 {
		cmd.Env = append(os.Environ(), c.Env...)
	}
	cmd.Dir = c.Dir
	cmd.Stdin = c.Stdin
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	grace := l.KillGrace
	if grace <= 0 {
		grace = defaultKillGrace
	}
	stop := configureKill(cmd, grace)
	defer stop()

	if err := cmd.Start(); err != nil {
		return fail, fmt.Errorf("command: start %s: %w", c.Name, err)
	}
	err := cmd.Wait()
	res := Result{Stdout: stdout.Bytes(), Stderr: stderr.Bytes(), ExitCode: cmd.ProcessState.ExitCode()}
	if err == nil {
		return res, nil
	}
	// The process exited 0 but a child kept stdout or stderr open past WaitDelay: the command
	// succeeded, so a zero exit stays a nil error (output may be cut off).
	if errors.Is(err, exec.ErrWaitDelay) && cmd.ProcessState.Success() {
		return res, nil
	}
	if runCtx.Err() != nil {
		res.ExitCode = -1
		if ctx.Err() == nil && errors.Is(context.Cause(runCtx), ErrTimeout) {
			return res, &ExitError{Result: res, TimedOut: true, Err: ErrTimeout}
		}
		return res, &ExitError{Result: res, Err: ctx.Err()}
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return res, &ExitError{Result: res}
	}
	return res, fmt.Errorf("command: run %s: %w", c.Name, err)
}
