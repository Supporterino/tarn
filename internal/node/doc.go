// Package node implements the CSI Node service (stage, publish, stats, expand) on POSIX hosts,
// dispatching on the volume_context node_attach_driver.
//
// Ported from democratic-csi (reference/democratic-csi):
//   - src/driver/index.js (NodeStageVolume ... NodeExpandVolume)
//
// Status: not yet implemented; see docs/roadmap.md for the request that fills it in.
package node
