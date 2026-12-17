# node-service Specification

## Purpose

TBD - created by archiving change add-node-service-file-attachers. Update Purpose after archive.

## Requirements

### Requirement: Service construction

`node.New(Options)` SHALL return a `*Service` implementing `csi.NodeServer`. `Options` holds
`Base` (`*base.Base`), `Mounter` and `Filesystem` (interfaces declared in `internal/node`),
`Attachers`, `AssertCapabilities`, optional `Detachers`, `NamespaceRescanner` and `Logger` (nil
discards). A nil `Base`, `Mounter`, `Filesystem` or `AssertCapabilities`, or no attachers, or
two attachers with one name, is an error.

#### Scenario: Missing dependencies
- **WHEN** `node.New` is called with `Mounter` nil
- **THEN** it returns a non-nil error naming `Mounter` and no service

#### Scenario: Duplicate attacher
- **WHEN** `Attachers` contains two attachers whose `Name()` is `nfs`
- **THEN** `node.New` returns an error naming `nfs`

### Requirement: Host adapters

`*mounter.Mounter` SHALL satisfy `node.Mounter`. `node.HostFilesystem(*filesystem.Filesystem)`
SHALL return a `node.Filesystem` whose `PathExists` is `filesystem.PathExists` and whose `IsDir`
uses `os.Lstat` (a symlink is not a directory); every other method forwards to the wrapped
`Filesystem`.

#### Scenario: IsDir on a file and a directory
- **WHEN** `IsDir` is called on a regular file and on a directory in `t.TempDir()`
- **THEN** it returns false for the file and true for the directory

#### Scenario: Compile-time conformance
- **WHEN** the package builds
- **THEN** `var _ node.Mounter = (*mounter.Mounter)(nil)` compiles

### Requirement: Identity of node RPCs delegated to base

`NodeGetCapabilities` and `NodeGetInfo` SHALL return exactly what `Base` returns for the same
request.

#### Scenario: Capabilities from base
- **WHEN** `Base` was built with `NodeDefaults` = `node.FileCapabilities()` and `--csi-version` 1.5.0
- **THEN** `NodeGetCapabilities` lists `STAGE_UNSTAGE_VOLUME`, `GET_VOLUME_STATS`, `SINGLE_NODE_MULTI_WRITER` in that order

### Requirement: File driver capability defaults

`node.FileCapabilities()` SHALL return a new `base.GatedCapabilities` with `Always`
`[STAGE_UNSTAGE_VOLUME, GET_VOLUME_STATS]` and one gate `>=1.5.0` adding
`SINGLE_NODE_MULTI_WRITER` (no `EXPAND_VOLUME`, no `VOLUME_CONDITION`, no `VOLUME_MOUNT_GROUP`).
Ported from `src/driver/controller-client-common/index.js` constructor.

#### Scenario: Gating
- **WHEN** the result is resolved for 1.4.0 and for 1.5.0
- **THEN** 1.4.0 gives the two `Always` names and 1.5.0 adds `SINGLE_NODE_MULTI_WRITER`

#### Scenario: Fresh value
- **WHEN** a caller appends to the `Always` slice of one result
- **THEN** a second call still returns exactly the two names

### Requirement: Stage argument validation

`NodeStageVolume` SHALL return `INVALID_ARGUMENT` with, in this order: `missing volume_id` for
an empty `volume_id`, `missing staging_target_path` for an empty `staging_target_path`,
`missing capability` for a nil `volume_capability`. No command runs before these checks pass.
Ported from `src/driver/index.js` `NodeStageVolume` (lines 744–758).

#### Scenario: Missing staging path
- **WHEN** `NodeStageVolume` has `volume_id` `v1` and an empty `staging_target_path`
- **THEN** it returns `INVALID_ARGUMENT` `missing staging_target_path` and the strict `command.Fake` saw no call

#### Scenario: Missing capability
- **WHEN** `NodeStageVolume` has `volume_id` and `staging_target_path` but no `volume_capability`
- **THEN** it returns `INVALID_ARGUMENT` `missing capability`

### Requirement: Volume context resolution

Stage and Publish SHALL use the request's `volume_context`. When it is empty and
`Base.VolumeContextDriver()` is non-empty, they SHALL use `Base.DerivedVolumeContext(volume_id)`
instead; a lookup error is returned wrapped (`INTERNAL`). A nil result leaves the context empty.
Tarn addition: upstream POSIX code never derives the context.

