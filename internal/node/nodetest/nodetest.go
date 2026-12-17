package nodetest

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/Supporterino/tarn/internal/command"
	"github.com/Supporterino/tarn/internal/filesystem"
	"github.com/Supporterino/tarn/internal/mounter"
	"github.com/Supporterino/tarn/internal/node"
)

var (
	_ node.Mounter    = (*Host)(nil)
	_ node.Filesystem = (*Host)(nil)
)

// Usage is the capacity and inode numbers a [Host] reports for every mount.
type Usage struct {
	Avail, Size, Used                   int64
	InodesTotal, InodesUsed, InodesFree int64
}

// Options configure a [Host].
type Options struct {
	// Root, when non-empty, makes mutating calls (Mkdir, Rmdir, Touch, Rm, Mount and BindMount
	// targets) outside it fail. Queries never fail for outside paths.
	Root string
	// Usage is reported by GetMountDetails and GetInodeInfo; the zero value selects non-zero
	// defaults.
	Usage Usage
}

// Mount is one entry of the mount table.
type Mount struct {
	Source, Target, FsType string
	Options                []string
}

// Host is an in-memory node host. Create it with [New]; it is safe for concurrent use.
type Host struct {
	mu     sync.Mutex
	mounts map[string]Mount
	o      Options
}

// New returns a Host with an empty mount table.
func New(o Options) *Host {
	if o.Usage == (Usage{}) {
		o.Usage = Usage{
			Avail: 1 << 29, Size: 1 << 30, Used: 1 << 29,
			InodesTotal: 1000, InodesUsed: 100, InodesFree: 900,
		}
	}
	if o.Root != "" {
		o.Root = filepath.Clean(o.Root)
	}
	return &Host{mounts: map[string]Mount{}, o: o}
}

// Mounts returns the mount table sorted by target.
func (h *Host) Mounts() []Mount {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]Mount, 0, len(h.mounts))
	for _, m := range h.mounts {
		out = append(out, m)
	}
	slices.SortFunc(out, func(a, b Mount) int { return strings.Compare(a.Target, b.Target) })
	return out
}

// Mounted returns the mount at target, if any.
func (h *Host) Mounted(target string) (Mount, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	m, ok := h.mounts[filepath.Clean(target)]
	return m, ok
}

// checkRoot reports an error when path is outside the configured root. Callers hold no lock; the
// options never change after New.
func (h *Host) checkRoot(path string) error {
	if h.o.Root == "" {
		return nil
	}
	rel, err := filepath.Rel(h.o.Root, filepath.Clean(path))
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("nodetest: %s is outside root %s", path, h.o.Root)
	}
	return nil
}

// notMounted is the error findmnt's failure produces, which the node service maps to NOT_FOUND.
func notMounted(path string) error {
	return fmt.Errorf("nodetest: %s is not mounted: %w", path,
		&command.ExitError{Result: command.Result{ExitCode: 1}})
}

// parseOpts extracts the fstype of -t and the comma separated list of -o from mount arguments.
func parseOpts(opts []string) (fsType string, options []string) {
	for i := 0; i+1 < len(opts); i++ {
		switch opts[i] {
		case "-t":
			fsType = opts[i+1]
		case "-o":
			options = append(options, strings.Split(opts[i+1], ",")...)
		}
	}
	return fsType, options
}

// PathIsMounted reports whether path is a mount target.
func (h *Host) PathIsMounted(_ context.Context, path string) (bool, error) {
	_, ok := h.Mounted(path)
	return ok, nil
}

// DeviceIsMountedAtPath reports whether path is a mount target whose source is device.
func (h *Host) DeviceIsMountedAtPath(_ context.Context, device, path string) (bool, error) {
	m, ok := h.Mounted(path)
	return ok && m.Source == device, nil
}

// GetMountDetails returns the mount at path with the configured usage numbers.
func (h *Host) GetMountDetails(_ context.Context, path string, _, _ []string) (mounter.MountDetails, error) {
	m, ok := h.Mounted(path)
	if !ok {
		return mounter.MountDetails{}, notMounted(path)
	}
	return mounter.MountDetails{
		Source:  m.Source,
		Target:  m.Target,
		FsType:  m.FsType,
		Options: strings.Join(m.Options, ","),
		Avail:   h.o.Usage.Avail,
		Size:    h.o.Usage.Size,
		Used:    h.o.Usage.Used,
	}, nil
}

