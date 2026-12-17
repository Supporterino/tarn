## Context

Request 07 built the POSIX Node service with hooks for block transports: `Attacher`,
`BlockDetacher` keyed by lsblk `tran`, and `NamespaceRescanner`. Request 06 ported every
filesystem helper an iSCSI stage needs (`FormatDevice`, `CheckFilesystem`, the partition helpers,
`ExpandPartition`, the dm helpers, `DeviceIsIscsi`, `GetBlockDeviceParent`, `RescanDevice`). The
Go stage path still has a "shortcut" that skips upstream's block-device steps (partition, format,
fsck, grow), because no attacher returned a block device yet. `command.Timeouts.ISCSI` already
loads `ISCSI_DEFAULT_TIMEOUT`.

Upstream sources: `src/utils/iscsi.js`; `src/driver/index.js` `NodeStageVolume` (880–1075,
1500–1762), `NodeUnstageVolume` (2634–2756), `NodeExpandVolume` (3800–3831);
`src/utils/general.js` `retry` and `hostname_lookup`.

## Decisions

**D1 – `internal/iscsi.Client`.** `New(Options{Runner command.Runner, Timeout time.Duration,
Logger *slog.Logger, LookupHost func(ctx, host string) ([]string, error)})`. The methods take ctx
first and return typed values (`Interface`, `Session`, `SessionDetails`, `Target`, `Portal`).
`SessionDetails` keeps upstream's loose shape: `Fields map[string]string` (top level, for example
`target`, `persistent_portal`), `Sections map[string]map[string]string` and `Host *SCSIHost` with
`Devices []SCSIDevice`. It also has `Target()`, `PersistentPortal()` and `AttachedDisks()`
accessors. Parsers are pure functions (`ParseIfaceList`, `ParseSessions`, `ParseSessionsDetails`,
`ParseDiscovery`) tested against fixtures and golden JSON.
- Rejected: an `iscsiadm` path or sudo option. Upstream's default instance (`new ISCSI()`) never
  sets either, and the image's `iscsiadm` wrapper needs the plain name.

**D2 – Secrets.** The log line redacts as upstream does (exact argv match on
`node.session.auth.password`/`_password_in` followed by `--value`). Errors from such a command are
rebuilt from a copy of the `*command.ExitError` with each redacted value replaced in Stdout/Stderr,
so `errors.As` and the exit code survive. `ExitError.Error()` never contains argv (request 04).
- Rejected: scrubbing in the node layer. Only the client knows which argv values are secret.

