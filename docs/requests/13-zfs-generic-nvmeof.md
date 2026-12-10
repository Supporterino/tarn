# Refined request

<!-- Tarn (Go port of democratic-csi), request 13: zfs-generic-nvmeof with nvmetCli and spdkCli. Run: loomwright run --request docs/requests/13-zfs-generic-nvmeof.md -->

## Original

Port the NVMe-oF half of `ControllerZfsGenericDriver`: zvols exported through the Linux `nvmet`
target via `nvmetcli` or through SPDK via `spdkcli`, with `nvmeof.nameTemplate`, ports,
`democratic-csi:nvmeof_assets_name`, and the `volume_context` the `nvmeof` attacher consumes.

## Clarifications

- **scope**:
  - `ShareBackend` for nvmeof: `nvmeof.shareStrategy` `nvmetCli` (`shareStrategyNvmetCli.{basename, ports, subsystem.attributes, sudoEnabled}`) and `spdkCli` (`shareStrategySpdkCli.{basename, spdkcliPath, configPath, bdev.type, bdev.attributes, subsystem.attributes, listeners, sudoEnabled}`), plus `nvmeof.ports` and `nvmeof.transports`, as upstream reads them.
  - Subsystem NQN and asset naming from `nameTemplate` or the volume id; `volume_context`: `node_attach_driver: nvmeof`, `nqn`, `nsid`, `transport`, `transports`.
  - Delete and expand (namespace resize / revalidate).
  - Every `nvmetcli` and `spdkcli` invocation runs under `oplock.Locker.Lock` keys `zfs-generic:<host>:nvmetcli` / `zfs-generic:<host>:spdkcli` (upstream's `nvmetCliMutex`, `spdkCliMutex`; ADR 0016).
  - Mark `zfs-generic-nvmeof` implemented.
- **out-of-scope**:
  - NVMe-oF authentication (DH-HMAC-CHAP) unless upstream implements it.
- **verification**:
  - Golden tests for the generated `nvmetcli` / `spdkcli` input (upstream-generated vectors).
  - Driver tests on `command.Fake`; `ci/configs/zfs-generic/nvmeof.yaml` constructs a driver.
  - `task check` passes.
- **constraints**:
  - Transport strings and NQNs byte-identical to upstream (they are stored in PVs).
- **extra**:
  - Upstream: `reference/democratic-csi/src/driver/controller-zfs-generic/index.js` lines ~391–620 (`createShare` nvmeof), the nvmeof part of `deleteShare`, `nvmetCliCommand` (~1090), `spdkCliCommand` (~1181); `examples/zfs-generic-nvmeof.yaml`.
  - Depends on: 09, 11.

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
