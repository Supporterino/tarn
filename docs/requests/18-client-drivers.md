# Refined request

<!-- Tarn (Go port of democratic-csi), request 18: nfs-client, smb-client, lustre-client and local-hostpath. Run: loomwright run --request docs/requests/18-client-drivers.md -->

## Original

Port `ControllerClientCommonDriver` and its four subclasses: drivers that provision volumes as
directories on an already-mounted share (or a local path), clone by copying, snapshot with the
`filecopy` strategy, and hand the node an `nfs`, `smb`, `lustre` or `hostpath` volume context.
`local-hostpath` adds node topology.

## Clarifications

- **scope**:
  - `internal/driver/clientcommon`: one implementation parameterised by config key (`nfs`, `smb`, `lustre`, `local-hostpath`) with `shareHost`, `shareBasePath`, `controllerBasePath`, `dirPermissionsMode/User/Group` and the volume/snapshot extra-path layout (`getShareVolumePath`, `getControllerSnapshotPath`, …) exactly as upstream.
  - CreateVolume (directory, clone from volume or `filecopy` snapshot by recursive copy), DeleteVolume (with `_private.csi.volume.deleteStrategy: retain`), ControllerExpandVolume (no-op as upstream), GetCapacity (available space at the controller path), ListVolumes/ListSnapshots (UNIMPLEMENTED or as upstream), ValidateVolumeCapabilities, access modes including `csi.access_modes`.
  - Snapshots with the `filecopy` driver: name validation and cleansing (`[^a-z0-9_\-:.+]`), snapshot ids `<source_volume_id>-<name>` and the `URLSearchParams` form (`snapshot_driver=…&snapshot_id=…`) parsed on use; `snapshots.default_driver` and the `driver` StorageClass parameter.
  - `local-hostpath`: `getAccessibleTopology` and `NodeGetInfo` topology as upstream.
  - Recursive copy and directory usage implemented in Go (no `cp -a` dependency) unless upstream semantics require the tool; decide in design and justify.
  - Mark the four names implemented.
- **out-of-scope**:
  - The `restic` and `kopia` snapshot drivers (request 19).
- **verification**:
  - Driver tests on `t.TempDir()` as the controller path (works without root on macOS): create, clone, filecopy snapshot, restore from snapshot, delete, retain.
  - csi-sanity Controller + Node specs for `local-hostpath` with a fake mounter.
  - Every `examples/{nfs,smb,lustre}-client.yaml`, `examples/local-hostpath.yaml` and `ci/configs/{client,local-hostpath}/*.yaml` constructs a driver.
  - `task check` passes.
- **constraints**:
  - Directory layout and snapshot id formats identical to upstream, so volumes created by upstream are found and deleted.
- **extra**:
  - Upstream: `reference/democratic-csi/src/driver/controller-client-common/index.js` (whole file except the restic/kopia branches), `src/driver/controller-{nfs,smb,lustre}-client/index.js`, `src/driver/controller-local-hostpath/index.js`.
  - Depends on: 07.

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
