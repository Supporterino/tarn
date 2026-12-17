# add-node-iscsi-attacher: done

Port upstream democratic-csi's src/utils/iscsi.js to a new internal/iscsi package and add the iscsi attacher to the shared Node service. The package covers interface listing and showing, node DB entries (including CHAP and node.session.* attributes), session queries, target discovery, login (single portal and multi-portal multipath), logout, session rescan, portal parsing and device resolution by portal/IQN/LUN. It honours ISCSI_DEFAULT_TIMEOUT and upstream's retry and wait loops. The attacher reads portal, portals, interface, iqn and lun from volume_context and CHAP from node_stage_secrets. It selects the multipath (dm) device and formats on first use per node.format. It runs fsck per node.mount.checkFilesystem, mounts, and logs out on unstage only when no other volume uses the session. It also covers raw block publish (bind of the device file), block stats and expand (rescan plus partition/filesystem expansion). Portal hostname lookup follows upstream fix #393. Secrets are scrubbed from logs and errors, and the iscsiadm binary name and invocations stay as upstream's. Tests use command.Fake and recorded iscsiadm transcripts and must pass on macOS. A Linux/root targetcli loopback integration test is included, and the change ends with a change file and updates to docs/roadmap.md and docs/driver-matrix.md.

## Branches (local only; nothing was pushed)

- tarn: `change/add-node-iscsi-attacher` at eb1f4b2f1541 (21 commits)
- AI repo: `change/add-node-iscsi-attacher` (archive commit eb1f4b2f1541)

## Tasks

