# zfs-client Specification

## Purpose

TBD - created by archiving change add-zfs-cli-client. Update Purpose after archive.

## Requirements

### Requirement: Client options and defaults

`zfs.New(r command.Runner, o Options) *Client` SHALL fill empty `Options.Paths` fields with `/sbin/zfs`, `/sbin/zpool`, `/usr/bin/sudo` and `/usr/sbin/chroot`, and a zero `Options.Timeout` with 10 minutes. `Options` holds `Paths{ZFS, Zpool, Sudo, Chroot}`, `Sudo bool`, `Chroot string`, `Timeout` and `Idempotent bool`. Ported from `src/utils/zfs.js` `Zetabyte` constructor.

#### Scenario: Defaults applied

- **WHEN** `New(fake, Options{})` runs `Promote(ctx, "tank/a")`
- **THEN** the fake receives argv `["/sbin/zfs", "promote", "tank/a"]` with `Cmd.Timeout` 10m and `Cmd.Sudo` false

#### Scenario: Configured paths kept

- **WHEN** `New(fake, Options{Paths: Paths{ZFS: "zfs"}})` runs `Promote(ctx, "tank/a")`
- **THEN** the argv is `["zfs", "promote", "tank/a"]`

### Requirement: Options from the driver config

`OptionsFromConfig(cfg *config.Config, defaults Options) (Options, error)` SHALL start from `defaults`, set `Sudo` from `zfs.cli.sudoEnabled` and override each path with a non-empty `zfs.cli.paths.{zfs,zpool,sudo,chroot}`. It SHALL NOT read `zfs.chroot`; `Chroot` stays as in `defaults`. A wrong-typed value SHALL return an error naming the key. Ports zfs-generic and freenas-ssh `getZetabyte`. zfs-local-ephemeral-inline sets `Chroot` itself (see design).

#### Scenario: Keys read

- **WHEN** the config has `zfs.cli.sudoEnabled: true` and `zfs.cli.paths.zfs: /usr/local/sbin/zfs`
- **THEN** the options have `Sudo` true, `Paths.ZFS` `/usr/local/sbin/zfs`, and the other paths and `Chroot` come from `defaults`

#### Scenario: zfs.chroot ignored

- **WHEN** the config has `zfs.chroot: /host` and `defaults` has an empty `Chroot`
- **THEN** the options have an empty `Chroot`, as upstream zfs-generic and freenas-ssh ignore that key

#### Scenario: Missing section keeps defaults

- **WHEN** the config has no `zfs` key and `defaults` has `Paths.ZFS` `zfs`
- **THEN** the options equal `defaults`

#### Scenario: Wrong type

- **WHEN** the config has `zfs.cli.paths: "x"`
- **THEN** an error mentioning `zfs.cli.paths` is returned

### Requirement: Chroot and sudo prefix

Each command SHALL be `[<Paths.Chroot>, <Chroot>, <tool>, args...]` when `Chroot` is non-empty. When `Sudo` is true, `[<Paths.Sudo>, "-n"]` SHALL then go in front. The client builds the prefix itself and leaves `Cmd.Sudo` false. `Cmd.Timeout` is `Options.Timeout`. The prefix applies to `zfs` and `zpool` alike. Ported from `src/utils/zfs.js` `exec`. `-n` follows `docs/compatibility.md` (sudo -n).

#### Scenario: Sudo only

- **WHEN** a client with `Sudo: true` and default paths runs `Promote(ctx, "tank/a")`
- **THEN** the argv is `["/usr/bin/sudo", "-n", "/sbin/zfs", "promote", "tank/a"]`

#### Scenario: Chroot only

- **WHEN** a client with `Chroot: "/host"` runs `ZpoolList(ctx, nil, nil)`
- **THEN** the argv starts with `["/usr/sbin/chroot", "/host", "/sbin/zpool", "list"]`

#### Scenario: Chroot and sudo

- **WHEN** a client with `Sudo: true` and `Chroot: "/host"` runs `Remap(ctx, "tank/a")`
- **THEN** the argv is `["/usr/bin/sudo", "-n", "/usr/sbin/chroot", "/host", "/sbin/zfs", "remap", "tank/a"]`

