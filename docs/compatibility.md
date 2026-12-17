# Compatibility contract

Tarn is a drop-in replacement for democratic-csi `next` at commit `8797b2c` (upstream 1.9.5).
An operator must be able to change only the image (`democraticcsi/democratic-csi` →
`ghcr.io/supporterino/tarn`) of an existing Helm release and keep every existing volume,
snapshot and StorageClass working. Which names are Tarn and which stay democratic-csi is decided
in ADR 0015; the versioning promise (parity until `1.0.0`, opt-in features after) is there too.

Everything on this page is a requirement. A request that changes any of it must say so in its
proposal, and the change needs an ADR in `docs/decisions/`. Where the port deliberately breaks
compatibility, the break is listed under [Intentional differences](#intentional-differences).

Upstream file references are relative to `reference/democratic-csi/`.

## 1. Command line and environment

Source: `bin/democratic-csi` (yargs).

Every env var below is also read with the `TARN_` prefix instead of `DEMOCRATIC_CSI_`
(`TARN_CSI_NAME`, …); precedence is flag > `TARN_*` > `DEMOCRATIC_CSI_*`.

| Flag | Env (`DEMOCRATIC_CSI_` prefix) | Type | Required | Default |
| --- | --- | --- | --- | --- |
| `--driver-config-file` | `DEMOCRATIC_CSI_DRIVER_CONFIG_FILE` | path | yes | |
| `--log-level` | `DEMOCRATIC_CSI_LOG_LEVEL` | `error\|warn\|info\|verbose\|debug\|silly` | no | `info` |
| `--csi-version` | `DEMOCRATIC_CSI_CSI_VERSION` | semver | yes | (`CSI_VERSION` env wins, then flag, then `1.5.0`) |
| `--csi-name` | `DEMOCRATIC_CSI_CSI_NAME` | string | yes | |
| `--csi-mode` | `DEMOCRATIC_CSI_CSI_MODE` | array of `controller\|node` | yes | `controller node` |
| `--server-address` | `DEMOCRATIC_CSI_SERVER_ADDRESS` | host | no | |
| `--server-port` | `DEMOCRATIC_CSI_SERVER_PORT` | number | no | |
| `--server-socket` | `DEMOCRATIC_CSI_SERVER_SOCKET` | path or `unix://` URI | no | |
| `--server-socket-permissions-mode` | `DEMOCRATIC_CSI_SERVER_SOCKET_PERMISSIONS_MODE` | octal string | no | `0600` |
| `--version`, `--help` | | | | |

Rules to keep:

- At least one of `--server-socket` or `--server-address`+`--server-port` must be given, else
  print `must listen on tcp and/or unix socket` and exit 1.
- Both listeners may be active at once.
- `--csi-mode` accepts the yargs array forms used by the Helm chart:
  `--csi-mode=controller`, `--csi-mode=controller --csi-mode=node`, and
  `--csi-mode controller node`.
- `--csi-version` accepts every value upstream accepts (`0.2.0` … `1.11.0`) plus `1.12.0` …
  `1.14.0`. It does not select a proto (the port always speaks `csi.v1`, see
  [Intentional differences](#intentional-differences)); it **gates advertised capabilities**
  exactly as upstream does with `semver.satisfies(csiVersion, …)`:
  `>=1.2.0` LIST_VOLUMES_PUBLISHED_NODES handling, `>=1.3.0` GET_VOLUME (VOLUME_CONDITION is not advertised, see
  [Intentional differences](#intentional-differences)),
  `>=1.5.0` SINGLE_NODE_MULTI_WRITER and VOLUME_MOUNT_GROUP. Search `semver.satisfies` in `src/`
  for the full list.
- When `CONTAINER_SANDBOX_MOUNT_POINT` is set (Windows HostProcess), the config path is prefixed
  with it after stripping the drive letter.

Environment variables read by upstream that the port honours with the same meaning:

| Variable | Meaning |
| --- | --- |
| `CSI_VERSION` | overrides `--csi-version` |
| `CSI_NODE_ID` | node id for NodeGetInfo (default: hostname) |
| `CSI_SANITY` | `1` selects the in-memory volume context driver |
| `KUBERNETES_SERVICE_HOST`/`_PORT` | presence selects the `kubernetes` volume context driver |
| `CONTAINER_SANDBOX_MOUNT_POINT` | Windows HostProcess path prefix |
| `DEMOCRATIC_CSI_IS_CONTAINER` | running inside the published image |
| `MOUNT_DEFAULT_TIMEOUT`, `FILESYSTEM_DEFAULT_TIMEOUT`, `ISCSI_DEFAULT_TIMEOUT`, `NVMEOF_DEFAULT_TIMEOUT`, `RESTIC_DEFAULT_TIMEOUT`, `KOPIA_DEFAULT_TIMEOUT` | per-tool command timeouts in ms; digits only, `0` or empty keeps the default, any other value logs `invalid <VAR> set: <value>` and keeps the default (ported from `src/utils/mount.js`). Defaults: mount, iSCSI, NVMe-oF 30 s; restic, kopia 90 s; filesystem none |
| `FILESYSTEM_TYPE_DETECTION_STRATEGY` | how the fs type of a device is detected: `lsblk` (default; needs udev data) or `blkid`; any other value fails formatting checks with `unknown filesystem detection strategy: <value>` |
| `SSH_REUSE_CONNECTION` | one connection per `sshConnection` is reused for all commands unless the value is exactly `0`; then every command gets its own connection (upstream `exec`/`_nexec`) |

Node.js-only variables (`NODE_OPTIONS_CSI_*`, `MANUAL_GC*`, `LOG_MEMORY_USAGE*`,
`LOG_GRPC_SESSIONS`, `GRPC_IMPLEMENTATION`, `NODE_ENV`) are accepted and ignored; the port logs
one debug line naming each one it sees.

## 2. Driver config file

Source: `bin/democratic-csi`, `src/utils/general.js` (`expandenv`).

- YAML, one document. Parsed with YAML 1.2 core-schema semantics (as js-yaml 4 does):
  `yes`/`no`/`on`/`off` are strings, not booleans.
- After parsing, **every string value** anywhere in the tree is transformed:
  1. `expandenv`: every match of `\$\{?[a-zA-Z_]+[a-zA-Z0-9_]*\}?` is replaced by the env value
     of the name with non-word characters removed, or by the empty string when unset or empty.
     This is deliberately quirky (`pa$word` becomes `pa`, `$HOST}` expands) and must be
     reproduced byte for byte.
  2. `JSON.parse` of the result; on success the parsed value replaces the string
     (`"true"` → `true`, `" 42 "` → `42`, `"null"` → `null`, `'{"a":1}'` → object), on failure the
     expanded string is kept (`"007"` stays a string because JSON forbids leading zeros).
  The golden file `internal/config/testdata/expandenv-golden.json` is generated from upstream
  code and is the test oracle.
- New Tarn-only settings live under a top-level `tarn` key, which upstream ignores (so a config
  stays usable with the upstream image). The first one is `tarn.controller.locking` (ADR 0016).
- `sshConnection` keys read: `host`, `port` (22), `username`, `password`, `privateKey`,
  `passphrase` (for encrypted keys, as ssh2), `keepaliveInterval` (ms, 10000; 0 disables),
  `readyTimeout` (ms, 20000), plus the Tarn-only `hostKey` and `knownHostsFile` (ADR 0018; the
  one exception to the "under `tarn`" rule; mutually exclusive; without either, any host key is
  accepted as upstream does). Numbers are accepted for string keys (a JSON-coerced
  `password: "123456"` stays `123456`).
- Unknown keys are ignored. Every file in `examples/*.yaml` (driver configs) and
  `ci/configs/**/*.yaml` must load and select its driver.
- Top-level keys in use: `driver`, `instance_id`, `service`, `csi`, `node`, `zfs`,
  `sshConnection`, `httpConnection`, `nfs`, `smb`, `iscsi`, `nvmeof`, `synology`, `local-hostpath`,
  `lustre`, `objectivefs`, `containerd`, `vhd`, `_private`. Keys under `_private` are internal and
  undocumented upstream but in use (`_private.csi.volume.idTemplate`,
  `_private.csi.volume.idHash.strategy`, `_private.csi.volume.volumeContext.driver`,
  `_private.csi.volume.deleteStrategy`, `_private.volume_context.<id>`); keep them working.
- Option overlays from StorageClass parameters are limited to the upstream allow-list
  (`zfs.zvolBlocksize`, `getMergedDriverOptions`).

## 3. Driver names

`driver.New` must accept exactly these names (`src/driver/factory.js`); any other name fails with
`invalid csi driver: <name>`.

| Names | Upstream class |
| --- | --- |
| `freenas-nfs`, `freenas-smb`, `freenas-iscsi`, `freenas-nvmeof`, `truenas-nfs`, `truenas-smb`, `truenas-iscsi`, `truenas-nvmeof` | `FreeNASSshDriver` |
| `freenas-api-nfs`, `freenas-api-smb`, `freenas-api-iscsi`, `freenas-api-nvmeof`, `truenas-api-nfs`, `truenas-api-smb`, `truenas-api-iscsi`, `truenas-api-nvmeof` | `FreeNASApiDriver` |
| `synology-nfs`, `synology-smb`, `synology-iscsi` | `ControllerSynologyDriver` |
| `zfs-generic-nfs`, `zfs-generic-smb`, `zfs-generic-iscsi`, `zfs-generic-nvmeof` | `ControllerZfsGenericDriver` |
| `zfs-local-dataset`, `zfs-local-zvol` | `ControllerZfsLocalDriver` |
| `zfs-local-ephemeral-inline` | `ZfsLocalEphemeralInlineDriver` |
| `nfs-client`, `smb-client`, `lustre-client`, `local-hostpath` | `ControllerClientCommonDriver` subclasses |
| `objectivefs` | `ControllerObjectiveFSDriver` |
| `containerd-oci-ephemeral-inline` | `EphemeralInlineContainerDOciDriver` |
| `vhd-ephemeral-inline` | `EphemeralInlineVHDDriver` |
| `node-manual` | `NodeManualDriver` |

That is 34 names. A recognised name whose implementation has not landed yet fails at startup with
`driver <name> is not implemented in this build` (exit 1), never with "invalid".

## 4. CSI behaviour

- Identity: `GetPluginInfo` returns `name = --csi-name` and the build version; capabilities come
  from `service.identity.capabilities` with upstream's per-driver defaults.
- Controller and Node capabilities come from `service.controller.capabilities.rpc` and
  `service.node.capabilities.rpc` with upstream's per-driver defaults (see each driver's
  constructor), gated by `--csi-version` as above.
- Error codes and messages: return the same `codes.*` upstream returns for the same input
  (`INVALID_ARGUMENT` for bad names/capabilities, `NOT_FOUND`, `ALREADY_EXISTS` for a name reused
  with different parameters, `OUT_OF_RANGE` for capacity, `ABORTED` for operation locks, …).
  Messages should match upstream where tests or users can observe them (operation-lock messages,
  volume id validation messages); elsewhere, clearer is fine.
- Operation lock keys (`src/utils/general.js` `lockKeysFromRequest`): `create_volume_name_<name>`,
  `volume_id_<id>`, `create_snapshot_name_<name>` + `volume_id_<source>`,
  `snapshot_id_<id>`. Lock scope is the process, as upstream, with the `memory` backend; with
  the `kubernetes` backend (ADR 0016) the same keys are held across controller replicas.

### Volume ids

Source: `src/driver/index.js` `getVolumeIdFromCall`.

1. Start with `CreateVolumeRequest.name`; empty → `INVALID_ARGUMENT volume name is required`.
2. If `_private.csi.volume.idTemplate` is set, render it as Handlebars with
   `{name, parameters}`; empty result → `INVALID_ARGUMENT`.
3. If `_private.csi.volume.idHash.strategy` is `md5`, `crc8`, `crc16` or `crc32`
   (case-insensitive), hash; crc results are **decimal strings**. Unknown strategy →
   `INVALID_ARGUMENT`. Oracle: `internal/volumeid/testdata/upstream-golden.json`.
4. Length 1–128, only `[A-Za-z0-9_-]`, first character alphanumeric; the error messages list the
   distinct invalid characters as upstream does.

### Handlebars

Templates in configs are Handlebars 4.7.8: `_private.csi.volume.idTemplate`,
`iscsi.nameTemplate`, `nvmeof.nameTemplate`, `smb.nameTemplate`, `nfs.shareCommentTemplate`,
`iscsi.extentCommentTemplate`, `smb.shareAuxiliaryConfigurationTemplate`, and every value of
`zfs.datasetProperties` and `zfs.snapshotProperties`. (Synology's `iscsi.lunTemplate`,
`targetTemplate` and `lunSnapshotTemplate` are attribute objects, not Handlebars.) The port must render them
identically, **including HTML escaping in `{{ }}`** (`&`→`&amp;`, `<`→`&lt;`, `>`→`&gt;`,
`"`→`&quot;`, `'`→`&#x27;`, `` ` ``→`&#x60;`, `=`→`&#x3D;`) and no escaping in `{{{ }}}`.
Oracle: `internal/tmpl/testdata/upstream-golden.json`.

## 5. State stored on the storage system

These names are read back by later calls and by older upstream versions. Never rename them,
never change their value formats.

ZFS user properties (`src/driver/controller-zfs/index.js`, `src/driver/freenas/api.js`,
`src/driver/freenas/websocket/share.js`, `src/driver/controller-zfs-generic/index.js`):

```
democratic-csi:managed_resource
democratic-csi:provision_success
democratic-csi:csi_volume_name
democratic-csi:csi_share_volume_context
democratic-csi:csi_volume_content_source_type
democratic-csi:csi_volume_content_source_id
democratic-csi:csi_snapshot_name
democratic-csi:csi_snapshot_source_volume_id
democratic-csi:volume_context_provisioner_driver
democratic-csi:volume_context_provisioner_instance_id
democratic-csi:iscsi_assets_name
democratic-csi:nvmeof_assets_name
democratic-csi:freenas_nfs_share_id
democratic-csi:freenas_smb_share_id
democratic-csi:freenas_iscsi_target_id
democratic-csi:freenas_iscsi_extent_id
democratic-csi:freenas_iscsi_targettoextent_id
democratic-csi:freenas_iscsi_assets_name
democratic-csi:freenas_nvmeof_subsystem_id
democratic-csi:freenas_nvmeof_namespace_id
democratic-csi:freenas_nvmeof_assets_name
```

Prefixes: clone source snapshots `volume-source-for-volume-<id>`, detached snapshot sources
`volume-source-for-snapshot-<id>`. `zfs-local-*` uses the `zfs_asset_name` volume context key.
Snapshot id formats (dataset@name, detached snapshot dataset paths) must parse exactly as
upstream produces them. Synology, ObjectiveFS and the client drivers have their own naming in
their driver files; the request for each driver lists them.

## 6. `volume_context` keys

Produced by controllers, consumed by nodes, persisted by Kubernetes in every PV. Same keys,
same string values:

`node_attach_driver` (`nfs`, `smb`, `lustre`, `iscsi`, `nvmeof`, `hostpath`, `zfs-local`,
`objectivefs`, `oneclient`), `provisioner_driver`, `provisioner_driver_instance_id`, `server`,
`share`, `path`, `portal`, `portals`, `interface`, `iqn`, `lun`, `nqn`, `nsid`, `transport`,
`transports`, `zfs_asset_name`, `filesystem`, `token`, `space_names`, `space_ids`, plus the
driver-specific keys listed in each driver request. A PV created by upstream must stage on a
port node and the reverse.

## 7. Node behaviour visible to the host

- Staging and publish paths are the ones kubelet passes; the port creates the same mounts
  (same fs types, same default mount options, same `node.mount.*` and `node.format.*` handling).
- `/etc/nvme/hostid` and `/etc/nvme/hostnqn` are created at startup on Linux if missing
  (`uuid` + `nvme gen-hostnqn`), as upstream.
- iSCSI and NVMe-oF sessions are logged in/out under the same conditions (including multipath
  and "last user logs out" rules).

## 8. Logs

- Level names as upstream (`error`, `warn`, `info`, `verbose`, `debug`, `silly`); `verbose`
  maps between info and debug, `silly` below debug.
- The request/response lines keep upstream wording (`new request - driver: … method: …`,
  `new response - …`, `handler error - …`) so existing log searches keep working. Output format is
  JSON lines by default (upstream: winston JSON); a text handler is available for development
  with `TARN_LOG_FORMAT=text` (Tarn-only, no `DEMOCRATIC_CSI_` alias; ADR 0010, ADR 0015).
- JSON records carry the fields `timestamp` (UTC, `2006-01-02T15:04:05.000Z`, like JavaScript
  `Date.toISOString()`), `level` (the upstream level name) and `message`, plus winston's
  `defaultMeta` `service: democratic-csi` and `host: <hostname>`, which the published upstream
  image (`NODE_ENV=production`) emits. Tarn adds `product: tarn`. These names are kept so
  field-based log queries keep working.
- The start-up line keeps upstream wording (`starting csi server - …`), with `node version`
  read as `go version`.
- Secrets never appear in logs (see `ARCHITECTURE.md`, request path).

## 9. Container image

- `/home/csi/app/bin/democratic-csi` exists (a symlink to `bin/tarn`) and behaves like
  upstream's; `WORKDIR /home/csi/app`, `ENTRYPOINT ["bin/democratic-csi"]`. Likewise
  `bin/liveness-probe` and `bin/k8s-csi-cleaner`.
- The host wrappers from `docker/` (`iscsiadm`, `multipath`, `mount`, `umount`, `zfs`, `zpool`,
  `oneclient`) are installed at the same paths.
- The bundled tools upstream installs (`restic`, `kopia`, `rclone`, `ctr`, `yq`, `objectivefs`)
  are present at the same paths and at least the upstream versions.
- Images for `linux/amd64` and `linux/arm64`, plus the Windows HostProcess image.

## Intentional differences

| Upstream | Port | Why |
| --- | --- | --- |
| Loads one of 14 CSI protos chosen by `--csi-version` | Always serves `csi.v1` from `github.com/container-storage-interface/spec` v1.14.0; `--csi-version` only gates capabilities | Upstream always resolves `csi.v1` anyway, so 0.x protos never worked; v1.x is wire-compatible. New v1.12–1.14 RPCs return `UNIMPLEMENTED` until a request adds them. |
| TrueNAS legacy REST client (`src/driver/freenas/http/`) | Not ported | Dead code on `next`: every TrueNAS driver uses the websocket JSON-RPC client (`/api/current`). |
| Separate `bin/liveness-probe` and `bin/k8s-csi-cleaner` scripts | Subcommands of `tarn`, installed under the upstream names as symlinks | One binary; the upstream names keep working. |
| `bin/k8s-csi-cleaner` interactive `prompt` only | Same prompt, plus `--yes`/`--dry-run` flags and the same env vars | Scriptable. |
| `GetPluginInfo.vendor_version` is the democratic-csi version | Tarn's version, with `manifest` entries `product: tarn`, `compatible_with: democratic-csi 1.9.5` | Honest reporting; nothing upstream reads it. |
| `DEMOCRATIC_CSI_*` env vars only | Also `TARN_*` aliases; new settings are `TARN_*` only | ADR 0015. |
| Operation lock, zfs-generic tool mutexes and pagination cache in process memory (one controller replica only) | `oplock.Locker` with `memory` or Lease-backed `kubernetes` backend (`tarn.controller.locking.backend`, default `auto`); stateless cursor page tokens | Safe multiple controller replicas (ADR 0016). Page tokens are opaque per the CSI spec and upstream's were process-local, so nothing persisted depends on them. |
| `getMergedDriverOptions` shallow-copies the options and `_.set`s into the shared `zfs` object, so one StorageClass's `zvolBlocksize` leaks into later CreateVolume calls | Overlays (still only `zfs.zvolBlocksize`) are applied to a deep copy of the config; the loaded config never changes | The leak is a bug; the allow-list and values are unchanged. |
| `getNormalizedParameters` result depends on the iteration order of the parameter object (random, since external-provisioner builds it from a Go map) | Deterministic precedence `democratic-csi.org/<instance_id>/` > `democratic-csi.org/<driver>/` > `democratic-csi.org/` > unprefixed key | The order upstream's comment documents; the prefixes are unchanged. |
| `findPVByDriverHandle` (`src/driver/index.js` `getDerivedVolumeContext`) reads `item.spec.csi.driver` on every PersistentVolume and throws a `TypeError` when the cluster has a PV without a CSI source | `internal/kube` `FindPVByVolumeHandle` skips PVs without `spec.csi` | A crash fix; nothing relies on the error. |
| `SshClient._rexec` retries forever (every 1 s) while the connection reports "Not connected" | One redial when opening the session fails; a command that already started is never re-sent; a lost connection mid-command is an error | A non-idempotent command (`zfs destroy`) must never run twice, and a dead host must not hang a CSI call. |
| `sudo <cmd>` | `sudo -n <cmd>` (sudo path configurable) | A password prompt fails at once instead of hanging the call. |
| `*_DEFAULT_TIMEOUT` other than `MOUNT_` is passed raw to `spawn`, which rejects a string timeout (any set value broke the tool) | One rule for all six: digits = ms, `0` keeps the default, anything else warns `invalid <VAR> set: <value>` and keeps the default | The `mount.js` rule is the only one that worked. |
| `FILESYSTEM_DEFAULT_TIMEOUT` is read but its use is commented out in `filesystem.js` | Applied when set; the default is still no timeout | The variable is documented; honouring it is what operators expect. |
| `send_receive` runs `/bin/sh -c '<sudo> zfs send … \| <sudo> zfs receive …'` with `zfs` from `PATH`, inside the chroot when one is set | One `command.Pipeline`: two argv processes locally, or one quoted remote line over ssh; each stage is `[sudo -n] [chroot <dir>] <zfs.cli.paths.zfs> send\|receive …` | No shell (ADR 0006, ADR 0019); the same path and prefix as every other zfs command. |
| The error message of a failed command is the raw stderr (`zfsErrorStr` in `src/utils/zfs.js`, and the reject shape of the other executors) | The trimmed stderr followed by ` (exit code N)` (`command.CombinedErrorMessage`, request 04); the timeout text `Process killed due to timeout.` is unchanged | The substrings drivers and users search for (`dataset does not exist`, `dataset already exists`, …) stay present; the exit code helps diagnosis; drivers branch on typed `zfs.Err*` sentinels instead. |
| `generateZvolSize` with a block size outside 512…128k computes `NaN`, which `zfs create -V` then rejects | `zfs.GenerateZvolSize` returns an error naming the block size | A clear error at the source; no valid configuration changes. |
| `pathIsMounted` (`src/utils/mount.js`) throws `TypeError: err.stderr.contains is not a function` when `findmnt` exits 32 with "No such file or directory" | `mounter.PathIsMounted` returns false for that case | Upstream's intent (the check exists, but calls a method JavaScript strings do not have); a missing mount point is not mounted. |
| POSIX `NodeStageVolume`/`NodePublishVolume` use `call.request.volume_context` as is; an empty one fails with `unknown/unsupported node_attach_driver: undefined` | When the request's `volume_context` is empty and a volume context driver is selected (`_private.csi.volume.volumeContext.driver`, a Kubernetes environment, or `CSI_SANITY=1`), Stage and Publish use the derived volume context (`getDerivedVolumeContext`, falling back to `_private.volume_context.<id>`); otherwise the upstream error is unchanged | Tarn addition: a request without `volume_context` can still be staged and published from the recorded context; nothing changes when no source is selected. |
| `NodeStageVolume` reads `capability.mount.mount_flags` for an `smb` volume with a block capability, and for a capability with no access type, and throws a `TypeError` | `smb` with a block capability stages like any block volume (bind of `//<server>/<share>` to `block_device`, no `guest`/`gid`); a capability with no access type is treated as a mount capability with no capability flags | A crash fix; no working configuration changes. |
| A `node.mount.mount_flags` that is not a string (for example a number after JSON coercion) throws `TypeError: … split is not a function` | `NodeStageVolume` fails with `INTERNAL` `node.mount.mount_flags: want a string`; `null`, `false`, `0` and an empty string still add nothing | A clear error at the source instead of a crash. |
| `NodeGetVolumeStats` adds `volume_condition: {abnormal: false, message: "OK"}` when `VOLUME_CONDITION` is advertised (`--csi-version` >= 1.3.0) | `NodeGetVolumeStats` never sends `volume_condition` | CSI spec v1.14.0 defines neither `VolumeCondition` nor the `VOLUME_CONDITION` capability; the volume stats (bytes, inodes) are unchanged. |
| `VOLUME_CONDITION` in `service.controller.capabilities.rpc` / `service.node.capabilities.rpc` is advertised (`--csi-version` >= 1.3.0) | Accepted in both lists and dropped, with one warning per list: `VOLUME_CONDITION was removed from the CSI spec and is not advertised`; every other unknown name is still an error | CSI spec v1.14.0 has no such capability; an existing config that lists it keeps starting. |
| `NodeUnstageVolume` (`src/driver/index.js`) logs out of every iSCSI session that lists the unstaged disk, and deletes its node DB entry, even when other LUNs of the same target are still in use (for example several `node-manual` volumes on one target) | For each matched session, logout and node DB deletion are skipped while another disk of that session is in use: mounted (directly, or through a device-mapper device whose slaves include it), bind mounted as a block volume (a mount-table source `/dev/<disk>` or ending in `[/<disk>]`), or held by a device-mapper device other than the unstaged volume's own. Tarn logs `skipping iscsi logout, session <target> <portal> still in use by <disk>` and still removes the staging path. With one LUN per target, which every upstream driver creates, nothing changes | Logging out of a shared target breaks the other volumes on it. A multipath dm device on an unused sibling LUN also keeps the session logged in (a leak, not data loss) |
| `showInterface` (`src/utils/iscsi.js`) throws a `TypeError` on an `iscsiadm -m iface -I` line without `=` | The line is skipped | A crash fix; no valid output changes |
| `parsePortal` (`src/utils/iscsi.js`) returns `NaN` for a port without leading digits (`san:abc`), and the device path becomes `ip-san:NaN-…` | `ParsePortal` fails with an error naming the portal | A clear error at the source |
| The iSCSI node DB attributes (`node.startup=manual` plus the `node-db.*` secrets) are applied in protobuf map order, which is random | `node.startup` first, then the `node-db.` secrets sorted by key | Deterministic `iscsiadm -o update` order; each update is independent, so the result is the same |
