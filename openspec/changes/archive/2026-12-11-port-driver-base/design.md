# Design: port-driver-base

## Context

Request 03 ports the non-node part of upstream `CsiBaseDriver` (`src/driver/index.js` 1–733).
These pieces already exist:

- `internal/driver/base/identity.go`, the request-02 Identity;
- `cli.Options.CSISemver` and `CSIName`;
- `config.Config` with `Get`, `GetString`, `Decode`, `Driver()` and `InstanceID()`;
- the server's volume-context hook (`server.VolumeContextRecorder`);
- the golden files `internal/volumeid/testdata/upstream-golden.json` and
  `internal/tmpl/testdata/upstream-golden.json`.

`internal/tmpl`, `internal/volumeid` and `internal/kube` are `doc.go` stubs.

Package graph after the change (no cycles): `tmpl` ← `volumeid` ← `driver/base` → `kube`,
`config`; `driver` → `base`, `kube`, `tmpl`; `cmd/tarn` → all of them. `base` never imports
`driver` or `server`. `VolumeContextCache` satisfies `server.VolumeContextRecorder`
structurally.

## Decisions

1. **Base API.** `base.New(cfg, base.Options)` takes these options:
   - `Identity IdentityOptions`, `CSIVersion *semver.Version`, `CSIName`;
   - `ControllerDefaults` and `NodeDefaults` (`GatedCapabilities`);
   - `LookupEnv`, `Hostname` (nil: `os.Hostname`), `Logger`, `Renderer`;
   - `PVFinder` (interface `FindPVByVolumeHandle`, implemented by `*kube.Client`);
   - `VolumeContext VolumeContextSource` (`Get(id)`, implemented by `*VolumeContextCache`).

   Drivers embed `*Base`. Capability lists are resolved and validated once in `New`.
   *Rejected:* resolving per call (it repeats the work and reports config errors late) and a
   `Driver` interface method for defaults (it couples base to every driver).
2. **Capability gating.** Defaults are data: `GatedCapabilities{Always, Gates[]{Constraint, Add}}`,
   checked with `semver.NewConstraint(c).Check(v)`, as upstream's constructors push. Controller
   and node lists follow upstream's `"rpc" in caps` and `|| ["UNKNOWN"]` exactly:
   - missing → defaults;
   - null → `UNKNOWN`;
   - list → as given.

   The request-02 Identity treats null as "defaults". That spec is unchanged here; the
   difference is documented in code.
3. **Parameter precedence.** Upstream's result depends on the iteration order of the parameter
   object. Kubernetes' external-provisioner builds that object from a Go map, so the order is
   random. Tarn applies instance > driver > bare prefix > unprefixed, the documented preference
   in upstream's comment. Upstream's side effect is kept: `democratic-csi.org/<inst>/k` also
   yields `<inst>/k`. All prefixed source keys are deleted first, then the derived keys are
   written. *Rejected:* imitating wire order, which a Go map does not have.
4. **MergedOptions does not mutate.** Upstream does `Object.assign` (shallow) and then `_.set`,
   which writes `zvolBlocksize` into the shared `options.zfs`. One StorageClass's override then
   leaks into later CreateVolume calls. Tarn clones the config (`config.Clone` + `Set`) and
   returns a `*config.Config`, so drivers keep using `Decode`. The user confirmed this fix
   during design. Literal top-level keys named `zfs.zvolBlocksize` in an overlay are also
   honoured, as lodash `_.has`/`_.get` do.
5. **Template cache is a value.** `tmpl.NewRenderer()` returns a `*Renderer` (mutex + map of
   compiled `*raymond.Template`, plus an unexported compile counter for tests). AGENTS.md
   forbids package-level state. ADR 0008's wording `tmpl.Render(...)` is amended to
   `(*Renderer).Render`. The cache is unbounded because templates come from the config only,
   which is a small fixed set.
