package sshexec

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/Supporterino/tarn/internal/command"
)

var _ command.PipeRunner = (*Client)(nil)

// RunPipeline runs p as one remote line "<From> | <To>", each stage quoted as [Client.Run]
// quotes a command. It replaces src/utils/zfs.js send_receive over ZfsSshProcessManager.
//
// The exit status is the remote shell's, which is To's: POSIX sh has no portable pipefail, as
// with upstream's /bin/sh -c. This differs from the local runner, which fails if either stage
// fails (design decision 3, ADR 0019). A pipeline that fails validation returns a plain error
// with ExitCode -1 before any connection or session is opened. Execution, timeout
// (Pipeline.Timeout), reconnect and kill handling are those of Run.
func (c *Client) RunPipeline(ctx context.Context, p command.Pipeline) (command.Result, error) {
	fail := command.Result{ExitCode: -1}
	if err := p.Validate(); err != nil {
		return fail, err
	}
	for _, stage := range []command.Cmd{p.From, p.To} {
		if err := validateCmd(stage); err != nil {
			return fail, err
		}
	}
	if err := ctx.Err(); err != nil {
		return fail, fmt.Errorf("sshexec: run %s: %w", p.From.Name, err)
	}
	line := remoteLine(c.sudoPath, p.From) + " | " + remoteLine(c.sudoPath, p.To)
	return c.runLine(ctx, p.From.Name, p.From.Stdin, p.Timeout, line)
}

// runLine sends one prepared remote line over the shared connection with the connection,
// timeout, redial and connection-lost handling of [Client.Run]. A timeout <= 0 is no bound.
func (c *Client) runLine(ctx context.Context, name string, stdin io.Reader, timeout time.Duration, line string) (command.Result, error) {
	fail := command.Result{ExitCode: -1}
	cmd := command.Cmd{Name: name, Stdin: stdin}

	l, err := c.getConn(ctx)
	if err != nil {
		return fail, err
	}
	if !c.reuse {
		defer c.closeConn(l.conn)
	}

	runCtx := ctx
	if timeout > 0 {
		var cancel context.CancelFunc
		runCtx, cancel = context.WithTimeoutCause(ctx, timeout, command.ErrTimeout)
		defer cancel()
	}
	res, err := runSession(runCtx, l.conn, cmd, line, c.killGrace, func() { c.discard(l) })
	if c.reuse && openSessionFailed(err) && ctx.Err() == nil {
		// The connection looked open but is not: redial once. No command was started, so the
		// retry cannot run anything twice. Upstream's _rexec retries without end.
		c.discard(l)
		if l, err = c.getConn(ctx); err != nil {
			return fail, err
		}
		res, err = runSession(runCtx, l.conn, cmd, line, c.killGrace, func() { c.discard(l) })
	}
	if c.reuse && err != nil && connectionLost(err) {
		c.discard(l)
		if !openSessionFailed(err) && !errors.Is(err, errStartCommand) {
			err = fmt.Errorf("sshexec: connection to %s lost while the command was running: %w", c.addr(), errors.Unwrap(err))
		}
	}
	return res, err
}
