// Package mounter queries the mount table and mounts, bind mounts and unmounts filesystems for
// the node service. Mount-table queries use findmnt; mounting and unmounting run mount and umount
// with upstream's fallbacks. Every tool runs through [command.Runner]; there is no dependency on
// k8s.io/mount-utils (design decision 1).
//
// Host wiring (the local runner) lives only in host_linux.go; other platforms get a stub that
// returns [errors.ErrUnsupported].
//
// Ported from democratic-csi (reference/democratic-csi):
//   - src/utils/mount.js
//   - src/driver/index.js (the NodeStageVolume, NodeUnstageVolume, NodePublishVolume and
//     NodeUnpublishVolume defaults and fallbacks)
package mounter
