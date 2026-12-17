package node

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"testing/synctest"
	"time"

	"github.com/google/go-cmp/cmp"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Supporterino/tarn/internal/command"
	"github.com/Supporterino/tarn/internal/filesystem"
	"github.com/Supporterino/tarn/internal/iscsi"
)

// iaFakeClient is an ISCSIClient with scripted results and a call log.
type iaFakeClient struct {
	// sessions maps a requested portal to its session; a missing portal has no session.
	sessions map[string]iscsi.Session
	// createErr and loginErr return the error of the n-th (1-based) call for a portal.
	createErr, loginErr func(portal string, n int) error

	calls      []string
	attrs      [][]iscsi.Attribute
	loginTimes []time.Time
	devPortals []string
}

var _ ISCSIClient = (*iaFakeClient)(nil)

func (c *iaFakeClient) count(prefix string) int {
	n := 0
	for _, s := range c.calls {
		if strings.HasPrefix(s, prefix) {
			n++
		}
	}
	return n
}

func (c *iaFakeClient) CreateNodeDBEntry(_ context.Context, iqn, portal string, attrs []iscsi.Attribute) error {
	c.calls = append(c.calls, "create "+iqn+" "+portal)
	c.attrs = append(c.attrs, attrs)
	if c.createErr != nil {
		return c.createErr(portal, c.count("create "+iqn+" "+portal))
	}
	return nil
}

func (c *iaFakeClient) Login(_ context.Context, iqn, portal string) error {
	c.calls = append(c.calls, "login "+iqn+" "+portal)
	c.loginTimes = append(c.loginTimes, time.Now())
	if c.loginErr != nil {
		return c.loginErr(portal, c.count("login "+iqn+" "+portal))
	}
	return nil
}

func (c *iaFakeClient) GetSession(_ context.Context, iqn, portal string) (iscsi.Session, bool, error) {
	c.calls = append(c.calls, "session "+iqn+" "+portal)
	s, ok := c.sessions[portal]
	return s, ok, nil
}

func (c *iaFakeClient) RescanSession(_ context.Context, id int) error {
	c.calls = append(c.calls, fmt.Sprintf("rescan %d", id))
	return nil
}

func (c *iaFakeClient) DevicePathByPortalIQNLUN(_ context.Context, portal, iqn, lun string, lookup bool) (string, error) {
	if lookup {
		return "", errors.New("lookup must be false")
	}
	c.devPortals = append(c.devPortals, portal)
	return iaDevice(portal, iqn, lun), nil
}

func (c *iaFakeClient) GetSessionsDetails(context.Context) ([]iscsi.SessionDetails, error) {
	return nil, errors.New("unexpected GetSessionsDetails")
}

func (c *iaFakeClient) Logout(context.Context, string, []string) error {
	return errors.New("unexpected Logout")
}

func (c *iaFakeClient) DeleteNodeDBEntry(context.Context, string, string) error {
	return errors.New("unexpected DeleteNodeDBEntry")
}

// iaDevice is the by-path name of a LUN.
func iaDevice(portal, iqn, lun string) string {
	return fmt.Sprintf("/dev/disk/by-path/ip-%s-iscsi-%s-lun-%s", portal, iqn, lun)
}

// iaSessions returns one session per portal whose portal text is "<portal>,1"; ids count from 1.
func iaSessions(portals ...string) map[string]iscsi.Session {
	m := map[string]iscsi.Session{}
	for i, p := range portals {
		m[p] = iscsi.Session{Protocol: "tcp", ID: i + 1, Portal: p + ",1", TargetPortalGroupTag: "1", IQN: "iqn.x:v1"}
	}
	return m
}

// iaFS is a Filesystem whose PathExists is scripted: n counts the calls for that path from 1.
type iaFS struct {
	Filesystem
	exists func(path string, n int) bool
	seen   map[string]int
}

func (f *iaFS) PathExists(p string) (bool, error) {
	if f.seen == nil {
		f.seen = map[string]int{}
	}
	f.seen[p]++
	return f.exists(p, f.seen[p]), nil
}

func iaAlways(string, int) bool { return true }

func iaRealpath(from, to string) command.Expectation {
	return command.Expectation{Argv: []string{"realpath", from}, Result: command.Result{Stdout: []byte(to + "\n")}}
}

