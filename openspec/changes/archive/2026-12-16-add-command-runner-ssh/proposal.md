## Why

Every storage and node tool Tarn drives (`zfs`, `zpool`, `iscsiadm`, `nvme`, `mount`, `targetcli`,
`restic`, …) has to be run locally or on a remote host over ssh. Upstream does this with
`src/utils/zfs_local_exec_client.js` (`cp.exec` of a joined, unescaped string),
`src/utils/zfs_ssh_exec_client.js` (ssh2, one reused connection, unescaped strings) and an `exec`
copy in each utility (`controller-client-common`, `mount.js`, `iscsi.js`, `nvmeof.js`, …) with its
own timeout and error shape. Requests 05, 06, 11, 16 and 18 all build on one runner, so it has to
exist first, run argv without a shell (ADR 0006), and be fakeable in tests.

## What Changes

- `internal/command`: `Cmd{Name, Args, Stdin, Env, Dir, Sudo, Timeout}`, `Result{Stdout, Stderr,
  ExitCode}`, the `Runner` interface, `*ExitError` (carries the `Result`, timeout flag and cause),
  `ErrTimeout`, `Output(ctx, r, cmd)` and `CombinedErrorMessage(Result)`.
- `command.Local`: `exec.CommandContext`, own process group killed with SIGTERM (then SIGKILL after a
  grace period) on timeout or cancellation, `sudo -n` prefix with a configurable sudo path, a
  per-runner default timeout, and `LoadTimeouts` reading `MOUNT_`, `FILESYSTEM_`, `ISCSI_`,
  `NVMEOF_`, `RESTIC_` and `KOPIA_DEFAULT_TIMEOUT` with upstream defaults.
- `command.Fake`: strict, ordered or unordered expectations keyed by exact argv with optional stdin
  match, canned results, failures reported through `testing.TB` (unexpected calls immediately,
  unconsumed expectations at `Cleanup`), a lenient mode and a call recorder.
- `internal/sshexec`: `Options` decoded from `sshConnection` (`host`, `port`, `username`,
  `password`, `privateKey`, `passphrase`, `keepaliveInterval` default 10000 ms, `readyTimeout`
  default 20000 ms, new `hostKey`, `knownHostsFile`), a `Client` implementing `command.Runner` with
  lazy connect, one shared connection (disabled by `SSH_REUSE_CONNECTION=0`, as upstream),
  reconnect on a broken connection, keep-alives, one session per command, sudo/env/dir composition,
  timeouts and cancellation, and `QuoteCommand`, the only function that turns argv into a remote
  command line.
- Host keys: any host key is accepted by default (upstream behaviour); `sshConnection.hostKey` or
  `sshConnection.knownHostsFile` enforce verification. These two keys are Tarn-only settings
  outside the top-level `tarn` key, which `docs/compatibility.md` §2 otherwise requires; the change
  records this in ADR 0018 (upstream's ssh2 ignores both keys, so a config stays usable with the
  upstream image).
- Passwords, passphrases and private keys never appear in logs, errors or `fmt` output of the
  options.
- Adds `golang.org/x/crypto` v0.61.0 (allow-listed).

## Capabilities

### New Capabilities

- `command-runner`: the `internal/command` types, helpers, `Local` runner, timeout settings and the
  `Fake` test runner.
- `ssh-runner`: the `internal/sshexec` options, client, connection lifecycle, host key policy,
  quoting and redaction.

### Modified Capabilities

- none

## Impact

- Repo `tarn`: new code in `internal/command` and `internal/sshexec` (both currently `doc.go`
  stubs); no existing package changes behaviour. Nothing imports them yet.
- `go.mod`/`go.sum`: adds `golang.org/x/crypto` v0.61.0.
- Config: reads `sshConnection` (upstream keys) plus the new optional `sshConnection.hostKey` and
  `sshConnection.knownHostsFile`; environment: `SSH_REUSE_CONNECTION` and the six
  `*_DEFAULT_TIMEOUT` variables from `docs/compatibility.md` §1, unprefixed as upstream.
- Docs: `docs/compatibility.md` (new ssh keys, timeout variable parsing), new ADR 0018 and its
  README row, `ARCHITECTURE.md` `Cmd` snippet, `docs/roadmap.md` row 04, one change file.
- Downstream API: requests 05, 06, 11, 16 and 18 consume `Cmd`, `Result`, `Runner`, `ExitError`
  and `Fake`; their signatures are fixed by this change.
- No CSI API, volume id, ZFS property or `volume_context` change.
