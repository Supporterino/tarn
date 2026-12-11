# command-line Specification

## Purpose

TBD - created by archiving change add-cli-config-logging. Update Purpose after archive.

## Requirements

### Requirement: Upstream flags

`cli.Parse` SHALL accept every flag in `docs/compatibility.md` §1 with upstream's types:
`--driver-config-file`, `--log-level`, `--csi-version`, `--csi-name`, `--csi-mode`,
`--server-address`, `--server-port` (integer), `--server-socket`,
`--server-socket-permissions-mode`, `--version` and `--help`. Ported from `bin/democratic-csi`
(yargs `.option(...)` chain).

#### Scenario: Minimal valid command line
- **WHEN** `Parse` runs with `--driver-config-file=/c.yaml --csi-version=1.5.0 --csi-name=org.democratic-csi.nfs --server-socket=/csi/csi.sock` and an empty environment
- **THEN** it returns Options with DriverConfigFile `/c.yaml`, CSIVersion `1.5.0`, CSIName `org.democratic-csi.nfs`, ServerSocket `/csi/csi.sock`, ServerAddress empty, ServerPort 0, and a nil error

#### Scenario: Non-numeric port
- **WHEN** `--server-port=abc` is given
- **THEN** `Parse` returns an error naming `server-port` and the value `abc`

### Requirement: Flag defaults

When a flag is not given, `cli.Parse` SHALL use upstream's default: `--log-level` `info`,
`--csi-mode` `[controller, node]` and `--server-socket-permissions-mode` `0600`. Ported from
`bin/democratic-csi` (yargs `default`); the `info` level follows `docs/compatibility.md` §1.

#### Scenario: Defaults applied
- **WHEN** the minimal valid command line is parsed with an empty environment
- **THEN** LogLevel is `info`, LogFormat is `json`, CSIModes is `[controller node]` and ServerSocketPermissionsMode is `0600`

### Requirement: Non-strict parsing

`cli.Parse` SHALL ignore positional arguments and unknown flags, as yargs does without
`.strict()`. Ported from `bin/democratic-csi`.

#### Scenario: Unknown flags and positional arguments are ignored
- **WHEN** a valid command line also contains `--some-future-flag=1` and the positional argument `extra`
- **THEN** `Parse` returns the same Options as without them and a nil error

### Requirement: Environment binding and precedence

Every flag except `--help` and `--version` SHALL also be read from `DEMOCRATIC_CSI_<NAME>` and
`TARN_<NAME>` (flag name upper-cased, `-` → `_`). The precedence MUST be flag > `TARN_*` >
`DEMOCRATIC_CSI_*` > default. An empty variable MUST count as unset. Ported from
`bin/democratic-csi` (`yargs.env`); the `TARN_` alias follows ADR 0015.

#### Scenario: Flag wins over both environment variables
- **WHEN** `--csi-name=a` is given, `TARN_CSI_NAME=b` and `DEMOCRATIC_CSI_CSI_NAME=c`
- **THEN** CSIName is `a`

#### Scenario: TARN alias wins over DEMOCRATIC_CSI
- **WHEN** `--csi-name` is not given, `TARN_CSI_NAME=b` and `DEMOCRATIC_CSI_CSI_NAME=c`
- **THEN** CSIName is `b`

#### Scenario: Upstream variable alone
- **WHEN** `--csi-name` is not given, `TARN_CSI_NAME` is unset and `DEMOCRATIC_CSI_CSI_NAME=c`
- **THEN** CSIName is `c`

#### Scenario: Every flag binds to both prefixes
- **WHEN** each of `DRIVER_CONFIG_FILE`, `LOG_LEVEL`, `CSI_VERSION`, `CSI_NAME`, `CSI_MODE`, `SERVER_ADDRESS`, `SERVER_PORT`, `SERVER_SOCKET` and `SERVER_SOCKET_PERMISSIONS_MODE` is set with the `DEMOCRATIC_CSI_` prefix (in one table case) or the `TARN_` prefix (in another), and no flags are given
- **THEN** the matching Options field holds the variable's value in both cases