### Requirement: Property values are passed verbatim

Property assignments SHALL be one argv element `<name>=<value>`, with the value unchanged and in ascending key order. Upstream wraps each value with `escapeShell` because its executors join argv for a shell. The shell removes that quoting, so the raw value is what `zfs` received.

#### Scenario: JSON value

- **WHEN** `Set(ctx, "tank/a", map[string]string{"democratic-csi:csi_share_volume_context": "{\"server\":\"h\"}", "atime": "off"})` runs
- **THEN** the argv is `["/sbin/zfs", "set", "atime=off", "democratic-csi:csi_share_volume_context={\"server\":\"h\"}", "tank/a"]`

### Requirement: zfs create

`Create(ctx, dataset, CreateOptions{Parents, Unmounted, Sparse bool; Blocksize string; Properties map[string]string; Size int64})` SHALL run `create [-p] [-u] [-s] [-b <bs>] [-o k=v]... [-V <size>] <dataset>`, with `-V` only when `Size > 0` (decimal bytes). `-s` is a Tarn addition and is off by default. Ported from `src/utils/zfs.js` `zfs.create`.

#### Scenario: Volume

- **WHEN** `Create(ctx, "tank/v", CreateOptions{Parents: true, Properties: {"volblocksize": "16K", "refreservation": "0"}, Size: 1073741824})` runs
- **THEN** the argv is `["/sbin/zfs", "create", "-p", "-o", "refreservation=0", "-o", "volblocksize=16K", "-V", "1073741824", "tank/v"]`

#### Scenario: Filesystem

- **WHEN** `Create(ctx, "tank/fs", CreateOptions{})` runs
- **THEN** the argv is `["/sbin/zfs", "create", "tank/fs"]`

#### Scenario: Sparse volume with blocksize

- **WHEN** `Create(ctx, "tank/v", CreateOptions{Sparse: true, Blocksize: "8K", Size: 4096})` runs
- **THEN** the argv is `["/sbin/zfs", "create", "-s", "-b", "8K", "-V", "4096", "tank/v"]`

### Requirement: Idempotent tolerance

With `Options.Idempotent` true, these SHALL return nil when stderr contains: `Create`, `Snapshot`, `Clone`: `dataset already exists`; `Destroy`: `dataset does not exist` or `could not find any snapshots to destroy`; `Unmount`: `not currently mounted`, `not a mountpoint` or `dataset does not exist`. Otherwise they are errors. `IdempotentTolerates(op Op, err error) bool` exports the rule. Ported from `src/utils/zfs.js`.

#### Scenario: Create of existing dataset

- **WHEN** an idempotent client's `Create` gets exit 1 with stderr `cannot create 'tank/a': dataset already exists`
- **THEN** it returns nil

#### Scenario: Not idempotent

- **WHEN** a client with `Idempotent` false gets the same result
- **THEN** it returns an error with `errors.Is(err, zfs.ErrExists)` true

#### Scenario: Destroy of missing snapshot

- **WHEN** an idempotent client's `Destroy(ctx, "tank/a@s", …)` gets stderr `could not find any snapshots to destroy; check snapshot names.`
- **THEN** it returns nil

#### Scenario: Unmount of unmounted dataset

- **WHEN** an idempotent client's `Unmount` gets stderr `cannot unmount 'tank/a': not currently mounted`
- **THEN** it returns nil

### Requirement: zfs destroy

