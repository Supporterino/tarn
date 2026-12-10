# Refined request

<!-- Tarn (Go port of democratic-csi), request 24: liveness-probe and k8s-csi-cleaner commands. Run: loomwright run --request docs/requests/24-tools.md -->

## Original

Port the two auxiliary binaries as subcommands of the single `tarn` binary: `tarn liveness-probe`
(upstream `bin/liveness-probe`: calls `Probe` on the driver socket and exits 0/1) and
`tarn k8s-csi-cleaner` (upstream `bin/k8s-csi-cleaner`: lists volumes through the CSI controller and
deletes those without a matching PersistentVolume). Invoked through the compatibility names
`liveness-probe` and `k8s-csi-cleaner` (argv[0]), the binary runs the matching subcommand.

## Clarifications

- **scope**:
  - `tarn liveness-probe`: flags `--csi-version`, `--csi-address` and env prefix `DEMOCRATIC_CSI_LIVENESS_PROBE` (alias `TARN_LIVENESS_PROBE`), as upstream; dial unix or tcp, call `Probe` with a timeout, exit codes as upstream.
  - `tarn k8s-csi-cleaner`: env `AUTO_DELETE`, `DRY_RUN`, `CSI_ENDPOINT` (default `unix:///csi-data/csi.sock`) as upstream, plus flags `--yes` and `--dry-run`; list volumes via `ListVolumes` (paginated), list PVs via `internal/kube`, compare by driver name and volume handle, prompt per volume on a TTY unless auto-delete, call `DeleteVolume`.
  - argv[0] dispatch for `liveness-probe` and `k8s-csi-cleaner`; the image (request 25) installs both names as symlinks to `tarn`.
- **out-of-scope**:
  - Any new cleanup heuristics.
- **verification**:
  - liveness-probe tests against an in-process server (request 02 harness) returning ready, not ready and unreachable.
  - cleaner tests with a fake CSI server and `client-go` fake: dry run prints, auto delete deletes only orphans, interactive mode reads answers from an injected reader.
  - `task check` passes.
- **constraints**:
  - Same env var names and defaults as upstream.
- **extra**:
  - Upstream: `reference/democratic-csi/bin/liveness-probe`, `bin/k8s-csi-cleaner`.
  - Depends on: 03.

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
