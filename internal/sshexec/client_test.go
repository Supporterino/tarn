package sshexec

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"

	"github.com/Supporterino/tarn/internal/command"
)

// newClient builds a Client for o and closes it on cleanup. Call it after newTestServer so the
// client closes before the server.
func newClient(t *testing.T, o Options, deps Deps) *Client {
	t.Helper()
	c, err := New(o, deps)
	if err != nil {
		t.Fatalf("New(%v) = %v", o, err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func envMap(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
}

func mustRun(t *testing.T, c *Client, cmd command.Cmd) command.Result {
	t.Helper()
	res, err := c.Run(t.Context(), cmd)
	if err != nil {
		t.Fatalf("Run(%+v) = %v", cmd, err)
	}
	return res
}

func TestNewValidation(t *testing.T) { // scenario: Missing host; Both host key settings
	k := newTestKeys(t)
	dir := t.TempDir()
	tests := []struct {
		name string
		o    Options
		want []string
	}{
		{"missing host", Options{Port: 22}, []string{"sshConnection.host"}},
		{"both host key settings", Options{Host: "h", HostKey: k.authorizedLine, KnownHostsFile: "x"},
			[]string{"sshConnection.hostKey", "sshConnection.knownHostsFile"}},
		{"bad hostKey", Options{Host: "h", HostKey: "nope"}, []string{"sshConnection.hostKey"}},
		{"unreadable knownHostsFile", Options{Host: "h", KnownHostsFile: filepath.Join(dir, "missing")},
			[]string{"sshConnection.knownHostsFile"}},
		{"unparsable privateKey", Options{Host: "h", PrivateKey: "KEYDATA-garbage"}, []string{"sshConnection.privateKey"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c, err := New(tc.o, Deps{})
			if err == nil {
				_ = c.Close()
				t.Fatalf("New(%v) = nil error, want one naming %v", tc.o, tc.want)
			}
			for _, w := range tc.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("New(%v) error = %q, want it to contain %q", tc.o, err, w)
				}
			}
		})
	}
}

func TestNewDoesNotDial(t *testing.T) { // scenario: No dial at construction
	srv := newTestServer(t)
	c := newClient(t, srv.options(), Deps{})
	if n := srv.accepted.Load(); n != 0 {
		t.Errorf("server accepted %d connections after New(%v), want 0", n, c.opts)
	}
}

func TestAuthPassword(t *testing.T) { // scenario: Password auth
	srv := newTestServer(t, withPassword("root", "s3cret!"))
	c := newClient(t, srv.options(), Deps{})
	res := mustRun(t, c, command.Cmd{Name: "echo", Args: []string{"hi"}})
	if string(res.Stdout) != "hi\n" {
		t.Errorf("Run(echo hi) stdout = %q, want %q", res.Stdout, "hi\n")
	}
}

func TestAuthKey(t *testing.T) { // scenario: Key auth
	k := newTestKeys(t)
	srv := newTestServer(t, withAuthorizedKey(k.pub))
	o := srv.options()
	o.Password, o.PrivateKey = "", k.plainPEM
	c := newClient(t, o, Deps{})
	if res := mustRun(t, c, command.Cmd{Name: "echo", Args: []string{"hi"}}); string(res.Stdout) != "hi\n" {
		t.Errorf("Run(echo hi) stdout = %q, want %q", res.Stdout, "hi\n")
	}
}

func TestAuthEncryptedKeyPassphrase(t *testing.T) { // scenario: Encrypted key with passphrase
	k := newTestKeys(t)
	srv := newTestServer(t, withAuthorizedKey(k.pub))
	o := srv.options()
	o.Password, o.PrivateKey, o.Passphrase = "", k.encryptedPEM, "pp"
	c := newClient(t, o, Deps{})
	if res := mustRun(t, c, command.Cmd{Name: "echo", Args: []string{"hi"}}); string(res.Stdout) != "hi\n" {
		t.Errorf("Run(echo hi) stdout = %q, want %q", res.Stdout, "hi\n")
	}
}

func TestAuthWrongPassword(t *testing.T) { // scenario: Wrong password
	srv := newTestServer(t)
	o := srv.options()
	o.Password = "wrong-pass-123"
	c := newClient(t, o, Deps{})
	_, err := c.Run(t.Context(), command.Cmd{Name: "echo"})
	if err == nil {
		t.Fatal("Run with a wrong password = nil error")
	}
	var ee *command.ExitError
	if errors.As(err, &ee) {
		t.Errorf("Run error %v is a *command.ExitError, want a plain error", err)
	}
	if strings.Contains(err.Error(), "wrong-pass-123") {
		t.Errorf("Run error %q contains the password", err)
	}
	if n := srv.execs.Load(); n != 0 {
		t.Errorf("server ran %d commands after failed auth, want 0", n)
	}
}

func TestHostKeyPolicy(t *testing.T) {
	hostSigner := newSigner(t)
	other := newTestKeys(t)
	pinned := string(ssh.MarshalAuthorizedKey(hostSigner.PublicKey()))

	t.Run("default accepts any", func(t *testing.T) { // scenario: Default accepts any key
		srv := newTestServer(t)
		c := newClient(t, srv.options(), Deps{})
		mustRun(t, c, command.Cmd{Name: "echo"})
	})
	t.Run("pinned key matches", func(t *testing.T) { // scenario: Pinned key matches
		srv := newTestServer(t, withHostKey(hostSigner))
		o := srv.options()
		o.HostKey = pinned
		mustRun(t, newClient(t, o, Deps{}), command.Cmd{Name: "echo"})
	})
	t.Run("pinned key mismatch", func(t *testing.T) { // scenario: Pinned key mismatch
		srv := newTestServer(t)
		o := srv.options()
		o.HostKey = other.authorizedLine
		c := newClient(t, o, Deps{})
		_, err := c.Run(t.Context(), command.Cmd{Name: "echo"})
		if err == nil || !strings.Contains(err.Error(), "host key") {
			t.Errorf("Run with a wrong pinned key = %v, want an error containing %q", err, "host key")
		}
		if n := srv.execs.Load(); n != 0 {
			t.Errorf("server ran %d commands after host key rejection, want 0", n)
		}
	})
	t.Run("known_hosts", func(t *testing.T) { // scenario: known_hosts
		srv := newTestServer(t)
		addr := knownhosts.Normalize(net.JoinHostPort(srv.Host(), strconv.Itoa(srv.Port())))
		write := func(pub ssh.PublicKey) string {
			p := filepath.Join(t.TempDir(), "known_hosts")
			if err := os.WriteFile(p, []byte(knownhosts.Line([]string{addr}, pub)+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			return p
		}
		o := srv.options()
		o.KnownHostsFile = write(srv.hostPub)
		mustRun(t, newClient(t, o, Deps{}), command.Cmd{Name: "echo"})

		o.KnownHostsFile = write(other.pub)
		_, err := newClient(t, o, Deps{}).Run(t.Context(), command.Cmd{Name: "echo"})
		if err == nil || !strings.Contains(err.Error(), "host key") {
			t.Errorf("Run with a known_hosts file listing another key = %v, want an error containing %q", err, "host key")
		}
	})
}

func TestConcurrentFirstRunsShareOneConnection(t *testing.T) { // scenario: One connection for many commands
	srv := newTestServer(t)
	c := newClient(t, srv.options(), Deps{})
	const n = 10
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for range n {
		wg.Go(func() {
			res, err := c.Run(t.Context(), command.Cmd{Name: "echo", Args: []string{"hi"}})
			if err == nil && string(res.Stdout) != "hi\n" {
				err = fmt.Errorf("stdout = %q", res.Stdout)
			}
			errs <- err
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("concurrent Run: %v", err)
		}
	}
	if got := srv.accepted.Load(); got != 1 {
		t.Errorf("server accepted %d TCP connections, want 1", got)
	}
	if got := srv.execs.Load(); got != n {
		t.Errorf("server saw %d exec sessions, want %d", got, n)
	}
}

func TestReuseConnection(t *testing.T) { // scenario: Reuse disabled; Other values keep reuse
	tests := []struct {
		name string
		env  map[string]string
		want int32
	}{
		{"0 disables reuse", map[string]string{"SSH_REUSE_CONNECTION": "0"}, 3},
		{"1 reuses", map[string]string{"SSH_REUSE_CONNECTION": "1"}, 1},
		{"false reuses", map[string]string{"SSH_REUSE_CONNECTION": "false"}, 1},
		{"unset reuses", nil, 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := newTestServer(t)
			c := newClient(t, srv.options(), Deps{LookupEnv: envMap(tc.env)})
			for range 3 {
				mustRun(t, c, command.Cmd{Name: "echo"})
			}
			if got := srv.accepted.Load(); got != tc.want {
				t.Errorf("server accepted %d TCP connections for 3 runs, want %d", got, tc.want)
			}
			if tc.want == 3 {
				deadline := time.Now().Add(2 * time.Second)
				for srv.open.Load() != 0 && time.Now().Before(deadline) {
					time.Sleep(5 * time.Millisecond)
				}
				if got := srv.open.Load(); got != 0 {
					t.Errorf("%d connections still open after the commands, want 0", got)
				}
			}
		})
	}
}

func TestNoReuseDialsInParallel(t *testing.T) { // scenario: Reuse disabled
	srv := newTestServer(t, withAuthDelay(100*time.Millisecond))
	c := newClient(t, srv.options(), Deps{LookupEnv: envMap(map[string]string{"SSH_REUSE_CONNECTION": "0"})})
	const n = 5
	var wg sync.WaitGroup
	for range n {
		wg.Go(func() {
			if _, err := c.Run(t.Context(), command.Cmd{Name: "echo"}); err != nil {
				t.Errorf("concurrent Run: %v", err)
			}
		})
	}
	wg.Wait()
	if got := srv.maxAuthing.Load(); got < 2 {
		t.Errorf("at most %d handshakes ran at once with reuse off, want parallel dials", got)
	}
}

func TestExitCodes(t *testing.T) { // scenario: Exit code and stderr
	srv := newTestServer(t)
	c := newClient(t, srv.options(), Deps{})

	res, err := c.Run(t.Context(), command.Cmd{Name: "fail"})
	var ee *command.ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("Run(fail) = %v, want *command.ExitError", err)
	}
	want := command.Result{Stderr: []byte("bad thing\n"), ExitCode: 3}
	if diff := cmp.Diff(want, res, cmpopts.EquateEmpty()); diff != "" {
		t.Errorf("Run(fail) result (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(want, ee.Result, cmpopts.EquateEmpty()); diff != "" {
		t.Errorf("ExitError.Result (-want +got):\n%s", diff)
	}
	if got, want := err.Error(), "bad thing (exit code 3)"; got != want {
		t.Errorf("Run(fail) error = %q, want %q", got, want)
	}

	res, err = c.Run(t.Context(), command.Cmd{Name: "sigkill"})
	if !errors.As(err, &ee) || res.ExitCode != -1 {
		t.Errorf("Run(sigkill) = %+v, %v, want *command.ExitError with exit code -1", res, err)
	}

	res, err = c.Run(t.Context(), command.Cmd{Name: "nosuch"})
	if !errors.As(err, &ee) || res.ExitCode != 127 {
		t.Errorf("Run(nosuch) = %+v, %v, want *command.ExitError with exit code 127", res, err)
	}
}

func TestStdin(t *testing.T) { // scenario: Stdin reaches the remote command
	srv := newTestServer(t)
	c := newClient(t, srv.options(), Deps{})
	res := mustRun(t, c, command.Cmd{Name: "cat", Stdin: strings.NewReader("abc")})
	if string(res.Stdout) != "abc" || len(res.Stderr) != 0 {
		t.Errorf("Run(cat) = stdout %q stderr %q, want %q and empty", res.Stdout, res.Stderr, "abc")
	}
}

func TestStdinNeverClosedDoesNotBlock(t *testing.T) { // scenario: Stdin reaches the remote command
	for _, tc := range []struct {
		name    string
		cmd     command.Cmd
		timeout bool
	}{
		{"remote exits without reading", command.Cmd{Name: "echo", Args: []string{"hi"}}, false},
		{"timeout", command.Cmd{Name: "hang", Timeout: 100 * time.Millisecond}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := newTestServer(t)
			c := newClient(t, srv.options(), Deps{})
			pr, pw := io.Pipe()
			t.Cleanup(func() { _ = pw.Close() }) // lets the stdin copier goroutine end
			tc.cmd.Stdin = pr

			type result struct {
				res command.Result
				err error
			}
			ch := make(chan result, 1)
			go func() {
				res, err := c.Run(t.Context(), tc.cmd)
				ch <- result{res, err}
			}()
			select {
			case r := <-ch:
				var ee *command.ExitError
				if tc.timeout != (errors.As(r.err, &ee) && ee.TimedOut) || (!tc.timeout && r.err != nil) {
					t.Errorf("Run(%+v) = %v, want timed out %v", tc.cmd, r.err, tc.timeout)
				}
			case <-time.After(5 * time.Second):
				t.Fatalf("Run(%+v) with an unclosed stdin pipe did not return", tc.cmd)
			}
		})
	}
}

func TestRemoteLineReachesServer(t *testing.T) { // scenario: Sudo, env and dir
	srv := newTestServer(t)
	c := newClient(t, srv.options(), Deps{})
	cmd := command.Cmd{Name: "zfs", Args: []string{"list", "a b"}, Sudo: true, Env: []string{"LANG=C"}, Dir: "/tmp/x y"}
	// The server answers 127 for zfs; only the received line matters.
	_, _ = c.Run(t.Context(), cmd)
	want := []string{"cd '/tmp/x y' && sudo -n env LANG=C zfs list 'a b'"}
	if diff := cmp.Diff(want, srv.Lines()); diff != "" {
		t.Errorf("exec lines (-want +got):\n%s", diff)
	}
}

func TestInvalidCommandOpensNoSession(t *testing.T) { // scenario: Invalid env entry
	srv := newTestServer(t)
	c := newClient(t, srv.options(), Deps{})
	for _, cmd := range []command.Cmd{
		{Name: "zfs", Env: []string{"1BAD=x"}},
		{Name: "zf\x00s"},
		{Name: "zfs", Args: []string{"a\x00"}},
	} {
		_, err := c.Run(t.Context(), cmd)
		var ee *command.ExitError
		if err == nil || errors.As(err, &ee) {
			t.Errorf("Run(%+v) = %v, want a plain error", cmd, err)
		}
	}
	if n, lines := srv.execs.Load(), srv.Lines(); n != 0 || len(lines) != 0 || srv.accepted.Load() != 0 {
		t.Errorf("server saw %d execs %q and %d connections, want none", n, lines, srv.accepted.Load())
	}
}

func TestReadyTimeout(t *testing.T) { // scenario: Server never completes the handshake
	host, port := silentListener(t)
	c := newClient(t, Options{Host: host, Port: port, Username: "u", Password: "p", ReadyTimeout: 100 * time.Millisecond}, Deps{})
	start := time.Now()
	_, err := c.Run(t.Context(), command.Cmd{Name: "echo"})
	if err == nil || !strings.Contains(err.Error(), "timeout") {
		t.Errorf("Run against a silent server = %v, want an error containing %q", err, "timeout")
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("Run took %s, want under 2s", d)
	}
}

func TestRunTimeout(t *testing.T) { // scenario: Timeout
	srv := newTestServer(t)
	c := newClient(t, srv.options(), Deps{})
	start := time.Now()
	res, err := c.Run(t.Context(), command.Cmd{Name: "hang", Timeout: 100 * time.Millisecond})
	var ee *command.ExitError
	if !errors.As(err, &ee) || !ee.TimedOut || !errors.Is(err, command.ErrTimeout) {
		t.Fatalf("Run(hang, Timeout) = %v, want a timed out *command.ExitError wrapping ErrTimeout", err)
	}
	if res.ExitCode != -1 {
		t.Errorf("Run(hang, Timeout) exit code = %d, want -1", res.ExitCode)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("Run took %s, want under 2s", d)
	}
	mustRun(t, c, command.Cmd{Name: "echo", Args: []string{"again"}})
	if got := srv.accepted.Load(); got != 1 {
		t.Errorf("server accepted %d connections, want the shared 1", got)
	}
}

func TestRunTimeoutDeadHost(t *testing.T) { // scenario: Timeout against a host that never answers the kill
	var frozen atomic.Bool
	srv := newTestServer(t, withOnHang(func() { frozen.Store(true) }))
	o := srv.options()
	o.Host, o.Port = blackholeProxy(t, net.JoinHostPort(srv.Host(), strconv.Itoa(srv.Port())), &frozen)
	c := newClient(t, o, Deps{})
	c.killGrace = 200 * time.Millisecond
	start := time.Now()
	_, err := c.Run(t.Context(), command.Cmd{Name: "hang", Timeout: 100 * time.Millisecond})
	var ee *command.ExitError
	if !errors.As(err, &ee) || !ee.TimedOut || !errors.Is(err, command.ErrTimeout) {
		t.Fatalf("Run(hang, Timeout) = %v, want a timed out *command.ExitError wrapping ErrTimeout", err)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("Run took %s, want under 2s", d)
	}
	frozen.Store(false)
	mustRun(t, c, command.Cmd{Name: "echo", Args: []string{"again"}})
	if got := srv.accepted.Load(); got != 2 {
		t.Errorf("server accepted %d connections, want 2 (the dropped one and a redial)", got)
	}
}

func TestRunTimeoutSilentHostOnOpen(t *testing.T) { // scenario: Timeout against a host that never answers the channel open
	var frozen atomic.Bool
	srv := newTestServer(t)
	o := srv.options()
	o.Host, o.Port = blackholeProxy(t, net.JoinHostPort(srv.Host(), strconv.Itoa(srv.Port())), &frozen)
	c := newClient(t, o, Deps{})
	c.killGrace = 200 * time.Millisecond
	mustRun(t, c, command.Cmd{Name: "echo"}) // opens the shared connection
	frozen.Store(true)
	start := time.Now()
	_, err := c.Run(t.Context(), command.Cmd{Name: "echo", Timeout: 100 * time.Millisecond})
	var ee *command.ExitError
	if !errors.As(err, &ee) || !ee.TimedOut || !errors.Is(err, command.ErrTimeout) {
		t.Fatalf("Run(echo, Timeout) on a silent host = %v, want a timed out *command.ExitError wrapping ErrTimeout", err)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("Run took %s, want under 2s", d)
	}
	frozen.Store(false)
	mustRun(t, c, command.Cmd{Name: "echo", Args: []string{"again"}})
	if got := srv.accepted.Load(); got != 2 {
		t.Errorf("server accepted %d connections, want 2 (the dropped one and a redial)", got)
	}
}

func TestRunTimeoutDuringOpenKeepsSharedConnection(t *testing.T) { // scenario: Timeout against a host that is slow to answer the channel open
	srv := newTestServer(t, withOpenDelay(300*time.Millisecond))
	c := newClient(t, srv.options(), Deps{})
	mustRun(t, c, command.Cmd{Name: "echo"}) // opens the shared connection

	srv.slowOpen.Store(true)
	errCh := make(chan error, 1)
	go func() {
		_, err := c.Run(t.Context(), command.Cmd{Name: "hang", Timeout: 100 * time.Millisecond})
		errCh <- err
	}()
	<-srv.delayed // the server holds that open back; the timeout fires while it is pending

	// A second command on the same connection is unaffected.
	if res := mustRun(t, c, command.Cmd{Name: "echo", Args: []string{"other"}}); string(res.Stdout) != "other\n" {
		t.Errorf("Run(echo other) stdout = %q, want %q", res.Stdout, "other\n")
	}

	err := <-errCh
	var ee *command.ExitError
	if !errors.As(err, &ee) || !ee.TimedOut || !errors.Is(err, command.ErrTimeout) {
		t.Fatalf("Run(hang, Timeout) during a slow open = %v, want a timed out *command.ExitError wrapping ErrTimeout", err)
	}
	mustRun(t, c, command.Cmd{Name: "echo", Args: []string{"again"}})
	if got := srv.accepted.Load(); got != 1 {
		t.Errorf("server accepted %d connections, want the shared 1", got)
	}
}

func TestRunCancel(t *testing.T) { // scenario: Cancellation
	srv := newTestServer(t)
	c := newClient(t, srv.options(), Deps{})
	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(100*time.Millisecond, cancel)
	_, err := c.Run(ctx, command.Cmd{Name: "hang"})
	var ee *command.ExitError
	if !errors.As(err, &ee) || ee.TimedOut || !errors.Is(err, context.Canceled) {
		t.Fatalf("Run(hang) after cancel = %v, want an *command.ExitError wrapping context.Canceled", err)
	}
	mustRun(t, c, command.Cmd{Name: "echo"})
}

func TestSecretsNotLogged(t *testing.T) { // scenario: Errors and logs during failures
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.Level(-100)}))

	_, err := New(Options{Host: "h", Password: "pw-123", PrivateKey: "KEYDATA-garbage"}, Deps{Logger: logger})
	if err == nil {
		t.Fatal("New with an unparsable key = nil error")
	}
	check := func(what, s string) {
		t.Helper()
		for _, secret := range []string{"pw-123", "KEYDATA-garbage"} {
			if strings.Contains(s, secret) {
				t.Errorf("%s contains %q: %s", what, secret, s)
			}
		}
	}
	check("New error", err.Error())

	srv := newTestServer(t, withPassword("root", "other"))
	o := srv.options()
	o.Password = "pw-123"
	c := newClient(t, o, Deps{Logger: logger})
	_, err = c.Run(t.Context(), command.Cmd{Name: "echo"})
	if err == nil {
		t.Fatal("Run with a wrong password = nil error")
	}
	check("Run error", err.Error())
	_ = c.Close()
	if !strings.Contains(logs.String(), `"host":"127.0.0.1"`) {
		t.Errorf("debug logs lack the host field: %s", logs.String())
	}
	check("logs", logs.String())
}

func TestClose(t *testing.T) { // scenario: Close stops everything
	srv := newTestServer(t)
	c := newClient(t, srv.options(), Deps{})
	mustRun(t, c, command.Cmd{Name: "echo"})
	for i := range 2 {
		if err := c.Close(); err != nil {
			t.Errorf("Close() #%d = %v, want nil", i+1, err)
		}
	}
	if _, err := c.Run(t.Context(), command.Cmd{Name: "echo"}); !errors.Is(err, ErrClosed) {
		t.Errorf("Run after Close = %v, want ErrClosed", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for srv.open.Load() != 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := srv.open.Load(); got != 0 {
		t.Errorf("%d connections open after Close, want 0", got)
	}
}
