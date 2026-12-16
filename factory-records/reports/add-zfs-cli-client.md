# add-zfs-cli-client: done

Port upstream's Zetabyte helper (src/utils/zfs.js) to Go as internal/clients/zfs. It provides typed methods for the zfs subcommands the drivers use (create, destroy, snapshot, rollback, clone, promote, rename, list, set, get, inherit, unmount, upgrade, remap) and the zpool subcommands the drivers call (list and get for capacity; the rest are stubs returning errors.ErrUnsupported). Every method builds argv on a command.Runner, with upstream's parsing of -H -p output, property handling and conversion to typed Go values, user-property detection, and the default list property sets. Errors are classified into sentinels or types drivers can branch on: does not exist, already exists, busy, and has dependent clones or snapshots. The package honours zfs.cli.sudoEnabled, zfs.cli.paths.{zfs,zpool,sudo,chroot} and zfs.chroot, and runs send | receive as a structured pipeline (two Cmds piped locally, or one remote pipeline built by sshexec from two argv lists). It also adds internal/clients/zfs/zfstest, an in-memory ZFS implementing the same interface, for driver tests and csi-sanity. The compatibility.md section 5 property names become constants in one place. No CSI logic is included.

## Branches (local only; nothing was pushed)

- tarn: `change/add-zfs-cli-client` at 951d7232327b (19 commits)
- AI repo: `change/add-zfs-cli-client` (archive commit 951d7232327b)

## Tasks

