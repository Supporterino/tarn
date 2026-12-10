# Refined request

<!-- Tarn (Go port of democratic-csi), request 14: zfs-local-dataset, zfs-local-zvol and zfs-local-ephemeral-inline. Run: loomwright run --request docs/requests/14-zfs-local.md -->

## Original

Port the node-local ZFS drivers: `zfs-local-dataset` and `zfs-local-zvol` (controller and node run
on the same host, topology-constrained, `zfs-local` attach driver), and `zfs-local-ephemeral-inline`
(CSI inline ephemeral volumes created and destroyed in NodePublish/NodeUnpublish).

## Clarifications

- **scope**:
  - `internal/driver/zfslocal` for `zfs-local-dataset` / `zfs-local-zvol`: `ShareBackend` with no network share, `volume_context` `node_attach_driver: zfs-local`, `zfs_asset_name`, `filesystem` (dataset) or zvol device; `getAccessibleTopology` and `NodeGetInfo` with the node topology key upstream uses; local `command.Local` runner with `zfs.chroot`/paths support.
  - `zfs-local` attacher in `internal/node`: dataset → set `mountpoint`/mount at the staging path as upstream; zvol → `/dev/zvol/<name>` device, format/mount or block publish; unstage; stats; expand.
  - `zfs-local-ephemeral-inline`: NodePublishVolume creates the dataset/zvol under `zfs.datasetParentName` with upstream's properties (`managed_resource`, `csi_volume_name`, provisioner keys) and mounts it; NodeUnpublishVolume unmounts and destroys; `GetCapacity`, `ValidateVolumeCapabilities`, `assertCapabilities` as upstream.
  - Mark the three names implemented.
- **out-of-scope**:
  - Cross-node migration of local volumes.
- **verification**:
  - Controller tests on `zfstest`; node attacher tests with fake mounter/filesystem; ephemeral publish/unpublish tests including idempotency and cleanup after partial failure.
  - `examples/zfs-local-*.yaml` and `ci/configs/zfs-local/*.yaml` construct drivers.
  - Integration test (Linux, root, a file-backed zpool): create, stage, publish, expand, delete.
  - `task check` passes.
- **constraints**:
  - Topology key and values identical to upstream (they are stored in PV node affinity).
- **extra**:
  - Upstream: `reference/democratic-csi/src/driver/controller-zfs-local/index.js` (whole file, `ZFS_ASSET_NAME_PROPERTY_NAME`, `getAccessibleTopology`, `NodeGetInfo`), `src/driver/zfs-local-ephemeral-inline/index.js` (whole file), `src/driver/index.js` `case "zfs-local"` branches; README sections `zfs-local-ephemeral-inline` and `zfs-local-{dataset,zvol}`.
  - Depends on: 07, 10.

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
