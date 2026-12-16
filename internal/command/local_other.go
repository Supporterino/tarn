//go:build !unix

package command

import (
	"os/exec"
	"time"
)

// configureKill bounds how long Wait lingers after the process is killed. There are no
// process groups here: only the process itself is killed. The returned stop is a no-op.
func configureKill(cmd *exec.Cmd, grace time.Duration) (stop func()) {
	cmd.WaitDelay = grace
	return func() {}
}
