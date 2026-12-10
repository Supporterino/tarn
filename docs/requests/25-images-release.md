# Refined request

<!-- Tarn (Go port of democratic-csi), request 25: container images and release pipeline. Run: loomwright run --request docs/requests/25-images-release.md -->

## Original

Build the container images and the publishing half of the release pipeline (ADR 0017, `docs/releasing.md`) so `ghcr.io/supporterino/tarn` is a drop-in for upstream's `democraticcsi/democratic-csi` images:
a multi-arch Linux image with the same layout, host wrappers and bundled tools as upstream's
`Dockerfile`, the Windows HostProcess image, goreleaser for binaries, and GitHub Actions workflows
that build, scan and publish on tags.

## Clarifications

- **scope**:
  - `build/Dockerfile`: `golang:1.27` builder (`CGO_ENABLED=0`, ldflags version), `debian:13-slim` runtime with the packages upstream installs (nfs, cifs, iscsi helpers, nvme-cli, e2fsprogs, xfsprogs, btrfs-progs, lsscsi, sg3-utils, multipath tools, …: derive the exact list from upstream's Dockerfile), the wrappers from `reference/democratic-csi/docker/` copied to `build/docker/` and installed at the same paths, the bundled tools (restic, kopia, rclone, ctr, yq, objectivefs) via the same installer scripts with versions at least upstream's, user/paths/`WORKDIR /home/csi/app`, the binary at `/home/csi/app/bin/tarn` with symlinks `bin/democratic-csi`, `bin/liveness-probe` and `bin/k8s-csi-cleaner`, `ENTRYPOINT ["bin/democratic-csi"]` kept for compatibility, OCI labels (`org.opencontainers.image.title=tarn`, `source=https://github.com/Supporterino/tarn`, `licenses=MIT`, version, revision).
  - `linux/amd64` and `linux/arm64` with buildx; `build/Dockerfile.windows` for the HostProcess image as upstream's `Dockerfile.Windows`.
  - `.goreleaser.yaml` (goreleaser v2) for `tarn` binaries and checksums, building from tags without a `v` prefix (`0.3.0`) and stamping the version through the `internal/version` ldflags.
  - A `build` job in the existing `.github/workflows/release.yml`, `needs: tag`, running only when `hack/release/tag.sh` produced a version: goreleaser, multi-arch images pushed to `ghcr.io/supporterino/tarn` with tags `<x.y.z>`, `<x.y>`, `<x>` and `latest` (pre-releases like `0.4.0-rc.1` get only their exact tag), SBOM, vulnerability scan, keyless cosign signatures; binaries attached to the GitHub release that `tag.sh` created. Do not change how versions are chosen or tagged.
  - A `next` image built from every push to `main` (tag `next` only, never a release).
  - A container smoke test: run the image with `--version` and with a `local-hostpath` config and probe it with `bin/liveness-probe`.
  - Add the `docker` ecosystem for `/build` to `.github/dependabot.yml`.
- **out-of-scope**:
  - The Helm chart (stays upstream's `democratic-csi/charts`).
- **verification**:
  - `docker buildx build --platform linux/amd64,linux/arm64` succeeds in CI; the smoke test passes.
  - `goreleaser release --snapshot --clean` succeeds locally; a test asserts the image tag list for `0.3.1`, `0.4.0-rc.1` and a `main` push.
  - A test (script or Go) diffs the list of files under `/usr/local/bin`, `/usr/local/sbin` and `/home/csi/app/bin` in the new image against upstream's image layout list committed in `build/expected-layout.txt`.
  - `task check` passes.
- **constraints**:
  - Image layout per `docs/compatibility.md` §9 and ADR 0013.
- **extra**:
  - Upstream: `reference/democratic-csi/Dockerfile`, `Dockerfile.Windows`, `docker/*`, `.github/workflows/main.yml.txt`, `.github/bin/docker-release*.sh`.
  - Depends on: 22 (all bundled tools have callers).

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
