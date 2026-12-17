package node

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/Supporterino/tarn/internal/filesystem"
	"github.com/Supporterino/tarn/internal/iscsi"
	"github.com/Supporterino/tarn/internal/mounter"
)

const (
	detTarget = "iqn.x:v1"
	detPortal = "10.0.0.1:3260,1"
)

// detHost scripts the filesystem and mounter answers the detacher asks, and records each call.
// Embedding the strict real host makes every other method fail the test.
type detHost struct {
	Filesystem
	Mounter

	notISCSI map[string]bool
	parts    map[string][]string // sibling name -> partition names
	holders  map[string][]string // by device path
	slaves   map[string]string   // slave path -> dm path
	mounted  map[string]bool     // device path -> mounted
	mounts   []mounter.MountDetails
	calls    []string

	blockDeviceErr map[string]error // sibling name -> GetBlockDevice failure
}

func newDetHost(t *testing.T) *detHost {
	t.Helper()
	h := newHost(t)
	return &detHost{Filesystem: h.FS, Mounter: h.M}
}

func (h *detHost) count(prefix string) int {
	n := 0
	for _, c := range h.calls {
		if strings.HasPrefix(c, prefix) {
			n++
		}
	}
	return n
}

func (h *detHost) DeviceIsIscsi(_ context.Context, dev string) (bool, error) {
	h.calls = append(h.calls, "iscsi "+dev)
	return !h.notISCSI[dev], nil
}

func (h *detHost) GetBlockDevice(_ context.Context, dev string) (filesystem.BlockDevice, error) {
	h.calls = append(h.calls, "blockdevice "+dev)
	name := strings.TrimPrefix(dev, "/dev/")
	if err := h.blockDeviceErr[name]; err != nil {
		return filesystem.BlockDevice{}, err
	}
	bd := filesystem.BlockDevice{Name: name, Type: "disk"}
	for _, p := range h.parts[name] {
		bd.Children = append(bd.Children, filesystem.BlockDevice{Name: p, Type: "part"})
	}
	return bd, nil
}

func (h *detHost) GetBlockDeviceParent(_ context.Context, dev string) (filesystem.BlockDevice, error) {
	h.calls = append(h.calls, "parent "+dev)
	return filesystem.BlockDevice{Name: strings.TrimPrefix(dev, "/dev/")}, nil
}

func (h *detHost) GetDeviceHolders(_ context.Context, dev string) ([]string, error) {
	h.calls = append(h.calls, "holders "+dev)
	return h.holders[dev], nil
}

func (h *detHost) GetDeviceMapperDeviceFromSlaves(_ context.Context, slaves []string, _ bool) (string, error) {
	h.calls = append(h.calls, "dm "+strings.Join(slaves, ","))
	return h.slaves[slaves[0]], nil
}

func (h *detHost) DeviceIsMounted(_ context.Context, dev string) (bool, error) {
	h.calls = append(h.calls, "mounted "+dev)
	return h.mounted[dev], nil
}

func (h *detHost) ListMounts(context.Context) ([]mounter.MountDetails, error) {
	h.calls = append(h.calls, "listmounts")
	return h.mounts, nil
}

// detClient is an ISCSIClient that serves sessions and records Logout and DeleteNodeDBEntry.
type detClient struct {
	*iaFakeClient
	sessions  []iscsi.SessionDetails
	logoutErr error
	calls     []string
	logouts   []time.Time
}

func (c *detClient) GetSessionsDetails(context.Context) ([]iscsi.SessionDetails, error) {
	return c.sessions, nil
}

func (c *detClient) Logout(_ context.Context, iqn string, portals []string) error {
	c.calls = append(c.calls, "logout "+iqn+" "+strings.Join(portals, ","))
	c.logouts = append(c.logouts, time.Now())
	return c.logoutErr
}

func (c *detClient) DeleteNodeDBEntry(_ context.Context, iqn, portal string) error {
	c.calls = append(c.calls, "delete "+iqn+" "+portal)
	return nil
}

func detSession(target, portal string, disks ...string) iscsi.SessionDetails {
	var devs []iscsi.SCSIDevice
	for i, d := range disks {
		devs = append(devs, iscsi.SCSIDevice{LUN: string(rune('0' + i)), AttachedSCSIDisk: d})
	}
	return iscsi.SessionDetails{
		Fields: map[string]string{"target": target, "persistent_portal": portal},
		Host:   &iscsi.SCSIHost{Devices: devs},
	}
}