// iaDMTrees returns trees where each dm device maps to its slaves: {"dm-0": {"sdb", "sdc"}}.
func iaDMTrees(m map[string][]string) (dev, sys fstest.MapFS) {
	dev = fstest.MapFS{"mapper/control": &fstest.MapFile{Mode: fs.ModeDevice | fs.ModeCharDevice}}
	sys = fstest.MapFS{}
	i := 0
	for dm, slaves := range m {
		dev[fmt.Sprintf("mapper/mpath%d", i)] = &fstest.MapFile{Mode: fs.ModeSymlink, Data: []byte("../" + dm)}
		i++
		for _, s := range slaves {
			sys["block/"+dm+"/slaves/"+s] = &fstest.MapFile{Mode: fs.ModeSymlink, Data: []byte("../../" + s)}
		}
	}
	return dev, sys
}

// iaEnv is one Stage run: the fake client, the scripted filesystem and the host.
type iaEnv struct {
	client *iaFakeClient
	h      *host
	att    Attacher
	fs     *iaFS
}

// iaNew builds the attacher over c. dm describes the device-mapper trees; script is the strict
// command sequence of the host (realpath calls).
func iaNew(t *testing.T, c *iaFakeClient, exists func(string, int) bool, dm map[string][]string, script ...command.Expectation) *iaEnv {
	t.Helper()
	dev, sys := iaDMTrees(dm)
	h := newHost(t, func(o *filesystem.Options) { o.Dev, o.Sys = dev, sys })
	h.Fake.Expect(script...)
	f := &iaFS{Filesystem: h.FS, exists: exists}
	att, err := NewISCSIAttacher(ISCSIOptions{Client: c, Filesystem: f, Logger: h.Log.Logger()})
	if err != nil {
		t.Fatal(err)
	}
	return &iaEnv{client: c, h: h, att: att, fs: f}
}

func iaReq(vc, secrets map[string]string) *StageRequest {
	return &StageRequest{VolumeID: "v1", StagingPath: "/stage", VolumeContext: vc, Secrets: secrets, MountFlags: []string{"x"}}
}

func iaCtx(portal string) map[string]string {
	return map[string]string{"node_attach_driver": "iscsi", "iqn": "iqn.x:v1", "lun": "0", "portal": portal}
}

func iaCode(t *testing.T, err error, want codes.Code, msg string) {
	t.Helper()
	st, ok := status.FromError(err)
	if !ok || st.Code() != want || st.Message() != msg {
		t.Errorf("Stage() error = %v, want %v %q", err, want, msg)
	}
}

func TestISCSIAttacherConstruction(t *testing.T) {
	t.Run("Attacher construction", func(t *testing.T) { // scenario: Attacher construction
		h := newHost(t)
		att, err := NewISCSIAttacher(ISCSIOptions{Client: &iaFakeClient{}, Filesystem: h.FS})
		if err != nil || att.Name() != "iscsi" {
			t.Fatalf("NewISCSIAttacher() = %v, %v, want an attacher named iscsi", att, err)
		}
	})
	t.Run("Missing client", func(t *testing.T) { // scenario: Missing client
		h := newHost(t)
		if _, err := NewISCSIAttacher(ISCSIOptions{Filesystem: h.FS}); err == nil || !strings.Contains(err.Error(), "Client") {
			t.Errorf("NewISCSIAttacher(no Client) error = %v, want one naming Client", err)
		}
		if _, err := NewISCSIAttacher(ISCSIOptions{Client: &iaFakeClient{}}); err == nil || !strings.Contains(err.Error(), "Filesystem") {
			t.Errorf("NewISCSIAttacher(no Filesystem) error = %v, want one naming Filesystem", err)
		}
	})
	t.Run("Registered next to file attachers", func(t *testing.T) { // scenario: Registered next to file attachers
		h := newHost(t)
		c := &iaFakeClient{}
		att, err := NewISCSIAttacher(ISCSIOptions{Client: c, Filesystem: h.FS})
		if err != nil {
			t.Fatal(err)
		}
		s := newTestService(t, h, newTestBase(t, "", "1.5.0", nil, nil), func(o *Options) {
			o.Attachers = append(FileAttachers(), att)
		})
		vc := iaCtx("10.0.0.1:3260")
		_, err = s.NodeStageVolume(context.Background(), stageReq(t.TempDir(), mountCap(""), vc, nil))
		if err == nil || !strings.Contains(err.Error(), "unable to find iscsi session for iqn: iqn.x:v1, portal: 10.0.0.1:3260") {
			t.Errorf("NodeStageVolume() error = %v, want the attacher's missing session error", err)
		}
		if c.count("session ") != 1 {
			t.Errorf("client calls = %v, want the attacher to run", c.calls)
		}
	})
}

