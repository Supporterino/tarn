# filesystem Specification

## Purpose

TBD - created by archiving change port-mounter-filesystem. Update Purpose after archive.

## Requirements

### Requirement: Filesystem construction and command execution

`filesystem.New(Options) *Filesystem` SHALL run every tool through `Options.Runner` as argv (never a shell), set `Cmd.Sudo` from `Options.Sudo`, and set `Cmd.Timeout` to `Options.Timeout` when it is greater than zero, else to `-1` (no bound). Ported from `src/utils/filesystem.js` `Filesystem` constructor and `exec` (timeout left unset upstream; `FILESYSTEM_DEFAULT_TIMEOUT` per `docs/compatibility.md`).

#### Scenario: No timeout by default

- **WHEN** `New(Options{Runner: fake})` runs `Realpath(ctx, "/dev/sdb")`
- **THEN** the fake receives argv `["realpath", "/dev/sdb"]` with `Cmd.Timeout == -1` and `Cmd.Sudo == false`

#### Scenario: FILESYSTEM_DEFAULT_TIMEOUT applied

- **WHEN** `New(Options{Runner: fake, Timeout: 5*time.Second, Sudo: true})` runs `Realpath(ctx, "/dev/sdb")`
- **THEN** the fake receives `Cmd.Timeout == 5s` and `Cmd.Sudo == true`

### Requirement: Filesystem command logging

Before each command the `Filesystem` SHALL log at info level `executing filesystem command: <name> <args joined by spaces>` through `Options.Logger` (nil discards). Errors SHALL wrap the runner error with `%w` so `errors.As(err, *command.ExitError)` works, and SHALL name the program but never stdin contents. Ported from `src/utils/filesystem.js` `exec`.

#### Scenario: Command logged and error unwrappable

- **WHEN** `Mkdir(ctx, "/stage/x", []string{"-p"})` runs and the fake returns exit code 1 with stderr `mkdir failed`
- **THEN** the log contains `executing filesystem command: mkdir -p /stage/x`, the returned error satisfies `errors.As` for `*command.ExitError` with `Result.ExitCode == 1`, and its text contains `mkdir failed (exit code 1)`

### Requirement: Host constructor and platform stubs

`filesystem.NewHost(logger, timeouts command.Timeouts, lookupEnv)` SHALL on Linux return a `Filesystem` over `command.Local`, `/dev` and `/sys`, with `Timeout = timeouts.Filesystem` and the strategy from `DetectionStrategyFromEnv`. On other OSes it, the default `/dev`/`/sys` access and the default sysfs writer SHALL return `errors.ErrUnsupported`. Linux code lives in `_linux.go`, stubs in `_other.go`.

#### Scenario: Unsupported off Linux

- **WHEN** `NewHost(nil, command.Timeouts{}, os.LookupEnv)` is called on darwin
- **THEN** it returns a nil `*Filesystem` and an error for which `errors.Is(err, errors.ErrUnsupported)` is true

#### Scenario: Default sysfs writer off Linux

- **WHEN** `New(Options{Runner: fake})` on darwin calls `RescanDevice` for a non-dm device whose rescan file exists in an injected `Options.Sys` but `Options.WriteSys` is nil
- **THEN** the error satisfies `errors.Is(err, errors.ErrUnsupported)`

### Requirement: Realpath

`Realpath(ctx, path) (string, error)` SHALL run `realpath <path>` and return stdout with surrounding whitespace trimmed; a non-zero exit SHALL be an error. Ported from `src/utils/filesystem.js` `realpath`.

#### Scenario: Symlink resolved

- **WHEN** `Realpath(ctx, "/dev/disk/by-path/ip-1")` runs and the fake prints `/dev/sdc\n`
- **THEN** it returns `/dev/sdc` and a nil error

#### Scenario: Missing path

- **WHEN** the fake exits 1 with stderr `realpath: /x: No such file or directory`
- **THEN** `Realpath` returns an error wrapping `*command.ExitError`

