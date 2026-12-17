# mounter Specification

## Purpose

TBD - created by archiving change port-mounter-filesystem. Update Purpose after archive.

## Requirements

### Requirement: Mounter construction and command execution

`mounter.New(Options) *Mounter` SHALL run `findmnt`, `mount` and `umount` through `Options.Runner` as argv, using `Options.Paths{Mount, Umount, Findmnt}` (empty → `mount`, `umount`, `findmnt`), `Cmd.Sudo = Options.Sudo` and `Cmd.Timeout = Options.Timeout`, or 30 s when zero (`MOUNT_DEFAULT_TIMEOUT` default). Device paths are resolved with `Options.Filesystem.Realpath`. Ported from `src/utils/mount.js` `Mount` constructor and `exec`.

#### Scenario: Defaults

- **WHEN** `New(Options{Runner: fake, Filesystem: fs})` runs `PathIsMounted(ctx, "/mnt/v")`
- **THEN** the fake receives argv `["findmnt", "--mountpoint", "/mnt/v", "--output", "source,target,fstype,label,options", "-b", "-J", "--nofsroot"]` with `Cmd.Timeout == 30s` and `Cmd.Sudo == false`

#### Scenario: MOUNT_DEFAULT_TIMEOUT honoured

- **WHEN** `New(Options{Runner: fake, Filesystem: fs, Timeout: command.LoadTimeouts(env, nil).Mount})` runs a query with `MOUNT_DEFAULT_TIMEOUT=5000`
- **THEN** the fake receives `Cmd.Timeout == 5s`

### Requirement: Mount command logging with password redaction

Before each command the `Mounter` SHALL log at info level `executing mount command: <name> <args joined by spaces>` where every `password=` value (case-insensitive; a quoted value up to its matching quote, else up to `,` or whitespace) is replaced by `redacted`. Returned errors SHALL wrap the runner error with `%w` and name the program and target, never the options. Ported from `src/utils/mount.js` `exec`.

#### Scenario: CIFS password redacted

- **WHEN** `Mount(ctx, "//srv/share", "/mnt/s", []string{"-t", "cifs", "-o", "username=u,password=s3cr3t,vers=3.0"})` runs
- **THEN** the log line is `executing mount command: mount -t cifs -o username=u,password=redacted,vers=3.0 //srv/share /mnt/s` and no log record contains `s3cr3t`

#### Scenario: Quoted and upper-case password

- **WHEN** the options are `-o PASSWORD="a,b c",uid=0`
- **THEN** the logged options are `PASSWORD=redacted,uid=0`

#### Scenario: Error text without options

- **WHEN** that mount exits 32 with stderr `mount error(13): Permission denied`
- **THEN** the error satisfies `errors.As` for `*command.ExitError` and its text contains `Permission denied` but not `s3cr3t`

### Requirement: Host constructor and platform stubs

`mounter.NewHost(logger, timeouts command.Timeouts, fs *filesystem.Filesystem) (*Mounter, error)` SHALL on Linux return a `Mounter` over `command.Local` with `Timeout = timeouts.Mount`, and on other OSes return `errors.ErrUnsupported`. Linux code lives in `_linux.go`, the stub in `_other.go`; everything else in the package builds and is tested on darwin.

#### Scenario: Unsupported off Linux

- **WHEN** `NewHost(nil, command.Timeouts{}, nil)` is called on darwin
- **THEN** it returns a nil `*Mounter` and `errors.Is(err, errors.ErrUnsupported)` is true

### Requirement: findmnt output parsing

`ParseFindmnt(data []byte) ([]MountDetails, error)` SHALL decode `findmnt -J` output into `MountDetails{Source, Target, FsType, Label, Options string; Avail, Size, Used int64}` from `filesystems`, flattening nested `children` depth-first. `avail`, `size`, `used` SHALL be accepted as JSON numbers or numeric strings; `null` decodes as zero value. Invalid JSON is an error. Pure and build-tag-free.

#### Scenario: Recorded output with sizes

- **WHEN** `ParseFindmnt` reads `testdata/findmnt-J-mountpoint-avail.json` (recorded with `--output source,target,fstype,label,options,avail,size,used -b -J --nofsroot`)
- **THEN** it returns one entry whose `Source`, `Target`, `FsType` and byte counts equal the file's values

#### Scenario: Older util-linux strings and null label

- **WHEN** `ParseFindmnt` reads `{"filesystems":[{"source":"/dev/sdb","target":"/mnt/v","fstype":"xfs","label":null,"options":"rw","size":"1073741824"}]}`
- **THEN** `Label` is `""` and `Size` is `1073741824`

#### Scenario: Tree output flattened

- **WHEN** the input has a root entry `/` with one child `/mnt/v`
- **THEN** two entries are returned, `/` first

### Requirement: Device mount queries

