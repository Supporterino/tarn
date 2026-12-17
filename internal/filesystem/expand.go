package filesystem

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Supporterino/tarn/internal/command"
)

// ExpandFilesystem grows the filesystem of type fsType to fill its device. device is the block
// device, or the mount path for btrfs and xfs.
//
// An unsupported fsType is an error; upstream runs exec(undefined) and fails obscurely.
//
// Ported from src/utils/filesystem.js expandFilesystem.
func (f *Filesystem) ExpandFilesystem(ctx context.Context, device, fsType string, opts []string) error {
	var name string
	var args []string
	switch strings.ToLower(fsType) {
	case "btrfs":
		name, args = "btrfs", []string{"filesystem", "resize", "max", device}
	case "exfat":
		return nil
	case "ext3", "ext4", "ext4dev":
		name, args = "resize2fs", append(slices.Clone(opts), device)
	case "ntfs":
		for _, a := range [][]string{{"-c", device}, {"-n", device}} {
			if _, err := f.run(ctx, "ntfsresize", a, ""); err != nil {
				return err
			}
		}
		name, args = "ntfsresize", append([]string{"-P", "-f"}, opts...)
		args = append(args, device)
	case "xfs":
		name, args = "xfs_growfs", append(slices.Clone(opts), device)
	case "vfat":
		name, args = "fatresize", append(slices.Clone(opts), "-s", "max", device)
	default:
		return fmt.Errorf("unsupported filesystem type for expand: %s", fsType)
	}
	if _, err := f.run(ctx, name, args, ""); err != nil {
		return err
	}
	if strings.ToLower(fsType) == "ntfs" {
		_, err := f.run(ctx, "ntfsfix", []string{"-d", device}, "")
		return err
	}
	return nil
}

// ExpandPartition grows the partition device to the end of its disk with growpart. A device
// without a partition number is left alone. Every growpart failure is swallowed, as upstream
// does; only an unexpected one (anything but "could only be grown by") is logged, as a warning.
//
// Ported from src/utils/filesystem.js expandPartition.
func (f *Filesystem) ExpandPartition(ctx context.Context, device string) error {
	if _, err := f.GetBlockDevice(ctx, device); err != nil {
		return err
	}
	info, err := f.GetDeviceFilesystemInfo(ctx, device)
	if err != nil {
		return err
	}
	parent, err := f.GetBlockDeviceParent(ctx, device)
	if err != nil {
		return err
	}
	number := info["part_entry_number"]
	if number == "" {
		return nil
	}
	if _, err := f.run(ctx, "growpart", []string{parent.Path, number}, ""); err != nil {
		var ee *command.ExitError
		if errors.As(err, &ee) && ee.Result.ExitCode == 1 && bytes.Contains(ee.Result.Stdout, []byte("could only be grown by")) {
			return nil
		}
		f.logger.Warn(fmt.Sprintf("failed to expand partition: %s: %v", device, err))
	}
	return nil
}
