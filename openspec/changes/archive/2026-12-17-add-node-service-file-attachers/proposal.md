## Why

Tarn has no CSI Node service yet: `internal/node` is a stub, so no driver can stage, publish,
report stats or expand a volume on a node. Every file driver (`nfs-client`, `smb-client`,
`lustre-client`, `local-hostpath`, `zfs-generic-nfs/smb`, `freenas-*-nfs/smb`, `synology-nfs/smb`)
needs upstream's Node RPCs (`src/driver/index.js` `NodeStageVolume` … `NodeExpandVolume`) with the
same mount commands, options, error codes and messages. Request 06 provided the mounter and
filesystem helpers; this change ports the RPC logic on top of them.

## What Changes

- `internal/node.Service` implementing `csi.NodeServer` on top of `base.Base`: argument
  validation with upstream's codes and messages, idempotent repeats, dispatch on
  `volume_context.node_attach_driver` through registered attachers, and a derived volume context
  fallback (request 03) when a Stage/Publish request carries an empty `volume_context`.
- An `Attacher` interface (stage-time device, default fs type and flag adjustments) and the four
  POSIX file attachers `nfs`, `smb`, `lustre` and `hostpath`, ported byte for byte.
- Shared POSIX logic, ported as is: mount flag assembly and precedence, `VOLUME_MOUNT_GROUP`
  (`--csi-version` ≥ 1.5.0), staging directory creation, block staging via `block_device` bind,
  publish as a bind mount (`ro` when read-only), unpublish and unstage with busy retries and the
  stale-mount force unmount, `NodeGetVolumeStats` (bytes and inodes; no `volume_condition`, which CSI spec v1.14.0
  does not define) and
  `NodeExpandVolume` (early `capacity_bytes` return for non-block mounts, fs grow for
  block-backed mounts).
- Hooks for later requests, with no implementation here: block detachers by `lsblk` `tran`
  (iSCSI 08, NVMe-oF 09) and an NVMe namespace rescanner for expand.
- `node.FileCapabilities()`: upstream's node capability defaults for file drivers
  (`STAGE_UNSTAGE_VOLUME`, `GET_VOLUME_STATS`, plus `SINGLE_NODE_MULTI_WRITER` for CSI ≥ 1.5.0).
- `base.Base` gains read-only accessors (`Config`, `CSIVersion`, `HasNodeCapability`) the node
  service needs.
- `internal/node/nodetest`: a stateful in-memory host (mount table and paths) for service and
  csi-sanity tests; `test/sanity/node`: csi-sanity Node specs against a test hostpath driver.
- An opt-in Linux/root integration test for hostpath stage → publish → unpublish → unstage.
- Change file, roadmap row 07 → done, intentional-difference rows in `docs/compatibility.md`.

## Capabilities

### New Capabilities

- `node-service`: the POSIX CSI Node RPCs, shared by every attacher (`internal/node`).
- `node-file-attachers`: the `nfs`, `smb`, `lustre` and `hostpath` attachers and their stage
  behaviour (`internal/node`).

### Modified Capabilities

- `driver-base`: read-only accessors for the config, CSI version and resolved node capabilities.

## Impact

- Repo `tarn` only: `internal/node` (new code), `internal/node/nodetest` (new),
  `internal/driver/base` (accessors), `test/sanity/node` (new), docs.
- No new modules; no config key, env var, `volume_context` key or stored-state change. Mount argv
  and messages match upstream; `volume_context` keys read are `node_attach_driver`, `server`,
  `share`, `path`, `provisioner_driver`, `provisioner_driver_instance_id` (§6).
- No driver is wired to the node service in this change (requests 11, 14, 15, 18, 20 do);
  `driver.New` still fails for every name.
- Deliberate differences (listed in `docs/compatibility.md`): the derived volume context fallback
  for an empty Stage/Publish `volume_context`; `smb` block staging and a missing access type no
  longer crash with a `TypeError`; `NodeGetVolumeStats` never carries `volume_condition`, because
  the pinned CSI spec v1.14.0 has neither `VolumeCondition` nor the `VOLUME_CONDITION` capability.
