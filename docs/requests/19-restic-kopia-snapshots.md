# Refined request

<!-- Tarn (Go port of democratic-csi), request 19: restic and kopia snapshots for the client drivers. Run: loomwright run --request docs/requests/19-restic-kopia-snapshots.md -->

## Original

Port `src/utils/restic.js` and `src/utils/kopia.js` and the `restic` and `kopia` branches of the
client-common driver: snapshots of directory volumes stored in a restic or kopia repository,
restore on CreateVolume from snapshot, delete, and the tag/description schemes upstream uses to
find snapshots again.

## Clarifications

- **scope**:
  - `internal/clients/restic`: `init`, `unlock`, `backup`, `tag`, `snapshots`, `snapshot_exists`, `forget`, `stats`, `restore`, JSON output parsing, env from the driver's `snapshots.restic.*` config (repository, password, backend credentials), `RESTIC_DEFAULT_TIMEOUT`.
  - `internal/clients/kopia`: `repository connect/status`, `snapshot list/get/create/delete/restore`, config from `snapshots.kopia.*`, `KOPIA_DEFAULT_TIMEOUT`.
  - Driver branches: CreateSnapshot / DeleteSnapshot / CreateVolume-from-snapshot for `restic` and `kopia`, with upstream's `--group-by host,paths,tags`, tag scheme `source=democratic-csi,csi_volume_id=<id>` followed by `csi_instance_id=<instance_id>` **without** a separating comma (an upstream quirk existing repositories depend on; keep it and add a test that names it), snapshot ids in the `URLSearchParams` form.
  - Secrets (repository passwords, backend keys) only through env, never argv or logs.
- **out-of-scope**:
  - rclone-backed repositories beyond passing through upstream's env/config.
- **verification**:
  - Argv/env tests on `command.Fake` for each operation; parser tests on recorded `restic … --json` and `kopia … --json` outputs (versions noted).
  - Driver tests: snapshot, restore into a new volume, delete, lookup of a snapshot created with upstream's tag format.
  - `task check` passes.
- **constraints**:
  - Tag and id formats byte-identical to upstream (golden vectors).
- **extra**:
  - Upstream: `reference/democratic-csi/src/utils/restic.js`, `src/utils/kopia.js`, `src/driver/controller-client-common/index.js` lines ~457–550 (`getResticClient`, `getKopiaClient`), ~630–760 (CreateVolume restore), ~1059–1300 (CreateSnapshot), ~1335–1395 (DeleteSnapshot); CHANGELOG 1.9.0.
  - Depends on: 18.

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