**D3 – Hostname lookup (fix #393).** `LookupHost` is injected. The default is
`net.DefaultResolver.LookupHost`, and the first address stands in for Node's `dns.lookup`.
IP detection uses `net/netip.ParseAddr` after stripping `[`/`]`. Tests pass a map-backed fake, so
the unit suite never resolves.

**D4 – Generic block-device stage in `internal/node`.** `StageResult` gains `BlockDevice bool`
(upstream's `is_block`). With `BlockDevice` and mount access, `stage.go` runs a new
`stageBlockDeviceMount` (partition → format → fsck → pre-mount FAT grow → mount → grow → resize2fs
recovery). The existing `stageMount` stays unchanged for file devices.
- Rejected: doing this inside the iSCSI attacher. `nvmeof` (09) and `zfs-local` zvols need the
  same steps.
- Rejected: a narrower interface for the attacher. Extending `node.Filesystem`/`node.Mounter` keeps
  one host abstraction, and `nodetest.Host` gets inert defaults.

**D5 – "Last user" logout rule (Tarn addition, answered by the user).** Upstream logs out of every
session that lists the unstaged disk. That breaks other volumes on a multi-LUN target, for example
node-manual. For each matched session, Tarn looks at the *siblings*: the attached disks other than
the unstaged parent. If any sibling is in use, logout and node DB deletion are skipped for that
session, and info `skipping iscsi logout, session <target> <persistent portal> still in use by <s>`
is logged. Unstage still removes the staging path.

The checks cover the sibling disk `/dev/<s>` and each of its partitions: `/dev/<p>` for every child
of type `part` in `GetBlockDevice(/dev/<s>)` (lsblk, already on `node.Filesystem`). Stage mounts the
last partition of a partitioned LUN (`/dev/sdc2`, D4), so checking only the whole disk would log out
under a mounted sibling. Writing `<n>` for the name of the disk or of one of its partitions, a
sibling `<s>` is in use when any of these holds for some `<n>`:
- (a) `DeviceIsMounted(/dev/<n>)`, or the dm device whose `/sys/block/<dm>/slaves` include it
  (`GetDeviceMapperDeviceFromSlaves`) is mounted;
- (b) a `ListMounts` entry has source `/dev/<n>` or a source ending in `[/<n>]`. This is a
  devtmpfs/udev bind of the device node, which is how block staging looks; `findmnt --source`
  cannot match it, hence the new `ListMounts` without `--nofsroot`, read once per `Detach`;
- (c) `GetDeviceHolders(/dev/<n>)` is non-empty after removing the holders of the unstaged parent
  disk (the volume's own dm device). A partition has no `/sys/block/<p>`, so `GetDeviceHolders`
  falls back to `/sys/class/block/<p>/holders`.

The info line always names the sibling disk `<s>`, also when a partition made it in use.

The own-dm exclusion needs no change to the `BlockDetacher` interface, because the parent's holders
are the unstaged volume's dm device. With no sibling, the path is upstream's (30 s loops, 2 s
sleep), and with one LUN per target nothing changes.
- Rejected: "any other attached disk blocks logout". The unstaged LUN's own SCSI device stays
  attached until logout, so two LUNs would block each other forever.
- Rejected: upstream's unconditional logout and a mount-only check. The user asked for block-mode
  protection too.

**D6 – Expand.** Upstream's `NodeExpandVolume` runs no `iscsiadm`: `rescanDevice` writes
`/sys/block/<sd>/device/rescan` and runs `multipath -r` for dm. The existing Go expand already does
exactly this, so the request's "rescan + partition/filesystem expansion" is covered by:
- the existing expand path (tests added),
- stage-time `ExpandPartition` (D4), as upstream.

No session rescan is added, to keep "same iscsiadm invocations as upstream".

**D7 – Retries.** The stage loops use a new `retryDelay(ctx, attempts, delay, fn)` in
`internal/node/retry.go` (upstream `retry` with a plain `retriesDelay`, no condition). The client's
DB-failure loop (1 s, 5 attempts) is a private loop in `internal/iscsi`, because `internal/iscsi`
must not import `internal/node`. All waits use timers with ctx, so `testing/synctest` drives them.

**D8 – Attribute order.** `node.startup=manual` first, then the `node-db.` secrets in sorted key
order. Upstream's order is the protobuf map order (random), and each `-o update` is independent.

**D9 – Small crash and NaN fixes.**
- `ShowInterface` skips lines without `=`.
- `ParsePortal` errors on a port without leading digits (upstream would build an `ip-host:NaN`
  path).
- `RescanSession` rejects only negative ids (upstream's guard is inverted and never fires for
  session objects).

These are recorded in `docs/compatibility.md`.

**D10 – `interface` key.** Upstream's POSIX stage never reads `volume_context.interface`, so
neither does Tarn: reading it would change the `iscsiadm` argv. Windows (request 23) uses it.

**D11 – Wiring.** No driver constructs the attacher yet. Requests 12, 16 and 20 add
`NewISCSIAttacher`/`NewISCSIDetacher` to their `node.Options` with an `iscsi.Client` built from
`command.Local` and `Timeouts.ISCSI`.

## Contract changes

None to external contracts. Kept byte for byte:
- the `iscsiadm` argv,
- the device paths,
- the `volume_context` keys (`portal`, `portals`, `iqn`, `lun`, `node_attach_driver`),
- the `node-db.` secret prefix,
- the UNKNOWN messages,
- the log wording.

Internal Go API changes:
- `StageResult.BlockDevice`,
- the extended `node.Filesystem`/`node.Mounter`,
- new `mounter.ListMounts`,
- new `filesystem.GetDeviceHolders`,
- new `node.ISCSIOptions`, `NewISCSIAttacher`, `NewISCSIDetacher`,
- the `internal/iscsi` API.

## Risks

- The recorded `iscsiadm` fixtures are hand-written from open-iscsi 2.1.x output formats unless an
  implementer can record real output. The `-P 3` parser must be checked against a real host in the
  integration test.
- D5 case (c): when multipathd builds a dm device for every LUN of a shared target, an *unused*
  sibling LUN still has a holder. The session then stays logged in after its last staged volume is
  unstaged. That is a leak, not data loss, and it is accepted as the user's rule. Single-LUN targets
  are unaffected.
- D5 case (b) relies on findmnt printing bind roots as `<fs>[/<name>]`. If a host uses another
  devtmpfs source name, the suffix match still holds, because only the `[/<name>]` suffix is
  compared.
- With `CGO_ENABLED=0`, Go's resolver may order addresses differently from glibc `getaddrinfo`, so a
  dual-stack name may resolve to another family than upstream picks. Only the session match uses it,
  and that match also accepts the literal host.
- Stage sleeps are long: 2 s settle, plus up to 30 s device wait and 15×2 s login per portal. This
  is upstream behaviour, bounded by the CSI call's ctx.
