# driver-factory Specification

## Purpose

TBD - created by archiving change add-grpc-server-identity. Update Purpose after archive.

## Requirements

### Requirement: Driver interface and dependencies

`internal/driver` SHALL declare the interface from `ARCHITECTURE.md`:

- `Identity() csi.IdentityServer`;
- `Controller() csi.ControllerServer` (nil: no controller service);
- `Node() csi.NodeServer` (nil: no node service).

It SHALL also declare `Deps{Logger *slog.Logger; Options *cli.Options; Cache any}`. `Cache` is a
placeholder for request 03. The package MUST have no package-level mutable state.

#### Scenario: Test driver satisfies the interface
- **WHEN** a test type returns a `csi.IdentityServer` and nil for `Controller()` and `Node()`
- **THEN** it compiles as a `driver.Driver` and the csi-sanity Identity specs pass against it (see sanity-harness)

### Requirement: Factory recognises upstream's names

`driver.New(ctx, deps, cfg) (Driver, error)` SHALL switch on `cfg.Driver()` over exactly the 34
names of `src/driver/factory.js` (`docs/compatibility.md` §3), case-sensitively. A recognised
name without an implementation in this build MUST fail with exactly
`driver <name> is not implemented in this build`. In this request that is every name. Ported
from `src/driver/factory.js` `factory`.

#### Scenario: All 34 names recognised
- **WHEN** `New` is called once for each of `freenas-nfs`, `freenas-smb`, `freenas-iscsi`, `freenas-nvmeof`, `truenas-nfs`, `truenas-smb`, `truenas-iscsi`, `truenas-nvmeof`, `freenas-api-nfs`, `freenas-api-smb`, `freenas-api-iscsi`, `freenas-api-nvmeof`, `truenas-api-nfs`, `truenas-api-smb`, `truenas-api-iscsi`, `truenas-api-nvmeof`, `synology-nfs`, `synology-smb`, `synology-iscsi`, `zfs-generic-nfs`, `zfs-generic-smb`, `zfs-generic-iscsi`, `zfs-generic-nvmeof`, `zfs-local-dataset`, `zfs-local-zvol`, `zfs-local-ephemeral-inline`, `smb-client`, `nfs-client`, `local-hostpath`, `lustre-client`, `objectivefs`, `containerd-oci-ephemeral-inline`, `vhd-ephemeral-inline` and `node-manual`
- **THEN** every call returns a nil driver and the error `driver <name> is not implemented in this build`

### Requirement: Factory rejects unknown names

`driver.New` SHALL fail with exactly `invalid csi driver: <name>` for any name outside the 34,
including the empty string. Ported from `src/driver/factory.js` (`default` branch).

#### Scenario: Unknown name rejected
- **WHEN** `New` is called with driver `nfs`, then `Local-Hostpath`, then the empty string
- **THEN** the errors are exactly `invalid csi driver: nfs`, `invalid csi driver: Local-Hostpath` and `invalid csi driver: `

### Requirement: Name list

`driver.Names() []string` SHALL return a fresh slice of the 34 names in the order of
`src/driver/factory.js`.

#### Scenario: Names
- **WHEN** `Names()` is called twice and the first result is modified
- **THEN** the second result has length 34, no duplicates and starts with `freenas-nfs`

### Requirement: Upstream class name

`driver.UpstreamClass(name) (string, bool)` SHALL return the class that `factory.js`
constructs for `name`, and `false` for unknown names. The `driver:` field of the request log
lines uses this name, as upstream's `driver.constructor.name` does.

#### Scenario: Classes
- **WHEN** `UpstreamClass` is called for `truenas-iscsi`, `truenas-api-iscsi`, `synology-nfs`, `zfs-generic-nfs`, `zfs-local-zvol`, `zfs-local-ephemeral-inline`, `smb-client`, `nfs-client`, `local-hostpath`, `lustre-client`, `objectivefs`, `containerd-oci-ephemeral-inline`, `vhd-ephemeral-inline`, `node-manual` and `nfs`
- **THEN** the results are `FreeNASSshDriver`, `FreeNASApiDriver`, `ControllerSynologyDriver`, `ControllerZfsGenericDriver`, `ControllerZfsLocalDriver`, `ZfsLocalEphemeralInlineDriver`, `ControllerSmbClientDriver`, `ControllerNfsClientDriver`, `ControllerLocalHostpathDriver`, `ControllerLustreClientDriver`, `ControllerObjectiveFSDriver`, `EphemeralInlineContainerDOciDriver`, `EphemeralInlineVHDDriver`, `NodeManualDriver` (all true) and ""/false
