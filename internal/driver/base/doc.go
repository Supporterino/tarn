// Package base holds the behaviour every upstream driver inherits from CsiBaseDriver:
// capability defaults, parameter normalisation, volume id generation, volume context lookup
// and access-mode handling.
//
// Ported from democratic-csi (reference/democratic-csi):
//   - src/driver/index.js (CsiBaseDriver, non-node parts)
//
// Status: the Identity service (request 02) and Base, Options, New, the version-gated
// controller and node capabilities and NodeGetInfo (request 03) are implemented; the
// parameter, option, volume id and volume context helpers land with the rest of request 03.
package base
