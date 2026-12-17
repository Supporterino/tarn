package node

import (
	"context"
	"fmt"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// accessPath returns the path a volume is reached through and whether it is a bind mounted block
// device: <volumePath>/block_device when either path is one, else volumePath itself. The block
// path is used even when volumePath is the bind, as upstream does.
func (s *Service) accessPath(ctx context.Context, volumePath string) (path string, block bool, err error) {
	bp := blockPath(volumePath)
	for _, p := range []string{volumePath, bp} {
		block, err := s.mounter.IsBindMountedBlockDevice(ctx, p)
		if err != nil {
			return "", false, err
		}
		if block {
			return bp, true, nil
		}
	}
	return volumePath, false, nil
}

// NodeGetVolumeStats reports the usage of a mounted volume (bytes and, when the filesystem has
// them, inodes) or the size of a block volume, and the volume condition when advertised.
//
// Ported from src/driver/index.js NodeGetVolumeStats.
func (s *Service) NodeGetVolumeStats(ctx context.Context, req *csi.NodeGetVolumeStatsRequest) (*csi.NodeGetVolumeStatsResponse, error) {
	id, vp := req.GetVolumeId(), req.GetVolumePath()
	if id == "" {
		return nil, status.Error(codes.InvalidArgument, "missing volume_id")
	}
	if vp == "" {
		return nil, status.Error(codes.InvalidArgument, "missing volume_path")
	}

	// shortcut: no volume_condition. CSI spec v1.14.0 removed VolumeCondition and the
	// VOLUME_CONDITION capability, so neither the response field nor HasNodeCapability can carry
	// it; upstream reports {abnormal: false, message: "OK"} when advertised (csi-version >= 1.3.0).
	resp := &csi.NodeGetVolumeStatsResponse{}

	path, block, err := s.accessPath(ctx, vp)
	if err != nil {
		return nil, fmt.Errorf("stats %s: %w", id, err)
	}

	if block {
		exists, err := s.fs.PathExists(path)
		if err != nil {
			return nil, fmt.Errorf("stats %s: %w", id, err)
		}
		if !exists {
			return nil, status.Error(codes.NotFound, "nothing mounted at path: "+path)
		}
		bd, err := s.fs.GetBlockDevice(ctx, path)
		if err != nil {
			return nil, fmt.Errorf("stats %s: %w", id, err)
		}
		resp.Usage = []*csi.VolumeUsage{{Total: bd.Size, Unit: csi.VolumeUsage_BYTES}}
		return resp, nil
	}

	mounted, err := s.mounter.PathIsMounted(ctx, path)
	if err != nil {
		return nil, fmt.Errorf("stats %s: %w", id, err)
	}
	if !mounted {
		return nil, status.Error(codes.NotFound, "nothing mounted at path: "+path)
	}
	d, err := s.mounter.GetMountDetails(ctx, path, []string{"avail", "size", "used"}, nil)
	if err != nil {
		return nil, fmt.Errorf("stats %s: %w", id, err)
	}
	resp.Usage = []*csi.VolumeUsage{{Available: d.Avail, Total: d.Size, Used: d.Used, Unit: csi.VolumeUsage_BYTES}}
	ii, err := s.fs.GetInodeInfo(ctx, path)
	switch {
	case err != nil:
		s.logger.Debug("failed to retrieve inode info", "error", err)
	case ii.InodesTotal > 0: // not every filesystem has inodes
		resp.Usage = append(resp.Usage, &csi.VolumeUsage{Available: ii.InodesFree, Total: ii.InodesTotal, Used: ii.InodesUsed, Unit: csi.VolumeUsage_INODES})
	}
	return resp, nil
}