func TestISCSIPortalList(t *testing.T) { // scenario: Portal list; scenario: Portal and portals merged
	tests := []struct {
		name string
		vc   map[string]string
		want []string
	}{
		{"portal and portals", map[string]string{"portal": " 10.0.0.1 ", "portals": "10.0.0.1:3260, 10.0.0.2"}, []string{"10.0.0.1:3260", "10.0.0.2:3260"}},
		{"portals only", map[string]string{"portals": "a:1,b"}, []string{"a:1", "b:3260"}},
		{"all-space portal", map[string]string{"portal": " "}, []string{":3260"}},
		{"none", map[string]string{}, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := iscsiPortals(tc.vc); !slices.Equal(got, tc.want) {
				t.Errorf("iscsiPortals(%v) = %q, want %q", tc.vc, got, tc.want)
			}
		})
	}
	t.Run("connections in order", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			c := &iaFakeClient{sessions: iaSessions("10.0.0.1:3260", "10.0.0.2:3260")}
			dev, sdb, sdc := "/dev/disk/by-path/ip-10.0.0.1:3260-iscsi-iqn.x:v1-lun-0", "/dev/sdb", "/dev/sdc"
			e := iaNew(t, c, iaAlways, map[string][]string{"dm-0": {"sdb", "sdc"}},
				iaRealpath(dev, sdb), iaRealpath(iaDevice("10.0.0.2:3260", "iqn.x:v1", "0"), sdc))
			vc := iaCtx(" 10.0.0.1 ")
			vc["portals"] = "10.0.0.1:3260, 10.0.0.2"
			if _, err := e.att.Stage(context.Background(), iaReq(vc, nil)); err != nil {
				t.Fatalf("Stage() error = %v", err)
			}
			want := []string{"create iqn.x:v1 10.0.0.1:3260", "create iqn.x:v1 10.0.0.2:3260"}
			var got []string
			for _, s := range c.calls {
				if strings.HasPrefix(s, "create ") {
					got = append(got, s)
				}
			}
			if !slices.Equal(got, want) {
				t.Errorf("Stage() created node entries %q, want %q", got, want)
			}
		})
	})
}

func TestISCSINodeDBAttributes(t *testing.T) {
	nodeArgv := func(rest ...string) []string {
		return append([]string{"iscsiadm", "-m", "node", "-T", "iqn.x:v1", "-p", "10.0.0.1:3260"}, rest...)
	}
	run := func(t *testing.T, secrets map[string]string, update ...command.Expectation) {
		t.Helper()
		ic := command.NewFake(t, command.Ordered())
		ic.Expect(command.Expectation{Argv: nodeArgv("-o", "new")})
		ic.Expect(update...)
		rc := iscsi.New(iscsi.Options{Runner: ic})
		c := &iaFakeClient{sessions: iaSessions("10.0.0.1:3260")}
		cc := &iaRealCreate{iaFakeClient: c, real: rc}
		h := newHost(t)
		h.Fake.Expect(iaRealpath(iaDevice("10.0.0.1:3260", "iqn.x:v1", "0"), "/dev/sdb"))
		f := &iaFS{Filesystem: h.FS, exists: iaAlways}
		att, err := NewISCSIAttacher(ISCSIOptions{Client: cc, Filesystem: f})
		if err != nil {
			t.Fatal(err)
		}
		synctest.Test(t, func(t *testing.T) {
			if _, err := att.Stage(context.Background(), iaReq(iaCtx("10.0.0.1:3260"), secrets)); err != nil {
				t.Errorf("Stage() error = %v", err)
			}
		})
	}
	t.Run("CHAP attributes", func(t *testing.T) { // scenario: CHAP attributes
		secrets := map[string]string{
			"node-db.node.session.auth.authmethod": "CHAP",
			"node-db.node.session.auth.username":   "u1",
			"node-db.node.session.auth.password":   "s3cret",
			"mount_flags":                          "x",
		}
		run(t, secrets,
			command.Expectation{Argv: nodeArgv("-o", "update", "--name", "node.startup", "--value", "manual")},
			command.Expectation{Argv: nodeArgv("-o", "update", "--name", "node.session.auth.authmethod", "--value", "CHAP")},
			command.Expectation{Argv: nodeArgv("-o", "update", "--name", "node.session.auth.password", "--value", "s3cret")},
			command.Expectation{Argv: nodeArgv("-o", "update", "--name", "node.session.auth.username", "--value", "u1")},
		)
	})
	t.Run("No secrets", func(t *testing.T) { // scenario: No secrets
		run(t, nil, command.Expectation{Argv: nodeArgv("-o", "update", "--name", "node.startup", "--value", "manual")})
	})
	t.Run("node.startup secret replaces the default", func(t *testing.T) {
		got := iscsiNodeDB(map[string]string{"node-db.node.startup": "automatic", "node-db.b": "2", "node-db.a": "1", "other": "z"})
		want := []iscsi.Attribute{{Name: "node.startup", Value: "automatic"}, {Name: "a", Value: "1"}, {Name: "b", Value: "2"}}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("iscsiNodeDB() mismatch (-want +got):\n%s", diff)
		}
	})
}

