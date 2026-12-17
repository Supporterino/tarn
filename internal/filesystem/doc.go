// Package filesystem handles block devices and filesystems: detection, formatting, fsck,
// resize, partitions and usage statistics, plus the small path helpers (realpath, symlink,
// mkdir, ...) the node service needs.
//
// Every tool runs as an argv through a [command.Runner]; there is no shell. Host access
// (the /dev and /sys trees and the sysfs writer) lives only in the _linux.go files; other
// platforms get stubs that return [errors.ErrUnsupported].
//
// Ported from democratic-csi (reference/democratic-csi):
//   - src/utils/filesystem.js
package filesystem
