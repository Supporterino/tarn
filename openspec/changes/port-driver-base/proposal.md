## Why

Every Tarn driver needs the shared behaviour that upstream's `CsiBaseDriver`
(`src/driver/index.js` lines 1–733) gives each democratic-csi driver. That covers capability
lists gated by `--csi-version`, `democratic-csi.org/` parameter normalisation, option overlays,
access-mode checks, volume id generation and the volume context lookup. Without it, no
controller or node request (05–23) can start. Volume ids and Handlebars output are persisted in
PVs and on storage systems, so they must match upstream byte for byte (`docs/compatibility.md` §4).

## What Changes

- `internal/tmpl`: vendored `mailgun/raymond` v2.0.48 under `internal/tmpl/raymond` (MIT
  LICENSE kept, standard library only, escaping patched to Handlebars 4.7.8, ADR 0008). Adds a
  concurrency-safe `tmpl.Renderer` with a compiled-template cache.
- `internal/volumeid`: `FromName`, `Hash` and `Validate` port `getVolumeIdFromCall`
  (idTemplate, md5/crc8/crc16/crc32 matching npm `crc` 4.3.2, upstream error messages).
- `internal/kube`: lazy in-cluster client, `FindPVByVolumeHandle` (paged), `GetPVC`.
- `internal/config`: `Clone` and `Set`, so option overlays never mutate the loaded config.
- `internal/driver/base`: a `Base` type that embeds the request-02 `Identity` and adds:
  - `ControllerGetCapabilities`, `NodeGetCapabilities` and `NodeGetInfo`;
  - per-driver capability defaults with semver gates;
  - `NormalizedParameters`, `MergedOptions` and `GetMountFlagValue`;
  - the access-mode and capability assertion helpers;
  - `VolumeContextCache` and `DerivedVolumeContext`, plus a `VolumeID` wrapper.
- `internal/driver`: `Deps` gets the shared LRU cache (size 500), the env lookup, the kube
  client, the template renderer and the volume context cache. The `Cache any` placeholder goes.
- `cmd/tarn`: builds these dependencies and passes the volume context cache to the server's
  volume-context hook.
- `go.mod`: adds `github.com/hashicorp/golang-lru/v2`, `k8s.io/client-go`, `k8s.io/api` and
  `k8s.io/apimachinery`. All are on the allow-list.
- A change file, and row 03 of `docs/roadmap.md` set to `done`.

## Capabilities

### New Capabilities

- `templates`: Handlebars 4.7.8-compatible rendering with a compiled-template cache.
- `volume-id`: CreateVolume name → volume id (template, hash, validation).
- `kube-client`: PersistentVolume lookup by CSI volume handle, and PVC reads.
- `driver-base`: capability lists and gating, `NodeGetInfo`, parameter normalisation, option
  overlays, mount flag lookup, and access-mode and capability assertions.
- `volume-context`: the memory volume context cache and derived volume context lookup.

### Modified Capabilities

- `driver-config`: `Config.Clone` and `Config.Set`.
- `driver-factory`: `Deps` carries the shared dependencies instead of the `Cache any` placeholder.
- `startup`: `run` builds the shared dependencies and wires the volume context cache into
  `server.Config`.

## Impact

- Repo `tarn` (`.`) only. No contracts are configured.
- User-visible behaviour: none yet, because `driver.New` still returns "not implemented" for
  every name. The ported behaviour is pinned by golden files and is user-visible from the first
  driver request on.
- Compatibility (`docs/compatibility.md`): volume id messages and hashing, Handlebars escaping
  and `democratic-csi.org/` prefixes are kept byte for byte. There are two narrow deviations,
  both confirmed by the user. They are recorded in `design.md` and listed under Intentional
  differences in `docs/compatibility.md`, without an ADR:
  - `MergedOptions` does not mutate the loaded config (upstream leaks one StorageClass's
    `zvolBlocksize` into later calls);
  - normalised-parameter precedence is deterministic (upstream depends on map order).
- Data: nothing persisted changes.
- Dependencies: the four allow-listed modules above. They pull in client-go's transitive
  modules.
