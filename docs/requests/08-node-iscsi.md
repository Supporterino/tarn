# Refined request

<!-- Tarn (Go port of democratic-csi), request 08: iSCSI on the node. Run: loomwright run --request docs/requests/08-node-iscsi.md -->

## Original

Port `src/utils/iscsi.js` as `internal/iscsi` and add the `iscsi` attacher to the Node service:
discovery, node DB entries, CHAP, login (single portal and multi-portal multipath), device
resolution by portal/IQN/LUN, logout with the "last user" rule, session rescan for expansion, and
both access types (mount with format-if-needed, and raw block publish).

## Clarifications

- **scope**:
  - `internal/iscsi`: `ListInterfaces`, `ShowInterface`, `CreateNodeDBEntry` (with CHAP and `node.session.*` attributes), `DeleteNodeDBEntry`, `GetSession(s)`, `GetSessionsDetails`, `DiscoverTargets`, `Login`, `Logout`, `RescanSession`, `ParsePortal`, `DevicePathByPortalIQNLUN`, honouring `ISCSI_DEFAULT_TIMEOUT` and upstream's retry/wait loops for device appearance.
  - `iscsi` attacher: `portal`, `portals`, `interface`, `iqn`, `lun` from `volume_context`; CHAP from `node_stage_secrets` (`node-db.node.session.auth.*` style keys as upstream); multipath (dm) device selection; format on first use with `node.format`; fsck per `node.mount.checkFilesystem`; mount; unstage logout only when no other volume uses the session.
  - Raw block: publish the device (bind of the block device file) for `access_type=block`; stats for block; expand: rescan + partition/filesystem expansion.
  - Hostname lookup behaviour for portals (upstream fix #393).
- **out-of-scope**:
  - The target side (requests 12, 16, 20).
  - Windows iSCSI (request 23).
- **verification**:
  - `internal/iscsi` parser tests from recorded `iscsiadm -m session -P 3`, `-m node`, `-m discovery` outputs, argv tests on `command.Fake`.
  - Attacher tests: single portal, multipath with two portals, CHAP, re-stage idempotency, logout skipped while another LUN of the same target is staged, block publish, expand.
  - Integration test (Linux, root, `targetcli` loopback): stage, write, unstage.
  - `task check` passes.
- **constraints**:
  - CHAP secrets never in logs or error messages (`iscsiadm` errors echo arguments: scrub them).
  - Same `iscsiadm` invocations as upstream; the Docker image's `iscsiadm` wrapper means the binary name must stay `iscsiadm`.
- **extra**:
  - Upstream: `reference/democratic-csi/src/utils/iscsi.js`; `src/driver/index.js` `case "iscsi"` branches in all Node RPCs and the `block` access-type branches; `docker/iscsiadm` wrapper.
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
