// Package oplock implements the per-key in-flight operation lock that makes concurrent CSI
// calls on the same volume or snapshot fail fast with codes.Aborted.
//
// Ported from democratic-csi (reference/democratic-csi):
//   - bin/democratic-csi (operationLock)
//   - src/utils/general.js (lockKeysFromRequest)
//
// Status: keys, Locker and the memory backend implemented (request 02); the kubernetes backend
// lands with request 27.
package oplock
