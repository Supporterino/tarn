package node

import (
	"context"
	"fmt"
	"time"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Supporterino/tarn/internal/mounter"
)

// NodeUnpublishVolume unmounts the target path and removes it: a directory with rmdir (retried
// while busy), a block volume's file with rm (retried on any error). A stale mount is force
// unmounted; a target that is already gone is not an error.
//
// Ported from src/driver/index.js NodeUnpublishVolume (POSIX).
func (s *Service) NodeUnpublishVolume(ctx context.Context, req *csi.NodeUnpublishVolumeRequest) (*csi.NodeUnpublishVolumeResponse, error) {
	id, target := req.GetVolumeId(), req.GetTargetPath()
	if id == "" {
		return nil, status.Error(codes.InvalidArgument, "missing volume_id")
	}
	if target == "" {
		return nil, status.Error(codes.InvalidArgument, "missing target_path")
	}
	wrap := func(err error) error { return fmt.Errorf("unpublish %s: %w", id, err) }

	mounted, err := s.mounter.PathIsMounted(ctx, target)
	if err != nil {
		if !isTimeout(err) {
			return nil, wrap(err)
		}
		s.logger.Warn("detected stale mount, attempting to force unmount: " + target)
		if err := s.mounter.Umount(ctx, target, mounter.UmountForceArgs()); err != nil {
			return nil, wrap(err)
		}
		mounted = false
	}
	if mounted {
		if err := s.mounter.UmountWithFallback(ctx, target); err != nil {
			return nil, wrap(err)
		}
	}

	if ok, err := s.fs.PathExists(target); err != nil {
		return nil, wrap(err)
	} else if ok {
		if dir, _ := s.fs.IsDir(target); dir {
			busy := func(err error) bool { return stderrContains(err, "busy") }
			err = retry(ctx, 30, time.Second, func() error { return s.fs.Rmdir(ctx, target, nil) }, busy)
		} else {
			err = retry(ctx, 30, time.Second, func() error { return s.fs.Rm(ctx, []string{target}) }, nil)
		}
		if err != nil {
			return nil, wrap(err)
		}
	}
	return &csi.NodeUnpublishVolumeResponse{}, nil
}
