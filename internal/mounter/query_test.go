package mounter

import (
	"context"
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/Supporterino/tarn/internal/command"
)

const lsblkOne = `{"blockdevices":[{"name":"sdb","path":"/dev/sdb","type":"disk","size":10}]}`

func ok(out []byte) command.Result { return command.Result{Stdout: out} }

func exit(code int, stderr string) command.Result {
	return command.Result{ExitCode: code, Stderr: []byte(stderr)}
}

func TestGetDeviceMounts(t *testing.T) {
	ctx := context.Background()
	t.Run("mounted device", func(t *testing.T) { // scenario: Mounted device
		m, fake, _ := newTestMounter(t)
		fake.Expect(realpathExp("/dev/disk/by-id/x", "/dev/sdb"),
			command.Expectation{Argv: findmntArgv("--source", "/dev/sdb"), Result: ok(fixture(t, "findmnt-J-source.json"))})
		got, err := m.GetDeviceMounts(ctx, "/dev/disk/by-id/x")
		if err != nil || len(got) != 2 || got[0].Source != "/dev/loop0" || got[1].FsType != "ext4" {
			t.Errorf("GetDeviceMounts() = %+v, %v, want two ext4 mounts", got, err)
		}
	})
	t.Run("not mounted", func(t *testing.T) { // scenario: Not mounted
		m, fake, _ := newTestMounter(t)
		fake.Expect(realpathExp("/dev/sdb", "/dev/sdb"),
			command.Expectation{Argv: findmntArgv("--source", "/dev/sdb"), Result: exit(1, "")},
			realpathExp("/dev/sdb", "/dev/sdb"),
			command.Expectation{Argv: findmntArgv("--source", "/dev/sdb"), Result: exit(1, "")})
		got, err := m.GetDeviceMounts(ctx, "/dev/sdb")
		if err != nil || len(got) != 0 {
			t.Errorf("GetDeviceMounts() = %v, %v, want empty, nil", got, err)
		}
		if mounted, err := m.DeviceIsMounted(ctx, "/dev/sdb"); err != nil || mounted {
			t.Errorf("DeviceIsMounted() = %v, %v, want false, nil", mounted, err)
		}
	})
	t.Run("other failure", func(t *testing.T) {
		m, fake, _ := newTestMounter(t)
		fake.Expect(command.Expectation{Argv: findmntArgv("--source", "srv:/export"), Result: exit(2, "boom")})
		if _, err := m.GetDeviceMounts(ctx, "srv:/export"); err == nil {
			t.Error("GetDeviceMounts() error = nil, want error")
		}
	})
}

func TestDeviceIsMounted(t *testing.T) {
	ctx := context.Background()
	t.Run("mounted", func(t *testing.T) {
		m, fake, _ := newTestMounter(t)
		fake.Expect(realpathExp("/dev/disk/by-id/x", "/dev/sdb"),
			command.Expectation{Argv: findmntArgv("--source", "/dev/sdb"), Result: ok(fixture(t, "findmnt-J-source.json"))})
		if got, err := m.DeviceIsMounted(ctx, "/dev/disk/by-id/x"); err != nil || !got {
			t.Errorf("DeviceIsMounted() = %v, %v, want true, nil", got, err)
		}
	})
	t.Run("non-path source", func(t *testing.T) { // scenario: Non-path source
		m, fake, _ := newTestMounter(t)
		fake.Expect(command.Expectation{Argv: findmntArgv("--source", "srv:/export"), Result: exit(1, "")})
		if got, err := m.DeviceIsMounted(ctx, "srv:/export"); err != nil || got {
			t.Errorf("DeviceIsMounted() = %v, %v, want false, nil", got, err)
		}
	})
	t.Run("smb source is resolved like upstream", func(t *testing.T) {
		m, fake, _ := newTestMounter(t)
		fake.Expect(realpathExp("//srv/share", "/srv/share"),
			command.Expectation{Argv: findmntArgv("--source", "/srv/share"), Result: exit(1, "")})
		if got, err := m.DeviceIsMounted(ctx, "//srv/share"); err != nil || got {
			t.Errorf("DeviceIsMounted() = %v, %v, want false, nil", got, err)
		}
	})
}

func TestPathIsMounted(t *testing.T) {
	ctx := context.Background()
	t.Run("exit codes", func(t *testing.T) { // scenario: Exit codes
		m, fake, _ := newTestMounter(t)
		argv := findmntArgv("--mountpoint", "/x")
		fake.Expect(
			command.Expectation{Argv: argv},
			command.Expectation{Argv: argv, Result: exit(1, "")},
			command.Expectation{Argv: argv, Result: exit(32, "findmnt: /x: No such file or directory\n")},
			command.Expectation{Argv: argv, Result: exit(32, "other")})
		for i, want := range []bool{true, false, false} {
			if got, err := m.PathIsMounted(ctx, "/x"); err != nil || got != want {
				t.Errorf("PathIsMounted() call %d = %v, %v, want %v, nil", i, got, err, want)
			}
		}
		_, err := m.PathIsMounted(ctx, "/x")
		var ee *command.ExitError
		if !errors.As(err, &ee) || ee.Result.ExitCode != 32 {
			t.Errorf("PathIsMounted() error = %v, want *command.ExitError with exit code 32", err)
		}
	})
	t.Run("stale mount timeout", func(t *testing.T) { // scenario: Stale mount timeout
		m, fake, _ := newTestMounter(t)
		fake.Expect(command.Expectation{
			Argv: findmntArgv("--mountpoint", "/x"),
			Err:  &command.ExitError{TimedOut: true, Err: command.ErrTimeout},
		})
		if _, err := m.PathIsMounted(ctx, "/x"); !errors.Is(err, command.ErrTimeout) {
			t.Errorf("PathIsMounted() error = %v, want command.ErrTimeout", err)
		}
	})
}

