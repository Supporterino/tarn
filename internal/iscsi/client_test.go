package iscsi

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/Supporterino/tarn/internal/command"
)

// scenario: Unit suite on macOS. Every test here uses a strict command.Fake, recorded fixtures
// and a fake LookupHost, so the package passes on darwin without network.
func contains(s, sub string) bool { return strings.Contains(s, sub) }

// logCapture is a slog.Handler that keeps every record's message and attrs.
type logCapture struct {
	mu   *sync.Mutex
	msgs *[]string
}

func newLogCapture() *logCapture { return &logCapture{mu: &sync.Mutex{}, msgs: &[]string{}} }

func (c *logCapture) Logger() *slog.Logger                   { return slog.New(c) }
func (*logCapture) Enabled(context.Context, slog.Level) bool { return true }
func (c *logCapture) WithAttrs([]slog.Attr) slog.Handler     { return c }
func (c *logCapture) WithGroup(string) slog.Handler          { return c }
func (c *logCapture) Handle(_ context.Context, r slog.Record) error {
	line := r.Message
	r.Attrs(func(a slog.Attr) bool { line += " " + a.String(); return true })
	c.mu.Lock()
	defer c.mu.Unlock()
	*c.msgs = append(*c.msgs, line)
	return nil
}

func (c *logCapture) Lines() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(*c.msgs)
}

func (c *logCapture) has(s string) bool {
	return slices.ContainsFunc(c.Lines(), func(l string) bool { return contains(l, s) })
}

func argv(args ...string) []string { return append([]string{"iscsiadm"}, args...) }

func newTestClient(t *testing.T, o Options) (*Client, *command.Fake) {
	t.Helper()
	f := command.NewFake(t, command.Ordered())
	o.Runner = f
	return New(o), f
}

func exitOf(t *testing.T, err error) *command.ExitError {
	t.Helper()
	var ee *command.ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("error %v is not a *command.ExitError", err)
	}
	return ee
}

// scenario: Binary name and timeout; scenario: Default timeout.
func TestClientTimeoutAndName(t *testing.T) {
	tests := []struct {
		name    string
		timeout time.Duration
		want    time.Duration
	}{
		{"explicit timeout", 45 * time.Second, 45 * time.Second},
		{"default timeout", 0, 30 * time.Second},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c, f := newTestClient(t, Options{Timeout: tc.timeout})
			f.Expect(command.Expectation{Argv: argv("-m", "session")})
			if _, err := c.GetSessions(t.Context()); err != nil {
				t.Fatalf("GetSessions() error = %v", err)
			}
			cmd := f.Calls()[0].Cmd
			if cmd.Name != "iscsiadm" || cmd.Sudo || cmd.Timeout != tc.want {
				t.Errorf("call = {Name:%q Sudo:%v Timeout:%v}, want iscsiadm, no sudo, %v", cmd.Name, cmd.Sudo, cmd.Timeout, tc.want)
			}
		})
	}
}

// scenario: Password redacted in the log line; scenario: password_in redacted.
func TestCreateNodeDBEntryRedactsPasswords(t *testing.T) {
	for _, tc := range []struct{ attr, secret string }{
		{"node.session.auth.password", "s3cret"},
		{"node.session.auth.password_in", "mutual1"},
	} {
		t.Run(tc.attr, func(t *testing.T) {
			lc := newLogCapture()
			c, f := newTestClient(t, Options{Logger: lc.Logger()})
			f.Expect(
				command.Expectation{Argv: argv("-m", "node", "-T", "iqn.x:v1", "-p", "10.0.0.1:3260", "-o", "new")},
				command.Expectation{Argv: argv("-m", "node", "-T", "iqn.x:v1", "-p", "10.0.0.1:3260", "-o", "update", "--name", tc.attr, "--value", tc.secret)},
			)
			err := c.CreateNodeDBEntry(t.Context(), "iqn.x:v1", "10.0.0.1:3260", []Attribute{{tc.attr, tc.secret}})
			if err != nil {
				t.Fatalf("CreateNodeDBEntry() error = %v", err)
			}
			want := "executing iscsi command: iscsiadm -m node -T iqn.x:v1 -p 10.0.0.1:3260 -o update --name " + tc.attr + " --value redacted"
			if !lc.has(want) {
				t.Errorf("log lines = %q, want one containing %q", lc.Lines(), want)
			}
			if lc.has(tc.secret) {
				t.Errorf("log lines = %q, must not contain the secret", lc.Lines())
			}
		})
	}
}

