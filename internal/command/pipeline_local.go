package command

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
)

var _ PipeRunner = Local{}

// pipelineCmd builds the exec.Cmd of one pipeline stage: argv with the optional sudo prefix
// and the stage's extra environment, never a shell.
func (l Local) pipelineCmd(ctx context.Context, c Cmd) *exec.Cmd {
	argv := l.argv(c)
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	if len(c.Env) > 0 {
		cmd.Env = append(os.Environ(), c.Env...)
	}
	return cmd
}

// stageErr drops the wait error of a stage that exited 0 but left a descendant holding its
// output open past WaitDelay, as Run does.
func stageErr(cmd *exec.Cmd, err error) error {
	if errors.Is(err, exec.ErrWaitDelay) && cmd.ProcessState.Success() {
		return nil
	}
	return err
}

// RunPipeline runs p.From | p.To without a shell and waits for both stages. Result.Stdout is
// To's stdout, Result.Stderr is From's stderr followed by To's, and ExitCode is To's when
// non-zero, else From's. A failed validation or start (of either stage, the other being
// killed) is a plain error with ExitCode -1; a non-zero exit of either stage, a timeout and
// a cancellation return an [*ExitError].
//
// Replaces src/utils/zfs.js send_receive, which ran both commands through /bin/sh -c.
func (l Local) RunPipeline(ctx context.Context, p Pipeline) (Result, error) {
	fail := Result{ExitCode: -1}
	if err := p.Validate(); err != nil {
		return fail, err
	}
	if err := ctx.Err(); err != nil {
		return fail, fmt.Errorf("command: run pipeline %s | %s: %w", p.From.Name, p.To.Name, err)
	}

	runCtx := ctx
	if d := effectiveTimeout(p.Timeout, l.DefaultTimeout); d > 0 {
		var cancel context.CancelFunc
		runCtx, cancel = context.WithTimeoutCause(ctx, d, ErrTimeout)
		defer cancel()
	}
	// plCtx lets a failed start of To kill From without touching the caller's context.
	plCtx, killAll := context.WithCancel(runCtx)
	defer killAll()

	from, to := l.pipelineCmd(plCtx, p.From), l.pipelineCmd(plCtx, p.To)
	var fromErr, toOut, toErr bytes.Buffer
	from.Stdin = p.From.Stdin
	from.Stderr = &fromErr
	to.Stdout, to.Stderr = &toOut, &toErr
	grace := l.KillGrace
	if grace <= 0 {
		grace = defaultKillGrace
	}
	defer configureKill(from, grace)()
	defer configureKill(to, grace)()

	r, w, err := os.Pipe()
	if err != nil {
		return fail, fmt.Errorf("command: pipeline pipe: %w", err)
	}
	from.Stdout, to.Stdin = w, r

	if err := from.Start(); err != nil {
		_, _ = r.Close(), w.Close()
		return fail, fmt.Errorf("command: start %s: %w", p.From.Name, err)
	}
	if err := to.Start(); err != nil {
		killAll()
		_, _ = r.Close(), w.Close()
		_ = from.Wait() // reaps From; its outcome is moot
		return fail, fmt.Errorf("command: start %s: %w", p.To.Name, err)
	}
	// The children hold their own copies; ours would stop To seeing EOF and From seeing EPIPE.
	_, _ = r.Close(), w.Close()

	errFrom := stageErr(from, from.Wait())
	errTo := stageErr(to, to.Wait())

	res := Result{
		Stdout:   toOut.Bytes(),
		Stderr:   append(fromErr.Bytes(), toErr.Bytes()...),
		ExitCode: to.ProcessState.ExitCode(),
	}
	if res.ExitCode == 0 {
		res.ExitCode = from.ProcessState.ExitCode()
	}
	if errFrom == nil && errTo == nil {
		return res, nil
	}
	if runCtx.Err() != nil {
		res.ExitCode = -1
		if ctx.Err() == nil && errors.Is(context.Cause(runCtx), ErrTimeout) {
			return res, &ExitError{Result: res, TimedOut: true, Err: ErrTimeout}
		}
		return res, &ExitError{Result: res, Err: ctx.Err()}
	}
	both := errors.Join(errFrom, errTo)
	var exitErr *exec.ExitError
	if errors.As(both, &exitErr) {
		return res, &ExitError{Result: res}
	}
	return res, fmt.Errorf("command: run pipeline %s | %s: %w", p.From.Name, p.To.Name, both)
}
