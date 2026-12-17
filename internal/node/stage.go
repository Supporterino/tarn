package node

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Supporterino/tarn/internal/mounter"
)

// NodeStageVolume stages a volume at staging_target_path with the attacher of its
// node_attach_driver. Mount access mounts the device there (unless it already is); block access
// bind mounts it to <staging>/block_device. A device the attacher reports as a block device
// (StageResult.BlockDevice) is also partitioned, formatted, checked and grown first.
//
// Ported from src/driver/index.js NodeStageVolume (POSIX branch, 744-846, 1333-1341, 1609-1762).
func (s *Service) NodeStageVolume(ctx context.Context, req *csi.NodeStageVolumeRequest) (*csi.NodeStageVolumeResponse, error) {
	id, staging, vcap := req.GetVolumeId(), req.GetStagingTargetPath(), req.GetVolumeCapability()
	switch {
	case id == "":
		return nil, status.Error(codes.InvalidArgument, "missing volume_id")
	case staging == "":
		return nil, status.Error(codes.InvalidArgument, "missing staging_target_path")
	case vcap == nil:
		return nil, status.Error(codes.InvalidArgument, "missing capability")
	}

	vc, err := s.volumeContext(ctx, id, req.GetVolumeContext())
	if err != nil {
		return nil, err
	}
	block := vcap.GetBlock() != nil
	f, err := s.assembleStageFlags(vcap, vc, req.GetSecrets())
	if err != nil {
		return nil, err
	}

	nad := ""
	if vc["provisioner_driver"] == "node-manual" {
		nad = vc["node_attach_driver"]
	}
	if ok, reason := s.assert([]*csi.VolumeCapability{vcap}, nad); !ok {
		return nil, status.Error(codes.InvalidArgument, "invalid capability: "+reason)
	}

	if err := s.ensureDir(ctx, staging); err != nil {
		return nil, fmt.Errorf("stage %s: %w", id, err)
	}

	a, ok := s.attacher(vc["node_attach_driver"])
	if !ok {
		return nil, status.Error(codes.InvalidArgument, "unknown/unsupported node_attach_driver: "+contextValue(vc, "node_attach_driver"))
	}
	res, err := a.Stage(ctx, &StageRequest{
		VolumeID: id, StagingPath: staging, Block: block,
		VolumeContext: vc, Secrets: f.Secrets, MountFlags: f.MountFlags,
		VolumeMountGroup: f.VolumeMountGroup, Mounter: s.mounter,
	})
	if err != nil {
		return nil, fmt.Errorf("stage %s: %w", id, err)
	}
	if res.Done {
		return &csi.NodeStageVolumeResponse{}, nil
	}

	switch {
	case block:
		err = s.stageBlock(ctx, staging, res)
	case res.BlockDevice:
		err = s.stageBlockDeviceMount(ctx, staging, vcap, f, res)
	default:
		err = s.stageMount(ctx, staging, vcap, f, res)
	}
	if err != nil {
		return nil, fmt.Errorf("stage %s: %w", id, err)
	}
	return &csi.NodeStageVolumeResponse{}, nil
}

// ensureDir creates dir with mkdir -p -m 0750 when it does not exist (the CSI spec says the
// staging path is a directory even for block volumes).
func (s *Service) ensureDir(ctx context.Context, dir string) error {
	exists, err := s.fs.PathExists(dir)
	if err != nil {
		return err
	}
	if exists {
		return nil
	}
	return s.fs.Mkdir(ctx, dir, []string{"-p", "-m", "0750"})
}

// stageMount mounts res.Device at staging unless it already is.
func (s *Service) stageMount(ctx context.Context, staging string, vcap *csi.VolumeCapability, f stageFlags, res StageResult) error {
	fsType := vcap.GetMount().GetFsType()
	if fsType == "" {
		fsType = res.FsType
	}
	flags := slices.Clone(f.MountFlags)
	if res.MountFlags != nil {
		flags = slices.Clone(res.MountFlags)
	}
	mounted, err := s.mounter.DeviceIsMountedAtPath(ctx, res.Device, staging)
	if err != nil || mounted {
		return err
	}
	// shortcut: no IsBlockDevice/expand/format/fsck hooks, file devices (host:/share, //host/share)
	// never need them; request 08 adds them for the block attachers.
	if f.VolumeMountGroup != "" {
		switch fsType {
		case "exfat", "ntfs", "vfat":
			flags = append(flags, "gid="+f.VolumeMountGroup)
		}
	}
	flags = append(flags, mounter.FsTypeMountFlags(fsType)...)
	return s.mounter.Mount(ctx, res.Device, staging, []string{"-t", mounter.MountFsType(fsType), "-o", strings.Join(flags, ",")})
}

// stageBlock bind mounts res.Device to <staging>/block_device unless it already is.
func (s *Service) stageBlock(ctx context.Context, staging string, res StageResult) error {
	target := blockPath(staging)
	mounted, err := s.mounter.DeviceIsMountedAtPath(ctx, "dev", target)
	if err != nil || mounted {
		return err
	}
	if err := s.ensureDir(ctx, staging); err != nil {
		return err
	}
	exists, err := s.fs.PathExists(target)
	if err != nil {
		return err
	}
	if !exists {
		if err := s.fs.Touch(ctx, target, nil); err != nil {
			return err
		}
	}
	return s.mounter.BindMount(ctx, res.Device, target, []string{"-o", "defaults"})
}
