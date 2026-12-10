# Refined request

<!-- Tarn (Go port of democratic-csi), request 05: zfs and zpool client. Run: loomwright run --request docs/requests/05-zfs-cli-client.md -->

## Original

Port `src/utils/zfs.js` (the `Zetabyte` helper) as `internal/clients/zfs`: typed methods for the
`zfs` and `zpool` subcommands the drivers use, built as argv on a `command.Runner`, with upstream's
parsing of `-H -p` output, property handling, error classification, sudo and chroot support, and
`send | receive`. Add an in-memory fake ZFS for controller tests.

## Clarifications

- **scope**:
  - `zfs`: `create` (filesystem and volume, `-p`, `-o`, `-s`, `-V`), `destroy` (`-r`, `-R`, `-f`, `-d`), `snapshot`, `rollback`, `clone`, `promote`, `rename`, `list` (`-H -p -o`, `-t`, `-r`, `-d`, `-S`/`-s`), `set`, `get` (`-H -p -o name,property,value,received,source`), `inherit`, `unmount`, `upgrade`, `remap`.
  - `zpool`: the subcommands upstream wraps (`list`, `get`, `status`, … see the method list) at least as far as the drivers call them (`list`/`get` for capacity); the rest may stay unimplemented with `errors.ErrUnsupported` but listed.
  - Helpers from `zb.helpers`: error string extraction, `isZfsSnapshot`, dataset name parsing, the `DEFAULT_ZFS_LIST_PROPERTIES` / `DEFAULT_ZPOOL_LIST_PROPERTIES` sets, conversion of `-p` values to typed Go values (`int64`, `bool`, `-` → unset), user property detection (`module:property`).
  - Error classification as sentinels/types drivers branch on: dataset does not exist, already exists, busy, has dependent clones/snapshots.
  - Options: `zfs.cli.sudoEnabled`, `zfs.cli.paths.{zfs,zpool,sudo,chroot}`, `zfs.chroot` (prefix with the chroot binary), all from the driver config.
  - `send_receive` as two `Cmd`s connected by a pipe (local) or one remote pipeline built by `sshexec` from two argv lists (no free-form shell).
  - `internal/clients/zfs/zfstest`: an in-memory ZFS (datasets, volumes, snapshots, clones, user properties, `used`/`available` accounting, `origin`) implementing the same interface, for driver tests and csi-sanity.
- **out-of-scope**:
  - Any CSI logic (request 10).
  - `zpool` mutation commands no driver calls (`attach`, `replace`, `scrub`, …): stubs only.
- **verification**:
  - Argv tests for every implemented method against `command.Fake` (with and without sudo, with chroot).
  - Parsing tests from recorded `zfs list -H -p` / `zfs get -H -p` outputs committed under `testdata/` (with the OpenZFS version noted), including user properties containing tabs-free JSON values and `-` values.
  - Error classification table from recorded stderr strings of real `zfs` errors.
  - `zfstest` behaves like real ZFS for the operations the controller uses (create, snapshot, clone, promote, destroy with dependents refused).
  - `task check` passes.
- **constraints**:
  - Property names in `docs/compatibility.md` §5 are constants in one place (exported from this package or `internal/driver/zfs`, decide in design) and never re-typed.
  - No shell string building; `send | receive` is the only pipeline and it is structured.
- **extra**:
  - Upstream: `reference/democratic-csi/src/utils/zfs.js` (`Zetabyte`: `helpers` from line 68, `zpool` from line 234, `zfs` from line 906, `exec` and chroot handling near line 1600, `ZfsSshProcessManager` from line 1669).
  - Depends on: 04.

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
