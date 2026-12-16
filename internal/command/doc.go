// Package command runs external programs without a shell, locally or through an ssh session,
// with optional sudo, timeouts and captured output.
//
// Every call site describes a program as a [Cmd] (name and argv) and runs it through a [Runner].
// A runner never joins the argv into a shell string (ADR 0006), and runners do not log commands:
// callers log their own redacted line. [Local] runs programs on this host, the sshexec package
// runs the same argv on a remote host, and [Fake] scripts expectations for tests. A non-zero exit
// is returned as an [*ExitError] together with the full [Result].
//
// Ported from democratic-csi (reference/democratic-csi):
//   - src/utils/zfs_local_exec_client.js
//   - src/driver/controller-client-common/index.js (exec)
//   - the exec helpers in src/utils/mount.js, src/utils/filesystem.js, src/utils/iscsi.js,
//     src/utils/nvmeof.js, src/utils/restic.js and src/utils/kopia.js (timeouts, error shapes)
//   - src/utils/zfs.js (zfsErrorStr, the timeout wording)
//
// The ssh client (src/utils/zfs_ssh_exec_client.js) is ported in package sshexec.
package command
