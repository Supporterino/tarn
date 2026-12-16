# Architecture

This is the target design of Tarn, the Go port of [democratic-csi](https://github.com/democratic-csi/democratic-csi)
(`next` branch, snapshot in `reference/democratic-csi`). The walking skeleton in this repository
already has the package layout below; each package's `doc.go` says what it owns and which upstream
file it replaces. The requests in `docs/roadmap.md` fill the packages in, in order.

Tarn has one non-negotiable goal: **an existing democratic-csi deployment can swap the
container image and keep working.** Same flags, same driver config YAML, same driver names,
same volume ids, same ZFS user properties, same `volume_context` keys. That contract is spelled
out in [docs/compatibility.md](docs/compatibility.md), the naming rules in ADR 0015; this file
describes how the code is built.

## Process model

One binary, `tarn`, serves the CSI Identity service plus the Controller and/or Node service,
selected with `--csi-mode` (default both). It also carries the two helper commands
(`tarn liveness-probe`, `tarn k8s-csi-cleaner`) and dispatches on `argv[0]`, so the image's
`democratic-csi`, `liveness-probe` and `k8s-csi-cleaner` symlinks behave like upstream's binaries. The same binary runs as the controller
Deployment and the node DaemonSet. There is no local state: everything durable lives on the
storage system (ZFS user properties, share ids, DSM objects); the process only keeps in-memory
caches and the in-flight operation lock.

```
cmd/tarn
  └─ cli.Parse ─► config.Load ─► logging.New ─► driver.New(cfg.Driver) ─► server.Run
                                                     │
                     ┌───────────────────────────────┼───────────────────────────────┐
                     ▼                               ▼                               ▼
          csi.IdentityServer              csi.ControllerServer              csi.NodeServer
          (driver/base)                   (driver/<backend>)                (node, platform/windows)
                     │                               │                               │
                     └──────────────┬────────────────┴───────────────┬───────────────┘
                                    ▼                                ▼
                     clients/{zfs,truenas,synology,...}      iscsi, nvmeof, mounter, filesystem
                                    │                                │
                                    └──────► command.Runner ◄────────┘
                                             (local exec, sshexec)
```

## Packages

| Package | Responsibility |
| --- | --- |
| `cmd/tarn` | `main`: wire everything, `argv[0]` dispatch, exit codes. Nothing else. |
| `internal/cli` | Flags and `DEMOCRATIC_CSI_*` / `TARN_*` environment variables, validated into a `cli.Options`. |
| `internal/config` | Read the driver YAML, apply upstream's `${VAR}` expansion and JSON coercion, expose the raw tree (`Get("zfs.datasetParentName")`) and typed decoding of sections. |
| `internal/logging` | `log/slog` setup, upstream level names, request redaction. |
| `internal/server` | gRPC server, TCP + unix listeners, socket permissions, interceptor chain, graceful shutdown. |
| `internal/oplock` | In-flight operation keys (`volume_id_<id>`, …) → `codes.Aborted` on conflict. |
| `internal/oplock/kube` | The `kubernetes` lock backend: one `coordination.k8s.io/v1` Lease per held key, renewal, takeover of expired Leases, namespace/holder resolution and the RBAC access review (ADR 0016). |
| `internal/oplock/locking` | `tarn.controller.locking` settings and `TARN_LOCK_BACKEND`; picks `memory` or `kubernetes` at start-up (controller mode only). |
| `internal/csiservice` | Thin adapters from the generated CSI servers to a `driver.Driver`. |
| `internal/driver` | `Driver` interface and `New(name)`: the Go `factory.js`. |
| `internal/driver/base` | Everything upstream's `CsiBaseDriver` gives every driver except the Node RPCs. |
| `internal/driver/<backend>` | One package per driver family (see [docs/driver-matrix.md](docs/driver-matrix.md)). |
| `internal/node` | The POSIX Node service: stage/publish/stats/expand per `node_attach_driver`. |
| `internal/platform/windows` | Windows nodes: HostProcess + PowerShell, optional csi-proxy. |
| `internal/command`, `internal/sshexec` | Run programs as argv, never through a shell; locally or over ssh; optional sudo. |
| `internal/mounter`, `internal/filesystem` | Mount table, bind mounts, format, fsck, resize, stats. |
| `internal/iscsi`, `internal/nvmeof` | Initiator-side tooling (`iscsiadm`, `nvme`). |
| `internal/clients/*` | Storage and tool clients: `zfs` (Zetabyte), `truenas` (JSON-RPC), `synology` (DSM HTTP), `restic`, `kopia`, `objectivefs`, `oneclient`, `ctr`. |
| `internal/kube` | PV lookup by volume handle, PVC reads. Only used when running in Kubernetes. |
| `internal/tmpl` | Handlebars-compatible rendering of user templates in configs. |
| `internal/volumeid` | CreateVolume name → volume id (template, hash, validation). |
| `internal/version` | Build information. |

New code goes into the package that owns the concern. If none does, add a package with a
`doc.go` in the same style and a row here, in the same change.

## Drivers

Upstream builds drivers by JavaScript class inheritance
(`CsiBaseDriver` → `ControllerZfsBaseDriver` → `ControllerZfsGenericDriver`). The port uses
composition instead:

```go
// internal/driver
type Driver interface {
	Identity() csi.IdentityServer
	Controller() csi.ControllerServer // nil: the driver has no controller service
	Node() csi.NodeServer             // nil: the driver has no node service
}

func New(ctx context.Context, deps Deps, cfg *config.Config) (Driver, error) // switch on cfg.Driver, like factory.js
```

- `driver/base.Base` provides `GetPluginInfo`, `GetPluginCapabilities`, `Probe` (default),
  `ControllerGetCapabilities`, `NodeGetCapabilities`, `NodeGetInfo`, capability defaults from
  `service.*.capabilities`, parameter normalisation (`democratic-csi.org/<instance_id|driver>/…`),
  access-mode assertion helpers and the volume context lookup. Drivers embed it.
- `driver/zfs.Controller` is the shared ZFS controller (CreateVolume, DeleteVolume, expand,
  snapshots, clones, detached snapshots/volumes, list, capacity). It is parameterised by:

  ```go
  // declared in internal/driver/zfs, implemented by zfsgeneric, zfslocal and truenas
  type ShareBackend interface {
  	ResourceType() ResourceType // filesystem or volume
  	CreateShare(ctx context.Context, req *csi.CreateVolumeRequest, dataset string) (map[string]string, error) // returns volume_context
  	DeleteShare(ctx context.Context, req *csi.DeleteVolumeRequest, dataset string) error
  	ExpandVolume(ctx context.Context, req *csi.ControllerExpandVolumeRequest, dataset string) error
  }
  ```

  and a `ZFS` client interface (declared next to the consumer, implemented by
  `clients/zfs` over a `command.Runner`). The TrueNAS API driver does not run `zfs`; it gets its
  own controller in `driver/truenas` that reuses the zfs package's pure helpers (property names,
  volume/snapshot id rules, list pagination) rather than its command calls, mirroring upstream's
  separate `freenas/api.js`.
