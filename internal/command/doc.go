// Package command runs external programs without a shell, locally or through an ssh session,
// with optional sudo, timeouts and captured output.
//
// Ported from democratic-csi (reference/democratic-csi):
//   - src/utils/zfs_local_exec_client.js
//   - src/utils/zfs_ssh_exec_client.js
//   - src/driver/controller-client-common/index.js (exec)
//
// Status: not yet implemented; see docs/roadmap.md for the request that fills it in.
package command
