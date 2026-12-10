# Design: add-cli-config-logging

## Context

Upstream `bin/democratic-csi` lines 1–170 and 403–429 do the start-up work in one script:

- yargs with `.env("DEMOCRATIC_CSI")`;
- a `configParser` that reads the YAML during flag parsing, applies the
  `CONTAINER_SANDBOX_MOUNT_POINT` prefix and finds the realpath;
- the listen check;
- `traverse(options).forEach` with `expandenv` + `JSON.parse`;
- `CSI_VERSION || args.csiVersion`;
- the `starting csi server - …` line.

`src/utils/logger.js` builds winston with levels error…silly. Tarn splits this across
`internal/cli`, `internal/config`, `internal/logging` and `cmd/tarn`, which are all `doc.go`
stubs today. `cmd/tarn/main.go` already has `versionLine` and the `democratic-csi` name.
`go.mod` has no requires.

## Go API (consumed by request 02)

```go
// internal/cli
var ErrHandled = errors.New("help or version shown") // exit 0
type Options struct {
	DriverConfigFile            string   // sandbox prefix applied
	LogLevel                    string   // upstream name
	LogFormat                   string   // "json" | "text"
	CSIVersion                  string   // effective (CSI_VERSION wins)
	CSISemver                   *semver.Version
	CSIName                     string
	CSIModes                    []string // "controller", "node"
	ServerAddress               string
	ServerPort                  int
	ServerSocket                string
	ServerSocketPermissionsMode string
}
func Parse(argv0 string, args []string, lookupEnv func(string) (string, bool), stdout io.Writer) (*Options, error)
func (o *Options) BindAddress() string
func (o *Options) BindSocket() string
func IgnoredNodeEnv(environ []string) []string

// internal/config
func Load(path string, getenv func(string) string) (*Config, error)
func (c *Config) Get(path string) (any, bool)
func (c *Config) GetString(path string) (string, bool) // also GetBool, GetInt (int64)
func (c *Config) Decode(path string, into any) error
func (c *Config) Driver() string
func (c *Config) InstanceID() string
func (c *Config) Path() string

// internal/logging
const LevelVerbose, LevelSilly slog.Level = -2, -8
type Format string // FormatJSON, FormatText
func ParseLevel(name string) (slog.Level, error)
func ParseFormat(name string) (Format, error)
func New(level slog.Level, format Format, w io.Writer) *slog.Logger
```

All inputs (args, environment, writers) are parameters, so tests are hermetic and pass on
macOS. The packages hold no package-level mutable state and use no `init()`.

## Decisions

1. **The CLI is cobra with a pre-pass for `--csi-mode` forms.** pflag cannot read
   `--csi-mode controller node`, so before cobra parses, a small pre-pass rewrites the values
   that follow `--csi-mode` (the next arguments that do not start with `-`) into repeated
   `--csi-mode=<v>` arguments. Env binding is done by hand after parsing: for each flag that
   was not `Changed`, try `TARN_<NAME>` and then `DEMOCRATIC_CSI_<NAME>`. *Rejected:* viper
   (forbidden by `docs/toolchain.md`); a hand-written parser (the request names cobra).
2. **Unknown flags are whitelisted** (`FParseErrWhitelist.UnknownFlags`), and positional args
   are allowed. yargs without `.strict()` accepts both, so a chart that passes extra flags
   keeps starting. Cobra's completion command is disabled.
3. **Validation order is: help/version, required flags, choices, `--csi-version`, then the
   listener rule.** The config file is read afterwards by `config.Load`, while upstream reads
   it during parsing. Only which error appears first differs when several inputs are wrong;
   accepted and rejected inputs are the same.
4. **The required-flag message is `<flag> is required`**, which is upstream's `demandOption`
   text. Choice errors name the flag, the value and the choices. Their wording is not part of
   the contract (only `must listen on tcp and/or unix socket` is), so it may be clearer than
   yargs.
5. **`CSI_VERSION` does not satisfy the requirement.** Upstream's `demandOption` checks
   `--csi-version`/`DEMOCRATIC_CSI_CSI_VERSION` only. The effective value is validated against
   the list too. Upstream would crash loading a missing proto file; Tarn fails with a clear
   error.
