# node-file-attachers Specification

## Purpose

TBD - created by archiving change add-node-service-file-attachers. Update Purpose after archive.

## Requirements

### Requirement: Attacher interface

`internal/node` SHALL declare `Attacher` with `Name() string` (the `node_attach_driver` value) and
`Stage(ctx, *StageRequest) (StageResult, error)`. `StageResult` carries `Device`, `FsType` (the
default when the capability has none), the possibly extended `MountFlags`, and `Done` (the
attacher staged the volume itself). `node.FileAttachers()` SHALL return new `nfs`, `smb`,
`lustre` and `hostpath` attachers.

#### Scenario: Registered names
- **WHEN** `node.FileAttachers()` is called
- **THEN** the names are `nfs`, `smb`, `lustre`, `hostpath`, in that order

### Requirement: nfs attacher

The `nfs` attacher SHALL use device `<server>:<share>` from `volume_context` and default fs type
`nfs`; it does not change the flags. Ported from `src/driver/index.js` `NodeStageVolume`
(850–853, 1612–1614).

#### Scenario: nfs stage argv
- **WHEN** `volume_context` is `{node_attach_driver: nfs, server: nas.local, share: /mnt/tank/k8s/v1}` and the capability is mount with no fs type and flags `[nfsvers=4]`
- **THEN** the Fake sees exactly `mount -t nfs -o nfsvers=4,defaults nas.local:/mnt/tank/k8s/v1 <staging>`

#### Scenario: nfs4 fs type kept
- **WHEN** the capability has `fs_type` `nfs4`
- **THEN** the argv starts `mount -t nfs4 -o defaults`

### Requirement: lustre attacher

The `lustre` attacher SHALL use device `<server>:<share>` and default fs type `lustre`; it does not
change the flags. Ported from `src/driver/index.js` `NodeStageVolume` (851–853, 1615–1617).

#### Scenario: lustre stage argv
- **WHEN** `volume_context` is `{node_attach_driver: lustre, server: 10.1.1.1@tcp, share: /fs1/v1}` with no flags
- **THEN** the Fake sees `mount -t lustre -o defaults 10.1.1.1@tcp:/fs1/v1 <staging>`

### Requirement: smb attacher device and fs type

The `smb` attacher SHALL use device `//<server>/<share>` and default fs type `cifs`. Ported from
`src/driver/index.js` `NodeStageVolume` (854–855, 1618–1620).

#### Scenario: smb stage argv as guest
- **WHEN** `volume_context` is `{node_attach_driver: smb, server: nas.local, share: v1}` with no flags and no secrets
- **THEN** the Fake sees `mount -t cifs -o defaults,guest //nas.local/v1 <staging>`

### Requirement: smb guest flag

When no flag, trimmed and lower-cased, starts with `username=`, the `smb` attacher SHALL append
`guest` unless a flag trimmed and lower-cased equals `guest`. This keeps `mount.cifs` from waiting
for a password on stdin. Ported from `src/driver/index.js` `NodeStageVolume` (857–873).

#### Scenario: Username present
- **WHEN** the secrets are `{mount_flags: "username=u1,password=s3cr3t"}`
- **THEN** the argv is `mount -t cifs -o username=u1,password=s3cr3t,defaults //nas.local/v1 <staging>` (no `guest`)

#### Scenario: Guest already present
- **WHEN** the capability flags are `[" GUEST "]`
- **THEN** no second `guest` is appended

### Requirement: smb volume mount group

When the service resolved a `volume_mount_group` (see node-service), the `smb` attacher SHALL
append `gid=<group>` after the guest handling. Ported from `src/driver/index.js`
`NodeStageVolume` (875–878).

#### Scenario: gid from fsGroup
- **WHEN** `--csi-version` is 1.5.0, `service.node.capabilities.rpc` includes `VOLUME_MOUNT_GROUP` and the capability has `volume_mount_group` `2000` and no flags
- **THEN** the argv is `mount -t cifs -o defaults,guest,gid=2000 //nas.local/v1 <staging>`

### Requirement: smb credentials mechanism

SMB credentials SHALL reach `mount.cifs` exactly as upstream passes them: as `username=`/
`password=` elements of the `-o` argument, taken from the normalised `node_stage_secrets`
`mount_flags`. No credentials file or environment variable is used. Ported from
`src/driver/index.js` `NodeStageVolume` (769–796).

#### Scenario: Recorded argv and logs
- **WHEN** the smb stage with `username=u1,password=s3cr3t` runs against a real `mounter.New` over a strict `command.Fake` with a captured logger
- **THEN** the recorded argv contains `password=s3cr3t`, and the mounter's `executing mount command` line shows `password=redacted` and no log record contains `s3cr3t`

### Requirement: smb block capability

For a block capability the `smb` attacher SHALL behave as with empty flags (device
`//<server>/<share>`, no guest or gid change) instead of upstream's `TypeError` on undefined
`mount_flags`.

#### Scenario: Block smb
- **WHEN** an smb volume is staged with a block capability
- **THEN** the Fake sees `mount --bind -o defaults //nas.local/v1 <staging>/block_device` and no panic occurs

### Requirement: hostpath attacher

The `hostpath` attacher SHALL, for any access type, return `Done` after running
`mount --bind <volume_context.path> <staging>` (no `-o`) when `PathIsMounted(<staging>)` is false,
and nothing when it is true. The service then returns an empty response. Ported from
`src/driver/index.js` `NodeStageVolume` (1333–1341).

#### Scenario: First hostpath stage
- **WHEN** `volume_context` is `{node_attach_driver: hostpath, path: /var/lib/csi-local/v1}` and the staging path is not mounted
- **THEN** the Fake sees `mkdir -p -m 0750 <staging>` (if missing), `findmnt` for `<staging>`, then exactly `mount --bind /var/lib/csi-local/v1 <staging>`

#### Scenario: Repeat hostpath stage
- **WHEN** the staging path is already mounted
- **THEN** no `mount` runs and the RPC succeeds

#### Scenario: No mount flags used
- **WHEN** `node.mount.mount_flags` is `noatime` and a hostpath volume is staged
- **THEN** the bind argv contains no `-o`

### Requirement: Publish for file attachers

Publish SHALL accept every registered attacher name, so `nfs`, `smb`, `lustre` and `hostpath`
volumes publish through the shared bind mount. Ported from `src/driver/index.js`
`NodePublishVolume` (3099–3108).

#### Scenario: Publish each file attacher
- **WHEN** a staged volume of each of `nfs`, `smb`, `lustre`, `hostpath` is published with a mount capability
- **THEN** each run sees `mount --bind -o defaults <staging> <target>`

### Requirement: volume_context keys

The attachers SHALL read only the `volume_context` keys `server`, `share` (nfs, smb, lustre) and
`path` (hostpath), with the names in `docs/compatibility.md` §6. A missing key SHALL appear as
`undefined` in the device or bind source, as JavaScript template interpolation produces.

#### Scenario: Missing server
- **WHEN** an nfs `volume_context` has `share` `/export/v1` and no `server`
- **THEN** the mount argv device is `undefined:/export/v1`
