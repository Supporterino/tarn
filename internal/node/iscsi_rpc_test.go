package node

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"testing/synctest"
	"time"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/testing/protocmp"

	"github.com/Supporterino/tarn/internal/command"
	"github.com/Supporterino/tarn/internal/filesystem"
	"github.com/Supporterino/tarn/internal/iscsi"
)

// These tests drive the Node RPCs of an iSCSI volume through a real iscsi.Client, mounter and
// filesystem over one strict, ordered command.Fake (spec node-iscsi-attacher). Nothing is
// stubbed except PathExists of the by-path device, which os.Stat cannot see on darwin.

const (
	rpcIQN    = "iqn.x:v1"
	rpcPortal = "10.0.0.1:3260"
	rpcByPath = "/dev/disk/by-path/ip-10.0.0.1:3260-iscsi-iqn.x:v1-lun-0"
	// rpcSessPortal is the persistent portal of the session, as the detacher passes it to iscsiadm.
	rpcSessPortal = "10.0.0.1:3260,1"
	rpcSkipLine   = "skipping iscsi logout, session iqn.x:v1 10.0.0.1:3260,1 still in use by sdc"
)

// rpcFS overrides PathExists for the by-path device nodes; everything else is the real
// filesystem, because staging and target paths are real temporary directories.
type rpcFS struct {
	Filesystem
	byPath map[string]bool
}

func (f *rpcFS) PathExists(p string) (bool, error) {
	if v, ok := f.byPath[p]; ok {
		return v, nil
	}
	return f.Filesystem.PathExists(p)
}

// rpcService returns a Service with the real iscsi attacher and detacher over a fresh host.
// opts may change the filesystem options after the empty mapper and sys trees are set.
func rpcService(t *testing.T, opts ...func(*filesystem.Options)) (*host, *Service) {
	t.Helper()
	dev := fstest.MapFS{"mapper": &fstest.MapFile{Mode: fs.ModeDir}}
	h := newHost(t, append([]func(*filesystem.Options){func(o *filesystem.Options) {
		o.Dev, o.Sys = dev, fstest.MapFS{}
	}}, opts...)...)
	cli := iscsi.New(iscsi.Options{
		Runner: h.Fake, Logger: h.Log.Logger(),
		LookupHost: func(context.Context, string) ([]string, error) { return nil, errors.New("no dns in tests") },
	})
	afs := &rpcFS{Filesystem: h.FS, byPath: map[string]bool{rpcByPath: true}}
	att, err := NewISCSIAttacher(ISCSIOptions{Client: cli, Filesystem: afs, Mounter: h.M, Logger: h.Log.Logger()})
	if err != nil {
		t.Fatal(err)
	}
	det, err := NewISCSIDetacher(ISCSIOptions{Client: cli, Filesystem: h.FS, Mounter: h.M, Logger: h.Log.Logger()})
	if err != nil {
		t.Fatal(err)
	}
	s := newTestService(t, h, newTestBase(t, "", "1.5.0", nil, nil), func(o *Options) {
		o.Attachers = append(FileAttachers(), att)
		o.Detachers = map[string]BlockDetacher{"iscsi": det}
	})
	return h, s
}

func rpcVolumeContext() map[string]string {
	return map[string]string{"node_attach_driver": "iscsi", "portal": rpcPortal, "iqn": rpcIQN, "lun": "0"}
}

// rpcFixture returns an iscsi testdata file without its leading comment line.
func rpcFixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "iscsi", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	_, body, _ := strings.Cut(string(b), "\n")
	return body
}

// rpcIscsiadm expects iscsiadm with args.
func rpcIscsiadm(res command.Result, args ...string) command.Expectation {
	return command.Expectation{Argv: append([]string{"iscsiadm"}, args...), Result: res}
}

var rpcNode = []string{"-m", "node", "-T", rpcIQN, "-p", rpcPortal}

// rpcNodeDB is the node database entry creation: new, then one update per attribute (name, value).
func rpcNodeDB(attrs ...[2]string) []command.Expectation {
	e := []command.Expectation{rpcIscsiadm(command.Result{}, append(slices.Clone(rpcNode), "-o", "new")...)}
	for _, a := range attrs {
		e = append(e, rpcIscsiadm(command.Result{}, append(slices.Clone(rpcNode), "-o", "update", "--name", a[0], "--value", a[1])...))
	}
	return e
}

