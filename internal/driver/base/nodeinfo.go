package base

import (
	"context"
	"fmt"

	"github.com/container-storage-interface/spec/lib/go/csi"
)

// NodeGetInfo returns CSI_NODE_ID (from the injected environment) or the hostname as node id.
// It advertises no volume limit and no topology.
//
// Ported from src/driver/index.js NodeGetInfo.
func (b *Base) NodeGetInfo(_ context.Context, _ *csi.NodeGetInfoRequest) (*csi.NodeGetInfoResponse, error) {
	id, _ := b.lookupEnv("CSI_NODE_ID")
	if id == "" {
		h, err := b.hostname()
		if err != nil {
			return nil, fmt.Errorf("node id: read hostname: %w", err)
		}
		id = h
	}
	return &csi.NodeGetInfoResponse{NodeId: id, MaxVolumesPerNode: 0}, nil
}