- [x] 1.1 (tarn, task): iscsi parsers: types (`Interface`, `Session`, `SessionDetails` with `Fields`/`Sections`/`Host` and `Target()`/`PersistentPortal()`/`AttachedDisks()`, `SCSIHost`, `SCSIDevice`, `Target`) and pure parsers `ParseIfaceList`, `ParseIfaceShow`, `ParseSessions`, `ParseSessionsDetails`, `ParseDiscovery` ported from src/utils/iscsi.js; recorded fixtures in testdata (iface-show.txt, iface-show-default.txt, session.txt incl. IPv6, session-P3.txt, session-P3-multipath.txt, session-P3-two-luns.txt, discovery.txt, each with an open-iscsi version comment line) and `.golden.json` files for the -P 3 fixtures; table tests (iscsi-initiator spec: ListInterfaces, ShowInterface, GetSessions, GetSessionsDetails grouping, GetSessionsDetails sections and devices, DiscoverTargets parsing parts)
- [x] 1.2 (tarn, task): iscsi client: `New(Options{Runner, Timeout, Logger, LookupHost})`, exec with `iscsiadm` name, 30 s default timeout, the `executing iscsi command:` log line with password/password_in redaction, scrubbed `*command.ExitError` copies; `ListInterfaces`, `ShowInterface`, `CreateNodeDBEntry` (ordered attributes, 1 s × 5 DB-failure retry), `DeleteNodeDBEntry`, `GetSessions`/`GetSessionsDetails` (exit 21 → empty), `GetSession` (five portal forms, lookup only for non-IP hosts, failure log line, sentinel), `DiscoverTargets`, `Login` (exit 15 ok), `Logout` (exit 21 ignored), `RescanSession` (negative id error), `ParsePortal`, `DevicePathByPortalIQNLUN`; strict command.Fake argv tests, synctest for the retry, fake resolver, captured slog handler; doc.go status line removed (iscsi-initiator spec: all requirements) — 2 failed attempts
- [x] 1.3 (tarn, task): mounter: `ListMounts(ctx)` running `findmnt --list --output source,target,fstype -b -J` (no `--nofsroot`, configured findmnt path, exit 1 → empty, other errors returned), parsed into `MountDetails`; command.Fake tests with a recorded list fixture containing a `udev[/sdc]` bind (mounter spec: ListMounts)
- [x] 1.4 (tarn, task): filesystem: `GetDeviceHolders(ctx, device)` (Realpath, then `/dev/<name>` for each entry of `block/<base>/holders` in the injected sys tree, missing directory → empty, ErrUnsupported default tree off Linux); fstest.MapFS tests (filesystem spec: GetDeviceHolders)
- [x] 1.5 (tarn, task): node host adapters: extend `node.Filesystem` (Realpath, FormatDevice, CheckFilesystem, GetBlockDevicePartitionCount, GetBlockDeviceLastPartition, GetBlockDeviceLargestPartition, PartitionDeviceWindows, ExpandPartition, GetAllDeviceMapperSlaveDevices, GetDeviceMapperDeviceFromSlaves, DeviceIsIscsi, GetBlockDeviceParent, GetDeviceHolders) and `node.Mounter` (DeviceIsMounted, ListMounts); compile-time assertions; inert implementations on `nodetest.Host` (ListMounts returns its mount table) with tests (node-service spec: Host adapters for block attachers, Partition adapters for block attachers, Device-mapper and transport adapters for block attachers, Mounter adapters for block attachers)
- [x] 1.6 (tarn, task): node block-device stage: `StageResult.BlockDevice`; in NodeStageVolume, mount access with `BlockDevice` runs `stageBlockDeviceMount` (ext4 default, last partition + ExpandPartition, ntfs gpt partitioning, format with `node.format.<fs>.customOptions` via FormatOptions, fs type from blkid, fsck per `node.mount.checkFilesystem.<fs>` with JS truthiness, pre-mount FAT grow, mount with existing fs-type flags, post-mount ext/btrfs/xfs grow, FAILED_PRECONDITION for unknown fs, resize2fs superblock-checksum recovery with warn line); command.Fake tests through a test attacher returning `BlockDevice: true` (node-service spec: Block-device stage fs type and partitions, Block-device stage ntfs partitioning, Format on first use, Filesystem check before mount, Block-device mount, Grow after block-device mount, resize2fs superblock recovery)
- [x] 1.7 (tarn, task): node iscsi attacher: `ISCSIClient` interface (implemented by `*iscsi.Client`), `ISCSIOptions`, `NewISCSIAttacher` (name `iscsi`, nil checks); `retryDelay` in retry.go (plain 2 s delay, ctx aware, synctest test); Stage: portal list (trim, :3260, dedupe), node DB attributes (`node.startup=manual` first, sorted `node-db.` secrets), retry 5 × CreateNodeDBEntry and 15 × Login, GetSession + UNKNOWN message, RescanSession, device path from session portal, 30 s device wait with warn/info lines, Realpath, 2 s settle, dedupe, UNKNOWN `unable to attach any iscsi devices`, partial warn, multipath selection with UNKNOWN `failed to discover multipath device`, `StageResult{Device, BlockDevice: true}`; tests with a fake ISCSIClient and command.Fake (single portal, two-portal multipath, single dm slave, CHAP argv, login retry, missing session, device timeout) (node-iscsi-attacher spec: Attacher construction, Portal list, Node DB attributes and CHAP, Node DB and login retries, Session lookup and rescan, Device wait, Device collection, Multipath device selection, Stage result)
- [x] 1.8 (tarn, task): node iscsi detacher: `NewISCSIDetacher`; Detach: DeviceIsIscsi filter, parent name and the parent's holders, GetSessionsDetails match on attached disk, last-user rule over siblings (a: DeviceIsMounted on /dev/<s> or on its dm device from GetDeviceMapperDeviceFromSlaves; b: ListMounts entry with source /dev/<s> or ending in `[/<s>]`, table read once per call; c: GetDeviceHolders(/dev/<s>) minus the parent's holders non-empty) → skip logout and node DB delete with info `skipping iscsi logout, session <target> <portal> still in use by <s>`; otherwise logout and node DB delete loops (2 s, 30 s, silent give-up); handledAll false; synctest tests: no sibling (upstream logout path), sibling filesystem mount, sibling mounted through its dm device, sibling block bind mount (`udev[/sdc]`), sibling via multipath dm holder, own dm holder excluded, idle sibling logs out, multipath slaves in two sessions, logout always failing (node-iscsi-attacher spec: iSCSI detacher session match, Last-user logout rule, Sibling in use by a mount, Sibling in use by a block bind mount, Sibling in use by a device-mapper holder, Logout and delete loops)
- [x] 1.9 (tarn, task): node iSCSI RPC tests: NodeStageVolume/NodeUnstageVolume/NodePublishVolume/NodeGetVolumeStats/NodeExpandVolume over a real `iscsi.Client`, mounter and filesystem on strict command.Fake with injected dev/sys trees: mount first stage (mkfs.ext4 -m 0, mount), block stage bind, re-stage idempotency, unstage with logout, unstage with logout skipped while a sibling LUN is in use (staging still removed), read-only block publish, block stats, multipath expand without iscsiadm, CHAP password absent from logs and RPC errors (node-iscsi-attacher spec: Stage result, Last-user logout rule, Block publish, stats and expand of iSCSI volumes, CHAP secrets never logged)
- [x] 1.10 (tarn, task): node iSCSI integration test (`//go:build integration && linux`, skipped unless TARN_INTEGRATION=1 and root): targetcli fileio LUN on 127.0.0.1:3260 with generated node ACLs, NodeStageVolume (mount, ext4) through command.Local-backed iscsi client/mounter/filesystem, write and read a file, NodeUnstageVolume, assert `iscsiadm -m session` exits 21, remove the target in cleanup (node-iscsi-attacher spec: iSCSI integration test)
- [x] 1.11 (tarn, task): docs: change file .changes/unreleased/Added-<YYYYMMDD>-<HHMMSS>.yaml (kind Added, one sentence: Tarn nodes can stage, publish, expand and unstage iSCSI volumes, single-portal or multipath with CHAP, exactly as democratic-csi does); docs/roadmap.md row 08 → done; docs/driver-matrix.md: the `src/utils/iscsi.js` building-block row and any `iscsi` node-attach status text updated to ported (no driver row changes status); docs/compatibility.md intentional-difference rows for the last-user logout rule (upstream logs out unconditionally and breaks other LUNs of a shared target, e.g. node-manual; Tarn skips logout and node DB delete while a sibling disk of the session is mounted, block bind mounted or held by another dm device; identical with one LUN per target), ShowInterface lines without `=`, non-numeric portal port error and sorted node DB attribute order
- [x] fix-tarn-1-1 (tarn, review-fix): Fix review finding (internal/node/stage_blockdev.go:63): An empty detected type (udev data not ready after mkfs) is not set back to ext4 as upstream index.js 1610-1624 does, so 
- [x] fix-tarn-1-2 (tarn, review-fix): Fix review finding (.changes/unreleased/Added-20261217-142633.yaml:2): No driver builds the attacher in this change (D11), and the change itself adds intentional differences (last-user rule, 
- [x] test-tarn (tarn, test): Ensure every scenario of tarn has a test — 1 failed attempt
- [x] fix-tarn-gap-1 (tarn, review-fix): Fix review finding (internal/filesystem/holders.go:26): Scenario 'Partition held by a dm device': a partition has no /sys/block/<base>, and the spec requires reading /sys/class
- [x] fix-tarn-gap-2 (tarn, review-fix): Fix review finding (internal/node/detach_iscsi.go:150): Scenarios 'Sibling partition mounted', 'Sibling partition block bind mount' and 'Sibling partition held by a dm device':
- [x] fix-tarn-2-1 (tarn, review-fix): Fix review finding (internal/iscsi/portal_test.go:34): No test name or scenario comment cites the spec scenario 'Non-numeric port'.
- [x] fix-tarn-3-1 (tarn, review-fix): Fix review finding (internal/node/detach_iscsi.go:84): A sibling that is being removed, or a bogus name from a LUN without a block device (the parser can yield 'Id'), makes Ge

## Spec

Archived as `openspec/changes/archive/2026-12-17-add-node-iscsi-attacher`.

## Review findings

- review:tarn: [nice] openspec/changes/add-node-iscsi-attacher/specs/node-iscsi-attacher/spec.md:153 The Last-user logout rule requirement, design D5 and docs/compatibility.md do not mention this behaviour, so the contract is incomplete.
- review:tarn: [nice] openspec/changes/add-node-iscsi-attacher/specs/node-iscsi-attacher/spec.md:3 The Attacher construction requirement says the detacher takes the same options and only requires Client and Filesystem.

## Risks and things not checked

- intake: I did not read the upstream source, so this scope comes from the request text alone. The architect should check the CHAP key naming and the hostname-lookup behaviour against src/utils/iscsi.js and the iscsi branches in src/driver/index.js.
- intake: iscsiadm errors echo their arguments, including CHAP secrets, so error scrubbing must cover every code path that returns command output.
- design: The openspec validator was not re-run in this session; the requirement lengths were checked by counting.
- context-packs: The Mounter field on ISCSIOptions is not in the approved spec text; a reviewer may flag it.
- context-packs: A failed sibling check after umount fails NodeUnstageVolume, and kubelet's retry will not reach the detacher again, so the session can leak.
- context-packs: internal/mounter/testdata/README.md is outside 1.3's touches; the new findmnt-list fixture row must be added later.
- context-packs: Discovery target parsing for multi-colon names follows upstream, not the spec's 'after first colon' wording.
- context-packs: The integration test needs udev for /dev/disk/by-path and skips when there is a pre-existing session; the hand-written -P 3 fixtures are only checked against real output there.
- context-packs: Upstream's 'retry - waiting Nms' console line is not ported, since it is not in the spec.
- 1.3: testdata/README.md was outside my touches, so it has no row for findmnt-list-bind.json (hand-written, util-linux 2.37+ layout). Task 1.11 or a reviewer should add it.
- 1.4: golangci-lint (host and GOOS=linux) could not run here: it exited 3 with 'parallel golangci-lint is running'; the gate run must confirm lint
- 1.4: the Linux code path and the Linux test run were not exercised locally, only darwin; the unsupported-default test is skipped on Linux by design
- 1.1: Fixtures are hand-written in open-iscsi 2.1.8 layout, not captured from a live iscsiadm; real output on other versions may differ
- 1.1: Golden files were generated from this implementation and checked by hand against the scenarios, not against upstream JS output
- 1.1: Two //nolint:prealloc directives in parse.go (with explanation)
- 1.2: If another golangci-lint is running when the gate starts, it can fail with the same lock error again.
- 1.6: Upstream's 'set default fs_type if still unset' step (ext4 for iscsi/nvmeof when blkid returns an empty type) is not ported. The stage code does not know the attach driver. An empty blkid type reaches the default branch and returns FAILED_PRECONDITION 'unsupported/unknown filesystem '.
- 1.6: No change file added; the task's touch list did not include .changes/unreleased.
- 1.7: No change file added: .changes/ is outside the touches globs and the attacher is not yet registered anywhere user-visible
- 1.7: The 'Registered next to file attachers' scenario is tested through NodeStageVolume only up to the attacher's missing-session error; full RPC mount path is task 1.9
- 1.7: A cancelled context during a wait returns a wrapped context error, not a gRPC status
- 1.8: A failed sibling check, or any other error from DeviceIsIscsi, GetBlockDeviceParent or GetSessionsDetails, fails NodeUnstageVolume after the umount; kubelet's retry will not re-enter the detach path.
- 1.8: The compatibility.md intentional-difference row for the last-user rule is task 1.11's job and is not added here.
- 1.8: No end-to-end test with the real mounter and filesystem; that is task 1.9.
- 1.10: Not run: this machine is macOS, so the real round trip (targetcli, iscsid, udev, root) is unverified. Only compilation and lint for linux+integration were checked.
- 1.10: If this targetcli does not serve 127.0.0.1 by default, stage will fail; add 'targetcli /iscsi/<iqn>/tpg1/portals create 127.0.0.1 3260' then.
- 1.10: If unstage leaves a session, the final assertion fails; that would point at the detacher's -P 3 parsing against real iscsiadm output, whose fixtures are hand-written.
- 1.9: NodeGetVolumeStats on a file-style publish target would look up <target>/block_device, which cannot exist (upstream quirk kept in stats.go); not tested, not patched.
- 1.9: Spec scenarios for password_in redaction and multipath logout are not exercised end to end here; covered by the detacher and iscsi unit tests.
- 1.11: Did not run changelog:check or the Go gates; only docs and YAML changed
- 1.11: Compatibility row wording was taken from the task text, not re-verified against the spec files
- review:tarn: Not checked: the exact diff range 3d9a788..change/add-node-iscsi-attacher (no shell access); if the working tree differs from the branch head, files outside internal/iscsi, internal/node, internal/filesystem/holders.go and internal/mounter/list.go were not reviewed.
- review:tarn: Gates (go test -race, golangci-lint) were not run by the reviewer.
- review:tarn: ParseSessionsDetails keeps upstream's pairing quirk: a scsi LUN line without an 'Attached scsi disk' line yields a bogus disk name (for example 'Id'). With the last-user rule that sibling cannot be checked, counts as in use and keeps the session logged in (a leak, logged as a warning, not data loss).
- review:tarn: Go's net.DefaultResolver.LookupHost may order addresses differently from Node's dns.lookup; this only matters for host-name portals that resolve to several addresses.
- fix-tarn-1-1: Upstream index.js 1610-1624 could not be read (external directory denied); exact placement relative to the fsck check unverified.
- fix-tarn-1-1: No .changes/unreleased change file added.
- fix-tarn-1-2: Gates were not run; only a YAML change file was touched.
- test-tarn: TestIntegrationISCSILoopback is Linux-only and needs root and TARN_INTEGRATION=1, so it was not executed on this macOS host.
- fix-tarn-gap-1: golangci-lint and full ./... tests not run locally; only the filesystem package was tested.
- fix-tarn-gap-2: A sibling that vanishes between session listing and lsblk makes unstage fail with an error instead of being treated as idle
- fix-tarn-3-1: A permanently uncheckable sibling keeps the iSCSI session logged in (leak, not data loss); upstream would log out.
- fix-tarn-3-1: Full-repo gates and GOOS=linux lint not run; only internal/node was tested and linted.

## Usage

Total: 66.78M tokens (63.73M cache read, 310.3k out) · $25.49 over 31 sessions.

| Agent | Tokens | Share | Cost |
|---|---|---|---|
| reviewer | 22.20M | 33% | $7.94 |
| architect | 19.45M | 29% | $9.59 |
| implementer-tarn | 19.14M | 29% | $6.59 |
| tester | 4.40M | 7% | $1.06 |
| explorer | 1.51M | 2% | $0.12 |
| orchestrator | 73.4k | 0% | $0.19 |

| Task or step | Tokens | Share | Cost |
|---|---|---|---|
| review:tarn | 22.20M | 33% | $7.94 |
| design | 9.70M | 15% | $4.53 |
| context-packs | 8.79M | 13% | $4.10 |
| 1.9 | 4.92M | 7% | $1.14 |
| test-tarn | 4.40M | 7% | $1.06 |
| 1.7 | 2.17M | 3% | $0.69 |
| 1.6 | 2.07M | 3% | $0.60 |
| 1.2 | 1.98M | 3% | $0.61 |
| explore:tarn | 1.51M | 2% | $0.12 |
| 1.8 | 1.16M | 2% | $0.45 |
| 1.1 | 1.02M | 2% | $0.55 |
| reword | 956.2k | 1% | $0.97 |
| fix-tarn-3-1 | 730.1k | 1% | $0.21 |
| fix-tarn-gap-2 | 724.8k | 1% | $0.22 |
| 1.4 | 707.3k | 1% | $0.34 |
| fix-tarn-1-1 | 621.0k | 1% | $0.32 |
| 1.5 | 581.1k | 1% | $0.24 |
| 1.10 | 561.4k | 1% | $0.26 |
| 1.3 | 547.7k | 1% | $0.32 |
| 1.11 | 434.0k | 1% | $0.17 |
| fix-tarn-gap-1 | 418.5k | 1% | $0.13 |
| fix-tarn-1-2 | 246.2k | 0% | $0.10 |
| fix-tarn-2-1 | 245.8k | 0% | $0.23 |
| intake | 73.4k | 0% | $0.19 |

Top consumers: review:tarn (22.20M), design (9.70M), context-packs (8.79M), 1.9 (4.92M), test-tarn (4.40M).
Retry overhead: 3.47M tokens (5%).
Wasted re-reads of unchanged files: 28.
