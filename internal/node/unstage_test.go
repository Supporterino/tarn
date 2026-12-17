package node

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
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

// fakeDetacher records the devices it is asked to detach.
type fakeDetacher struct {
	all  bool
	err  error
	devs []filesystem.BlockDevice
}

func (d *fakeDetacher) Detach(_ context.Context, dev filesystem.BlockDevice) (bool, error) {
	d.devs = append(d.devs, dev)
	return d.all, d.err
}

func ex(argv ...string) command.Expectation { return command.Expectation{Argv: argv} }

func exRes(res command.Result, argv ...string) command.Expectation {
	return command.Expectation{Argv: argv, Result: res}
}

// realpathEx expects "realpath in" and answers out.
func realpathEx(in, out string) command.Expectation {
	return exRes(command.Result{Stdout: []byte(out + "\n")}, "realpath", in)
}

// lsblkOneEx expects "lsblk -a -b -J -O dev" (GetBlockDevice).
func lsblkOneEx(dev, tran string) command.Expectation {
	return exRes(lsblkJSON(dev, 1, "ext4", tran), "lsblk", "-a", "-b", "-J", "-O", dev)
}

// lsblkAllEx expects "lsblk -a -b -l -J -O" (IsBlockDevice).
func lsblkAllEx(dev string) command.Expectation {
	return exRes(lsblkJSON(dev, 1, "ext4", ""), "lsblk", "-a", "-b", "-l", "-J", "-O")
}

func unstage(ctx context.Context, s *Service, staging string) (*csi.NodeUnstageVolumeResponse, error) {
	return s.NodeUnstageVolume(ctx, &csi.NodeUnstageVolumeRequest{VolumeId: "v1", StagingTargetPath: staging})
}

func mustUnstage(t *testing.T, s *Service, staging string) {
	t.Helper()
	if _, err := unstage(context.Background(), s, staging); err != nil {
		t.Fatalf("NodeUnstageVolume(%q) error = %v, want nil", staging, err)
	}
}

// stagingDir returns a real staging directory and its block_device path.
func stagingDir(t *testing.T) (string, string) {
	t.Helper()
	s := t.TempDir()
	return s, s + "/block_device"
}

func newUnstageService(t *testing.T, h *host, mut ...func(*Options)) *Service {
	t.Helper()
	return newTestService(t, h, newTestBase(t, "", "1.5.0", nil, nil), mut...)
}

func TestNodeUnstageVolumeValidation(t *testing.T) { // scenario: Unstage argument validation
	tests := []struct {
		name string
		req  *csi.NodeUnstageVolumeRequest
		want string
	}{
		{"Missing volume id", &csi.NodeUnstageVolumeRequest{StagingTargetPath: "/s"}, "missing volume_id"},
		{"Missing staging path", &csi.NodeUnstageVolumeRequest{VolumeId: "v1"}, "missing staging_target_path"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := newUnstageService(t, newHost(t))
			_, err := s.NodeUnstageVolume(context.Background(), tc.req)
			if status.Code(err) != codes.InvalidArgument || status.Convert(err).Message() != tc.want {
				t.Errorf("NodeUnstageVolume() error = %v, want InvalidArgument %q", err, tc.want)
			}
		})
	}
}

func TestNodeUnstageVolumeNFS(t *testing.T) {
	t.Run("Mounted nfs staging is not block", func(t *testing.T) { // scenario: Unstage detection, NFS staging is not block, Mounted nfs staging, Unstage unmount and cleanup
		dir, bp := stagingDir(t)
		h := newHost(t)
		h.Fake.Expect(
			findmntMountpoint(bp, notFound),
			findmntMountpoint(dir, mountJSON("10.0.0.1:/export/v1", dir, "nfs")),
			findmntMountpoint(dir, mountJSON("10.0.0.1:/export/v1", dir, "nfs")),
			findmntMountpoint(dir, mountJSON("10.0.0.1:/export/v1", dir, "nfs")),
			ex("umount", dir),
			ex("rmdir", dir),
		)
		mustUnstage(t, newUnstageService(t, h), dir)
	})
	t.Run("Already unstaged", func(t *testing.T) { // scenario: Unstage unmount and cleanup
		dir := filepath.Join(t.TempDir(), "gone")
		h := newHost(t)
		h.Fake.Expect(findmntMountpoint(dir+"/block_device", notFound), findmntMountpoint(dir, notFound), findmntMountpoint(dir, notFound))
		mustUnstage(t, newUnstageService(t, h), dir)
	})
	t.Run("Already unstaged block_device path missing", func(t *testing.T) { // scenario: Unstage unmount and cleanup
		dir := filepath.Join(t.TempDir(), "gone")
		h := newHost(t)
		h.Fake.Expect(
			findmntMountpoint(dir+"/block_device", exit(32, "findmnt: "+dir+"/block_device: No such file or directory")),
			findmntMountpoint(dir, notFound),
			findmntMountpoint(dir, notFound),
		)
		mustUnstage(t, newUnstageService(t, h), dir)
	})
	t.Run("Block backed staging reads the device before unmounting", func(t *testing.T) { // scenario: Unstage detection
		dir, bp := stagingDir(t)
		h := newHost(t)
		h.Fake.Expect(
			findmntMountpoint(bp, notFound),
			findmntMountpoint(dir, mountJSON("/dev/sdb", dir, "ext4")),
			findmntMountpoint(dir, mountJSON("/dev/sdb", dir, "ext4")),
			realpathEx("/dev/sdb", "/dev/sdb"), lsblkAllEx("/dev/sdb"),
			realpathEx("/dev/sdb", "/dev/sdb"), lsblkOneEx("/dev/sdb", ""),
			findmntMountpoint(dir, mountJSON("/dev/sdb", dir, "ext4")),
			ex("umount", dir),
			ex("rmdir", dir),
		)
		mustUnstage(t, newUnstageService(t, h), dir)
	})
}

