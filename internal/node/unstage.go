package node

import (
	"context"
	"fmt"
	"time"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Supporterino/tarn/internal/filesystem"
	"github.com/Supporterino/tarn/internal/mounter"
)

// NodeUnstageVolume unmounts the staging path (or its block_device file), lets the BlockDetacher
// registered for the device transport release it, and removes the staging leftovers. Paths that
// are already gone are not an error.
//
// Ported from src/driver/index.js NodeUnstageVolume (POSIX). The per-transport iSCSI logout and
// NVMe disconnect of upstream are the BlockDetacher hook.
func (s *Service) NodeUnstageVolume(ctx context.Context, req *csi.NodeUnstageVolumeRequest) (*csi.NodeUnstageVolumeResponse, error) {
	id, staging := req.GetVolumeId(), req.GetStagingTargetPath()
	if id == "" {
		return nil, status.Error(codes.InvalidArgument, "missing volume_id")
	}
	if staging == "" {
		return nil, status.Error(codes.InvalidArgument, "missing staging_target_path")
	}
	wrap := func(err error) error { return fmt.Errorf("unstage %s: %w", id, err) }

	bp := blockPath(staging)
	unmountPath := staging
	var isBlock, blockAccess bool
	var bd filesystem.BlockDevice

	mounted, err := s.mounter.PathIsMounted(ctx, bp)
	if err != nil {
		if !isTimeout(err) {
			return nil, wrap(err)
		}
		s.logger.Warn("detected stale mount, attempting to force unmount: " + staging)
		if err := s.mounter.Umount(ctx, staging, mounter.UmountForceArgs()); err != nil {
			return nil, wrap(err)
		}
		mounted = false
	}
	if mounted {
		isBlock, blockAccess = true, true
		unmountPath = bp
		if bd, err = s.fs.GetBlockDevice(ctx, bp); err != nil {
			return nil, wrap(err)
		}
	} else {
		stagingMounted, err := s.mounter.PathIsMounted(ctx, staging)
		if err != nil {
			return nil, wrap(err)
		}
		if stagingMounted {
			dev, err := s.mounter.GetMountPointDevice(ctx, staging)
			if err != nil {
				return nil, wrap(err)
			}
			if isBlock, err = s.fs.IsBlockDevice(ctx, dev); err != nil {
				return nil, wrap(err)
			}
			if isBlock {
				if bd, err = s.fs.GetBlockDevice(ctx, dev); err != nil {
					return nil, wrap(err)
				}
			}
		}
	}

	// Upstream checks again, so a path that is not mounted costs a second findmnt.
	if m, err := s.mounter.PathIsMounted(ctx, unmountPath); err != nil {
		return nil, wrap(err)
	} else if m {
		if err := s.mounter.UmountWithFallback(ctx, unmountPath); err != nil {
			return nil, wrap(err)
		}
	}

	if isBlock && len(s.detachers) > 0 {
		if err := s.detach(ctx, bd); err != nil {
			return nil, wrap(err)
		}
	}

	busy := func(err error) bool { return stderrContains(err, "busy") }
	if blockAccess {
		if ok, err := s.fs.PathExists(bp); err != nil {
			return nil, wrap(err)
		} else if ok {
			if err := retry(ctx, 30, time.Second, func() error { return s.fs.Rm(ctx, []string{bp}) }, busy); err != nil {
				return nil, wrap(err)
			}
		}
	}
	if ok, err := s.fs.PathExists(staging); err != nil {
		return nil, wrap(err)
	} else if ok {
		if err := retry(ctx, 30, time.Second, func() error { return s.fs.Rmdir(ctx, staging, nil) }, busy); err != nil {
			return nil, wrap(err)
		}
	}
	return &csi.NodeUnstageVolumeResponse{}, nil
}

// detach runs the BlockDetacher of each device's transport; a device-mapper device is replaced
// by its slaves. A device whose transport has no detacher is left alone, and the first detacher
// that reports handledAll ends the loop.
func (s *Service) detach(ctx context.Context, bd filesystem.BlockDevice) error {
	devs := []filesystem.BlockDevice{bd}
	dm, err := s.fs.IsDeviceMapperDevice(ctx, bd.Path)
	if err != nil {
		return err
	}
	if dm {
		slaves, err := s.fs.GetDeviceMapperDeviceSlaves(ctx, bd.Path)
		if err != nil {
			return err
		}
		devs = nil
		for _, sl := range slaves {
			d, err := s.fs.GetBlockDevice(ctx, sl)
			if err != nil {
				return err
			}
			devs = append(devs, d)
		}
	}
	for _, d := range devs {
		det, ok := s.detachers[d.Tran]
		if !ok {
			continue
		}
		all, err := det.Detach(ctx, d)
		if err != nil {
			return err
		}
		if all {
			break
		}
	}
	return nil
}
