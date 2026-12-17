## Why

The node service (request 07) and every block attacher after it (08, 09, 14, 22) need to query
the mount table, mount and unmount, inspect block devices, format, fsck, grow partitions and
filesystems, and read usage statistics exactly as democratic-csi does. Upstream keeps all of this
in `src/utils/mount.js` (`Mount`) and `src/utils/filesystem.js` (`Filesystem`); Tarn has only
empty `internal/mounter` and `internal/filesystem` packages. Without them no node RPC can be
ported, and any drift in argv, default options or "not mounted" handling would change what the
host sees.

## What Changes

- `internal/filesystem`: a `Filesystem` built on `command.Runner` that ports every Linux method of
  upstream `Filesystem`: `Realpath`, `PathExists`, path helpers (`ln -s`, `rm`, `touch`,
  `dirname`, `mkdir`, `rmdir`), `lsblk` queries, `IsBlockDevice` (with upstream's effective
  behaviour), device-mapper helpers (read from `/dev/mapper` and `/sys/block` without a shell),
  partition helpers and `sfdisk` partitioning, `DeviceIsFormatted` with
  `FILESYSTEM_TYPE_DETECTION_STRATEGY`, `DeviceIsIscsi`/`DeviceIsNVMEoF`/`GetBlockDeviceParent`,
  `blkid` info, `FormatDevice`, `CheckFilesystem`, `RescanDevice`, `ExpandPartition`,
  `ExpandFilesystem`, `GetInodeInfo`.
- `internal/mounter`: a `Mounter` that ports upstream `Mount`: `findmnt` queries
  (`DeviceIsMounted`, `GetDeviceMounts`, `PathIsMounted`, `DeviceIsMountedAtPath`,
  `GetMountDetails`, `GetMountOptions`, `GetMountPointDevice`, `GetMountPointFsType`,
  `IsBindMountedBlockDevice`), mount option parsing and queries, `Mount`, `BindMount`, `Umount`
  (exit 32 is success) and `UmountWithFallback` (busy retries, then `--force --lazy` for stale
  NFS, ported from `src/driver/index.js` NodeUnstageVolume/NodeUnpublishVolume).
- Upstream default mount and format options as pure helpers (`defaults`, `nouuid` for xfs,
  `ntfs` → `ntfs3`, bind `defaults`/`ro`, `-m 0` for ext*, `-I` for vfat).
- Tool output parsers (`findmnt -J`, `lsblk -J`, `blkid -o export`, `df -i`, `xfs_info`) as
  pure, build-tag-free functions tested against recorded output in `testdata/`.
- One Tarn addition without an upstream counterpart (asked for in the clarifications):
  `ParseXfsInfo` and `GetXfsInfo` (`xfs_info <path>`) report the XFS geometry (block size, data
  blocks, allocation groups, inode/sector/log sizes). Nothing in this change's ported paths calls
  it; the integration test uses it to verify `xfs_growfs`.
- Timeouts: `MOUNT_DEFAULT_TIMEOUT` (default 30 s) bounds `findmnt`/`mount`/`umount`;
  `FILESYSTEM_DEFAULT_TIMEOUT` bounds filesystem tools only when set (default none), as
  `docs/compatibility.md` already states.
- Linux-only host access (`/dev`, `/sys` writes, host constructors) in `_linux.go` with
  `_other.go` stubs returning `errors.ErrUnsupported`.
- Opt-in integration test on a loop device; change file; roadmap row 06 → done; one new
  intentional-difference row in `docs/compatibility.md` (`pathIsMounted` exit 32).

## Capabilities

### New Capabilities

- `filesystem`: block device inspection, formatting, fsck, partition and filesystem expansion,
  inode statistics, XFS geometry and path helpers (`internal/filesystem`).
- `mounter`: mount-table queries, mount option handling, mount, bind mount and unmount with
  upstream's fallbacks (`internal/mounter`).

### Modified Capabilities

- none

## Impact

- Repo `tarn` only: new code in `internal/filesystem` and `internal/mounter`; docs
  (`docs/roadmap.md`, `docs/compatibility.md`, `.changes/unreleased/`).
- No CSI API, config key, env var or stored-state change. `MOUNT_DEFAULT_TIMEOUT`,
  `FILESYSTEM_DEFAULT_TIMEOUT` and `FILESYSTEM_TYPE_DETECTION_STRATEGY` keep their upstream names
  and meaning; the `node.format.<fs>.customOptions` and `node.mount.checkFilesystem.<fs>.*` values
  are passed in as arguments (request 07 reads the config).
- No new modules: `k8s.io/mount-utils`, `k8s.io/utils` and `golang.org/x/sys` are allowed but not
  needed (see design).
- One deliberate behaviour difference, listed in `docs/compatibility.md`: `PathIsMounted` returns
  false for `findmnt` exit 32 with "No such file or directory" where upstream crashes on
  `String.prototype.contains`.
