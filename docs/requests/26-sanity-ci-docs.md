# Refined request

<!-- Tarn (Go port of democratic-csi), request 26: integration CI, user docs and parity sign-off. Run: loomwright run --request docs/requests/26-sanity-ci-docs.md -->

## Original

Close the port: wire the integration tests and csi-sanity runs against real systems into a
separate CI workflow modelled on upstream's `ci/`, write the user documentation and a migration
guide from the Node.js images, and verify the compatibility contract end to end.

## Clarifications

- **scope**:
  - `.github/workflows/integration.yml`: self-hosted or VM runners, matrix over the `ci/configs` driver configs (ported to `test/ci/configs/` with secrets from repository secrets), running csi-sanity against real backends and the `integration`-tagged node tests as root.
  - A cross-version test: volumes created by the upstream image are staged, expanded, snapshotted and deleted by the port, and the reverse (zfs-generic-nfs and zfs-generic-iscsi at minimum).
  - User docs in `docs/user/` (Tarn voice and naming per `brand/BRAND.md`): installation with the upstream Helm chart and the Tarn image, driver configuration reference generated from the typed option structs, node preparation (from upstream README), troubleshooting.
  - `docs/migration.md`: switching an existing democratic-csi release to the Tarn image (only `image.repository`/`tag` change; Tarn tags have no `v`, e.g. `0.9.0`), rollback to the upstream image, the intentional differences.
  - `docs/user/high-availability.md`: running the controller with `controller.replicaCount` > 1 on the upstream chart, the lock backend settings, and what a replica crash means for in-flight operations.
  - Release `1.0.0` by running the `release` workflow by hand with version `1.0.0` (`docs/releasing.md`), with a `Changed` change file announcing parity with democratic-csi 1.9.5.
  - Close-out: every row in `docs/roadmap.md` and `docs/driver-matrix.md` is `done`, `reference/` removal is proposed as a separate commit, ADR statuses reviewed.
- **out-of-scope**:
  - New features beyond parity.
- **verification**:
  - The integration workflow passes for at least local-hostpath, zfs-local, zfs-generic (nfs, iscsi, nvmeof) and one TrueNAS API config.
  - Multi-replica test (ADR 0016): two controller replicas with leader-elected sidecars and `tarn.controller.locking.backend: kubernetes`; concurrent DeleteVolume and CreateSnapshot on one volume sent to different replicas → exactly one proceeds, the other gets `ABORTED`; killing a replica mid-operation frees its locks after the lease duration.
  - Cross-version test passes.
  - Docs build or lint cleanly (markdown link check).
  - `task check` passes.
- **constraints**:
  - Secrets only in CI secrets, never in the repository.
- **extra**:
  - Upstream: `reference/democratic-csi/ci/` (scripts and configs), `.github/workflows/main.yml.txt`, `README.md`, `docs/`.
  - Depends on: 25.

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