// iaRealCreate runs CreateNodeDBEntry on a real client and everything else on the fake.
type iaRealCreate struct {
	*iaFakeClient
	real *iscsi.Client
}

func (c *iaRealCreate) CreateNodeDBEntry(ctx context.Context, iqn, portal string, attrs []iscsi.Attribute) error {
	return c.real.CreateNodeDBEntry(ctx, iqn, portal, attrs)
}

func TestISCSIRetries(t *testing.T) {
	boom := errors.New("iscsiadm: login failed")
	t.Run("node db entry retried", func(t *testing.T) { // scenario: Node DB entry retried
		synctest.Test(t, func(t *testing.T) {
			c := &iaFakeClient{sessions: iaSessions("10.0.0.1:3260"), createErr: func(_ string, n int) error {
				if n < 3 {
					return boom
				}
				return nil
			}}
			e := iaNew(t, c, iaAlways, nil, iaRealpath(iaDevice("10.0.0.1:3260", "iqn.x:v1", "0"), "/dev/sdb"))
			start := time.Now()
			if _, err := e.att.Stage(context.Background(), iaReq(iaCtx("10.0.0.1:3260"), nil)); err != nil {
				t.Fatalf("Stage() error = %v", err)
			}
			if c.count("create ") != 3 {
				t.Errorf("Stage() made %d create calls, want 3", c.count("create "))
			}
			// two retry waits, then the 2 s settle
			if d := time.Since(start); d != 6*time.Second {
				t.Errorf("Stage() took %v, want 6s", d)
			}
		})
	})
	t.Run("Login succeeds on the third try", func(t *testing.T) { // scenario: Login succeeds on the third try
		synctest.Test(t, func(t *testing.T) {
			c := &iaFakeClient{sessions: iaSessions("10.0.0.1:3260"), loginErr: func(_ string, n int) error {
				if n < 3 {
					return boom
				}
				return nil
			}}
			e := iaNew(t, c, iaAlways, nil, iaRealpath(iaDevice("10.0.0.1:3260", "iqn.x:v1", "0"), "/dev/sdb"))
			res, err := e.att.Stage(context.Background(), iaReq(iaCtx("10.0.0.1:3260"), nil))
			if err != nil || res.Device != "/dev/sdb" {
				t.Fatalf("Stage() = %+v, %v, want /dev/sdb, nil", res, err)
			}
			if len(c.loginTimes) != 3 {
				t.Fatalf("Stage() made %d logins, want 3", len(c.loginTimes))
			}
			for i := 1; i < 3; i++ {
				if d := c.loginTimes[i].Sub(c.loginTimes[i-1]); d != 2*time.Second {
					t.Errorf("login %d came %v after the previous one, want 2s", i+1, d)
				}
			}
		})
	})
	t.Run("Login never succeeds", func(t *testing.T) { // scenario: Login never succeeds
		synctest.Test(t, func(t *testing.T) {
			c := &iaFakeClient{sessions: iaSessions("10.0.0.1:3260"), loginErr: func(string, int) error { return boom }}
			e := iaNew(t, c, iaAlways, nil)
			_, err := e.att.Stage(context.Background(), iaReq(iaCtx("10.0.0.1:3260"), nil))
			if !errors.Is(err, boom) {
				t.Errorf("Stage() error = %v, want the login error", err)
			}
			if c.count("login ") != 15 || c.count("session ") != 0 {
				t.Errorf("client calls = %d logins, %d session lookups, want 15 and 0", c.count("login "), c.count("session "))
			}
			if n := len(e.h.Fake.Calls()); n != 0 {
				t.Errorf("Stage() ran %d host commands, want none", n)
			}
		})
	})
}