### Requirement: Path existence and symlink checks

`PathExists(path) (bool, error)` SHALL stat `path`: success → true, "does not exist" (`fs.ErrNotExist`) → false with nil error, any other error → returned. `IsSymbolicLink(path) (bool, error)` SHALL report whether `lstat` shows a symlink. Ported from `src/utils/filesystem.js` `pathExists` (the Windows `UNKNOWN` retry is dropped) and `isSymbolicLink`.

#### Scenario: Existing and missing paths

- **WHEN** `PathExists` is called on a file in `t.TempDir()` and on `t.TempDir()+"/missing"`
- **THEN** it returns `(true, nil)` and `(false, nil)`

#### Scenario: Symlink detection

- **WHEN** `IsSymbolicLink` is called on a symlink and on a regular file in `t.TempDir()`
- **THEN** it returns `true` and `false` respectively, both with a nil error

### Requirement: Path helper commands

The `Filesystem` SHALL provide `Symlink(ctx, target, link, opts)` → `ln -s <opts…> <target> <link>`, `Rm(ctx, opts)` → `rm <opts…>`, `Touch(ctx, path, opts)` → `touch <opts…> <path>`, `Dirname(ctx, path)` → `dirname <path>` returning trimmed stdout, `Mkdir(ctx, path, opts)` → `mkdir <opts…> <path>` and `Rmdir(ctx, path, opts)` → `rmdir <opts…> <path>`. Ported from the same-named methods in `src/utils/filesystem.js`.

#### Scenario: Helper argv

- **WHEN** `Symlink(ctx, "/dev/sdb", "/stage/block_device", nil)`, `Mkdir(ctx, "/stage/x", []string{"-p"})` and `Rmdir(ctx, "/stage/x", nil)` run
- **THEN** the fake receives `["ln", "-s", "/dev/sdb", "/stage/block_device"]`, `["mkdir", "-p", "/stage/x"]` and `["rmdir", "/stage/x"]` in that order

#### Scenario: Dirname trimmed

- **WHEN** `Dirname(ctx, "/a/b/")` runs and the fake prints `/a\n`
- **THEN** it returns `/a`

### Requirement: lsblk output parsing

`ParseLsblk(data []byte) ([]BlockDevice, error)` SHALL decode `lsblk -J` output into `BlockDevice{Name, KName, Path, MajMin, PKName, Type, Tran, FsType, PtType string; Size int64; Children []BlockDevice}` (`maj:min` → `MajMin`). `size` SHALL be accepted as a JSON number or numeric string; JSON `null` strings SHALL decode as `""`. Invalid JSON SHALL be an error. It is pure and build-tag-free.

#### Scenario: Recorded util-linux output

- **WHEN** `ParseLsblk` reads `testdata/lsblk-abJO-sdb.json` (recorded tree output of a disk `sdb` with partitions `sdb1`, `sdb2`)
- **THEN** it returns one device with `KName "sdb"`, `Type "disk"`, a non-empty `PtType`, a byte `Size`, and two children of `Type "part"` whose `PKName` is `sdb`

#### Scenario: Size as string and null fields

- **WHEN** `ParseLsblk` reads `{"blockdevices":[{"name":"loop0","kname":"loop0","path":"/dev/loop0","size":"1048576","fstype":null,"pkname":null,"type":"loop"}]}`
- **THEN** it returns `Size 1048576`, `FsType ""` and `PKName ""`

### Requirement: Block device queries

`GetAllBlockDevices(ctx)` SHALL run `lsblk -a -b -l -J -O` and return the parsed list. `GetBlockDevice(ctx, device)` SHALL `Realpath` the device, run `lsblk -a -b -J -O <realpath>`, and return the single entry; any other count SHALL be the error `cannot properly find device: <realpath>`. Ported from `src/utils/filesystem.js` `getAllBlockDevices` and `getBlockDevice`.

#### Scenario: Single device argv

