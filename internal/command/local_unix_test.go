//go:build unix

package command

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// scenario: a zero exit with a child holding stdout open returns a nil error
func TestLocalRun_zeroExitWithChildHoldingStdout(t *testing.T) {
	start := time.Now()
	res, err := Local{KillGrace: 200 * time.Millisecond}.Run(t.Context(), Cmd{
		Name: "sh",
		// The background sleep inherits stdout, so Wait hits WaitDelay after the leader exits 0.
		Args: []string{"-c", "echo ok; sleep 3 & exit 0"},
	})
	if err != nil {
		t.Fatalf("Run(echo ok; sleep 3 &) error = %v, want nil", err)
	}
	if res.ExitCode != 0 {
		t.Errorf("Run(echo ok; sleep 3 &) ExitCode = %d, want 0", res.ExitCode)
	}
	if got := string(res.Stdout); got != "ok\n" {
		t.Errorf("Run(echo ok; sleep 3 &) Stdout = %q, want %q", got, "ok\n")
	}
	if d := time.Since(start); d > 2500*time.Millisecond {
		t.Errorf("Run(echo ok; sleep 3 &) took %v, want about KillGrace", d)
	}
}

// scenario: SIGKILL reaches group members that outlive the leader
func TestLocalRun_killsGroupMemberIgnoringTerm(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	// The child ignores TERM and has no stdout/stderr pipe, so Wait returns as soon as the
	// leader (which dies on TERM) exits.
	script := `sh -c 'trap "" TERM; echo $$ > "$1"; exec sleep 30' sh "$1" >/dev/null 2>&1 &
while [ ! -s "$1" ]; do sleep 0.05; done
exec sleep 30`
	start := time.Now()
	_, err := Local{KillGrace: time.Minute}.Run(t.Context(), Cmd{
		Name:    "sh",
		Args:    []string{"-c", script, "sh", pidFile},
		Timeout: time.Second,
	})
	var ee *ExitError
	if !errors.As(err, &ee) || !ee.TimedOut {
		t.Fatalf("Run(script) error = %v, want timed out *ExitError", err)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("Run(script) took %v, want well under KillGrace", d)
	}

	b, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("ReadFile(%s) error = %v", pidFile, err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		t.Fatalf("child pid %q: %v", b, err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for syscall.Kill(pid, 0) == nil {
		if time.Now().After(deadline) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
			t.Fatalf("child %d survived the timeout, want SIGKILLed", pid)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
