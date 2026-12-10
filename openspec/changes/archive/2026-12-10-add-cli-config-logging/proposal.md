## Why

Tarn has to start exactly like democratic-csi before it can serve anything. Today `cmd/tarn`
only knows `--version`. Existing Helm releases pass upstream's flags and `DEMOCRATIC_CSI_*`
environment variables, and their driver configs rely on upstream's `${VAR}` expansion and JSON
coercion of string values. This change ports the start-up half of upstream's
`bin/democratic-csi` (yargs options, config parser, `traverse` + `expandenv` + `JSON.parse`) and
`src/utils/logger.js`, so the binary accepts the same inputs, rejects bad ones the same way and
logs a start-up line. Request 02 needs all of this before it can add the gRPC server.

## What Changes

- `internal/cli`: a cobra root command `tarn` with every flag in `docs/compatibility.md` §1.
  It binds environment variables with the `DEMOCRATIC_CSI_` prefix and the `TARN_` alias
  (flag > `TARN_*` > `DEMOCRATIC_CSI_*`) and accepts the three yargs forms of `--csi-mode`.
  It checks required flags, choices and the `must listen on tcp and/or unix socket` rule. It
  applies the `CSI_VERSION` override and validates against the accepted `--csi-version` list
  (0.2.0 … 1.14.0). It applies the `CONTAINER_SANDBOX_MOUNT_POINT` prefix and handles
  `--help`/`--version`. It reads the new Tarn-only `TARN_LOG_FORMAT` and finds the Node.js-only
  env vars that are set. The result is a validated `cli.Options`.
- `internal/config`: `Load(path, getenv)` reads the YAML with 1.2 core-schema semantics. It runs
  upstream's `expandenv` and then `JSON.parse` on every string value (never on map keys) and
  keeps the raw tree. The package also provides lodash `_.get`-style `Get`/`GetString`/`GetBool`/
  `GetInt`, `Decode` for typed sections, and the `Driver()`, `InstanceID()` and `Path()` (real
  path) accessors.
- `internal/logging`: `New(level, format, w)` returns a `*slog.Logger` with upstream's level
  names (`error`, `warn`, `info`, `verbose`, `debug`, `silly`) in the output. It writes JSON by
  default, with winston's field names (`timestamp`, `level`, `message`) and metadata
  (`service=democratic-csi`, `host`) so existing log queries keep working, or text when
  `TARN_LOG_FORMAT=text`; every record also carries `product=tarn`.
- `cmd/tarn`: parses the flags, builds the logger and logs one debug line for each ignored
  Node.js-only env var. It then loads the config, logs `starting csi server - …` with
  upstream's fields, and exits 1 with `tarn: server not implemented yet (see docs/roadmap.md)`.
  `--help`/`--version` exit 0 and every error exits 1. Invoked as `democratic-csi`, the binary
  behaves like `tarn`, and `--version` adds `(democratic-csi compatible)`.
- Go modules added from the allow-list: `github.com/spf13/cobra`, `github.com/spf13/pflag`,
  `go.yaml.in/yaml/v4`, `github.com/Masterminds/semver/v3`, `github.com/google/go-cmp` (tests).
- A change file, plus the request 01 row in `docs/roadmap.md` set to done.

## Capabilities

### New Capabilities

- `command-line`: flags, environment binding and precedence, validation, `--help`/`--version`,
  argv[0] compatibility name and config path resolution (`internal/cli`).
- `driver-config`: driver YAML loading with upstream expansion and coercion, plus tree access
  (`internal/config`).
- `logging`: slog logger with upstream level names, JSON/text output and `product=tarn`
  (`internal/logging`).
- `startup`: the `tarn` start-up sequence, its log lines and exit codes (`cmd/tarn`).

### Modified Capabilities

- none

## Impact

- Repos: `tarn` (`.`) only. Packages: `internal/cli`, `internal/config`, `internal/logging`,
  `cmd/tarn`. Also `go.mod`/`go.sum`, `docs/roadmap.md`, `docs/compatibility.md` (one sentence
  naming `TARN_LOG_FORMAT`) and `.changes/unreleased/`.
- Contracts: none are configured. The change implements `docs/compatibility.md` §1 (flags,
  env), §2 (config loading) and §8 (log levels) and changes none of them. The only new setting
  is the Tarn-only `TARN_LOG_FORMAT` (ADR 0010, ADR 0015).
- APIs: Go APIs `cli.Parse`/`cli.Options`, `config.Load`/`*config.Config`, `logging.New`, which
  request 02 consumes.
- Data: none. Nothing is stored. Configs are read only.
