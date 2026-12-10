## MODIFIED Requirements

### Requirement: Start-up sequence

`run` SHALL run, in order:

1. `cli.Parse`;
2. `logging.New` writing to stdout;
3. the Node.js-only debug lines;
4. `config.Load`;
5. the `initializing csi driver: <driver>` record;
6. the driver constructor;
7. `oplock.New(oplock.BackendMemory)`;
8. the start-up line;
9. `server.Run` until a signal arrives.

Ported from `bin/democratic-csi` (start-up flow).

#### Scenario: Valid run produces the start-up line
- **WHEN** `run`'s inner function gets valid flags, a readable config, a socket in a short temp directory, an injected constructor returning an Identity-only driver, and a signal channel that receives `SIGTERM` once the socket exists
- **THEN** stdout holds, in order, one `initializing csi driver: <driver>` record, exactly one `starting csi server` record, and `server fully shutdown, exiting`

### Requirement: Start-up log message

After the driver is constructed, `run` SHALL log one `info` record
`starting csi server - go version: <v>, package version: <v>, config file: <path>, csi-name: <n>, csi-driver: <d>, csi-mode: <m>, csi-version: <v>, address: <a>, socket: <s>`
(upstream's wording, with `go version` in place of `node version`). Ported from
`bin/democratic-csi`.

#### Scenario: Start-up message text
- **WHEN** `run` (injected constructor) gets `--driver-config-file=<tmp>/c.yaml --csi-version=1.5.0 --csi-name=org.democratic-csi.nfs --csi-mode controller node --server-address=127.0.0.1 --server-port=<free port> --server-socket=<short tmp>/csi.sock`, and `<tmp>/c.yaml` contains `driver: nfs-client`
- **THEN** stdout contains one JSON line with `level` `info` whose `message` starts with `starting csi server - go version: ` and contains `config file: <resolved tmp>/c.yaml, csi-name: org.democratic-csi.nfs, csi-driver: nfs-client, csi-mode: controller,node, csi-version: 1.5.0, address: 127.0.0.1:<free port>, socket: unix://<short tmp>/csi.sock`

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
- `BindSocket()`.

The record MUST also carry these values as the attributes `version`, `config_file`,
`csi_name`, `driver`, `csi_mode`, `csi_version`, `address` and `socket`.

#### Scenario: Start-up attributes
- **WHEN** the start-up-message scenario runs
- **THEN** the JSON record has `driver` `nfs-client`, `csi_name` `org.democratic-csi.nfs`, `csi_mode` `controller,node`, `csi_version` `1.5.0`, `address` `127.0.0.1:<free port>`, `socket` `unix://<short tmp>/csi.sock`, `service` `democratic-csi` and `product` `tarn`

#### Scenario: Effective version is logged
- **WHEN** the same run has `CSI_VERSION=1.9.0` in environ
- **THEN** the message contains `csi-version: 1.9.0` and `csi_version` is `1.9.0`

## REMOVED Requirements

### Requirement: Server not implemented yet

**Reason**: request 02 adds the server; `cmd/tarn` now serves until a signal arrives.
**Migration**: replaced by "Driver initialisation" and "Serving until a signal" below.

## ADDED Requirements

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
(`driver.New` in production) with `driver.Deps{Logger, Options}` and the config. If the call
fails, `run` MUST log the error at `error`, write it as one line to stderr, and return 1 without
the start-up line. Ported from `bin/democratic-csi` (`factory` try/catch).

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
- `DriverLabel` = `driver.UpstreamClass(cfg.Driver())`.

#### Scenario: Node-only mode
- **WHEN** the injected run has `--csi-mode=node`
- **THEN** `NodeGetCapabilities` over the socket reaches the Node adapter and `ControllerGetCapabilities` returns `Unimplemented` (`unknown service`)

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
