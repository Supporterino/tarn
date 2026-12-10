# identity-service Specification

## Purpose

TBD - created by archiving change add-grpc-server-identity. Update Purpose after archive.

## Requirements

### Requirement: Plugin info

`base.NewIdentity(cfg, opts base.IdentityOptions) (*base.Identity, error)` SHALL return a
`csi.IdentityServer`. Its `GetPluginInfo` returns `name` = `opts.Name` (the `--csi-name`) and
`vendor_version` = `opts.Version` (no `v` prefix). Ported from `src/driver/index.js`
`GetPluginInfo`.

#### Scenario: Plugin info values
- **WHEN** `GetPluginInfo` is called on an identity built with `Name: "org.democratic-csi.nfs"` and `Version: "0.2.0"`
- **THEN** the response has name `org.democratic-csi.nfs` and vendor_version `0.2.0`

### Requirement: Plugin manifest

`GetPluginInfo` SHALL return exactly the manifest
`{"product": "tarn", "compatible_with": "democratic-csi 1.9.5"}`. This is a Tarn addition
(`docs/compatibility.md`, Intentional differences).

#### Scenario: Manifest
- **WHEN** `GetPluginInfo` is called
- **THEN** the manifest has exactly the two entries `product: tarn` and `compatible_with: democratic-csi 1.9.5`

### Requirement: Plugin capabilities from config

`GetPluginCapabilities` SHALL return one `service` capability for each entry of
`service.identity.capabilities.service`. After those it returns one `volume_expansion`
capability for each entry of `service.identity.capabilities.volume_expansion`, in config order.
Ported from `src/driver/index.js` `GetPluginCapabilities`.

#### Scenario: From config
- **WHEN** the config has `service.identity.capabilities.service: [CONTROLLER_SERVICE, VOLUME_ACCESSIBILITY_CONSTRAINTS]` and `volume_expansion: [OFFLINE]`
- **THEN** the response is those three capabilities in that order

### Requirement: Capability defaults

When a capability key is absent or null, the default SHALL be used: `opts.DefaultService` and
`opts.DefaultVolumeExpansion`, or `["CONTROLLER_SERVICE"]` and `["ONLINE"]` when those are nil.
An empty list in config MUST yield no capabilities of that kind (JavaScript `[] || default`
keeps `[]`). Request 03 moves the per-driver defaults into the drivers.

#### Scenario: Defaults
- **WHEN** the config has no `service` key
- **THEN** the response is `[service CONTROLLER_SERVICE, volume_expansion ONLINE]`

#### Scenario: Empty list
- **WHEN** the config has `service.identity.capabilities.volume_expansion: []` and no `service` entry
- **THEN** the response is `[service CONTROLLER_SERVICE]` only

### Requirement: Capability validation

`NewIdentity` SHALL fail with an error naming the key and the value in two cases: an entry is
not a known enum name of `csi.PluginCapability_Service_Type` or
`csi.PluginCapability_VolumeExpansion_Type`, or the value is not a list of strings.

#### Scenario: Invalid entry
- **WHEN** the config has `service.identity.capabilities.service: [BOGUS]`
- **THEN** `NewIdentity` returns an error containing `service.identity.capabilities.service` and `BOGUS`

### Requirement: Probe

`Probe` SHALL return `ready: true` (`wrapperspb.Bool(true)`). Ported from `src/driver/index.js`
`Probe`.

#### Scenario: Ready
- **WHEN** `Probe` is called
- **THEN** the response has `ready.value` true
