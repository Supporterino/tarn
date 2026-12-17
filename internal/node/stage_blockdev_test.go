package node

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Supporterino/tarn/internal/command"
)

// bdLsblk is "realpath <d>" and "lsblk -a -b -J -O <d>" with the given JSON.
func bdLsblk(d, json string) []command.Expectation {
	return []command.Expectation{
		{Argv: []string{"realpath", d}, Result: command.Result{Stdout: []byte(d + "\n")}},
		{Argv: []string{"lsblk", "-a", "-b", "-J", "-O", d}, Result: command.Result{Stdout: []byte(json)}},
	}
}

// bdDisk is lsblk JSON for one disk d with the given filesystem type and children (raw JSON).
func bdDisk(d, fstype, children string) string {
	if children != "" {
		children = `,"children":[` + children + `]`
	}
	return fmt.Sprintf(`{"blockdevices":[{"name":%q,"path":%q,"type":"disk","fstype":%q%s}]}`,
		filepath.Base(d), d, fstype, children)
}

// bdPart is lsblk JSON for one partition of /dev/sdb.
func bdPart(n int, size int64) string {
	return fmt.Sprintf(`{"name":"sdb%d","path":"/dev/sdb%d","maj:min":"8:%d","pkname":"sdb","type":"part","size":%d}`, n, n, 16+n, size)
}

// bdIsBlock is the IsBlockDevice lookup of d.
func bdIsBlock(d string) []command.Expectation {
	return []command.Expectation{
		{Argv: []string{"realpath", d}, Result: command.Result{Stdout: []byte(d + "\n")}},
		{Argv: []string{"lsblk", "-a", "-b", "-l", "-J", "-O"}, Result: lsblkJSON(d, 1, "", "iscsi")},
	}
}

// bdMountedAt is the DeviceIsMountedAtPath lookup of d at path.
func bdMountedAt(d, path string, res command.Result) []command.Expectation {
	return []command.Expectation{
		{Argv: []string{"realpath", d}, Result: command.Result{Stdout: []byte(d + "\n")}},
		findmntSourceAt(d, path, res),
	}
}

func bdBlkid(d, typ string) command.Expectation {
	return command.Expectation{Argv: []string{"blkid", "-p", "-o", "export", d}, Result: command.Result{Stdout: []byte("TYPE=" + typ + "\n")}}
}

func bdArgv(argv ...string) []command.Expectation { return []command.Expectation{{Argv: argv}} }

// bdPlan is the command sequence of one stage of device d at staging, from the isBlock check
// before the format step to the grow after the mount.
type bdPlan struct {
	dev, staging string
	lsblkFsType  string                // what lsblk reports before formatting
	format       []command.Expectation // runs when the device is unformatted
	blkidType    string
	mountedAt    command.Result        // result of both mounted-at-path checks
	fsck         []command.Expectation // between the two mounted checks
	preMount     []command.Expectation // after the mount gate's isBlock check
	mount        []command.Expectation
	grow         []command.Expectation // after the final isBlock check
}

func (p bdPlan) script() []command.Expectation {
	var e []command.Expectation
	e = append(e, bdIsBlock(p.dev)...)
	e = append(e, bdLsblk(p.dev, bdDisk(p.dev, p.lsblkFsType, ""))...)
	e = append(e, p.format...)
	e = append(e, bdBlkid(p.dev, p.blkidType))
	e = append(e, bdMountedAt(p.dev, p.staging, p.mountedAt)...)
	e = append(e, p.fsck...)
	e = append(e, bdMountedAt(p.dev, p.staging, p.mountedAt)...)
	if p.mountedAt.ExitCode != 0 { // not mounted: the mount branch runs
		e = append(e, bdIsBlock(p.dev)...)
		e = append(e, p.preMount...)
		e = append(e, p.mount...)
	}
	e = append(e, bdIsBlock(p.dev)...)
	return append(e, p.grow...)
}

