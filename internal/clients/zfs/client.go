package zfs

import (
	"context"
	"errors"

	"github.com/Supporterino/tarn/internal/command"
)

// Client runs zfs and zpool through a command.Runner. Ported from src/utils/zfs.js Zetabyte.
// It is safe for concurrent use.
type Client struct {
	r    command.Runner
	opts Options // defaults applied
}

// New returns a Client on r. Empty Paths fields get the defaults (/sbin/zfs, /sbin/zpool,
// /usr/bin/sudo, /usr/sbin/chroot) and a zero Timeout gets DefaultTimeout.
func New(r command.Runner, o Options) *Client {
	return &Client{r: r, opts: o.withDefaults()}
}

// command builds the command for tool (c.opts.Paths.ZFS or .Zpool): [Paths.Chroot, Chroot, tool,
// args...] when Chroot is set, with [Paths.Sudo, "-n", ...] in front when Sudo is set. Cmd.Sudo
// stays false: the client builds the prefix itself so it honours zfs.cli.paths.sudo.
// Ported from src/utils/zfs.js exec (chroot inside, sudo outside); -n per docs/compatibility.md.
func (c *Client) command(tool string, args ...string) command.Cmd {
	argv := []string{tool}
	if c.opts.Chroot != "" {
		argv = append([]string{c.opts.Paths.Chroot, c.opts.Chroot}, argv...)
	}
	if c.opts.Sudo {
		argv = append([]string{c.opts.Paths.Sudo, "-n"}, argv...)
	}
	argv = append(argv, args...)
	return command.Cmd{Name: argv[0], Args: argv[1:], Timeout: c.opts.Timeout}
}

// run executes tool with args. A failure is returned as *Error carrying the op, the Classify
// result of the stderr and the runner error; with Options.Idempotent a failure that
// IdempotentTolerates is swallowed and the result returned with a nil error.
//
//nolint:unparam // the query methods of the next tasks use the result
func (c *Client) run(ctx context.Context, op Op, tool string, args ...string) (command.Result, error) {
	res, err := c.r.Run(ctx, c.command(tool, args...))
	if err == nil {
		return res, nil
	}
	stderr := res.Stderr
	var ee *command.ExitError
	if errors.As(err, &ee) {
		stderr = ee.Result.Stderr
	}
	zerr := &Error{Op: op, Kind: Classify(string(stderr)), Err: err}
	if c.opts.Idempotent && IdempotentTolerates(op, zerr) {
		return res, nil
	}
	return res, zerr
}
