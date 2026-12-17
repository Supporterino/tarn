package filesystem

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Supporterino/tarn/internal/command"
)

// GetAllBlockDevices lists every block device, flat, as lsblk -a -b -l -J -O reports them.
//
// Ported from src/utils/filesystem.js getAllBlockDevices.
func (f *Filesystem) GetAllBlockDevices(ctx context.Context) ([]BlockDevice, error) {
	res, err := f.run(ctx, "lsblk", []string{"-a", "-b", "-l", "-J", "-O"}, "")
	if err != nil {
		return nil, err
	}
	return ParseLsblk(res.Stdout)
}

// GetBlockDevice returns the block device behind device (after realpath). Any result other than
// exactly one device is an error.
//
// Ported from src/utils/filesystem.js getBlockDevice.
func (f *Filesystem) GetBlockDevice(ctx context.Context, device string) (BlockDevice, error) {
	device, err := f.Realpath(ctx, device)
	if err != nil {
		return BlockDevice{}, err
	}
	res, err := f.run(ctx, "lsblk", []string{"-a", "-b", "-J", "-O", device}, "")
	if err != nil {
		return BlockDevice{}, err
	}
	devs, err := ParseLsblk(res.Stdout)
	if err != nil {
		return BlockDevice{}, err
	}
	if len(devs) != 1 {
		return BlockDevice{}, fmt.Errorf("cannot properly find device: %s", device)
	}
	return devs[0], nil
}

// IsBlockDevice keeps upstream's effective result: a device not starting with "/" (NFS) or
// starting with "//" (SMB) is not a block device and runs no command; otherwise the answer is
// true exactly when lsblk lists any device at all. Upstream's blockdevices.some(async ...)
// callback returns a promise, which is always truthy, so the device path is never compared;
// IsBindMountedBlockDevice depends on this quirk.
//
// Ported from src/utils/filesystem.js isBlockDevice.
func (f *Filesystem) IsBlockDevice(ctx context.Context, device string) (bool, error) {
	if !strings.HasPrefix(device, "/") || strings.HasPrefix(device, "//") {
		return false, nil
	}
	if _, err := f.Realpath(ctx, device); err != nil {
		return false, err
	}
	devs, err := f.GetAllBlockDevices(ctx)
	if err != nil {
		return false, err
	}
	return len(devs) > 0, nil
}

// GetDeviceFilesystemInfo returns the properties blkid -p -o export reports for device.
//
// Ported from src/utils/filesystem.js getDeviceFilesystemInfo.
func (f *Filesystem) GetDeviceFilesystemInfo(ctx context.Context, device string) (map[string]string, error) {
	res, err := f.run(ctx, "blkid", []string{"-p", "-o", "export", device}, "")
	if err != nil {
		return nil, err
	}
	return ParseBlkidExport(res.Stdout), nil
}

// DeviceIsFormatted reports whether device carries a filesystem, detected with the configured
// strategy: lsblk (fstype) or blkid (type; exit code 2 means nothing found). Any other strategy
// is an error.
//
// Ported from src/utils/filesystem.js deviceIsFormatted.
func (f *Filesystem) DeviceIsFormatted(ctx context.Context, device string) (bool, error) {
	switch s := f.strategy(); s {
	case "lsblk":
		bd, err := f.GetBlockDevice(ctx, device)
		if err != nil {
			return false, err
		}
		return bd.FsType != "", nil
	case "blkid":
		info, err := f.GetDeviceFilesystemInfo(ctx, device)
		var ee *command.ExitError
		if errors.As(err, &ee) && ee.Result.ExitCode == 2 {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		return info["type"] != "", nil
	default:
		return false, fmt.Errorf("unknown filesystem detection strategy: %s", s)
	}
}

// GetBlockDeviceParent follows pkname up to the top-level device of device.
//
// Ported from src/utils/filesystem.js getBlockDeviceParent.
func (f *Filesystem) GetBlockDeviceParent(ctx context.Context, device string) (BlockDevice, error) {
	bd, err := f.GetBlockDevice(ctx, device)
	for err == nil && bd.PKName != "" {
		bd, err = f.GetBlockDevice(ctx, "/dev/"+bd.PKName)
	}
	return bd, err
}

// DeviceIsIscsi reports whether the top-level device of device is reached over iSCSI.
//
// Ported from src/utils/filesystem.js deviceIsIscsi.
func (f *Filesystem) DeviceIsIscsi(ctx context.Context, device string) (bool, error) {
	return f.parentHasTran(ctx, device, "iscsi")
}

// DeviceIsNVMEoF reports whether the top-level device of device has transport "nvme". A local
// NVMe disk reports it too, as upstream does.
//
// Ported from src/utils/filesystem.js deviceIsNVMEoF.
func (f *Filesystem) DeviceIsNVMEoF(ctx context.Context, device string) (bool, error) {
	return f.parentHasTran(ctx, device, "nvme")
}

func (f *Filesystem) parentHasTran(ctx context.Context, device, tran string) (bool, error) {
	p, err := f.GetBlockDeviceParent(ctx, device)
	if err != nil {
		return false, err
	}
	return p.Tran == tran, nil
}