#### Scenario: Derived from memory under csi-sanity
- **WHEN** `CSI_SANITY=1`, the cache holds `{node_attach_driver: hostpath, path: /data/v1}` for `v1` and `NodeStageVolume` for `v1` has an empty `volume_context`
- **THEN** the hostpath attacher stages `/data/v1`

#### Scenario: No derivation source
- **WHEN** no volume context driver is selected and the request's `volume_context` is empty
- **THEN** `NodeStageVolume` returns `INVALID_ARGUMENT` `unknown/unsupported node_attach_driver: undefined`

### Requirement: Stage mount flag assembly

For a mount capability, Stage SHALL build the flags in this order on a copy (the request is never
modified): `volume_capability.mount.mount_flags`; config `node.mount.mount_flags` split on `,`;
normalised secret `mount_flags` split on `,`; `defaults` (`mounter.DefaultMountFlags`). Empty or
absent string values add nothing. Ported from `src/driver/index.js` `NodeStageVolume` (783–810).

#### Scenario: Precedence
- **WHEN** the capability has `[vers=4.1]`, `node.mount.mount_flags` is `noatime,nfsvers=4` and `node_stage_secrets` is `{mount_flags: "soft"}`
- **THEN** the flags are `vers=4.1,noatime,nfsvers=4,soft,defaults` and the request's `mount_flags` slice still has one element

