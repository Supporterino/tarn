package filesystem

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"
)

// RescanDevice makes the kernel re-read the size of device: multipath -r for a device-mapper
// device, otherwise writing 1 to /sys/block/<name>/device/rescan. A device without a rescan file
// (a node-local disk) is left alone.
//
// Ported from src/utils/filesystem.js rescanDevice. The dm check reuses the realpath already
// needed for the sysfs name: IsBlockDevice has just returned true, so it equals upstream's
// isDeviceMapperDevice without a second lsblk.
func (f *Filesystem) RescanDevice(ctx context.Context, device string) error {
	ok, err := f.IsBlockDevice(ctx, device)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("cannot rescan device %s because it is not a block device", device)
	}
	resolved, err := f.Realpath(ctx, device)
	if err != nil {
		return err
	}
	if strings.Contains(resolved, "dm-") {
		_, err := f.run(ctx, "multipath", []string{"-r", device}, "")
		return err
	}

	sys, err := f.sysFS()
	if err != nil {
		return err
	}
	name := "block/" + path.Base(resolved) + "/device/rescan"
	if _, err := fs.Stat(sys, name); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return fmt.Errorf("filesystem: stat /sys/%s: %w", name, err)
	}
	f.logger.Info("executing filesystem command: echo 1 > /sys/" + name)
	if err := f.writeSys(name, []byte("1")); err != nil {
		return fmt.Errorf("filesystem: rescan %s: %w", device, err)
	}
	return nil
}