// scenario: Echoed password scrubbed (echoed password scrubbed from the error).
func TestCreateNodeDBEntryScrubsEchoedPassword(t *testing.T) {
	c, f := newTestClient(t, Options{})
	f.Expect(
		command.Expectation{Argv: argv("-m", "node", "-T", "iqn.x:v1", "-p", "10.0.0.1:3260", "-o", "new")},
		command.Expectation{
			Argv:   argv("-m", "node", "-T", "iqn.x:v1", "-p", "10.0.0.1:3260", "-o", "update", "--name", "node.session.auth.password", "--value", "s3cret"),
			Result: command.Result{ExitCode: 7, Stderr: []byte("invalid value s3cret\n"), Stdout: []byte("s3cret")},
		},
	)
	err := c.CreateNodeDBEntry(t.Context(), "iqn.x:v1", "10.0.0.1:3260", []Attribute{{"node.session.auth.password", "s3cret"}})
	if err == nil {
		t.Fatal("CreateNodeDBEntry() error = nil, want error")
	}
	if !contains(err.Error(), "invalid value redacted") || contains(err.Error(), "s3cret") {
		t.Errorf("error text = %q, want scrubbed", err.Error())
	}
	ee := exitOf(t, err)
	if ee.Result.ExitCode != 7 || contains(string(ee.Result.Stdout), "s3cret") || contains(string(ee.Result.Stderr), "s3cret") {
		t.Errorf("ExitError = %+v, want code 7 and scrubbed output", ee.Result)
	}
}