#### Scenario: Prefixed secret key
- **WHEN** `volume_context.provisioner_driver` is `nfs-client` and the secrets are `{"democratic-csi.org/nfs-client/mount_flags": "hard"}`
- **THEN** `hard` is added (secrets go through `Base.NormalizedParameters` with the context's driver and instance id)

### Requirement: Stage mount flag config type

A `node.mount.mount_flags` value that is present and neither a string, null, false nor 0 SHALL
fail Stage with `INTERNAL` `node.mount.mount_flags: want a string`, where upstream fails with a
`TypeError` (`split is not a function`).

#### Scenario: Numeric config value
- **WHEN** `node.mount.mount_flags` is the number 42 (JSON-coerced) and a mount capability is staged
- **THEN** `NodeStageVolume` returns `INTERNAL` with message `node.mount.mount_flags: want a string`

### Requirement: Volume mount group

Stage SHALL read `volume_capability.mount.volume_mount_group` only for a mount capability, only
when `--csi-version` satisfies `>=1.5.0` and `Base.HasNodeCapability("VOLUME_MOUNT_GROUP")`.
Publish SHALL ignore it. Ported from `src/driver/index.js` `NodeStageVolume` (812–819) and
`NodePublishVolume` (3078–3085).

#### Scenario: Gated off by version
- **WHEN** `--csi-version` is 1.4.0, `service.node.capabilities.rpc` lists `VOLUME_MOUNT_GROUP` and an smb volume is staged with `volume_mount_group` `2000`
- **THEN** the mount options contain no `gid=2000`

#### Scenario: Gated off by capability
- **WHEN** `--csi-version` is 1.5.0, the node capabilities are the file defaults and an smb volume is staged with `volume_mount_group` `2000`
- **THEN** the mount options contain no `gid=2000`

### Requirement: Stage capability assertion

Stage SHALL call `AssertCapabilities([capability], nodeAttachDriver)` after flag assembly, with
`nodeAttachDriver` set only when `volume_context.provisioner_driver` is `node-manual` (else
`""`). A failure returns `INVALID_ARGUMENT` `invalid capability: <reason>` before any command.
Ported from `src/driver/index.js` `NodeStageVolume` (822–838).

#### Scenario: Rejected capability
- **WHEN** `AssertCapabilities` returns `(false, "invalid access_type block")`
- **THEN** `NodeStageVolume` returns `INVALID_ARGUMENT` `invalid capability: invalid access_type block` and no command ran

#### Scenario: node-manual passes the attach driver
- **WHEN** `provisioner_driver` is `node-manual` and `node_attach_driver` is `nfs`
- **THEN** `AssertCapabilities` receives `nfs`

### Requirement: Staging directory

After the assertion, Stage SHALL create a missing `staging_target_path` with
`mkdir -p -m 0750 <staging_target_path>`, before the attacher is looked up, so an unknown
`node_attach_driver` still leaves the directory, as upstream. Ported from `src/driver/index.js`
`NodeStageVolume` (843–846).

#### Scenario: Unknown attach driver after mkdir
- **WHEN** the staging path does not exist and `node_attach_driver` is `iscsi` (not registered)
- **THEN** the Fake saw `mkdir -p -m 0750 <staging>` and the RPC returns `INVALID_ARGUMENT` `unknown/unsupported node_attach_driver: iscsi`

#### Scenario: Existing staging directory
- **WHEN** the staging path already exists
- **THEN** no `mkdir` runs

### Requirement: Stage mount access

For a mount capability (or no access type), after the attacher returns a device, Stage SHALL
default an empty fs type to the attacher's, run `findmnt` for the device at the staging path and,
only when not mounted, run `mount -t <MountFsType(fs)> -o <flags joined by ,> <device> <staging>`.
Ported from `src/driver/index.js` `NodeStageVolume` (1609–1678).

#### Scenario: First stage mounts
- **WHEN** an nfs volume (`server` `10.0.0.1`, `share` `/export/v1`) is staged with no fs type and no flags
- **THEN** the Fake sees `mount -t nfs -o defaults 10.0.0.1:/export/v1 <staging>` and the response is empty

#### Scenario: Idempotent repeat
- **WHEN** `findmnt --source 10.0.0.1:/export/v1 --mountpoint <staging>` reports a mount
- **THEN** no `mount` runs and the RPC succeeds

### Requirement: Stage fs-type mount flags

Just before the stage `mount`, Stage SHALL append `gid=<volume_mount_group>` when a group is set
and the fs type is `exfat`, `ntfs` or `vfat`, then `nouuid` when the fs type is `xfs`, and SHALL
mount `ntfs` as `ntfs3`. Ported from `src/driver/index.js` `NodeStageVolume` (1649–1671).

#### Scenario: xfs fs type requested
- **WHEN** an nfs volume is staged with `fs_type` `xfs` (accepted by the asserter)
- **THEN** the mount argv is `mount -t xfs -o defaults,nouuid <device> <staging>`

### Requirement: Stage block access

For a block capability, Stage SHALL run `findmnt` for source `dev` at `<staging>/block_device`;
when not mounted it SHALL ensure the staging directory (`mkdir -p -m 0750`), `touch` a missing
`<staging>/block_device` and run `mount --bind -o defaults <device> <staging>/block_device`.
Ported from `src/driver/index.js` `NodeStageVolume` (1739–1762).

#### Scenario: Block stage of an nfs device
- **WHEN** an nfs volume is staged with a block capability and nothing is mounted
- **THEN** the Fake sees `touch <staging>/block_device` then `mount --bind -o defaults 10.0.0.1:/export/v1 <staging>/block_device`

### Requirement: Unstage argument validation

`NodeUnstageVolume` SHALL return `INVALID_ARGUMENT` `missing volume_id` or
`missing staging_target_path` for empty fields, before any command. Ported from
`src/driver/index.js` `NodeUnstageVolume` (2528–2538).

#### Scenario: Missing volume id
- **WHEN** `NodeUnstageVolume` has an empty `volume_id`
- **THEN** it returns `INVALID_ARGUMENT` `missing volume_id`

### Requirement: Unstage detection

Unstage SHALL check `<staging>/block_device` with `PathIsMounted`; if mounted, the volume is
block and the unmount path is `<staging>/block_device` (its `GetBlockDevice` is read first).
Else, if the staging path is mounted and `IsBlockDevice(GetMountPointDevice(staging))`, the
volume is block-backed. Ported from `src/driver/index.js` `NodeUnstageVolume` (2551–2588).

#### Scenario: NFS staging is not block
- **WHEN** `<staging>/block_device` is not mounted and the staging mount source is `10.0.0.1:/export/v1`
- **THEN** no `lsblk` runs and unstage unmounts `<staging>`

### Requirement: Unstage stale mount

When `PathIsMounted(<staging>/block_device)` times out, Unstage SHALL log warn
`detected stale mount, attempting to force unmount: <staging>`, run
`umount --force --lazy <staging>`, treat the volume as not block and continue. Other errors are
returned. Ported from `src/driver/index.js` `NodeUnstageVolume` (2551–2571).

#### Scenario: Stale NFS staging
- **WHEN** the first `findmnt` times out and the later `findmnt --mountpoint <staging>` reports nothing
- **THEN** the warn line is logged, `umount --force --lazy <staging>` ran and the RPC succeeds

### Requirement: Unstage unmount and cleanup

Unstage SHALL `UmountWithFallback` the unmount path when it is mounted; for block access then
`rm <staging>/block_device` if it exists (up to 30 attempts, ≥1 s each, retried only on stderr
`busy`); then `rmdir <staging>` if it exists (same retry). Already-gone paths succeed. Ported from
`src/driver/index.js` `NodeUnstageVolume` (2590–2632, 2782–2821).

#### Scenario: Mounted nfs staging
- **WHEN** the staging path is an nfs mount
- **THEN** the Fake sees `umount <staging>` then `rmdir <staging>` and the RPC succeeds

#### Scenario: Already unstaged
- **WHEN** nothing is mounted and the staging path does not exist
- **THEN** only `findmnt` calls run and the RPC succeeds

#### Scenario: rmdir busy retry
- **WHEN** `rmdir <staging>` fails twice with stderr `Device or resource busy` and then succeeds (under `testing/synctest`)
- **THEN** it ran three times at least one second apart and the RPC succeeds

### Requirement: Unstage block detach hook

For a block or block-backed volume, after unmounting, Unstage SHALL resolve the real devices
(device-mapper slaves, else the device) and call `Detachers[tran]` for each until one reports it
handled all paths; devices with no detacher are left alone. With no detachers registered nothing
beyond `GetBlockDevice` runs. Ported from `src/driver/index.js` `NodeUnstageVolume` (2634–2780).

#### Scenario: No detachers
- **WHEN** a block volume is unstaged and `Detachers` is empty
- **THEN** no device-mapper lookup runs and the RPC succeeds after `rm` and `rmdir`

### Requirement: Publish argument validation

`NodePublishVolume` SHALL return `INVALID_ARGUMENT` `missing volume_id`, `missing target_path` or
`missing capability` (in that order) and `unknown/unsupported node_attach_driver: <x>` for a
driver with no registered attacher. It does not call `AssertCapabilities`. Ported from
`src/driver/index.js` `NodePublishVolume` (3053–3065, 3195–3199).

#### Scenario: Unknown attach driver
- **WHEN** `NodePublishVolume` has `node_attach_driver` `foo`
- **THEN** it returns `INVALID_ARGUMENT` `unknown/unsupported node_attach_driver: foo` and no command ran

### Requirement: Publish target preparation

For a mount capability Publish SHALL create a missing target with `mkdir -p -m 0750 <target>`.
For block it SHALL run `dirname <target>`, create a missing parent with `mkdir -p -m 0750`, and
`touch` a missing target. Ported from `src/driver/index.js` `NodePublishVolume` (3110–3132).

#### Scenario: Block target file
- **WHEN** a block volume is published to `<dir>/pods/p1/dev/v1` whose parent does not exist
- **THEN** the Fake sees `dirname`, `mkdir -p -m 0750 <dir>/pods/p1/dev` and `touch <dir>/pods/p1/dev/v1`

### Requirement: Publish requires staging

An empty `staging_target_path` SHALL fail Publish with `FAILED_PRECONDITION`
`only staged configurations are valid` after target preparation. An unmounted staging path
(`<staging>/block_device` for block) fails with `FAILED_PRECONDITION`
`staging path is not mounted: <path>`. Ported from `src/driver/index.js` `NodePublishVolume`
(3141–3158, 3190–3194).

#### Scenario: Not staged
- **WHEN** `PathIsMounted(<staging>)` is false
- **THEN** Publish returns `FAILED_PRECONDITION` `staging path is not mounted: <staging>`

#### Scenario: No staging path
- **WHEN** `staging_target_path` is empty for an nfs volume
- **THEN** Publish returns `FAILED_PRECONDITION` `only staged configurations are valid`

### Requirement: Publish bind mount

When the target is not mounted, Publish SHALL run `mount --bind -o <flags> <source> <target>`
with source `<staging>` (block: `<staging>/block_device`) and flags `BindMountFlags(capability
mount_flags, readonly)`: capability flags, `defaults`, then `ro` if read-only. Ported from
`src/driver/index.js` `NodePublishVolume` (3074–3094, 3160–3166).

#### Scenario: Read-only publish
- **WHEN** an nfs volume with capability flags `[noatime]` is published read-only
- **THEN** the Fake sees `mount --bind -o noatime,defaults,ro <staging> <target>`

#### Scenario: Block publish
- **WHEN** a staged block volume is published read-write
- **THEN** the Fake sees `mount --bind -o defaults <staging>/block_device <target>`

### Requirement: Publish idempotency

When the target is already mounted, Publish SHALL compare sources: `dev` for block, else
`GetMountPointDevice(<staging>)`, checked with `DeviceIsMountedAtPath(source, target)`. A match
succeeds without mounting; a mismatch is `FAILED_PRECONDITION`
`it appears <source> is already mounted at <target>, should be <staging path>`. Ported from
`src/driver/index.js` `NodePublishVolume` (3167–3185).

#### Scenario: Repeat publish
- **WHEN** the target is mounted from `10.0.0.1:/export/v1`, the staging source
- **THEN** no `mount` runs and the RPC succeeds

#### Scenario: Wrong source
- **WHEN** the target is mounted but `findmnt --source 10.0.0.1:/export/v1 --mountpoint <target>` finds nothing
- **THEN** Publish returns `FAILED_PRECONDITION` `it appears 10.0.0.1:/export/v1 is already mounted at <target>, should be <staging>`

### Requirement: Unpublish

`NodeUnpublishVolume` SHALL validate `missing volume_id` and `missing target_path`
(`INVALID_ARGUMENT`), `UmountWithFallback` a mounted target, then remove an existing target:
a directory (lstat) with `rmdir` (30 attempts, retried on `busy`), anything else with
`rm <target>` (30 attempts, retried on any error), ≥1 s each. Ported from `src/driver/index.js`
`NodeUnpublishVolume` (3373–3478).

#### Scenario: Mounted directory target
- **WHEN** the target directory is a bind mount
- **THEN** the Fake sees `umount <target>` then `rmdir <target>`

#### Scenario: Block file target
- **WHEN** the target is an unmounted regular file
- **THEN** the Fake sees `rm <target>`

#### Scenario: Already gone
- **WHEN** the target is not mounted and does not exist
- **THEN** the RPC succeeds after only `findmnt`

### Requirement: Unpublish stale mount

When `PathIsMounted(<target>)` times out, Unpublish SHALL log warn
`detected stale mount, attempting to force unmount: <target>`, run
`umount --force --lazy <target>`, assume it is unmounted and continue with removal. Ported from
`src/driver/index.js` `NodeUnpublishVolume` (3386–3404).

#### Scenario: Stale target
- **WHEN** the `findmnt` for the target times out
- **THEN** the warn line is logged, `umount --force --lazy <target>` ran and `rmdir <target>` follows

### Requirement: Volume stats validation and condition

`NodeGetVolumeStats` SHALL return `INVALID_ARGUMENT` `missing volume_id` or `missing volume_path`.
The response SHALL never carry `volume_condition`: CSI spec v1.14.0 defines neither
`VolumeCondition` nor `VOLUME_CONDITION`, so upstream's `{abnormal: false, message: "OK"}` (CSI
≥ 1.3.0) cannot be sent. Ported from `src/driver/index.js` `NodeGetVolumeStats` (3542–3564).

