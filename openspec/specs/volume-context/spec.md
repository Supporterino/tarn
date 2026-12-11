# volume-context Specification

## Purpose

TBD - created by archiving change port-driver-base. Update Purpose after archive.

## Requirements

### Requirement: Memory volume context cache

`base.NewVolumeContextCache(lookupEnv, logger) *VolumeContextCache` SHALL implement
`server.VolumeContextRecorder`. `Set(ctx, id, vc)` stores a copy of `vc` only when `CSI_SANITY`
equals 1 (JavaScript `== 1`: the trimmed value parses as the number 1). The first value stored
for an id wins, and `Set` always returns nil. `Get(id) (map[string]string, bool)` returns a copy.
It is safe for concurrent use. Ported from `src/driver/index.js` `setVolumeContextCache`.

#### Scenario: Stored under csi-sanity
- **WHEN** `CSI_SANITY=1` and `Set(ctx, "v1", {"a":"b"})` then `Set(ctx, "v1", {"a":"c"})` run
- **THEN** `Get("v1")` returns `{"a":"b"}, true`

#### Scenario: Ignored outside csi-sanity
- **WHEN** `CSI_SANITY` is unset, or is `0`, and `Set(ctx, "v1", {"a":"b"})` runs
- **THEN** `Get("v1")` returns `nil, false` and `Set` returned nil

#### Scenario: Loose equality
- **WHEN** `CSI_SANITY` is ` 1 ` or `1.0`
- **THEN** `Set` stores the value

#### Scenario: Debug line
- **WHEN** a value is stored at debug level
- **THEN** one debug record `setting volume_context_cache v1 {"a":"b"}` is written

### Requirement: Volume context driver selection

`(*Base).VolumeContextDriver() string` SHALL return `_private.csi.volume.volumeContext.driver`
when it is a non-empty string. Otherwise it returns `kubernetes` when `KUBERNETES_SERVICE_HOST`
or `KUBERNETES_SERVICE_PORT` is non-empty, else `memory` when `CSI_SANITY` equals 1 (as in the
cache), else `""`. Env values come from the injected lookup. Ported from `src/driver/index.js`
`getDerivedVolumeContextDriver`.

#### Scenario: Config wins
- **WHEN** the config sets the driver to `memory` and `KUBERNETES_SERVICE_HOST=10.0.0.1`
- **THEN** the result is `memory`

#### Scenario: Kubernetes detected
- **WHEN** the config sets no driver and only `KUBERNETES_SERVICE_PORT=443` is set
- **THEN** the result is `kubernetes`

#### Scenario: csi-sanity
- **WHEN** neither config nor Kubernetes variables are set and `CSI_SANITY=1`
- **THEN** the result is `memory`

#### Scenario: Nothing selected
- **WHEN** none of them is set
- **THEN** the result is `""`

### Requirement: Derived volume context lookup

`(*Base).DerivedVolumeContext(ctx, volumeID) (map[string]string, error)` SHALL look up the
context with the selected driver:

- `memory`: the volume context cache;
- `kubernetes`: `spec.csi.volumeAttributes` of `FindPVByVolumeHandle(ctx, <--csi-name>, volumeID)`;
- anything else: the error `unknow derived volume context driver: <d>` (upstream spelling),
  with `undefined` for `""`.

A PV finder error is returned wrapped. Ported from `src/driver/index.js`
`getDerivedVolumeContext`.

#### Scenario: Memory hit
- **WHEN** the driver is `memory` and the cache holds `v1` → `{"server":"10.0.0.2"}`
- **THEN** the result is `{"server":"10.0.0.2"}`

#### Scenario: Kubernetes hit
- **WHEN** the driver is `kubernetes`, `--csi-name` is `org.democratic-csi.nfs`, and a fake PV finder returns a PV whose `spec.csi.volumeAttributes` is `{"node_attach_driver":"nfs"}` for that name and handle `v1`
- **THEN** the result is `{"node_attach_driver":"nfs"}` and the finder got `org.democratic-csi.nfs`, `v1`

#### Scenario: Unknown driver
- **WHEN** the config sets the driver to `nomad`, and in a second case no driver is selected
- **THEN** the errors are `unknow derived volume context driver: nomad` and `unknow derived volume context driver: undefined`

#### Scenario: Finder error
- **WHEN** the finder returns `errors.New("forbidden")`
- **THEN** the error wraps `forbidden`

### Requirement: Private volume context fallback

When the selected driver finds nothing (a cache miss, no PV, or a PV with nil
`volumeAttributes`), `DerivedVolumeContext` SHALL return `_private.volume_context.<volumeID>`
from the config, converting scalar values to strings as JavaScript `String()` does (`0` → `0`,
`true` → `true`). It returns nil when that is missing too. It writes the debug records
`looking up volume_context using driver: <d>` and `retrived derived volume_context <json>`.

#### Scenario: Fallback after a miss
- **WHEN** the driver is `memory`, the cache has no `v9`, and the config has `_private.volume_context.v9: {node_attach_driver: iscsi, lun: 0}`
- **THEN** the result is `{"node_attach_driver":"iscsi","lun":"0"}`

#### Scenario: Nothing anywhere
- **WHEN** the driver is `kubernetes`, the finder returns nil and there is no `_private` entry
- **THEN** the result is `nil, nil`

#### Scenario: Debug lines
- **WHEN** a lookup runs at debug level with driver `memory`
- **THEN** the log holds `looking up volume_context using driver: memory` and a record starting with `retrived derived volume_context `