// bdRun stages /dev/sdb at a fresh staging directory through an iscsi stub attacher that returns
// BlockDevice. build returns the script given the staging path (the partition-count lookup
// of /dev/sdb included).
func bdRun(t *testing.T, yaml, fsType string, build func(staging string) []command.Expectation) (*host, error) {
	t.Helper()
	staging := t.TempDir()
	h := newHost(t)
	h.Fake.Expect(build(staging)...)
	s := newTestService(t, h, newTestBase(t, yaml, "1.5.0", nil, nil), func(o *Options) {
		o.Attachers = []Attacher{stubAttacher{name: "iscsi", res: StageResult{Device: "/dev/sdb", BlockDevice: true}}}
	})
	vcap := &csi.VolumeCapability{AccessType: &csi.VolumeCapability_Mount{Mount: &csi.VolumeCapability_MountVolume{FsType: fsType}}}
	_, err := s.NodeStageVolume(context.Background(), stageReq(staging, vcap, map[string]string{"node_attach_driver": "iscsi"}, nil))
	return h, err
}

// bdPlain is the plan of a plain disk /dev/sdb at staging that is not mounted yet.
func bdPlain(staging string) bdPlan {
	return bdPlan{dev: "/dev/sdb", staging: staging, lsblkFsType: "ext4", blkidType: "ext4", mountedAt: notFound,
		mount: bdArgv("mount", "-t", "ext4", "-o", "defaults", "/dev/sdb", staging),
		grow:  bdArgv("resize2fs", "/dev/sdb")}
}

// bdWhole is the partition-count lookup of an unpartitioned /dev/sdb followed by plan p.
func bdWhole(p bdPlan) []command.Expectation {
	return slices.Concat(bdLsblk("/dev/sdb", bdDisk("/dev/sdb", p.lsblkFsType, "")), p.script())
}

func bdOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("NodeStageVolume() error = %v, want nil", err)
	}
}

func TestBlockDeviceStageFormat(t *testing.T) {
	mkfs := func(args ...string) []command.Expectation { return bdArgv(append([]string{"mkfs.ext4"}, args...)...) }
	t.Run("Format on first use", func(t *testing.T) { // scenario: Format on first use
		_, err := bdRun(t, "", "", func(st string) []command.Expectation {
			p := bdPlain(st)
			p.lsblkFsType, p.format = "", mkfs("-m", "0", "/dev/sdb")
			return bdWhole(p)
		})
		bdOK(t, err)
	})
	t.Run("Custom ext4 options", func(t *testing.T) { // scenario: Custom ext4 options
		yaml := "node:\n  format:\n    ext4:\n      customOptions: [\"-E\", \"nodiscard\", 5, 1.5, true]\n"
		_, err := bdRun(t, yaml, "", func(st string) []command.Expectation {
			p := bdPlain(st)
			p.lsblkFsType, p.format = "", mkfs("-m", "0", "-E", "nodiscard", "5", "1.5", "true", "/dev/sdb")
			return bdWhole(p)
		})
		bdOK(t, err)
	})
	t.Run("Empty detected type falls back to ext4", func(t *testing.T) { // scenario: Format on first use
		_, err := bdRun(t, "", "", func(st string) []command.Expectation {
			p := bdPlain(st)
			p.lsblkFsType, p.format, p.blkidType = "", mkfs("-m", "0", "/dev/sdb"), ""
			return bdWhole(p)
		})
		bdOK(t, err)
	})
	t.Run("Already formatted", func(t *testing.T) { // scenario: Already formatted; scenario: xfs grown on the path
		_, err := bdRun(t, "", "", func(st string) []command.Expectation {
			p := bdPlain(st)
			p.blkidType = "xfs"
			p.mount = bdArgv("mount", "-t", "xfs", "-o", "defaults,nouuid", "/dev/sdb", st)
			p.grow = bdArgv("xfs_growfs", st)
			return bdWhole(p)
		})
		bdOK(t, err)
	})
}

func TestBlockDeviceStagePartitions(t *testing.T) { // scenario: Block-device stage fs type and partitions; scenario: Device with a partition
	_, err := bdRun(t, "", "", func(st string) []command.Expectation {
		disk := bdDisk("/dev/sdb", "", bdPart(1, 10)+","+bdPart(2, 20))
		part := `{"blockdevices":[` + bdPart(2, 20) + `]}`
		sdb := bdDisk("/dev/sdb", "", "")
		p := bdPlain(st)
		p.dev = "/dev/sdb2"
		return slices.Concat(
			bdLsblk("/dev/sdb", disk),  // partition count
			bdLsblk("/dev/sdb", disk),  // last partition
			bdLsblk("/dev/sdb2", part), // ExpandPartition: block device, then parent
			[]command.Expectation{{Argv: []string{"blkid", "-p", "-o", "export", "/dev/sdb2"}, Result: command.Result{Stdout: []byte("PART_ENTRY_NUMBER=2\n")}}},
			bdLsblk("/dev/sdb2", part), bdLsblk("/dev/sdb", sdb),
			bdArgv("growpart", "/dev/sdb", "2"),
			bdPlanFor(p, "/dev/sdb2", st),
		)
	})
	bdOK(t, err)
}