var rpcStartup = [2]string{"node.startup", "manual"}

// rpcAttach is everything the attacher runs for the single portal: node entry, login, session
// lookup, rescan and the realpath of the by-path device.
func rpcAttach(login command.Result, attrs ...[2]string) []command.Expectation {
	return slices.Concat(
		rpcNodeDB(append([][2]string{rpcStartup}, attrs...)...),
		[]command.Expectation{
			rpcIscsiadm(login, append(slices.Clone(rpcNode), "-l")...),
			rpcIscsiadm(command.Result{Stdout: []byte("tcp: [3] 10.0.0.1:3260,1 iqn.x:v1 (non-flash)\n")}, "-m", "session"),
			rpcIscsiadm(command.Result{}, "-m", "session", "-r", "3", "--rescan"),
			realpathTo(rpcByPath, "/dev/sdb"),
		})
}

// rpcMountStage is the block-device mount path of 1.6 for /dev/sdb: first stage formats, a
// re-stage finds the device mounted at staging.
func rpcMountStage(staging string, first, mounted bool) []command.Expectation {
	p := bdPlan{
		dev: "/dev/sdb", staging: staging, lsblkFsType: "ext4", blkidType: "ext4", mountedAt: notFound,
		mount: bdArgv("mount", "-t", "ext4", "-o", "defaults", "/dev/sdb", staging),
		grow:  bdArgv("resize2fs", "/dev/sdb"),
	}
	if first {
		p.lsblkFsType, p.format = "", bdArgv("mkfs.ext4", "-m", "0", "/dev/sdb")
	}
	if mounted {
		p.mountedAt, p.mount = mountJSON("/dev/sdb", staging, "ext4"), nil
	}
	return bdWhole(p)
}

func rpcStage(s *Service, staging string, vcap *csi.VolumeCapability, secrets map[string]string) error {
	_, err := s.NodeStageVolume(context.Background(), stageReq(staging, vcap, rpcVolumeContext(), secrets))
	return err
}

// rpcCalls returns the argv of every command the Fake saw, each joined by spaces.
func rpcCalls(h *host) []string {
	var out []string
	for _, c := range h.Fake.Calls() {
		out = append(out, strings.Join(append([]string{c.Cmd.Name}, c.Cmd.Args...), " "))
	}
	return out
}

func rpcRan(h *host, prefix string) bool {
	return slices.ContainsFunc(rpcCalls(h), func(c string) bool { return strings.HasPrefix(c, prefix) })
}

func TestISCSIRPCStage(t *testing.T) { // scenario: Stage result
	t.Run("Mount access, first stage", func(t *testing.T) { // scenario: Mount access, first stage
		synctest.Test(t, func(t *testing.T) {
			staging := t.TempDir()
			h, s := rpcService(t)
			h.Fake.Expect(slices.Concat(rpcAttach(command.Result{}), rpcMountStage(staging, true, false))...)
			start := time.Now()
			if err := rpcStage(s, staging, mountCap(""), nil); err != nil {
				t.Fatalf("NodeStageVolume() error = %v, want nil", err)
			}
			if d := time.Since(start); d < 2*time.Second {
				t.Errorf("NodeStageVolume() took %v, want >= 2s for the settle wait", d)
			}
			for _, want := range []string{"mkfs.ext4 -m 0 /dev/sdb", "mount -t ext4 -o defaults /dev/sdb " + staging} {
				if !slices.Contains(rpcCalls(h), want) {
					t.Errorf("NodeStageVolume() did not run %q", want)
				}
			}
		})
	})
	t.Run("Block access", func(t *testing.T) { // scenario: Block access
		synctest.Test(t, func(t *testing.T) {
			staging := t.TempDir()
			bp := staging + "/block_device"
			h, s := rpcService(t)
			h.Fake.Expect(slices.Concat(rpcAttach(command.Result{}), []command.Expectation{
				findmntSourceAt("dev", bp, notFound),
				ex("touch", bp),
				ex("mount", "--bind", "-o", "defaults", "/dev/sdb", bp),
			})...)
			if err := rpcStage(s, staging, blockCap(), nil); err != nil {
				t.Fatalf("NodeStageVolume() error = %v, want nil", err)
			}
			if rpcRan(h, "mkfs") {
				t.Error("NodeStageVolume() ran mkfs for block access, want none")
			}
		})
	})
	t.Run("Re-stage is idempotent", func(t *testing.T) { // scenario: Re-stage is idempotent
		synctest.Test(t, func(t *testing.T) {
			staging := t.TempDir()
			h, s := rpcService(t)
			h.Fake.Expect(slices.Concat(rpcAttach(exit(15, "iscsiadm: default: 1 session requested, but 1 already present.")),
				rpcMountStage(staging, false, true))...)
			if err := rpcStage(s, staging, mountCap(""), nil); err != nil {
				t.Fatalf("NodeStageVolume() error = %v, want nil", err)
			}
			for _, prog := range []string{"mkfs", "fsck", "mount "} {
				if rpcRan(h, prog) {
					t.Errorf("NodeStageVolume() ran %q on a staged volume, want none", prog)
				}
			}
		})
	})
}