var (
	detLogout = []string{"logout " + detTarget + " " + detPortal, "delete " + detTarget + " " + detPortal}
	detSkip   = "skipping iscsi logout, session iqn.x:v1 10.0.0.1:3260,1 still in use by "
)

// detRun detaches /dev/<name> for each name in order and returns the logger and client.
func detRun(t *testing.T, h *detHost, sessions []iscsi.SessionDetails, names ...string) (*capture, *detClient) {
	t.Helper()
	log := newCapture()
	c := &detClient{iaFakeClient: &iaFakeClient{}, sessions: sessions}
	d, err := NewISCSIDetacher(ISCSIOptions{Client: c, Filesystem: h, Mounter: h, Logger: log.Logger()})
	if err != nil {
		t.Fatalf("NewISCSIDetacher: %v", err)
	}
	for _, n := range names {
		handled, err := d.Detach(t.Context(), filesystem.BlockDevice{Path: "/dev/" + n, Tran: "iscsi"})
		if err != nil || handled {
			t.Errorf("Detach(%s) = %v, %v, want false, nil", n, handled, err)
		}
	}
	return log, c
}

func TestDetachISCSIConstruction(t *testing.T) {
	h := newDetHost(t)
	c := &iaFakeClient{}
	for _, tc := range []struct {
		field string
		o     ISCSIOptions
	}{
		{"Client", ISCSIOptions{Filesystem: h, Mounter: h}},
		{"Filesystem", ISCSIOptions{Client: c, Mounter: h}},
		{"Mounter", ISCSIOptions{Client: c, Filesystem: h}},
	} {
		if _, err := NewISCSIDetacher(tc.o); err == nil || !strings.Contains(err.Error(), tc.field) {
			t.Errorf("NewISCSIDetacher without %s: err = %v, want it to name the field", tc.field, err)
		}
	}
	if _, err := NewISCSIDetacher(ISCSIOptions{Client: c, Filesystem: h, Mounter: h}); err != nil {
		t.Errorf("NewISCSIDetacher with nil Logger: %v", err)
	}
}

