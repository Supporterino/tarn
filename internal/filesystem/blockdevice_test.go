package filesystem

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/Supporterino/tarn/internal/command"
)

func bdRealpath(in, out string) command.Expectation {
	return command.Expectation{Argv: []string{"realpath", in}, Result: command.Result{Stdout: []byte(out + "\n")}}
}

func bdLsblk(dev, json string) command.Expectation {
	return command.Expectation{
		Argv:   []string{"lsblk", "-a", "-b", "-J", "-O", dev},
		Result: command.Result{Stdout: []byte(json)},
	}
}

func bdFixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func bdNew(t *testing.T, strategy string, e ...command.Expectation) *Filesystem {
	t.Helper()
	fake := command.NewFake(t, command.Ordered())
	fake.Expect(e...)
	return New(Options{Runner: fake, DetectionStrategy: strategy})
}

func TestGetAllBlockDevices(t *testing.T) { // scenario: Block device queries
	f := bdNew(t, "", command.Expectation{
		Argv:   []string{"lsblk", "-a", "-b", "-l", "-J", "-O"},
		Result: command.Result{Stdout: []byte(bdFixture(t, "lsblk-ablJO.json"))},
	})
	got, err := f.GetAllBlockDevices(context.Background())
	if err != nil || len(got) == 0 {
		t.Errorf("GetAllBlockDevices() = %v, %v, want devices, nil", got, err)
	}
}

func TestGetBlockDevice(t *testing.T) {
	ctx := context.Background()
	t.Run("single device argv", func(t *testing.T) { // scenario: Single device argv
		f := bdNew(t, "",
			bdRealpath("/dev/disk/by-id/x", "/dev/sdb"),
			bdLsblk("/dev/sdb", `{"blockdevices":[{"name":"sdb","path":"/dev/sdb","type":"disk","size":10}]}`))
		got, err := f.GetBlockDevice(ctx, "/dev/disk/by-id/x")
		want := BlockDevice{Name: "sdb", Path: "/dev/sdb", Type: "disk", Size: 10}
		if err != nil || cmp.Diff(want, got) != "" {
			t.Errorf("GetBlockDevice() = %+v, %v, want %+v, nil", got, err, want)
		}
	})
	t.Run("ambiguous result", func(t *testing.T) { // scenario: Ambiguous result
		f := bdNew(t, "", bdRealpath("/dev/sdb", "/dev/sdb"), bdLsblk("/dev/sdb", `{"blockdevices":[]}`))
		_, err := f.GetBlockDevice(ctx, "/dev/sdb")
		if err == nil || err.Error() != "cannot properly find device: /dev/sdb" {
			t.Errorf("GetBlockDevice() error = %v, want cannot properly find device: /dev/sdb", err)
		}
	})
}

func TestIsBlockDevice(t *testing.T) {
	ctx := context.Background()
	lsblkAll := func(json string) command.Expectation {
		return command.Expectation{
			Argv:   []string{"lsblk", "-a", "-b", "-l", "-J", "-O"},
			Result: command.Result{Stdout: []byte(json)},
		}
	}
	t.Run("NFS and SMB sources", func(t *testing.T) { // scenario: NFS and SMB sources
		f := bdNew(t, "")
		for _, dev := range []string{"server:/export", "//server/share"} {
			if got, err := f.IsBlockDevice(ctx, dev); err != nil || got {
				t.Errorf("IsBlockDevice(%q) = %v, %v, want false, nil", dev, got, err)
			}
		}
	})
	t.Run("absolute path with devices listed", func(t *testing.T) { // scenario: Absolute path with devices listed
		p := "/var/lib/kubelet/x/block_device"
		f := bdNew(t, "", bdRealpath(p, p), lsblkAll(`{"blockdevices":[{"name":"sda","path":"/dev/sda"}]}`))
		if got, err := f.IsBlockDevice(ctx, p); err != nil || !got {
			t.Errorf("IsBlockDevice(%q) = %v, %v, want true, nil", p, got, err)
		}
	})
	t.Run("no devices listed", func(t *testing.T) { // scenario: No devices listed
		f := bdNew(t, "", bdRealpath("/dev/sdb", "/dev/sdb"), lsblkAll(`{"blockdevices":[]}`))
		if got, err := f.IsBlockDevice(ctx, "/dev/sdb"); err != nil || got {
			t.Errorf("IsBlockDevice() = %v, %v, want false, nil", got, err)
		}
	})
}

func TestGetDeviceFilesystemInfo(t *testing.T) { // scenario: blkid argv
	f := bdNew(t, "", command.Expectation{
		Argv:   []string{"blkid", "-p", "-o", "export", "/dev/sdb"},
		Result: command.Result{Stdout: []byte(bdFixture(t, "blkid-p-o-export-xfs.txt"))},
	})
	got, err := f.GetDeviceFilesystemInfo(context.Background(), "/dev/sdb")
	if err != nil || got["type"] != "xfs" {
		t.Errorf("GetDeviceFilesystemInfo() = %v, %v, want type xfs, nil", got, err)
	}
}