// bdPlanFor is p's script for device dev, with a formatted ext4 lsblk answer and mount at staging.
func bdPlanFor(p bdPlan, dev, staging string) []command.Expectation {
	p.dev, p.staging = dev, staging
	p.mount = bdArgv("mount", "-t", "ext4", "-o", "defaults", dev, staging)
	p.grow = bdArgv("resize2fs", dev)
	return p.script()
}

func TestBlockDeviceStageNTFS(t *testing.T) { // scenario: Block-device stage ntfs partitioning; scenario: Fresh ntfs volume
	_, err := bdRun(t, "", "ntfs", func(st string) []command.Expectation {
		sdb := bdDisk("/dev/sdb", "", "")
		sdb2 := bdDisk("/dev/sdb", "", bdPart(1, 16)+","+bdPart(2, 100))
		gpt, layout := "label: gpt\n", "size=16M,type=E3C9E316-0B5C-4DB8-817D-F92DF00215AE\ntype=EBD0A0A2-B9E5-4433-87C0-68B6B72699C7\n"
		p := bdPlan{dev: "/dev/sdb2", staging: st, blkidType: "ntfs", mountedAt: notFound,
			mount:  bdArgv("mount", "-t", "ntfs3", "-o", "defaults", "/dev/sdb2", st),
			format: bdArgv("mkfs.ntfs", "/dev/sdb2"),
			preMount: slices.Concat(bdArgv("ntfsresize", "-c", "/dev/sdb2"), bdArgv("ntfsresize", "-n", "/dev/sdb2"),
				bdArgv("ntfsresize", "-P", "-f", "/dev/sdb2"), bdArgv("ntfsfix", "-d", "/dev/sdb2"))}
		return slices.Concat(
			bdLsblk("/dev/sdb", sdb), // partition count
			bdLsblk("/dev/sdb", sdb), // PartitionDeviceWindows
			[]command.Expectation{{Argv: []string{"sfdisk", "/dev/sdb"}, Stdin: &gpt}, {Argv: []string{"sfdisk", "/dev/sdb"}, Stdin: &layout}},
			bdLsblk("/dev/sdb", sdb2), // largest partition
			p.script(),
		)
	})
	bdOK(t, err)
}

func TestBlockDeviceStageFsck(t *testing.T) {
	cfg := func(v string) string {
		return "node:\n  mount:\n    checkFilesystem:\n      ext4:\n        enabled: " + v + "\n"
	}
	tests := []struct {
		name, yaml string
		check      bool
	}{
		{"fsck enabled for ext4", cfg("true"), true},    // scenario: Filesystem check before mount
		{"enabled string false", cfg(`"false"`), false}, // scenario: Filesystem check before mount
		{"enabled number 1", cfg("1"), true},            // scenario: Filesystem check before mount
		{"fsck disabled", "", false},                    // scenario: Filesystem check before mount
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := bdRun(t, tc.yaml, "", func(st string) []command.Expectation {
				p := bdPlain(st)
				if tc.check {
					p.fsck = bdArgv("fsck", "/dev/sdb", "--", "-f", "-p")
				}
				return bdWhole(p)
			})
			bdOK(t, err)
		})
	}
	t.Run("custom options", func(t *testing.T) { // scenario: Filesystem check before mount
		yaml := cfg("true") + "        customOptions: [\"-v\"]\n        customFilesystemOptions: [\"-D\"]\n"
		_, err := bdRun(t, yaml, "", func(st string) []command.Expectation {
			p := bdPlain(st)
			p.fsck = bdArgv("fsck", "-v", "/dev/sdb", "--", "-D", "-f", "-p")
			return bdWhole(p)
		})
		bdOK(t, err)
	})
}