// scenario: Recorded iface list; scenario: Recorded iface detail.
func TestListAndShowInterface(t *testing.T) {
	c, f := newTestClient(t, Options{})
	f.Expect(
		command.Expectation{Argv: argv("-m", "iface", "-o", "show"), Result: command.Result{Stdout: readFixture(t, "iface-show.txt")}},
		command.Expectation{Argv: argv("-m", "iface", "-o", "show"), Result: command.Result{}},
		command.Expectation{Argv: argv("-m", "iface", "-o", "show", "-I", "default"), Result: command.Result{Stdout: readFixture(t, "iface-show-default.txt")}},
	)
	want, err := ParseIfaceList(readFixture(t, "iface-show.txt"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.ListInterfaces(t.Context())
	if err != nil || !cmp.Equal(got, want) || len(got) == 0 {
		t.Errorf("ListInterfaces() = %v, %v, want %v", got, err, want)
	}
	if got, err := c.ListInterfaces(t.Context()); err != nil || len(got) != 0 {
		t.Errorf("ListInterfaces() on empty output = %v, %v, want empty", got, err)
	}
	m, err := c.ShowInterface(t.Context(), "default")
	if err != nil || !cmp.Equal(m, ParseIfaceShow(readFixture(t, "iface-show-default.txt"))) || len(m) == 0 {
		t.Errorf("ShowInterface(default) = %v, %v", m, err)
	}
}

// scenario: Recorded sessions incl. IPv6; scenario: Golden parse.
func TestGetSessionsAndDetails(t *testing.T) {
	c, f := newTestClient(t, Options{})
	f.Expect(
		command.Expectation{Argv: argv("-m", "session"), Result: command.Result{Stdout: readFixture(t, "session.txt")}},
		command.Expectation{Argv: argv("-m", "session", "-P", "3"), Result: command.Result{Stdout: readFixture(t, "session-P3.txt")}},
	)
	s, err := c.GetSessions(t.Context())
	wantS, _ := ParseSessions(readFixture(t, "session.txt"))
	if err != nil || len(s) == 0 || !cmp.Equal(s, wantS) {
		t.Errorf("GetSessions() = %v, %v, want %v", s, err, wantS)
	}
	d, err := c.GetSessionsDetails(t.Context())
	wantD := ParseSessionsDetails(readFixture(t, "session-P3.txt"))
	if err != nil || len(d) == 0 || !cmp.Equal(d, wantD) {
		t.Errorf("GetSessionsDetails() = %v, %v, want %v", d, err, wantD)
	}
}

// scenario: No sessions (exit 21 means no sessions).
func TestGetSessionsExit21IsEmpty(t *testing.T) {
	c, f := newTestClient(t, Options{})
	f.Expect(
		command.Expectation{Argv: argv("-m", "session"), Result: command.Result{ExitCode: 21, Stderr: []byte("iscsiadm: No active sessions.")}},
		command.Expectation{Argv: argv("-m", "session", "-P", "3"), Result: command.Result{ExitCode: 21}},
		command.Expectation{Argv: argv("-m", "session"), Result: command.Result{ExitCode: 5}},
	)
	if s, err := c.GetSessions(t.Context()); err != nil || len(s) != 0 {
		t.Errorf("GetSessions() = %v, %v, want empty, nil", s, err)
	}
	if d, err := c.GetSessionsDetails(t.Context()); err != nil || len(d) != 0 {
		t.Errorf("GetSessionsDetails() = %v, %v, want empty, nil", d, err)
	}
	if _, err := c.GetSessions(t.Context()); err == nil {
		t.Error("GetSessions() with exit 5 error = nil, want error")
	}
}

// scenario: Entry with two attributes.
func TestCreateNodeDBEntryAttributeOrder(t *testing.T) {
	c, f := newTestClient(t, Options{})
	base := []string{"-m", "node", "-T", "iqn.x:v1", "-p", "10.0.0.1:3260"}
	f.Expect(
		command.Expectation{Argv: argv(append(slices.Clone(base), "-o", "new")...)},
		command.Expectation{Argv: argv(append(slices.Clone(base), "-o", "update", "--name", "node.startup", "--value", "manual")...)},
		command.Expectation{Argv: argv(append(slices.Clone(base), "-o", "update", "--name", "node.session.auth.authmethod", "--value", "CHAP")...)},
	)
	err := c.CreateNodeDBEntry(t.Context(), "iqn.x:v1", "10.0.0.1:3260", []Attribute{
		{"node.startup", "manual"}, {"node.session.auth.authmethod", "CHAP"},
	})
	if err != nil {
		t.Errorf("CreateNodeDBEntry() error = %v", err)
	}
}

// timedRunner counts runs and records when each happened; results come from script.
type timedRunner struct {
	times  []time.Time
	script func(n int) (command.Result, error)
}

func (r *timedRunner) Run(_ context.Context, _ command.Cmd) (command.Result, error) {
	r.times = append(r.times, time.Now())
	return r.script(len(r.times))
}

func dbFailureErr() (command.Result, error) {
	res := command.Result{ExitCode: 1, Stderr: []byte("iscsiadm: " + dbFailure)}
	return res, &command.ExitError{Result: res}
}

// scenario: Two DB failures then success (two database failures then success).
func TestCreateNodeDBEntryRetriesDatabaseFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := &timedRunner{script: func(n int) (command.Result, error) {
			if n == 2 || n == 3 { // call 1 is -o new
				return dbFailureErr()
			}
			return command.Result{}, nil
		}}
		c := New(Options{Runner: r})
		start := time.Now()
		err := c.CreateNodeDBEntry(t.Context(), "iqn.x:v1", "10.0.0.1:3260", []Attribute{{"node.startup", "manual"}})
		if err != nil {
			t.Fatalf("CreateNodeDBEntry() error = %v", err)
		}
		if len(r.times) != 4 {
			t.Fatalf("runs = %d, want 4 (new + 3 updates)", len(r.times))
		}
		for i := 2; i < 4; i++ {
			if d := r.times[i].Sub(r.times[i-1]); d != time.Second {
				t.Errorf("gap before run %d = %v, want 1s", i+1, d)
			}
		}
		if got := time.Since(start); got != 2*time.Second {
			t.Errorf("elapsed = %v, want 2s", got)
		}
	})
}

