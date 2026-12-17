# node-iscsi-attacher Specification

## Purpose

TBD - created by archiving change add-node-iscsi-attacher. Update Purpose after archive.

## Requirements

### Requirement: Attacher construction

`node.NewISCSIAttacher(ISCSIOptions{Client, Filesystem, Logger})` SHALL return an `Attacher` named
`iscsi`, and `node.NewISCSIDetacher` (same options) a `BlockDetacher` meant for `Detachers["iscsi"]`.
`Client` is the node-side interface that `*iscsi.Client` implements. A nil `Client` or `Filesystem`
SHALL be an error. Ported from `src/driver/index.js` `getDefaultISCSIInstance`.

#### Scenario: Registered next to file attachers
- **WHEN** `node.New` gets `FileAttachers()` plus `NewISCSIAttacher(...)`
- **THEN** it succeeds and `node_attach_driver: iscsi` is dispatched to the iSCSI attacher

#### Scenario: Missing client
- **WHEN** `NewISCSIAttacher` gets a nil `Client`
- **THEN** it returns an error naming `Client`

### Requirement: Portal list

Stage SHALL build the portals from the trimmed `volume_context.portal` (when non-empty), then each
trimmed comma-separated part of `portals` (when non-empty). It SHALL append `:3260` to every entry
without `:` and remove duplicates, keeping the first occurrence. `iqn` and `lun` are read as is,
and `interface` is not read. Ported from `src/driver/index.js` `NodeStageVolume` (880–915).

#### Scenario: Portal and portals merged
- **WHEN** `portal` is ` 10.0.0.1 ` and `portals` is `10.0.0.1:3260, 10.0.0.2`
- **THEN** the connections are `10.0.0.1:3260` and `10.0.0.2:3260`, in that order

### Requirement: Node DB attributes and CHAP

For each portal, Stage SHALL create the node DB entry with `node.startup=manual` first. Then, for
each normalised secret key starting with `node-db.` (sorted by key), it SHALL add the key without
that prefix and its value. A `node-db.node.startup` secret SHALL replace the value but keep the
first position. Ported from `NodeStageVolume` (928–947).

#### Scenario: CHAP attributes
- **WHEN** secrets are `node-db.node.session.auth.authmethod: CHAP`, `node-db.node.session.auth.username: u1`, `node-db.node.session.auth.password: s3cret`, `mount_flags: x`
- **THEN** after `-o new` the updates are `node.startup manual`, `node.session.auth.authmethod CHAP`, `node.session.auth.password s3cret`, `node.session.auth.username u1`, and no attribute comes from `mount_flags`

#### Scenario: No secrets
- **WHEN** there are no `node-db.` secrets
- **THEN** the only update is `--name node.startup --value manual`

### Requirement: Node DB and login retries

Stage SHALL call `CreateNodeDBEntry` up to 5 times and then `Login` up to 15 times, waiting 2 s
after each failed attempt (ported `GeneralUtils.retry` with a plain delay, honouring ctx). The last
error SHALL be returned. Ported from `NodeStageVolume` (941–955).

#### Scenario: Login succeeds on the third try
- **WHEN** login exits 8 twice and then 0 (under `testing/synctest`)
- **THEN** login ran three times 2 s apart and staging continues

#### Scenario: Login never succeeds
- **WHEN** login fails 15 times
- **THEN** Stage returns the scrubbed login error and runs no `mount`

### Requirement: Session lookup and rescan

After login, Stage SHALL call `GetSession(iqn, portal)`. If there is no session it SHALL return
`UNKNOWN` `unable to find iscsi session for iqn: <iqn>, portal: <portal>`. Otherwise it SHALL run
`RescanSession(<session id>)` and form the device path from the session portal:
`DevicePathByPortalIQNLUN(<host>:<port> of ParsePortal(session portal), iqn, lun, false)`. Ported from
`NodeStageVolume` (957–981).

