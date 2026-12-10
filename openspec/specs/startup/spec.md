# startup Specification

## Purpose

TBD - created by archiving change add-cli-config-logging. Update Purpose after archive.

## Requirements

### Requirement: Start-up sequence

`main` SHALL exit with `run(filepath.Base(os.Args[0]), os.Args[1:], os.Environ(), stdout,
stderr)`. `run` MUST run, in order: `cli.Parse`, `logging.New` writing to stdout, the
Node.js-only debug lines, `config.Load`, the start-up line, then exit. Ported from
`bin/democratic-csi` (start-up flow).

#### Scenario: Valid run produces the start-up line
- **WHEN** `run` gets valid flags and a readable config
- **THEN** stdout holds exactly one `starting csi server` record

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

After a successful load, `run` SHALL log one `info` record with the message
`starting csi server - go version: <v>, package version: <v>, config file: <path>, csi-name: <n>, csi-driver: <d>, csi-mode: <m>, csi-version: <v>, address: <a>, socket: <s>`.
This is upstream's wording with `node version` replaced by `go version`. Ported from
`bin/democratic-csi` (`logger.info("starting csi server - …")`).

#### Scenario: Start-up message text
- **WHEN** `run` gets `--driver-config-file=<tmp>/c.yaml --csi-version=1.5.0 --csi-name=org.democratic-csi.nfs --csi-mode controller node --server-address=0.0.0.0 --server-port=9000 --server-socket=/csi/csi.sock`, and `<tmp>/c.yaml` contains `driver: nfs-client`
- **THEN** stdout contains one JSON line with `level` `info` whose `message` starts with `starting csi server - go version: ` and contains `config file: <resolved tmp>/c.yaml, csi-name: org.democratic-csi.nfs, csi-driver: nfs-client, csi-mode: controller,node, csi-version: 1.5.0, address: 0.0.0.0:9000, socket: unix:///csi/csi.sock`

#### Scenario: Text logs on request
- **WHEN** the same run has `TARN_LOG_FORMAT=text` in environ
- **THEN** the start-up line on stdout is a text line containing `product=tarn` and `level=info`

### Requirement: Start-up message values

The start-up message SHALL use `runtime.Version()`, `version.Get().Version`, `cfg.Path()`, the
CSI name, `cfg.Driver()`, the modes joined by `,`, the effective CSI version, `BindAddress()`
and `BindSocket()`. The record MUST also carry these values as the attributes `version`,
`config_file`, `csi_name`, `driver`, `csi_mode`, `csi_version`, `address` and `socket`.

#### Scenario: Start-up attributes
- **WHEN** the start-up-message scenario runs
- **THEN** the JSON record has `driver` `nfs-client`, `csi_name` `org.democratic-csi.nfs`, `csi_mode` `controller,node`, `csi_version` `1.5.0`, `address` `0.0.0.0:9000`, `socket` `unix:///csi/csi.sock`, `service` `democratic-csi` and `product` `tarn`

#### Scenario: Effective version is logged
- **WHEN** the same run has `CSI_VERSION=1.9.0` in environ
- **THEN** the message contains `csi-version: 1.9.0` and `csi_version` is `1.9.0`

### Requirement: Server not implemented yet

After the start-up line, `cmd/tarn` SHALL write
`tarn: server not implemented yet (see docs/roadmap.md)` to stderr and exit 1, until request 02
adds the server.

#### Scenario: Valid inputs end with not implemented
- **WHEN** `run` gets valid flags and a readable config
- **THEN** the exit code is 1, stdout holds the start-up line and stderr is `tarn: server not implemented yet (see docs/roadmap.md)` followed by a newline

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