// rpcUnstageLead is the Service side of unstaging a mount-staged /dev/sdb up to and including
// the umount and the device-mapper check that precedes the detacher.
func rpcUnstageLead(staging string) []command.Expectation {
	m := mountJSON("/dev/sdb", staging, "ext4")
	return []command.Expectation{
		findmntMountpoint(staging+"/block_device", notFound),
		findmntMountpoint(staging, m),
		findmntMountpoint(staging, m),                              // GetMountPointDevice
		realpathEx("/dev/sdb", "/dev/sdb"), lsblkAllEx("/dev/sdb"), // IsBlockDevice
		realpathEx("/dev/sdb", "/dev/sdb"), lsblkOneEx("/dev/sdb", "iscsi"), // GetBlockDevice
		findmntMountpoint(staging, m),
		ex("umount", staging),
		realpathEx("/dev/sdb", "/dev/sdb"), lsblkAllEx("/dev/sdb"), realpathEx("/dev/sdb", "/dev/sdb"), // IsDeviceMapperDevice
	}
}

// rpcDetachLead is what Detach runs before it reads the sessions: DeviceIsIscsi and
// GetBlockDeviceParent (one lsblk lookup each), then the session list with -P 3.
func rpcDetachLead(sessions string) []command.Expectation {
	return []command.Expectation{
		realpathEx("/dev/sdb", "/dev/sdb"), lsblkOneEx("/dev/sdb", "iscsi"),
		realpathEx("/dev/sdb", "/dev/sdb"), lsblkOneEx("/dev/sdb", "iscsi"),
		rpcIscsiadm(command.Result{Stdout: []byte(sessions)}, "-m", "session", "-P", "3"),
	}
}

func rpcUnstage(s *Service, staging string) error {
	_, err := s.NodeUnstageVolume(context.Background(), &csi.NodeUnstageVolumeRequest{VolumeId: "v1", StagingTargetPath: staging})
	return err
}

func TestISCSIRPCUnstage(t *testing.T) {
	t.Run("Single-LUN logout", func(t *testing.T) { // scenario: Single-LUN logout
		synctest.Test(t, func(t *testing.T) {
			staging := t.TempDir()
			h, s := rpcService(t)
			h.Fake.Expect(slices.Concat(
				rpcUnstageLead(staging),
				rpcDetachLead(rpcFixture(t, "session-P3.txt")),
				[]command.Expectation{
					rpcIscsiadm(command.Result{}, "-m", "node", "-T", rpcIQN, "-p", rpcSessPortal, "-u"),
					rpcIscsiadm(command.Result{}, "-m", "node", "-T", rpcIQN, "-p", rpcSessPortal, "-o", "delete"),
					ex("rmdir", staging),
				})...)
			if err := rpcUnstage(s, staging); err != nil {
				t.Fatalf("NodeUnstageVolume() error = %v, want nil", err)
			}
			if h.Log.Contains("skipping iscsi logout") {
				t.Error("NodeUnstageVolume() skipped the logout of a single-LUN session")
			}
		})
	})
	t.Run("Logout skipped while a sibling LUN is in use", func(t *testing.T) { // scenario: Sibling filesystem mount; scenario: Staging removed while skipping
		synctest.Test(t, func(t *testing.T) {
			staging := t.TempDir()
			h, s := rpcService(t)
			h.Fake.Expect(slices.Concat(
				rpcUnstageLead(staging),
				rpcDetachLead(rpcFixture(t, "session-P3-two-luns.txt")),
				[]command.Expectation{
					realpathEx("/dev/sdc", "/dev/sdc"), lsblkOneEx("/dev/sdc", "iscsi"), // GetBlockDevice(sdc)
					realpathEx("/dev/sdc", "/dev/sdc"), // DeviceIsMounted(sdc)
					{Argv: append([]string{"findmnt", "--source", "/dev/sdc"}, findmntTail...), Result: mountJSON("/dev/sdc", "/mnt/other", "ext4")},
					ex("rmdir", staging),
				})...)
			if err := rpcUnstage(s, staging); err != nil {
				t.Fatalf("NodeUnstageVolume() error = %v, want nil", err)
			}
			if !h.Log.Contains(rpcSkipLine) {
				t.Errorf("NodeUnstageVolume() logged %v, want an info line %q", h.Log.Records(), rpcSkipLine)
			}
			calls := rpcCalls(h)
			if got, want := calls[len(calls)-1], "rmdir "+staging; got != want {
				t.Errorf("last command = %q, want %q", got, want)
			}
			for _, c := range calls {
				if strings.HasPrefix(c, "iscsiadm -m node") {
					t.Errorf("NodeUnstageVolume() ran %q, want no logout or delete", c)
				}
			}
		})
	})
}

