# startup Specification

## Purpose

TBD - created by archiving change add-cli-config-logging. Update Purpose after archive.

## Requirements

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

### Requirement: Exit codes

`run` SHALL return 0 after `--help` or `--version`. For every error it MUST return 1 after
writing one line with the error message to stderr. Ported from `bin/democratic-csi`
(`process.exit(1)` paths).

#### Scenario: Help and version exit 0
- **WHEN** `run("tarn", ["--help"], nil, …)` runs, and `run("tarn", ["--version"], nil, …)` in a second case
- **THEN** the exit code is 0 and stdout is not empty

#### Scenario: Listener error exits 1
- **WHEN** `run` gets the required flags but no listener
- **THEN** the exit code is 1 and stderr is `must listen on tcp and/or unix socket` followed by a newline

#### Scenario: Missing required flag exits 1
- **WHEN** `run("tarn", nil, nil, …)` runs
- **THEN** the exit code is 1 and stderr contains `is required`

#### Scenario: Unreadable config exits 1
- **WHEN** `run` gets valid flags whose `--driver-config-file` does not exist
- **THEN** the exit code is 1 and stderr contains `failed parsing config file: <path>`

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

### Requirement: Ignored Node.js-only variables are logged at debug

For each name returned by `cli.IgnoredNodeEnv(environ)`, `cmd/tarn` SHALL log one `debug`
record `ignoring Node.js-only environment variable` with the attribute `name=<NAME>`, and it
MUST NOT log the value (`docs/compatibility.md` §1).

#### Scenario: Debug lines for Node variables
- **WHEN** a valid run has `--log-level=debug` and environ contains `NODE_ENV=production` and `MANUAL_GC_INTERVAL=5`
- **THEN** stdout holds two debug records with `name` `MANUAL_GC_INTERVAL` and `NODE_ENV`, and no attribute of either record has the value `production` or `5`

#### Scenario: Hidden at info
- **WHEN** the same run uses the default level `info`
- **THEN** no `ignoring Node.js-only environment variable` record is written

### Requirement: Compatibility name

Invoked as `democratic-csi` or `democratic-csi.exe` (the image symlink), the binary SHALL behave
exactly as `tarn`, except that the `--version` line ends with ` (democratic-csi compatible)`
(ADR 0015).

#### Scenario: Same start-up under the compatibility name
- **WHEN** the start-up-message scenario runs with argv0 `democratic-csi`
- **THEN** the exit code, stderr and start-up message are the same as with argv0 `tarn`

#### Scenario: Version under the compatibility name
- **WHEN** `run("democratic-csi", ["--version"], nil, …)` runs
- **THEN** the exit code is 0 and stdout ends with `(democratic-csi compatible)` and a newline

### Requirement: Testable entry point

`main` SHALL subscribe to `server.ShutdownSignals()` and exit with
`run(filepath.Base(os.Args[0]), os.Args[1:], os.Environ(), stdout, stderr)`. `run` delegates to
an unexported function that takes the driver constructor and the signal channel, so tests
inject a driver and signals. Start-up message scenarios use an injected Identity-only driver.

#### Scenario: Injected signal stops the run
- **WHEN** the inner function runs with an injected Identity-only driver and its signal channel receives `SIGTERM` once the socket exists
- **THEN** it returns 15 without any real process signal being sent

### Requirement: Driver initialisation

`run` SHALL log `initializing csi driver: <driver>` at `info`, then call the constructor
(`driver.New` in production) with the shared `driver.Deps` (see Shared dependencies) and the
config. If the call fails, `run` MUST log the error at `error`, write it as one line to stderr,
and return 1 without the start-up line. Ported from `bin/democratic-csi` (`factory` try/catch).

#### Scenario: Unported driver
- **WHEN** `run` gets valid flags and a config with `driver: nfs-client`, using the real `driver.New`
- **THEN** the exit code is 1, stderr is `driver nfs-client is not implemented in this build` followed by a newline, and stdout has no `starting csi server` record

#### Scenario: Unknown driver
- **WHEN** the config has `driver: nfs`
- **THEN** the exit code is 1 and stderr is `invalid csi driver: nfs` followed by a newline

### Requirement: Server configuration from options

`run` SHALL build `server.Config` from the options:

- `TCPAddress` = `net.JoinHostPort(ServerAddress, ServerPort)` when both are set, else empty;
- `Socket` = `BindSocket()`;
- `SocketMode` = `ServerSocketPermissionsMode`;
- `Controller` and `Node` from `CSIModes`;
- `DriverLabel` = `driver.UpstreamClass(cfg.Driver())`;
- `VolumeContext` = the `Deps.VolumeContext` given to the constructor.

#### Scenario: Node-only mode
- **WHEN** the injected run has `--csi-mode=node`
- **THEN** `NodeGetCapabilities` over the socket reaches the Node adapter and `ControllerGetCapabilities` returns `Unimplemented` (`unknown service`)

#### Scenario: Volume context recorded under csi-sanity
- **WHEN** the injected run has `CSI_SANITY=1` in environ, its node records the `Deps`, and `NodeStageVolume` (volume `v1`, context `{"a":"b"}`) is called over the socket
- **THEN** `Deps.VolumeContext.Get("v1")` returns `{"a":"b"}, true`

### Requirement: Serving until a signal

`run` SHALL return the exit code from `server.Run`: the upstream signal number after a signal,
or 0 when the context ends. If `server.Run` returns an error, `run` MUST write it to stderr as
one line and return 1. Ported from `bin/democratic-csi` (`process.exit(codeNumber)`).

#### Scenario: Exit code from the signal
- **WHEN** the valid-run scenario sends `SIGINT` instead of `SIGTERM`
- **THEN** `run` returns 2 and the socket file no longer exists

#### Scenario: Bind failure
- **WHEN** the socket path names an existing regular file
- **THEN** `run` returns 1 and stderr has one line with the bind error

### Requirement: Shared dependencies

`run` SHALL build one `driver.Deps` with: `Logger` and `Options`; `Cache` =
`driver.NewCache()`; `LookupEnv` over `environ`; `Kube` = `kube.New(nil)` (lazy, so nothing
connects at start-up); `Templates` = `tmpl.NewRenderer()`; and `VolumeContext` =
`base.NewVolumeContextCache(LookupEnv, Logger)`. It MUST NOT read the process environment
directly.

#### Scenario: Dependencies passed
- **WHEN** an injected constructor records its `Deps` and environ contains `CSI_NODE_ID=n1`
- **THEN** `Cache`, `Kube`, `Templates` and `VolumeContext` are non-nil, and `LookupEnv("CSI_NODE_ID")` returns `n1, true`

#### Scenario: No cluster needed
- **WHEN** the valid-run scenario runs outside a Kubernetes cluster
- **THEN** start-up succeeds, because the kube client is not built until first use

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
