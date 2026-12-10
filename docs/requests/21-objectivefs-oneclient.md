# Refined request

<!-- Tarn (Go port of democratic-csi), request 21: objectivefs driver and the objectivefs/oneclient attachers. Run: loomwright run --request docs/requests/21-objectivefs-oneclient.md -->

## Original

Port the `objectivefs` driver (filesystems created and destroyed in an ObjectiveFS object store,
mounted on nodes with the ObjectiveFS client) and the two FUSE-style attachers `objectivefs` and
`oneclient` (Onedata) in the Node service.

## Clarifications

- **scope**:
  - `internal/clients/objectivefs`: `mount`, `create`, `destroy`, `list` with `parseListOutput`, `snapshot`, object-store helpers, env from `objectivefs.env` (`OBJECTSTORE`, keys, passphrase) passed only via env.
  - `internal/driver/objectivefs`: `objectivefs.pool`, volume status and listing from `list`, CreateVolume, DeleteVolume (with retain), ControllerExpandVolume (UNIMPLEMENTED as upstream), GetCapacity, ListVolumes, snapshots as upstream, ValidateVolumeCapabilities, Probe.
  - `internal/clients/oneclient` and the `oneclient` attacher: `token`, `space_names`, `space_ids`, server from `volume_context`; token only via env or file, never argv.
  - `objectivefs` attacher: mount with the filesystem's env and the volume context keys upstream uses; unstage; stats.
  - Mark `objectivefs` implemented.
- **out-of-scope**:
  - Bundling the ObjectiveFS binary (request 25).
- **verification**:
  - Argv/env tests on `command.Fake`; parser tests on recorded `mount.objectivefs list` output; attacher tests with fake mounter.
  - `examples/objectivefs.yaml`, `ci/configs/objectivefs/objectivefs.yaml` construct a driver.
  - `task check` passes.
- **constraints**:
  - Secrets only via env; `volume_context` keys identical to upstream.
- **extra**:
  - Upstream: `reference/democratic-csi/src/driver/controller-objectivefs/index.js`, `src/utils/objectivefs.js`, `src/utils/oneclient.js`, `src/driver/index.js` `case "objectivefs"` and `case "oneclient"` branches, `docker/oneclient` wrapper.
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