- **WHEN** `GetBlockDevice(ctx, "/dev/disk/by-id/x")` runs, realpath prints `/dev/sdb`, and lsblk prints one device
- **THEN** the fake receives `["realpath", "/dev/disk/by-id/x"]` then `["lsblk", "-a", "-b", "-J", "-O", "/dev/sdb"]` and the device is returned

#### Scenario: Ambiguous result

- **WHEN** lsblk prints `{"blockdevices":[]}`
- **THEN** the error text is `cannot properly find device: /dev/sdb`

### Requirement: Upstream effective IsBlockDevice

`IsBlockDevice(ctx, device)` SHALL return false without commands when `device` does not start with `/` or starts with `//`. Otherwise it SHALL `Realpath` the device and run `GetAllBlockDevices`, and return true exactly when that list is non-empty; errors are returned. This reproduces upstream's effective result (`blockdevices.some(async …)` is always truthy). Ported from `src/utils/filesystem.js` `isBlockDevice`.

#### Scenario: NFS and SMB sources

- **WHEN** `IsBlockDevice` is called with `server:/export` and with `//server/share`
- **THEN** both return `(false, nil)` and the fake receives no call

#### Scenario: Absolute path with devices listed

- **WHEN** `IsBlockDevice(ctx, "/var/lib/kubelet/x/block_device")` runs, realpath prints the same path, and `lsblk -a -b -l -J -O` lists one device `/dev/sda`
- **THEN** it returns `(true, nil)`

#### Scenario: No devices listed

- **WHEN** lsblk prints `{"blockdevices":[]}`
- **THEN** it returns `(false, nil)`

### Requirement: Partition queries

Over `GetBlockDevice` children of `Type "part"`, `GetBlockDeviceLargestPartition` SHALL return the `Path` with the largest `Size` (first wins ties) and `GetBlockDeviceLastPartition` the one with the greatest `MajMin` minor compared as strings (as upstream); both return `""` without children, an error if no child is a part. `GetBlockDevicePartitionCount` counts parts; `GetBlockDeviceHasPartitionTable` is `PtType != ""`. Same-named upstream methods.

#### Scenario: Largest and last partition

- **WHEN** the device has parts `sdb1` (`8:17`, 1 GiB) and `sdb2` (`8:18`, 4 GiB)
- **THEN** largest returns `/dev/sdb2`, last returns `/dev/sdb2`, count returns 2, and has-partition-table returns true for `PtType "gpt"`

#### Scenario: String minor comparison kept

- **WHEN** the device has parts with `MajMin` `259:9` and `259:10`
- **THEN** `GetBlockDeviceLastPartition` returns the path of the `259:9` part

#### Scenario: No children

- **WHEN** the device has no children
- **THEN** largest and last return `("", nil)` and count returns 0

### Requirement: Partitioning with sfdisk

`PartitionDevice(ctx, device, label, partType)` SHALL run `sfdisk <device>` with stdin `label: <label>\n`, then with stdin `type=<partType>\n`; empty values default to `gpt` and `0FC63DAF-8483-4772-8E79-3D69D8477DE4`. `PartitionDeviceWindows(ctx, device)` SHALL require `Type "disk"` (else error `cannot partition device of type: <type>`) and write the MSR + NTFS layout. Ported from `partitionDevice`, `partitionDeviceWindows`.

#### Scenario: DOS NTFS partition

- **WHEN** `PartitionDevice(ctx, "/dev/sdb", "dos", "07")` runs
- **THEN** the fake receives `["sfdisk", "/dev/sdb"]` with stdin `label: dos\n`, then `["sfdisk", "/dev/sdb"]` with stdin `type=07\n`

#### Scenario: Windows layout

- **WHEN** `PartitionDeviceWindows(ctx, "/dev/sdb")` runs on a `disk`
- **THEN** the second sfdisk stdin is `size=16M,type=E3C9E316-0B5C-4DB8-817D-F92DF00215AE\ntype=EBD0A0A2-B9E5-4433-87C0-68B6B72699C7\n` after a first stdin of `label: gpt\n`

