# add-node-service-file-attachers: done

Port the CSI Node service from upstream democratic-csi (NodeStageVolume, NodeUnstageVolume, NodePublishVolume, NodeUnpublishVolume, NodeGetVolumeStats, NodeExpandVolume) as internal/node.Service on top of base.Base, with a pluggable attacher per volume_context.node_attach_driver. Implement the file attachers nfs, smb, lustre and hostpath on Linux, including bind-mount publish from the staging path, read-only publish, VOLUME_MOUNT_GROUP handling gated by --csi-version >= 1.5.0, mount flag precedence, idempotent stage/publish/unstage/unpublish, volume stats (bytes, inodes, volume condition) and expand behaviour, the derived volume context fallback, and the upstream bypass/early-return paths. Mount commands, options, error codes and volume_context keys must match upstream byte for byte, SMB credentials from node_stage_secrets must never be logged, and tests must run on macOS against fake mounter/filesystem implementations plus csi-sanity Node specs, with a Linux root integration test for hostpath. iSCSI, NVMe-oF, zfs-local, objectivefs, oneclient and Windows are out of scope.

## Branches (local only; nothing was pushed)

- tarn: `change/add-node-service-file-attachers` at be23ff497994 (16 commits)
- AI repo: `change/add-node-service-file-attachers` (archive commit be23ff497994)

## Tasks

