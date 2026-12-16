package zfs

import (
	"context"
	"errors"
	"fmt"

	"github.com/Supporterino/tarn/internal/command"
)

// SendReceive copies source (a snapshot) to target as
// `zfs send <sendArgs...> <source> | zfs receive <recvArgs...> <target>`, run as one
// [command.Pipeline] (ADR 0019), never through a shell.
//
// It replaces src/utils/zfs.js send_receive, which ran /bin/sh -c '<sudo> zfs send … | <sudo>
// zfs receive …' with zfs from PATH and chroot around the shell. Here each stage gets the
// chroot and sudo prefix and uses Paths.ZFS.
//
// A runner that is not a [command.PipeRunner] fails with a wrapped [errors.ErrUnsupported] and
// nothing runs. A failure is an *Error; it is never tolerated by Options.Idempotent.
func (c *Client) SendReceive(ctx context.Context, source string, sendArgs []string, target string, recvArgs []string) error {
	pr, ok := c.r.(command.PipeRunner)
	if !ok {
		return fmt.Errorf("zfs: send | receive needs a pipeline runner: %w", errors.ErrUnsupported)
	}
	from := c.command(c.opts.Paths.ZFS, append(append([]string{"send"}, sendArgs...), source)...)
	to := c.command(c.opts.Paths.ZFS, append(append([]string{"receive"}, recvArgs...), target)...)
	res, err := pr.RunPipeline(ctx, command.Pipeline{From: from, To: to, Timeout: c.opts.Timeout})
	if err == nil {
		return nil
	}
	stderr := res.Stderr
	var ee *command.ExitError
	if errors.As(err, &ee) {
		stderr = ee.Result.Stderr
	}
	return &Error{Op: OpSendReceive, Kind: Classify(string(stderr)), Err: err}
}