func TestBlockDeviceStageMountAndGrow(t *testing.T) {
	t.Run("vfat grown before mount", func(t *testing.T) { // scenario: Block-device mount
		_, err := bdRun(t, "", "", func(st string) []command.Expectation {
			p := bdPlain(st)
			p.blkidType = "vfat"
			p.preMount = bdArgv("fatresize", "-s", "max", "/dev/sdb")
			p.mount = bdArgv("mount", "-t", "vfat", "-o", "defaults", "/dev/sdb", st)
			p.grow = nil
			return bdWhole(p)
		})
		bdOK(t, err)
	})
	t.Run("ext4 grown after mount", func(t *testing.T) { // scenario: Grow after block-device mount
		_, err := bdRun(t, "", "", func(st string) []command.Expectation { return bdWhole(bdPlain(st)) })
		bdOK(t, err)
	})
	t.Run("btrfs grown on the path", func(t *testing.T) { // scenario: Grow after block-device mount
		_, err := bdRun(t, "", "", func(st string) []command.Expectation {
			p := bdPlain(st)
			p.blkidType = "btrfs"
			p.mount = bdArgv("mount", "-t", "btrfs", "-o", "defaults", "/dev/sdb", st)
			p.grow = bdArgv("btrfs", "filesystem", "resize", "max", st)
			return bdWhole(p)
		})
		bdOK(t, err)
	})
	t.Run("already mounted only grows", func(t *testing.T) { // scenario: Grow after block-device mount
		_, err := bdRun(t, "", "", func(st string) []command.Expectation {
			p := bdPlain(st)
			p.mountedAt = mountJSON("/dev/sdb", st, "ext4")
			return bdWhole(p)
		})
		bdOK(t, err)
	})
	t.Run("unknown filesystem", func(t *testing.T) { // scenario: Block-device mount
		_, err := bdRun(t, "", "", func(st string) []command.Expectation {
			p := bdPlain(st)
			p.blkidType = "zfs_member"
			p.mount = bdArgv("mount", "-t", "zfs_member", "-o", "defaults", "/dev/sdb", st)
			p.grow = nil
			return bdWhole(p)
		})
		if want := "unsupported/unknown filesystem zfs_member"; status.Code(err) != codes.FailedPrecondition || status.Convert(err).Message() != want {
			// the wrapped error keeps the code but not the bare message
			if status.Code(err) != codes.FailedPrecondition || !strings.Contains(err.Error(), want) {
				t.Errorf("NodeStageVolume() error = %v, want FailedPrecondition %q", err, want)
			}
		}
	})
}

func TestBlockDeviceStageResizeRecovery(t *testing.T) {
	resize := func(stdout, stderr string) []command.Expectation {
		return []command.Expectation{{Argv: []string{"resize2fs", "/dev/sdb"},
			Result: command.Result{ExitCode: 1, Stdout: []byte(stdout), Stderr: []byte(stderr)}}}
	}
	t.Run("Checksum mismatch recovered", func(t *testing.T) { // scenario: resize2fs superblock recovery
		h, err := bdRun(t, "", "", func(st string) []command.Expectation {
			p := bdPlain(st)
			p.grow = slices.Concat(
				resize("Couldn't find valid filesystem superblock.\n",
					"resize2fs 1.44.5 (15-Dec-2018)\nresize2fs: Superblock checksum does not match superblock while trying to open /dev/sdb\n"),
				bdArgv("umount", st),
				bdArgv("mount", "-t", "ext4", "-o", "defaults", "/dev/sdb", st),
				bdArgv("resize2fs", "/dev/sdb"))
			return bdWhole(p)
		})
		bdOK(t, err)
		if got := h.Log.Warns(); len(got) != 1 || !strings.HasPrefix(got[0], "successful mount, unsuccessful fs resize: attempting abnormal umount/mount/resize2fs") {
			t.Errorf("warnings = %q, want the recovery warning", got)
		}
	})
	t.Run("Other resize error", func(t *testing.T) { // scenario: resize2fs superblock recovery
		_, err := bdRun(t, "", "", func(st string) []command.Expectation {
			p := bdPlain(st)
			p.grow = resize("something else\n", "resize2fs: boom\n")
			return bdWhole(p)
		})
		if err == nil {
			t.Error("NodeStageVolume() error = nil, want the resize2fs error")
		}
	})
}