func TestNodeUnstageVolumeStaleMount(t *testing.T) { // scenario: Unstage stale mount
	t.Run("Stale NFS staging", func(t *testing.T) {
		dir, bp := stagingDir(t)
		h := newHost(t)
		h.Fake.Expect(
			timedOut(append([]string{"findmnt", "--mountpoint", bp}, findmntTail...)...),
			ex("umount", "--force", "--lazy", dir),
			findmntMountpoint(dir, notFound),
			findmntMountpoint(dir, notFound),
			ex("rmdir", dir),
		)
		mustUnstage(t, newUnstageService(t, h), dir)
		want := []string{"detected stale mount, attempting to force unmount: " + dir}
		if got := h.Log.Warns(); !slices.Equal(got, want) {
			t.Errorf("warn lines = %q, want %q", got, want)
		}
	})
	t.Run("Other findmnt error is returned", func(t *testing.T) {
		dir, bp := stagingDir(t)
		h := newHost(t)
		h.Fake.Expect(findmntMountpoint(bp, exit(2, "boom")))
		_, err := unstage(context.Background(), newUnstageService(t, h), dir)
		var ee *command.ExitError
		if !errors.As(err, &ee) || ee.Result.ExitCode != 2 {
			t.Errorf("NodeUnstageVolume() error = %v, want the exit 2 *command.ExitError", err)
		}
		if w := h.Log.Warns(); len(w) != 0 {
			t.Errorf("warn lines = %q, want none", w)
		}
	})
}

func TestNodeUnstageVolumeRetry(t *testing.T) { // scenario: Unstage unmount and cleanup
	busyErr := func(dir string) command.Result {
		return exit(1, "rmdir: failed to remove '"+dir+"': Device or resource busy")
	}
	nothingMounted := func(h *host, dir string) {
		h.Fake.Expect(findmntMountpoint(dir+"/block_device", notFound), findmntMountpoint(dir, notFound), findmntMountpoint(dir, notFound))
	}
	t.Run("rmdir busy retry", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			dir, _ := stagingDir(t)
			h := newHost(t)
			nothingMounted(h, dir)
			h.Fake.Expect(exRes(busyErr(dir), "rmdir", dir), exRes(busyErr(dir), "rmdir", dir), ex("rmdir", dir))
			start := time.Now()
			mustUnstage(t, newUnstageService(t, h), dir)
			if d := time.Since(start); d < 2*time.Second {
				t.Errorf("NodeUnstageVolume() took %v, want >= 2s for two busy retries", d)
			}
		})
	})
	t.Run("Retry helper non matching error", func(t *testing.T) {
		dir, _ := stagingDir(t)
		h := newHost(t)
		nothingMounted(h, dir)
		h.Fake.Expect(exRes(exit(1, "rmdir: Directory not empty"), "rmdir", dir))
		_, err := unstage(context.Background(), newUnstageService(t, h), dir)
		var ee *command.ExitError
		if !errors.As(err, &ee) {
			t.Errorf("NodeUnstageVolume() error = %v, want a *command.ExitError", err)
		}
	})
	t.Run("Retry helper cancelled wait", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			dir, _ := stagingDir(t)
			h := newHost(t)
			nothingMounted(h, dir)
			h.Fake.Expect(exRes(busyErr(dir), "rmdir", dir))
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			go func() {
				time.Sleep(500 * time.Millisecond)
				cancel()
			}()
			_, err := unstage(ctx, newUnstageService(t, h), dir)
			if !errors.Is(err, context.Canceled) {
				t.Errorf("NodeUnstageVolume() error = %v, want context.Canceled", err)
			}
		})
	})
}

// blockExpect scripts the lead of a block volume: found, realpath, lsblk, found again, unmount.
func blockExpect(h *host, bp, tran string) {
	src := mountJSON("dev[/sdb]", bp, "devtmpfs")
	h.Fake.Expect(
		findmntMountpoint(bp, src),
		realpathEx(bp, "/dev/sdb"), lsblkOneEx("/dev/sdb", tran),
		findmntMountpoint(bp, src),
		ex("umount", bp),
	)
}

