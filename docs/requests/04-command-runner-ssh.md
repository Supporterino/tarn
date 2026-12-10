# Refined request

<!-- Tarn (Go port of democratic-csi), request 04: command runner, fake runner and ssh runner. Run: loomwright run --request docs/requests/04-command-runner-ssh.md -->

## Original

Build the single way the driver runs external programs: `internal/command` with a local runner
and a strict fake for tests, and `internal/sshexec` that runs the same commands on a remote host
over a pooled, keep-alive ssh connection. This replaces upstream's `zfs_local_exec_client.js`,
`zfs_ssh_exec_client.js` and the ad-hoc `child_process` calls.

## Clarifications

- **scope**:
  - `command.Cmd{Name, Args, Stdin, Env, Dir, Sudo, Timeout}`, `command.Result{Stdout, Stderr, ExitCode}`, `command.Runner` interface, `*command.ExitError` carrying the result, helpers `Output(ctx, r, cmd)` and `CombinedErrorMessage` producing upstream-like error text (`stderr` first, then exit code).
  - `command.Local`: `exec.CommandContext`, process-group kill on cancellation, optional sudo prefix (configurable `sudo` path, `-n`), per-tool default timeouts from the `*_DEFAULT_TIMEOUT` env vars in `docs/compatibility.md` §1.
  - `command.Fake`: ordered or unordered expectations keyed by exact argv (+ stdin match), canned results, strict mode failing on unexpected and on unconsumed expectations at `t.Cleanup`, and a recorder that captures calls for assertions.
  - `internal/sshexec`: `sshConnection` config (`host`, `port`, `username`, `password`, `privateKey`, `keepaliveInterval` default 10000 ms, `readyTimeout`), lazy connect, reuse of one connection per config (`SSH_REUSE_CONNECTION`), reconnect on broken connections, keep-alives, per-command sessions, and the one POSIX quoting function that turns argv into the remote command line (ADR 0006).
  - Host key policy: accept any host key by default (upstream behaviour), with optional `sshConnection.hostKey` / `knownHostsFile` keys that enforce verification when set; document both in the config reference.
  - Redaction: passwords and keys never appear in logs or errors.
- **out-of-scope**:
  - The zfs command builder (request 05).
  - Upstream's `chroot` wrapping for zfs (request 05 adds it on top of `Cmd`).
- **verification**:
  - `command.Local` tests with portable commands (`true`, `false`, `sh -c` is forbidden: use `printf`/`cat` via argv), timeout and cancellation kill the process, stdin is delivered, sudo prefix built correctly (asserted on the argv, not executed).
  - `command.Fake` self-tests, including strict-mode failures reported through a fake `testing.TB`.
  - `sshexec` tests against an in-process ssh server built with `golang.org/x/crypto/ssh` on `127.0.0.1:0`: password and key auth, command exit codes and stderr, reconnect after the server drops the connection, keep-alive, concurrent sessions.
  - Fuzz test: quoting any argv and parsing it back with a POSIX-shell word splitter yields the same argv.
  - `goleak` clean; `task check` passes.
- **constraints**:
  - Modules allowed: `golang.org/x/crypto`.
  - No call to a shell anywhere in this package, including tests.
- **extra**:
  - Upstream: `reference/democratic-csi/src/utils/zfs_local_exec_client.js`, `src/utils/zfs_ssh_exec_client.js`, `src/driver/controller-client-common/index.js` `exec`, the `exec` helpers at the end of `src/utils/{mount,filesystem,iscsi,nvmeof}.js` (timeouts, error shapes).
  - Depends on: 01 (logging).

## Instructions for the architect

Treat the clarifications as part of the request. If they conflict with the original, the
clarification wins. Keep anything not named here out of scope. If a question only a human can
answer remains, list it in the handoff `openQuestions`; the factory asks it and records the
Q&A in `openspec/changes/<id>/questions.md`.

Project rules for this port:

- Read `AGENTS.md`, `ARCHITECTURE.md`, `docs/compatibility.md`, `docs/toolchain.md` and
  `docs/testing.md` before designing.
- Naming (ADR 0015): everything a user sees is Tarn (`tarn` binary, `TARN_*` env vars for new
  settings, `github.com/Supporterino/tarn` module); every identifier upstream stores or reads
  (ZFS properties, `democratic-csi.org/` parameters, `DEMOCRATIC_CSI_*` env vars, driver names)
  stays exactly as upstream has it.
- Read the upstream code cited under **extra** in `reference/democratic-csi/` before writing the
  spec. Every behaviour a user, Kubernetes or a storage system can observe becomes a requirement
  with at least one scenario, and the requirement names the upstream file and function it ports.
- Plan tests against `command.Fake`, replayed transcripts and golden files. Nothing in the unit
  suite may need root, Linux, a real tool or the network; it must pass on macOS.
- Split tasks by package and give every task `repo: "."`, `deps` and `touches`, so tasks in
  independent packages run in parallel and tasks in one package run in order.
- Only add modules from the allow-list in `docs/toolchain.md`.
- The last task adds one change file `.changes/unreleased/<Kind>-<YYYYMMDD>-<HHMMSS>.yaml`
  (kind `Added` for newly ported behaviour unless the request says otherwise, one user-facing
  sentence; format in `docs/releasing.md`) and updates this request's row in `docs/roadmap.md`
  (and `docs/driver-matrix.md` where a driver or building block changes status). Never edit
  `CHANGELOG.md`, create tags or set a version anywhere.
- Never edit anything under `reference/`.
