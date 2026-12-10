// Package csiservice adapts the CSI Identity, Controller and Node gRPC services onto a
// driver.Driver, keeping protocol plumbing out of the drivers.
//
// Ported from democratic-csi (reference/democratic-csi):
//   - bin/democratic-csi (getServer: service registration)
//
// Status: implemented. The adapters forward exactly upstream's 3 Identity, 13 Controller and 8 Node
// RPCs; everything else stays Unimplemented.
package csiservice