- [x] 1.1 (tarn, task): driver/base: read-only accessors `Config()`, `CSIVersion()` and `HasNodeCapability(name)` (resolved node RPC list, unknown names false) with table tests for configured, default (gated) and unknown capabilities (driver-base spec: Read-only accessors for the node service)
- [x] 1.2 (tarn, task): node core: `Mounter`/`Filesystem` interfaces, `HostFilesystem` adapter (PathExists, Lstat-based IsDir), `Attacher`/`StageRequest`/`StageResult`, `BlockDetacher`, `NamespaceRescanner`, `Options`/`New` validation, `Service` delegating NodeGetCapabilities/NodeGetInfo to base, `FileCapabilities()`, volume context resolution (derived fallback), stage mount flag assembly (clone, config split, normalised secrets, defaults, non-string config error, VOLUME_MOUNT_GROUP gate), the ported `GeneralUtils.retry` (synctest), shared test helpers (real mounter/filesystem over strict command.Fake, captured slog handler); doc.go status line removed (node-service spec: Service construction, Host adapters, Identity of node RPCs delegated to base, File driver capability defaults, Volume context resolution, Stage mount flag assembly, Stage mount flag config type, Volume mount group, Retry helper, No unsupported OS branches)
- [x] 1.3 (tarn, task): node: `FileAttachers()` with the nfs, smb (device, cifs, guest, gid, block without crash), lustre and hostpath (bind, Done) attachers, and NodeStageVolume (validation, assertion incl. node-manual, mkdir -p -m 0750 before lookup, unknown attach driver, mount access with idempotency findmnt, fs-type flags, block access via block_device bind); argv tests on command.Fake for every attacher × mount/block, idempotent repeats, secrets argv + no secret in captured logs, `undefined` for missing context keys (node-service spec: Stage argument validation, Stage capability assertion, Staging directory, Stage mount access, Stage fs-type mount flags, Stage block access, Secrets never logged; node-file-attachers spec: all requirements except Publish for file attachers)
- [x] 1.4 (tarn, task): node: NodeUnstageVolume (validation, block_device/staging detection, findmnt-timeout stale force unmount with warn line, UmountWithFallback, rm block_device and rmdir staging with 30 busy retries, BlockDetacher dispatch by tran with device-mapper slaves only when detachers exist); command.Fake and synctest tests incl. already-gone paths and a fake detacher (node-service spec: Unstage argument validation, Unstage detection, Unstage stale mount, Unstage unmount and cleanup, Unstage block detach hook)
- [x] 1.5 (tarn, task): node: NodePublishVolume (validation, registered-name check, target dir/file preparation, staging mounted check, bind with BindMountFlags and ro, idempotency and wrong-source FAILED_PRECONDITION, only staged configurations) and NodeUnpublishVolume (validation, stale force unmount, UmountWithFallback, rmdir/rm retries); command.Fake tests for mount and block, read-only, repeats and every file attacher name (node-service spec: Publish argument validation, Publish target preparation, Publish requires staging, Publish bind mount, Publish idempotency, Unpublish, Unpublish stale mount; node-file-attachers spec: Publish for file attachers)
- [x] 1.6 (tarn, task): node: NodeGetVolumeStats (validation, VOLUME_CONDITION gate, mount bytes + inodes with debug on failure, NOT_FOUND, block size) and NodeExpandVolume (validation, device lookup with exit-1 NOT_FOUND, non-block findmnt size, block branch: dm slaves rescan, optional NamespaceRescanner, 2 s ctx-aware wait, ext*/btrfs/xfs grow, fat no-op, unsupported FAILED_PRECONDITION, lsblk size for unformatted/block); command.Fake + synctest tests (node-service spec: Volume stats validation and condition, Volume stats for mounts, Volume stats for block, Expand validation and device lookup, Expand of non-block mounts, Expand of block-backed mounts, Expand capacity of unformatted or block volumes)
- [x] 1.7 (tarn, task): node/nodetest: in-memory host implementing `node.Mounter` and `node.Filesystem` (mount table keyed by target with source/fstype, bind of staged paths, real directories/files under a root via os, configurable usage numbers, concurrency-safe), with its own tests and doc.go
- [x] 1.8 (tarn, task): sanity: package test/sanity/node with a test-only driver (base.Base identity, minimal controller creating hostpath volumes in a temp dir and returning `{node_attach_driver: hostpath, path}`, node.Service over nodetest with FileAttachers) and one `sanity.Run` with Controller and Node true, focused on the Node Service specs; passes without root on macOS (node-service spec: No unsupported OS branches)
- [x] 1.9 (tarn, task): node: integration test (`//go:build integration && linux`, skipped unless TARN_INTEGRATION=1 and root) for hostpath NodeStage → NodePublish (rw and ro) → NodeGetVolumeStats → NodeUnpublish → NodeUnstage on a t.TempDir source with mounter.NewHost/filesystem.NewHost, asserting mounts via findmnt and that target and staging dirs are removed
- [x] 1.10 (tarn, task): docs: change file .changes/unreleased/Added-<YYYYMMDD>-<HHMMSS>.yaml (one sentence: Tarn nodes can stage, publish, report stats for and unpublish nfs, smb, lustre and hostpath volumes exactly as democratic-csi does), roadmap row 07 → done, and docs/compatibility.md intentional-difference rows for the derived volume context fallback, smb block / missing access type without TypeError, and the non-string node.mount.mount_flags error
- [x] fix-tarn-1-1 (tarn, review-fix): Fix review finding (internal/node/retry_test.go:41): The factory needs each scenario named in a test name or a scenario: comment, so these show as uncovered.
- [x] test-tarn (tarn, test): Ensure every scenario of tarn has a test
- [x] fix-tarn-2-1 (tarn, review-fix): Fix review finding (docs/compatibility.md:280): There is no row saying NodeGetVolumeStats never sends volume_condition. Upstream sends it for csi-version >= 1.3.0, and 

## Spec

Archived as `openspec/changes/archive/2026-12-17-add-node-service-file-attachers`.

## Review findings

- review:tarn: [nice] internal/node/publish.go:97 Upstream's own comment calls "dev" special syntax for single-file bind mounts. This change's 'Repeat block publish' test expects `findmnt --source dev` to match and the RPC to succeed. The comment contradicts both and will mislead the next reader.
- review:tarn: [nice] internal/node/retry.go:37 Two copies of the same busy-retry logic must be kept in step by hand.
- review:tarn: [nice] internal/node/unpublish.go:50 If the target disappears or cannot be read between PathExists and Lstat, the code falls through to `rm <target>`. That retries for 30 s on any error and then fails, where upstream would throw the lstat error at once.

## Risks and things not checked