#### Scenario: Empty variable counts as unset
- **WHEN** `TARN_CSI_NAME=""` and `DEMOCRATIC_CSI_CSI_NAME=c`
- **THEN** CSIName is `c`

### Requirement: csi-mode array forms

`--csi-mode` SHALL accept the yargs array forms the Helm chart uses: `--csi-mode=<v>`, the flag
repeated, and one flag followed by space-separated values. Each argument after the flag that
does not start with `-` is a value. Ported from `bin/democratic-csi` (`csi-mode`,
`type: "array"`).

#### Scenario: Single value with equals
- **WHEN** `--csi-mode=controller` is given
- **THEN** CSIModes is `[controller]`

#### Scenario: Repeated flag
- **WHEN** `--csi-mode=controller --csi-mode=node` is given
- **THEN** CSIModes is `[controller node]`

#### Scenario: Space-separated values
- **WHEN** `--csi-mode controller node --csi-name=x` is given (with the other required flags)
- **THEN** CSIModes is `[controller node]` and CSIName is `x`

### Requirement: csi-mode values

Each `--csi-mode` value SHALL be `controller` or `node`. Duplicates MUST be dropped, keeping
first-occurrence order. An environment value MUST be split on commas and whitespace. A flag
value MUST replace the environment value and the default as a whole. Ported from
`bin/democratic-csi` (`csi-mode` `choices`).

#### Scenario: Environment value
- **WHEN** no `--csi-mode` flag is given and `DEMOCRATIC_CSI_CSI_MODE=node`
- **THEN** CSIModes is `[node]`

#### Scenario: Duplicates dropped
- **WHEN** `--csi-mode=node --csi-mode=controller --csi-mode=node` is given
- **THEN** CSIModes is `[node controller]`

#### Scenario: Invalid mode
- **WHEN** `--csi-mode=storage` is given
- **THEN** `Parse` returns an error naming `csi-mode`, the value `storage` and the choices `controller, node`

### Requirement: Required flags

`--driver-config-file`, `--csi-version` and `--csi-name` SHALL be required, given as a flag or
in the environment. A missing one MUST produce the error `<flag> is required`, which is
upstream's `demandOption` message. Ported from `bin/democratic-csi` (`demandOption`).

#### Scenario: Missing csi-name
- **WHEN** `--driver-config-file` and `--csi-version` are given but no csi-name flag or env
- **THEN** `Parse` returns an error whose message is `csi-name is required`

#### Scenario: Missing driver-config-file
- **WHEN** everything except the driver config file is given
- **THEN** the error message is `driver-config-file is required`

### Requirement: Log level choices

`--log-level` SHALL be one of `error`, `warn`, `info`, `verbose`, `debug`, `silly`. Any other
value MUST produce an error naming the flag, the value and the choices. Ported from
`bin/democratic-csi` (`log-level` `choices`).

#### Scenario: Invalid log level
- **WHEN** `--log-level=trace` is given
- **THEN** `Parse` returns an error naming `log-level`, `trace` and the six choices

### Requirement: Listener rule

`Parse` SHALL fail with exactly `must listen on tcp and/or unix socket` when `--server-socket`
is empty, `--server-address` is empty and `--server-port` is 0. Each value counts on its own,
using JavaScript truthiness. Ported from `bin/democratic-csi` (listen check).

#### Scenario: No listener
- **WHEN** the required flags are given but no server socket, address or port
- **THEN** the error message is exactly `must listen on tcp and/or unix socket`

#### Scenario: Port zero is absent
- **WHEN** only `--server-port=0` is given as a listener
- **THEN** the error message is `must listen on tcp and/or unix socket`

#### Scenario: Address alone satisfies the rule
- **WHEN** only `--server-address=127.0.0.1` is given as a listener
- **THEN** `Parse` succeeds

### Requirement: Bind address and socket

`Options.BindAddress()` SHALL return `<address>:<port>` when both are set and `""` otherwise.
`Options.BindSocket()` SHALL return the socket prefixed with `unix://` unless it already starts
with `unix://` (compared case-insensitively), and `""` when no socket is set. Ported from
`bin/democratic-csi` (`bindAddress`/`bindSocket`).