- [x] 1.1 (tarn, task): command: `Pipeline{From, To Cmd; Timeout}` with `Validate` (rejects non-nil `To.Stdin`, non-empty `Dir` in either stage, NUL bytes) and the `PipeRunner` interface, with doc comments citing `src/utils/zfs.js` `send_receive`; table tests for `Validate` (command-runner spec: Pipeline type and PipeRunner interface)
- [x] 1.2 (tarn, task): command: `Local.RunPipeline`: validate, start both stages as argv joined by `os.Pipe` (per-stage sudo prefix and env, no shell), Stdout from `To`, Stderr `From` then `To`, ExitCode rule, `*ExitError` when either stage fails, start failure of one stage kills the other, `Pipeline.Timeout`/`DefaultTimeout` and cancellation kill both process groups; tests with `printf`, `cat`, `false`, `sleep` by argv and goleak (command-runner spec: Local pipeline; Local pipeline timeout and cancellation)
- [x] 1.3 (tarn, task): command: `Fake.RunPipeline`: validate, match one expectation with argv `From… "|" To…`, `Stdin` matched against `From.Stdin`, same canned-result, strict and lenient behaviour as `Run`, two `Call`s recorded (From, To); self-tests through the recording fake `testing.TB` (command-runner spec: Fake pipeline)
- [x] 1.4 (tarn, task): sshexec: `Client.RunPipeline` implementing `command.PipeRunner`: validate (no session on error), one line `remoteLine(From) + " | " + remoteLine(To)` through the existing quoting, same connection, reconnect, timeout (`Pipeline.Timeout`) and kill handling as `Run`, exit status mapping; extend the test server so a pipeline line is recorded and answered by a scripted handler; tests for the exact line, non-zero status with stderr, and invalid pipeline (ssh-runner spec: Remote pipeline)
- [x] 1.5 (tarn, task): driver/zfs: exported constants for the 21 `democratic-csi:*` property names and the two `volume-source-for-*` prefixes (citing `controller-zfs/index.js`, `controller-zfs-generic/index.js`, `freenas/api.js`, `freenas/websocket/share.js`); a test that parses the §5 code block and prefixes of `docs/compatibility.md` and compares sets; doc.go keeps its status line (the controller is request 10) but names the constants (zfs-properties spec)
- [x] 1.6 (tarn, task): clients/zfs: package doc (status line removed, `src/utils/zfs.js` cited), `Op` constants, `*Error` (Error/Is/Unwrap), sentinels, `Classify`, `IdempotentTolerates`, `ErrorString`, dataset-name helpers, `Value` (IsSet/Int64/Bool), `IsPropertyValueSet`, `IsUserProperty`, `DefaultZFSListProperties`/`DefaultZpoolListProperties` (fresh slices), `GenerateZvolSize`, `Paths`/`Options` with defaults and `OptionsFromConfig` (zfs.cli.sudoEnabled, zfs.cli.paths.*, zfs.chroot, typed errors naming the key); stderr fixtures under `testdata/stderr/` (one file per sentinel plus `unknown.txt`, `#` comment naming the OpenZFS version); table tests (zfs-client spec: Options from the driver config, Error type, Error classification, Idempotent tolerance rule, Dataset name helpers, Typed values, Property sets and user properties, Zvol size, Zvol block size names)
- [x] 1.7 (tarn, task): clients/zfs: `ListResult`, `Property`, `ParseTable` (trim, split lines, skip empty, split tabs, index by property with "" for missing columns) and `ParsePropertyList` (dataset → property → value/received/source); recorded fixtures `testdata/zfs-list-Hp.txt`, `zfs-get-Hp.txt`, `zpool-list-Hp.txt`, `zpool-status.txt` with the OpenZFS version comment, including a JSON user property value and `-` values; parsing tests (zfs-client spec: zfs list parsing, zfs get parsing)
- [x] 1.8 (tarn, task): clients/zfs: `Client`, `New` (defaults), the private exec path (chroot then `sudo -n` prefix, `Cmd.Timeout`, wrapping runner errors in `*Error` with `Classify`, idempotent tolerance), option structs and the mutation methods `Create` (incl. `-s`), `Destroy` (`-p` always), `Snapshot`, `Rollback`, `Clone`, `Promote`, `Rename`, `Set` (sorted, empty = no call), `Inherit`, `Unmount` (never `-f`), `Upgrade`, `Remap`; argv tests against a strict `command.Fake` for every method, with and without sudo, with chroot, and idempotent on/off (zfs-client spec: Client options and defaults, Chroot and sudo prefix, Property values are passed verbatim, zfs create, Idempotent tolerance, zfs destroy, zfs snapshot and rollback, zfs clone promote and rename, zfs set and inherit, zfs unmount upgrade and remap)
- [x] 1.9 (tarn, task): clients/zfs: `List` (ListOptions incl. Depth>0, Types, SortAsc/SortDesc, default properties, optional dataset), `Get` (GetOptions, `all` default), `ZpoolList`, `ZpoolGet`, `ZpoolStatus` (state line, `UNKNOWN` on failure) and the 22 `Zpool*` stubs returning wrapped `errors.ErrUnsupported`; argv tests with sudo/chroot variants and parsing through the recorded fixtures (zfs-client spec: zfs list arguments, zfs get arguments, zpool list, zpool get, zpool status, Unported zpool subcommands)
- [x] 1.10 (tarn, task): clients/zfs: `SendReceive` as one `command.Pipeline` (per-stage prefix, `Paths.ZFS`, `Options.Timeout`, wrapped `errors.ErrUnsupported` for a runner without `PipeRunner`, errors classified); the `API` interface with `var _ API = (*Client)(nil)`; tests against `Fake.RunPipeline` incl. sudo/chroot and destination-exists stderr (zfs-client spec: zfs send and receive, Shared interface)
- [x] 1.11 (tarn, task): zfstest: `New`, `Options` (Idempotent, Now), `Pool`, the mutex-guarded dataset tree with creation sequence, error construction (`*zfs.Error` with OpenZFS stderr and `zfs.Classify`), `FailNext`, space accounting (refreservation, used, available, quotas, out of space, `SetReferenced`), and `Create`, `Snapshot`, `Clone`, `Promote`, `Destroy` (children, dependent clones, `-r`, `-R`, `-d` deferred, `@%`), `Rename`, `Rollback`, `Unmount`, `Upgrade`, `Remap`; white-box and behavioural tests incl. concurrency under -race (zfs-fake spec: In-memory ZFS construction, Errors look like real ZFS, Create filesystems and volumes, Space accounting, Snapshots, Clones and origin, Promote, Destroy with dependents refused, Deferred destroy and snapshot ranges, Rename rollback unmount and other mutations, fault injection)
- [x] 1.12 (tarn, task): zfstest: `Set`, `Get`, `Inherit` with native/user properties, inheritance and sources, `List` (Recursive, Depth, Types, sorting, default order), `SendReceive`, `ZpoolList`/`ZpoolGet`/`ZpoolStatus`, and `var _ zfs.API = (*ZFS)(nil)`; tests for every remaining zfs-fake scenario through the public `zfs.API` (zfs-fake spec: Properties inheritance and list, List selection and order, Send and receive, zpool views; zfs-client spec: Shared interface)
- [x] 1.13 (tarn, task): docs: add the change file `.changes/unreleased/Added-<YYYYMMDD>-<HHMMSS>.yaml` (kind Added, one sentence: Tarn drives `zfs` and `zpool` like democratic-csi, with sudo and chroot, and copies snapshots with `zfs send | zfs receive` without a shell); mark request 05 done in `docs/roadmap.md`; add ADR `docs/decisions/0019-structured-pipelines.md` and its README row; add the `send | receive` row under Intentional differences in `docs/compatibility.md`, plus a second row there: upstream's failed-command error message is the raw stderr (`zfsErrorStr`, and the reject shape of the other executors), Tarn's is the trimmed stderr followed by ` (exit code N)` (`command.CombinedErrorMessage`, request 04), so the substrings drivers and users search for stay present; also note there that an unknown zvol block size is an error in `GenerateZvolSize` where upstream computes `NaN`; mention `command.PipeRunner` in the "Running programs" section of `ARCHITECTURE.md`
- [x] fix-tarn-1-1 (tarn, review-fix): Fix review finding (internal/clients/zfs/zfstest/list.go:94): With Recursive and Depth both set, Depth is ignored: List(tank, {Recursive:true, Depth:1}) returns tank/a/x, real `zfs l
- [x] fix-tarn-1-2 (tarn, review-fix): Fix review finding (internal/clients/zfs/zfstest/zpool.go:131): The real Client.ZpoolStatus returns "UNKNOWN", nil on every failure. Callers of the fake see an error the real client ne
- [x] fix-tarn-1-3 (tarn, review-fix): Fix review finding (internal/sshexec/client.go:121): These are near-copies of subtle code (never re-send a started command) and must change together; a fix in one copy will 
- [x] test-tarn (tarn, test): Ensure every scenario of tarn has a test

## Spec

Archived as `openspec/changes/archive/2026-12-16-add-zfs-cli-client`.

## Review findings

- review:tarn: [should] openspec/changes/add-zfs-cli-client/specs/zfs-client/spec.md:17 Upstream zfs-generic and freenas/ssh.js never read zfs.chroot. zfs-local-ephemeral-inline never reads sudoEnabled and drops chroot when DEMOCRATIC_CSI_IS_CONTAINER=true. A zfs-generic config with zfs.chroot set would start chrooting, which upstream ignores.
- review:tarn: [nice] internal/clients/zfs/zpool.go:36 Two copies of the same trim/split/skip rules; only the column layout differs (4 columns instead of 5).

## Risks and things not checked

- intake: Request depends on request 04 (command.Runner, sshexec) being present; not verified at intake.
- intake: Where the property-name constants live (this package or internal/driver/zfs) is left for design, as the request says.
- design: The implementer cannot run zfs, so the testdata fixtures and stderr strings are transcribed from OpenZFS 2.2 formats and libzfs messages; replace them with real captures later
- design: Pipeline exit status: local fails if either stage fails, ssh reports only the To status (no portable pipefail)
- design: Using Paths.ZFS instead of a bare 'zfs' in send|receive fails on hosts where only PATH has zfs; every other command already fails there
- design: OptionsFromConfig reads zfs.chroot for every driver; driver requests 11/14/16 must clear it where upstream ignores it
- design: zfstest does not simulate bookmarks, holds, encryption, receive -F or compression
- design: generateZvolSize (zb.helpers) is not ported because the request does not name it; request 10 may need it
- context-packs: Pack sizes are estimates; the shell tool was denied, so character counts were not measured (largest about 16k, under the 32k cap)
- context-packs: ZFS fixtures and stderr texts are transcribed from OpenZFS 2.2 message formats, not captured on a live host (design risk already recorded)
- context-packs: Go constant names in 1.5 beyond the three spec samples and the two prefixes (for example the NVMe-oF spelling) are suggestions; revive must accept the final choice
- context-packs: The 1.13 pack does not update docs/driver-matrix.md (not in touches, no driver finished)
- 1.1: ADR 0019 is cited by number but is written in task 1.13.
- 1.5: Test depends on the exact §5 heading text in docs/compatibility.md
- 1.5: No change file added: the constants are not user-visible
- 1.2: Wait is sequential (From then To); a From that ignores EPIPE and blocks forever is only stopped by timeout or cancellation
- 1.2: Tests ran on macOS only; Linux not run
- 1.6: stderr fixtures are transcribed OpenZFS 2.2 wording, not captured live (stated in each file's comment line)
- 1.6: No change file added (internal package, outside touches globs)
- 1.6: GenerateZvolSize does no overflow guard for capacities near MaxInt64
- 1.4: Pipeline.Timeout path is not covered by a dedicated test; it shares runLine with Run's logic, which is tested via Run
- 1.4: runLine duplicates Run's body, so the two can drift until Run is refactored to call it
- 1.7: The Go gates were only run on internal/clients/zfs, not the whole repo
- 1.7: Only the first run failed, with 'Permission denied: external_directory' and nothing executed. I wrote the files with the write tool and re-ran, and the second run worked.
- 1.8: zpool prefix only unit-tested via command(); ZpoolList is task 1.9
- 1.8: No change file added: internal package, nothing user-visible yet
- 1.9: golangci-lint fails with nolintlint on internal/clients/zfs/client.go:43: the `//nolint:unparam` directive on `run` is now unused because List/Get use its result. client.go is outside this task's touches, so I did not edit it. Delete that one comment line (needs a touches extension or a follow-up).
- 1.9: ZpoolStatus returns UNKNOWN even when the context was cancelled, matching upstream's failure-to-UNKNOWN behaviour
- 1.10: golangci-lint reports an unused //nolint:unparam directive in client.go:43 (pre-existing, outside touches); needs a one-line removal by a task that may edit client.go.
- 1.10: The zfstest half of the Shared interface scenario is task 1.12.
- 1.11: Destroy snapshot ranges other than ds@% (a%b, comma lists) are not parsed (shortcut comment in mutate.go)
- 1.11: Size properties parsed only as integers with optional K/M/G/T/P suffix; other spellings count as unset (shortcut comment in tree.go)
- 1.11: Real `zfs create -p` on an existing dataset may succeed silently; the fake returns ErrExists per the pack
- 1.11: No change file added (not in touches); a user-visible change file may be needed by the final task
- 1.11: Real OpenZFS texts for some cases (cross-pool clone/rename, parent not a filesystem) were written from memory, not verified
- 1.12: golangci-lint reports one issue outside this task's files: unused //nolint:unparam directive at internal/clients/zfs/client.go:43 (nolintlint); not in touches, left unchanged, needs a fix in a later commit
- 1.12: Set volsize does not check pool space for a growing thick volume
- 1.12: Inherit does not error for unknown or non-inheritable properties; unknown property names in List/Get yield '-' instead of real ZFS's invalid property error
- 1.12: No change file added (test-only fake, no user-visible change)
- 1.13: task changelog:check could not run (hack/release/check-fragment.sh needs bash mapfile, missing on this macOS shell); the change file was validated by eye against docs/releasing.md.
- 1.13: The ARCHITECTURE.md and compatibility.md wording about Pipeline/PipeRunner follows the task's description; I did not re-verify it against the landed code.
- review:tarn: Shell was denied, so git diff, go test and gates were not run; I reviewed the working-tree files and assumed they equal change/add-zfs-cli-client.
- review:tarn: I did not check the in-memory ZFS's cost at large dataset counts: used() rescans children, so listing n datasets is O(n^3). Fine at test scale.
- fix-tarn-1-1: Only the zfs package tests were run, not the full suite or golangci-lint
- fix-tarn-1-2: Other fake methods may still return errors where the real client swallows them; only ZpoolStatus was checked
- fix-tarn-1-3: Gates were run for ./internal/sshexec only, not the whole repo
- test-tarn: No new tests were added, so nothing was verified beyond the existing assertions. I did not mutate the implementation to check that the existing tests would fail on a regression.
- test-tarn: I did not run integration tests (TARN_INTEGRATION=1); they are outside the gate.