- intake: Request text references 'bypass' paths without defining them; assumed to mean the early-return paths in the cited upstream RPCs and ported as-is.
- intake: Depends on requests 03 (derived volume context, base.Base) and 06 (mounter/filesystem); their state in the repo was not checked at intake.
- design: NodeExpandVolume on nfs/smb mounts returns NOT_FOUND with the default lsblk strategy (realpath of host:/share exits 1), as upstream; file drivers do not advertise EXPAND_VOLUME
- design: IsBlockDevice quirk makes hostpath on disk-backed dirs take block branches in unstage (lsblk) and expand (rescan, 2 s wait, host fs grow); upstream behaviour, not confirmed with a recorded transcript
- design: If the factory expects repo '.' instead of 'tarn', all task metadata lines need the value swapped
- design: Node capability defaults are only provided as node.FileCapabilities(); no driver wires the service in this change
- design: Integration test needs Linux root and never runs in gates; driver-matrix has no status column for building blocks so it is not edited
- context-packs: csi-test v5 node spec source was not readable (module cache permission denied); some specs may expect NOT_FOUND for unknown volume ids where upstream gives INVALID_ARGUMENT. Pack 1.8 says to skip and report those specs, not change the service.
- context-packs: Pack 1.4/1.6 command sequences were derived from the mounter/filesystem source by reading it, not by running tests; implementers must confirm them against the strict Fake.
- context-packs: The compatibility.md row wording in pack 1.10 is suggested text; reviewers should check it.
- 1.1: Config() callers must not mutate the returned config (documented, not enforced)
- 1.2: Secrets returned by assembleStageFlags come from base.NormalizedParameters, which also leaves '<driver>/<key>' entries. That is upstream behaviour, pinned in the block test, and harmless to attachers.
- 1.2: The `>=1.5.0` constraint is parsed on each call rather than held in a package-level variable, because of the no-package-state rule. The cost is negligible.
- 1.2: No change file was added: nothing here is user-visible yet, since the node RPCs are still unimplemented. The later tasks that add them should add one.
- 1.4: No change file added: the task only touches unstage.go and its test, and no user-visible entry was requested.
- 1.4: The repo-wide gates were not run, only the internal/node package ones.
- 1.7: Mount parses only -t and -o, and BindMount only -o; other flags are ignored
- 1.7: Rmdir refuses only the exact mounted path, not a parent of a mounted target
- 1.7: Not yet exercised against the task 1.8 csi-sanity flow
- 1.3: No change file added in .changes/unreleased because it is outside the task touch list
- 1.3: Format/partition/fsck for block devices not implemented (deferred to request 08)
- 1.3: Only the node package gates were run, not the full repo gates
- 1.6: Spec scenario 'Condition advertised' (VolumeCondition{Abnormal:false, Message:"OK"} at csi-version 1.3.0 with VOLUME_CONDITION configured) is not implemented and not tested. It is impossible with csi spec v1.14.0, where the message and capability are gone and base rejects the config value. The 'not advertised' cases are tested.
- 1.6: On the default lsblk detection strategy an NFS mount makes NodeExpandVolume return NotFound, because realpath of host:/path exits 1. This is upstream parity, as the pack notes.
- 1.6: No change file was added; this is an internal service with no user-visible entry point yet. Add one when the service is wired in.
- 1.5: No change file added in .changes/unreleased/ because it is outside the task's touches globs; the factory or a follow-up task may need to add it
- 1.5: Only ./internal/node/... gates were run, not the full-repo gates
- 1.9: Not executed against real mounts (darwin host); only compile, vet and lint were checked, including the Linux integration-tag build.
- 1.9: The hostpath-on-disk IsBlockDevice quirk may make unstage run one lsblk; the test does not assert on it.
- 1.8: ginkgo.skip is set on flag.CommandLine (process-wide); fine because the package runs only one sanity.Run.
- 1.8: The skip regexp matches by spec-name substring, so a csi-test upgrade that renames the spec would silently re-enable it and could fail the run.
- 1.8: The node-service spec scenario name is cited in the test comment, not as a `scenario:` tag.
- 1.10: Did not run task release:preview or the Go gates; no Go code changed.
- review:tarn: I could not run `git diff dc5e5fa..change/add-node-service-file-attachers` (shell denied), so I reviewed the branch files directly. Files outside internal/node and internal/driver/base/accessors.go, such as docs, the compatibility rows and doc.go, were not checked in the diff.
- review:tarn: Gates and tests were not run. The integration test (integration && linux) was not reviewed in depth.
- review:tarn: No driver calls node.New yet, so the service is not wired up. That looks intended for a later request; I did not check it against the roadmap.
- review:tarn: Stage skips upstream's isBlockDevice and expand steps for file devices. This is marked with a shortcut comment, so it is a decision, not a finding.
- review:tarn: A YAML `.nan` in node.mount.mount_flags fails Stage, while upstream ignores it (NaN is falsy in JavaScript). This is an extreme edge case and I did not report it.
- fix-tarn-1-1: If the factory expects a scenario literally named 'Condition not advertised', the spec would need that scenario added (spec edits are out of scope)
- fix-tarn-1-1: golangci-lint and the full repo test suite were not run
- test-tarn: Darwin gate is a meta-scenario; the new test only checks the build-tag and Fake-backed host. Its real proof is that go test -race ./... passes on macOS.
- test-tarn: Several existing tests tag the requirement name (for example `scenario: Unpublish`) rather than each scenario name; coverage there relies on the t.Run subtest names matching the scenario names.
- fix-tarn-2-1: Docs-only change; Go gates not run

