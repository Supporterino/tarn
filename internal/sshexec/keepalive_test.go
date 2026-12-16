package sshexec

import (
	"testing"
	"time"

	"github.com/Supporterino/tarn/internal/command"
)

func keepaliveOptions(srv *testServer, d time.Duration) Options {
	o := srv.options()
	o.KeepaliveInterval = d
	return o
}

func TestKeepaliveSent(t *testing.T) { // scenario: Keep-alives are sent
	srv := newTestServer(t)
	c := newClient(t, keepaliveOptions(srv, 20*time.Millisecond), Deps{})
	mustRun(t, c, command.Cmd{Name: "echo"})
	waitFor(t, "3 keep-alives", func() bool { return srv.keepalives.Load() >= 3 })
	if got := srv.accepted.Load(); got != 1 {
		t.Errorf("server accepted %d TCP connections, want 1 (answered keep-alives keep it open)", got)
	}
}

func TestKeepaliveUnansweredClosesConnection(t *testing.T) { // scenario: Unanswered keep-alives close the connection
	srv := newTestServer(t, withIgnoreKeepalive())
	c := newClient(t, keepaliveOptions(srv, 20*time.Millisecond), Deps{})
	mustRun(t, c, command.Cmd{Name: "echo"})
	waitFor(t, "the client to close the connection", func() bool { return srv.open.Load() == 0 })
	if got := srv.keepalives.Load(); got < 1 {
		t.Errorf("server received %d keep-alives, want at least 1", got)
	}
	mustRun(t, c, command.Cmd{Name: "echo"})
	if got := srv.accepted.Load(); got != 2 {
		t.Errorf("server accepted %d TCP connections after the next Run, want 2", got)
	}
}

func TestKeepaliveDisabled(t *testing.T) { // scenario: Interval 0 disables keep-alives
	srv := newTestServer(t)
	c := newClient(t, keepaliveOptions(srv, 0), Deps{})
	mustRun(t, c, command.Cmd{Name: "echo"})
	time.Sleep(200 * time.Millisecond)
	if got := srv.keepalives.Load(); got != 0 {
		t.Errorf("server received %d keep-alives with interval 0, want 0", got)
	}
}

func TestKeepaliveStopsOnClose(t *testing.T) { // scenario: Close stops keep-alives
	srv := newTestServer(t)
	c := newClient(t, keepaliveOptions(srv, 10*time.Millisecond), Deps{})
	mustRun(t, c, command.Cmd{Name: "echo"})
	waitFor(t, "a keep-alive", func() bool { return srv.keepalives.Load() >= 1 })
	if err := c.Close(); err != nil {
		t.Fatalf("Close() = %v, want nil", err)
	}
	n := srv.keepalives.Load()
	time.Sleep(100 * time.Millisecond)
	if got := srv.keepalives.Load(); got != n {
		t.Errorf("keep-alives went from %d to %d after Close, want no more", n, got)
	}
}
