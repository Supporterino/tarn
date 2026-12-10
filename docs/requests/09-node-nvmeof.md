# Refined request

<!-- Tarn (Go port of democratic-csi), request 09: NVMe-oF on the node. Run: loomwright run --request docs/requests/09-node-nvmeof.md -->

## Original

Port `src/utils/nvmeof.js` as `internal/nvmeof`, create `/etc/nvme/hostid` and `/etc/nvme/hostnqn`
at start-up on Linux, and add the `nvmeof` attacher: connect by NQN and transport (tcp, rdma, fc),
native or dm multipath, namespace device resolution, disconnect when unused, rescan for expansion,
mount and block access types.

## Clarifications

- **scope**:
  - `internal/nvmeof`: `Version`, `List`, `ListSubsys`, `Discover`, `ConnectByNQNTransport`, `DisconnectByNQN`, `DisconnectByDevice`, `RescanNamespace`, device classification helpers, `ParseTransport` (upstream's transport URI format), `NativeMultipathEnabled`, the subsystem/controller/namespace lookups and `DevicePathByModelNumberSerialNumber`, honouring `NVMEOF_DEFAULT_TIMEOUT`.
  - Start-up host identity (from `bin/democratic-csi`): ensure `/etc/nvme`, write a new `uuid` to `hostid` and the output of `nvme gen-hostnqn` to `hostnqn` if missing; Linux only; a failure is fatal at start-up, as upstream (`process.exit(1)`), with a clear message.
  - `nvmeof` attacher: `nqn`, `nsid`, `transport`, `transports` from `volume_context`; multiple transports for multipath; format/fsck/mount; block publish; stats; expand.
- **out-of-scope**:
  - Target side (requests 13, 16).
  - SPDK on the node.
- **verification**:
  - Parser tests from recorded `nvme list -o json`, `nvme list-subsys -o json` (nvme-cli 2.x) outputs.
  - Attacher tests on fakes: single transport, two transports with native multipath and with dm multipath, disconnect skipped while another namespace of the subsystem is in use.
  - Host identity test using a temp root directory (the path is injectable).
  - Integration test (Linux, root, `nvmet` loopback over tcp).
  - `task check` passes.
- **constraints**:
  - Use the standard `uuid` package for `hostid`.
  - Transport string format identical to upstream's (it is stored in PVs).
- **extra**:
  - Upstream: `reference/democratic-csi/src/utils/nvmeof.js`; `bin/democratic-csi` start-up block (`/etc/nvme`); `src/driver/index.js` `case "nvmeof"` branches; README section `nvmeof` (multipath notes).
  - Depends on: 08 (shared block-device code paths).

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
