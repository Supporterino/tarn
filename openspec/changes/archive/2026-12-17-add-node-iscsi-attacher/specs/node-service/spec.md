## ADDED Requirements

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
