# Refined request

<!-- Tarn (Go port of democratic-csi), request 03: driver base, volume ids, Handlebars and volume context. Run: loomwright run --request docs/requests/03-driver-base.md -->

## Original

Port everything `CsiBaseDriver` (`src/driver/index.js`) gives every driver except the Node RPCs:
capability defaults and `--csi-version` gating, StorageClass parameter normalisation, driver
option overlays, access-mode helpers, volume id generation (Handlebars `idTemplate`, hash
strategies, validation), and the volume context lookup (memory, Kubernetes PV, `_private`).

## Clarifications

- **scope**:
  - `internal/driver/base`: `Base` embedding the Identity implementation from request 02 and adding `ControllerGetCapabilities`, `NodeGetCapabilities`, `NodeGetInfo` (`CSI_NODE_ID` or hostname, `max_volumes_per_node: 0`), capability lists from `service.{identity,controller,node}.capabilities` with per-driver defaults supplied by the embedding driver, and the `semver.satisfies(csiVersion, …)` gates.
  - `NormalizedParameters(params, driver, instanceID)` with the `democratic-csi.org/<instance_id>/`, `democratic-csi.org/<driver>/` and `democratic-csi.org/` prefix rules in upstream order.
  - `MergedOptions(overlays)` with the `zfs.zvolBlocksize` allow-list (`getMergedDriverOptions`).
  - `GetMountFlagValue`, and the shared access-mode and capability assertion helpers drivers call (`getAccessModes`/`assertCapabilities` patterns), including `csi.access_modes` overrides and the block-mode rules from upstream 1.8.2.
  - `internal/tmpl`: vendored `mailgun/raymond` v2.0.48 under `internal/tmpl/raymond` with its LICENSE, escaping patched to Handlebars 4.7.8 (ADR 0008), and `tmpl.Render(template, data)` with a compiled-template cache.
  - `internal/volumeid`: `FromName(name, params, opts)` implementing `getVolumeIdFromCall` step by step, with CRC-8 and CRC-16 implemented to match npm `crc` 4.3.2, `hash/crc32` for crc32, md5 hex; decimal output for crc strategies; upstream's error messages including the de-duplicated invalid-character list.
  - Volume context: `VolumeContextCache` (memory) set by the request-02 interceptor hook; `DerivedVolumeContext(ctx, volumeID)` choosing the driver as `getDerivedVolumeContextDriver` (config, then `KUBERNETES_SERVICE_HOST`/`PORT` → kubernetes, then `CSI_SANITY=1` → memory) and falling back to `_private.volume_context.<id>`.
  - `internal/kube`: in-cluster client (lazy), `FindPVByVolumeHandle(driverName, handle)` paging through PersistentVolumes, `GetPVC(name, namespace)`.
  - The shared LRU cache (`hashicorp/golang-lru/v2`, size 500) in `driver.Deps`.
- **out-of-scope**:
  - Driver-specific defaults (each driver request supplies its own).
  - Node RPCs other than `NodeGetInfo`/`NodeGetCapabilities` (requests 07–09).
- **verification**:
  - `internal/volumeid` passes every vector in `testdata/upstream-golden.json` and table tests for each validation error message.
  - `internal/tmpl` passes every vector in `testdata/upstream-golden.json` (escaping, triple-stash, segment literals, `#if`), plus a test that a template is compiled once.
  - Parameter normalisation table tests, including a key matching both instance and driver prefixes.
  - Capability gating table: the same config yields different capability lists for `--csi-version` 1.2.0, 1.3.0 and 1.5.0, matching upstream defaults.
  - `internal/kube` tested with `k8s.io/client-go/kubernetes/fake`, including paging (`continue` token).
  - `task check` passes.
- **constraints**:
  - Modules allowed: `github.com/Masterminds/semver/v3`, `github.com/hashicorp/golang-lru/v2`, `k8s.io/client-go`, `k8s.io/api`, `k8s.io/apimachinery`.
  - Vendored raymond keeps its license header and lives only under `internal/tmpl/raymond`; nothing else imports it.
  - Messages returned to CSI callers match upstream text for volume id validation (`docs/compatibility.md` §4).
- **extra**:
  - Upstream: `reference/democratic-csi/src/driver/index.js` lines 1–733 (`constructor` … `NodeGetInfo`: `getNormalizedParameters`, `getMergedDriverOptions`, `getDerivedVolumeContextDriver`, `getDerivedVolumeContext`, `setVolumeContextCache`, `getVolumeIdFromCall`, the capability methods), `src/utils/general.js` (`md5`, `crc8`, `crc16`, `crc32`), constructors of `src/driver/controller-zfs/index.js` and `src/driver/freenas/api.js` for representative capability defaults.
  - Golden generators: `hack/golden/gen.js` (`volumeid.json`, `tmpl.json`).
  - Depends on: 02.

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
