package filesystem

import (
	"context"
	"slices"
)

// FormatOptions returns the mkfs options for fsType: -m 0 (no reserved blocks) in front of
// customOptions for ext3, ext4 and ext4dev. It never changes customOptions.
//
// Ported from src/driver/index.js NodeStageVolume.
func FormatOptions(fsType string, customOptions []string) []string {
	switch fsType {
	case "ext3", "ext4", "ext4dev":
		return append([]string{"-m", "0"}, customOptions...)
	}
	return slices.Clone(customOptions)
}

// FormatDevice runs mkfs.<fsType> with opts on device; vfat gets -I so that a whole disk can be
// formatted.
//
// Ported from src/utils/filesystem.js formatDevice.
func (f *Filesystem) FormatDevice(ctx context.Context, device, fsType string, opts []string) error {
	args := slices.Clone(opts)
	if fsType == "vfat" {
		args = append(args, "-I")
	}
	args = append(args, device)
	_, err := f.run(ctx, "mkfs."+fsType, args, "")
	return err
}
