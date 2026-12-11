## 1. tarn

- [ ] 1.1 internal/tmpl: vendored raymond v2.0.48 (stdlib only, Handlebars 4.7.8 escaping), Renderer with compiled-template cache, golden, import-rule and race tests
  - repo: tarn
  - deps: none
  - touches: internal/tmpl/**, .golangci.yml, docs/decisions/0008-handlebars.md
- [ ] 1.2 internal/config: Config.Clone (deep copy) and Config.Set (dotted map paths), tests
  - repo: tarn
  - deps: none
  - touches: internal/config/clone.go, internal/config/clone_test.go
- [ ] 1.3 internal/kube: lazy Client, New/NewForClientset, FindPVByVolumeHandle with paging, GetPVC, fake-clientset tests
  - repo: tarn
  - deps: none
  - touches: internal/kube/**, go.mod, go.sum
- [ ] 1.4 internal/volumeid: Hash (md5, crc8, crc16, crc32), Validate, FromName, golden and message table tests
  - repo: tarn
  - deps: 1.1
  - touches: internal/volumeid/**
- [ ] 1.5 internal/driver/base: Base, Options, New, GatedCapabilities, ControllerGetCapabilities, NodeGetCapabilities, NodeGetInfo, gating table tests
  - repo: tarn
  - deps: 1.1, 1.3
  - touches: internal/driver/base/base.go, internal/driver/base/base_test.go, internal/driver/base/capabilities.go, internal/driver/base/capabilities_test.go, internal/driver/base/nodeinfo.go, internal/driver/base/nodeinfo_test.go, internal/driver/base/doc.go
- [ ] 1.6 internal/driver/base: NormalizedParameters(+Value), MergedOptions, GetMountFlagValue, AccessModes, AssertCapabilities, VolumeID, tests
  - repo: tarn
  - deps: 1.2, 1.4, 1.5
  - touches: internal/driver/base/params.go, internal/driver/base/params_test.go, internal/driver/base/options.go, internal/driver/base/options_test.go, internal/driver/base/mountflag.go, internal/driver/base/mountflag_test.go, internal/driver/base/accessmodes.go, internal/driver/base/accessmodes_test.go, internal/driver/base/volumeid.go, internal/driver/base/volumeid_test.go
- [ ] 1.7 internal/driver/base: VolumeContextCache, VolumeContextDriver, DerivedVolumeContext with _private fallback, tests
  - repo: tarn
  - deps: 1.5
  - touches: internal/driver/base/volumecontext.go, internal/driver/base/volumecontext_test.go
- [ ] 1.8 internal/driver: Deps fields (Cache, LookupEnv, Kube, Templates, VolumeContext), NewCache (LRU 500), tests
  - repo: tarn
  - deps: 1.7
  - touches: internal/driver/driver.go, internal/driver/driver_test.go, internal/driver/cache.go, internal/driver/cache_test.go, internal/driver/doc.go, go.mod, go.sum
- [ ] 1.9 cmd/tarn: build the shared Deps from environ and wire VolumeContext into server.Config, tests
  - repo: tarn
  - deps: 1.8
  - touches: cmd/tarn/**
- [ ] 1.10 Change file, roadmap row 03 done, intentional differences in docs/compatibility.md
  - repo: tarn
  - deps: 1.6, 1.9
  - touches: .changes/unreleased/Added-*.yaml, docs/roadmap.md, docs/compatibility.md

### Notes per task

1.1: This task implements specs/templates. Copy the module source from
`go mod download -json github.com/mailgun/raymond/v2@v2.0.48` (the `Dir` field) into
`internal/tmpl/raymond`, keeping `LICENSE` and the file headers. Rewrite imports to
`github.com/Supporterino/tarn/internal/tmpl/raymond/...`. Drop the upstream `_test.go` files and
the mustache/handlebars spec fixtures. Replace every logrus, yaml or testify use with
standard-library code or remove it. Patch the escape function to Handlebars 4.7.8's table
(`&#x27;`, `&#x60;`, `&#x3D;`). Do not add raymond to `go.mod`. Add `internal/tmpl/raymond/` to
`linters.exclusions.paths` and `formatters.exclusions.paths` in `.golangci.yml`; `gofmt -l .`
and `go vet ./...` must still pass on it.

The `tmpl` package itself:

- `NewRenderer() *Renderer` and `(*Renderer).Render(template string, data any) (string, error)`,
  with a mutex-guarded `map[string]*raymond.Template` and an unexported `compiles` counter;
- `golden_test.go` runs every vector of `testdata/upstream-golden.json`;
- `imports_test.go` walks the module root (`../..`) with `go/parser` `ImportsOnly`, skipping
  `reference/`, `.factory/` and `testdata/`;
- a 16-goroutine race test.

Amend ADR 0008's decision sentence to `(*Renderer).Render` (no package state, AGENTS.md).
Update the `Status:` line in `doc.go` and cite handlebars 4.7.8 `escapeExpression`.

1.2: This task implements specs/driver-config (Config clone, Config set). `Clone` deep-copies
`map[string]any` and `[]any` recursively and keeps the other fields. `Set` splits on `.`,
rejects a `[` path with an error, and creates or replaces intermediate maps. Cite
`src/driver/index.js getMergedDriverOptions` in comments.

1.3: This task implements specs/kube-client. Add `k8s.io/client-go`, `k8s.io/api` and
`k8s.io/apimachinery` v0.37.4. `New(factory)` takes a nil factory as `rest.InClusterConfig` +
`kubernetes.NewForConfig`. Paging tests use `fake.NewClientset()` with
`PrependReactor("list", "persistentvolumes", …)`. That reactor reads
`action.(k8stesting.ListActionImpl).ListOptions.Continue` (or `GetListOptions` if that is the
accessor in v0.37.4) and returns pages with `ListMeta.Continue`. Use
`apierrors.IsNotFound` for the missing PVC. Add goleak only if the package starts goroutines.
Update the `Status:` line in `doc.go`.

1.4: This task implements specs/volume-id. Files:

- `hash.go`: md5 via `crypto/md5`; crc8 (poly 0x07, init 0) and crc16 (CRC-16/ARC, reflected
  0xA001, init 0); `hash/crc32.ChecksumIEEE`; `strconv.FormatUint` for the decimal output;
- `validate.go`: the UTF-16 length via `utf16.RuneLen`, and the invalid runes de-duplicated in
  first-seen order;
- `volumeid.go`: `Options{IDTemplate, HashStrategy string; Renderer *tmpl.Renderer}` and
  `FromName`.

Errors to callers are `status.Error(codes.InvalidArgument, …)` with the exact upstream text,
including `unkown hash strategy: `. Test names cite `src/driver/index.js getVolumeIdFromCall`
and `src/utils/general.js crc8/crc16`. If the golden file disagrees with the CRC parameters,
the golden file wins. Update the `Status:` line in `doc.go`.

1.5: This task implements specs/driver-base (Base construction, gating, controller and node
capabilities, gating table, node info). `Options` fields:

- `Identity IdentityOptions`, `CSIVersion *semver.Version`, `CSIName string`;
- `ControllerDefaults`, `NodeDefaults GatedCapabilities`;
- `LookupEnv func(string) (string, bool)`, `Hostname func() (string, error)`;
- `Logger *slog.Logger`, `Renderer *tmpl.Renderer`;
- `PVFinder` (interface: `FindPVByVolumeHandle(ctx, driverName, handle string) (*corev1.PersistentVolume, error)`);
- `VolumeContext VolumeContextSource` (interface in `base.go`:
  `Get(volumeID string) (map[string]string, bool)`; 1.7's `*VolumeContextCache` implements it).

Validate rpc names with
`csi.ControllerServiceCapability_RPC_Type_value` / `csi.NodeServiceCapability_RPC_Type_value`
and reuse `capabilityValues` semantics, except that null → `UNKNOWN`. Also read
`csi.access_modes` here (nil or missing → unset; a list of strings; anything else is an error).
The gating table test uses the controller-zfs filesystem defaults quoted in the spec, and cites
`src/driver/controller-zfs/index.js constructor`. Update `doc.go`.

1.6: This task implements specs/driver-base (normalisation, merged options, volume id from the
config, mount flag, access modes, capability assertion). Write `NormalizedParameters` as tiered
assignment (bare=1, driver=2, instance=3): copy the unprefixed keys, then write each derived
key from the highest tier. `MergedOptions` uses `cfg.Clone()` + `Set`. The overlay lookup
checks the literal key `zfs.zvolBlocksize`, then the nested `zfs` → `zvolBlocksize`; a present
nil counts. Access-type names: `GetBlock() != nil` → `block`, `GetMount() != nil` → `mount`,
else `undefined`. `VolumeID` reads `_private.csi.volume.idTemplate` and
`_private.csi.volume.idHash.strategy` per call. Test names cite the upstream functions.

1.7: This task implements specs/volume-context. `NewVolumeContextCache(lookupEnv, logger)`
copies maps on `Set` and on `Get`. The debug lines are `setting volume_context_cache <id>
<json>`, `looking up volume_context using driver: <d>` and `retrived derived volume_context
<json>` (upstream spellings; add a specific `nolint:misspell` with explanation only if the
linter flags them). Tests use an in-test fake `PVFinder` and a `slog` text/JSON handler over a
buffer to capture debug output.

1.8: This task implements specs/driver-factory (Driver interface and dependencies, Shared LRU
cache). Add `github.com/hashicorp/golang-lru/v2` v2.0.7. `NewCache()` calls `lru.New[string,
any](500)`; a constructor error is impossible for size 500, so handle it by panicking with an
explanatory comment. Remove the placeholder `Cache any`.

1.9: This task implements specs/startup (Driver initialisation, Server configuration from
options). In `runWith`, build `LookupEnv` from the existing `env` map, and `Deps` with
`driver.NewCache()`, `kube.New(nil)`, `tmpl.NewRenderer()` and
`base.NewVolumeContextCache(lookupEnv, logger)`. Pass `deps.VolumeContext` as
`server.Config.VolumeContext`. The new tests use an injected constructor that records `Deps`
and returns a driver whose node service accepts `NodeStageVolume`.

1.10: Add `.changes/unreleased/Added-<YYYYMMDD>-<HHMMSS>.yaml` with `kind: Added`, a `time:`
and one sentence such as "Tarn now generates volume ids, renders Handlebars templates and
looks up volume contexts exactly like democratic-csi, ready for the storage drivers that
follow." Set row 03 in `docs/roadmap.md` to `done`. Add two rows under Intentional differences
in `docs/compatibility.md`:

- `getMergedDriverOptions` mutates the shared `zfs` options, so a StorageClass's
  `zvolBlocksize` leaks into later calls; Tarn applies overlays to a copy;
- `getNormalizedParameters` precedence depends on parameter order; Tarn uses instance >
  driver > bare prefix.

The user confirmed that these rows are enough: do not add an ADR for them.
`docs/driver-matrix.md` has no status column for building blocks, so leave it unchanged. Never
edit `CHANGELOG.md`.
