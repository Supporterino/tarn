# Refined request

<!-- Tarn (Go port of democratic-csi), request 06: mounts and filesystems. Run: loomwright run --request docs/requests/06-mounter-filesystem.md -->

## Original

Port `src/utils/mount.js` and `src/utils/filesystem.js` as `internal/mounter` and
`internal/filesystem`: mount-table queries, mount/bind/unmount, block device inspection
(partitions, device mapper, iSCSI/NVMe-oF detection), formatting, fsck, partition and filesystem
expansion and usage statistics, using `k8s.io/mount-utils` where it fits and the command runner
for the rest.

## Clarifications

- **scope**:
  - `internal/mounter`: `DeviceIsMounted`, `GetDeviceMounts`, `PathIsMounted`, `DeviceIsMountedAtPath`, `GetMountDetails` (findmnt-equivalent fields), mount option parsing and queries, `GetMountPointDevice`, `IsBindMountedBlockDevice`, `GetMountPointFsType`, `Mount`, `BindMount`, `Umount` (with upstream's lazy/force fallbacks), honouring `MOUNT_DEFAULT_TIMEOUT`.
  - `internal/filesystem`: `IsBlockDevice`, device-mapper helpers, `GetAllBlockDevices`/`GetBlockDevice` (lsblk JSON), partition helpers, `DeviceIsFormatted`, `DeviceIsIscsi`, `DeviceIsNVMEoF`, `GetDeviceFilesystemInfo` (blkid, with `FILESYSTEM_TYPE_DETECTION_STRATEGY`), `FormatDevice` (`node.format.<fs>.customOptions`), `CheckFilesystem` (`node.mount.checkFilesystem.<fs>`), `RescanDevice`, `ExpandPartition`, `ExpandFilesystem` (resize2fs, xfs_growfs, btrfs), `GetInodeInfo`/stats, `Realpath`, path helpers.
  - Linux implementations in `_linux.go`; `_other.go` stubs returning `errors.ErrUnsupported` so darwin builds and tests pass.
  - Tool output parsing (findmnt/lsblk/blkid JSON and text) separated from execution so it is unit-testable on any OS.
- **out-of-scope**:
  - Windows variants (request 23).
  - The decision of *when* to format, mount or expand (Node service, request 07).
- **verification**:
  - Parser tests on recorded `findmnt -J`, `lsblk -J -b -O`, `blkid -p -o export`, `xfs_info` outputs in `testdata/` (tool versions noted).
  - Argv tests on `command.Fake` for every mutating operation, including custom format and fsck options from config.
  - Integration tests (build tag `integration`, root, Linux) with a loop device: format ext4/xfs, mount, bind, expand, stats, unmount.
  - `task check` passes on darwin.
- **constraints**:
  - Modules allowed: `k8s.io/mount-utils`, `k8s.io/utils`, `golang.org/x/sys`.
  - Same default mount options and format options as upstream; list them as requirements.
- **extra**:
  - Upstream: `reference/democratic-csi/src/utils/mount.js`, `src/utils/filesystem.js`, `examples/node-common.yaml` (the `node.mount` and `node.format` options).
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
