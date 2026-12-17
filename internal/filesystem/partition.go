package filesystem

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// partitions returns the children of device whose type is part.
func (f *Filesystem) partitions(ctx context.Context, device string) ([]BlockDevice, error) {
	bd, err := f.GetBlockDevice(ctx, device)
	if err != nil {
		return nil, err
	}
	var parts []BlockDevice
	for _, c := range bd.Children {
		if c.Type == "part" {
			parts = append(parts, c)
		}
	}
	if len(bd.Children) > 0 && len(parts) == 0 {
		// Upstream crashes reading child.path of undefined here.
		return nil, fmt.Errorf("device %s has no partitions", device)
	}
	return parts, nil
}

// GetBlockDeviceLargestPartition returns the path of the largest partition of device (the
// first one on a tie), or "" when it has no children.
//
// Ported from src/utils/filesystem.js getBlockDeviceLargestPartition.
func (f *Filesystem) GetBlockDeviceLargestPartition(ctx context.Context, device string) (string, error) {
	parts, err := f.partitions(ctx, device)
	if err != nil || len(parts) == 0 {
		return "", err
	}
	largest := parts[0]
	for _, p := range parts[1:] {
		if p.Size > largest.Size {
			largest = p
		}
	}
	return largest.Path, nil
}

// GetBlockDeviceLastPartition returns the path of the partition with the greatest minor number,
// or "" when device has no children. Minors are compared as strings, as upstream does, so 9 is
// greater than 10.
//
// Ported from src/utils/filesystem.js getBlockDeviceLastPartition.
func (f *Filesystem) GetBlockDeviceLastPartition(ctx context.Context, device string) (string, error) {
	parts, err := f.partitions(ctx, device)
	if err != nil || len(parts) == 0 {
		return "", err
	}
	minor := func(p BlockDevice) string {
		_, m, _ := strings.Cut(p.MajMin, ":")
		return m
	}
	last := parts[0]
	for _, p := range parts[1:] {
		if minor(p) > minor(last) {
			last = p
		}
	}
	return last.Path, nil
}

// GetBlockDevicePartitionCount returns the number of partitions of device.
//
// Ported from src/utils/filesystem.js getBlockDevicePartitionCount.
func (f *Filesystem) GetBlockDevicePartitionCount(ctx context.Context, device string) (int, error) {
	bd, err := f.GetBlockDevice(ctx, device)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, c := range bd.Children {
		if c.Type == "part" {
			n++
		}
	}
	return n, nil
}

// GetBlockDeviceHasPartitionTable reports whether device has a partition table type.
//
// Ported from src/utils/filesystem.js getBlockDeviceHasParitionTable (sic).
func (f *Filesystem) GetBlockDeviceHasPartitionTable(ctx context.Context, device string) (bool, error) {
	bd, err := f.GetBlockDevice(ctx, device)
	if err != nil {
		return false, err
	}
	return bd.PtType != "", nil
}

// PartitionDevice writes a partition table of the given label (default gpt) and one partition of
// partType (default the Linux filesystem GUID) with sfdisk.
//
// Ported from src/utils/filesystem.js partitionDevice.
func (f *Filesystem) PartitionDevice(ctx context.Context, device, label, partType string) error {
	if label == "" {
		label = "gpt"
	}
	if partType == "" {
		partType = "0FC63DAF-8483-4772-8E79-3D69D8477DE4"
	}
	if _, err := f.run(ctx, "sfdisk", []string{device}, "label: "+label+"\n"); err != nil {
		return err
	}
	_, err := f.run(ctx, "sfdisk", []string{device}, "type="+partType+"\n")
	return err
}

// PartitionDeviceWindows writes the GPT layout Windows expects: a 16M Microsoft reserved
// partition followed by a basic data partition. device must be a whole disk.
//
// Ported from src/utils/filesystem.js partitionDeviceWindows (upstream's size break is a no-op,
// so the MSR is always 16M).
func (f *Filesystem) PartitionDeviceWindows(ctx context.Context, device string) error {
	bd, err := f.GetBlockDevice(ctx, device)
	if err != nil {
		return err
	}
	if bd.Type != "disk" {
		return errors.New("cannot partition device of type: " + bd.Type)
	}
	if _, err := f.run(ctx, "sfdisk", []string{device}, "label: gpt\n"); err != nil {
		return err
	}
	layout := "size=16M,type=E3C9E316-0B5C-4DB8-817D-F92DF00215AE\n" +
		"type=EBD0A0A2-B9E5-4433-87C0-68B6B72699C7\n"
	_, err = f.run(ctx, "sfdisk", []string{device}, layout)
	return err
}