func TestCreateNodeDBEntryGivesUpAfterFiveAttempts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := &timedRunner{script: func(n int) (command.Result, error) {
			if n == 1 {
				return command.Result{}, nil
			}
			return dbFailureErr()
		}}
		c := New(Options{Runner: r})
		err := c.CreateNodeDBEntry(t.Context(), "iqn.x:v1", "10.0.0.1:3260", []Attribute{{"a", "b"}})
		if err == nil || exitOf(t, err).Result.ExitCode != 1 {
			t.Errorf("CreateNodeDBEntry() error = %v, want exit code 1", err)
		}
		if len(r.times) != 6 {
			t.Errorf("runs = %d, want 6 (new + 5 updates)", len(r.times))
		}
	})
}

// scenario: Other error not retried (other errors are not retried).
func TestCreateNodeDBEntryOtherErrorNotRetried(t *testing.T) {
	c, f := newTestClient(t, Options{})
	f.Expect(
		command.Expectation{Argv: argv("-m", "node", "-T", "iqn.x:v1", "-p", "10.0.0.1:3260", "-o", "new")},
		command.Expectation{
			Argv:   argv("-m", "node", "-T", "iqn.x:v1", "-p", "10.0.0.1:3260", "-o", "update", "--name", "a", "--value", "b"),
			Result: command.Result{ExitCode: 2, Stderr: []byte("no records found")},
		},
	)
	err := c.CreateNodeDBEntry(t.Context(), "iqn.x:v1", "10.0.0.1:3260", []Attribute{{"a", "b"}})
	if err == nil || exitOf(t, err).Result.ExitCode != 2 {
		t.Errorf("CreateNodeDBEntry() error = %v, want exit code 2", err)
	}
}

// scenario: Delete argv.
func TestDeleteNodeDBEntry(t *testing.T) {
	c, f := newTestClient(t, Options{})
	f.Expect(command.Expectation{Argv: argv("-m", "node", "-T", "iqn.x:v1", "-p", "10.0.0.1:3260,1", "-o", "delete")})
	if err := c.DeleteNodeDBEntry(t.Context(), "iqn.x:v1", "10.0.0.1:3260,1"); err != nil {
		t.Errorf("DeleteNodeDBEntry() error = %v", err)
	}
}

