package node

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"testing/fstest"
	"testing/synctest"
	"time"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Supporterino/tarn/internal/command"
	"github.com/Supporterino/tarn/internal/filesystem"
)

// stampRunner records when each program was last run, on the (fake) clock.
type stampRunner struct {
	inner command.Runner
	mu    sync.Mutex
	at    map[string]time.Time
}

func (r *stampRunner) Run(ctx context.Context, c command.Cmd) (command.Result, error) {
	r.mu.Lock()
	if r.at == nil {
		r.at = map[string]time.Time{}
	}
	r.at[c.Name] = time.Now()
	r.mu.Unlock()
	return r.inner.Run(ctx, c)
}

func (r *stampRunner) ranAt(name string) (time.Time, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.at[name]
	return t, ok
}

// rescannerFunc adapts a function to [NamespaceRescanner].
type rescannerFunc func(dev string)

func (f rescannerFunc) RescanNamespaces(_ context.Context, dev string) error {
	f(dev)
	return nil
}

// expandHost is newHost whose filesystem commands are timestamped by the returned runner.
func expandHost(t *testing.T, opts ...func(*filesystem.Options)) (*host, *stampRunner) {
	t.Helper()
	sr := &stampRunner{}
	h := newHost(t, append([]func(*filesystem.Options){func(o *filesystem.Options) {
		sr.inner = o.Runner
		o.Runner = sr
	}}, opts...)...)
	return h, sr
}

func expandService(t *testing.T, h *host, mut ...func(*Options)) *Service {
	t.Helper()
	return newTestService(t, h, newTestBase(t, "", "1.5.0", nil, nil), mut...)
}

func expandReq() *csi.NodeExpandVolumeRequest {
	return &csi.NodeExpandVolumeRequest{VolumeId: "v1", VolumePath: "/v/mount"}
}

// diskLookup is what NodeExpandVolume runs for a disk-backed mount at vp whose mount source is
// dev, from GetMountPointDevice to the end of the rescan (lsblk detection).
func diskLookup(vp, dev, fstype string) []command.Expectation {
	return slices.Concat(
		[]command.Expectation{findmntMountpoint(vp, mountJSON(dev, vp, fstype))},
		blockDeviceCmds(dev, 1, fstype), // DeviceIsFormatted
		isBlockCmds(dev),
		isBlockCmds(dev), []command.Expectation{realpathTo(dev, dev)}, // IsDeviceMapperDevice
		isBlockCmds(dev), []command.Expectation{realpathTo(dev, dev)}, // RescanDevice
	)
}

// diskBind is the two IsBindMountedBlockDevice calls for a plain mount of dev at vp.
func diskBind(vp, dev, fstype string) []command.Expectation {
	return bindChecksMount(vp, dev, fstype)
}

func TestNodeExpandVolumeValidation(t *testing.T) { // scenario: Expand validation and device lookup
	tests := []struct {
		name string
		req  *csi.NodeExpandVolumeRequest
		want string
	}{
		{"missing volume_id", &csi.NodeExpandVolumeRequest{VolumePath: "/v"}, "missing volume_id"},
		{"missing volume_path", &csi.NodeExpandVolumeRequest{VolumeId: "v1"}, "missing volume_path"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newHost(t)
			_, err := expandService(t, h).NodeExpandVolume(context.Background(), tc.req)
			if status.Code(err) != codes.InvalidArgument || status.Convert(err).Message() != tc.want {
				t.Errorf("NodeExpandVolume(%v) error = %v, want InvalidArgument %q", tc.req, err, tc.want)
			}
		})
	}
}

func TestNodeExpandVolumeNotMounted(t *testing.T) { // scenario: Expand validation and device lookup; scenario: Not mounted
	const vp = "/v/mount"
	h := newHost(t)
	h.Fake.Expect(
		findmntMountpoint(vp, notFound),
		findmntMountpoint(vp+"/block_device", notFound),
		findmntMountpoint(vp, notFound),
	)
	_, err := expandService(t, h).NodeExpandVolume(context.Background(), expandReq())
	if status.Code(err) != codes.NotFound || status.Convert(err).Message() != "volume_path "+vp+" is not currently mounted" {
		t.Errorf("NodeExpandVolume() error = %v, want NotFound for %s", err, vp)
	}
}