`DeviceIsMounted(ctx, device)` and `GetDeviceMounts(ctx, device)` SHALL `Realpath` a device that starts with `/`, then run `findmnt --source <device> --output source,target,fstype,label,options -b -J --nofsroot`. Exit 1 (no results) SHALL give `false` / an empty slice; other failures are errors; success gives `true` / the parsed entries. Ported from `src/utils/mount.js` `deviceIsMounted`, `getDeviceMounts`.

#### Scenario: Mounted device

- **WHEN** `GetDeviceMounts(ctx, "/dev/disk/by-id/x")` runs, realpath prints `/dev/sdb`, and findmnt prints two filesystems
- **THEN** the findmnt argv starts `["findmnt", "--source", "/dev/sdb", "--output", ...]` and two `MountDetails` are returned

#### Scenario: Not mounted

- **WHEN** findmnt exits 1 with empty output
- **THEN** `DeviceIsMounted` returns `(false, nil)` and `GetDeviceMounts` returns an empty slice and a nil error

#### Scenario: Non-path source

- **WHEN** `DeviceIsMounted(ctx, "srv:/export")` runs
- **THEN** no realpath call is made and findmnt receives `--source srv:/export`

### Requirement: PathIsMounted

`PathIsMounted(ctx, path)` SHALL run `findmnt --mountpoint <path> --output source,target,fstype,label,options -b -J --nofsroot` and return true on success, false on exit 1, false on exit 32 when stderr contains `No such file or directory`, and the error otherwise (including a timeout, detectable with `errors.Is(err, command.ErrTimeout)`). Ported from `src/utils/mount.js` `pathIsMounted`.

#### Scenario: Exit codes

- **WHEN** findmnt exits 0, then 1, then 32 with stderr `findmnt: /x: No such file or directory`, then 32 with stderr `other`
- **THEN** the results are `true`, `false`, `false` and an error wrapping `*command.ExitError`

#### Scenario: Stale mount timeout

- **WHEN** the fake returns an `*command.ExitError{TimedOut: true, Err: command.ErrTimeout}`
- **THEN** the error satisfies `errors.Is(err, command.ErrTimeout)`

### Requirement: DeviceIsMountedAtPath

`DeviceIsMountedAtPath(ctx, device, path)` SHALL `Realpath` a device that starts with `/` but not `//`, run `findmnt --source <device> --mountpoint <path> --output source,target,fstype,label,options -b -J --nofsroot`, and return true on success, false on exit 1, the error otherwise. Ported from `src/utils/mount.js` `deviceIsMountedAtPath`.

#### Scenario: Block device at staging path

- **WHEN** `DeviceIsMountedAtPath(ctx, "/dev/sdb", "/stage")` runs, realpath prints `/dev/sdb` and findmnt exits 0
- **THEN** findmnt receives `["findmnt", "--source", "/dev/sdb", "--mountpoint", "/stage", "--output", "source,target,fstype,label,options", "-b", "-J", "--nofsroot"]` and it returns `(true, nil)`

#### Scenario: SMB source not resolved

- **WHEN** `DeviceIsMountedAtPath(ctx, "//srv/share", "/mnt/s")` runs and findmnt exits 1
- **THEN** no realpath call is made and it returns `(false, nil)`

### Requirement: GetMountDetails

`GetMountDetails(ctx, path, extraOutput, extraArgs []string) (MountDetails, error)` SHALL run `findmnt --mountpoint <path> --output source,target,fstype,label,options[,<extraOutput joined by ,>] -b -J --nofsroot <extraArgs…>` and return the first parsed entry. A non-zero exit or an empty list SHALL be an error. Ported from `src/utils/mount.js` `getMountDetails`; used with `avail,size,used` for volume stats.

#### Scenario: Usage columns

- **WHEN** `GetMountDetails(ctx, "/mnt/v", []string{"avail", "size", "used"}, nil)` runs
- **THEN** the argv is `["findmnt", "--mountpoint", "/mnt/v", "--output", "source,target,fstype,label,options,avail,size,used", "-b", "-J", "--nofsroot"]` and `Avail`, `Size`, `Used` are filled

#### Scenario: Not mounted

- **WHEN** findmnt exits 1
- **THEN** an error wrapping `*command.ExitError` is returned

### Requirement: Mount option parsing and queries

`ParseMountOptions(s string) []string` SHALL return nil for `""`, else `strings.Split(s, ",")`. `MountOptionPresent(opts, name) bool` SHALL match the text before the first `=`. `MountOptionValue(opts, name) (value string, hasValue, present bool)` SHALL return, for the first match, the text between the first and second `=` (JS `split("=", 2)`), `hasValue` false for a bare option. Ported from `parseMountOptions`, `getMountOptionPresent`, `getMountOptionValue`.

#### Scenario: Present and values