// scenario: Hostname portal matched by address; scenario: Other IQN not matched;
// scenario: IP portal skips lookup; scenario: Lookup failure.
func TestGetSession(t *testing.T) {
	const sessions = "tcp: [1] 10.0.0.1:3260,1 iqn.x:v1 (non-flash)\ntcp: [2] 10.0.0.1:3260,1 iqn.y:v2 (non-flash)\ntcp: [3] [fd00::1]:3260,1 iqn.z:v3 (non-flash)\n"
	tests := []struct {
		name      string
		iqn       string
		portal    string
		resolve   map[string][]string
		wantID    int // 0: not found
		wantCalls int
		wantLog   string
	}{
		{name: "hostname portal matched by address", iqn: "iqn.x:v1", portal: "san.example:3260", resolve: map[string][]string{"san.example": {"10.0.0.1"}}, wantID: 1, wantCalls: 1},
		{name: "other iqn not matched", iqn: "iqn.q:v9", portal: "san.example:3260", resolve: map[string][]string{"san.example": {"10.0.0.1"}}, wantCalls: 1},
		{name: "ip portal skips lookup", iqn: "iqn.x:v1", portal: "10.0.0.1:3260", wantID: 1},
		{name: "ipv6 portal skips lookup", iqn: "iqn.z:v3", portal: "[fd00::1]:3260", wantID: 3},
		{name: "default port", iqn: "iqn.y:v2", portal: "10.0.0.1", wantID: 2},
		{name: "lookup failure", iqn: "iqn.x:v1", portal: "bad.example:3260", wantCalls: 1, wantLog: "failed to lookup hostname: host - bad.example, error - no such host"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			lc := newLogCapture()
			calls := 0
			c, f := newTestClient(t, Options{
				Logger: lc.Logger(),
				LookupHost: func(_ context.Context, host string) ([]string, error) {
					calls++
					if a, ok := tc.resolve[host]; ok {
						return a, nil
					}
					return nil, errors.New("no such host")
				},
			})
			f.Expect(command.Expectation{Argv: argv("-m", "session"), Result: command.Result{Stdout: []byte(sessions)}})
			s, ok, err := c.GetSession(t.Context(), tc.iqn, tc.portal)
			if err != nil {
				t.Fatalf("GetSession(%q, %q) error = %v", tc.iqn, tc.portal, err)
			}
			if ok != (tc.wantID != 0) || s.ID != tc.wantID {
				t.Errorf("GetSession(%q, %q) = %+v, %v, want id %d", tc.iqn, tc.portal, s, ok, tc.wantID)
			}
			if calls != tc.wantCalls {
				t.Errorf("LookupHost calls = %d, want %d", calls, tc.wantCalls)
			}
			if tc.wantLog != "" && !lc.has(tc.wantLog) {
				t.Errorf("log lines = %q, want one containing %q", lc.Lines(), tc.wantLog)
			}
		})
	}
}

func TestGetSessionBadPortal(t *testing.T) {
	c, f := newTestClient(t, Options{})
	f.Expect(command.Expectation{Argv: argv("-m", "session")})
	if _, _, err := c.GetSession(t.Context(), "iqn.x:v1", "san:abc"); err == nil {
		t.Error("GetSession() with bad portal error = nil, want error")
	}
}

// scenario: Recorded discovery.
func TestDiscoverTargets(t *testing.T) {
	c, f := newTestClient(t, Options{})
	f.Expect(
		command.Expectation{Argv: argv("-m", "discovery", "-t", "sendtargets", "-p", "10.0.0.1:3260"), Result: command.Result{Stdout: readFixture(t, "discovery.txt")}},
		command.Expectation{Argv: argv("-m", "discovery", "-t", "sendtargets", "-p", "10.0.0.1:3260")},
	)
	got, err := c.DiscoverTargets(t.Context(), "10.0.0.1:3260")
	want := Target{Portal: "10.0.0.1:3260", TPGT: "1", IQN: "iqn.2005-10.org.freenas.ctl", Target: "vol1"}
	if err != nil || !slices.Contains(got, want) {
		t.Errorf("DiscoverTargets() = %v, %v, want it to contain %+v", got, err, want)
	}
	if got, err := c.DiscoverTargets(t.Context(), "10.0.0.1:3260"); err != nil || len(got) != 0 {
		t.Errorf("DiscoverTargets() on empty output = %v, %v, want empty", got, err)
	}
}

// scenario: Already logged in; scenario: Login failure.
func TestLogin(t *testing.T) {
	login := argv("-m", "node", "-T", "iqn.x:v1", "-p", "10.0.0.1:3260", "-l")
	c, f := newTestClient(t, Options{})
	f.Expect(
		command.Expectation{Argv: login, Result: command.Result{ExitCode: 15}},
		command.Expectation{Argv: login, Result: command.Result{ExitCode: 24, Stderr: []byte("iscsiadm: Login failed to authenticate")}},
	)
	if err := c.Login(t.Context(), "iqn.x:v1", "10.0.0.1:3260"); err != nil {
		t.Errorf("Login() already logged in error = %v, want nil", err)
	}
	err := c.Login(t.Context(), "iqn.x:v1", "10.0.0.1:3260")
	if err == nil || exitOf(t, err).Result.ExitCode != 24 {
		t.Errorf("Login() error = %v, want exit code 24", err)
	}
}

