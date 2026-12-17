package node

import (
	"context"
	"fmt"
	"strings"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Supporterino/tarn/internal/mounter"
)

// NodePublishVolume bind mounts the staged volume (or its block_device file) onto the target
// path. Only staged configurations are valid. A repeated call with the same source succeeds; a
// target mounted from something else is FAILED_PRECONDITION. The capabilities are not asserted
// and volume_mount_group is ignored, as upstream does.
//
// Ported from src/driver/index.js NodePublishVolume (POSIX).
func (s *Service) NodePublishVolume(ctx context.Context, req *csi.NodePublishVolumeRequest) (*csi.NodePublishVolumeResponse, error) {
	id, target, staging := req.GetVolumeId(), req.GetTargetPath(), req.GetStagingTargetPath()
	switch {
	case id == "":
		return nil, status.Error(codes.InvalidArgument, "missing volume_id")
	case target == "":
		return nil, status.Error(codes.InvalidArgument, "missing target_path")
	case req.GetVolumeCapability() == nil:
		return nil, status.Error(codes.InvalidArgument, "missing capability")
	}
	wrap := func(err error) error { return fmt.Errorf("publish %s: %w", id, err) }

	vc, err := s.volumeContext(ctx, id, req.GetVolumeContext())
	if err != nil {
		return nil, err
	}
	if _, ok := s.attacher(vc["node_attach_driver"]); !ok {
		return nil, status.Error(codes.InvalidArgument, "unknown/unsupported node_attach_driver: "+contextValue(vc, "node_attach_driver"))
	}

	vcap := req.GetVolumeCapability()
	block := vcap.GetBlock() != nil
	flags := mounter.BindMountFlags(vcap.GetMount().GetMountFlags(), req.GetReadonly())

	mkdirOpts := []string{"-p", "-m", "0750"}
	if block {
		dir, err := s.fs.Dirname(ctx, target)
		if err != nil {
			return nil, wrap(err)
		}
		if ok, err := s.fs.PathExists(dir); err != nil {
			return nil, wrap(err)
		} else if !ok {
			if err := s.fs.Mkdir(ctx, dir, mkdirOpts); err != nil {
				return nil, wrap(err)
			}
		}
		if ok, err := s.fs.PathExists(target); err != nil {
			return nil, wrap(err)
		} else if !ok {
			if err := s.fs.Touch(ctx, target, nil); err != nil {
				return nil, wrap(err)
			}
		}
	} else if ok, err := s.fs.PathExists(target); err != nil {
		return nil, wrap(err)
	} else if !ok {
		if err := s.fs.Mkdir(ctx, target, mkdirOpts); err != nil {
			return nil, wrap(err)
		}
	}

	if staging == "" {
		return nil, status.Error(codes.FailedPrecondition, "only staged configurations are valid")
	}
	src := staging
	if block {
		src = blockPath(staging)
	}
	if ok, err := s.mounter.PathIsMounted(ctx, src); err != nil {
		return nil, wrap(err)
	} else if !ok {
		return nil, status.Error(codes.FailedPrecondition, "staging path is not mounted: "+src)
	}

	mounted, err := s.mounter.PathIsMounted(ctx, target)
	if err != nil {
		return nil, wrap(err)
	}
	if !mounted {
		if err := s.mounter.BindMount(ctx, src, target, []string{"-o", strings.Join(flags, ",")}); err != nil {
			return nil, wrap(err)
		}
		return &csi.NodePublishVolumeResponse{}, nil
	}

	// Upstream passes the literal "dev" for block volumes, so a repeated block publish compares
	// against a device that never matches.
	dev := "dev"
	if !block {
		if dev, err = s.mounter.GetMountPointDevice(ctx, staging); err != nil {
			return nil, wrap(err)
		}
	}
	if ok, err := s.mounter.DeviceIsMountedAtPath(ctx, dev, target); err != nil {
		return nil, wrap(err)
	} else if !ok {
		return nil, status.Error(codes.FailedPrecondition,
			fmt.Sprintf("it appears %s is already mounted at %s, should be %s", dev, target, src))
	}
	return &csi.NodePublishVolumeResponse{}, nil
}