#### Scenario: No volume condition
- **WHEN** the node capabilities are the file defaults
- **THEN** the response has no `volume_condition`

### Requirement: Volume stats for mounts

If neither `<volume_path>` nor `<volume_path>/block_device` is a bind-mounted block device, Stats
SHALL return `NOT_FOUND` `nothing mounted at path: <volume_path>` when unmounted, else usage
`BYTES` (avail, size, used from `findmnt` `avail,size,used`) plus `INODES` (`df -i`) only when
inodes total > 0; inode errors are logged at debug `failed to retrieve inode info` and ignored.
Ported from `src/driver/index.js` `NodeGetVolumeStats` (3566–3615).

#### Scenario: NFS usage with inodes
- **WHEN** findmnt reports avail 600, size 1000, used 400 and `df -i` reports total 50, used 10, free 40
- **THEN** usage is `[{available 600, total 1000, used 400, BYTES}, {available 40, total 50, used 10, INODES}]`

#### Scenario: Inode failure
- **WHEN** `df -i` fails
- **THEN** usage has only the `BYTES` entry and the RPC succeeds

#### Scenario: Not mounted
- **WHEN** the volume path is not a mount point
- **THEN** the RPC returns `NOT_FOUND` `nothing mounted at path: <volume_path>`

### Requirement: Volume stats for block

