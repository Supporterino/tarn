package node

import (
	"context"
	"os"

	"github.com/Supporterino/tarn/internal/filesystem"
	"github.com/Supporterino/tarn/internal/mounter"
)

// Mounter is the part of [mounter.Mounter] the node service uses.
type Mounter interface {
	PathIsMounted(ctx context.Context, path string) (bool, error)
	DeviceIsMountedAtPath(ctx context.Context, device, path string) (bool, error)
	GetMountDetails(ctx context.Context, path string, extraOutput, extraArgs []string) (mounter.MountDetails, error)
	GetMountPointDevice(ctx context.Context, path string) (string, error)
	IsBindMountedBlockDevice(ctx context.Context, path string) (bool, error)
	Mount(ctx context.Context, source, target string, opts []string) error
	BindMount(ctx context.Context, source, target string, opts []string) error
	Umount(ctx context.Context, target string, opts []string) error
	UmountWithFallback(ctx context.Context, target string) error
	DeviceIsMounted(ctx context.Context, device string) (bool, error)
	ListMounts(ctx context.Context) ([]mounter.MountDetails, error)
}

var _ Mounter = (*mounter.Mounter)(nil)

// Filesystem is the part of [filesystem.Filesystem] the node service uses, plus the two
// in-process path checks.
type Filesystem interface {
	PathExists(path string) (bool, error)
	// IsDir reports whether path is a directory without following a symlink.
	IsDir(path string) (bool, error)
	Mkdir(ctx context.Context, path string, opts []string) error
	Rmdir(ctx context.Context, path string, opts []string) error
	Touch(ctx context.Context, path string, opts []string) error
	Rm(ctx context.Context, opts []string) error
	Dirname(ctx context.Context, path string) (string, error)
	IsBlockDevice(ctx context.Context, dev string) (bool, error)
	DeviceIsFormatted(ctx context.Context, dev string) (bool, error)
	GetBlockDevice(ctx context.Context, dev string) (filesystem.BlockDevice, error)
	GetDeviceFilesystemInfo(ctx context.Context, dev string) (map[string]string, error)
	IsDeviceMapperDevice(ctx context.Context, dev string) (bool, error)
	GetDeviceMapperDeviceSlaves(ctx context.Context, dev string) ([]string, error)
	RescanDevice(ctx context.Context, dev string) error
	ExpandFilesystem(ctx context.Context, dev, fsType string, opts []string) error
	GetInodeInfo(ctx context.Context, path string) (filesystem.InodeInfo, error)
	Realpath(ctx context.Context, path string) (string, error)
	FormatDevice(ctx context.Context, device, fsType string, opts []string) error
	CheckFilesystem(ctx context.Context, device, fsType string, opts, fsOpts []string) error
	GetBlockDevicePartitionCount(ctx context.Context, device string) (int, error)
	GetBlockDeviceLastPartition(ctx context.Context, device string) (string, error)
	GetBlockDeviceLargestPartition(ctx context.Context, device string) (string, error)
	PartitionDeviceWindows(ctx context.Context, device string) error
	ExpandPartition(ctx context.Context, device string) error
	GetAllDeviceMapperSlaveDevices(ctx context.Context) ([]string, error)
	GetDeviceMapperDeviceFromSlaves(ctx context.Context, slaves []string, matchAll bool) (string, error)
	DeviceIsIscsi(ctx context.Context, device string) (bool, error)
	GetBlockDeviceParent(ctx context.Context, device string) (filesystem.BlockDevice, error)
	GetDeviceHolders(ctx context.Context, device string) ([]string, error)
}

// hostFilesystem adds the in-process path checks to a [filesystem.Filesystem].
type hostFilesystem struct{ *filesystem.Filesystem }

var _ Filesystem = hostFilesystem{}

// HostFilesystem adapts f to [Filesystem]: PathExists is [filesystem.PathExists], IsDir uses
// os.Lstat and every other method is f's.
func HostFilesystem(f *filesystem.Filesystem) Filesystem { return hostFilesystem{f} }

// PathExists reports whether path exists; a missing path is (false, nil).
func (hostFilesystem) PathExists(path string) (bool, error) { return filesystem.PathExists(path) }

// IsDir reports whether path is a directory, without following a symlink (a symlink to a
// directory is not one). A missing path returns the Lstat error: callers only ask after
// PathExists said true.
func (hostFilesystem) IsDir(path string) (bool, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return false, err
	}
	return fi.IsDir(), nil
}
