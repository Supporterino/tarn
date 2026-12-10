# Refined request

<!-- Tarn (Go port of democratic-csi), request 11: zfs-generic-nfs and zfs-generic-smb. Run: loomwright run --request docs/requests/11-zfs-generic-nfs-smb.md -->

## Original

Port the NFS and SMB halves of `ControllerZfsGenericDriver`: ssh-backed ZFS on a generic Linux/ZoL
server with the `setDatasetProperties` share strategy (`sharenfs`/`sharesmb` and friends), smb share
name generation, and the improved concurrency logic from upstream #504. Wire the drivers into
`driver.New` with the Node service attachers `nfs` and `smb`.

## Clarifications

- **scope**:
  - `internal/driver/zfsgeneric`: driver struct composing `base.Base`, `zfs.Controller` with an `sshexec`-backed `clients/zfs` and a `ShareBackend` per protocol, and `node.Service`.
  - NFS: `nfs.shareStrategy: setDatasetProperties` with `nfs.shareStrategySetDatasetProperties.properties` (Handlebars values), `nfs.shareHost`, resulting `volume_context` (`node_attach_driver: nfs`, `server`, `share`).
  - SMB: `smb.shareStrategy: setDatasetProperties`, `generateSmbShareName`, `smb.shareHost`, `volume_context` (`node_attach_driver: smb`, `server`, `share`).
  - Delete and expand hooks for both (unset properties, no-op expand).
  - Concurrency from upstream #504: share mutations that rewrite server-wide config are serialised with `oplock.Locker.Lock` on key `zfs-generic:<sshConnection.host>:<tool>` (not an in-process mutex), so the rule also holds across controller replicas with the `kubernetes` lock backend (ADR 0016).
  - Mark `zfs-generic-nfs` and `zfs-generic-smb` as implemented in `driver.New`.
- **out-of-scope**:
  - iSCSI and NVMe-oF (requests 12, 13).
- **verification**:
  - Driver tests on `command.Fake` over a fake ssh runner pinning the exact `zfs set/inherit` commands for create, delete and expand.
  - Every `zfs-generic-nfs.yaml` / `zfs-generic-smb.yaml` from `reference/democratic-csi/examples` and `ci/configs/zfs-generic/` constructs a driver.
  - csi-sanity Controller + Identity specs against `zfstest`.
  - `task check` passes.
- **constraints**:
  - Share names, property values and `volume_context` byte-identical to upstream (add golden vectors for `generateSmbShareName` to `hack/golden/gen.js`).
- **extra**:
  - Upstream: `reference/democratic-csi/src/driver/controller-zfs-generic/index.js` (`constructor`, `getExecClient`, `getZetabyte`, `getDriverZfsResourceType`, `generateSmbShareName`, `createShare` and `deleteShare` nfs/smb branches, `expandVolume`), `examples/zfs-generic-nfs.yaml`, `examples/zfs-generic-smb.yaml`, README section ZoL.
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