If `<volume_path>` or `<volume_path>/block_device` is a bind-mounted block device, Stats SHALL
use `<volume_path>/block_device`: missing → `NOT_FOUND` `nothing mounted at path: <it>`, else
usage `[{total: lsblk size, BYTES}]`. Ported from `src/driver/index.js` `NodeGetVolumeStats`
(3568–3577, 3616–3631).

#### Scenario: Staged block volume
- **WHEN** `<volume_path>/block_device` is a devtmpfs bind of a 1073741824-byte device
- **THEN** usage is `[{total 1073741824, BYTES}]`

### Requirement: Expand validation and device lookup

`NodeExpandVolume` SHALL return `INVALID_ARGUMENT` `missing volume_id` or `missing volume_path`,
choose the device path like Stats, then run `GetMountPointDevice`, `DeviceIsFormatted`,
`IsBlockDevice`; a command exit code 1 from these is `NOT_FOUND`
`volume_path <volume_path> is not currently mounted`, other errors are ignored. Ported from
`src/driver/index.js` `NodeExpandVolume` (3758–3798).

#### Scenario: Not mounted
- **WHEN** `findmnt --mountpoint <volume_path>` exits 1
- **THEN** the RPC returns `NOT_FOUND` `volume_path <volume_path> is not currently mounted`

