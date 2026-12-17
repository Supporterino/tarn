package filesystem

import (
	"context"
	"slices"
	"strings"
)

// CheckFilesystem runs the filesystem check for fsType on device. opts go to the checking
// program, fsOpts to the filesystem specific checker behind fsck.
//
// Ported from src/utils/filesystem.js checkFilesystem.
func (f *Filesystem) CheckFilesystem(ctx context.Context, device, fsType string, opts, fsOpts []string) error {
	var name string
	var args []string
	switch strings.ToLower(fsType) {
	case "btrfs":
		name, args = "btrfs", append(slices.Clone(opts), "check", device)
	case "ext3", "ext4", "ext4dev":
		name = "fsck"
		args = append(slices.Clone(opts), device, "--")
		args = append(args, fsOpts...)
		args = append(args, "-f", "-p")
	case "ntfs":
		name, args = "ntfsfix", []string{"-d", device}
	case "xfs":
		name, args = "xfs_repair", append([]string{"-o", "force_geometry"}, opts...)
		args = append(args, device)
	default:
		name = "fsck"
		args = append(slices.Clone(opts), device, "--")
		args = append(args, fsOpts...)
	}
	_, err := f.run(ctx, name, args, "")
	return err
}
