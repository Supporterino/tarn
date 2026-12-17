# Driver matrix

Where every upstream driver lands in Tarn, and which request ports it. Paths on the left
are relative to `reference/democratic-csi/`. Update the Status column when a request lands.

| Driver names | Upstream | Go package | Controller | Node attach | Request | Status |
| --- | --- | --- | --- | --- | --- | --- |
| `zfs-generic-nfs`, `zfs-generic-smb` | `src/driver/controller-zfs-generic/index.js`, `src/driver/controller-zfs/index.js` | `internal/driver/zfsgeneric` + `internal/driver/zfs` | zfs over ssh, `setDatasetProperties` share strategy | `nfs`, `smb` | 11 | planned |
| `zfs-generic-iscsi` | same | same | `targetCli`, `pcs` share strategies | `iscsi` | 12 | planned |
| `zfs-generic-nvmeof` | same | same | `nvmetCli`, `spdkCli` share strategies | `nvmeof` | 13 | planned |
| `zfs-local-dataset`, `zfs-local-zvol` | `src/driver/controller-zfs-local/index.js` | `internal/driver/zfslocal` | local zfs, node topology | `zfs-local` | 14 | planned |
| `zfs-local-ephemeral-inline` | `src/driver/zfs-local-ephemeral-inline/index.js` | `internal/driver/zfslocal` | none (inline) | own NodePublish | 14 | planned |
| `freenas-*`, `truenas-*` (nfs, smb, iscsi, nvmeof) | `src/driver/freenas/ssh.js`, `src/driver/freenas/websocket/*` | `internal/driver/truenas` | zfs over ssh + shares over JSON-RPC | `nfs`, `smb`, `iscsi`, `nvmeof` | 16 | planned |
| `freenas-api-*`, `truenas-api-*` (nfs, smb, iscsi, nvmeof) | `src/driver/freenas/api.js`, `src/driver/freenas/websocket/*` | `internal/driver/truenas` + `internal/clients/truenas` | JSON-RPC only | same | 15, 17 | planned |
| `synology-nfs`, `synology-smb`, `synology-iscsi` | `src/driver/controller-synology/*` | `internal/driver/synology` + `internal/clients/synology` | DSM web API (iSCSI only; nfs/smb return UNIMPLEMENTED as upstream) | `iscsi` | 20 | planned |
| `nfs-client`, `smb-client`, `lustre-client`, `local-hostpath` | `src/driver/controller-client-common/index.js` and the four subclasses | `internal/driver/clientcommon` | directories on a mounted share | `nfs`, `smb`, `lustre`, `hostpath` | 18, 19 | planned |
| `objectivefs` | `src/driver/controller-objectivefs/index.js`, `src/utils/objectivefs.js` | `internal/driver/objectivefs` + `internal/clients/objectivefs` | ObjectiveFS admin | `objectivefs` | 21 | planned |
| (attach only) `oneclient` | `src/utils/oneclient.js`, node code in `src/driver/index.js` | `internal/node` + `internal/clients/oneclient` | n/a | `oneclient` | 21 | planned |
| `node-manual` | `src/driver/node-manual/index.js` | `internal/driver/nodemanual` | none | every attach driver | 22 | planned |
| `containerd-oci-ephemeral-inline` | `src/driver/ephemeral-inline-containerd-oci/index.js`, `src/utils/ctr.js` | `internal/driver/ephemeral` + `internal/clients/ctr` | none (inline) | own NodePublish | 22 | planned |
| `vhd-ephemeral-inline` | `src/driver/ephemeral-inline-vhd/index.js` | `internal/driver/ephemeral` | none (inline) | Windows only | 23 | planned |
| Windows node (all drivers) | `src/utils/windows.js`, `src/utils/powershell.js`, `src/utils/csi_proxy_client.js` | `internal/platform/windows` | n/a | `smb`, `iscsi` (+ `hostpath`) | 23 | planned |

Shared building blocks:

| Upstream | Go package | Request |
| --- | --- | --- |
| `bin/democratic-csi` | `cmd/tarn`, `internal/cli`, `internal/config`, `internal/logging`, `internal/server`, `internal/oplock`, `internal/csiservice` | 01, 02 |
| `src/driver/factory.js` | `internal/driver` | 02 |
| `operationLock`, zfs-generic `async-mutex` mutexes, `ListVolumes`/`ListSnapshots` cache | `internal/oplock` (`memory`), `internal/oplock/kube` (`kubernetes` Lease backend), `internal/oplock/locking` (backend selection), stateless page cursors | 02, 27, 10 |
| `src/driver/index.js` (non-node) | `internal/driver/base`, `internal/volumeid`, `internal/tmpl`, `internal/kube` | 03 |
| `src/utils/zfs_local_exec_client.js`, `src/utils/zfs_ssh_exec_client.js` | `internal/command`, `internal/sshexec` | 04 |
| `src/utils/zfs.js` | `internal/clients/zfs` | 05 |
| `src/utils/mount.js`, `src/utils/filesystem.js` | `internal/mounter`, `internal/filesystem` | 06 |
| `src/driver/index.js` (Node RPCs) | `internal/node` | 07, 08, 09 |
| `src/utils/iscsi.js` | `internal/iscsi` (ported) | 08 |
| `src/utils/nvmeof.js` | `internal/nvmeof` | 09 |
| `src/driver/controller-zfs/index.js` | `internal/driver/zfs` | 10 |
| `src/utils/restic.js`, `src/utils/kopia.js` | `internal/clients/restic`, `internal/clients/kopia` | 19 |
| `bin/liveness-probe`, `bin/k8s-csi-cleaner` | `tarn liveness-probe`, `tarn k8s-csi-cleaner` (subcommands, `argv[0]` dispatch) | 24 |
| `Dockerfile`, `Dockerfile.Windows`, `docker/*` | `build/` | 25 |
| `src/utils/registry.js`, `src/utils/polyfills.js`, `src/utils/grpc.js` | not ported (Go has struct fields, `sync.OnceValue`, the grpc module) | — |
| `src/driver/freenas/http/*` | not ported (dead code on `next`, see compatibility) | — |
