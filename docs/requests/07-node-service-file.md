# Refined request

<!-- Tarn (Go port of democratic-csi), request 07: Node service for file attach drivers. Run: loomwright run --request docs/requests/07-node-service-file.md -->

## Original

Port the Node service from `src/driver/index.js` (`NodeStageVolume` … `NodeExpandVolume`) as
`internal/node.Service` with a pluggable attacher per `node_attach_driver`, and implement the file
attachers `nfs`, `smb`, `lustre` and `hostpath` on Linux, including publish (bind) of staged
volumes, read-only publish, `VOLUME_MOUNT_GROUP`, stats and the "bypass" paths.

## Clarifications

- **scope**:
  - `node.Service` implementing `csi.NodeServer` on top of `base.Base`: argument validation with upstream's codes, idempotency (already staged/published → success), dispatch on `volume_context.node_attach_driver`, derived volume context fallback (request 03) when `volume_context` is empty.
  - Attacher interface (stage, unstage, publish, unpublish, stats, expand) and the four file attachers: NFS (`server`, `share`, mount flags, `nfs`/`nfs4`), SMB/CIFS (`server`, `share`, credentials from `node_stage_secrets`, never logged), Lustre, hostpath (`path`, bind).
  - NodePublish as bind mount from the staging path, `readonly`, `VOLUME_MOUNT_GROUP` / `volume_mount_group` handling gated by `--csi-version` ≥ 1.5.0, mount flags precedence (capability, StorageClass, `node.mount.mount_flags`).
  - NodeUnpublish and NodeUnstage: unmount, remove the target directory, tolerate already-gone paths.
  - NodeGetVolumeStats for mount and block paths (bytes, inodes, `VOLUME_CONDITION` when advertised).
  - NodeExpandVolume for filesystems on these attachers (no-op where upstream returns early).
  - Node capability defaults per upstream (`STAGE_UNSTAGE_VOLUME`, `GET_VOLUME_STATS`, `EXPAND_VOLUME`, `SINGLE_NODE_MULTI_WRITER` gated).
- **out-of-scope**:
  - iSCSI, NVMe-oF, zfs-local, objectivefs, oneclient attachers (requests 08, 09, 14, 21).
  - Windows (request 23).
- **verification**:
  - Service tests with fake mounter/filesystem implementations: every RPC × attacher × access type (mount/block where applicable), idempotent repeats, missing arguments → `InvalidArgument`, unknown `node_attach_driver` → upstream's error.
  - Secrets from `node_stage_secrets` never appear in logs or `command.Fake` recorded argv where upstream passes them via options file or env (match upstream's mechanism).
  - csi-sanity Node specs run with a fake mounter (no root).
  - Integration test (Linux, root): hostpath stage/publish/unpublish/unstage end to end.
  - `task check` passes.
- **constraints**:
  - Mount commands and options identical to upstream for each attacher; list them as requirements with the upstream line references.
  - `volume_context` keys exactly as `docs/compatibility.md` §6.
- **extra**:
  - Upstream: `reference/democratic-csi/src/driver/index.js` `NodeStageVolume` (line ~734), `NodeUnstageVolume` (~2516), `NodePublishVolume` (~3047), `NodeUnpublishVolume` (~3367), `NodeGetVolumeStats` (~3535), `NodeExpandVolume` (~3742): the `nfs`, `smb`, `lustre`, `hostpath` branches and the shared code around them.
  - Depends on: 03, 06.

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
