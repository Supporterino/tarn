# Refined request

<!-- Tarn (Go port of democratic-csi), request 16: freenas-* and truenas-* (ssh) drivers. Run: loomwright run --request docs/requests/16-truenas-ssh-drivers.md -->

## Original

Port `FreeNASSshDriver` (`src/driver/freenas/ssh.js`) and the share helper
(`src/driver/freenas/websocket/share.js`): ZFS operations over ssh with `zfs.cli` options and sudo
detection, shares (NFS, SMB, iSCSI target/extent/target-extent, NVMe-oF subsystem/namespace/port)
created through the TrueNAS API, the `freenas_*` share id properties, and service reloads on
expand, for the eight `freenas-{nfs,smb,iscsi,nvmeof}` / `truenas-{…}` names.

## Clarifications

- **scope**:
  - `internal/driver/truenas` ssh driver: `zfs.Controller` with an `sshexec` runner and `ShareBackend`s backed by the share helper; `Probe` (ssh reachable, API reachable, version check), `getWhoAmI`/`getSudoPath` behaviour, `setZetabyteCustomOptions` (TrueNAS-specific zfs paths), resource type per protocol.
  - Share helper (`share.js`): NFS share create/delete with `nfs.shareCommentTemplate` (Handlebars), `shareHost`, `shareAllowedHosts`, `shareAllowedNetworks`, `shareMaproot{User,Group}`, `shareMapall{User,Group}`; SMB share create/delete with `smb.namePrefix`/`nameSuffix`/`nameTemplate`, `shareAuxiliaryConfigurationTemplate` (Handlebars) and the other `smb.*` options; iSCSI target/extent/target-extent with `iscsi.*` options (`targetPortal`, `targetPortals`, `interface`, `targetGroups`, `namePrefix`, `nameSuffix`, `nameTemplate`, `extentCommentTemplate`, `extentInsecureTpc`, `extentXenCompat`, `extentDisablePhysicalBlocksize`, `extentBlocksize`, `extentRpm`, `extentAvailThreshold`); NVMe-oF subsystem/namespace/port-subsystem with `nvmeof.{namePrefix,nameSuffix,nameTemplate,transport,transports,ports,subsystemTemplate,namespaceTemplate}` (TrueNAS 25.10+); store and read the `democratic-csi:freenas_*` property ids; idempotency when a share already exists.
  - ExpandVolume: what upstream does per protocol (e.g. iSCSI service reload / extent resize) including the SCALE 23.10 iSCSI resize fix.
  - Mark the eight names implemented.
- **out-of-scope**:
  - The API-only drivers (request 17), which share this helper.
- **verification**:
  - Driver tests with `zfstest` behind a fake ssh runner and `truenastest` transcripts for each protocol's create/delete/expand.
  - Golden tests for generated share names, comments and target/extent names (upstream-generated vectors).
  - Every `examples/freenas-{nfs,smb,iscsi,nvmeof}.yaml` and `ci/configs/truenas/ssh/26/*.yaml` constructs a driver.
  - csi-sanity Controller specs for one protocol end to end on the fakes.
  - `task check` passes.
- **constraints**:
  - `docs/compatibility.md` §5 property names; `volume_context` per protocol identical to upstream.
- **extra**:
  - Upstream: `reference/democratic-csi/src/driver/freenas/ssh.js`, `src/driver/freenas/websocket/share.js` (whole file), the parts of `src/driver/controller-zfs/index.js` it overrides.
  - Depends on: 08, 09, 10, 15.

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