#### Scenario: Not a disk

- **WHEN** `GetBlockDevice` reports `Type "part"`
- **THEN** `PartitionDeviceWindows` returns the error `cannot partition device of type: part` and runs no sfdisk

### Requirement: blkid export parsing and filesystem info

`ParseBlkidExport(data []byte) map[string]string` SHALL split trimmed output on newlines, skip empty lines, lowercase the text before the first `=` as key, and take the text between the first and second `=` as value (upstream `split("=")[1]`). `GetDeviceFilesystemInfo(ctx, device)` SHALL run `blkid -p -o export <device>` and return the parsed map. Ported from `src/utils/filesystem.js` `getDeviceFilesystemInfo`.

#### Scenario: Recorded ext4 partition

- **WHEN** `ParseBlkidExport` reads `testdata/blkid-p-o-export-ext4-part.txt` (recorded, contains `TYPE=ext4` and `PART_ENTRY_NUMBER=1`)
- **THEN** the map has `type` = `ext4` and `part_entry_number` = `1`

#### Scenario: Value containing '='

- **WHEN** `ParseBlkidExport([]byte("LABEL=a=b\n"))` is called
- **THEN** it returns `{"label": "a"}`

#### Scenario: blkid argv

- **WHEN** `GetDeviceFilesystemInfo(ctx, "/dev/sdb")` runs
- **THEN** the fake receives `["blkid", "-p", "-o", "export", "/dev/sdb"]`

### Requirement: Filesystem type detection strategy

`DetectionStrategyFromEnv(lookupEnv) string` SHALL return `FILESYSTEM_TYPE_DETECTION_STRATEGY`, or `lsblk` when unset or empty; an empty `Options.DetectionStrategy` means `lsblk`. Ported from `src/utils/filesystem.js` `deviceIsFormatted` (no `TARN_` alias: the name has no `DEMOCRATIC_CSI_` prefix).

#### Scenario: Default and explicit

- **WHEN** the variable is unset, and when it is `blkid`
- **THEN** the function returns `lsblk` and `blkid`

### Requirement: DeviceIsFormatted

`DeviceIsFormatted(ctx, device)` SHALL, for strategy `lsblk`, return `GetBlockDevice(device).FsType != ""`; for `blkid`, return whether `GetDeviceFilesystemInfo` has a non-empty `type`, treating blkid exit code 2 as false; for any other strategy, return the error `unknown filesystem detection strategy: <strategy>` without running a command. Ported from `src/utils/filesystem.js` `deviceIsFormatted`.

#### Scenario: lsblk strategy

- **WHEN** strategy is `lsblk` and lsblk reports `"fstype":"xfs"`
- **THEN** it returns `(true, nil)`

#### Scenario: blkid unformatted

- **WHEN** strategy is `blkid` and blkid exits 2 with empty output
- **THEN** it returns `(false, nil)`

#### Scenario: Unknown strategy

- **WHEN** strategy is `file`
- **THEN** it returns the error `unknown filesystem detection strategy: file` and the fake receives no call

### Requirement: Parent device and transport detection

`GetBlockDeviceParent(ctx, device)` SHALL call `GetBlockDevice(device)` and, while the result has a non-empty `PKName`, call it again with `/dev/<PKName>`, returning the last result. `DeviceIsIscsi` SHALL return whether that parent's `Tran` is `iscsi`, `DeviceIsNVMEoF` whether it is `nvme`. Ported from `getBlockDeviceParent`, `deviceIsIscsi`, `deviceIsNVMEoF`.

#### Scenario: Partition on an iSCSI disk

- **WHEN** `DeviceIsIscsi(ctx, "/dev/sdb1")` runs, the first lsblk reports `pkname "sdb"` and the lsblk for `/dev/sdb` reports `pkname null`, `tran "iscsi"`
- **THEN** it returns `(true, nil)` after lsblk calls for `/dev/sdb1` and `/dev/sdb`