#### Scenario: Both listeners
- **WHEN** `--server-address=0.0.0.0 --server-port=9000 --server-socket=/csi/csi.sock` is given
- **THEN** BindAddress() is `0.0.0.0:9000` and BindSocket() is `unix:///csi/csi.sock`

#### Scenario: Socket already a URI
- **WHEN** `--server-socket=UNIX:///csi/csi.sock` is given
- **THEN** BindSocket() is `UNIX:///csi/csi.sock`

#### Scenario: Address without port
- **WHEN** only `--server-address=127.0.0.1` is given as a listener
- **THEN** BindAddress() is the empty string and BindSocket() is the empty string

### Requirement: CSI_VERSION override

The effective CSI version SHALL be `CSI_VERSION` when that variable is non-empty, and the
`--csi-version` value otherwise. `--csi-version` MUST stay required even when `CSI_VERSION` is
set. Options MUST carry the effective version as `CSIVersion` (string) and `CSISemver`
(`*semver.Version`). Ported from `bin/democratic-csi`
(`process.env.CSI_VERSION || args.csiVersion`).

#### Scenario: CSI_VERSION overrides the flag
- **WHEN** `--csi-version=1.5.0` is given and `CSI_VERSION=1.9.0`
- **THEN** CSIVersion is `1.9.0` and CSISemver equals 1.9.0

#### Scenario: CSI_VERSION does not satisfy the requirement
- **WHEN** `CSI_VERSION=1.5.0` is set and no `--csi-version` flag or env is given
- **THEN** the error message is `csi-version is required`

### Requirement: Accepted CSI versions

The effective CSI version SHALL exactly equal one of `0.2.0`, `0.3.0`, `1.0.0` … `1.14.0`. Any
other value, including a non-semver, MUST produce an error naming `csi-version` and the value.
Ported from `bin/democratic-csi` (`csi-version` `choices`), with the list extended per
`docs/compatibility.md` §1.

#### Scenario: Extended version accepted
- **WHEN** `--csi-version=1.14.0` is given
- **THEN** `Parse` succeeds with CSIVersion `1.14.0`

#### Scenario: Version not in the list
- **WHEN** `--csi-version=1.15.0` is given, or `1.5` in a second case
- **THEN** `Parse` returns an error naming `csi-version` and the given value

### Requirement: Container sandbox config path

When `CONTAINER_SANDBOX_MOUNT_POINT` is non-empty, `Options.DriverConfigFile` SHALL be that
value concatenated with the given path, after removing one leading drive letter
(`^[a-zA-Z]:`) from the path. When the variable is unset, the path MUST stay unchanged. Ported
from `bin/democratic-csi` (`configParser`) and `src/utils/general.js` `stripWindowsDriveLetter`.

