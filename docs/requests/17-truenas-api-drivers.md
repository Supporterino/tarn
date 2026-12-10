# Refined request

<!-- Tarn (Go port of democratic-csi), request 17: freenas-api-* and truenas-api-* drivers. Run: loomwright run --request docs/requests/17-truenas-api-drivers.md -->

## Original

Port `FreeNASApiDriver` (`src/driver/freenas/api.js`): the full Controller service implemented with
TrueNAS middleware calls only (no ssh), for the eight `freenas-api-{nfs,smb,iscsi,nvmeof}` /
`truenas-api-{…}` names, reusing the share helper from request 16 and the pure helpers of
`internal/driver/zfs`.

## Clarifications

- **scope**:
  - `internal/driver/truenas` API controller: CreateVolume (empty, from snapshot via `CloneCreate`, from volume, detached variants via `ReplicationRunOnetime` + job waiting), DeleteVolume (with `retain`), ControllerExpandVolume, GetCapacity, ControllerGetVolume, ListVolumes, ListSnapshots, CreateSnapshot (including detached), DeleteSnapshot, ValidateVolumeCapabilities, Probe; `getMinimumVolumeSize`, `getMaxZvolNameLength`; permissions via `FilesystemSetperm`/`FilesystemChown`.
  - Same ZFS user properties and id formats as the ssh drivers, so a volume created by one is manageable by the other (upstream property constants are duplicated in `api.js`; the port shares one set).
  - ListVolumes / ListSnapshots use the stateless cursor tokens from request 10 (ADR 0016), not upstream's in-memory result cache.
  - Mark the eight names implemented.
- **out-of-scope**:
  - Anything that needs ssh.
- **verification**:
  - Controller tests per RPC against `truenastest` transcripts, including job waiting and replication-based detached clones.
  - csi-sanity Controller specs against `truenastest` for nfs and iscsi.
  - Every `examples/freenas-api-*.yaml` and `ci/configs/truenas/api/26/*.yaml` constructs a driver.
  - `task check` passes.
- **constraints**:
  - Behaviour per RPC identical to upstream `api.js`, which differs from the ssh driver in places; the spec lists every difference it keeps.
- **extra**:
  - Upstream: `reference/democratic-csi/src/driver/freenas/api.js` (whole file, 2839 lines: `CreateVolume` line 595, `DeleteVolume` 1360, `ControllerExpandVolume` 1533, `ListVolumes` 1778, `ListSnapshots` 1916, `CreateSnapshot` 2321, `DeleteSnapshot` 2702).
  - If this change grows too large, split ListVolumes/ListSnapshots/snapshots into a follow-up request rather than cutting tests.
  - Depends on: 16.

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
