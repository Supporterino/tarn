// Package driver defines the Driver interfaces every storage backend implements and the
// factory that maps the configured driver name to an implementation.
//
// Ported from democratic-csi (reference/democratic-csi):
//   - src/driver/factory.js
//
// Status: factory implemented; every name is recognised but not yet implemented (New reports
// "driver <name> is not implemented in this build"). See docs/roadmap.md for the requests that
// fill in the drivers.
package driver