#### Scenario: Local NVMe is reported as NVMe-oF

- **WHEN** `DeviceIsNVMEoF` runs on a device whose lsblk reports `tran "nvme"` and no `pkname`
- **THEN** it returns `(true, nil)` (upstream does not distinguish local PCIe)

### Requirement: Device-mapper discovery without a shell

The dm map SHALL be read from `Options.Dev` (`mapper/*` symlinks by name, others skipped, dm = base of link target) and `Options.Sys` (`block/<dm>/slaves/`), never via `sh`. `GetAllDeviceMapperDevices` returns `/dev/<dm>` per entry, `GetAllDeviceMapperSlaveDevices` every `/dev/<slave>`, `GetDeviceMapperDeviceSlaves(device)` the slaves of `GetBlockDevice(device).KName`. Ports the `sh -c` loop and these methods in `src/utils/filesystem.js`.

#### Scenario: Map from injected trees

- **WHEN** `Options.Dev` holds `mapper/control` (char device) and `mapper/mpatha → ../dm-0`, and `Options.Sys` holds `block/dm-0/slaves/sdb` and `block/dm-0/slaves/sdc`
- **THEN** `GetAllDeviceMapperDevices` returns `["/dev/dm-0"]` and `GetAllDeviceMapperSlaveDevices` returns `["/dev/sdb", "/dev/sdc"]`, and the fake receives no call

#### Scenario: Slaves of one device

- **WHEN** `GetDeviceMapperDeviceSlaves(ctx, "/dev/mapper/mpatha")` runs, realpath prints `/dev/dm-0` and lsblk reports `kname "dm-0"`
- **THEN** it returns `["/dev/sdb", "/dev/sdc"]`

### Requirement: Device-mapper lookup by slaves

`GetDeviceMapperDeviceFromSlaves(ctx, slaves, matchAll)` SHALL walk the dm map in order and return the first `/dev/<dm>` whose slave set intersects `slaves` when `matchAll` is false, or whose slaves equal `slaves` as sets of equal length when true; no match returns `""` and a nil error. `IsDeviceMapperDevice` SHALL be `IsBlockDevice && strings.Contains(Realpath(device), "dm-")`. Ported from the same-named upstream methods.

#### Scenario: Match all and any

- **WHEN** dm-0 has slaves `sdb`, `sdc` and `slaves` is `["/dev/sdb"]`
- **THEN** `matchAll=false` returns `/dev/dm-0` and `matchAll=true` returns `""`

#### Scenario: dm device detected

- **WHEN** `IsDeviceMapperDevice(ctx, "/dev/mapper/mpatha")` runs, realpath prints `/dev/dm-0` and lsblk lists devices
- **THEN** it returns `(true, nil)`

### Requirement: RescanDevice

`RescanDevice(ctx, device)` SHALL fail with `cannot rescan device <device> because it is not a block device` when `IsBlockDevice` is false. For a dm device it SHALL run `multipath -r <device>` (argument as given). Otherwise it SHALL write `1` to `block/<base of realpath>/device/rescan` under `/sys` via `Options.WriteSys` only when that file exists in `Options.Sys`. Ported from `src/utils/filesystem.js` `rescanDevice`.

#### Scenario: Multipath device

- **WHEN** `RescanDevice(ctx, "/dev/mapper/mpatha")` runs and realpath prints `/dev/dm-0`
- **THEN** the fake receives `["multipath", "-r", "/dev/mapper/mpatha"]` and no sysfs write happens

#### Scenario: SCSI disk

- **WHEN** `RescanDevice(ctx, "/dev/sdb")` runs and `Options.Sys` contains `block/sdb/device/rescan`
- **THEN** `WriteSys` is called once with `block/sdb/device/rescan` and data `1`

#### Scenario: Node-local device ignored

- **WHEN** the rescan file does not exist in `Options.Sys`
- **THEN** `RescanDevice` returns nil without writing

### Requirement: Upstream default format options

