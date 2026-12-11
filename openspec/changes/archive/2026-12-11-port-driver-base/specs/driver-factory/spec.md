## MODIFIED Requirements

### Requirement: Driver interface and dependencies

`internal/driver` SHALL declare the interface from `ARCHITECTURE.md`:

- `Identity() csi.IdentityServer`;
- `Controller() csi.ControllerServer` (nil: no controller service);
- `Node() csi.NodeServer` (nil: no node service).

It SHALL also declare `Deps` (see Driver dependencies). The package MUST have no
package-level mutable state.

#### Scenario: Test driver satisfies the interface
- **WHEN** a test type returns a `csi.IdentityServer` and nil for `Controller()` and `Node()`
- **THEN** it compiles as a `driver.Driver` and the csi-sanity Identity specs pass against it (see sanity-harness)

## ADDED Requirements

### Requirement: Driver dependencies

`driver.Deps` SHALL have these fields:

- `Logger *slog.Logger`, `Options *cli.Options`;
- `Cache *lru.Cache[string, any]`, `LookupEnv func(string) (string, bool)`;
- `Kube *kube.Client`, `Templates *tmpl.Renderer`;
- `VolumeContext *base.VolumeContextCache`.

The request-02 placeholder `Cache any` is removed.

#### Scenario: Zero Deps still accepted
- **WHEN** `driver.New` is called with `driver.Deps{}` and `driver: nfs-client`
- **THEN** it returns the error `driver nfs-client is not implemented in this build` without panicking

### Requirement: Shared LRU cache

`driver.NewCache() *lru.Cache[string, any]` SHALL return a new `hashicorp/golang-lru/v2` cache
that holds at most 500 entries, like upstream's process-wide `lru-cache` (`max: 500`). Each call
returns an independent cache, and there is no package-level cache.

#### Scenario: Capacity 500
- **WHEN** 501 distinct keys are added to one `NewCache()` in order
- **THEN** `Len()` is 500 and the first key is gone

#### Scenario: Independent caches
- **WHEN** a key is added to one `NewCache()` result
- **THEN** a second `NewCache()` result does not contain it
