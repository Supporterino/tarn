package node

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Supporterino/tarn/internal/command"
	"github.com/Supporterino/tarn/internal/filesystem"
	"github.com/Supporterino/tarn/internal/mounter"
)

// stageBlockDeviceMount partitions, formats, checks, mounts and grows the local block device
// res.Device at staging.
//
// Ported from src/driver/index.js NodeStageVolume (1503-1736).
func (s *Service) stageBlockDeviceMount(ctx context.Context, staging string, vcap *csi.VolumeCapability, f stageFlags, res StageResult) error {
	device := res.Device
	fs := vcap.GetMount().GetFsType()
	if fs == "" {
		fs = res.FsType
	}
	if fs == "" {
		fs = "ext4"
	}
	flags := slices.Clone(f.MountFlags)
	if res.MountFlags != nil {
		flags = slices.Clone(res.MountFlags)
	}

	// The data partition must be the last one to keep expand working.
	n, err := s.fs.GetBlockDevicePartitionCount(ctx, device)
	if err != nil {
		return err
	}
	if n > 0 {
		if device, err = s.fs.GetBlockDeviceLastPartition(ctx, device); err != nil {
			return err
		}
		s.logger.Debug("device has partitions, mount device is: " + device)
		if err := s.fs.ExpandPartition(ctx, device); err != nil {
			return err
		}
	}
	if fs == "ntfs" && n < 1 {
		// gpt is what csi-proxy uses by default
		if err := s.fs.PartitionDeviceWindows(ctx, device); err != nil {
			return err
		}
		if device, err = s.fs.GetBlockDeviceLargestPartition(ctx, device); err != nil {
			return err
		}
	}

	if fs, err = s.formatAndCheck(ctx, staging, device, fs); err != nil {
		return err
	}

	mounted, err := s.mounter.DeviceIsMountedAtPath(ctx, device, staging)
	if err != nil {
		return err
	}
	if !mounted {
		isBlock, err := s.fs.IsBlockDevice(ctx, device)
		if err != nil {
			return err
		}
		if isBlock && isWindowsFS(fs) {
			if err := s.fs.ExpandFilesystem(ctx, device, fs, nil); err != nil {
				return err
			}
		}
		if f.VolumeMountGroup != "" && isWindowsFS(fs) {
			flags = append(flags, "gid="+f.VolumeMountGroup)
		}
		flags = append(flags, mounter.FsTypeMountFlags(fs)...)
		if err := s.mounter.Mount(ctx, device, staging, []string{"-t", mounter.MountFsType(fs), "-o", strings.Join(flags, ",")}); err != nil {
			return err
		}
	}

	isBlock, err := s.fs.IsBlockDevice(ctx, device)
	if err != nil || !isBlock {
		return err
	}
	return s.growMounted(ctx, staging, device, fs, flags)
}

// isWindowsFS reports whether fs is one of the filesystems that grow before they are mounted.
func isWindowsFS(fs string) bool { return fs == "exfat" || fs == "ntfs" || fs == "vfat" }

// formatAndCheck formats device when it has no filesystem, reads the filesystem type back and
// runs the configured check unless the device is already mounted at staging. It returns the
// detected type. A device that is not a block device is left alone.
func (s *Service) formatAndCheck(ctx context.Context, staging, device, fs string) (string, error) {
	isBlock, err := s.fs.IsBlockDevice(ctx, device)
	if err != nil || !isBlock {
		return fs, err
	}
	formatted, err := s.fs.DeviceIsFormatted(ctx, device)
	if err != nil {
		return fs, err
	}
	if !formatted {
		custom, _ := s.base.Config().Get("node.format." + fs + ".customOptions")
		if err := s.fs.FormatDevice(ctx, device, fs, filesystem.FormatOptions(fs, configStrings(custom))); err != nil {
			return fs, err
		}
	}
	info, err := s.fs.GetDeviceFilesystemInfo(ctx, device)
	if err != nil {
		return fs, err
	}
	// udev data may not be ready right after mkfs; upstream falls back to ext4 (index.js 1610-1624)
	if fs = info["type"]; fs == "" {
		fs = "ext4"
	}

	mounted, err := s.mounter.DeviceIsMountedAtPath(ctx, device, staging)
	if err != nil || mounted {
		return fs, err
	}
	raw, _ := s.base.Config().Get("node.mount.checkFilesystem." + fs)
	if cf, ok := raw.(map[string]any); ok && jsTruthy(cf["enabled"]) {
		return fs, s.fs.CheckFilesystem(ctx, device, fs, configStrings(cf["customOptions"]), configStrings(cf["customFilesystemOptions"]))
	}
	return fs, nil
}

// growMounted grows the filesystem after the mount, recovering ext filesystems whose resize
// fails on a superblock checksum mismatch with an umount/mount cycle.
func (s *Service) growMounted(ctx context.Context, staging, device, fs string, flags []string) error {
	switch fs {
	case "ext3", "ext4", "ext4dev":
		err := s.fs.ExpandFilesystem(ctx, device, fs, nil)
		var ee *command.ExitError
		if err == nil || !errors.As(err, &ee) || ee.Result.ExitCode != 1 ||
			!strings.Contains(string(ee.Result.Stdout), "find valid filesystem superblock") ||
			!strings.Contains(string(ee.Result.Stderr), "checksum does not match superblock") {
			return err
		}
		s.logger.Warn(fmt.Sprintf("successful mount, unsuccessful fs resize: attempting abnormal umount/mount/resize2fs to clear things up %s (%s)", staging, device))
		if err := s.mounter.Umount(ctx, staging, nil); err != nil {
			return err
		}
		if err := s.mounter.Mount(ctx, device, staging, []string{"-t", fs, "-o", strings.Join(flags, ",")}); err != nil {
			return err
		}
		return s.fs.ExpandFilesystem(ctx, device, fs, nil)
	case "btrfs", "xfs":
		// on the path, not the device; unlike growFilesystem this does not check the mount
		return s.fs.ExpandFilesystem(ctx, staging, fs, nil)
	case "exfat", "ntfs", "vfat":
		return nil
	default:
		return status.Error(codes.FailedPrecondition, "unsupported/unknown filesystem "+fs)
	}
}

// configStrings converts a config list to strings, as the JavaScript spread and join would.
// Anything that is not a list is empty.
func configStrings(v any) []string {
	list, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		switch x := item.(type) {
		case string:
			out = append(out, x)
		case int64:
			out = append(out, strconv.FormatInt(x, 10))
		case float64:
			out = append(out, strconv.FormatFloat(x, 'f', -1, 64))
		case bool:
			out = append(out, strconv.FormatBool(x))
		default:
			out = append(out, fmt.Sprint(x))
		}
	}
	return out
}

// jsTruthy reports whether v is truthy in JavaScript: nil, false, 0, NaN and "" are not.
func jsTruthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case int:
		return x != 0
	case int64:
		return x != 0
	case float64:
		return x != 0 && !math.IsNaN(x)
	case string:
		return x != ""
	}
	return true
}