`FormatOptions(fsType string, customOptions []string) []string` SHALL return a new slice of `customOptions` (the `node.format.<fs>.customOptions` value), prefixed with `-m`, `0` when `fsType` is `ext3`, `ext4` or `ext4dev`; it never changes the input. Ported from `src/driver/index.js` NodeStageVolume (reserved blocks disabled).

#### Scenario: ext4 with custom options

- **WHEN** `FormatOptions("ext4", []string{"-E", "nodiscard"})` is called
- **THEN** it returns `["-m", "0", "-E", "nodiscard"]` and the input slice is unchanged

#### Scenario: xfs

- **WHEN** `FormatOptions("xfs", []string{"-K"})` is called
- **THEN** it returns `["-K"]`

### Requirement: FormatDevice

`FormatDevice(ctx, device, fsType, opts)` SHALL run `mkfs.<fsType> <opts…> [-I when fsType is vfat] <device>`. Ported from `src/utils/filesystem.js` `formatDevice`.

#### Scenario: ext4 with config options

- **WHEN** `FormatDevice(ctx, "/dev/sdb", "ext4", FormatOptions("ext4", []string{"-E", "nodiscard"}))` runs
- **THEN** the fake receives `["mkfs.ext4", "-m", "0", "-E", "nodiscard", "/dev/sdb"]`

#### Scenario: vfat

- **WHEN** `FormatDevice(ctx, "/dev/sdb", "vfat", nil)` runs
- **THEN** the fake receives `["mkfs.vfat", "-I", "/dev/sdb"]`

### Requirement: CheckFilesystem

`CheckFilesystem(ctx, device, fsType, opts, fsOpts)` SHALL switch on lowercased `fsType`: `btrfs` → `btrfs <opts…> check <device>`; `ext3|ext4|ext4dev` → `fsck <opts…> <device> -- <fsOpts…> -f -p`; `ntfs` → `ntfsfix -d <device>`; `xfs` → `xfs_repair -o force_geometry <opts…> <device>`; else `fsck <opts…> <device> -- <fsOpts…>`. Options come from `node.mount.checkFilesystem.<fs>`. Ported from `checkFilesystem`.

#### Scenario: ext4 with custom options

- **WHEN** `CheckFilesystem(ctx, "/dev/sdb", "EXT4", []string{"-V"}, []string{"-v"})` runs
- **THEN** the fake receives `["fsck", "-V", "/dev/sdb", "--", "-v", "-f", "-p"]`

#### Scenario: xfs and btrfs

- **WHEN** `CheckFilesystem` runs for `xfs` with opts `["-n"]` and for `btrfs` with opts `["--readonly"]`
- **THEN** the fake receives `["xfs_repair", "-o", "force_geometry", "-n", "/dev/sdb"]` and `["btrfs", "--readonly", "check", "/dev/sdb"]`

#### Scenario: Other filesystem

- **WHEN** `CheckFilesystem(ctx, "/dev/sdb", "vfat", nil, nil)` runs
- **THEN** the fake receives `["fsck", "/dev/sdb", "--"]`

### Requirement: ExpandFilesystem

`ExpandFilesystem(ctx, device, fsType, opts)` SHALL switch on lowercased `fsType`: `btrfs` → `btrfs filesystem resize max <device>` (opts ignored); `exfat` → nothing; `ext3|ext4|ext4dev` → `resize2fs <opts…> <device>`; `xfs` → `xfs_growfs <opts…> <device>`; `vfat` → `fatresize <opts…> -s max <device>`; `ntfs` → next requirement; else error `unsupported filesystem type for expand: <fsType>`. Ported from `expandFilesystem`.

#### Scenario: ext4, xfs and btrfs

- **WHEN** `ExpandFilesystem` runs for `ext4` on `/dev/sdb`, `xfs` on `/mnt/v` and `btrfs` on `/mnt/v` with opts `["-x"]`
- **THEN** the fake receives `["resize2fs", "/dev/sdb"]`, `["xfs_growfs", "/mnt/v"]` and `["btrfs", "filesystem", "resize", "max", "/mnt/v"]`

