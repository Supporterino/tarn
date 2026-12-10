# Roadmap

Tarn is delivered as 27 Loomwright changes, one per request file in
[`docs/requests/`](requests/). Run them **in order**: each request lists the requests it depends
on, and Loomwright runs one change at a time (a second approved change queues behind the
active one). How to run one: [docs/loomwright.md](loomwright.md).

Parity means: every driver name in `docs/compatibility.md` §3 works, the compatibility
contract holds, and csi-sanity passes for every driver that has a fake or real backend.

| # | Request | Depends on | Delivers | Status |
| --- | --- | --- | --- | --- |
| 01 | [cli-config-logging](requests/01-cli-config-logging.md) | — | flags and env, config loader with upstream expansion, slog logging | planned |
| 02 | [grpc-server-identity](requests/02-grpc-server-identity.md) | 01 | gRPC server, interceptors, operation lock, driver factory with all 34 names, Identity, csi-sanity harness | planned |
| 03 | [driver-base](requests/03-driver-base.md) | 02 | `CsiBaseDriver` equivalent, volume ids, Handlebars, volume context lookup, Kubernetes PV lookup | planned |
| 27 | [oplock-kubernetes-leases](requests/27-oplock-kubernetes-leases.md) | 02, 03 | Lease-backed operation locks for multiple controller replicas (ADR 0016); run it right after 03 | planned |
| 04 | [command-runner-ssh](requests/04-command-runner-ssh.md) | 01 | `command.Runner` (local, fake), pooled ssh runner, sudo | planned |
| 05 | [zfs-cli-client](requests/05-zfs-cli-client.md) | 04 | `zfs`/`zpool` client (Zetabyte) and in-memory fake ZFS | planned |
| 06 | [mounter-filesystem](requests/06-mounter-filesystem.md) | 04 | mount table, bind, format, fsck, resize, stats | planned |
| 07 | [node-service-file](requests/07-node-service-file.md) | 03, 06 | Node service with `nfs`, `smb`, `lustre`, `hostpath` attachers | planned |
| 08 | [node-iscsi](requests/08-node-iscsi.md) | 07 | `iscsiadm` wrapper, `iscsi` attacher, block access type | planned |
| 09 | [node-nvmeof](requests/09-node-nvmeof.md) | 08 | `nvme` wrapper, host identity init, `nvmeof` attacher | planned |
| 10 | [controller-zfs-core](requests/10-controller-zfs-core.md) | 03, 05 | shared ZFS controller (volumes, clones, snapshots, list, capacity) | planned |
| 11 | [zfs-generic-nfs-smb](requests/11-zfs-generic-nfs-smb.md) | 07, 10 | `zfs-generic-nfs`, `zfs-generic-smb` | planned |
| 12 | [zfs-generic-iscsi](requests/12-zfs-generic-iscsi.md) | 08, 11 | `zfs-generic-iscsi` (`targetCli`, `pcs`) | planned |
| 13 | [zfs-generic-nvmeof](requests/13-zfs-generic-nvmeof.md) | 09, 11 | `zfs-generic-nvmeof` (`nvmetCli`, `spdkCli`) | planned |
| 14 | [zfs-local](requests/14-zfs-local.md) | 07, 10 | `zfs-local-dataset`, `zfs-local-zvol`, `zfs-local-ephemeral-inline` | planned |
| 15 | [truenas-client](requests/15-truenas-client.md) | 03 | TrueNAS JSON-RPC websocket client and typed API | planned |
| 16 | [truenas-ssh-drivers](requests/16-truenas-ssh-drivers.md) | 10, 15, 08, 09 | `freenas-*` / `truenas-*` | planned |
| 17 | [truenas-api-drivers](requests/17-truenas-api-drivers.md) | 16 | `freenas-api-*` / `truenas-api-*` | planned |
| 18 | [client-drivers](requests/18-client-drivers.md) | 07 | `nfs-client`, `smb-client`, `lustre-client`, `local-hostpath` | planned |
| 19 | [restic-kopia-snapshots](requests/19-restic-kopia-snapshots.md) | 18 | restic and kopia snapshot strategies for the client drivers | planned |
| 20 | [synology](requests/20-synology.md) | 08, 07 | `synology-nfs`, `synology-smb`, `synology-iscsi` | planned |
| 21 | [objectivefs-oneclient](requests/21-objectivefs-oneclient.md) | 07 | `objectivefs` driver, `objectivefs` and `oneclient` attachers | planned |
| 22 | [node-manual-containerd-inline](requests/22-node-manual-containerd-inline.md) | 09, 21 | `node-manual`, `containerd-oci-ephemeral-inline` | planned |
| 23 | [windows-node](requests/23-windows-node.md) | 07, 08 | Windows node (HostProcess + PowerShell, csi-proxy), `vhd-ephemeral-inline` | planned |
| 24 | [tools](requests/24-tools.md) | 03 | `cmd/liveness-probe`, `cmd/k8s-csi-cleaner` | planned |
| 25 | [images-release](requests/25-images-release.md) | 22 | Linux and Windows images, host wrappers, goreleaser, release workflow | planned |
| 26 | [sanity-ci-docs](requests/26-sanity-ci-docs.md) | 25 | integration CI, user docs, migration guide, parity sign-off | planned |

Request 27 is numbered last because it was added later, but it belongs right after 03 (the
table lists it there).

Parallel tracks, if you want to interleave: 04→05→10 (ZFS) and 06→07→08→09 (node) only meet at
11. 15 only needs 03. Loomwright still runs one change at a time, so "parallel" here only means
you may reorder within those constraints.

## After every change

1. Review the `change/<id>` branch (including its change file), then `loomwright land <id>` and
   `git push`; the release PR picks the change up (`docs/releasing.md`).
2. Set the request's row to `done` here and in `docs/driver-matrix.md`.
3. If the change taught you something the next requests need (a renamed interface, a new
   helper), edit the next request files before running them. They are plans, not contracts.
