# Refined request

<!-- Tarn (Go port of democratic-csi), request 20: Synology drivers. Run: loomwright run --request docs/requests/20-synology.md -->

## Original

Port `ControllerSynologyDriver` and its DSM HTTP client: iSCSI LUNs and targets on Synology DSM 6
and 7 through the `SYNO.API.Auth` and `SYNO.Core.ISCSI.*` web APIs, with LUN/target/snapshot
templates, expansion and snapshots. Keep `synology-nfs` and `synology-smb` returning
`UNIMPLEMENTED` exactly where upstream does.

## Clarifications

- **scope**:
  - `internal/clients/synology`: session login/logout with `SYNO.API.Auth` (version 6, session name, `sid` handling, re-login on expiry), request signing as upstream, TLS with `allowInsecure`, error code mapping; `GetLuns`, `GetLunUUIDByName`, `GetLunIDByName`, `GetLunByID`, `GetLunByName`, `CreateLun`, `MapLun`, `DeleteLun`, `ExpandISCSILun`, snapshot list/get/create/delete, `GetVolumeInfo`, target get/list/create/delete.
  - `internal/driver/synology`: `buildIscsiName`, `getLocation` (`synology.volume`), LUN/target/snapshot templates merged from config `iscsi.lunTemplate`, `iscsi.targetTemplate`, `iscsi.lunSnapshotTemplate`, StorageClass parameters and secrets (YAML strings parsed as upstream `parseParameterYamlData`), dev-attribs conversion, CreateVolume (empty and from snapshot/volume as upstream supports), DeleteVolume, expand, GetCapacity, snapshots, ValidateVolumeCapabilities; `volume_context` `node_attach_driver: iscsi` with portal/iqn/lun.
  - `synology-nfs`, `synology-smb`: the RPCs upstream leaves unimplemented return `codes.Unimplemented` `operation not supported by driver`.
  - Mark the three names implemented.
- **out-of-scope**:
  - Implementing NFS/SMB on Synology (upstream has not).
- **verification**:
  - Client tests with `httptest` replaying recorded DSM 6 and DSM 7 responses (`testdata/`), including session expiry and error codes.
  - Driver tests per RPC; `ci/configs/synlogy/dsm{6,7}/iscsi.yaml` and `examples/synology-iscsi.yaml` construct drivers (note the upstream directory name is spelled `synlogy`).
  - `task check` passes.
- **constraints**:
  - LUN and target names byte-identical to upstream (`buildIscsiName`); credentials never logged.
- **extra**:
  - Upstream: `reference/democratic-csi/src/driver/controller-synology/index.js`, `src/driver/controller-synology/http/index.js`.
  - Depends on: 07, 08.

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