#### Scenario: exfat is a no-op

- **WHEN** `ExpandFilesystem(ctx, "/dev/sdb", "exfat", nil)` runs
- **THEN** it returns nil and the fake receives no call

#### Scenario: Unknown type

- **WHEN** `ExpandFilesystem(ctx, "/dev/sdb", "zfs", nil)` runs
- **THEN** it returns the error `unsupported filesystem type for expand: zfs` and the fake receives no call

### Requirement: NTFS expansion sequence

For `ntfs`, `ExpandFilesystem` SHALL run in order `ntfsresize -c <device>`, `ntfsresize -n <device>`, `ntfsresize -P -f <opts…> <device>`, then `ntfsfix -d <device>` to clear the dirty bit; the first failing command stops the sequence and its error is returned. Ported from `src/utils/filesystem.js` `expandFilesystem`.

#### Scenario: Full sequence

- **WHEN** `ExpandFilesystem(ctx, "/dev/sdb1", "ntfs", nil)` runs and every command succeeds
- **THEN** the fake receives `["ntfsresize", "-c", "/dev/sdb1"]`, `["ntfsresize", "-n", "/dev/sdb1"]`, `["ntfsresize", "-P", "-f", "/dev/sdb1"]`, `["ntfsfix", "-d", "/dev/sdb1"]` in that order

#### Scenario: Check fails

- **WHEN** `ntfsresize -c` exits 1
- **THEN** the error wraps `*command.ExitError` and no further command runs

### Requirement: ExpandPartition

