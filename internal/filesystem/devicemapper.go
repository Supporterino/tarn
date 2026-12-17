package filesystem

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// dmEntry is one device-mapper device with the block devices it is built on.
type dmEntry struct {
	dm     string   // /dev/<dm>
	slaves []string // /dev/<slave>, in sysfs order
}

// dmMap reads the device-mapper map: every symlink in <dev>/mapper names a dm-N device whose
// slaves are listed in <sys>/block/dm-N/slaves. A missing mapper directory (no multipath) is an
// empty map. The result is ordered by mapper name, as ls prints it.
//
// Ported from src/utils/filesystem.js getAllDeviceMapperDevices and
// getAllDeviceMapperSlaveDevices. Upstream runs a sh -c loop over `ls -la /dev/mapper/*`; the
// port reads the trees directly (ADR 0006). A dm device without a slaves directory gets an empty
// slave list where upstream would emit a bogus "/dev/" entry.
func (f *Filesystem) dmMap() ([]dmEntry, error) {
	dev, err := f.devFS()
	if err != nil {
		return nil, err
	}
	sys, err := f.sysFS()
	if err != nil {
		return nil, err
	}
	entries, err := fs.ReadDir(dev, "mapper")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("filesystem: read /dev/mapper: %w", err)
	}
	var out []dmEntry
	for _, e := range entries {
		if e.Type()&fs.ModeSymlink == 0 { // skips "control"
			continue
		}
		target, err := fs.ReadLink(dev, "mapper/"+e.Name())
		if err != nil {
			return nil, fmt.Errorf("filesystem: read link /dev/mapper/%s: %w", e.Name(), err)
		}
		dm := path.Base(target)
		slaves, err := dmSlaves(sys, dm)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		out = append(out, dmEntry{dm: "/dev/" + dm, slaves: slaves})
	}
	return out, nil
}

// dmSlaves returns /dev/<slave> for every entry of <sys>/block/<kname>/slaves.
func dmSlaves(sys fs.FS, kname string) ([]string, error) {
	entries, err := fs.ReadDir(sys, "block/"+kname+"/slaves")
	if err != nil {
		return nil, fmt.Errorf("filesystem: read /sys/block/%s/slaves: %w", kname, err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, "/dev/"+e.Name())
	}
	return out, nil
}

// GetAllDeviceMapperDevices returns /dev/<dm> for every device-mapper device with a symlink in
// /dev/mapper.
//
// Ported from src/utils/filesystem.js getAllDeviceMapperDevices.
func (f *Filesystem) GetAllDeviceMapperDevices(ctx context.Context) ([]string, error) {
	m, err := f.dmMap()
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range m {
		out = append(out, e.dm)
	}
	return out, nil
}

// GetAllDeviceMapperSlaveDevices returns /dev/<slave> for the slaves of every device-mapper
// device.
//
// Ported from src/utils/filesystem.js getAllDeviceMapperSlaveDevices.
func (f *Filesystem) GetAllDeviceMapperSlaveDevices(ctx context.Context) ([]string, error) {
	m, err := f.dmMap()
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range m {
		out = append(out, e.slaves...)
	}
	return out, nil
}

// GetDeviceMapperDeviceSlaves returns /dev/<slave> for the slaves of device, read from
// /sys/block/<kname>/slaves.
//
// Ported from src/utils/filesystem.js getDeviceMapperDeviceSlaves.
func (f *Filesystem) GetDeviceMapperDeviceSlaves(ctx context.Context, device string) ([]string, error) {
	sys, err := f.sysFS()
	if err != nil {
		return nil, err
	}
	bd, err := f.GetBlockDevice(ctx, device)
	if err != nil {
		return nil, err
	}
	return dmSlaves(sys, bd.KName)
}

// GetDeviceMapperDeviceFromSlaves returns the first /dev/<dm> whose slaves match slaves: with
// matchAll false any common slave matches, with matchAll true the two slave sets must be equal.
// No match is ("", nil).
//
// Ported from src/utils/filesystem.js getDeviceMapperDeviceFromSlaves.
func (f *Filesystem) GetDeviceMapperDeviceFromSlaves(ctx context.Context, slaves []string, matchAll bool) (string, error) {
	m, err := f.dmMap()
	if err != nil {
		return "", err
	}
	for _, e := range m {
		n := 0
		for _, s := range slaves {
			if slices.Contains(e.slaves, s) {
				n++
			}
		}
		if !matchAll && n > 0 {
			return e.dm, nil
		}
		if n > 0 && n == len(e.slaves) && len(e.slaves) == len(slaves) {
			return e.dm, nil
		}
	}
	return "", nil
}

// IsDeviceMapperDevice reports whether device is a block device whose real path contains "dm-".
//
// Ported from src/utils/filesystem.js isDeviceMapperDevice.
func (f *Filesystem) IsDeviceMapperDevice(ctx context.Context, device string) (bool, error) {
	ok, err := f.IsBlockDevice(ctx, device)
	if err != nil || !ok {
		return false, err
	}
	resolved, err := f.Realpath(ctx, device)
	if err != nil {
		return false, err
	}
	return strings.Contains(resolved, "dm-"), nil
}