// DeviceIsMounted reports whether any mount has device as its source.
func (h *Host) DeviceIsMounted(_ context.Context, device string) (bool, error) {
	return slices.ContainsFunc(h.Mounts(), func(m Mount) bool { return m.Source == device }), nil
}

// ListMounts returns every mount, sorted by target.
func (h *Host) ListMounts(context.Context) ([]mounter.MountDetails, error) {
	ms := h.Mounts()
	out := make([]mounter.MountDetails, 0, len(ms))
	for _, m := range ms {
		out = append(out, mounter.MountDetails{
			Source: m.Source, Target: m.Target, FsType: m.FsType, Options: strings.Join(m.Options, ","),
		})
	}
	return out, nil
}

// GetMountPointDevice returns the source of the mount at path.
func (h *Host) GetMountPointDevice(_ context.Context, path string) (string, error) {
	m, ok := h.Mounted(path)
	if !ok {
		return "", notMounted(path)
	}
	return m.Source, nil
}

// IsBindMountedBlockDevice reports whether path is a devtmpfs mount.
func (h *Host) IsBindMountedBlockDevice(_ context.Context, path string) (bool, error) {
	m, ok := h.Mounted(path)
	return ok && m.FsType == "devtmpfs", nil
}

// Mount records a mount of source at target; opts may carry -t and -o. The target must be a
// directory.
func (h *Host) Mount(_ context.Context, source, target string, opts []string) error {
	if err := h.checkRoot(target); err != nil {
		return err
	}
	if fi, err := os.Stat(target); err != nil || !fi.IsDir() {
		return fmt.Errorf("nodetest: mount point %s is not a directory", target)
	}
	fsType, options := parseOpts(opts)
	h.set(Mount{Source: source, Target: filepath.Clean(target), FsType: fsType, Options: options})
	return nil
}

// BindMount records a bind of source at target. A source that is itself a mount target passes
// its source and fstype on, as findmnt --nofsroot shows the underlying device.
func (h *Host) BindMount(_ context.Context, source, target string, opts []string) error {
	if err := h.checkRoot(target); err != nil {
		return err
	}
	if _, err := os.Stat(target); err != nil {
		return fmt.Errorf("nodetest: mount point %s: %w", target, err)
	}
	_, options := parseOpts(opts)
	m := Mount{Source: source, Target: filepath.Clean(target), FsType: "none", Options: options}
	h.mu.Lock()
	defer h.mu.Unlock()
	if src, ok := h.mounts[filepath.Clean(source)]; ok {
		m.Source, m.FsType = src.Source, src.FsType
	}
	h.mounts[m.Target] = m
	return nil
}

func (h *Host) set(m Mount) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.mounts[m.Target] = m
}

// Umount removes the mount at target; a target that is not mounted is success.
func (h *Host) Umount(_ context.Context, target string, _ []string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.mounts, filepath.Clean(target))
	return nil
}

// UmountWithFallback is [Host.Umount].
func (h *Host) UmountWithFallback(ctx context.Context, target string) error {
	return h.Umount(ctx, target, nil)
}

// PathExists reports whether path exists, following symlinks.
func (h *Host) PathExists(path string) (bool, error) {
	_, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// IsDir reports whether path is a directory, without following a symlink.
func (h *Host) IsDir(path string) (bool, error) {
	fi, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return fi.IsDir(), nil
}

// Mkdir creates path and its parents; opts are ignored.
func (h *Host) Mkdir(_ context.Context, path string, _ []string) error {
	if err := h.checkRoot(path); err != nil {
		return err
	}
	return os.MkdirAll(path, 0o750)
}

// Rmdir removes the empty directory path. It refuses a mounted target so tests see leaks.
func (h *Host) Rmdir(_ context.Context, path string, _ []string) error {
	if err := h.checkRoot(path); err != nil {
		return err
	}
	if _, ok := h.Mounted(path); ok {
		return fmt.Errorf("nodetest: %s is mounted", path)
	}
	return os.Remove(path)
}

// Touch creates the file path when it is missing.
func (h *Host) Touch(_ context.Context, path string, _ []string) error {
	if err := h.checkRoot(path); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o600) // #nosec G304 -- test helper, path checked against Root
	if err != nil {
		return err
	}
	return f.Close()
}