`ExpandPartition(ctx, device)` SHALL query `GetBlockDevice`, `GetDeviceFilesystemInfo` and `GetBlockDeviceParent` (errors returned), then run `growpart <parent.Path> <part_entry_number>`, skipped when the number is missing. Every growpart failure SHALL be swallowed (upstream's catch never rethrows); failures other than exit 1 with stdout containing `could only be grown by` are logged at warn. Ported from `src/utils/filesystem.js` `expandPartition`.

#### Scenario: Grow partition 1

- **WHEN** `ExpandPartition(ctx, "/dev/sdb1")` runs, blkid reports `PART_ENTRY_NUMBER=1` and the parent is `/dev/sdb`
- **THEN** the last call is `["growpart", "/dev/sdb", "1"]` and it returns nil

#### Scenario: Nothing to grow

- **WHEN** growpart exits 1 with stdout `NOCHANGE: partition 1 could only be grown by 33 [fudge=2048]`
- **THEN** it returns nil and no warn line is logged

#### Scenario: growpart error swallowed

- **WHEN** growpart exits 2 with stderr `failed`
- **THEN** it returns nil and a warn line is logged

### Requirement: Inode statistics

`ParseDfInodes(data) (InodeInfo, error)` SHALL take line 2 of `df -i` output, collapse runs of two or more whitespace characters to one space, split on single spaces and map fields 0, 1, 2, 3, 5 to `Device`, `InodesTotal`, `InodesUsed`, `InodesFree`, `MountPath`; a non-numeric count is 0; fewer than two lines is an error. `GetInodeInfo(ctx, path)` SHALL run `df -i <path>` and parse it. Ported from `getInodeInfo`.

#### Scenario: Recorded df output

- **WHEN** `ParseDfInodes` reads `testdata/df-i-ext4.txt` (recorded coreutils output for `/dev/loop0` mounted at `/mnt/v`)
- **THEN** `Device` is `/dev/loop0`, `MountPath` is `/mnt/v` and the three counts match the file

#### Scenario: Filesystem without inodes

- **WHEN** the second line is `server:/export  -  -  -  -  /mnt/nfs`
- **THEN** `InodesTotal` is 0, so callers skip the INODES usage entry

#### Scenario: df argv

- **WHEN** `GetInodeInfo(ctx, "/mnt/v")` runs
- **THEN** the fake receives `["df", "-i", "/mnt/v"]`

### Requirement: xfs_info output parsing

`ParseXfsInfo(data) (XfsInfo, error)` SHALL take each line's section from the text before its first `=` (an empty name keeps the previous section) and read every `key=value` token after it. It fills `Device` (meta-data name), `InodeSize` (`isize`), `AgCount`, `AgSize`, `SectorSize` (`sectsz`) from `meta-data`, `BlockSize`/`DataBlocks` from `data` `bsize`/`blocks`, `LogBlocks` from `log` `blocks`. Tarn addition, no upstream counterpart.

#### Scenario: Recorded xfsprogs output

- **WHEN** `ParseXfsInfo` reads `testdata/xfs_info-loop.txt` (recorded `xfs_info` of a 1 GiB loop device, xfsprogs version named in `testdata/README.md`)
- **THEN** `Device` is the recorded device, `BlockSize` is 4096, and `AgCount`, `AgSize`, `InodeSize`, `SectorSize`, `DataBlocks` and `LogBlocks` equal the file's values

#### Scenario: Continuation lines keep their section

- **WHEN** the input is `meta-data=/dev/sdb isize=512 agcount=4, agsize=65536 blks\n         =   sectsz=512   attr=2\ndata     =   bsize=4096   blocks=262144, imaxpct=25\nlog      =internal log   bsize=4096   blocks=16384, version=2\n`
- **THEN** it returns `Device "/dev/sdb"`, `InodeSize 512`, `AgCount 4`, `AgSize 65536`, `SectorSize 512`, `BlockSize 4096`, `DataBlocks 262144`, `LogBlocks 16384`

### Requirement: xfs_info errors and command

`ParseXfsInfo` SHALL return an error when the `data` section has no `bsize` or no `blocks`, or when a field it fills is not a decimal integer. `GetXfsInfo(ctx, path)` SHALL run `xfs_info <path>` (a device or mount path) and return the parsed result; a non-zero exit is an error wrapping `*command.ExitError`. Tarn addition, no upstream counterpart.

#### Scenario: Not xfs_info output

- **WHEN** `ParseXfsInfo([]byte("xfs_info: /mnt/v is not a mounted XFS filesystem\n"))` is called
- **THEN** it returns an error

#### Scenario: Non-numeric field

- **WHEN** the `data` line is `data     =   bsize=4k   blocks=262144`
- **THEN** it returns an error

#### Scenario: xfs_info argv

- **WHEN** `GetXfsInfo(ctx, "/mnt/v")` runs and the fake prints the recorded fixture
- **THEN** the fake receives `["xfs_info", "/mnt/v"]` and the parsed `XfsInfo` is returned

#### Scenario: xfs_info fails

- **WHEN** `xfs_info` exits 1
- **THEN** `GetXfsInfo` returns an error wrapping `*command.ExitError`

### Requirement: GetDeviceHolders

`Filesystem.GetDeviceHolders(ctx, device)` SHALL resolve `device` with `Realpath` and return
`/dev/<name>` for every entry of `/sys/block/<base>/holders`, in directory order, read from the
injected sys tree. For a partition (no `/sys/block/<base>`) it SHALL read
`/sys/class/block/<base>/holders`. A missing holders directory SHALL be an empty list. Off Linux,
the default tree SHALL return `errors.ErrUnsupported`. Tarn addition (iSCSI last-user rule).

#### Scenario: Held by a dm device
- **WHEN** `/dev/sdc` resolves to `/dev/sdc` and the injected tree has `block/sdc/holders/dm-1`
- **THEN** the result is `["/dev/dm-1"]`

#### Scenario: Partition held by a dm device
- **WHEN** `/dev/sdc2` resolves to `/dev/sdc2`, the tree has no `block/sdc2` and has `class/block/sdc2/holders/dm-2`
- **THEN** the result is `["/dev/dm-2"]`

#### Scenario: No holders directory
- **WHEN** the tree has no `block/sdd/holders`
- **THEN** the result is empty and there is no error
