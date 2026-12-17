package node

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"github.com/google/go-cmp/cmp"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/testing/protocmp"

	"github.com/Supporterino/tarn/internal/command"
)

// Argv builders shared by the stats and expand tests; each returns the commands one host call
// runs, in order.

func ok(stdout string) command.Result { return command.Result{Stdout: []byte(stdout)} }

// realpathTo expects "realpath p" resolving to to.
func realpathTo(p, to string) command.Expectation {
	return command.Expectation{Argv: []string{"realpath", p}, Result: ok(to + "\n")}
}

// lsblkList expects the "lsblk -l" listing IsBlockDevice reads; one device keeps it truthy.
func lsblkList(path string) command.Expectation {
	return command.Expectation{Argv: []string{"lsblk", "-a", "-b", "-l", "-J", "-O"}, Result: lsblkJSON(path, 1, "", "")}
}

// isBlockCmds is IsBlockDevice(dev) for a dev that starts with "/".
func isBlockCmds(dev string) []command.Expectation {
	return []command.Expectation{realpathTo(dev, dev), lsblkList(dev)}
}

// blockDeviceCmds is GetBlockDevice(dev).
func blockDeviceCmds(dev string, size int64, fstype string) []command.Expectation {
	return []command.Expectation{
		realpathTo(dev, dev),
		{Argv: []string{"lsblk", "-a", "-b", "-J", "-O", dev}, Result: lsblkJSON(dev, size, fstype, "")},
	}
}

// findmntExtra expects GetMountDetails(path, extra) with the extra output columns.
func findmntExtra(path string, extra []string, res command.Result) command.Expectation {
	cols := "source,target,fstype,label,options"
	for _, e := range extra {
		cols += "," + e
	}
	return command.Expectation{
		Argv:   []string{"findmnt", "--mountpoint", path, "--output", cols, "-b", "-J", "--nofsroot"},
		Result: res,
	}
}

// mountSizes is findmnt's JSON for one mount with the given byte columns.
func mountSizes(source, target, fstype, cols string) command.Result {
	return ok(`{"filesystems":[{"source":"` + source + `","target":"` + target + `","fstype":"` + fstype +
		`","label":null,"options":"rw",` + cols + `}]}`)
}

// bindChecks is the two IsBindMountedBlockDevice calls of a path that is a plain mount of
// fstype at vp (a non-devtmpfs mount runs the realpath and lsblk calls but is not a block bind).
func bindChecksMount(vp, source, fstype string) []command.Expectation {
	return []command.Expectation{
		findmntMountpoint(vp, mountJSON(source, vp, fstype)),
		findmntMountpoint(vp, mountJSON(source, vp, fstype)),
		realpathTo(vp, vp),
		{Argv: []string{"lsblk", "-a", "-b", "-l", "-J", "-O"}, Result: ok(`{"blockdevices":[]}`)},
		findmntMountpoint(vp+"/block_device", notFound),
	}
}

// bindChecksBlock is the two IsBindMountedBlockDevice calls when vp/block_device is a devtmpfs
// bind of dev.
func bindChecksBlock(vp, dev string) []command.Expectation {
	bp := vp + "/block_device"
	src := "dev[" + dev[len("/dev"):] + "]"
	return []command.Expectation{
		findmntMountpoint(vp, notFound),
		findmntMountpoint(bp, mountJSON(src, bp, "devtmpfs")),
		findmntMountpoint(bp, mountJSON(src, bp, "devtmpfs")),
		realpathTo(bp, dev),
		lsblkList(dev),
	}
}

func statsService(t *testing.T, yaml, version string) (*Service, *host) {
	t.Helper()
	h := newHost(t)
	return newTestService(t, h, newTestBase(t, yaml, version, nil, nil)), h
}