- The Node service is shared: every driver that serves nodes returns a `node.Service`
  configured with the attachers it supports. Drivers that override node behaviour upstream
  (`zfs-local-ephemeral-inline`, the two ephemeral-inline drivers, `objectivefs`) wrap it.

Unported or not-yet-ported driver names are recognised by `driver.New` and fail with a clear
"driver X is not implemented in this build" error, so a config never fails with "unknown driver"
for a name upstream accepts.

## Request path

The interceptor chain in `internal/server`, outermost first, mirrors `requestHandlerProxy`:

1. **recover** – a panic becomes `codes.Internal`; the process keeps serving.
2. **log** – one `new request` line (method, redacted request) and one `new response` or
   `handler error` line. Redaction: every request field whose name contains `secret` is replaced
   by `redacted` (upstream rule), and fields marked `csi_secret` in the CSI proto are stripped
   (`csi-lib-utils/protosanitizer`).
3. **oplock** – keys from `oplock.KeysFor(method, req)`, taken with `Locker.TryLock`; any key
   in flight (in this process or, with the `kubernetes` backend, in another controller replica)
   → `codes.Aborted` with upstream's message. Keys are released when the handler returns.
4. **volume context cache** – before NodeStage/NodePublish and after CreateVolume, record
   `volume_context` in the memory cache (upstream does this for csi-sanity and Windows).
5. **handler** – the driver method.
6. **error mapping** – a `status` error passes through; any other error becomes
   `codes.Internal` with `err.Error()` as the message (upstream exposes the real message).

Every handler receives the gRPC `ctx`; deadlines and cancellation propagate to every command,
ssh session and API call.

## Multiple controller replicas

The controller may run with several replicas (ADR 0016). Upstream keeps its operation lock, the
zfs-generic tool mutexes and the pagination cache in process memory; Tarn moves the first two
behind `oplock.Locker` and makes pagination stateless:

- `oplock.Locker` has a `memory` backend (upstream behaviour) and a `kubernetes` backend that
  holds each key as a Lease in the controller's namespace. `tarn.controller.locking.backend:
  auto` picks Leases when running in a cluster with the RBAC for them (the upstream chart has
  it), else memory.
- zfs-generic serialises `targetcli`, `nvmetcli`, `spdkcli` and `pcs` with
  `Locker.Lock("zfs-generic:<host>:<tool>")`, never with a process mutex.
- `ListVolumes`/`ListSnapshots` tokens are cursors (the last id), not cache references.
- Everything else in the controller is stateless or a per-process cache of values that can be
  recomputed (TrueNAS version, max zvol name length, connections).

The node plugin is one process per node and keeps the `memory` backend.

## Running programs

All storage and node tooling (`zfs`, `zpool`, `iscsiadm`, `nvme`, `mount`, `mkfs.*`, `targetcli`,
`nvmetcli`, `pcs`, `restic`, `kopia`, `ctr`, PowerShell) goes through one interface:

```go
// internal/command
type Cmd struct {
	Name    string
	Args    []string
	Stdin   io.Reader
	Env     []string
	Dir     string
	Sudo    bool
	Timeout time.Duration // >0 bound, 0 runner default, <0 none
}

type Runner interface {
	Run(ctx context.Context, c Cmd) (Result, error) // Result{Stdout, Stderr []byte; ExitCode int}
}
```

- `command.Local` uses `exec.CommandContext`; `sshexec.Client` runs the same argv over one shared
  ssh connection per `sshConnection`, quoting each argument for the remote POSIX shell in exactly one place.
- No call site builds a shell string. Upstream builds command strings in places (for example
  `targetcli` and `pcs` scripts); the port passes structured input (stdin or argv) instead and
  keeps the produced remote commands byte-compatible where the remote tool requires it.
- `command.Fake` is the test seam: scripted expectations of argv → result, with a strict mode
  that fails on unexpected calls. Recorded outputs of real tools live in `testdata/`.
- `command.PipeRunner` runs the one pipeline the drivers need, `zfs send | zfs receive`
  (ADR 0019): two processes joined by a pipe locally, one line of two quoted argv lists over ssh.
  `Local`, `Fake` and `sshexec.Client` implement it.

  ```go
  type Pipeline struct { From, To Cmd; Timeout time.Duration } // From's stdout → To's stdin
  type PipeRunner interface {
  	RunPipeline(ctx context.Context, p Pipeline) (Result, error)
  }
  ```

- The zfs client (`internal/clients/zfs`) builds its own `sudo -n` and `chroot` prefix in the
  argv rather than using `Cmd.Sudo`, so `zfs.cli.paths.sudo` is honoured.

## Configuration

`config.Load` reproduces `bin/democratic-csi` exactly: read YAML, walk every string value, apply
`expandenv` (`$VAR` and `${VAR}`, unset → empty), then try `JSON.parse` on the result and keep
the parsed value if it succeeds (so `"true"` becomes a bool and `" 42 "` the number 42). The
quirks are pinned by `internal/config/testdata/expandenv-golden.json`, generated from upstream.

The result is a raw tree (`map[string]any`) plus helpers:

- `cfg.Get("_private.csi.volume.idTemplate")` for the many lodash `_.get` reads upstream does;
- `cfg.Decode("zfs", &opts)` for typed sections that live next to their consumer (for example
  `zfs.Options` in `internal/driver/zfs`), with upstream defaults applied in Go, not in YAML.

Unknown keys are kept and ignored, never an error: configs in the wild carry keys for other
drivers. Every file in `reference/democratic-csi/examples` and `ci/configs` must load.

## Platforms and build tags

- Linux is the production target for controller and node. Windows is a node target
  (request 23). macOS is a development platform: **every package must build and its tests must
  pass on darwin**, because the Loomwright gates run on the developer's machine.
- OS-specific code lives in `_linux.go` / `_windows.go` files with an `_other.go` stub that returns
  `errors.ErrUnsupported`. Tests that need root, a real block device or a real tool are skipped
  unless `TARN_INTEGRATION=1` is set, and skipped on non-Linux.
- `CGO_ENABLED=0` everywhere.

## Testing layers

See [docs/testing.md](docs/testing.md). In short: unit tests against `command.Fake` and recorded
API transcripts; golden tests against upstream outputs; `csi-sanity` (csi-test/v5) in-process
against `local-hostpath` and fake-backed drivers; opt-in integration tests on real hosts.

## Deployment

The container image `ghcr.io/supporterino/tarn` is a drop-in for upstream's
`democraticcsi/democratic-csi`: binary at `/home/csi/app/bin/tarn` with a `bin/democratic-csi`
symlink, same `WORKDIR` and `ENTRYPOINT`, same host-tool wrappers (`iscsiadm`, `multipath`, `mount`,
`umount`, `zfs`, `zpool` running through `chroot /host` or `nsenter`), so the existing
[democratic-csi Helm chart](https://github.com/democratic-csi/charts) works unchanged. Request 25
builds it.