- **WHEN** the options are `ParseMountOptions("rw,noatime,stripe=4,x=a=b")`
- **THEN** `MountOptionPresent(opts, "noatime")` is true, `MountOptionPresent(opts, "stripee")` is false, `MountOptionValue(opts, "stripe")` is `("4", true, true)`, `MountOptionValue(opts, "rw")` is `("", false, true)`, `MountOptionValue(opts, "x")` is `("a", true, true)` and `MountOptionValue(opts, "ro")` is `("", false, false)`

#### Scenario: Empty string

- **WHEN** `ParseMountOptions("")` is called
- **THEN** it returns an empty slice

### Requirement: GetMountOptions

`GetMountOptions(ctx, path) ([]string, error)` SHALL call `GetMountDetails(ctx, path, nil, []string{"-m"})` and return `ParseMountOptions(details.Options)`. Ported from `src/utils/mount.js` `getMountOptions`.

#### Scenario: mtab options

- **WHEN** `GetMountOptions(ctx, "/mnt/v")` runs and findmnt prints options `rw,relatime`
- **THEN** the argv ends with `"--nofsroot", "-m"` and the result is `["rw", "relatime"]`

### Requirement: Mount point device and filesystem type

`GetMountPointDevice(ctx, path)` SHALL return `GetMountDetails(path).Source` trimmed; for `FsType "devtmpfs"` it SHALL return `"/" + Source` with the first `[` and first `]` removed, trimmed. `GetMountPointFsType(ctx, path)` SHALL return `FsType`. Ported from `src/utils/mount.js` `getMountPointDevice`, `getMountPointFsType`.

#### Scenario: Regular mount

- **WHEN** findmnt reports source `/dev/sdb ` and fstype `ext4`
- **THEN** `GetMountPointDevice` returns `/dev/sdb` and `GetMountPointFsType` returns `ext4`

#### Scenario: Bind-mounted device node

- **WHEN** findmnt reports source `dev[/sdb]` and fstype `devtmpfs`
- **THEN** `GetMountPointDevice` returns `/dev/sdb`

### Requirement: IsBindMountedBlockDevice

`IsBindMountedBlockDevice(ctx, path)` SHALL return false when `PathIsMounted` is false; otherwise it SHALL return true exactly when `GetMountDetails(path).FsType` is `devtmpfs` and `Filesystem.IsBlockDevice(path)` is true. Errors are returned. Ported from `src/utils/mount.js` `isBindMountedBlockDevice`.

#### Scenario: Block volume publish path

- **WHEN** the path is mounted, findmnt reports `devtmpfs`, and `IsBlockDevice` is true (realpath succeeds, lsblk lists devices)
- **THEN** it returns `(true, nil)`

#### Scenario: Filesystem volume

- **WHEN** the path is mounted and findmnt reports `ext4`
- **THEN** it returns `(false, nil)`

#### Scenario: Not mounted

- **WHEN** `PathIsMounted` findmnt exits 1
- **THEN** it returns `(false, nil)` with no further call

### Requirement: Mount and BindMount

`Mount(ctx, source, target, opts)` SHALL run `mount <opts…> <source> <target>`; `BindMount(ctx, source, target, opts)` SHALL run `mount --bind <opts…> <source> <target>`. Options are passed through unchanged as argv elements. Ported from `src/utils/mount.js` `mount`, `bindMount`.

#### Scenario: Stage mount

- **WHEN** `Mount(ctx, "/dev/sdb", "/stage", []string{"-t", "xfs", "-o", "defaults,nouuid"})` runs
- **THEN** the fake receives `["mount", "-t", "xfs", "-o", "defaults,nouuid", "/dev/sdb", "/stage"]`

#### Scenario: Publish bind mount

- **WHEN** `BindMount(ctx, "/stage", "/pod/vol", []string{"-o", "defaults,ro"})` runs
- **THEN** the fake receives `["mount", "--bind", "-o", "defaults,ro", "/stage", "/pod/vol"]`

### Requirement: Umount

`Umount(ctx, target, opts)` SHALL run `umount <opts…> <target>` and return nil on success or on exit code 32 (not mounted); any other failure is an error. `UmountForceArgs() []string` SHALL return a new slice `["--force", "--lazy"]` on every call (no package-level variable). Ported from `src/utils/mount.js` `umount` and `umount_force_extra_args` in `src/driver/index.js`.

#### Scenario: Not mounted is success

- **WHEN** `Umount(ctx, "/stage", nil)` runs and umount exits 32 with stderr `umount: /stage: not mounted.`
- **THEN** it returns nil

#### Scenario: Busy with exit 32 is success as upstream

- **WHEN** umount exits 32 with stderr `umount: /stage: target is busy.`
- **THEN** `Umount` returns nil (upstream checks only the exit code)

#### Scenario: Forced unmount argv