### Requirement: Expand of non-block mounts

When the device is not a block device, Expand SHALL return `capacity_bytes` = the `findmnt` `size`
of the device path, with no sleep, rescan or filesystem resize. Ported from `src/driver/index.js`
`NodeExpandVolume` (3877–3882).

#### Scenario: Detection strategy blkid on nfs
- **WHEN** the mount source is `10.0.0.1:/export/v1`, `blkid` exits 2 and findmnt size is 2147483648
- **THEN** `capacity_bytes` is 2147483648 and no `resize2fs`, `xfs_growfs` or rescan ran

### Requirement: Expand of block-backed mounts

For a block device Expand SHALL rescan device-mapper slaves then the device (NVMe namespaces via
`NamespaceRescanner` when set), wait 2 s (honouring ctx), and for a formatted mount grow ext3/ext4/
ext4dev on the device, btrfs/xfs on the path when findmnt shows btrfs/xfs, skip exfat/ntfs/vfat,
else `FAILED_PRECONDITION` `unsupported/unknown filesystem <fs>`. Ported from
`src/driver/index.js` `NodeExpandVolume` (3800–3870).

#### Scenario: ext4 hostpath on a disk
- **WHEN** the device is `/dev/sdb1`, formatted ext4, access mount (under `testing/synctest`)
- **THEN** `resize2fs /dev/sdb1` runs after a 2 s wait and `capacity_bytes` is the findmnt size

#### Scenario: Unsupported filesystem
- **WHEN** blkid reports type `zfs_member`
- **THEN** the RPC returns `FAILED_PRECONDITION` `unsupported/unknown filesystem zfs_member`

### Requirement: Expand capacity of unformatted or block volumes

When the device is a block device but unformatted or the access is block, Expand SHALL return
`capacity_bytes` = the `lsblk` size of the device. Ported from `src/driver/index.js`
`NodeExpandVolume` (3871–3876).

#### Scenario: Block access
- **WHEN** `<volume_path>/block_device` is a bind-mounted 4294967296-byte device
- **THEN** `capacity_bytes` is 4294967296 and no filesystem resize runs

### Requirement: Retry helper

Busy and rm retries SHALL follow upstream `GeneralUtils.retry`: stop on success, on the last
attempt, or when the retry condition is false; pad each failed attempt to the minimum duration;
return the last error. Context cancellation ends the wait with a wrapped `ctx.Err()`. Ported from
`src/utils/general.js` `retry`.

#### Scenario: Non-matching error
- **WHEN** `rmdir` fails with stderr `Directory not empty`
- **THEN** it runs once and the error is returned (`INTERNAL`)

#### Scenario: Cancelled wait
- **WHEN** the context is cancelled during the wait after a busy failure
- **THEN** the RPC returns an error wrapping `context.Canceled`

