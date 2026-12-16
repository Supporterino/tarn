package sshexec

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/Supporterino/tarn/internal/command"
)

// waitFor polls cond until it holds or two seconds pass.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestReconnectDropBetweenCommands(t *testing.T) { // scenario: Server drops the connection between commands
	for _, settle := range []bool{false, true} { // false: the next Run may race the watcher
		name := "immediate"
		if settle {
			name = "after the client noticed"
		}
		t.Run(name, func(t *testing.T) {
			srv := newTestServer(t, withDropAfterFirstCommand())
			c := newClient(t, srv.options(), Deps{})
			mustRun(t, c, command.Cmd{Name: "echo", Args: []string{"one"}})
			if settle {
				waitFor(t, "the server to see the connection close", func() bool { return srv.open.Load() == 0 })
				time.Sleep(20 * time.Millisecond) // let the watcher observe it; correctness does not depend on it
			}
			res := mustRun(t, c, command.Cmd{Name: "echo", Args: []string{"two"}})
			if string(res.Stdout) != "two\n" {
				t.Errorf("second Run stdout = %q, want %q", res.Stdout, "two\n")
			}
			if got := srv.accepted.Load(); got != 2 {
				t.Errorf("server accepted %d TCP connections, want 2", got)
			}
		})
	}
}

func TestReconnectLostMidCommand(t *testing.T) { // scenario: Connection lost mid-command
	srv := newTestServer(t, withDropDuringHang())
	c := newClient(t, srv.options(), Deps{})
	res, err := c.Run(t.Context(), command.Cmd{Name: "hang"})
	if err == nil {
		t.Fatal("Run(hang) = nil error, want a connection error")
	}
	var exitErr *command.ExitError
	if errors.As(err, &exitErr) {
		t.Errorf("Run(hang) error = %v, want one that is not an *ExitError", err)
	}
	if res.ExitCode != -1 {
		t.Errorf("Run(hang) exit code = %d, want -1", res.ExitCode)
	}
	if got := srv.execCount("hang"); got != 1 {
		t.Errorf("server ran hang %d times, want 1 (a started command is never retried)", got)
	}
	got := mustRun(t, c, command.Cmd{Name: "echo", Args: []string{"back"}})
	if string(got.Stdout) != "back\n" {
		t.Errorf("Run(echo) after the loss: stdout = %q, want %q", got.Stdout, "back\n")
	}
	if n := srv.accepted.Load(); n != 2 {
		t.Errorf("server accepted %d TCP connections, want 2", n)
	}
}

func TestReconnectServerGone(t *testing.T) { // scenario: redial failure is a plain, bounded error
	srv := newTestServer(t)
	c := newClient(t, srv.options(), Deps{})
	mustRun(t, c, command.Cmd{Name: "echo"})
	_ = srv.ln.Close()
	srv.dropAll()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, err := c.Run(ctx, command.Cmd{Name: "echo"})
	if err == nil {
		t.Fatal("Run with the server gone = nil error, want one")
	}
	var exitErr *command.ExitError
	if errors.As(err, &exitErr) {
		t.Errorf("Run with the server gone error = %v, want one that is not an *ExitError", err)
	}
	if ctx.Err() != nil {
		t.Errorf("Run with the server gone did not return within 5s")
	}
}

// scenario: redial and rewrap are chosen by error identity, not message text.
func TestRetryClassification(t *testing.T) {
	refused := &ssh.OpenChannelError{Reason: ssh.Prohibited, Message: "no"}
	tests := []struct {
		name       string
		err        error
		openFailed bool
		lost       bool
	}{
		{"nil", nil, false, false},
		{"open session on dead link", fmt.Errorf("%w: %w", errOpenSession, io.EOF), true, true},
		{"open session closed conn", fmt.Errorf("%w: %w", errOpenSession, net.ErrClosed), true, true},
		{"open session refused by server", fmt.Errorf("%w: %w", errOpenSession, refused), false, false},
		{"start command lost", fmt.Errorf("%w: %w", errStartCommand, io.EOF), false, true},
		{"lost mid-command", fmt.Errorf("sshexec: connection lost during command: %w", &ssh.ExitMissingError{}), false, true},
		{"same text, no sentinel", errors.New("sshexec: open session: EOF"), false, false},
		{"unrelated", errors.New("boom"), false, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := openSessionFailed(tc.err); got != tc.openFailed {
				t.Errorf("openSessionFailed(%v) = %v, want %v", tc.err, got, tc.openFailed)
			}
			if got := connectionLost(tc.err); got != tc.lost {
				t.Errorf("connectionLost(%v) = %v, want %v", tc.err, got, tc.lost)
			}
		})
	}
}