- **WHEN** `Umount(ctx, "/stage", UmountForceArgs())` runs
- **THEN** the fake receives `["umount", "--force", "--lazy", "/stage"]`

#### Scenario: Force args are not shared

- **WHEN** a caller sets `a := UmountForceArgs(); a[0] = "-x"` and then calls `UmountForceArgs()` again
- **THEN** the second call returns `["--force", "--lazy"]`

#### Scenario: Other failure

- **WHEN** umount exits 1
- **THEN** an error wrapping `*command.ExitError` is returned

### Requirement: Unmount with busy retry

`UmountWithFallback(ctx, target)` SHALL call `Umount(target, nil)` up to 10 times, retrying only while the error's stderr contains `busy`; each attempt SHALL take at least 1 s (sleep the rest, cancelled by ctx). Exhausted retries or a non-busy, non-timeout error SHALL be returned. Ported from `src/driver/index.js` NodeUnstageVolume/NodeUnpublishVolume (`GeneralUtils.retry(10, 0, …, {minExecutionTime: 1000})`).

#### Scenario: Busy then success

- **WHEN** umount exits 16 with stderr `umount: /stage: target is busy.` twice, then 0 (run under `testing/synctest`)
- **THEN** it returns nil after three umount calls and at least 2 s of fake time

#### Scenario: Always busy

- **WHEN** umount fails with stderr containing `busy` on every call
- **THEN** it returns the 10th error after exactly 10 calls

#### Scenario: Non-busy error

- **WHEN** umount exits 1 with stderr `umount: /stage: permission denied`
- **THEN** it returns that error after one call

### Requirement: Stale NFS force unmount

When the final `Umount` error is a timeout, `UmountWithFallback` SHALL log warn `hit timeout waiting to unmount path: <target>`, call `GetMountDetails(target, nil, nil)`, and for `FsType` `nfs` or `nfs4` log warn `detected stale nfs filesystem, attempting to force unmount: <target>` and return `Umount(target, UmountForceArgs())`; for other types it SHALL return the timeout error. Ported from `src/driver/index.js` NodeUnstageVolume/NodeUnpublishVolume.

#### Scenario: Stale NFS

- **WHEN** the first umount times out and findmnt reports fstype `nfs4`
- **THEN** the calls are `umount /stage`, the findmnt query, then `["umount", "--force", "--lazy", "/stage"]`, both warn lines are logged and the result is that umount's result

#### Scenario: Stale ext4

- **WHEN** the first umount times out and findmnt reports fstype `ext4`
- **THEN** the timeout error is returned (`errors.Is(err, command.ErrTimeout)`) and no forced umount runs

### Requirement: Upstream default mount options

Pure helpers SHALL pin upstream's defaults: `DefaultMountFlags(attachDriver)` → `["defaults"]`, none for `objectivefs`/`oneclient`; `FsTypeMountFlags(fsType)` → `["nouuid"]` for `xfs`, else none; `MountFsType(fsType)` → `ntfs3` for `ntfs`, else unchanged; `BindMountFlags(flags, readonly)` → copy of `flags` + `defaults` (+ `ro`). Ported from `src/driver/index.js` NodeStageVolume, NodePublishVolume.

#### Scenario: Stage defaults

- **WHEN** the helpers are called with `iscsi` and `xfs`
- **THEN** `DefaultMountFlags` returns `["defaults"]`, `FsTypeMountFlags` returns `["nouuid"]` and `MountFsType("xfs")` returns `xfs`

#### Scenario: Exceptions

- **WHEN** `DefaultMountFlags("objectivefs")`, `FsTypeMountFlags("ext4")` and `MountFsType("ntfs")` are called
- **THEN** they return an empty slice, an empty slice and `ntfs3`

#### Scenario: Read-only publish

- **WHEN** `BindMountFlags([]string{"noatime"}, true)` is called
- **THEN** it returns `["noatime", "defaults", "ro"]` and the input is unchanged

### Requirement: ListMounts

`Mounter.ListMounts(ctx)` SHALL run `findmnt --list --output source,target,fstype -b -J` with the
configured findmnt path and return every entry as `MountDetails` (Source, Target, FsType). It SHALL
leave out `--nofsroot`, so a bind mount of a file keeps its `[/<path>]` root in Source. Exit 1 SHALL
be an empty list, and other failures SHALL be returned. Tarn addition (used by the iSCSI last-user
rule).

#### Scenario: Bind of a device node
- **WHEN** findmnt prints a JSON list with `{"source": "udev[/sdc]", "target": "/stage/v2/block_device", "fstype": "devtmpfs"}`
- **THEN** `ListMounts` returns that entry with Source `udev[/sdc]`, and the Fake saw no `--nofsroot`

#### Scenario: Empty table
- **WHEN** findmnt exits 1
- **THEN** `ListMounts` returns an empty list and no error