#### Scenario: Device path from the session portal
- **WHEN** portal `san.example:3260` resolves to the session `[3] 10.0.0.1:3260,1` for `iqn.x:v1`, LUN `0`
- **THEN** `iscsiadm -m session -r 3 --rescan` runs and the attacher waits for `/dev/disk/by-path/ip-10.0.0.1:3260-iscsi-iqn.x:v1-lun-0`

#### Scenario: No session
- **WHEN** login succeeds but `GetSession` finds nothing
- **THEN** Stage returns `UNKNOWN` with the message above

### Requirement: Device wait

Stage SHALL check the device path with `PathExists`. While it is missing it SHALL sleep 2 s and
check again. After more than 30 s it SHALL log warn `hit timeout waiting for device node to appear:
<path>` and drop that portal. A found device is replaced by its `Realpath`, and info `successfully
logged into portal <portal> and created device <path> with realpath <real>` is logged. Ported from
`NodeStageVolume` (984–1015).

#### Scenario: Device appears late
- **WHEN** the path appears on the third check (under `testing/synctest`)
- **THEN** the realpath `/dev/sdb` is used and the info line is logged

#### Scenario: Device never appears
- **WHEN** the path never appears for the only portal
- **THEN** the warn line is logged and Stage fails as in "Device collection"

### Requirement: Device collection

After all portals, Stage SHALL sleep 2 s and remove duplicate devices. No device SHALL return
`UNKNOWN` `unable to attach any iscsi devices`. Fewer devices than portals SHALL log warn `failed to
attach all iscsi devices/targets/portals` and continue. Ported from `NodeStageVolume` (1017–1046).

#### Scenario: One of two portals failed
- **WHEN** two portals are configured and only the first yields a device
- **THEN** the warn line is logged and staging continues with the multipath lookup

### Requirement: Multipath device selection

Stage SHALL use multipath when there is more than one portal, or when a found device is in
`GetAllDeviceMapperSlaveDevices`. The device is then `GetDeviceMapperDeviceFromSlaves(devices,
false)`, and an empty result SHALL return `UNKNOWN` `failed to discover multipath device`.
Otherwise the single device is used. Ported from `NodeStageVolume` (1048–1073).

#### Scenario: Two portals
- **WHEN** portals `10.0.0.1:3260,10.0.0.2:3260` yield `/dev/sdb` and `/dev/sdc`, both slaves of `dm-0`
- **THEN** the staged device is `/dev/dm-0`

#### Scenario: Single portal already under multipath
- **WHEN** one portal yields `/dev/sdb` and `sdb` is a dm slave of `dm-1`
- **THEN** the staged device is `/dev/dm-1`

#### Scenario: Single plain device
- **WHEN** one portal yields `/dev/sdb` and no dm device has it as a slave
- **THEN** the staged device is `/dev/sdb`

### Requirement: Stage result

The attacher SHALL return `StageResult{Device, BlockDevice: true}` with `Done` false. Mount access
then follows the node-service block-device mount path (default `ext4`), and block access binds the
device to `<staging>/block_device`. Ported from `NodeStageVolume` (1500–1762, `is_block` for
`iscsi`).

#### Scenario: Mount access, first stage
- **WHEN** a single-portal volume with an unformatted `/dev/sdb` and no fs type is staged
- **THEN** `mkfs.ext4 -m 0 /dev/sdb` and `mount -t ext4 -o defaults /dev/sdb <staging>` run

#### Scenario: Block access
- **WHEN** the same volume is staged with a block capability
- **THEN** no `mkfs` runs and `mount --bind -o defaults /dev/sdb <staging>/block_device` runs

#### Scenario: Re-stage is idempotent
- **WHEN** an already staged volume is staged again (login exits 15, the device is formatted and mounted at staging)
- **THEN** no `mkfs`, fsck or `mount` runs and the RPC succeeds

### Requirement: iSCSI detacher session match

`Detach(dev)` SHALL return `(false, nil)` without iscsiadm when `DeviceIsIscsi(dev.Path)` is false.
Otherwise it SHALL take the name of `GetBlockDeviceParent(dev.Path)` and, for each
`GetSessionsDetails` session that lists that name as an attached disk, apply the last-user rule and
then log out. Ported from `src/driver/index.js` `NodeUnstageVolume` (2660–2756).

