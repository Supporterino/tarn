package node

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Supporterino/tarn/internal/command"
)

// expandSettle is how long the device gets to settle after a rescan (dm devices can take a
// second to figure things out).
const expandSettle = 2 * time.Second

// isExitCode1 reports whether err is a command that exited with code 1 (not a timeout).
func isExitCode1(err error) bool {
	var ee *command.ExitError
	return errors.As(err, &ee) && !ee.TimedOut && ee.Result.ExitCode == 1
}

// NodeExpandVolume grows the filesystem of a mounted volume after its backing device was
// resized, and returns the new size. Mounts that are not block devices (NFS, SMB) only report
// their size. capacity_range and volume_capability are not read, as upstream.
//
// Ported from src/driver/index.js NodeExpandVolume.
func (s *Service) NodeExpandVolume(ctx context.Context, req *csi.NodeExpandVolumeRequest) (*csi.NodeExpandVolumeResponse, error) {
	id, vp := req.GetVolumeId(), req.GetVolumePath()
	if id == "" {
		return nil, status.Error(codes.InvalidArgument, "missing volume_id")
	}
	if vp == "" {
		return nil, status.Error(codes.InvalidArgument, "missing volume_path")
	}

	devicePath, blockAccess, err := s.accessPath(ctx, vp)
	if err != nil {
		return nil, fmt.Errorf("expand %s: %w", id, err)
	}

	device, formatted, isBlock, err := s.expandDevice(ctx, devicePath)
	if isExitCode1(err) {
		return nil, status.Errorf(codes.NotFound, "volume_path %s is not currently mounted", vp)
	}
	// Any other lookup error is ignored, as upstream: isBlock stays false.

	if !isBlock {
		d, err := s.mounter.GetMountDetails(ctx, devicePath, []string{"size"}, nil)
		if err != nil {
			return nil, fmt.Errorf("expand %s: %w", id, err)
		}
		return &csi.NodeExpandVolumeResponse{CapacityBytes: d.Size}, nil
	}

	if err := s.rescan(ctx, device); err != nil {
		return nil, fmt.Errorf("expand %s: %w", id, err)
	}

	if !formatted || blockAccess {
		bd, err := s.fs.GetBlockDevice(ctx, device)
		if err != nil {
			return nil, fmt.Errorf("expand %s: %w", id, err)
		}
		return &csi.NodeExpandVolumeResponse{CapacityBytes: bd.Size}, nil
	}

	info, err := s.fs.GetDeviceFilesystemInfo(ctx, device)
	if err != nil {
		return nil, fmt.Errorf("expand %s: %w", id, err)
	}
	if fsType := info["type"]; fsType != "" {
		if err := s.growFilesystem(ctx, device, devicePath, fsType); err != nil {
			return nil, err
		}
	}
	d, err := s.mounter.GetMountDetails(ctx, devicePath, []string{"size"}, nil)
	if err != nil {
		return nil, fmt.Errorf("expand %s: %w", id, err)
	}
	return &csi.NodeExpandVolumeResponse{CapacityBytes: d.Size}, nil
}

// expandDevice looks up the device behind path and what it is. It stops at the first error and
// returns what it learned before it.
func (s *Service) expandDevice(ctx context.Context, path string) (device string, formatted, isBlock bool, err error) {
	if device, err = s.mounter.GetMountPointDevice(ctx, path); err != nil {
		return device, false, false, err
	}
	if formatted, err = s.fs.DeviceIsFormatted(ctx, device); err != nil {
		return device, false, false, err
	}
	isBlock, err = s.fs.IsBlockDevice(ctx, device)
	return device, formatted, isBlock, err
}

// rescan rescans device (its multipath slaves first, then the device itself) and waits for
// things to settle.
func (s *Service) rescan(ctx context.Context, device string) error {
	var devs []string
	dm, err := s.fs.IsDeviceMapperDevice(ctx, device)
	if err != nil {
		return err
	}
	if dm {
		// the dm device must be scanned after all its slaves
		if devs, err = s.fs.GetDeviceMapperDeviceSlaves(ctx, device); err != nil {
			return err
		}
	}
	for _, d := range append(devs, device) {
		if s.rescanner != nil {
			if err := s.rescanner.RescanNamespaces(ctx, d); err != nil {
				return err
			}
		}
		if err := s.fs.RescanDevice(ctx, d); err != nil {
			return err
		}
	}
	t := time.NewTimer(expandSettle)
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		t.Stop()
		return ctx.Err()
	}
}

// growFilesystem grows the filesystem of type fsType that lives on device and is mounted at
// mountPath. Filesystems that cannot grow online are left alone.
func (s *Service) growFilesystem(ctx context.Context, device, mountPath, fsType string) error {
	switch fsType {
	case "ext3", "ext4", "ext4dev":
		if err := s.fs.ExpandFilesystem(ctx, device, fsType, nil); err != nil {
			return fmt.Errorf("expand %s: %w", device, err)
		}
	case "btrfs", "xfs":
		mi, err := s.mounter.GetMountDetails(ctx, mountPath, nil, nil)
		if err != nil {
			return fmt.Errorf("expand %s: %w", mountPath, err)
		}
		if mi.FsType == "btrfs" || mi.FsType == "xfs" {
			if err := s.fs.ExpandFilesystem(ctx, mountPath, fsType, nil); err != nil {
				return fmt.Errorf("expand %s: %w", mountPath, err)
			}
		}
	case "exfat", "ntfs", "vfat":
		// cannot be expanded online
	default:
		return status.Error(codes.FailedPrecondition, "unsupported/unknown filesystem "+fsType)
	}
	return nil
}
