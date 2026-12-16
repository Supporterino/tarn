//go:build unix

package command

import (
	"errors"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"
)

// configureKill puts cmd in its own process group and makes cancellation send SIGTERM to the
// whole group, then SIGKILL after grace. The returned stop must be called after Wait.
func configureKill(cmd *exec.Cmd, grace time.Duration) (stop func()) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var (
		mu    sync.Mutex
		timer *time.Timer
		pgid  int
	)
	cmd.Cancel = func() error {
		pid := cmd.Process.Pid
		if err := syscall.Kill(-pid, syscall.SIGTERM); err != nil {
			if errors.Is(err, syscall.ESRCH) {
				return os.ErrProcessDone
			}
			return err
		}
		mu.Lock()
		defer mu.Unlock()
		pgid = pid
		timer = time.AfterFunc(grace, func() { _ = syscall.Kill(-pid, syscall.SIGKILL) })
		return nil
	}
	// Backstop: Go kills the leader and closes the pipes if Wait is still blocked.
	cmd.WaitDelay = grace
	return func() {
		mu.Lock()
		defer mu.Unlock()
		if timer != nil {
			timer.Stop()
			// The leader is gone but a group member may have ignored SIGTERM; ESRCH is fine.
			_ = syscall.Kill(-pgid, syscall.SIGKILL)
		}
	}
}