func TestDetachISCSI(t *testing.T) {
	two := []iscsi.SessionDetails{detSession(detTarget, detPortal, "sdb", "sdc")}
	tests := []struct {
		name     string
		host     func(h *detHost)
		sessions []iscsi.SessionDetails
		want     []string // client calls
		skipped  string   // sibling named by the skip line, "" for none
	}{
		{
			name:     "single LUN logout", // scenario: Single-LUN logout
			sessions: []iscsi.SessionDetails{detSession(detTarget, detPortal, "sdb")},
			want:     detLogout,
		},
		{
			name:     "other session is left alone",
			sessions: []iscsi.SessionDetails{detSession("iqn.x:other", "10.0.0.9:3260,1", "sdd"), detSession(detTarget, detPortal, "sdb")},
			want:     detLogout,
		},
		{
			name:     "sibling present but idle", // scenario: Sibling present but idle
			sessions: two,
			want:     detLogout,
		},
		{
			name:     "sibling filesystem mount",
			host:     func(h *detHost) { h.mounted = map[string]bool{"/dev/sdc": true} },
			sessions: two,
			skipped:  "sdc",
		},
		{
			name: "sibling mounted through its dm device",
			host: func(h *detHost) {
				h.slaves = map[string]string{"/dev/sdc": "/dev/dm-1"}
				h.mounted = map[string]bool{"/dev/dm-1": true}
			},
			sessions: two,
			skipped:  "sdc",
		},
		{
			name: "sibling block bind mount",
			host: func(h *detHost) {
				h.mounts = []mounter.MountDetails{
					{Source: "/dev/sda1", Target: "/"},
					{Source: "udev[/sdc]", Target: "/var/lib/kubelet/plugins/kubernetes.io/csi/staging/v2/block_device"},
				}
			},
			sessions: two,
			skipped:  "sdc",
		},
		{
			name: "sibling via multipath dm holder",
			host: func(h *detHost) {
				h.holders = map[string][]string{"/dev/sdb": {"/dev/dm-0"}, "/dev/sdc": {"/dev/dm-1"}}
			},
			sessions: two,
			skipped:  "sdc",
		},
		{
			name: "sibling partition mounted", // scenario: Sibling partition mounted
			host: func(h *detHost) {
				h.parts = map[string][]string{"sdc": {"sdc1", "sdc2"}}
				h.mounted = map[string]bool{"/dev/sdc2": true}
			},
			sessions: two,
			skipped:  "sdc",
		},
		{
			name: "sibling partition block bind mount", // scenario: Sibling partition block bind mount
			host: func(h *detHost) {
				h.parts = map[string][]string{"sdc": {"sdc1"}}
				h.mounts = []mounter.MountDetails{{Source: "udev[/sdc1]", Target: "/staging/block_device"}}
			},
			sessions: two,
			skipped:  "sdc",
		},
		{
			name: "sibling partition held by a dm device", // scenario: Sibling partition held by a dm device
			host: func(h *detHost) {
				h.parts = map[string][]string{"sdc": {"sdc1"}}
				h.holders = map[string][]string{"/dev/sdb": {"/dev/dm-0"}, "/dev/sdc1": {"/dev/dm-2"}}
			},
			sessions: two,
			skipped:  "sdc",
		},
		{
			name: "sibling partitions idle",
			host: func(h *detHost) {
				h.parts = map[string][]string{"sdc": {"sdc1"}}
				h.mounts = []mounter.MountDetails{{Source: "udev[/sdc10]", Target: "/x"}}
			},
			sessions: two,
			want:     detLogout,
		},
		{
			name: "own dm holder excluded", // scenario: Own dm device excluded
			host: func(h *detHost) {
				h.holders = map[string][]string{"/dev/sdb": {"/dev/dm-0"}, "/dev/sdc": {"/dev/dm-0"}}
			},
			sessions: two,
			want:     detLogout,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) { // scenario: iSCSI detacher session match, Last-user logout rule
			synctest.Test(t, func(t *testing.T) {
				h := newDetHost(t)
				if tc.host != nil {
					tc.host(h)
				}
				log, c := detRun(t, h, tc.sessions, "sdb")
				if diff := cmp.Diff(tc.want, c.calls); diff != "" {
					t.Errorf("client calls (-want +got):\n%s", diff)
				}
				if tc.skipped != "" {
					if !log.Contains(detSkip + tc.skipped) {
						t.Errorf("log lacks %q: %v", detSkip+tc.skipped, log.Records())
					}
				} else if log.Contains("skipping iscsi logout") {
					t.Errorf("unexpected skip line: %v", log.Records())
				}
			})
		})
	}
}

func TestDetachISCSISiblingCheckFails(t *testing.T) { // scenario: Last-user logout rule
	synctest.Test(t, func(t *testing.T) {
		h := newDetHost(t)
		h.blockDeviceErr = map[string]error{"Id": errors.New("lsblk: not a block device")}
		sess := []iscsi.SessionDetails{detSession(detTarget, detPortal, "sdb", "Id")}
		log, c := detRun(t, h, sess, "sdb")
		if len(c.calls) != 0 {
			t.Errorf("client calls = %v, want none (session kept)", c.calls)
		}
		if !log.Contains(detSkip + "Id") {
			t.Errorf("log lacks %q: %v", detSkip+"Id", log.Records())
		}
	})
}

func TestDetachISCSINotISCSI(t *testing.T) { // scenario: iSCSI detacher session match
	synctest.Test(t, func(t *testing.T) {
		h := newDetHost(t)
		h.notISCSI = map[string]bool{"/dev/sdb": true}
		_, c := detRun(t, h, []iscsi.SessionDetails{detSession(detTarget, detPortal, "sdb")}, "sdb")
		if len(c.calls) != 0 || h.count("parent") != 0 {
			t.Errorf("non-iscsi device: client calls %v, host calls %v, want none", c.calls, h.calls)
		}
	})
}

func TestDetachISCSINoSiblingRunsNoCheck(t *testing.T) { // scenario: Last-user logout rule; scenario: No sibling (upstream path)
	synctest.Test(t, func(t *testing.T) {
		h := newDetHost(t)
		detRun(t, h, []iscsi.SessionDetails{detSession(detTarget, detPortal, "sdb")}, "sdb")
		want := []string{"iscsi /dev/sdb", "parent /dev/sdb"}
		if diff := cmp.Diff(want, h.calls); diff != "" {
			t.Errorf("host calls (-want +got):\n%s", diff)
		}
	})
}