func TestNodeUnstageVolumeBlock(t *testing.T) { // scenario: Unstage block detach hook
	makeBlockDevice := func(t *testing.T, bp string) {
		t.Helper()
		if err := os.WriteFile(bp, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("No detachers", func(t *testing.T) {
		dir, bp := stagingDir(t)
		makeBlockDevice(t, bp)
		h := newHost(t)
		blockExpect(h, bp, "iscsi")
		h.Fake.Expect(ex("rm", bp), ex("rmdir", dir))
		mustUnstage(t, newUnstageService(t, h), dir)
	})
	t.Run("Fake detacher", func(t *testing.T) {
		dir, bp := stagingDir(t)
		makeBlockDevice(t, bp)
		h := newHost(t)
		blockExpect(h, bp, "iscsi")
		h.Fake.Expect(
			realpathEx("/dev/sdb", "/dev/sdb"), lsblkAllEx("/dev/sdb"), realpathEx("/dev/sdb", "/dev/sdb"),
			ex("rm", bp), ex("rmdir", dir),
		)
		det := &fakeDetacher{}
		mustUnstage(t, newUnstageService(t, h, func(o *Options) { o.Detachers = map[string]BlockDetacher{"iscsi": det} }), dir)
		if len(det.devs) != 1 || det.devs[0].Path != "/dev/sdb" || det.devs[0].Tran != "iscsi" {
			t.Errorf("Detach calls = %+v, want one for /dev/sdb over iscsi", det.devs)
		}
	})
	t.Run("Device without a detacher is left alone", func(t *testing.T) {
		dir, bp := stagingDir(t)
		makeBlockDevice(t, bp)
		h := newHost(t)
		blockExpect(h, bp, "sata")
		h.Fake.Expect(
			realpathEx("/dev/sdb", "/dev/sdb"), lsblkAllEx("/dev/sdb"), realpathEx("/dev/sdb", "/dev/sdb"),
			ex("rm", bp), ex("rmdir", dir),
		)
		det := &fakeDetacher{}
		mustUnstage(t, newUnstageService(t, h, func(o *Options) { o.Detachers = map[string]BlockDetacher{"iscsi": det} }), dir)
		if len(det.devs) != 0 {
			t.Errorf("Detach calls = %+v, want none", det.devs)
		}
	})
	t.Run("Device mapper slaves stop at the first handledAll", func(t *testing.T) {
		dir, bp := stagingDir(t)
		makeBlockDevice(t, bp)
		sys := fstest.MapFS{
			"block/dm-0/slaves/sda": &fstest.MapFile{},
			"block/dm-0/slaves/sdb": &fstest.MapFile{},
			"block/dm-0/slaves/sdc": &fstest.MapFile{},
		}
		h := newHost(t, func(o *filesystem.Options) { o.Sys = sys })
		src := mountJSON("dev[/dm-0]", bp, "devtmpfs")
		h.Fake.Expect(
			findmntMountpoint(bp, src),
			realpathEx(bp, "/dev/dm-0"), lsblkOneEx("/dev/dm-0", ""),
			findmntMountpoint(bp, src),
			ex("umount", bp),
			realpathEx("/dev/dm-0", "/dev/dm-0"), lsblkAllEx("/dev/dm-0"), realpathEx("/dev/dm-0", "/dev/dm-0"),
			realpathEx("/dev/dm-0", "/dev/dm-0"), lsblkOneEx("/dev/dm-0", ""),
			realpathEx("/dev/sda", "/dev/sda"), lsblkOneEx("/dev/sda", "sata"),
			realpathEx("/dev/sdb", "/dev/sdb"), lsblkOneEx("/dev/sdb", "iscsi"),
			realpathEx("/dev/sdc", "/dev/sdc"), lsblkOneEx("/dev/sdc", "iscsi"),
			ex("rm", bp), ex("rmdir", dir),
		)
		det := &fakeDetacher{all: true}
		mustUnstage(t, newUnstageService(t, h, func(o *Options) { o.Detachers = map[string]BlockDetacher{"iscsi": det} }), dir)
		if len(det.devs) != 1 || det.devs[0].Path != "/dev/sdb" {
			t.Errorf("Detach calls = %+v, want one for /dev/sdb", det.devs)
		}
	})
	t.Run("Detacher error is returned", func(t *testing.T) {
		dir, bp := stagingDir(t)
		makeBlockDevice(t, bp)
		h := newHost(t)
		blockExpect(h, bp, "iscsi")
		h.Fake.Expect(realpathEx("/dev/sdb", "/dev/sdb"), lsblkAllEx("/dev/sdb"), realpathEx("/dev/sdb", "/dev/sdb"))
		boom := errors.New("logout failed")
		det := &fakeDetacher{err: boom}
		s := newUnstageService(t, h, func(o *Options) { o.Detachers = map[string]BlockDetacher{"iscsi": det} })
		if _, err := unstage(context.Background(), s, dir); !errors.Is(err, boom) {
			t.Errorf("NodeUnstageVolume() error = %v, want %v", err, boom)
		}
	})
}
