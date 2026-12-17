package mounter

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Supporterino/tarn/internal/command"
)

// findmntOutput is the --output column list of upstream's FINDMNT_COMMON_OPTIONS. It leaves out
// avail, size and used, which hang on stale filesystems.
const findmntOutput = "source,target,fstype,label,options"

// findmntTail returns a fresh copy of FINDMNT_COMMON_OPTIONS with extra output columns appended.
func findmntTail(extraOutput []string) []string {
	out := findmntOutput
	if len(extraOutput) > 0 {
		out += "," + strings.Join(extraOutput, ",")
	}
	return []string{"--output", out, "-b", "-J", "--nofsroot"}
}

// exitCode returns the exit code of a command that ended by itself; a timeout or kill has none.
func exitCode(err error) (int, bool) {
	var ee *command.ExitError
	if errors.As(err, &ee) && !ee.TimedOut && ee.Err == nil {
		return ee.Result.ExitCode, true
	}
	return 0, false
}

// findmnt runs findmnt with args plus the common tail. found is false when it exits 1, which
// findmnt uses for "nothing matches".
func (m *Mounter) findmnt(ctx context.Context, target string, args ...string) (stdout []byte, found bool, err error) {
	args = append(args, findmntTail(nil)...)
	res, err := m.run(ctx, m.o.Paths.Findmnt, args, target)
	if code, ok := exitCode(err); ok && code == 1 {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return res.Stdout, true, nil
}

// DeviceIsMounted reports whether device is mounted anywhere. A device starting with "/" (SMB
// "//" sources included, as upstream) is resolved with realpath first.
//
// Ported from src/utils/mount.js deviceIsMounted.
func (m *Mounter) DeviceIsMounted(ctx context.Context, device string) (bool, error) {
	device, err := m.resolveDevice(ctx, device, "/")
	if err != nil {
		return false, err
	}
	_, found, err := m.findmnt(ctx, device, "--source", device)
	return found, err
}

// GetDeviceMounts returns every mount of device; none is an empty result. Resolution of device
// is the same as in [Mounter.DeviceIsMounted].
//
// Ported from src/utils/mount.js getDeviceMounts.
func (m *Mounter) GetDeviceMounts(ctx context.Context, device string) ([]MountDetails, error) {
	device, err := m.resolveDevice(ctx, device, "/")
	if err != nil {
		return nil, err
	}
	out, found, err := m.findmnt(ctx, device, "--source", device)
	if err != nil || !found {
		return nil, err
	}
	return ParseFindmnt(out)
}

// resolveDevice applies realpath to device when it starts with prefix.
func (m *Mounter) resolveDevice(ctx context.Context, device, prefix string) (string, error) {
	if !strings.HasPrefix(device, prefix) {
		return device, nil
	}
	return m.o.Filesystem.Realpath(ctx, device)
}

// PathIsMounted reports whether path is a mount point. Exit 1, and exit 32 with "No such file or
// directory" on stderr, mean no; any other failure, a timeout included, is an error.
//
// Upstream throws for exit 32 because it calls String.contains, which does not exist; the port
// returns false as the code intends.
//
// Ported from src/utils/mount.js pathIsMounted.
func (m *Mounter) PathIsMounted(ctx context.Context, path string) (bool, error) {
	_, found, err := m.findmnt(ctx, path, "--mountpoint", path)
	if err != nil {
		var ee *command.ExitError
		if code, ok := exitCode(err); ok && code == 32 && errors.As(err, &ee) &&
			strings.Contains(string(ee.Result.Stderr), "No such file or directory") {
			return false, nil
		}
		return false, err
	}
	return found, nil
}

// DeviceIsMountedAtPath reports whether device is mounted at path. A device starting with "/"
// but not "//" is resolved with realpath first.
//
// Ported from src/utils/mount.js deviceIsMountedAtPath.
func (m *Mounter) DeviceIsMountedAtPath(ctx context.Context, device, path string) (bool, error) {
	if !strings.HasPrefix(device, "//") {
		var err error
		if device, err = m.resolveDevice(ctx, device, "/"); err != nil {
			return false, err
		}
	}
	_, found, err := m.findmnt(ctx, path, "--source", device, "--mountpoint", path)
	return found, err
}

// GetMountDetails returns the mount at path as findmnt reports it, with extraOutput appended to
// the output columns and extraArgs to the command line. A path that is not mounted is an error.
//
// Ported from src/utils/mount.js getMountDetails.
func (m *Mounter) GetMountDetails(ctx context.Context, path string, extraOutput, extraArgs []string) (MountDetails, error) {
	args := append([]string{"--mountpoint", path}, findmntTail(extraOutput)...)
	args = append(args, extraArgs...)
	res, err := m.run(ctx, m.o.Paths.Findmnt, args, path)
	if err != nil {
		return MountDetails{}, err
	}
	all, err := ParseFindmnt(res.Stdout)
	if err != nil {
		return MountDetails{}, fmt.Errorf("mounter: %s %s: %w", m.o.Paths.Findmnt, path, err)
	}
	if len(all) == 0 {
		return MountDetails{}, fmt.Errorf("mounter: no mount found at %s", path)
	}
	return all[0], nil
}

// GetMountOptions returns the mount options of path as the mtab lists them (findmnt -m).
//
// Ported from src/utils/mount.js getMountOptions.
func (m *Mounter) GetMountOptions(ctx context.Context, path string) ([]string, error) {
	d, err := m.GetMountDetails(ctx, path, nil, []string{"-m"})
	if err != nil {
		return nil, err
	}
	return ParseMountOptions(d.Options), nil
}

// GetMountPointDevice returns the device behind the mount at path. A devtmpfs source such as
// "dev[/sdb]" becomes "/dev/sdb".
//
// Ported from src/utils/mount.js getMountPointDevice.
func (m *Mounter) GetMountPointDevice(ctx context.Context, path string) (string, error) {
	d, err := m.GetMountDetails(ctx, path, nil, nil)
	if err != nil {
		return "", err
	}
	if d.FsType == "devtmpfs" {
		s := strings.Replace("/"+d.Source, "[", "", 1)
		return strings.TrimSpace(strings.Replace(s, "]", "", 1)), nil
	}
	return strings.TrimSpace(d.Source), nil
}

// GetMountPointFsType returns the filesystem type of the mount at path.
//
// Ported from src/utils/mount.js getMountPointFsType.
func (m *Mounter) GetMountPointFsType(ctx context.Context, path string) (string, error) {
	d, err := m.GetMountDetails(ctx, path, nil, nil)
	if err != nil {
		return "", err
	}
	return d.FsType, nil
}

// IsBindMountedBlockDevice reports whether path is a devtmpfs mount of a block device, which is
// how a bind-mounted device node (a block volume) appears.
//
// Ported from src/utils/mount.js isBindMountedBlockDevice.
func (m *Mounter) IsBindMountedBlockDevice(ctx context.Context, path string) (bool, error) {
	mounted, err := m.PathIsMounted(ctx, path)
	if err != nil || !mounted {
		return false, err
	}
	d, err := m.GetMountDetails(ctx, path, nil, nil)
	if err != nil {
		return false, err
	}
	isBlock, err := m.o.Filesystem.IsBlockDevice(ctx, path)
	if err != nil {
		return false, err
	}
	return d.FsType == "devtmpfs" && isBlock, nil
}
