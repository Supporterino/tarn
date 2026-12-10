// Package base holds the behaviour every upstream driver inherits from CsiBaseDriver:
// capability defaults, parameter normalisation, volume id generation, volume context lookup
// and access-mode handling.
//
// Ported from democratic-csi (reference/democratic-csi):
//   - src/driver/index.js (CsiBaseDriver, non-node parts)
//
// Status: not yet implemented; see docs/roadmap.md for the request that fills it in.
package base
