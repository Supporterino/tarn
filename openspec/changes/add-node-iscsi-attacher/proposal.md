## Why

Tarn nodes cannot attach iSCSI volumes yet: `internal/iscsi` is a stub and the Node service only
has the file attachers (`nfs`, `smb`, `lustre`, `hostpath`). Every iSCSI driver
(`zfs-generic-iscsi`, `freenas-*-iscsi`, `truenas-*-iscsi`, `synology-iscsi`) needs upstream's
initiator side (`src/utils/iscsi.js`) and the `case "iscsi"` branches of the Node RPCs in
`src/driver/index.js`, with the same `iscsiadm` argv, the same `/dev/disk/by-path` device names and
the same format/fsck/mount behaviour, so that a PV created by democratic-csi stages on a Tarn node.

## What Changes

- `internal/iscsi`: a `Client` over `command.Runner` porting `src/utils/iscsi.js`:
  `ListInterfaces`, `ShowInterface`, `CreateNodeDBEntry` (attributes incl. CHAP and
  `node.session.*`, with the Red Hat bz 884427 retry), `DeleteNodeDBEntry`, `GetSessions`,
  `GetSession` (portal matching with hostname lookup, upstream fix #393), `GetSessionsDetails`
  (`-m session -P 3` parser), `DiscoverTargets`, `Login`, `Logout`, `RescanSession`, `ParsePortal`,
  `DevicePathByPortalIQNLUN`. Binary name `iscsiadm`, timeout `ISCSI_DEFAULT_TIMEOUT`, CHAP
  passwords redacted from log lines and scrubbed from error text. DNS lookups go through an
  injectable resolver.
- `internal/node`: the `iscsi` attacher. It reads `portal`, `portals`, `iqn` and `lun` from
  `volume_context` and node DB attributes (CHAP) from `node-db.*` keys in `node_stage_secrets`. It
  creates the node DB entry and logs in to each portal (with retries), finds the session, rescans
  it, waits for the device and picks the multipath (dm) device.
- `internal/node`: an `iscsi` block detacher for `NodeUnstageVolume`. It logs out of the session
  and deletes the node DB entry (upstream's 30 s loops), but skips both while another SCSI disk of
  the same session is in use (the "last user" rule; Tarn addition). A sibling disk counts as in use
  when it, or one of its partitions (Stage mounts the last partition of a partitioned LUN, for
  example `/dev/sdc2`), is:
  - mounted directly or through its dm device,
  - bind mounted as a block volume (findmnt source `/dev/<n>` or `…[/<n>]`), or
  - held by a dm device other than the unstaged volume's own.
- `internal/mounter`: `ListMounts` (the full mount table, with bind roots).
- `internal/filesystem`: `GetDeviceHolders` (`/sys/block/<dev>/holders`, or
  `/sys/class/block/<part>/holders` for a partition).
- `internal/node`: the generic block-device mount path that upstream runs for `iscsi`
  (and later `nvmeof`, `zfs-local` zvols): default `ext4`, last-partition selection and
  `expandPartition`, ntfs partitioning, format on first use with `node.format.<fs>.customOptions`,
  fsck per `node.mount.checkFilesystem.<fs>`, the pre-mount FAT grow, the post-mount
  ext/btrfs/xfs grow and the resize2fs superblock-checksum recovery.
- `node.Filesystem` and `node.Mounter` gain the host methods these need (they are already on
  `*filesystem.Filesystem` and `*mounter.Mounter`). `nodetest.Host` implements them.
- Raw block publish, block stats and expand of iSCSI volumes reuse the existing RPCs. They are
  covered by new tests: expand rescans through sysfs or `multipath -r`, as upstream does, with no
  extra `iscsiadm` call.
- An opt-in Linux/root integration test (`targetcli` loopback): stage, write, unstage.
- Change file, roadmap row 08 → done, driver-matrix row for `src/utils/iscsi.js`, intentional
  differences in `docs/compatibility.md`.

## Capabilities

### New Capabilities

- `iscsi-initiator`: the `iscsiadm` wrapper in `internal/iscsi`.
- `node-iscsi-attacher`: the `iscsi` attacher and detacher in `internal/node`, and how iSCSI
  volumes behave in the Node RPCs.

### Modified Capabilities

- `node-service`: the block-device mount staging path (partition, format, fsck, grow) and the
  extended host adapters.
- `mounter`: `ListMounts`.
- `filesystem`: `GetDeviceHolders`.

## Impact

- Repo `tarn` only: `internal/iscsi` (new code), `internal/node` (attacher, detacher,
  block-device staging, host interfaces), `internal/node/nodetest`, `internal/mounter`
  (`ListMounts`), `internal/filesystem` (`GetDeviceHolders`), docs.
- No new modules (stdlib `net`, `net/netip`, `log/slog`, `time`).
- Compatibility (§4, §6, §7): `iscsiadm` argv, `/dev/disk/by-path/ip-<host>:<port>-iscsi-<iqn>-lun-<lun>`
  device paths, the `volume_context` keys `portal`, `portals`, `iqn`, `lun` and the
  `node-db.` secret prefix stay as upstream has them. No new config keys or env vars.
- Deliberate differences, recorded in `docs/compatibility.md`:
  - The "last user" logout rule. Upstream logs out unconditionally, which breaks the other LUNs
    of a shared target, for example with node-manual. With one LUN per target, which every
    upstream driver creates, behaviour is identical.
  - `ShowInterface` skips lines without `=` (upstream throws a `TypeError`).
  - `ParsePortal` rejects a port that is not a number (upstream builds a `NaN` device path).
  - Node DB attributes from secrets are applied in sorted key order (upstream uses
    map-iteration order).
- No driver is wired to the attacher in this change (requests 12, 16, 20 do).
  `interface` in `volume_context` is not read on POSIX, as upstream.