func TestISCSIRPCBlockPublish(t *testing.T) { // scenario: Block publish
	const staging = "/stage/v1"
	dir := t.TempDir()
	target := dir + "/v1"
	bp := staging + "/block_device"
	h, s := rpcService(t)
	h.Fake.Expect(
		exRes(command.Result{Stdout: []byte(dir + "\n")}, "dirname", target),
		ex("touch", target),
		findmntMountpoint(bp, mountJSON("dev[/sdb]", bp, "devtmpfs")),
		findmntMountpoint(target, notFound),
		ex("mount", "--bind", "-o", "defaults,ro", bp, target),
	)
	if _, err := publish(s, staging, target, blockCap(), true, rpcVolumeContext()); err != nil {
		t.Errorf("NodePublishVolume() error = %v, want nil", err)
	}
}

func TestISCSIRPCBlockStats(t *testing.T) { // scenario: Block stats
	// The volume path is a directory holding block_device, as upstream (and stats_test.go) reads it.
	vp := t.TempDir()
	bp := filepath.Join(vp, "block_device")
	if err := os.WriteFile(bp, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	h, s := rpcService(t)
	h.Fake.Expect(slices.Concat(bindChecksBlock(vp, "/dev/sdb"), []command.Expectation{
		realpathTo(bp, "/dev/sdb"),
		{Argv: []string{"lsblk", "-a", "-b", "-J", "-O", "/dev/sdb"}, Result: lsblkJSON("/dev/sdb", 10737418240, "", "iscsi")},
	})...)
	got, err := s.NodeGetVolumeStats(context.Background(), &csi.NodeGetVolumeStatsRequest{VolumeId: "v1", VolumePath: vp})
	if err != nil {
		t.Fatalf("NodeGetVolumeStats() error = %v, want nil", err)
	}
	want := []*csi.VolumeUsage{{Total: 10737418240, Unit: csi.VolumeUsage_BYTES}}
	if diff := cmp.Diff(want, got.GetUsage(), protocmp.Transform()); diff != "" {
		t.Errorf("NodeGetVolumeStats() usage mismatch (-want +got):\n%s", diff)
	}
}

func TestISCSIRPCMultipathExpand(t *testing.T) { // scenario: Multipath expand
	const vp, dm = "/v/mount", "/dev/dm-0"
	synctest.Test(t, func(t *testing.T) {
		sys := fstest.MapFS{
			"block/dm-0/slaves/sdb":   &fstest.MapFile{},
			"block/dm-0/slaves/sdc":   &fstest.MapFile{},
			"block/sdb/device/rescan": &fstest.MapFile{},
			"block/sdc/device/rescan": &fstest.MapFile{},
		}
		h, s := rpcService(t, func(o *filesystem.Options) { o.Sys = sys })
		plain := func(d string) []command.Expectation { // RescanDevice of a plain disk
			return slices.Concat(isBlockCmds(d), []command.Expectation{realpathTo(d, d)})
		}
		h.Fake.Expect(slices.Concat(
			bindChecksMount(vp, dm, "ext4"),
			[]command.Expectation{findmntMountpoint(vp, mountJSON(dm, vp, "ext4"))},
			blockDeviceCmds(dm, 1, "ext4"), // DeviceIsFormatted
			isBlockCmds(dm),
			isBlockCmds(dm), []command.Expectation{realpathTo(dm, dm)}, // IsDeviceMapperDevice
			blockDeviceCmds(dm, 1, "ext4"), // slaves
			plain("/dev/sdb"), plain("/dev/sdc"),
			plain(dm), []command.Expectation{ex("multipath", "-r", dm)},
			[]command.Expectation{
				{Argv: []string{"blkid", "-p", "-o", "export", dm}, Result: ok("TYPE=ext4\n")},
				ex("resize2fs", dm),
				findmntExtra(vp, []string{"size"}, mountSizes(dm, vp, "ext4", `"size":21474836480`)),
			})...)
		start := time.Now()
		got, err := s.NodeExpandVolume(context.Background(), &csi.NodeExpandVolumeRequest{VolumeId: "v1", VolumePath: vp})
		if err != nil || got.GetCapacityBytes() != 21474836480 {
			t.Fatalf("NodeExpandVolume() = %v, %v, want 21474836480, nil", got, err)
		}
		if d := time.Since(start); d < 2*time.Second {
			t.Errorf("NodeExpandVolume() took %v, want >= 2s", d)
		}
		wantWrites := []string{"block/sdb/device/rescan=1", "block/sdc/device/rescan=1"}
		if w := h.SysWrites(); !slices.Equal(w, wantWrites) {
			t.Errorf("SysWrites() = %v, want %v", w, wantWrites)
		}
		if rpcRan(h, "iscsiadm") {
			t.Errorf("NodeExpandVolume() ran iscsiadm: %v", rpcCalls(h))
		}
	})
}

// rpcLeaks returns the log records that contain secret, in the message or the attributes.
func rpcLeaks(h *host, secret string) []logRec {
	var out []logRec
	for _, r := range h.Log.Records() {
		if strings.Contains(r.Message, secret) || strings.Contains(r.Attrs, secret) {
			out = append(out, r)
		}
	}
	return out
}

func TestISCSIRPCCHAPSecrets(t *testing.T) { // scenario: Failed CHAP update
	const secret = "s3cret"
	chap := [2]string{"node.session.auth.authmethod", "CHAP"}
	pass := [2]string{"node.session.auth.password", secret}
	secrets := map[string]string{
		"node-db.node.session.auth.authmethod": "CHAP",
		"node-db.node.session.auth.password":   secret,
	}
	passwordLine := "--name node.session.auth.password --value redacted"

	t.Run("Failed CHAP update", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			staging := t.TempDir()
			h, s := rpcService(t)
			var exps []command.Expectation
			for range iscsiNodeDBAttempts { // every attempt re-runs new and the earlier updates
				round := rpcNodeDB(rpcStartup, chap, pass)
				round[len(round)-1].Result = exit(7, "iscsiadm: invalid value "+secret)
				exps = append(exps, round...)
			}
			h.Fake.Expect(exps...)
			err := rpcStage(s, staging, mountCap(""), secrets)
			if err == nil {
				t.Fatal("NodeStageVolume() error = nil, want the failed update")
			}
			if strings.Contains(err.Error(), secret) || !strings.Contains(err.Error(), "redacted") {
				t.Errorf("NodeStageVolume() error = %q, want it to hold redacted and not the password", err)
			}
			if leaks := rpcLeaks(h, secret); len(leaks) != 0 {
				t.Errorf("log records leak the password: %v", leaks)
			}
			if !h.Log.Contains(passwordLine) {
				t.Errorf("no log record contains %q, want the redacted iscsiadm line", passwordLine)
			}
		})
	})
	t.Run("Successful stage with a CHAP password", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			staging := t.TempDir()
			h, s := rpcService(t)
			h.Fake.Expect(slices.Concat(rpcAttach(command.Result{}, chap, pass), rpcMountStage(staging, true, false))...)
			if err := rpcStage(s, staging, mountCap(""), secrets); err != nil {
				t.Fatalf("NodeStageVolume() error = %v, want nil", err)
			}
			if leaks := rpcLeaks(h, secret); len(leaks) != 0 {
				t.Errorf("log records leak the password: %v", leaks)
			}
			if !h.Log.Contains(passwordLine) {
				t.Errorf("no log record contains %q, want the redacted iscsiadm line", passwordLine)
			}
		})
	})
}