func TestNodeExpandVolumeNonBlock(t *testing.T) { // scenario: Expand of non-block mounts
	const vp = "/v/mount"
	const src = "10.0.0.1:/export/v1"
	size := findmntExtra(vp, []string{"size"}, mountSizes(src, vp, "nfs", `"size":2147483648`))
	t.Run("blkid strategy on nfs", func(t *testing.T) { // scenario: Detection strategy blkid on nfs
		h := newHost(t, func(o *filesystem.Options) { o.DetectionStrategy = "blkid" })
		h.Fake.Expect(slices.Concat(
			bindChecksMount(vp, src, "nfs"),
			[]command.Expectation{
				findmntMountpoint(vp, mountJSON(src, vp, "nfs")),
				{Argv: []string{"blkid", "-p", "-o", "export", src}, Result: exit(2, "")},
				size,
			})...)
		got, err := expandService(t, h).NodeExpandVolume(context.Background(), expandReq())
		if err != nil || got.GetCapacityBytes() != 2147483648 {
			t.Errorf("NodeExpandVolume() = %v, %v, want 2147483648, nil", got, err)
		}
	})
	t.Run("lsblk strategy on nfs is not found", func(t *testing.T) {
		h := newHost(t)
		h.Fake.Expect(slices.Concat(
			bindChecksMount(vp, src, "nfs"),
			[]command.Expectation{
				findmntMountpoint(vp, mountJSON(src, vp, "nfs")),
				{Argv: []string{"realpath", src}, Result: exit(1, "no such file")},
			})...)
		_, err := expandService(t, h).NodeExpandVolume(context.Background(), expandReq())
		if status.Code(err) != codes.NotFound {
			t.Errorf("NodeExpandVolume() error = %v, want NotFound", err)
		}
	})
	t.Run("lookup error other than exit 1 is swallowed", func(t *testing.T) {
		h := newHost(t)
		h.Fake.Expect(slices.Concat(
			bindChecksMount(vp, src, "nfs"),
			[]command.Expectation{
				findmntMountpoint(vp, mountJSON(src, vp, "nfs")),
				{Argv: []string{"realpath", src}, Result: exit(2, "boom")},
				size,
			})...)
		got, err := expandService(t, h).NodeExpandVolume(context.Background(), expandReq())
		if err != nil || got.GetCapacityBytes() != 2147483648 {
			t.Errorf("NodeExpandVolume() = %v, %v, want 2147483648, nil", got, err)
		}
	})
}

func TestNodeExpandVolumeFilesystems(t *testing.T) { // scenario: Expand of block-backed mounts
	const vp = "/v/mount"
	const dev = "/dev/sdb1"
	sizeCols := func(fstype string) command.Expectation {
		return findmntExtra(vp, []string{"size"}, mountSizes(dev, vp, fstype, `"size":5368709120`))
	}
	blkid := func(typ string) command.Expectation {
		return command.Expectation{Argv: []string{"blkid", "-p", "-o", "export", dev}, Result: ok("DEVNAME=" + dev + "\nTYPE=" + typ + "\n")}
	}
	tests := []struct {
		name      string
		fstype    string // mount fstype and lsblk fstype
		blkidType string
		after     []command.Expectation // between blkid and the final size
		wantCode  codes.Code
		wantMsg   string
		grows     string // the program expected to run, "" for none
	}{
		// scenario: ext4 hostpath on a disk
		{name: "ext4 on a disk", fstype: "ext4", blkidType: "ext4",
			after: []command.Expectation{{Argv: []string{"resize2fs", dev}}}, grows: "resize2fs"},
		{name: "xfs grows the mount path", fstype: "xfs", blkidType: "xfs",
			after: []command.Expectation{
				findmntMountpoint(vp, mountJSON(dev, vp, "xfs")),
				{Argv: []string{"xfs_growfs", vp}},
			}, grows: "xfs_growfs"},
		{name: "vfat is a no-op", fstype: "vfat", blkidType: "vfat"},
		// scenario: Unsupported filesystem
		{name: "unsupported filesystem", fstype: "zfs_member", blkidType: "zfs_member",
			wantCode: codes.FailedPrecondition, wantMsg: "unsupported/unknown filesystem zfs_member"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h, sr := expandHost(t)
				exps := slices.Concat(diskBind(vp, dev, tc.fstype), diskLookup(vp, dev, tc.fstype),
					[]command.Expectation{blkid(tc.blkidType)}, tc.after)
				if tc.wantCode == codes.OK {
					exps = append(exps, sizeCols(tc.fstype))
				}
				h.Fake.Expect(exps...)
				start := time.Now()
				got, err := expandService(t, h).NodeExpandVolume(context.Background(), expandReq())
				if tc.wantCode != codes.OK {
					if status.Code(err) != tc.wantCode || status.Convert(err).Message() != tc.wantMsg {
						t.Errorf("NodeExpandVolume() error = %v, want %v %q", err, tc.wantCode, tc.wantMsg)
					}
					return
				}
				if err != nil || got.GetCapacityBytes() != 5368709120 {
					t.Fatalf("NodeExpandVolume() = %v, %v, want 5368709120, nil", got, err)
				}
				if tc.grows == "" {
					return
				}
				at, ran := sr.ranAt(tc.grows)
				if !ran {
					t.Fatalf("NodeExpandVolume() did not run %s", tc.grows)
				}
				if d := at.Sub(start); d < 2*time.Second {
					t.Errorf("NodeExpandVolume() ran %s after %v, want >= 2s", tc.grows, d)
				}
			})
		})
	}
}

