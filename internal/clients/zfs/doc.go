// Package zfs wraps the zfs and zpool command line tools (the upstream Zetabyte helper) behind
// a command.Runner: typed errors, dataset-name helpers, property values and client options.
//
// Ported from democratic-csi (reference/democratic-csi):
//   - src/utils/zfs.js
package zfs