#### Scenario: Single-LUN logout
- **WHEN** a mount-staged volume on `/dev/sdb` is unstaged and its only session (target `iqn.x:v1`, persistent portal `10.0.0.1:3260,1`) lists just `sdb`
- **THEN** the Fake sees `umount`, `iscsiadm -m node -T iqn.x:v1 -p 10.0.0.1:3260,1 -u`, then `iscsiadm -m node -T iqn.x:v1 -p 10.0.0.1:3260,1 -o delete`

#### Scenario: Multipath logs out every path
- **WHEN** a volume on `dm-0` with slaves `sdb` (session A) and `sdc` (session B) is unstaged
- **THEN** both sessions are logged out and both node DB entries are deleted

### Requirement: Last-user logout rule

For each matched session, the detacher SHALL check every sibling: an attached disk of that session
other than the unstaged parent. If any sibling is in use, it SHALL skip logout and node DB deletion
for that session and log info `skipping iscsi logout, session <target> <persistent portal> still in
use by <sibling name>`. Unstage then still removes the staging path. Tarn addition; see `design.md`
D5.

#### Scenario: No sibling (upstream path)
- **WHEN** the matched session lists only the unstaged disk `sdb`
- **THEN** logout and node DB deletion run exactly as in "Logout and delete loops", and no sibling check runs

#### Scenario: Sibling present but idle
- **WHEN** the session also lists `sdc`, and neither `sdc` nor any of its partitions is mounted, bind mounted or held
- **THEN** logout and node DB deletion run

#### Scenario: Staging removed while skipping
- **WHEN** logout is skipped because a sibling is in use
- **THEN** `rmdir <staging>` still runs and the RPC succeeds

### Requirement: Sibling in use by a mount

A sibling's devices are `/dev/<s>` and each of its partitions, `/dev/<p>` for every `part` child of
`GetBlockDevice("/dev/<s>")`. The sibling SHALL be in use when `DeviceIsMounted` is true for one of
its devices, or when `GetDeviceMapperDeviceFromSlaves([<device>], false)` names a dm device for
which `DeviceIsMounted` is true. The info line names `<s>`. Tarn addition (last-user rule, case a).

#### Scenario: Sibling filesystem mount
- **WHEN** LUN 0 (`sdb`) is unstaged while LUN 1 (`sdc`) of the same session is mounted ext4 at another staging path
- **THEN** no `iscsiadm -u` or `-o delete` runs, the info line names `sdc`, and the RPC succeeds

#### Scenario: Sibling mounted through its dm device
- **WHEN** `sdc` is a slave of `dm-1` and `dm-1` is mounted
- **THEN** logout is skipped and the info line names `sdc`

#### Scenario: Sibling partition mounted
- **WHEN** `sdc` has partitions `sdc1` and `sdc2`, and `/dev/sdc2` is mounted ext4 at another staging path while `/dev/sdc` itself is not mounted
- **THEN** no `iscsiadm -u` or `-o delete` runs and the info line names `sdc`

### Requirement: Sibling in use by a block bind mount

A sibling SHALL be in use when the `ListMounts` table has an entry whose source is `/dev/<n>`, or
ends in `[/<n>]` (a devtmpfs or udev bind of `/dev/<n>`, which is how block staging appears), where
`<n>` is `<s>` or the name of one of its partitions (as in "Sibling in use by a mount"). The table
SHALL be read at most once per `Detach` call. Tarn addition (last-user rule, case b).

#### Scenario: Sibling block bind mount
- **WHEN** `findmnt --list` shows source `udev[/sdc]` at `/var/lib/kubelet/plugins/kubernetes.io/csi/staging/v2/block_device`
- **THEN** logout is skipped and the info line names `sdc`

#### Scenario: Sibling partition block bind mount
- **WHEN** `sdc` has partition `sdc1` and `findmnt --list` shows source `udev[/sdc1]` and no entry for `sdc`
- **THEN** logout is skipped and the info line names `sdc`

