# Refined request

<!-- Tarn (Go port of democratic-csi), request 01: command line, config loading and logging. Run: loomwright run --request docs/requests/01-cli-config-logging.md -->

## Original

Port the start-up half of `bin/democratic-csi` as the `tarn` command: parse the command line and
the `DEMOCRATIC_CSI_*` environment variables (plus their `TARN_*` aliases), load the driver config
YAML with upstream's exact `${VAR}` expansion and JSON coercion, and set up `log/slog` logging with
upstream's level names. Wire them into `cmd/tarn` so the binary validates its inputs, logs a
start-up line and exits with "server not implemented yet" (the server arrives in request 02).

## Clarifications

- **scope**:
  - `internal/cli`: cobra root command `tarn` with every flag in `docs/compatibility.md` §1, env binding with the `DEMOCRATIC_CSI_` prefix and the `TARN_` alias (flag name upper-cased, `-` → `_`; precedence flag > `TARN_*` > `DEMOCRATIC_CSI_*`), the yargs array forms of `--csi-mode`, required-flag errors, the `must listen on tcp and/or unix socket` rule, `--version` and `--help`. Result is a validated `cli.Options` struct.
  - `CSI_VERSION` env overriding `--csi-version`; `--csi-version` validated as a semver in the accepted list (0.2.0 … 1.14.0).
  - `CONTAINER_SANDBOX_MOUNT_POINT` prefixing of the config path (drive letter stripped), and resolving the config file's real path for the start-up log line.
  - `internal/config`: `Load(path, env)` → `*Config` holding the raw tree; `expandenv` + `JSON.parse` coercion of every string value exactly as upstream; `Get(dotted path)`, `GetString/GetBool/GetInt` helpers with lodash `_.get` semantics (missing → zero value and `false`); `Decode(path, into)` for typed sections; `Driver()` and `InstanceID()` accessors.
  - `internal/logging`: `New(level, format, w)` returning `*slog.Logger`; levels `error`, `warn`, `info`, `verbose`, `debug`, `silly` with those names in output; JSON handler default, text handler with `TARN_LOG_FORMAT=text` (a new Tarn-only setting); `DEMOCRATIC_CSI_LOG_LEVEL` / `TARN_LOG_LEVEL` honoured.
  - `cmd/tarn`: parse → load → log `starting csi server` with the same fields upstream logs plus `product=tarn` (package version = Tarn version, config file, csi-name, driver, modes, csi-version, address, socket) → exit 1 with the not-implemented message. Exit codes: 0 for `--help`/`--version`, 1 for every error.
  - argv[0] dispatch: invoked as `democratic-csi` (the compatibility symlink in the image) the binary behaves exactly like `tarn`; `--version` prints `tarn <version> (democratic-csi compatible)`.
  - Log one debug line for each Node.js-only env var that is set (`docs/compatibility.md` §1) and ignore it.
- **out-of-scope**:
  - The gRPC server, sockets and signals (request 02).
  - Driver selection beyond reading the `driver` key (request 02).
  - Typed option structs for driver sections; consumers add those in their own requests.
- **verification**:
  - Table tests for every flag/env combination in `docs/compatibility.md` §1, including the three `--csi-mode` forms, `TARN_*` vs `DEMOCRATIC_CSI_*` vs flag precedence, and argv[0] `democratic-csi`.
  - `internal/config` reproduces every vector in `internal/config/testdata/expandenv-golden.json` (decoded value and type).
  - A corpus test loads every `reference/democratic-csi/examples/*.yaml` and `reference/democratic-csi/ci/configs/**/*.yaml` (skip the `*.yaml.txt` Kubernetes manifests) and asserts `Driver()` equals the file's `driver` key.
  - YAML 1.2 check: `yes`, `no`, `on`, `off` stay strings.
  - Logging tests: level filtering, upstream level names in JSON output, text format switch.
  - `task check` passes.
- **constraints**:
  - Modules allowed for this request: `github.com/spf13/cobra`, `github.com/spf13/pflag`, `go.yaml.in/yaml/v4`, `github.com/Masterminds/semver/v3`, `github.com/google/go-cmp` (tests).
  - No package-level logger; `cmd` creates one and passes it down.
  - Expansion runs after YAML parsing on string values only (map keys are not expanded), exactly as upstream's `traverse(options).forEach`.
- **extra**:
  - Upstream: `reference/democratic-csi/bin/democratic-csi` lines 1–170 (yargs options, config parser, `traverse` + `expandenv` + `JSON.parse`), `src/utils/general.js` `expandenv`, `src/utils/logger.js`.
  - Golden file generator: `hack/golden/gen.js` (`expandenv.json`).
  - Depends on: nothing. This is the first request.

## Instructions for the architect

Treat the clarifications as part of the request. If they conflict with the original, the
clarification wins. Keep anything not named here out of scope. If a question only a human can
answer remains, list it in the handoff `openQuestions`; the factory asks it and records the
Q&A in `openspec/changes/<id>/questions.md`.

Project rules for this port:

- Read `AGENTS.md`, `ARCHITECTURE.md`, `docs/compatibility.md`, `docs/toolchain.md` and
  `docs/testing.md` before designing.
- Naming (ADR 0015): everything a user sees is Tarn (`tarn` binary, `TARN_*` env vars for new
  settings, `github.com/Supporterino/tarn` module); every identifier upstream stores or reads
  (ZFS properties, `democratic-csi.org/` parameters, `DEMOCRATIC_CSI_*` env vars, driver names)
  stays exactly as upstream has it.
- Read the upstream code cited under **extra** in `reference/democratic-csi/` before writing the
  spec. Every behaviour a user, Kubernetes or a storage system can observe becomes a requirement
  with at least one scenario, and the requirement names the upstream file and function it ports.
- Plan tests against `command.Fake`, replayed transcripts and golden files. Nothing in the unit
  suite may need root, Linux, a real tool or the network; it must pass on macOS.
- Split tasks by package and give every task `repo: "."`, `deps` and `touches`, so tasks in
  independent packages run in parallel and tasks in one package run in order.
- Only add modules from the allow-list in `docs/toolchain.md`.
- The last task adds one change file `.changes/unreleased/<Kind>-<YYYYMMDD>-<HHMMSS>.yaml`
  (kind `Added` for newly ported behaviour unless the request says otherwise, one user-facing
  sentence; format in `docs/releasing.md`) and updates this request's row in `docs/roadmap.md`
  (and `docs/driver-matrix.md` where a driver or building block changes status). Never edit
  `CHANGELOG.md`, create tags or set a version anywhere.
- Never edit anything under `reference/`.
