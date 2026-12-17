package node

import (
	"context"

	"github.com/Supporterino/tarn/internal/filesystem"
)

// StageRequest is what the Service hands an [Attacher] when staging a volume. Everything except
// MountFlags is read-only for the attacher.
type StageRequest struct {
	VolumeID, StagingPath string
	// Block is true for an access_type block capability.
	Block bool
	// VolumeContext is the resolved volume_context.
	VolumeContext map[string]string
	// Secrets are the normalised node_stage_secrets.
	Secrets map[string]string
	// MountFlags is the assembled flag list, a copy the attacher may extend.
	MountFlags []string
	// VolumeMountGroup is "" unless the capability and --csi-version allow it.
	VolumeMountGroup string
	// Mounter is for attachers that stage themselves (hostpath).
	Mounter Mounter
}

// StageResult is what an [Attacher] returns.
type StageResult struct {
	// Device is what to mount: a block device or a remote source such as host:/share.
	Device string
	// FsType is the filesystem type; empty lets the Service default it.
	FsType string
	// MountFlags replaces the request's flags when the attacher changed them.
	MountFlags []string
	// BlockDevice reports that Device is a local block device (iscsi, nvmeof, zvol): mount access
	// partitions, formats, checks and grows it.
	BlockDevice bool
	// Done means the attacher mounted the volume itself and the Service has nothing left to do.
	Done bool
}

// Attacher stages one node_attach_driver. Name is the volume_context value it serves.
type Attacher interface {
	Name() string
	Stage(ctx context.Context, req *StageRequest) (StageResult, error)
}

// BlockDetacher releases a transport's view of a block device after unstage (requests 08, 09).
// handledAll reports that no other detacher needs to run for the volume.
type BlockDetacher interface {
	Detach(ctx context.Context, dev filesystem.BlockDevice) (handledAll bool, err error)
}

// NamespaceRescanner rescans an NVMe namespace before a filesystem is expanded (request 09).
type NamespaceRescanner interface {
	RescanNamespaces(ctx context.Context, device string) error
}