func TestDeviceIsMountedAtPath(t *testing.T) {
	ctx := context.Background()
	t.Run("block device at staging path", func(t *testing.T) { // scenario: Block device at staging path
		m, fake, _ := newTestMounter(t)
		fake.Expect(realpathExp("/dev/sdb", "/dev/sdb"),
			command.Expectation{Argv: findmntArgv("--source", "/dev/sdb", "--mountpoint", "/stage")})
		if got, err := m.DeviceIsMountedAtPath(ctx, "/dev/sdb", "/stage"); err != nil || !got {
			t.Errorf("DeviceIsMountedAtPath() = %v, %v, want true, nil", got, err)
		}
	})
	t.Run("smb source not resolved", func(t *testing.T) { // scenario: SMB source not resolved
		m, fake, _ := newTestMounter(t)
		fake.Expect(command.Expectation{Argv: findmntArgv("--source", "//srv/share", "--mountpoint", "/mnt/s"), Result: exit(1, "")})
		if got, err := m.DeviceIsMountedAtPath(ctx, "//srv/share", "/mnt/s"); err != nil || got {
			t.Errorf("DeviceIsMountedAtPath() = %v, %v, want false, nil", got, err)
		}
	})
	t.Run("other failure", func(t *testing.T) {
		m, fake, _ := newTestMounter(t)
		fake.Expect(command.Expectation{Argv: findmntArgv("--source", "srv:/e", "--mountpoint", "/m"), Result: exit(2, "boom")})
		if _, err := m.DeviceIsMountedAtPath(ctx, "srv:/e", "/m"); err == nil {
			t.Error("DeviceIsMountedAtPath() error = nil, want error")
		}
	})
}

func TestGetMountDetails(t *testing.T) {
	ctx := context.Background()
	t.Run("usage columns", func(t *testing.T) { // scenario: Usage columns
		m, fake, _ := newTestMounter(t)
		fake.Expect(command.Expectation{
			Argv:   []string{"findmnt", "--mountpoint", "/mnt/v", "--output", "source,target,fstype,label,options,avail,size,used", "-b", "-J", "--nofsroot"},
			Result: ok(fixture(t, "findmnt-J-mountpoint-avail.json")),
		})
		got, err := m.GetMountDetails(ctx, "/mnt/v", []string{"avail", "size", "used"}, nil)
		if err != nil || got.Avail != 1020104704 || got.Size != 1063256064 || got.Used != 43151360 {
			t.Errorf("GetMountDetails() = %+v, %v, want usage filled", got, err)
		}
	})
	t.Run("not mounted", func(t *testing.T) { // scenario: Not mounted
		m, fake, _ := newTestMounter(t)
		fake.Expect(command.Expectation{Argv: findmntArgv("--mountpoint", "/mnt/v"), Result: exit(1, "")})
		_, err := m.GetMountDetails(ctx, "/mnt/v", nil, nil)
		var ee *command.ExitError
		if !errors.As(err, &ee) {
			t.Errorf("GetMountDetails() error = %v, want *command.ExitError", err)
		}
	})
	t.Run("empty list", func(t *testing.T) {
		m, fake, _ := newTestMounter(t)
		fake.Expect(command.Expectation{Argv: findmntArgv("--mountpoint", "/mnt/v"), Result: ok([]byte(`{"filesystems":[]}`))})
		if _, err := m.GetMountDetails(ctx, "/mnt/v", nil, nil); err == nil {
			t.Error("GetMountDetails() error = nil, want error")
		}
	})
	t.Run("invalid json", func(t *testing.T) {
		m, fake, _ := newTestMounter(t)
		fake.Expect(command.Expectation{Argv: findmntArgv("--mountpoint", "/mnt/v"), Result: ok([]byte(`nope`))})
		if _, err := m.GetMountDetails(ctx, "/mnt/v", nil, nil); err == nil {
			t.Error("GetMountDetails() error = nil, want error")
		}
	})
}

func TestGetMountOptions(t *testing.T) { // scenario: mtab options
	m, fake, _ := newTestMounter(t)
	fake.Expect(command.Expectation{
		Argv:   append(findmntArgv("--mountpoint", "/mnt/v"), "-m"),
		Result: ok([]byte(`{"filesystems":[{"source":"/dev/sdb","target":"/mnt/v","fstype":"ext4","label":null,"options":"rw,relatime"}]}`)),
	})
	got, err := m.GetMountOptions(context.Background(), "/mnt/v")
	if want := []string{"rw", "relatime"}; err != nil || cmp.Diff(want, got) != "" {
		t.Errorf("GetMountOptions() = %v, %v, want %v, nil", got, err, want)
	}
}

