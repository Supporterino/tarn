package filesystem

import (
	"context"
	"testing"

	"github.com/Supporterino/tarn/internal/command"
)

const bdTwoParts = `{"blockdevices":[{"path":"/dev/sdb","type":"disk","pttype":"gpt","children":[
 {"path":"/dev/sdb1","maj:min":"8:17","type":"part","size":1073741824},
 {"path":"/dev/sdb2","maj:min":"8:18","type":"part","size":4294967296}]}]}`

func bdDevice(json string) []command.Expectation {
	return []command.Expectation{bdRealpath("/dev/sdb", "/dev/sdb"), bdLsblk("/dev/sdb", json)}
}

func TestPartitionQueries(t *testing.T) {
	ctx := context.Background()
	t.Run("largest and last partition", func(t *testing.T) { // scenario: Largest and last partition
		f := bdNew(t, "", bdDevice(bdTwoParts)...)
		if got, err := f.GetBlockDeviceLargestPartition(ctx, "/dev/sdb"); err != nil || got != "/dev/sdb2" {
			t.Errorf("GetBlockDeviceLargestPartition() = %q, %v, want /dev/sdb2, nil", got, err)
		}
		f = bdNew(t, "", bdDevice(bdTwoParts)...)
		if got, err := f.GetBlockDeviceLastPartition(ctx, "/dev/sdb"); err != nil || got != "/dev/sdb2" {
			t.Errorf("GetBlockDeviceLastPartition() = %q, %v, want /dev/sdb2, nil", got, err)
		}
		f = bdNew(t, "", bdDevice(bdTwoParts)...)
		if got, err := f.GetBlockDevicePartitionCount(ctx, "/dev/sdb"); err != nil || got != 2 {
			t.Errorf("GetBlockDevicePartitionCount() = %d, %v, want 2, nil", got, err)
		}
		f = bdNew(t, "", bdDevice(bdTwoParts)...)
		if got, err := f.GetBlockDeviceHasPartitionTable(ctx, "/dev/sdb"); err != nil || !got {
			t.Errorf("GetBlockDeviceHasPartitionTable() = %v, %v, want true, nil", got, err)
		}
	})
	t.Run("largest keeps the first on a tie", func(t *testing.T) {
		f := bdNew(t, "", bdDevice(`{"blockdevices":[{"path":"/dev/sdb","children":[
 {"path":"/dev/sdb1","maj:min":"8:17","type":"part","size":5},
 {"path":"/dev/sdb2","maj:min":"8:18","type":"part","size":5}]}]}`)...)
		if got, err := f.GetBlockDeviceLargestPartition(ctx, "/dev/sdb"); err != nil || got != "/dev/sdb1" {
			t.Errorf("GetBlockDeviceLargestPartition() = %q, %v, want /dev/sdb1, nil", got, err)
		}
	})
	t.Run("string minor comparison kept", func(t *testing.T) { // scenario: String minor comparison kept
		f := bdNew(t, "", bdDevice(`{"blockdevices":[{"path":"/dev/nvme0n1","children":[
 {"path":"/dev/nvme0n1p9","maj:min":"259:9","type":"part"},
 {"path":"/dev/nvme0n1p10","maj:min":"259:10","type":"part"}]}]}`)...)
		if got, err := f.GetBlockDeviceLastPartition(ctx, "/dev/sdb"); err != nil || got != "/dev/nvme0n1p9" {
			t.Errorf("GetBlockDeviceLastPartition() = %q, %v, want /dev/nvme0n1p9, nil", got, err)
		}
	})
	t.Run("no children", func(t *testing.T) { // scenario: No children
		const disk = `{"blockdevices":[{"path":"/dev/sdb","type":"disk"}]}`
		f := bdNew(t, "", bdDevice(disk)...)
		if got, err := f.GetBlockDeviceLargestPartition(ctx, "/dev/sdb"); err != nil || got != "" {
			t.Errorf("GetBlockDeviceLargestPartition() = %q, %v, want empty, nil", got, err)
		}
		f = bdNew(t, "", bdDevice(disk)...)
		if got, err := f.GetBlockDeviceLastPartition(ctx, "/dev/sdb"); err != nil || got != "" {
			t.Errorf("GetBlockDeviceLastPartition() = %q, %v, want empty, nil", got, err)
		}
		f = bdNew(t, "", bdDevice(disk)...)
		if got, err := f.GetBlockDevicePartitionCount(ctx, "/dev/sdb"); err != nil || got != 0 {
			t.Errorf("GetBlockDevicePartitionCount() = %d, %v, want 0, nil", got, err)
		}
	})
	t.Run("children without partitions", func(t *testing.T) {
		f := bdNew(t, "", bdDevice(`{"blockdevices":[{"path":"/dev/sdb","children":[{"path":"/dev/mapper/x","type":"lvm"}]}]}`)...)
		_, err := f.GetBlockDeviceLargestPartition(ctx, "/dev/sdb")
		if err == nil || err.Error() != "device /dev/sdb has no partitions" {
			t.Errorf("GetBlockDeviceLargestPartition() error = %v, want device /dev/sdb has no partitions", err)
		}
	})
}

func bdSfdisk(stdin string) command.Expectation {
	return command.Expectation{Argv: []string{"sfdisk", "/dev/sdb"}, Stdin: &stdin}
}

func TestPartitionDevice(t *testing.T) {
	ctx := context.Background()
	t.Run("DOS NTFS partition", func(t *testing.T) { // scenario: DOS NTFS partition
		f := bdNew(t, "", bdSfdisk("label: dos\n"), bdSfdisk("type=07\n"))
		if err := f.PartitionDevice(ctx, "/dev/sdb", "dos", "07"); err != nil {
			t.Errorf("PartitionDevice() error = %v, want nil", err)
		}
	})
	t.Run("defaults", func(t *testing.T) {
		f := bdNew(t, "", bdSfdisk("label: gpt\n"), bdSfdisk("type=0FC63DAF-8483-4772-8E79-3D69D8477DE4\n"))
		if err := f.PartitionDevice(ctx, "/dev/sdb", "", ""); err != nil {
			t.Errorf("PartitionDevice() error = %v, want nil", err)
		}
	})
}

func TestPartitionDeviceWindows(t *testing.T) {
	ctx := context.Background()
	t.Run("Windows layout", func(t *testing.T) { // scenario: Windows layout
		e := append(bdDevice(`{"blockdevices":[{"path":"/dev/sdb","type":"disk"}]}`),
			bdSfdisk("label: gpt\n"),
			bdSfdisk("size=16M,type=E3C9E316-0B5C-4DB8-817D-F92DF00215AE\ntype=EBD0A0A2-B9E5-4433-87C0-68B6B72699C7\n"))
		f := bdNew(t, "", e...)
		if err := f.PartitionDeviceWindows(ctx, "/dev/sdb"); err != nil {
			t.Errorf("PartitionDeviceWindows() error = %v, want nil", err)
		}
	})
	t.Run("not a disk", func(t *testing.T) { // scenario: Not a disk
		f := bdNew(t, "", bdDevice(`{"blockdevices":[{"path":"/dev/sdb","type":"part"}]}`)...)
		err := f.PartitionDeviceWindows(ctx, "/dev/sdb")
		if err == nil || err.Error() != "cannot partition device of type: part" {
			t.Errorf("PartitionDeviceWindows() error = %v, want cannot partition device of type: part", err)
		}
	})
}
