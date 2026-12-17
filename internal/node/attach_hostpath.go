package node

import (
	"context"
	"fmt"
)

// hostpathAttacher serves node_attach_driver "hostpath".
type hostpathAttacher struct{}

// Name returns "hostpath".
func (hostpathAttacher) Name() string { return "hostpath" }

// Stage bind mounts volume_context.path on the staging path unless it is already a mount point,
// for mount and block access alike, with no options: configured mount flags are never used. It
// always reports Done.
//
// Ported from src/driver/index.js NodeStageVolume (case "hostpath", 1333-1341).
func (hostpathAttacher) Stage(ctx context.Context, req *StageRequest) (StageResult, error) {
	mounted, err := req.Mounter.PathIsMounted(ctx, req.StagingPath)
	if err != nil {
		return StageResult{}, fmt.Errorf("hostpath: check %s: %w", req.StagingPath, err)
	}
	if !mounted {
		if err := req.Mounter.BindMount(ctx, contextValue(req.VolumeContext, "path"), req.StagingPath, nil); err != nil {
			return StageResult{}, fmt.Errorf("hostpath: bind mount: %w", err)
		}
	}
	return StageResult{Done: true}, nil
}