## Shortcuts (Ponytail)

- tarn:internal/clients/zfs/zfstest/mutate.go:169 — other snapshot ranges ("a%b") and comma lists are not parsed; add them when a
- tarn:internal/clients/zfs/zfstest/tree.go:222 — a plain integer with an optional K, M, G, T or P suffix (powers of 1024); other

## Usage

Total: 37.46M tokens (34.96M cache read, 334.4k out) · $18.45 over 24 sessions.

| Agent | Tokens | Share | Cost |
|---|---|---|---|
| implementer-tarn | 14.47M | 39% | $6.24 |
| architect | 11.78M | 31% | $7.57 |
| reviewer | 9.42M | 25% | $4.06 |
| tester | 990.4k | 3% | $0.32 |
| explorer | 731.5k | 2% | $0.08 |
| orchestrator | 72.0k | 0% | $0.19 |

| Task or step | Tokens | Share | Cost |
|---|---|---|---|
| review:tarn | 9.42M | 25% | $4.06 |
| context-packs | 6.54M | 17% | $3.67 |
| design | 4.82M | 13% | $3.37 |
| 1.12 | 2.52M | 7% | $1.01 |
| 1.11 | 2.12M | 6% | $1.10 |
| 1.6 | 1.51M | 4% | $0.61 |
| 1.8 | 1.25M | 3% | $0.49 |
| 1.9 | 1.24M | 3% | $0.55 |
| test-tarn | 990.4k | 3% | $0.32 |
| 1.4 | 783.1k | 2% | $0.30 |
| explore:tarn | 731.5k | 2% | $0.08 |
| fix-tarn-1-3 | 681.8k | 2% | $0.17 |
| fix-tarn-1-2 | 670.9k | 2% | $0.18 |
| 1.7 | 636.3k | 2% | $0.27 |
| 1.13 | 620.9k | 2% | $0.21 |
| 1.2 | 452.2k | 1% | $0.23 |
| 1.3 | 444.4k | 1% | $0.20 |
| fix-tarn-1-1 | 429.4k | 1% | $0.16 |
| 1.5 | 429.2k | 1% | $0.31 |
| reword | 419.5k | 1% | $0.53 |
| 1.10 | 356.5k | 1% | $0.18 |
| 1.1 | 332.9k | 1% | $0.26 |
| intake | 72.0k | 0% | $0.19 |

Top consumers: review:tarn (9.42M), context-packs (6.54M), design (4.82M), 1.12 (2.52M), 1.11 (2.12M).
Retry overhead: 0 tokens (0%).
Wasted re-reads of unchanged files: 19.
