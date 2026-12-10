# Refined request

<!-- Tarn (Go port of democratic-csi), request 10: shared ZFS controller. Run: loomwright run --request docs/requests/10-controller-zfs-core.md -->

## Original

Port `ControllerZfsBaseDriver` (`src/driver/controller-zfs/index.js`) as `internal/driver/zfs`:
the Controller service shared by every zfs-backed driver, parameterised by a `ShareBackend` and a
ZFS client interface. Covers CreateVolume (empty, from snapshot, from volume, detached variants),
DeleteVolume (including `retain`), ControllerExpandVolume, GetCapacity, ControllerGetVolume,
ListVolumes and ListSnapshots with pagination, CreateSnapshot (including detached snapshots),
DeleteSnapshot, ValidateVolumeCapabilities and Probe.

## Clarifications

- **scope**:
  - `zfs.Controller` implementing `csi.ControllerServer` on `base.Base`, with `ShareBackend` and `ZFS` interfaces declared in this package (`ARCHITECTURE.md`, Drivers).
  - Typed `zfs.Options` for the `zfs.*` config section with upstream defaults: `datasetParentName`, `detachedSnapshotsDatasetParentName`, `datasetEnableQuotas`, `datasetEnableReservation`, `datasetProperties` (Handlebars values), `snapshotProperties`, `datasetPermissionsMode/User/Group/Acls`, `zvolBlocksize` (with the StorageClass overlay), `zvolCompression`, `zvolDedup`, `zvolEnableReservation`.
  - CreateVolume: name → volume id (request 03), idempotency via `democratic-csi:csi_volume_name` and capacity/parameter comparison (`AlreadyExists` on mismatch), filesystem vs volume resource type, quota/refquota/reservation/volsize rules, max zvol name length check (`getMaxZvolNameLength`), content source from snapshot or volume with `volume-source-for-volume-<id>` snapshots, `detachedVolumesFromSnapshots` / `detachedVolumesFromVolumes` (send/receive instead of clone), `provision_success` marking, filesystem mode/ownership, `ShareBackend.CreateShare` → `volume_context` stored in `csi_share_volume_context`, `accessible_topology` from the backend when it has one.
  - DeleteVolume: `_private.csi.volume.deleteStrategy` (`retain` returns success without touching storage), `DeleteShare`, deferred destroy of the origin snapshot when it is a `volume-source-for-*` snapshot, recursive destroy rules, not-found is success.
  - ControllerExpandVolume: quota/refquota/reservation or volsize, `ShareBackend.ExpandVolume`, `node_expansion_required` rules.
  - Snapshots: CreateSnapshot as zfs snapshot with `csi_snapshot_name` / `csi_snapshot_source_volume_id`, or detached (send/receive into `detachedSnapshotsDatasetParentName`) when the `detachedSnapshots` parameter is set; snapshot id formats exactly as upstream; DeleteSnapshot; ListSnapshots by id, by source volume, paginated.
  - ListVolumes / ListSnapshots pagination with stateless cursor tokens (ADR 0016): entries sorted by id, `next_token` an opaque, versioned encoding of the last returned id, so any controller replica can serve the next page; a malformed token → `codes.Aborted` `invalid starting_token: <token>` as upstream.
  - GetCapacity (`available` of the parent dataset), ControllerGetVolume (with `VOLUME_CONDITION` when advertised), ValidateVolumeCapabilities, Probe (zfs reachable).
  - Controller capability defaults per upstream constructor.
- **out-of-scope**:
  - Any concrete ShareBackend (requests 11–14, 16).
  - The TrueNAS API controller, which does not run zfs (request 17).
- **verification**:
  - Table tests on `zfstest` (request 05) with a fake `ShareBackend`, one per requirement, including: idempotent CreateVolume, `AlreadyExists` on size mismatch, clone from snapshot and from volume, detached clone, retain delete, delete with dependent snapshot, expand filesystem and zvol, detached snapshot, pagination across pages.
  - Argv-level tests on `command.Fake` for one happy path per RPC to pin the exact `zfs` commands against upstream.
  - csi-sanity Controller specs pass against `zfstest` + a fake backend that returns an `nfs` volume context.
  - `task check` passes.
- **constraints**:
  - ZFS property names and snapshot/volume id formats exactly as `docs/compatibility.md` §5; existing datasets created by upstream must be listed, expanded, snapshotted and deleted correctly (add fixtures of upstream-created property sets).
  - Operation locking is the request-02 interceptor; do not add a second lock unless upstream has one (zfs-generic concurrency, #504, is request 11).
- **extra**:
  - Upstream: `reference/democratic-csi/src/driver/controller-zfs/index.js` (whole file: constructor defaults, `getVolumeStatus`, `populateCsiVolumeFromData`, `getMaxZvolNameLength`, `setFilesystemMode`, `setFilesystemOwnership`, `CreateVolume` line 639, `DeleteVolume` 1342, `ControllerExpandVolume` 1525, `GetCapacity`, `ControllerGetVolume`, `ListVolumes` 1777, `ListSnapshots` 1918, `CreateSnapshot` 2173, `DeleteSnapshot` 2495, `ValidateVolumeCapabilities`).
  - Depends on: 03, 05.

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