func TestMountPointDeviceAndFsType(t *testing.T) {
	ctx := context.Background()
	one := func(source, fstype string) command.Expectation {
		return command.Expectation{
			Argv:   findmntArgv("--mountpoint", "/p"),
			Result: ok([]byte(`{"filesystems":[{"source":"` + source + `","target":"/p","fstype":"` + fstype + `","label":null,"options":"rw"}]}`)),
		}
	}
	t.Run("regular mount", func(t *testing.T) { // scenario: Regular mount
		m, fake, _ := newTestMounter(t)
		fake.Expect(one("/dev/sdb ", "ext4"), one("/dev/sdb ", "ext4"))
		if got, err := m.GetMountPointDevice(ctx, "/p"); err != nil || got != "/dev/sdb" {
			t.Errorf("GetMountPointDevice() = %q, %v, want /dev/sdb, nil", got, err)
		}
		if got, err := m.GetMountPointFsType(ctx, "/p"); err != nil || got != "ext4" {
			t.Errorf("GetMountPointFsType() = %q, %v, want ext4, nil", got, err)
		}
	})
	t.Run("bind-mounted device node", func(t *testing.T) { // scenario: Bind-mounted device node
		m, fake, _ := newTestMounter(t)
		fake.Expect(one("dev[/sdb]", "devtmpfs"))
		if got, err := m.GetMountPointDevice(ctx, "/p"); err != nil || got != "/dev/sdb" {
			t.Errorf("GetMountPointDevice() = %q, %v, want /dev/sdb, nil", got, err)
		}
	})
	t.Run("errors", func(t *testing.T) {
		m, fake, _ := newTestMounter(t)
		fake.Expect(command.Expectation{Argv: findmntArgv("--mountpoint", "/p"), Result: exit(1, "")},
			command.Expectation{Argv: findmntArgv("--mountpoint", "/p"), Result: exit(1, "")})
		if _, err := m.GetMountPointDevice(ctx, "/p"); err == nil {
			t.Error("GetMountPointDevice() error = nil, want error")
		}
		if _, err := m.GetMountPointFsType(ctx, "/p"); err == nil {
			t.Error("GetMountPointFsType() error = nil, want error")
		}
	})
}

func TestIsBindMountedBlockDevice(t *testing.T) {
	ctx := context.Background()
	details := func(fstype string) command.Expectation {
		return command.Expectation{
			Argv:   findmntArgv("--mountpoint", "/pub"),
			Result: ok([]byte(`{"filesystems":[{"source":"dev[/sdb]","target":"/pub","fstype":"` + fstype + `","label":null,"options":"rw"}]}`)),
		}
	}
	isMounted := command.Expectation{Argv: findmntArgv("--mountpoint", "/pub")}
	blockCalls := []command.Expectation{
		realpathExp("/pub", "/pub"),
		{Argv: []string{"lsblk", "-a", "-b", "-l", "-J", "-O"}, Result: ok([]byte(lsblkOne))},
	}
	t.Run("block volume publish path", func(t *testing.T) { // scenario: Block volume publish path
		m, fake, _ := newTestMounter(t)
		fake.Expect(isMounted, details("devtmpfs"))
		fake.Expect(blockCalls...)
		if got, err := m.IsBindMountedBlockDevice(ctx, "/pub"); err != nil || !got {
			t.Errorf("IsBindMountedBlockDevice() = %v, %v, want true, nil", got, err)
		}
	})
	t.Run("filesystem volume", func(t *testing.T) { // scenario: Filesystem volume
		m, fake, _ := newTestMounter(t)
		fake.Expect(isMounted, details("ext4"))
		fake.Expect(blockCalls...)
		if got, err := m.IsBindMountedBlockDevice(ctx, "/pub"); err != nil || got {
			t.Errorf("IsBindMountedBlockDevice() = %v, %v, want false, nil", got, err)
		}
	})
	t.Run("not mounted", func(t *testing.T) { // scenario: Not mounted
		m, fake, _ := newTestMounter(t)
		fake.Expect(command.Expectation{Argv: findmntArgv("--mountpoint", "/pub"), Result: exit(1, "")})
		if got, err := m.IsBindMountedBlockDevice(ctx, "/pub"); err != nil || got {
			t.Errorf("IsBindMountedBlockDevice() = %v, %v, want false, nil", got, err)
		}
		if n := len(fake.Calls()); n != 1 {
			t.Errorf("calls = %d, want 1", n)
		}
	})
	t.Run("errors", func(t *testing.T) {
		m, fake, _ := newTestMounter(t)
		fake.Expect(isMounted, details("devtmpfs"), command.Expectation{Argv: []string{"realpath", "/pub"}, Result: exit(1, "x")})
		if _, err := m.IsBindMountedBlockDevice(ctx, "/pub"); err == nil {
			t.Error("IsBindMountedBlockDevice() error = nil, want error")
		}
	})
}
