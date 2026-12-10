# Refined request

<!-- Tarn (Go port of democratic-csi), request 12: zfs-generic-iscsi with targetCli and pcs. Run: loomwright run --request docs/requests/12-zfs-generic-iscsi.md -->

## Original

Port the iSCSI half of `ControllerZfsGenericDriver`: zvol-backed volumes exported through LIO with
the `targetCli` share strategy (block backstore attributes, TPG attributes and auth) or through a
Pacemaker cluster with the `pcs` strategy (upstream PR #464), with `iscsi.nameTemplate`, the
`democratic-csi:iscsi_assets_name` property, and expansion that rescans the target.

## Clarifications

- **scope**:
  - `ShareBackend` for iscsi in `internal/driver/zfsgeneric`: asset name from `iscsi.nameTemplate` (Handlebars) or the volume id, `iscsi.shareStrategyTargetCli.{basename, tpg.attributes, tpg.auth, block.attributes, sudoEnabled}` → the `targetcli` script upstream generates, passed on stdin; `iscsi.shareStrategyPcs.{basename, pcs_group, auth.*, sudoEnabled}` → the `pcs resource create …` commands as argv.
  - `volume_context`: `node_attach_driver: iscsi`, `portal`, `portals`, `interface`, `iqn`, `lun`.
  - DeleteShare: remove LUN, target, backstore (targetCli) / pcs resources, idempotent when gone.
  - ExpandVolume: refresh the backstore size so initiators see the new size.
  - Every `targetcli` and `pcs` invocation runs under `oplock.Locker.Lock` keys `zfs-generic:<host>:targetcli` / `zfs-generic:<host>:pcs` (upstream's `targetCliMutex`, `pcsMutex`), so two controller replicas never rewrite the LIO or Pacemaker config at once (ADR 0016).
  - Mark `zfs-generic-iscsi` implemented.
- **out-of-scope**:
  - SCST or other targets upstream does not support.
- **verification**:
  - Golden tests: the exact `targetcli` script and `pcs` argv for create/delete, generated from upstream with `hack/golden/gen.js` vectors (extend the generator with a small harness around the upstream string-building code).
  - Driver tests on `command.Fake`; CHAP passwords absent from logs and from recorded error messages.
  - `ci/configs/zfs-generic/iscsi-targetcli.yaml` and `iscsi-pcs.yaml` construct drivers.
  - `task check` passes.
- **constraints**:
  - No shell: the targetcli script goes to `targetcli` on stdin; pcs gets argv.
  - IQN and asset names byte-identical to upstream.
- **extra**:
  - Upstream: `reference/democratic-csi/src/driver/controller-zfs-generic/index.js` lines ~187–390 (`createShare` iscsi), the iscsi part of `deleteShare`, `expandVolume`, `pcsCommand` (~967), `targetCliCommand` (~1027); `examples/zfs-generic-iscsi.yaml`; CHANGELOG 1.9.5 (pcs, #464).
  - Depends on: 08, 11.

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
