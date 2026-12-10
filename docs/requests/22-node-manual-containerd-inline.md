# Refined request

<!-- Tarn (Go port of democratic-csi), request 22: node-manual and containerd-oci-ephemeral-inline. Run: loomwright run --request docs/requests/22-node-manual-containerd-inline.md -->

## Original

Port two node-centric drivers: `node-manual` (statically provisioned PVs for every attach driver,
with controller RPCs returning UNIMPLEMENTED) and `containerd-oci-ephemeral-inline` (CSI inline
volumes whose content is an OCI image pulled and mounted with containerd's `ctr`).

## Clarifications

- **scope**:
  - `internal/driver/nodemanual`: `assertCapabilities` per `node_attach_driver` as upstream, the Node service with every attacher available so far (nfs, smb, lustre, iscsi, nvmeof, objectivefs, oneclient, hostpath, zfs-local), controller RPCs returning `codes.Unimplemented` with upstream's messages.
  - `internal/clients/ctr`: `info`, `version`, `image pull` (with registry auth from secrets), `image mount`/`unmount`, `image inspect`, `snapshot list/delete`, namespace and address from `containerd.*` config.
  - `internal/driver/ephemeral` containerd driver: Probe (ctr reachable), NodePublishVolume (pull if needed per `pullPolicy`, mount read-only or read-write as upstream), NodeUnpublishVolume (unmount, clean snapshot), GetCapacity, ValidateVolumeCapabilities, `assertCapabilities` (mount only).
  - Mark `node-manual` and `containerd-oci-ephemeral-inline` implemented.
- **out-of-scope**:
  - The Windows variant of the containerd driver (request 23 decides whether it is in scope).
- **verification**:
  - node-manual: the five `examples/node-manual-*-pv.yaml.txt` volume contexts stage and publish on fakes.
  - ctr argv tests on `command.Fake`, registry credentials absent from argv and logs; driver publish/unpublish idempotency tests.
  - `examples/node-manual.yaml`, `examples/containerd-oci-ephemeral-inline.yaml` construct drivers.
  - `task check` passes.
- **constraints**:
  - Volume attribute names for inline volumes identical to upstream (users put them in Pod specs).
- **extra**:
  - Upstream: `reference/democratic-csi/src/driver/node-manual/index.js`, `src/driver/ephemeral-inline-containerd-oci/index.js`, `src/utils/ctr.js`, `examples/containerd-oci-ephemeral-inline-pod.yaml.txt`, `docker/ctr-installer.sh`.
  - Depends on: 09, 21.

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