6. **Vendored raymond.** The files are copied from the module cache
   (`go mod download github.com/mailgun/raymond/v2@v2.0.48`) into `internal/tmpl/raymond`
   with `LICENSE` and the headers kept. Import paths are rewritten. Anything that needs logrus,
   yaml or testify is removed or replaced with standard-library code: upstream tests and the
   `log` helper's logrus call go. The escape function becomes Handlebars 4.7.8's table. The
   path is excluded from golangci-lint linters and formatters (`.golangci.yml`) as third-party
   code, but `go vet` and `gofmt` must still pass. A test in `internal/tmpl` enforces the
   import rules.
7. **Volume ids.** `Validate` counts UTF-16 units (`utf16.RuneLen` sum) and collects the
   distinct invalid runes in first-seen order. CRC-8 (poly 0x07, init 0, no reflection) and
   CRC-16/ARC (reflected poly 0xA001, init 0) are table-free loops verified by the golden file.
   That file is the oracle; if a parameter guess is wrong, the golden test shows it. `Hash`
   returns `status` errors, and `FromName` wraps render errors as plain errors (Internal), as
   upstream's thrown `Error`. The upstream spellings `unkown` (hash strategy) and `unknow` /
   `retrived` (volume context) are kept. If `misspell` flags them, use a specific
   `//nolint:misspell // upstream message (docs/compatibility.md §4)`.
8. **Memory cache follows upstream.** `Set` stores only when `CSI_SANITY == 1`, first write
   wins. The server hook calls it unconditionally, as upstream's proxy does. `== 1` is
   approximated as `strconv.ParseFloat(strings.TrimSpace(v), 64) == 1`.
9. **Env and hostname are injected.** `CSI_NODE_ID`, `CSI_SANITY` and `KUBERNETES_SERVICE_*`
   come from `Deps.LookupEnv`, built in `cmd/tarn` from `environ`, never `os.Getenv`.
10. **kube.Client.** It is lazy, with mutex-guarded construction; failures are not cached.
    Paging uses `ListOptions{Continue}` with no limit, as upstream does. `nil` `spec.csi` is
    skipped. Tests use `k8s.io/client-go/kubernetes/fake` with a `PrependReactor("list",
    "persistentvolumes", …)` that reads `action.(ListActionImpl).ListOptions.Continue` and
    serves pages, because the fake ignores `continue` itself.
11. **Private fallback.** It converts scalars like JS `String()`: integers without a decimal
    point, floats with `strconv.FormatFloat(f, 'f', -1, 64)`, and bool or `null` as text. A
    nested map or list value returns an error naming the key.
12. **Deps.** These fields replace `Cache any`: `Cache *lru.Cache[string, any]` (`NewCache`, size
    500, from `bin/democratic-csi` `new LRU({ max: 500 })`), `LookupEnv`, `Kube`, `Templates`
    and `VolumeContext`. `cmd/tarn` builds them and passes `VolumeContext` to `server.Config`.

## Contract changes

None configured. `driver.Deps` changes shape (an internal API), and the existing tests that
build it are updated in the same tasks.

## Risks

- Raymond may not reproduce Handlebars exactly beyond the golden corpus. ADR 0008 accepts this:
  new template shapes get new golden vectors.
- Raymond's `Template.Exec` is assumed safe for concurrent use. The race test in `tmpl` checks
  it; if it fails, the Renderer serialises `Exec` per template.
- client-go v0.37.4 adds many indirect modules, which `govulncheck` (`task vuln`) must accept.
- The `CSI_SANITY` loose-equality approximation differs from JS for hex strings (`0x1`). This
  has no practical impact.
- Decisions 3 and 4 are deliberate deviations. Task 1.10 adds them as rows under Intentional
  differences in `docs/compatibility.md`. Neither changes a value listed in that contract
  (the `democratic-csi.org/` prefixes and the `zfs.zvolBlocksize` allow-list stay). The user
  confirmed that these rows are enough and no ADR is needed.
