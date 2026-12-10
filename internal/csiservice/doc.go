// Package csiservice adapts the CSI Identity, Controller and Node gRPC services onto a
// driver.Driver, keeping protocol plumbing out of the drivers.
//
// Ported from democratic-csi (reference/democratic-csi):
//   - bin/democratic-csi (service registration)
//
// Status: not yet implemented; see docs/roadmap.md for the request that fills it in.
package csiservice
