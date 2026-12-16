// Package zfs implements the shared ZFS controller logic (create, clone, delete, expand,
// snapshots, list) used by every zfs-backed driver through a share backend.
//
// The package already holds the ZFS user property names and snapshot name prefixes that every
// zfs-backed driver stores on the storage system (properties.go).
//
// Ported from democratic-csi (reference/democratic-csi):
//   - src/driver/controller-zfs/index.js
//   - src/driver/controller-zfs-generic/index.js
//   - src/driver/freenas/api.js
//   - src/driver/freenas/websocket/share.js
//
// Status: not yet implemented; see docs/roadmap.md for the request that fills it in.
package zfs