`Destroy(ctx, name, DestroyOptions{Recursive, Dependents, Force, Defer bool})` SHALL run `destroy [-r] [-R] [-f] -p [-d] <name>`. `-p` is always present (upstream's `parseable` default). Ported from `src/utils/zfs.js` `zfs.destroy`.

#### Scenario: Recursive forced destroy

- **WHEN** `Destroy(ctx, "tank/a", DestroyOptions{Recursive: true, Force: true})` runs
- **THEN** the argv is `["/sbin/zfs", "destroy", "-r", "-f", "-p", "tank/a"]`

#### Scenario: Deferred snapshot destroy

- **WHEN** `Destroy(ctx, "tank/a@s", DestroyOptions{Recursive: true, Force: true, Defer: true})` runs
- **THEN** the argv is `["/sbin/zfs", "destroy", "-r", "-f", "-p", "-d", "tank/a@s"]`

#### Scenario: Dependents

- **WHEN** `Destroy(ctx, "tank/a", DestroyOptions{Dependents: true})` runs
- **THEN** the argv is `["/sbin/zfs", "destroy", "-R", "-p", "tank/a"]`

### Requirement: zfs snapshot and rollback

`Snapshot(ctx, name, SnapshotOptions{Recursive bool; Properties map[string]string})` SHALL run `snapshot [-r] [-o k=v]... <name>`. `Rollback(ctx, snapshot, RollbackOptions{Recent, Dependents, Force bool})` SHALL run `rollback [-r] [-R] [-f] <snapshot>`. Ported from `src/utils/zfs.js` `zfs.snapshot` and `zfs.rollback`.

#### Scenario: Snapshot with property

- **WHEN** `Snapshot(ctx, "tank/a@s1", SnapshotOptions{Properties: {"democratic-csi:csi_snapshot_name": "s1"}})` runs
- **THEN** the argv is `["/sbin/zfs", "snapshot", "-o", "democratic-csi:csi_snapshot_name=s1", "tank/a@s1"]`

#### Scenario: Rollback with all flags

- **WHEN** `Rollback(ctx, "tank/a@s1", RollbackOptions{Recent: true, Dependents: true, Force: true})` runs
- **THEN** the argv is `["/sbin/zfs", "rollback", "-r", "-R", "-f", "tank/a@s1"]`

### Requirement: zfs clone, promote and rename

`Clone(ctx, snapshot, dataset, CloneOptions{Parents bool; Properties map[string]string})` SHALL run `clone [-p] [-o k=v]... <snapshot> <dataset>`. `Promote(ctx, dataset)` SHALL run `promote <dataset>`. `Rename(ctx, src, dst, RenameOptions{Parents, Unmounted, Force, Recursive bool})` SHALL run `rename [-p] [-u] [-f] [-r] <src> <dst>`. Ported from `src/utils/zfs.js`.

#### Scenario: Clone

- **WHEN** `Clone(ctx, "tank/a@volume-source-for-volume-b", "tank/b", CloneOptions{Properties: {"democratic-csi:managed_resource": "true"}})` runs
- **THEN** the argv is `["/sbin/zfs", "clone", "-o", "democratic-csi:managed_resource=true", "tank/a@volume-source-for-volume-b", "tank/b"]`

#### Scenario: Rename

- **WHEN** `Rename(ctx, "tank/a", "tank/b", RenameOptions{Parents: true, Force: true})` runs
- **THEN** the argv is `["/sbin/zfs", "rename", "-p", "-f", "tank/a", "tank/b"]`

### Requirement: zfs list arguments

`List(ctx, dataset string, props []string, ListOptions{Recursive bool; Depth int; Types, SortAsc, SortDesc []string})` SHALL run `list [-r] [-d N] -Hp [-t a,b] [-s p]... [-S p]... -o <props> [dataset]`. `-d` is passed only when `Depth > 0`. Nil or empty `props` means `DefaultZFSListProperties()`. An empty dataset is left out. Ported from `src/utils/zfs.js` `zfs.list`. The sort flags are Tarn additions.

#### Scenario: Snapshots of a dataset

- **WHEN** `List(ctx, "tank/a", []string{"name", "democratic-csi:managed_resource"}, ListOptions{Types: []string{"snapshot"}})` runs
- **THEN** the argv is `["/sbin/zfs", "list", "-Hp", "-t", "snapshot", "-o", "name,democratic-csi:managed_resource", "tank/a"]`

#### Scenario: Defaults and recursion

- **WHEN** `List(ctx, "tank", nil, ListOptions{Recursive: true, Depth: 2, SortDesc: []string{"creation"}})` runs
- **THEN** the argv is `["/sbin/zfs", "list", "-r", "-d", "2", "-Hp", "-S", "creation", "-o", "name,used,avail,refer,type,mountpoint", "tank"]`

### Requirement: zfs list parsing

`List` SHALL return `ListResult{Properties []string; Rows [][]string; Indexed []map[string]Value}`. Rows come from stdout with surrounding whitespace trimmed, split on `\n`, empty lines skipped, each line split on `\t`. `Indexed[i][props[j]]` is `Rows[i][j]`, or `""` when the column is missing. Ported from `zfs.js` `parseTabSeperatedTable` and `listTableToPropertyList`.

#### Scenario: Recorded output

- **WHEN** the fake returns `testdata/zfs-list-Hp.txt` (recorded `zfs list -Hp`, OpenZFS version in its comment line, which the test strips) for the default properties
- **THEN** each row has 6 columns, `used` and `avail` parse as `int64`, and `mountpoint` of a volume is `-` with `IsSet()` false

#### Scenario: JSON user property value

- **WHEN** a row's `democratic-csi:csi_share_volume_context` column holds `{"node_attach_driver":"nfs","server":"h","share":"/mnt/tank/a"}`
- **THEN** `Indexed[0]` maps that property to the exact JSON string

### Requirement: zfs set and inherit

`Set(ctx, dataset, props map[string]string)` SHALL run `set k=v... <dataset>`, or return nil without running anything when `props` is empty. `Inherit(ctx, dataset, property, InheritOptions{Recursive, Received bool})` SHALL run `inherit [-r] [-S] <property> <dataset>`. Ported from `src/utils/zfs.js` `zfs.set` and `zfs.inherit`.

#### Scenario: Empty set

- **WHEN** `Set(ctx, "tank/a", map[string]string{})` runs on a strict fake with no expectations
- **THEN** it returns nil and the fake records no call

#### Scenario: Inherit

- **WHEN** `Inherit(ctx, "tank/a", "democratic-csi:freenas_nfs_share_id", InheritOptions{})` runs
- **THEN** the argv is `["/sbin/zfs", "inherit", "democratic-csi:freenas_nfs_share_id", "tank/a"]`

### Requirement: zfs get arguments

`Get(ctx, dataset string, props []string, GetOptions{Recursive bool; Types, Sources []string})` SHALL run `get [-r] -Hp -o name,property,value,received,source [-t a,b] [-s a,b] <props|all> <dataset>`. Nil or empty `props` means `all`. Ported from `src/utils/zfs.js` `zfs.get`. Upstream builds a depth flag but drops it, so depth is not offered.

#### Scenario: Selected properties

- **WHEN** `Get(ctx, "tank/a", []string{"volsize", "refquota"}, GetOptions{})` runs
- **THEN** the argv is `["/sbin/zfs", "get", "-Hp", "-o", "name,property,value,received,source", "volsize,refquota", "tank/a"]`

#### Scenario: All properties

- **WHEN** `Get(ctx, "tank/a", nil, GetOptions{})` runs
- **THEN** the argv ends with `["all", "tank/a"]`

### Requirement: zfs get parsing

`Get` SHALL return `map[string]map[string]Property` keyed by dataset, then property. `Property{Value, Received Value; Source string}` holds fields 3–5 of each tab-separated line. Stdout is trimmed and empty lines are skipped. Ported from `src/utils/zfs.js` `parsePropertyList`.

#### Scenario: Recorded output

- **WHEN** the fake returns `testdata/zfs-get-Hp.txt` (recorded, OpenZFS version noted) for `mountpoint,origin,refquota,democratic-csi:csi_volume_name` on `tank/a`
- **THEN** `res["tank/a"]["origin"].Value.IsSet()` is false for value `-`, `refquota` gives `Int64()` 0 with ok true, and `Source` is `local`, `default`, `-` or `inherited from tank` as recorded

#### Scenario: Unset user property

- **WHEN** a line is `tank/a\tdemocratic-csi:csi_volume_name\t-\t-\t-`
- **THEN** that property's `Value` and `Received` are unset and `Source` is `-`

### Requirement: zfs unmount, upgrade and remap

`Unmount(ctx, dataset)` SHALL run `unmount <dataset>` and MUST NOT pass `-f`. `Upgrade(ctx, dataset, UpgradeOptions{Recursive bool; Version string; All bool})` SHALL run `upgrade [-r] [-V v] [-a] [dataset]`. `Remap(ctx, dataset)` SHALL run `remap <dataset>`. Ported from `src/utils/zfs.js` `zfs.unmount` (no `-f`, LXC seccomp), `zfs.upgrade` and `zfs.remap`.

#### Scenario: Unmount never forces

- **WHEN** `Unmount(ctx, "tank/a")` runs
- **THEN** the argv is `["/sbin/zfs", "unmount", "tank/a"]`

#### Scenario: Upgrade all

- **WHEN** `Upgrade(ctx, "", UpgradeOptions{All: true})` runs
- **THEN** the argv is `["/sbin/zfs", "upgrade", "-a"]`

### Requirement: zfs send and receive

`SendReceive(ctx, source string, sendArgs []string, target string, recvArgs []string)` SHALL run one `command.Pipeline`: `From` is `<prefix> <Paths.ZFS> send <sendArgs...> <source>` and `To` is `<prefix> <Paths.ZFS> receive <recvArgs...> <target>`, where `<prefix>` is the chroot/sudo prefix. `Timeout` is `Options.Timeout`. When the runner is not a `command.PipeRunner`, it SHALL return a wrapped `errors.ErrUnsupported` and run nothing. Replaces `zfs.js` `send_receive`.

#### Scenario: Detached clone copy

- **WHEN** a client with `Sudo: true` runs `SendReceive(ctx, "tank/a@s", nil, "tank/b", nil)` on a `Fake`
- **THEN** the fake receives one pipeline matching `["/usr/bin/sudo", "-n", "/sbin/zfs", "send", "tank/a@s", "|", "/usr/bin/sudo", "-n", "/sbin/zfs", "receive", "tank/b"]`

#### Scenario: Destination exists

- **WHEN** the pipeline fails with stderr `cannot receive new filesystem stream: destination 'tank/b' exists`
- **THEN** the error satisfies `errors.Is(err, zfs.ErrExists)`

#### Scenario: Runner without pipelines

- **WHEN** the runner implements only `command.Runner`
- **THEN** `SendReceive` returns an error with `errors.Is(err, errors.ErrUnsupported)` and nothing runs

### Requirement: zpool list

`ZpoolList(ctx, pools []string, props []string)` SHALL run `list -Hp -o <props> [pools...]` with `Paths.Zpool`. It returns a `ListResult` parsed as in `zfs list`. Nil or empty `props` means `DefaultZpoolListProperties()`. Ported from `src/utils/zfs.js` `zpool.list`.

#### Scenario: Default properties

- **WHEN** `ZpoolList(ctx, []string{"tank"}, nil)` runs and the fake returns `testdata/zpool-list-Hp.txt`
- **THEN** the argv is `["/sbin/zpool", "list", "-Hp", "-o", "name,size,allocated,free,cap,health,altroot", "tank"]` and `Indexed[0]["free"].Int64()` gives the recorded bytes

### Requirement: zpool get

`ZpoolGet(ctx, pools []string, props []string)` SHALL run `get -Hp -o name,property,value,source <props|all> [pools...]` and return `map[pool]map[property]Property` with an unset `Received`. Upstream's `zpool.get` is an empty stub, so this method is a Tarn addition required by the request.

#### Scenario: Pool capacity

- **WHEN** `ZpoolGet(ctx, []string{"tank"}, []string{"size", "free"})` runs and the fake returns `tank\tsize\t1000\t-\ntank\tfree\t600\t-\n`
- **THEN** the argv is `["/sbin/zpool", "get", "-Hp", "-o", "name,property,value,source", "size,free", "tank"]` and `res["tank"]["free"].Value.Int64()` is 600

### Requirement: zpool status

`ZpoolStatus(ctx, pool string) (string, error)` SHALL run `status [pool]` and return the text after the first 7 characters of the first trimmed line starting with `state`. It returns `UNKNOWN` with a nil error when the command fails or no such line exists. Ported from `src/utils/zfs.js` `zpool.status` (parse mode).

#### Scenario: Online pool

- **WHEN** stdout contains the line `  state: ONLINE`
- **THEN** `ZpoolStatus` returns `ONLINE`, nil

#### Scenario: Failure

- **WHEN** the command exits 1
- **THEN** `ZpoolStatus` returns `UNKNOWN`, nil

### Requirement: Unported zpool subcommands

The client SHALL have `Zpool<Name>(ctx, pool string, args ...string) error` for each `<Name>` in Add, Attach, Checkpoint, Clear, Create, Destroy, Detach, Export, History, Import, Iostat, Labelclear, Offline, Online, Reguid, Remove, Reopen, Replace, Scrub, Set, Split and Upgrade (the other `zpool` methods in `zfs.js`). Each SHALL return an error wrapping `errors.ErrUnsupported` and run nothing.

#### Scenario: Scrub is a stub

- **WHEN** `ZpoolScrub(ctx, "tank")` runs on a strict fake with no expectations
- **THEN** `errors.Is(err, errors.ErrUnsupported)` is true and the fake records no call

### Requirement: Error type

A failed command SHALL return `*zfs.Error{Op Op; Kind error; Err error}`. `Err` is the runner error, `Kind` is `Classify(stderr)` and `Error()` is `Err.Error()`, which keeps upstream's stderr text and timeout wording. `Is(target)` SHALL match `Kind`, and `Unwrap` returns `Err`, so `errors.Is(err, command.ErrTimeout)` works. Errors never contain argv. Ports `zfs.js` `zfsErrorStr`/`zfsError`.

#### Scenario: Timeout

- **WHEN** the runner returns `*command.ExitError{TimedOut: true, Err: command.ErrTimeout}`
- **THEN** `err.Error()` is `Process killed due to timeout.` and `errors.Is(err, command.ErrTimeout)` is true

#### Scenario: Start failure

- **WHEN** the runner returns a plain error wrapping `exec.ErrNotFound`
- **THEN** the result is a `*zfs.Error` with nil `Kind` and `errors.Is(err, exec.ErrNotFound)` true

### Requirement: Error classification

`Classify(stderr string) error` SHALL return the first match in order: `ErrNotExist` (`dataset does not exist`, `could not find any snapshots to destroy`), `ErrExists` (`dataset already exists`, or `destination` and `exists`), `ErrHasDependentClones` (`has dependent clones`), `ErrHasChildren` (`has children`), `ErrBusy` (`dataset is busy`, `target is busy`), `ErrNotMounted` (`not currently mounted`, `not a mountpoint`), else nil. These are the substrings upstream drivers check.

#### Scenario: Recorded stderr table

- **WHEN** `Classify` runs on each file in `testdata/stderr/` (zfs error output, OpenZFS version in a comment line the test strips)
- **THEN** each file gives the sentinel named by its file name, and `unknown.txt` gives nil

#### Scenario: Snapshot with clones

- **WHEN** stderr is `cannot destroy 'tank/a@s': snapshot has dependent clones\nuse '-R' to destroy the following datasets:\ntank/b`
- **THEN** `Classify` returns `ErrHasDependentClones`

### Requirement: Dataset name helpers

`IsSnapshot`, `ExtractSnapshotName`, `ExtractDatasetName`, `ExtractPool`, `ExtractParentDatasetName` and `ExtractLeafName` SHALL behave as upstream. A name contains a snapshot when it has `@`. The snapshot name is the text after the first `@` (the whole input when there is none). Pool, parent and leaf split on `/`. `ErrorString(err)` returns `""` for nil, else `err.Error()`. Ported from `zfs.js` `helpers`.

#### Scenario: Snapshot name

- **WHEN** the input is `tank/a/b@snap`
- **THEN** `IsSnapshot` is true, `ExtractSnapshotName` is `snap`, `ExtractDatasetName` is `tank/a/b`, `ExtractPool` is `tank`, `ExtractParentDatasetName` is `tank/a` and `ExtractLeafName` is `b@snap`

#### Scenario: No snapshot part

- **WHEN** the input is `tank`
- **THEN** `ExtractSnapshotName` is `tank`, `ExtractParentDatasetName` is `` and `IsSnapshot` is false

### Requirement: Typed values

`Value` (a string) SHALL provide `IsSet()`: false for `""` and `-`. `Int64() (int64, bool)` parses a base-10 integer and is not ok when unset or invalid. `Bool() (bool, bool)` treats `true`, `on`, `yes` as true and `false`, `off`, `no` as false, case-insensitively, and is not ok otherwise. `IsPropertyValueSet(string) bool` matches `IsSet`. Ports `zfs.js` `isPropertyValueSet`.

#### Scenario: Conversions

- **WHEN** values `1073741824`, `-`, `TRUE`, `off` and `16K` are converted
- **THEN** `Int64` gives (1073741824, true), (0, false), (0, false), (0, false), (0, false), and `Bool` gives `TRUE` → (true, true) and `off` → (false, true)

### Requirement: Property sets and user properties

`DefaultZFSListProperties()` SHALL return a fresh `["name","used","avail","refer","type","mountpoint"]` and `DefaultZpoolListProperties()` a fresh `["name","size","allocated","free","cap","health","altroot"]`. `IsUserProperty(name)` is true when the name contains `:` (zfsprops(7) `module:property`). Ported from `zfs.js` `DEFAULT_ZFS_LIST_PROPERTIES` and `DEFAULT_ZPOOL_LIST_PROPERTIES`.

#### Scenario: Fresh slices

- **WHEN** a caller changes element 0 of `DefaultZFSListProperties()` and calls it again
- **THEN** the second result still starts with `name`

#### Scenario: User property

- **WHEN** `IsUserProperty` gets `democratic-csi:managed_resource` and `refquota`
- **THEN** it returns true and false

### Requirement: Zvol size

`GenerateZvolSize(capacity int64, blocksize string) (int64, error)` SHALL return `bs * round(capacity / bs)`, where `round` rounds half up like JavaScript `Math.round`, plus `bs` when that is less than `capacity`. Ported from `src/utils/zfs.js` `helpers.generateZvolSize` (used by `controller-zfs/index.js` and `freenas/api.js` in CreateVolume and ControllerExpandVolume).

#### Scenario: Rounded up to the block size

- **WHEN** `GenerateZvolSize(1000000000, "16K")` runs
- **THEN** it returns `1000013824`, nil (61036 blocks of 16384, since 61035.15… rounds down and 61035 × 16384 is less than the capacity)

#### Scenario: Half rounds up

- **WHEN** `GenerateZvolSize(24576, "16k")` runs (exactly 1.5 blocks)
- **THEN** it returns `32768`, nil

#### Scenario: Already aligned

- **WHEN** `GenerateZvolSize(1073741824, "8192")` runs
- **THEN** it returns `1073741824`, nil

### Requirement: Zvol block size names

`GenerateZvolSize` SHALL accept, case-insensitively, `512`, `1024`/`1k`, `2048`/`2k`, `4096`/`4k`, `8192`/`8k`, `16384`/`16k`, `32768`/`32k`, `65536`/`64k` and `131072`/`128k`. Any other block size SHALL return an error naming it; upstream computes `NaN` there, which `zfs create -V` rejects.

#### Scenario: Unknown block size

- **WHEN** `GenerateZvolSize(1073741824, "1M")` runs
- **THEN** it returns an error containing `1M`

### Requirement: Shared interface

`internal/clients/zfs` SHALL declare `API`, the interface of every implemented `zfs` and `zpool` method (not the stubs). Compile-time assertions SHALL show that `*Client` and `*zfstest.ZFS` implement it.

#### Scenario: Both implement API

- **WHEN** the packages build
- **THEN** `var _ zfs.API = (*zfs.Client)(nil)` and `var _ zfs.API = (*zfstest.ZFS)(nil)` compile