func TestISCSISession(t *testing.T) {
	t.Run("No session", func(t *testing.T) { // scenario: No session
		synctest.Test(t, func(t *testing.T) {
			c := &iaFakeClient{}
			e := iaNew(t, c, iaAlways, nil)
			_, err := e.att.Stage(context.Background(), iaReq(iaCtx("10.0.0.1:3260"), nil))
			iaCode(t, err, codes.Unknown, "unable to find iscsi session for iqn: iqn.x:v1, portal: 10.0.0.1:3260")
		})
	})
	t.Run("Device path from the session portal", func(t *testing.T) { // scenario: Device path from the session portal
		synctest.Test(t, func(t *testing.T) {
			c := &iaFakeClient{sessions: map[string]iscsi.Session{
				"san.example:3260": {Protocol: "tcp", ID: 3, Portal: "10.0.0.1:3260,1", TargetPortalGroupTag: "1", IQN: "iqn.x:v1"},
			}}
			path := "/dev/disk/by-path/ip-10.0.0.1:3260-iscsi-iqn.x:v1-lun-0"
			var checked []string
			e := iaNew(t, c, func(p string, _ int) bool { checked = append(checked, p); return true }, nil, iaRealpath(path, "/dev/sdb"))
			if _, err := e.att.Stage(context.Background(), iaReq(iaCtx("san.example:3260"), nil)); err != nil {
				t.Fatalf("Stage() error = %v", err)
			}
			if !slices.Contains(c.calls, "rescan 3") || !slices.Equal(c.devPortals, []string{"10.0.0.1:3260"}) || !slices.Equal(checked, []string{path}) {
				t.Errorf("Stage() calls = %v, device portals %v, checked %v, want rescan 3, 10.0.0.1:3260 and %s", c.calls, c.devPortals, checked, path)
			}
		})
	})
}

func TestISCSIDeviceWait(t *testing.T) {
	path := iaDevice("10.0.0.1:3260", "iqn.x:v1", "0")
	t.Run("Device appears late", func(t *testing.T) { // scenario: Device appears late
		synctest.Test(t, func(t *testing.T) {
			c := &iaFakeClient{sessions: iaSessions("10.0.0.1:3260")}
			e := iaNew(t, c, func(_ string, n int) bool { return n >= 3 }, nil, iaRealpath(path, "/dev/sdb"))
			res, err := e.att.Stage(context.Background(), iaReq(iaCtx("10.0.0.1:3260"), nil))
			if err != nil || res.Device != "/dev/sdb" {
				t.Fatalf("Stage() = %+v, %v, want /dev/sdb, nil", res, err)
			}
			if e.fs.seen[path] != 3 {
				t.Errorf("Stage() checked the device %d times, want 3", e.fs.seen[path])
			}
			want := "successfully logged into portal 10.0.0.1:3260 and created device " + path + " with realpath /dev/sdb"
			if !e.h.Log.Contains(want) {
				t.Errorf("Stage() logged %v, want %q", e.h.Log.Records(), want)
			}
		})
	})
	t.Run("Device never appears", func(t *testing.T) { // scenario: Device never appears
		synctest.Test(t, func(t *testing.T) {
			c := &iaFakeClient{sessions: iaSessions("10.0.0.1:3260")}
			e := iaNew(t, c, func(string, int) bool { return false }, nil)
			start := time.Now()
			_, err := e.att.Stage(context.Background(), iaReq(iaCtx("10.0.0.1:3260"), nil))
			iaCode(t, err, codes.Unknown, "unable to attach any iscsi devices")
			if want := []string{"hit timeout waiting for device node to appear: " + path}; !slices.Equal(e.h.Log.Warns(), want) {
				t.Errorf("Stage() warnings = %q, want %q", e.h.Log.Warns(), want)
			}
			// checks at t = 0, 2, ..., 32 s, then the 2 s settle
			if e.fs.seen[path] != 17 || time.Since(start) != 34*time.Second {
				t.Errorf("Stage() made %d checks in %v, want 17 in 34s", e.fs.seen[path], time.Since(start))
			}
		})
	})
	t.Run("cancelled while waiting", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			time.AfterFunc(time.Second, cancel)
			c := &iaFakeClient{sessions: iaSessions("10.0.0.1:3260")}
			e := iaNew(t, c, func(string, int) bool { return false }, nil)
			if _, err := e.att.Stage(ctx, iaReq(iaCtx("10.0.0.1:3260"), nil)); !errors.Is(err, context.Canceled) {
				t.Errorf("Stage() error = %v, want context.Canceled", err)
			}
		})
	})
}