### Requirement: Secrets never logged

The service SHALL never log `secrets`, normalised secrets or assembled mount flags, and its
errors SHALL not contain them. Command logging stays with the mounter (password redacted).

#### Scenario: Captured logs
- **WHEN** an smb volume is staged with secrets `{mount_flags: "username=u1,password=s3cr3t"}` and both service and mounter log to one captured handler
- **THEN** no record contains `s3cr3t`

### Requirement: No unsupported OS branches

The service SHALL be portable (no build tags) and run unchanged on darwin with fakes. Windows and
csi-proxy branches, including the `bypass` attach driver, are not implemented here.

#### Scenario: Darwin gate
- **WHEN** `go test -race ./internal/node/...` runs on macOS
- **THEN** every unit test passes without root, network or real tools

### Requirement: Host adapters for block attachers

`node.Filesystem` SHALL also declare `Realpath`, `FormatDevice` and `CheckFilesystem`, with the
signatures of `*filesystem.Filesystem`. `HostFilesystem` and `nodetest.Host` SHALL satisfy it.

#### Scenario: Filesystem adapters compile
- **WHEN** the package builds
- **THEN** compile-time assertions hold for `HostFilesystem(...)` and `*nodetest.Host` as `node.Filesystem`

#### Scenario: nodetest defaults
- **WHEN** a `nodetest.Host` is asked for `GetBlockDevicePartitionCount`, `DeviceIsIscsi`, `GetAllDeviceMapperSlaveDevices` or `GetDeviceHolders`
- **THEN** it returns 0, false, an empty list and an empty list, without error

### Requirement: Partition adapters for block attachers

`node.Filesystem` SHALL also declare `GetBlockDevicePartitionCount`, `GetBlockDeviceLastPartition`,
`GetBlockDeviceLargestPartition`, `PartitionDeviceWindows` and `ExpandPartition`, with the
signatures of `*filesystem.Filesystem`. `HostFilesystem` and `nodetest.Host` SHALL satisfy them.

#### Scenario: nodetest has no partitions
- **WHEN** a `nodetest.Host` is asked for `GetBlockDevicePartitionCount("/dev/sdb")`
- **THEN** it returns 0 and no error

### Requirement: Device-mapper and transport adapters for block attachers

`node.Filesystem` SHALL also declare `GetAllDeviceMapperSlaveDevices`,
`GetDeviceMapperDeviceFromSlaves`, `DeviceIsIscsi`, `GetBlockDeviceParent` and `GetDeviceHolders`,
with the signatures of `*filesystem.Filesystem`. `HostFilesystem` and `nodetest.Host` SHALL satisfy
them.

#### Scenario: nodetest has no dm devices or holders
- **WHEN** a `nodetest.Host` is asked for `GetAllDeviceMapperSlaveDevices` or `GetDeviceHolders("/dev/sdb")`
- **THEN** both return an empty list and no error

### Requirement: Mounter adapters for block attachers

`node.Mounter` SHALL also declare `DeviceIsMounted` and `ListMounts`. `*mounter.Mounter` and
`nodetest.Host` SHALL satisfy it.

#### Scenario: Mounter adapters compile
- **WHEN** the package builds
- **THEN** compile-time assertions hold for `*mounter.Mounter` and `*nodetest.Host` as `node.Mounter`

#### Scenario: nodetest mount table
- **WHEN** a `nodetest.Host` has one mount and `ListMounts` is called
- **THEN** it returns that mount's source and target

### Requirement: Block-device stage fs type and partitions

When an attacher returns `BlockDevice: true` for mount access, Stage SHALL default an empty fs type
to `ext4`. If `GetBlockDevicePartitionCount(device)` is above 0, the device becomes
`GetBlockDeviceLastPartition(device)`, and `ExpandPartition` SHALL run on it. Ported from
`src/driver/index.js` `NodeStageVolume` (1503–1532).

#### Scenario: Device with a partition
- **WHEN** `/dev/sdb` has partitions and the last one is `/dev/sdb2`
- **THEN** `growpart /dev/sdb 2` runs (through `ExpandPartition`) and later steps use `/dev/sdb2`

### Requirement: Block-device stage ntfs partitioning

