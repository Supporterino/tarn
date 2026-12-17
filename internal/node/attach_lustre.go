package node

import "context"

// lustreAttacher serves node_attach_driver "lustre".
type lustreAttacher struct{}

// Name returns "lustre".
func (lustreAttacher) Name() string { return "lustre" }

// Stage returns the lustre source and the default fs type; flags are unchanged.
//
// Ported from src/driver/index.js NodeStageVolume (case "lustre", 849-852 and 1609-1625).
func (lustreAttacher) Stage(_ context.Context, req *StageRequest) (StageResult, error) {
	return StageResult{Device: remoteDevice(req.VolumeContext), FsType: "lustre", MountFlags: req.MountFlags}, nil
}