6. **The start-up line logs the effective CSI version.** Upstream logs `args.csiVersion`, the
   flag value, even when `CSI_VERSION` overrides it. Logging the version that actually gates
   capabilities is more honest, and the two differ only when `CSI_VERSION` is set.
7. **The start-up message keeps upstream wording**, with `node version` → `go version`, so
   searches for `starting csi server` and `csi-driver:` keep working. Structured attributes
   are added for JSON consumers.
8. **JSON records use winston's field names and metadata.** The published upstream image runs
   with `NODE_ENV=production`, so it logs `{"level","message","timestamp","service":
   "democratic-csi","host"}`; log queries and alerts in existing installations read these
   fields, so they are identifiers that keep upstream's names (ADR 0015). `logging.New` uses a
   `ReplaceAttr` that renames `msg` → `message` and `time` → `timestamp` (UTC,
   `2006-01-02T15:04:05.000Z`, like `Date.toISOString()`) for the JSON handler, and adds
   `service=democratic-csi`, `host=<os.Hostname()>` and `product=tarn` to every record. Text
   output keeps slog's keys. *Rejected:* slog's default keys (`msg`, `time`), which would break
   field-based log queries when the image is swapped.
9. **The default log level is `info`**, per `docs/compatibility.md` §1. Upstream's logger
   defaults to `verbose` unless `NODE_ENV=production`, and the published image sets
   production.
10. **Logs go to stdout and errors to stderr.** winston's Console transport and upstream's
    `console.log` errors both write to stdout. Errors move to stderr for clearer exit
    behaviour; Kubernetes collects both streams.
11. **Numbers in the config tree are normalised**: int64 when integral and in range, float64
    otherwise. JavaScript has one number type, so `443` from YAML and `"443"` coerced through
    JSON must look the same to consumers. The golden test applies the same normalisation to
    the decoded golden `value`. JSON.parse is emulated with `encoding/json/v2` (or v1) on the
    expanded string. Any trailing data or invalid JSON keeps the string, and JSON whitespace
    around the value is allowed (` 42 ` → 42).
12. **lodash `_.get`**: dot and `[N]` segments, plus the top-level exact-key rule from lodash
    `isKey`. A deeper exact-key lookup is not done, because lodash does not do it either.
13. **An empty environment value counts as unset** for flag binding. Upstream's `expandenv`
    already treats empty as unset, and empty values of the bound flags are falsy upstream.
14. **`TARN_LOG_FORMAT` is env-only** (ADR 0010). It has no flag and no `DEMOCRATIC_CSI_`
    alias, because it is a new Tarn setting (ADR 0015). Invalid values fail start-up instead
    of falling back silently.
15. **`-h` and `-v` shorthands are kept.** yargs has neither, but the existing binary accepts
    `-v`, cobra adds `-h`, and neither collides with an upstream flag.
16. **Dependencies:** cobra v1.10.2, pflag v1.1.0, yaml v4 v4.0.0, semver/v3 v3.5.0 and go-cmp
    v0.7.0, all from the allow-list, so no ADR is needed. `internal/logging` uses only the
    standard library, so its task does not touch `go.mod` and can run in parallel. The config
    and cli tasks both touch `go.mod`/`go.sum`, so they run in sequence.

## Contract changes

None configured. The change implements `docs/compatibility.md` §1, §2 and §8 without changing
them. `docs/compatibility.md` §8 gets one clarifying clause naming `TARN_LOG_FORMAT=text` as
the switch for the existing "text handler available" sentence.

## Risks

- yaml v4 might decode a corpus file differently from js-yaml (for example timestamps or
  merge keys). The corpus test catches this. `docs/toolchain.md` allows falling back to yaml
  v3 v3.0.6 without an ADR.
- Upstream's `env[match] || ""` and our `getenv` agree on empty strings. A variable whose name
  differs only by stripped characters (`${A-B}` → `AB`) follows the regex exactly, and the
  golden file pins the cases that matter.