func TestDeviceIsFormatted(t *testing.T) {
	ctx := context.Background()
	t.Run("lsblk strategy", func(t *testing.T) { // scenario: lsblk strategy
		f := bdNew(t, "", bdRealpath("/dev/sdb", "/dev/sdb"),
			bdLsblk("/dev/sdb", `{"blockdevices":[{"path":"/dev/sdb","fstype":"xfs"}]}`))
		if got, err := f.DeviceIsFormatted(ctx, "/dev/sdb"); err != nil || !got {
			t.Errorf("DeviceIsFormatted() = %v, %v, want true, nil", got, err)
		}
	})
	t.Run("blkid formatted", func(t *testing.T) { // scenario: blkid strategy
		f := bdNew(t, "blkid", command.Expectation{
			Argv:   []string{"blkid", "-p", "-o", "export", "/dev/sdb"},
			Result: command.Result{Stdout: []byte("TYPE=ext4\n")},
		})
		if got, err := f.DeviceIsFormatted(ctx, "/dev/sdb"); err != nil || !got {
			t.Errorf("DeviceIsFormatted() = %v, %v, want true, nil", got, err)
		}
	})
	t.Run("blkid unformatted", func(t *testing.T) { // scenario: blkid unformatted
		f := bdNew(t, "blkid", command.Expectation{
			Argv:   []string{"blkid", "-p", "-o", "export", "/dev/sdb"},
			Result: command.Result{ExitCode: 2},
		})
		if got, err := f.DeviceIsFormatted(ctx, "/dev/sdb"); err != nil || got {
			t.Errorf("DeviceIsFormatted() = %v, %v, want false, nil", got, err)
		}
	})
	t.Run("blkid other error", func(t *testing.T) {
		f := bdNew(t, "blkid", command.Expectation{
			Argv:   []string{"blkid", "-p", "-o", "export", "/dev/sdb"},
			Result: command.Result{ExitCode: 4},
		})
		_, err := f.DeviceIsFormatted(ctx, "/dev/sdb")
		var ee *command.ExitError
		if !errors.As(err, &ee) {
			t.Errorf("DeviceIsFormatted() error = %v, want *command.ExitError", err)
		}
	})
	t.Run("unknown strategy", func(t *testing.T) { // scenario: Unknown strategy
		f := bdNew(t, "file")
		_, err := f.DeviceIsFormatted(ctx, "/dev/sdb")
		if err == nil || err.Error() != "unknown filesystem detection strategy: file" {
			t.Errorf("DeviceIsFormatted() error = %v, want unknown filesystem detection strategy: file", err)
		}
	})
}

func TestTransportDetection(t *testing.T) {
	ctx := context.Background()
	t.Run("partition on an iSCSI disk", func(t *testing.T) { // scenario: Partition on an iSCSI disk
		f := bdNew(t, "",
			bdRealpath("/dev/sdb1", "/dev/sdb1"),
			bdLsblk("/dev/sdb1", `{"blockdevices":[{"path":"/dev/sdb1","pkname":"sdb"}]}`),
			bdRealpath("/dev/sdb", "/dev/sdb"),
			bdLsblk("/dev/sdb", `{"blockdevices":[{"path":"/dev/sdb","pkname":null,"tran":"iscsi"}]}`))
		if got, err := f.DeviceIsIscsi(ctx, "/dev/sdb1"); err != nil || !got {
			t.Errorf("DeviceIsIscsi() = %v, %v, want true, nil", got, err)
		}
	})
	t.Run("local NVMe is reported as NVMe-oF", func(t *testing.T) { // scenario: Local NVMe is reported as NVMe-oF
		f := bdNew(t, "",
			bdRealpath("/dev/nvme0n1", "/dev/nvme0n1"),
			bdLsblk("/dev/nvme0n1", `{"blockdevices":[{"path":"/dev/nvme0n1","tran":"nvme"}]}`))
		if got, err := f.DeviceIsNVMEoF(ctx, "/dev/nvme0n1"); err != nil || !got {
			t.Errorf("DeviceIsNVMEoF() = %v, %v, want true, nil", got, err)
		}
	})
	t.Run("parent is returned", func(t *testing.T) {
		f := bdNew(t, "",
			bdRealpath("/dev/sdb1", "/dev/sdb1"),
			bdLsblk("/dev/sdb1", `{"blockdevices":[{"path":"/dev/sdb1","pkname":"sdb"}]}`),
			bdRealpath("/dev/sdb", "/dev/sdb"),
			bdLsblk("/dev/sdb", `{"blockdevices":[{"path":"/dev/sdb","tran":"sata"}]}`))
		got, err := f.GetBlockDeviceParent(ctx, "/dev/sdb1")
		if err != nil || got.Path != "/dev/sdb" {
			t.Errorf("GetBlockDeviceParent() = %+v, %v, want /dev/sdb, nil", got, err)
		}
	})
}