### Requirement: Sibling in use by a device-mapper holder

A sibling SHALL be in use when `GetDeviceHolders` of `/dev/<s>` or of one of its partitions (as in
"Sibling in use by a mount") is not empty after removing every holder of the unstaged parent disk,
that is, the unstaged volume's own dm device. Tarn addition (last-user rule, case c).

#### Scenario: Sibling via multipath dm
- **WHEN** the unstaged `sdb` is held by `dm-0`, the sibling `sdc` is held by `dm-1`, and nothing is mounted
- **THEN** logout is skipped and the info line names `sdc`

#### Scenario: Own dm device excluded
- **WHEN** the sibling's only holder is `dm-0`, which also holds the unstaged `sdb`
- **THEN** that holder does not make the sibling in use

#### Scenario: Sibling partition held by a dm device
- **WHEN** the sibling `sdc` has no holders but its partition `sdc1` is held by `dm-2`, and nothing is mounted
- **THEN** logout is skipped and the info line names `sdc`

### Requirement: Logout and delete loops

Logout and node DB deletion SHALL each be retried every 2 s for up to 30 s. Running out of time
SHALL end the loop silently, without an error. `Detach` SHALL return `handledAll` false. Ported from
`NodeUnstageVolume` (2700–2752).

#### Scenario: Logout keeps failing
- **WHEN** logout always fails (under `testing/synctest`)
- **THEN** it is retried until 30 s have passed, deletion still runs and the RPC succeeds

### Requirement: Block publish, stats and expand of iSCSI volumes

Publish, `NodeGetVolumeStats` and `NodeExpandVolume` SHALL behave for iSCSI volumes as the existing
node-service requirements state. Expand SHALL rescan through `RescanDevice` (dm slaves first, then
`multipath -r` for the dm device) and grow the filesystem, and SHALL run no `iscsiadm`. Ported from
`src/driver/index.js` `NodePublishVolume`, `NodeGetVolumeStats`, `NodeExpandVolume`.

#### Scenario: Block publish
- **WHEN** a block-staged iSCSI volume is published read-only
- **THEN** `mount --bind -o defaults,ro <staging>/block_device <target>` runs

#### Scenario: Block stats
- **WHEN** stats are requested for the published block target
- **THEN** the response has one `BYTES` usage with `total` equal to the `lsblk` size of `/dev/sdb`

#### Scenario: Multipath expand
- **WHEN** a mount-staged ext4 volume on `dm-0` (slaves `sdb`, `sdc`) is expanded
- **THEN** `sdb` and `sdc` are rescanned through sysfs, then `multipath -r /dev/dm-0` runs, then `resize2fs /dev/dm-0`, and no `iscsiadm` runs

### Requirement: CHAP secrets never logged

No log record or returned error from staging or unstaging an iSCSI volume SHALL contain the value of
`node-db.node.session.auth.password` or `node-db.node.session.auth.password_in`. Ported from
`src/utils/iscsi.js` `exec`, extended to errors.

#### Scenario: Failed CHAP update
- **WHEN** the update of the CHAP password fails with stderr echoing it and Stage returns the error
- **THEN** neither the captured logs nor the RPC error contain the password

### Requirement: iSCSI integration test

Behind the `integration` build tag, `TARN_INTEGRATION=1` and root on Linux, a test SHALL create a
`targetcli` fileio LUN on `127.0.0.1:3260`. It SHALL then stage it with mount access through the
real host tools, write and read back a file, unstage it, and assert that no session remains. It
SHALL remove the target afterwards.

#### Scenario: Skipped by default
- **WHEN** `go test ./internal/node/...` runs without `TARN_INTEGRATION=1`
- **THEN** the iSCSI integration test does not run

#### Scenario: Loopback round trip
- **WHEN** it runs as root on Linux with `targetcli` and `iscsid`
- **THEN** stage, write, unstage succeed and `iscsiadm -m session` exits 21 afterwards
