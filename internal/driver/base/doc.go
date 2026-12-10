// Package base holds the behaviour every upstream driver inherits from CsiBaseDriver:
// capability defaults, parameter normalisation, volume id generation, volume context lookup
// and access-mode handling.
//
// Ported from democratic-csi (reference/democratic-csi):
//   - src/driver/index.js (CsiBaseDriver, non-node parts)
//
// Status: the minimal Identity service (GetPluginInfo, GetPluginCapabilities, Probe) is
// implemented (request 02); the rest lands with request 03.
package base
