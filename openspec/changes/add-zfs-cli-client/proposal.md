## Why

Every zfs-backed driver (zfs-generic, zfs-local, the TrueNAS ssh drivers, zfs-local-ephemeral-inline)
runs `zfs` and `zpool` through upstream's `Zetabyte` helper (`src/utils/zfs.js`). It builds argv, adds
`chroot` and `sudo`, parses `-H -p` output and leaves error handling to substring checks in each
driver. Request 10 (the shared ZFS controller) cannot start until a typed Go client, its error
classification and an in-memory fake exist. Upstream also runs `zfs send | zfs receive` through
`/bin/sh -c`, which ADR 0006 forbids, so the port needs a structured pipeline primitive.

## What Changes

- `internal/clients/zfs`: `Client` over a `command.Runner` with typed methods for `zfs create`,
  `destroy`, `snapshot`, `rollback`, `clone`, `promote`, `rename`, `list`, `set`, `get`, `inherit`,
  `unmount`, `upgrade`, `remap` and `send | receive`, plus `zpool list`, `get` and `status`. The other
  upstream `zpool` methods are listed and return `errors.ErrUnsupported` without running anything.
- Upstream argv, byte for byte: flag order, `-Hp` on every list/get, `-p` on every destroy,
  `-o name,property,value,received,source` on `zfs get`, `all` for empty property lists, and the
  default list property sets. Upstream's `idempotent` tolerance (exists on create/snapshot/clone,
  missing on destroy, not mounted on unmount) is kept.
- Options from the driver config: `zfs.cli.sudoEnabled` and `zfs.cli.paths.{zfs,zpool,sudo,chroot}`
  (the keys zfs-generic and freenas-ssh read), with upstream's default paths and the 10-minute
  command timeout. `zfs.chroot` is not read there; the client takes a `Chroot` option that
  `zfs-local-ephemeral-inline` sets itself, including its `DEMOCRATIC_CSI_IS_CONTAINER` rule.
  Commands are prefixed `chroot <dir>` first and `sudo -n` outermost, as upstream `exec` does.
- Parsing of `-H -p` tables and `zfs get` rows. Values convert to `int64` and `bool`, with `-` and
  empty treated as unset. Helpers for snapshot and dataset names and user property detection.
- A typed `*zfs.Error` with sentinels drivers branch on via `errors.Is`: `ErrNotExist`,
  `ErrExists`, `ErrBusy`, `ErrHasDependentClones`, `ErrHasChildren`, `ErrNotMounted`. Its
  message text stays the upstream one, so existing log searches keep working.
- `internal/command`: a `Pipeline{From, To, Timeout}` type and `PipeRunner` interface, implemented
  by `command.Local` (two processes joined by a pipe) and `command.Fake`. `internal/sshexec`
  implements it as one remote line built from two quoted argv lists. `send | receive` is the only
  user.
- `internal/clients/zfs/zfstest`: an in-memory ZFS. It models pools, filesystems, volumes,
  snapshots, clones, `origin`, promote, user and native properties with inheritance, and
  `used`/`available` accounting. It implements the same `zfs.API` interface and gives the same
  errors as real ZFS for the operations the controller uses.
- `internal/driver/zfs`: the 21 `democratic-csi:*` property names and the two snapshot prefixes
  from `docs/compatibility.md` §5, as constants in one place. A test checks them against the
  compatibility page.
- Docs: ADR 0019 (structured two-stage pipelines), `ARCHITECTURE.md` running-programs note,
  an intentional-difference row for `send | receive` in `docs/compatibility.md`, roadmap row 05,
  one change file.

## Capabilities

### New Capabilities

- `zfs-client`: the `internal/clients/zfs` client, its options, argv, parsing, helpers and error
  classification.
- `zfs-fake`: the in-memory ZFS in `internal/clients/zfs/zfstest`.
- `zfs-properties`: the `democratic-csi:*` ZFS user property names and snapshot prefixes as Go
  constants in `internal/driver/zfs`.

### Modified Capabilities

- `command-runner`: adds the `Pipeline` type, the `PipeRunner` interface, `Local.RunPipeline` and
  `Fake.RunPipeline`.
- `ssh-runner`: adds `Client.RunPipeline` (one remote pipeline line from two quoted argv lists).

## Impact

- Repo `tarn`: new code in `internal/clients/zfs`, `internal/clients/zfs/zfstest` and
  `internal/driver/zfs` (currently `doc.go` stubs). The `command` and `sshexec` packages gain new
  API; existing behaviour does not change.
- No new modules (standard library only).
- Config: reads `zfs.cli.sudoEnabled` and `zfs.cli.paths.*` (upstream keys, unchanged meaning);
  `zfs.chroot` is left to the ephemeral-inline driver request. No new keys and no env vars.
- Storage system: issues the same `zfs`/`zpool` commands upstream issues. ZFS property names and
  value formats are unchanged (`docs/compatibility.md` §5). `send | receive` runs as two
  processes (local) or a quoted remote pipeline instead of `/bin/sh -c`. This is listed as an
  intentional difference.
- No CSI API, volume id or `volume_context` change. No driver uses the client yet (request 10).