// Rm removes every argument of opts that does not start with "-". With -f a missing path is
// not an error.
func (h *Host) Rm(_ context.Context, opts []string) error {
	force := slices.Contains(opts, "-f")
	for _, p := range opts {
		if strings.HasPrefix(p, "-") {
			continue
		}
		if err := h.checkRoot(p); err != nil {
			return err
		}
		if err := os.Remove(p); err != nil && (!force || !errors.Is(err, os.ErrNotExist)) {
			return err
		}
	}
	return nil
}

// Dirname returns the parent directory of path.
func (h *Host) Dirname(_ context.Context, path string) (string, error) {
	return filepath.Dir(path), nil
}

// IsBlockDevice is always false: the host has no block devices.
func (h *Host) IsBlockDevice(context.Context, string) (bool, error) { return false, nil }

// DeviceIsFormatted is always false.
func (h *Host) DeviceIsFormatted(context.Context, string) (bool, error) { return false, nil }

// GetBlockDevice always fails: the host has no block devices.
func (h *Host) GetBlockDevice(context.Context, string) (filesystem.BlockDevice, error) {
	return filesystem.BlockDevice{}, errNoBlockDevices
}

// GetDeviceFilesystemInfo always fails: the host has no block devices.
func (h *Host) GetDeviceFilesystemInfo(context.Context, string) (map[string]string, error) {
	return nil, errNoBlockDevices
}

var errNoBlockDevices = errors.New("nodetest: no block devices")

// IsDeviceMapperDevice is always false.
func (h *Host) IsDeviceMapperDevice(context.Context, string) (bool, error) { return false, nil }

// GetDeviceMapperDeviceSlaves returns no slaves.
func (h *Host) GetDeviceMapperDeviceSlaves(context.Context, string) ([]string, error) {
	return nil, nil
}

// RescanDevice does nothing.
func (h *Host) RescanDevice(context.Context, string) error { return nil }

// ExpandFilesystem does nothing.
func (h *Host) ExpandFilesystem(context.Context, string, string, []string) error { return nil }

// Realpath returns path unchanged.
func (h *Host) Realpath(_ context.Context, path string) (string, error) { return path, nil }

// FormatDevice does nothing.
func (h *Host) FormatDevice(context.Context, string, string, []string) error { return nil }

// CheckFilesystem does nothing.
func (h *Host) CheckFilesystem(context.Context, string, string, []string, []string) error {
	return nil
}

// GetBlockDevicePartitionCount returns 0: the host has no partitions.
func (h *Host) GetBlockDevicePartitionCount(context.Context, string) (int, error) { return 0, nil }

// GetBlockDeviceLastPartition returns no partition.
func (h *Host) GetBlockDeviceLastPartition(context.Context, string) (string, error) { return "", nil }

// GetBlockDeviceLargestPartition returns no partition.
func (h *Host) GetBlockDeviceLargestPartition(context.Context, string) (string, error) {
	return "", nil
}

// PartitionDeviceWindows does nothing.
func (h *Host) PartitionDeviceWindows(context.Context, string) error { return nil }

// ExpandPartition does nothing.
func (h *Host) ExpandPartition(context.Context, string) error { return nil }

// GetAllDeviceMapperSlaveDevices returns no devices.
func (h *Host) GetAllDeviceMapperSlaveDevices(context.Context) ([]string, error) { return nil, nil }

// GetDeviceMapperDeviceFromSlaves returns no device.
func (h *Host) GetDeviceMapperDeviceFromSlaves(context.Context, []string, bool) (string, error) {
	return "", nil
}

// DeviceIsIscsi is always false.
func (h *Host) DeviceIsIscsi(context.Context, string) (bool, error) { return false, nil }

// GetBlockDeviceParent always fails: the host has no block devices.
func (h *Host) GetBlockDeviceParent(context.Context, string) (filesystem.BlockDevice, error) {
	return filesystem.BlockDevice{}, errNoBlockDevices
}

// GetDeviceHolders returns no holders.
func (h *Host) GetDeviceHolders(context.Context, string) ([]string, error) { return nil, nil }

// GetInodeInfo returns the configured inode numbers.
func (h *Host) GetInodeInfo(_ context.Context, path string) (filesystem.InodeInfo, error) {
	return filesystem.InodeInfo{
		MountPath:   path,
		InodesTotal: h.o.Usage.InodesTotal,
		InodesUsed:  h.o.Usage.InodesUsed,
		InodesFree:  h.o.Usage.InodesFree,
	}, nil
}