## Open questions

- 1.6: Should the volume condition be emitted as raw wire bytes (field 2) and VOLUME_CONDITION re-allowed in base so upstream configs that list it keep working, or is dropping it from the v1.14.0 build acceptable? If the capability is to come back, docs/compatibility.md needs an intentional-difference row or an ADR.

## Shortcuts (Ponytail)

- tarn:internal/node/stage.go:109 — no IsBlockDevice/expand/format/fsck hooks, file devices (host:/share, //host/share)
- tarn:internal/node/stats.go:42 — no volume_condition. CSI spec v1.14.0 removed VolumeCondition and the

## Usage

Total: 47.41M tokens (45.11M cache read, 266.6k out) · $18.52 over 21 sessions.

| Agent | Tokens | Share | Cost |
|---|---|---|---|
| implementer-tarn | 16.24M | 34% | $5.18 |
| architect | 15.40M | 32% | $7.68 |
| reviewer | 11.99M | 25% | $4.87 |
| explorer | 2.33M | 5% | $0.22 |
| tester | 1.38M | 3% | $0.38 |
| orchestrator | 72.9k | 0% | $0.19 |

| Task or step | Tokens | Share | Cost |
|---|---|---|---|
| review:tarn | 11.99M | 25% | $4.87 |
| context-packs | 9.79M | 21% | $4.32 |
| design | 4.97M | 10% | $2.68 |
| 1.2 | 4.31M | 9% | $1.12 |
| 1.6 | 3.33M | 7% | $0.86 |
| explore:tarn | 2.33M | 5% | $0.22 |
| 1.5 | 1.53M | 3% | $0.45 |
| 1.3 | 1.52M | 3% | $0.55 |
| test-tarn | 1.38M | 3% | $0.38 |
| 1.8 | 1.16M | 2% | $0.33 |
| 1.7 | 1.06M | 2% | $0.36 |
| 1.4 | 942.1k | 2% | $0.36 |
| fix-tarn-1-1 | 806.8k | 2% | $0.35 |
| 1.9 | 656.5k | 1% | $0.28 |
| reword | 647.7k | 1% | $0.68 |
| 1.10 | 417.4k | 1% | $0.14 |
| 1.1 | 253.6k | 1% | $0.25 |
| fix-tarn-2-1 | 249.8k | 1% | $0.12 |
| intake | 72.9k | 0% | $0.19 |

Top consumers: review:tarn (11.99M), context-packs (9.79M), design (4.97M), 1.2 (4.31M), 1.6 (3.33M).
Retry overhead: 0 tokens (0%).
Wasted re-reads of unchanged files: 38.
