package node

import "github.com/Supporterino/tarn/internal/driver/base"

// FileCapabilities returns the default node RPC capabilities of the file drivers (nfs, smb,
// lustre, hostpath). Every call returns a new value.
//
// Ported from src/driver/controller-client-common/index.js constructor (node rpc defaults).
func FileCapabilities() base.GatedCapabilities {
	return base.GatedCapabilities{
		Always: []string{"STAGE_UNSTAGE_VOLUME", "GET_VOLUME_STATS"},
		Gates:  []base.Gate{{Constraint: ">=1.5.0", Add: []string{"SINGLE_NODE_MULTI_WRITER"}}},
	}
}
