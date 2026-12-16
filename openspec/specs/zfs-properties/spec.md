# zfs-properties Specification

## Purpose

TBD - created by archiving change add-zfs-cli-client. Update Purpose after archive.

## Requirements

### Requirement: ZFS user property names in one place

`internal/driver/zfs` SHALL export one string constant for each of the 21 `democratic-csi:*` ZFS user properties in `docs/compatibility.md` §5. The values are exactly as upstream stores them. Names follow upstream's constant names in Go case, for example `ManagedPropertyName = "democratic-csi:managed_resource"`. Ported from `controller-zfs/index.js`, `controller-zfs-generic/index.js`, `freenas/api.js` and `freenas/websocket/share.js`. No other package re-types these strings.

#### Scenario: Matches the compatibility contract

- **WHEN** the test reads the code block under §5 of `docs/compatibility.md` (path relative to the module root)
- **THEN** the set of property names there equals the set of exported property constants, with no extras and none missing

#### Scenario: Sample values

- **WHEN** the constants are read
- **THEN** `SuccessPropertyName` is `democratic-csi:provision_success`, `ShareVolumeContextPropertyName` is `democratic-csi:csi_share_volume_context` and `FreenasISCSITargetToExtentIDPropertyName` is `democratic-csi:freenas_iscsi_targettoextent_id`

### Requirement: Snapshot name prefixes

`internal/driver/zfs` SHALL export `VolumeSourceCloneSnapshotPrefix = "volume-source-for-volume-"` and `VolumeSourceDetachedSnapshotPrefix = "volume-source-for-snapshot-"`. Ported from `controller-zfs/index.js` `VOLUME_SOURCE_CLONE_SNAPSHOT_PREFIX` and `VOLUME_SOURCE_DETACHED_SNAPSHOT_PREFIX`.

#### Scenario: Prefix values

- **WHEN** the constants are read
- **THEN** they equal `volume-source-for-volume-` and `volume-source-for-snapshot-`, and both appear in `docs/compatibility.md` §5