func TestDetachISCSIMountTableReadOnce(t *testing.T) { // scenario: Sibling in use by a block bind mount
	synctest.Test(t, func(t *testing.T) {
		h := newDetHost(t)
		h.mounts = []mounter.MountDetails{{Source: "udev[/sdd]", Target: "/staging/block_device"}}
		sess := []iscsi.SessionDetails{detSession(detTarget, detPortal, "sdb", "sdc", "sdd")}
		log, c := detRun(t, h, sess, "sdb")
		if n := h.count("listmounts"); n != 1 {
			t.Errorf("ListMounts calls = %d, want 1", n)
		}
		if n := h.count("holders /dev/sdb"); n > 1 {
			t.Errorf("own GetDeviceHolders calls = %d, want at most 1", n)
		}
		if len(c.calls) != 0 || !log.Contains(detSkip+"sdd") {
			t.Errorf("client calls %v, log %v, want skip naming sdd", c.calls, log.Records())
		}
	})
}

func TestDetachISCSIMultipathTwoSessions(t *testing.T) { // scenario: iSCSI detacher session match; scenario: Multipath logs out every path
	synctest.Test(t, func(t *testing.T) {
		h := newDetHost(t)
		sess := []iscsi.SessionDetails{
			detSession("iqn.x:a", "10.0.0.1:3260,1", "sdb"),
			detSession("iqn.x:b", "10.0.0.2:3260,1", "sdc"),
		}
		_, c := detRun(t, h, sess, "sdb", "sdc")
		want := []string{
			"logout iqn.x:a 10.0.0.1:3260,1", "delete iqn.x:a 10.0.0.1:3260,1",
			"logout iqn.x:b 10.0.0.2:3260,1", "delete iqn.x:b 10.0.0.2:3260,1",
		}
		if diff := cmp.Diff(want, c.calls); diff != "" {
			t.Errorf("client calls (-want +got):\n%s", diff)
		}
	})
}

func TestDetachISCSILogoutAlwaysFails(t *testing.T) { // scenario: Logout and delete loops; scenario: Logout keeps failing
	synctest.Test(t, func(t *testing.T) {
		h := newDetHost(t)
		log := newCapture()
		c := &detClient{
			iaFakeClient: &iaFakeClient{},
			sessions:     []iscsi.SessionDetails{detSession(detTarget, detPortal, "sdb")},
			logoutErr:    errors.New("iscsiadm failed"),
		}
		d, err := NewISCSIDetacher(ISCSIOptions{Client: c, Filesystem: h, Mounter: h, Logger: log.Logger()})
		if err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		handled, err := d.Detach(t.Context(), filesystem.BlockDevice{Path: "/dev/sdb"})
		if handled || err != nil {
			t.Errorf("Detach = %v, %v, want false, nil", handled, err)
		}
		if n := len(c.logouts); n != 16 {
			t.Fatalf("Logout attempts = %d, want 16", n)
		}
		if got := time.Since(start); got != 32*time.Second {
			t.Errorf("Detach took %v, want 32s", got)
		}
		if last := c.calls[len(c.calls)-1]; last != detLogout[1] {
			t.Errorf("last client call = %q, want %q", last, detLogout[1])
		}
		if first, last := c.logouts[0].Sub(start), c.logouts[15].Sub(start); first != 0 || last != 30*time.Second {
			t.Errorf("first and last attempt at %v and %v, want 0s and 30s", first, last)
		}
		if slices.ContainsFunc(log.Records(), func(r logRec) bool { return r.Level > slog.LevelInfo }) {
			t.Errorf("give-up is not silent: %v", log.Records())
		}
	})
}

func TestDetachISCSIContextCancelled(t *testing.T) { // scenario: Logout and delete loops
	synctest.Test(t, func(t *testing.T) {
		h := newDetHost(t)
		c := &detClient{
			iaFakeClient: &iaFakeClient{},
			sessions:     []iscsi.SessionDetails{detSession(detTarget, detPortal, "sdb")},
			logoutErr:    errors.New("iscsiadm failed"),
		}
		d, err := NewISCSIDetacher(ISCSIOptions{Client: c, Filesystem: h, Mounter: h})
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		if _, err := d.Detach(ctx, filesystem.BlockDevice{Path: "/dev/sdb"}); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("Detach with expiring ctx: err = %v, want context.DeadlineExceeded", err)
		}
	})
}