For fs type `ntfs` on a device without partitions, Stage SHALL run `PartitionDeviceWindows(device)`
and use `GetBlockDeviceLargestPartition(device)`. Ported from `src/driver/index.js`
`NodeStageVolume` (1534–1556; `ntfs_partition_label` is always `gpt`).

#### Scenario: Fresh ntfs volume
- **WHEN** an unpartitioned `/dev/sdb` is staged with fs type `ntfs`
- **THEN** the gpt partitioning runs, the largest partition is formatted with `mkfs.ntfs`, and it is mounted with `-t ntfs3`

### Requirement: Format on first use

If `IsBlockDevice(device)` and `DeviceIsFormatted` is false, Stage SHALL run
`FormatDevice(device, fs, FormatOptions(fs, node.format.<fs>.customOptions))`. A missing or
non-list option is an empty list, and list items are converted to strings. The fs type then becomes
`GetDeviceFilesystemInfo(device)["type"]`. Ported from `NodeStageVolume` (1558–1586).

#### Scenario: Custom ext4 options
- **WHEN** config has `node.format.ext4.customOptions: ["-E", "nodiscard"]` and `/dev/sdb` is unformatted
- **THEN** the Fake sees `mkfs.ext4 -m 0 -E nodiscard /dev/sdb`

#### Scenario: Already formatted
- **WHEN** `/dev/sdb` already carries xfs and the requested fs type is empty
- **THEN** no `mkfs` runs and the mount uses `-t xfs` with `nouuid`

### Requirement: Filesystem check before mount

If the device is a block device not yet mounted at staging and
`node.mount.checkFilesystem.<fs>.enabled` is truthy (as JavaScript judges it), Stage SHALL run
`CheckFilesystem(device, fs, customOptions, customFilesystemOptions)` from that entry, with missing
lists as empty. Ported from `NodeStageVolume` (1588–1605).

#### Scenario: fsck enabled for ext4
- **WHEN** `node.mount.checkFilesystem.ext4.enabled: true` and the device is not mounted
- **THEN** `fsck /dev/sdb -- -f -p` runs before `mount`

#### Scenario: fsck disabled
- **WHEN** no `checkFilesystem` entry exists for the fs type
- **THEN** no check runs

### Requirement: Block-device mount

If the device is not mounted at staging, Stage SHALL first run `ExpandFilesystem(device, fs)` for
`exfat`, `ntfs` or `vfat` when the device is a block device. It SHALL then mount with the existing
fs-type flags (`gid=`, `nouuid`, `ntfs3`). Ported from `NodeStageVolume` (1630–1678).

#### Scenario: vfat grown before mount
- **WHEN** a formatted vfat block device is not mounted
- **THEN** `ExpandFilesystem` for vfat runs before `mount -t vfat`

### Requirement: Grow after block-device mount

After the mount step, whether or not it mounted, Stage SHALL grow a block device's filesystem:
`ext3`/`ext4`/`ext4dev` on the device, `btrfs`/`xfs` on the staging path, nothing for FAT/ntfs.
Any other type SHALL return `FAILED_PRECONDITION` `unsupported/unknown filesystem <fs>`. Ported
from `NodeStageVolume` (1680–1736).

#### Scenario: ext4 grown after mount
- **WHEN** `/dev/sdb` is ext4
- **THEN** `resize2fs /dev/sdb` runs after `mount`

#### Scenario: xfs grown on the path
- **WHEN** `/dev/sdb` is xfs
- **THEN** `xfs_growfs <staging>` runs after `mount`

### Requirement: resize2fs superblock recovery

If the ext grow fails with exit 1, stdout containing `find valid filesystem superblock` and stderr
containing `checksum does not match superblock`, Stage SHALL log warn `successful mount,
unsuccessful fs resize: attempting abnormal umount/mount/resize2fs to clear things up <staging>
(<device>)`, then `umount <staging>`, mount again with `-t <fs>` and the same flags, and grow again.
Ported from `NodeStageVolume` (1688–1714).

#### Scenario: Checksum mismatch recovered
- **WHEN** the first `resize2fs /dev/sdb` fails with that output and the second succeeds
- **THEN** the warn line is logged, `umount <staging>` and a second `mount -t ext4` ran, and the RPC succeeds

#### Scenario: Other resize error
- **WHEN** `resize2fs` exits 1 with any other output
- **THEN** the error is returned and no `umount` runs
