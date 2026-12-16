// Package sshexec runs programs on a remote host over ssh and implements [command.Runner].
//
// One [Client] serves one sshConnection. It connects lazily on the first Run and shares that
// one connection between all commands, each in its own exec session; setting the environment
// variable SSH_REUSE_CONNECTION=0 gives every command a connection of its own instead.
// Keep-alives and one reconnect after a lost connection keep the shared connection healthy.
//
// A remote command is built from argv by [QuoteCommand], the only function that quotes
// anything (ADR 0006); sudo, environment and working directory are added around it as words,
// never as shell text from the caller.
//
// Host keys are accepted unconditionally unless sshConnection.hostKey or
// sshConnection.knownHostsFile is set (ADR 0018). Passwords, passphrases and private keys never
// appear in errors or logs; log records carry only host, port and username.
//
// Ported from democratic-csi (reference/democratic-csi):
//   - src/utils/zfs_ssh_exec_client.js
package sshexec
