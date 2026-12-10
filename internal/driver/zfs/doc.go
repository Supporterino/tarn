// Package zfs implements the shared ZFS controller logic (create, clone, delete, expand,
// snapshots, list) used by every zfs-backed driver through a share backend.
//
// Ported from democratic-csi (reference/democratic-csi):
//   - src/driver/controller-zfs/index.js
//
// Status: not yet implemented; see docs/roadmap.md for the request that fills it in.
package zfs
