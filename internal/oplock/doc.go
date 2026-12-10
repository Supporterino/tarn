// Package oplock implements the per-key in-flight operation lock that makes concurrent CSI
// calls on the same volume or snapshot fail fast with codes.Aborted.
//
// Ported from democratic-csi (reference/democratic-csi):
//   - bin/democratic-csi (operationLock)
//   - src/utils/general.js (lockKeysFromRequest)
//
// Status: not yet implemented; see docs/roadmap.md for the request that fills it in.
package oplock