func TestISCSIDeviceCollection(t *testing.T) {
	two := func() map[string]string {
		vc := iaCtx("10.0.0.1:3260")
		vc["portals"] = "10.0.0.2:3260"
		return vc
	}
	dev1, dev2 := iaDevice("10.0.0.1:3260", "iqn.x:v1", "0"), iaDevice("10.0.0.2:3260", "iqn.x:v1", "0")
	t.Run("One of two portals failed", func(t *testing.T) { // scenario: One of two portals failed
		synctest.Test(t, func(t *testing.T) {
			c := &iaFakeClient{sessions: iaSessions("10.0.0.1:3260", "10.0.0.2:3260")}
			e := iaNew(t, c, func(p string, _ int) bool { return p == dev1 }, map[string][]string{"dm-0": {"sdb", "sdc"}}, iaRealpath(dev1, "/dev/sdb"))
			res, err := e.att.Stage(context.Background(), iaReq(two(), nil))
			if err != nil || res.Device != "/dev/dm-0" {
				t.Fatalf("Stage() = %+v, %v, want /dev/dm-0, nil", res, err)
			}
			warns := e.h.Log.Warns()
			if len(warns) != 2 || warns[1] != "failed to attach all iscsi devices/targets/portals" {
				t.Errorf("Stage() warnings = %q, want the timeout then the partial attach warning", warns)
			}
		})
	})
	t.Run("duplicate devices are dropped", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			c := &iaFakeClient{sessions: iaSessions("10.0.0.1:3260", "10.0.0.2:3260")}
			e := iaNew(t, c, iaAlways, map[string][]string{"dm-0": {"sdb"}}, iaRealpath(dev1, "/dev/sdb"), iaRealpath(dev2, "/dev/sdb"))
			res, err := e.att.Stage(context.Background(), iaReq(two(), nil))
			if err != nil || res.Device != "/dev/dm-0" {
				t.Fatalf("Stage() = %+v, %v, want /dev/dm-0, nil", res, err)
			}
			if !slices.Equal(e.h.Log.Warns(), []string{"failed to attach all iscsi devices/targets/portals"}) {
				t.Errorf("Stage() warnings = %q, want the partial attach warning", e.h.Log.Warns())
			}
		})
	})
}

func TestISCSIMultipathSelection(t *testing.T) {
	dev1, dev2 := iaDevice("10.0.0.1:3260", "iqn.x:v1", "0"), iaDevice("10.0.0.2:3260", "iqn.x:v1", "0")
	twoCtx := iaCtx("10.0.0.1:3260")
	twoCtx["portals"] = "10.0.0.2:3260"
	tests := []struct {
		name    string
		vc      map[string]string
		dm      map[string][]string
		script  []command.Expectation
		want    string
		wantErr string
	}{
		{"Two portals", twoCtx, map[string][]string{"dm-0": {"sdb", "sdc"}},
			[]command.Expectation{iaRealpath(dev1, "/dev/sdb"), iaRealpath(dev2, "/dev/sdc")}, "/dev/dm-0", ""},
		{"Single portal already under multipath", iaCtx("10.0.0.1:3260"), map[string][]string{"dm-1": {"sdb"}},
			[]command.Expectation{iaRealpath(dev1, "/dev/sdb")}, "/dev/dm-1", ""},
		{"Single plain device", iaCtx("10.0.0.1:3260"), nil,
			[]command.Expectation{iaRealpath(dev1, "/dev/sdb")}, "/dev/sdb", ""},
		{"No multipath device", twoCtx, map[string][]string{"dm-0": {"sdx"}},
			[]command.Expectation{iaRealpath(dev1, "/dev/sdb"), iaRealpath(dev2, "/dev/sdc")}, "", "failed to discover multipath device"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) { // scenario: Multipath device selection
			synctest.Test(t, func(t *testing.T) {
				c := &iaFakeClient{sessions: iaSessions("10.0.0.1:3260", "10.0.0.2:3260")}
				e := iaNew(t, c, iaAlways, tc.dm, tc.script...)
				res, err := e.att.Stage(context.Background(), iaReq(tc.vc, nil))
				if tc.wantErr != "" {
					iaCode(t, err, codes.Unknown, tc.wantErr)
					return
				}
				// scenario: Stage result
				if want := (StageResult{Device: tc.want, BlockDevice: true}); err != nil || !cmp.Equal(res, want) {
					t.Errorf("Stage() = %+v, %v, want %+v, nil", res, err, want)
				}
			})
		})
	}
}