// scenario: No session ignored.
func TestLogout(t *testing.T) {
	out := func(p string) []string { return argv("-m", "node", "-T", "iqn.x:v1", "-p", p, "-u") }
	t.Run("no session ignored", func(t *testing.T) {
		c, f := newTestClient(t, Options{})
		f.Expect(
			command.Expectation{Argv: out("10.0.0.1:3260"), Result: command.Result{ExitCode: 21}},
			command.Expectation{Argv: out("10.0.0.2:3260")},
		)
		if err := c.Logout(t.Context(), "iqn.x:v1", []string{"10.0.0.1:3260", "10.0.0.2:3260"}); err != nil {
			t.Errorf("Logout() error = %v, want nil", err)
		}
	})
	t.Run("other failure stops", func(t *testing.T) {
		c, f := newTestClient(t, Options{})
		f.Expect(command.Expectation{Argv: out("10.0.0.1:3260"), Result: command.Result{ExitCode: 8}})
		err := c.Logout(t.Context(), "iqn.x:v1", []string{"10.0.0.1:3260", "10.0.0.2:3260"})
		if err == nil || exitOf(t, err).Result.ExitCode != 8 {
			t.Errorf("Logout() error = %v, want exit code 8", err)
		}
	})
}

// scenario: Rescan argv.
func TestRescanSession(t *testing.T) {
	c, f := newTestClient(t, Options{})
	f.Expect(command.Expectation{Argv: argv("-m", "session", "-r", "3", "--rescan")})
	if err := c.RescanSession(t.Context(), 3); err != nil {
		t.Errorf("RescanSession(3) error = %v", err)
	}
	if err := c.RescanSession(t.Context(), -1); err == nil {
		t.Error("RescanSession(-1) error = nil, want error")
	}
	if n := len(f.Calls()); n != 1 {
		t.Errorf("calls = %d, want 1 (no call for -1)", n)
	}
}

// scenario: IPv4 and IPv6 paths.
func TestDevicePathByPortalIQNLUN(t *testing.T) {
	tests := []struct {
		name, portal string
		lookup       bool
		want         string
	}{
		{"ipv4", "10.0.0.1:3260", false, "/dev/disk/by-path/ip-10.0.0.1:3260-iscsi-iqn.x:v1-lun-0"},
		{"ipv6", "[fd00::1]:3260", false, "/dev/disk/by-path/ip-fd00::1:3260-iscsi-iqn.x:v1-lun-0"},
		{"hostname without lookup", "san.example:3260", false, "/dev/disk/by-path/ip-san.example:3260-iscsi-iqn.x:v1-lun-0"},
		{"hostname with lookup", "san.example:3260", true, "/dev/disk/by-path/ip-10.0.0.9:3260-iscsi-iqn.x:v1-lun-0"},
		{"ip with lookup", "10.0.0.1", true, "/dev/disk/by-path/ip-10.0.0.1:3260-iscsi-iqn.x:v1-lun-0"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c, _ := newTestClient(t, Options{LookupHost: func(_ context.Context, host string) ([]string, error) {
				if host != "san.example" {
					t.Errorf("LookupHost(%q) called, want only san.example", host)
				}
				return []string{"10.0.0.9"}, nil
			}})
			got, err := c.DevicePathByPortalIQNLUN(t.Context(), tc.portal, "iqn.x:v1", "0", tc.lookup)
			if err != nil || got != tc.want {
				t.Errorf("DevicePathByPortalIQNLUN(%q, lookup=%v) = %q, %v, want %q", tc.portal, tc.lookup, got, err, tc.want)
			}
		})
	}
}

func TestDevicePathLookupError(t *testing.T) {
	c, _ := newTestClient(t, Options{LookupHost: func(context.Context, string) ([]string, error) { return nil, errors.New("boom") }})
	if _, err := c.DevicePathByPortalIQNLUN(t.Context(), "san:3260", "iqn.x:v1", "0", true); err == nil {
		t.Error("DevicePathByPortalIQNLUN() with lookup failure error = nil, want error")
	}
}
