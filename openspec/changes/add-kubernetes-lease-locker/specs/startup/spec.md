## MODIFIED Requirements

### Requirement: Start-up sequence

`run` SHALL run, in order:

1. `cli.Parse`;
2. `logging.New` writing to stdout;
3. the Node.js-only debug lines;
4. `config.Load`;
5. the `initializing csi driver: <driver>` record;
6. the driver constructor;
7. `locking.Select` (controller mode decides the backend; see lock-backend-selection);
8. the start-up line;
9. `server.Run` until a signal arrives;
10. the selected locker's `Close`.

Ported from `bin/democratic-csi` (start-up flow).

#### Scenario: Valid run produces the start-up line
- **WHEN** `run`'s inner function gets valid flags, a readable config, a socket in a short temp directory, an injected constructor returning an Identity-only driver, and a signal channel that receives `SIGTERM` once the socket exists
- **THEN** stdout holds, in order, one `initializing csi driver: <driver>` record, exactly one `starting csi server` record, and `server fully shutdown, exiting`

### Requirement: Start-up log message

After the driver is constructed and the lock backend selected, `run` SHALL log one `info`
record
`starting csi server - go version: <v>, package version: <v>, config file: <path>, csi-name: <n>, csi-driver: <d>, csi-mode: <m>, csi-version: <v>, address: <a>, socket: <s>, lock-backend: <b>`
(upstream's wording, with `go version` in place of `node version` and the Tarn-only
`lock-backend` appended). Ported from `bin/democratic-csi`.

#### Scenario: Start-up message text
- **WHEN** `run` (injected constructor) gets `--driver-config-file=<tmp>/c.yaml --csi-version=1.5.0 --csi-name=org.democratic-csi.nfs --csi-mode controller node --server-address=127.0.0.1 --server-port=<free port> --server-socket=<short tmp>/csi.sock`, and `<tmp>/c.yaml` contains `driver: nfs-client`
- **THEN** stdout contains one JSON line with `level` `info` whose `message` starts with `starting csi server - go version: ` and contains `config file: <resolved tmp>/c.yaml, csi-name: org.democratic-csi.nfs, csi-driver: nfs-client, csi-mode: controller,node, csi-version: 1.5.0, address: 127.0.0.1:<free port>, socket: unix://<short tmp>/csi.sock, lock-backend: memory`

#### Scenario: Text logs on request
- **WHEN** the same run has `TARN_LOG_FORMAT=text` in environ
- **THEN** the start-up line on stdout is a text line containing `product=tarn` and `level=info`

### Requirement: Start-up message values

The start-up message SHALL use:

- `runtime.Version()`;
- `version.Get().Version`;
- `cfg.Path()`;
- the CSI name;
- `cfg.Driver()`;
- the modes joined by `,`;
- the effective CSI version;
- `BindAddress()`;
- `BindSocket()`;
- the selected lock backend (`memory` or `kubernetes`).

The record MUST also carry these values as the attributes `version`, `config_file`,
`csi_name`, `driver`, `csi_mode`, `csi_version`, `address`, `socket` and `lock_backend`.

#### Scenario: Start-up attributes
- **WHEN** the start-up-message scenario runs
- **THEN** the JSON record has `driver` `nfs-client`, `csi_name` `org.democratic-csi.nfs`, `csi_mode` `controller,node`, `csi_version` `1.5.0`, `address` `127.0.0.1:<free port>`, `socket` `unix://<short tmp>/csi.sock`, `lock_backend` `memory`, `service` `democratic-csi` and `product` `tarn`

#### Scenario: Effective version is logged
- **WHEN** the same run has `CSI_VERSION=1.9.0` in environ
- **THEN** the message contains `csi-version: 1.9.0` and `csi_version` is `1.9.0`

## ADDED Requirements

### Requirement: Lock backend at start-up

`run` SHALL call `locking.Select` with `Controller` = `CSIModes` contains `controller`, the
loaded config, `Options.LockBackend`, the CSI name, the injected `LookupEnv`, `os.ReadFile`,
`os.Hostname` and the shared `Deps.Kube`, and pass the result's `Locker` to `server.Config`.
If `Select` fails, `run` MUST log the error at `error`, write it as one line to stderr and
return 1 without the start-up line.

#### Scenario: Auto outside a cluster warns in controller mode
- **WHEN** the start-up-message scenario runs with no `tarn` key in the config and no `KUBERNETES_SERVICE_HOST` in environ
- **THEN** stdout holds exactly one `warn` record containing `running more than one controller replica is unsafe`, before the start-up line, and the start-up line has `lock-backend: memory`

#### Scenario: Node-only mode has no warning
- **WHEN** the same run uses `--csi-mode=node`
- **THEN** no `warn` record is written and the start-up line has `lock-backend: memory`

#### Scenario: Explicit memory has no warning
- **WHEN** the controller run has `TARN_LOCK_BACKEND=memory` in environ
- **THEN** no `warn` record is written

#### Scenario: Kubernetes outside a cluster exits 1
- **WHEN** the controller run has `TARN_LOCK_BACKEND=kubernetes` and no `KUBERNETES_SERVICE_HOST` in environ
- **THEN** the exit code is 1, stderr is one line containing `operation lock backend "kubernetes"`, and stdout has no `starting csi server` record

#### Scenario: Invalid config backend exits 1
- **WHEN** the controller run's config has `tarn: {controller: {locking: {backend: etcd}}}`
- **THEN** the exit code is 1 and stderr is `invalid tarn.controller.locking.backend "etcd" (choices: auto, memory, kubernetes)` followed by a newline

### Requirement: Locker closed on shutdown

After `server.Run` returns, `run` SHALL call the selection result's `Close` exactly once before
returning, so Lease renewal goroutines stop and held Leases are deleted.

#### Scenario: Close after signal
- **WHEN** the valid-run scenario receives `SIGTERM`
- **THEN** `run` returns 15 and `goleak.VerifyNone` passes for the test