func TestNodeGetVolumeStatsValidation(t *testing.T) { // scenario: Volume stats validation and condition
	tests := []struct {
		name string
		req  *csi.NodeGetVolumeStatsRequest
		want string
	}{
		{"missing volume_id", &csi.NodeGetVolumeStatsRequest{VolumePath: "/v"}, "missing volume_id"},
		{"missing volume_path", &csi.NodeGetVolumeStatsRequest{VolumeId: "v1"}, "missing volume_path"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s, h := statsService(t, "", "1.5.0")
			_, err := s.NodeGetVolumeStats(context.Background(), tc.req)
			if status.Code(err) != codes.InvalidArgument || status.Convert(err).Message() != tc.want {
				t.Errorf("NodeGetVolumeStats(%v) error = %v, want InvalidArgument %q", tc.req, err, tc.want)
			}
			if n := len(h.Fake.Calls()); n != 0 {
				t.Errorf("NodeGetVolumeStats(%v) ran %d commands, want none", tc.req, n)
			}
		})
	}
}

func TestNodeGetVolumeStatsMount(t *testing.T) { // scenario: Volume stats for mounts
	const vp = "/var/lib/kubelet/pods/p/volumes/v1/mount"
	const src = "10.0.0.1:/export/v1"
	cmds := func(df command.Result) []command.Expectation {
		return slices.Concat(
			bindChecksMount(vp, src, "nfs"),
			[]command.Expectation{
				findmntMountpoint(vp, mountJSON(src, vp, "nfs")),
				findmntExtra(vp, []string{"avail", "size", "used"}, mountSizes(src, vp, "nfs", `"avail":600,"size":1000,"used":400`)),
				{Argv: []string{"df", "-i", vp}, Result: df},
			})
	}
	bytes := &csi.VolumeUsage{Available: 600, Total: 1000, Used: 400, Unit: csi.VolumeUsage_BYTES}
	tests := []struct {
		name      string
		df        command.Result
		want      []*csi.VolumeUsage
		wantDebug bool
	}{
		{"NFS usage with inodes",
			ok("Filesystem Inodes IUsed IFree IUse% Mounted on\n" + src + " 50 10 40 20% " + vp + "\n"),
			[]*csi.VolumeUsage{bytes, {Available: 40, Total: 50, Used: 10, Unit: csi.VolumeUsage_INODES}}, false},
		{"inode failure", exit(1, "df: error"), []*csi.VolumeUsage{bytes}, true}, // scenario: Inode failure
		{"zero inodes", ok("Filesystem Inodes IUsed IFree IUse% Mounted on\n" + src + " - - - - " + vp + "\n"),
			[]*csi.VolumeUsage{bytes}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s, h := statsService(t, "", "1.5.0")
			h.Fake.Expect(cmds(tc.df)...)
			got, err := s.NodeGetVolumeStats(context.Background(), &csi.NodeGetVolumeStatsRequest{VolumeId: "v1", VolumePath: vp})
			if err != nil {
				t.Fatalf("NodeGetVolumeStats() error = %v, want nil", err)
			}
			if diff := cmp.Diff(tc.want, got.GetUsage(), protocmp.Transform()); diff != "" {
				t.Errorf("NodeGetVolumeStats() usage mismatch (-want +got):\n%s", diff)
			}
			if got := h.Log.Contains("failed to retrieve inode info"); got != tc.wantDebug {
				t.Errorf("NodeGetVolumeStats() logged inode failure = %v, want %v", got, tc.wantDebug)
			}
		})
	}
}