#### Scenario: Windows HostProcess path
- **WHEN** `CONTAINER_SANDBOX_MOUNT_POINT=C:\C\0eac\` and `--driver-config-file=C:\config\driver-config-file.yaml`
- **THEN** DriverConfigFile is `C:\C\0eac\\config\driver-config-file.yaml`

#### Scenario: No sandbox
- **WHEN** `CONTAINER_SANDBOX_MOUNT_POINT` is unset and `--driver-config-file=C:\config\c.yaml`
- **THEN** DriverConfigFile is `C:\config\c.yaml`

### Requirement: Log format setting

`Parse` SHALL read the Tarn-only variable `TARN_LOG_FORMAT`: unset or empty gives `json`, and
`json` or `text` selects that format. Any other value MUST produce an error naming
`TARN_LOG_FORMAT` and the value. No `DEMOCRATIC_CSI_LOG_FORMAT` variable and no flag exist
(ADR 0010, ADR 0015).

#### Scenario: Text format
- **WHEN** `TARN_LOG_FORMAT=text`
- **THEN** LogFormat is `text`

#### Scenario: Invalid format
- **WHEN** `TARN_LOG_FORMAT=xml`
- **THEN** `Parse` returns an error naming `TARN_LOG_FORMAT` and `xml`

#### Scenario: Upstream-style name is not read
- **WHEN** `DEMOCRATIC_CSI_LOG_FORMAT=text` and `TARN_LOG_FORMAT` is unset
- **THEN** LogFormat is `json`

### Requirement: Help and version output

`--help` (and `-h`) SHALL write usage that lists every flag to stdout. `--version` (and `-v`)
SHALL write `tarn ` + `version.Get().String()` to stdout. Both MUST short-circuit before any
validation and return the sentinel `cli.ErrHandled`. Ported from `bin/democratic-csi`
(`.version()`, `.help()`).

#### Scenario: Version as tarn
- **WHEN** `Parse("tarn", ["--version"], …)` runs with no other flags
- **THEN** stdout is `tarn <version info>` and a newline, with no `compatible` suffix, and the error is `cli.ErrHandled`

#### Scenario: Help
- **WHEN** `Parse("tarn", ["--help"], …)` runs
- **THEN** stdout contains every flag name in the "Upstream flags" requirement, and the error is `cli.ErrHandled`

### Requirement: Compatibility name

When argv0 (with any trailing `.exe` removed) is `democratic-csi`, `Parse` SHALL behave exactly
as it does for `tarn`, except that the version line ends with ` (democratic-csi compatible)`
(ADR 0015).

#### Scenario: Version under the compatibility name
- **WHEN** `Parse("democratic-csi", ["--version"], …)` runs, or `Parse("democratic-csi.exe", ["-v"], …)` in a second case
- **THEN** stdout ends with `(democratic-csi compatible)` and a newline, and the error is `cli.ErrHandled`

#### Scenario: Compatibility name parses like tarn
- **WHEN** the minimal valid command line is parsed with argv0 `democratic-csi`
- **THEN** the Options equal those parsed with argv0 `tarn`

### Requirement: Node.js-only environment variables

`cli.IgnoredNodeEnv(environ []string)` SHALL return the sorted names of the variables in
`environ` that are Node.js-only (`docs/compatibility.md` §1). These are names starting with
`NODE_OPTIONS_CSI_`, `MANUAL_GC` or `LOG_MEMORY_USAGE`, plus `LOG_GRPC_SESSIONS`,
`GRPC_IMPLEMENTATION` and `NODE_ENV`. They have no other effect on Options.

#### Scenario: Node-only variables detected
- **WHEN** environ is `["NODE_ENV=production", "MANUAL_GC_INTERVAL=5", "PATH=/bin", "NODE_OPTIONS_CSI_1=--max-old-space-size=512", "GRPC_IMPLEMENTATION=grpc-js"]`
- **THEN** the result is `["GRPC_IMPLEMENTATION", "MANUAL_GC_INTERVAL", "NODE_ENV", "NODE_OPTIONS_CSI_1"]`

#### Scenario: None set
- **WHEN** environ is `["PATH=/bin", "HOME=/root"]`
- **THEN** the result is empty

### Requirement: Lock backend override

`cli.Parse` SHALL set `Options.LockBackend` from the env-only variable `TARN_LOCK_BACKEND`
(no flag, no `DEMOCRATIC_CSI_` alias; ADR 0015, ADR 0016). Empty or unset leaves it empty. A
value other than `auto`, `memory` or `kubernetes` MUST fail with
`invalid value "<v>" for TARN_LOCK_BACKEND (choices: auto, memory, kubernetes)`.

#### Scenario: Override read
- **WHEN** `Parse` runs with the required flags and `TARN_LOCK_BACKEND=kubernetes`
- **THEN** `Options.LockBackend` is `kubernetes`

#### Scenario: Unset
- **WHEN** `TARN_LOCK_BACKEND` is unset, and in a second case set to the empty string
- **THEN** `Options.LockBackend` is empty in both cases

#### Scenario: Upstream prefix not read
- **WHEN** only `DEMOCRATIC_CSI_LOCK_BACKEND=kubernetes` is set
- **THEN** `Options.LockBackend` is empty

#### Scenario: Invalid value
- **WHEN** `TARN_LOCK_BACKEND=etcd`
- **THEN** `Parse` returns the error `invalid value "etcd" for TARN_LOCK_BACKEND (choices: auto, memory, kubernetes)`