func TestNodeExpandVolumeBlockAccess(t *testing.T) { // scenario: Expand capacity of unformatted or block volumes; scenario: Block access
	const vp = "/v/mount"
	synctest.Test(t, func(t *testing.T) {
		h := newHost(t)
		bp := vp + "/block_device"
		h.Fake.Expect(slices.Concat(
			bindChecksBlock(vp, "/dev/sdc"),
			[]command.Expectation{findmntMountpoint(bp, mountJSON("dev[/sdc]", bp, "devtmpfs"))},
			blockDeviceCmds("/dev/sdc", 1, ""), // DeviceIsFormatted: not formatted
			isBlockCmds("/dev/sdc"),
			isBlockCmds("/dev/sdc"), []command.Expectation{realpathTo("/dev/sdc", "/dev/sdc")}, // IsDeviceMapperDevice
			isBlockCmds("/dev/sdc"), []command.Expectation{realpathTo("/dev/sdc", "/dev/sdc")}, // RescanDevice
			blockDeviceCmds("/dev/sdc", 4294967296, ""),
		)...)
		start := time.Now()
		got, err := expandService(t, h).NodeExpandVolume(context.Background(), expandReq())
		if err != nil || got.GetCapacityBytes() != 4294967296 {
			t.Fatalf("NodeExpandVolume() = %v, %v, want 4294967296, nil", got, err)
		}
		if d := time.Since(start); d < 2*time.Second {
			t.Errorf("NodeExpandVolume() took %v, want >= 2s", d)
		}
	})
}

func TestNodeExpandVolumeNamespaceRescanner(t *testing.T) { // scenario: Expand of block-backed mounts
	const vp = "/v/mount"
	const dm = "/dev/dm-0"
	synctest.Test(t, func(t *testing.T) {
		sys := fstest.MapFS{
			"block/dm-0/slaves/sda": &fstest.MapFile{},
			"block/dm-0/slaves/sdb": &fstest.MapFile{},
		}
		h := newHost(t, func(o *filesystem.Options) { o.Sys = sys })
		bp := vp + "/block_device"
		rescan := func(dev string) []command.Expectation { // RescanDevice of a plain disk
			return slices.Concat(isBlockCmds(dev), []command.Expectation{realpathTo(dev, dev)})
		}
		h.Fake.Expect(slices.Concat(
			bindChecksBlock(vp, dm),
			[]command.Expectation{findmntMountpoint(bp, mountJSON("dev[/dm-0]", bp, "devtmpfs"))},
			blockDeviceCmds(dm, 1, ""),
			isBlockCmds(dm),
			isBlockCmds(dm), []command.Expectation{realpathTo(dm, dm)}, // IsDeviceMapperDevice
			blockDeviceCmds(dm, 1, ""), // slaves
			rescan("/dev/sda"), rescan("/dev/sdb"),
			rescan(dm), []command.Expectation{{Argv: []string{"multipath", "-r", dm}}},
			blockDeviceCmds(dm, 8589934592, ""),
		)...)
		type seen struct {
			dev   string
			calls int // commands run when the rescanner was called
		}
		var got []seen
		rr := rescannerFunc(func(dev string) { got = append(got, seen{dev, len(h.Fake.Calls())}) })
		resp, err := expandService(t, h, func(o *Options) { o.NamespaceRescanner = rr }).NodeExpandVolume(context.Background(), expandReq())
		if err != nil || resp.GetCapacityBytes() != 8589934592 {
			t.Fatalf("NodeExpandVolume() = %v, %v, want 8589934592, nil", resp, err)
		}
		// each rescanner call comes right before the three commands of that device's RescanDevice
		// (sda, sdb) and the dm device comes last
		first := got[0].calls
		want := []seen{{"/dev/sda", first}, {"/dev/sdb", first + 3}, {dm, first + 6}}
		if !slices.Equal(got, want) {
			t.Errorf("RescanNamespaces calls = %v, want %v", got, want)
		}
	})
}

func TestNodeExpandVolumeCancelledWait(t *testing.T) { // scenario: Expand of block-backed mounts
	const vp = "/v/mount"
	const dev = "/dev/sdb1"
	synctest.Test(t, func(t *testing.T) {
		h := newHost(t)
		h.Fake.Expect(slices.Concat(diskBind(vp, dev, "ext4"), diskLookup(vp, dev, "ext4"))...)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		var err error
		done := make(chan struct{})
		go func() {
			defer close(done)
			_, err = expandService(t, h).NodeExpandVolume(ctx, expandReq())
		}()
		time.Sleep(time.Second)
		cancel()
		<-done
		if !errors.Is(err, context.Canceled) {
			t.Errorf("NodeExpandVolume() error = %v, want context.Canceled", err)
		}
	})
}