func TestNodeGetVolumeStatsCondition(t *testing.T) { // scenario: Volume stats validation and condition; scenario: No volume condition
	// CSI spec v1.14.0 has no VolumeCondition and base drops VOLUME_CONDITION from the config, so
	// the response never carries one; the unknown fields prove no field 2 is sent.
	const vp = "/v/mount"
	tests := []struct{ name, yaml, version string }{
		{"not advertised by defaults", "", "1.5.0"},
		{"not advertised at 1.2.0", "", "1.2.0"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s, h := statsService(t, tc.yaml, tc.version)
			h.Fake.Expect(slices.Concat(
				bindChecksMount(vp, "10.0.0.1:/e", "nfs"),
				[]command.Expectation{
					findmntMountpoint(vp, mountJSON("10.0.0.1:/e", vp, "nfs")),
					findmntExtra(vp, []string{"avail", "size", "used"}, mountSizes("10.0.0.1:/e", vp, "nfs", `"avail":1,"size":2,"used":1`)),
					{Argv: []string{"df", "-i", vp}, Result: exit(1, "")},
				})...)
			got, err := s.NodeGetVolumeStats(context.Background(), &csi.NodeGetVolumeStatsRequest{VolumeId: "v1", VolumePath: vp})
			if err != nil {
				t.Fatalf("NodeGetVolumeStats() error = %v, want nil", err)
			}
			if u := got.ProtoReflect().GetUnknown(); len(u) != 0 {
				t.Errorf("NodeGetVolumeStats() unknown fields = %x, want none", u)
			}
			if len(got.GetUsage()) != 1 {
				t.Errorf("NodeGetVolumeStats() usage = %v, want one BYTES entry", got.GetUsage())
			}
		})
	}
}

func TestNodeGetVolumeStatsNotMounted(t *testing.T) { // scenario: Volume stats for mounts; scenario: Not mounted
	const vp = "/v/mount"
	s, h := statsService(t, "", "1.5.0")
	h.Fake.Expect(
		findmntMountpoint(vp, notFound),
		findmntMountpoint(vp+"/block_device", notFound),
		findmntMountpoint(vp, notFound),
	)
	_, err := s.NodeGetVolumeStats(context.Background(), &csi.NodeGetVolumeStatsRequest{VolumeId: "v1", VolumePath: vp})
	if status.Code(err) != codes.NotFound || status.Convert(err).Message() != "nothing mounted at path: "+vp {
		t.Errorf("NodeGetVolumeStats() error = %v, want NotFound naming %s", err, vp)
	}
}

func TestNodeGetVolumeStatsBlock(t *testing.T) { // scenario: Volume stats for block
	t.Run("staged block volume", func(t *testing.T) { // scenario: Staged block volume
		vp := t.TempDir()
		bp := filepath.Join(vp, "block_device")
		if err := os.WriteFile(bp, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		s, h := statsService(t, "", "1.5.0")
		h.Fake.Expect(slices.Concat(bindChecksBlock(vp, "/dev/sdb"), []command.Expectation{
			realpathTo(bp, "/dev/sdb"),
			{Argv: []string{"lsblk", "-a", "-b", "-J", "-O", "/dev/sdb"}, Result: lsblkJSON("/dev/sdb", 1073741824, "", "")},
		})...)
		got, err := s.NodeGetVolumeStats(context.Background(), &csi.NodeGetVolumeStatsRequest{VolumeId: "v1", VolumePath: vp})
		if err != nil {
			t.Fatalf("NodeGetVolumeStats() error = %v, want nil", err)
		}
		want := []*csi.VolumeUsage{{Total: 1073741824, Unit: csi.VolumeUsage_BYTES}}
		if diff := cmp.Diff(want, got.GetUsage(), protocmp.Transform()); diff != "" {
			t.Errorf("NodeGetVolumeStats() usage mismatch (-want +got):\n%s", diff)
		}
	})
	t.Run("missing block_device file", func(t *testing.T) {
		vp := t.TempDir()
		bp := filepath.Join(vp, "block_device")
		s, h := statsService(t, "", "1.5.0")
		h.Fake.Expect(bindChecksBlock(vp, "/dev/sdb")...)
		_, err := s.NodeGetVolumeStats(context.Background(), &csi.NodeGetVolumeStatsRequest{VolumeId: "v1", VolumePath: vp})
		if status.Code(err) != codes.NotFound || status.Convert(err).Message() != "nothing mounted at path: "+bp {
			t.Errorf("NodeGetVolumeStats() error = %v, want NotFound naming %s", err, bp)
		}
	})
}
