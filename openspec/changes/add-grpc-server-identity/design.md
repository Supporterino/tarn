# Design: add-grpc-server-identity

## Context

Upstream `bin/democratic-csi` does the following in one script:

- creates the driver with `factory()` (L164–178);
- builds the gRPC server, registering Identity always and Controller/Node by `--csi-mode`
  (`getServer`, L309–401);
- wraps every RPC in `requestHandlerProxy` (L188–307): log, lock check, volume-context cache,
  lock add, handler, lock delete in `finally`, response log, and error mapping;
- binds TCP, then the socket: unlink the path if it is a socket, bind, `chmod` (L577–618);
- on SIGINT/SIGTERM/SIGUSR1/SIGUSR2 shuts down gracefully, removes the socket and exits with
  the number from its `signalMapping` table (L431–516).

In Tarn, `internal/server`, `internal/oplock`, `internal/csiservice` and `internal/driver` are
`doc.go` stubs today. `cmd/tarn` ends with "server not implemented". Request 01 already provides
`cli.Options` (`BindAddress`, `BindSocket`, raw `ServerSocketPermissionsMode`), `config.Config`
(`Get`, `Driver`) and `logging.New`.

## Go API

```go
// internal/oplock
var ErrLocked = errors.New("operation locked")
type Backend string
const BackendMemory Backend = "memory" // "kubernetes": request 27
type Locker interface {
	TryLock(ctx context.Context, keys ...string) (release func(), err error)
	Lock(ctx context.Context, key string) (release func(), err error)
}
func New(b Backend) (Locker, error)
func KeysFor(method string, req any) []string
func AbortedError(keys []string) error // codes.Aborted, upstream message

// internal/logging
func Redact(v any) string

// internal/driver
type Driver interface {
	Identity() csi.IdentityServer
	Controller() csi.ControllerServer // nil: none
	Node() csi.NodeServer             // nil: none
}
type Deps struct { Logger *slog.Logger; Options *cli.Options; Cache any }
func New(ctx context.Context, deps Deps, cfg *config.Config) (Driver, error)
func Names() []string
func UpstreamClass(name string) (string, bool)

// internal/driver/base
type IdentityOptions struct { Name, Version string; DefaultService, DefaultVolumeExpansion []string }
func NewIdentity(cfg *config.Config, o IdentityOptions) (*Identity, error)

// internal/csiservice
func Register(s *grpc.Server, d driver.Driver, controller, node bool)

// internal/server
type VolumeContextRecorder interface {
	Set(ctx context.Context, volumeID string, volumeContext map[string]string) error
}
type Config struct {
	TCPAddress, Socket, SocketMode string
	Controller, Node               bool
	Driver                         driver.Driver
	DriverLabel                    string
	Locker                         oplock.Locker
	Logger                         *slog.Logger
	VolumeContext                  VolumeContextRecorder // nil: no-op
}
func Run(ctx context.Context, cfg Config, signals <-chan os.Signal) (int, error)
func ShutdownSignals() []os.Signal // signals_windows.go / signals_other.go
```

## Decisions

- **Driver shape: keep `ARCHITECTURE.md`'s interface, and make csiservice thin forwarders.**
  The explorer saw a conflict between "Driver returns csi servers" and "csiservice adapters
  delegate to a Driver". They fit together: the adapters embed `Unimplemented*Server` and
  forward only upstream's RPC list to `d.Identity()/Controller()/Node()`. As a result, RPCs
  outside upstream's list (CSI 1.12–1.14 additions, `ControllerModifyVolume`, `GetSnapshot`)
  stay `UNIMPLEMENTED` even when a driver embeds a type that implements them. A nil service also
  yields `UNIMPLEMENTED`. Rejected: a Tarn-specific method set on `Driver`. It duplicates the
  CSI interfaces and contradicts `ARCHITECTURE.md`.
- **`server.Run` takes a `Config` and a signal channel, not `cli.Options` or process
  signals.** Tests can then use `127.0.0.1:0` (cli rejects port 0) and fake signals. `cmd/tarn`
  owns `signal.Notify`. When `ctx` ends, the shutdown runs without the "exit code" line and
  returns 0. The harness uses this.
- **Exit codes follow upstream's table on every OS:** SIGINT 2, SIGTERM 15, SIGUSR1 30,
  SIGUSR2 31. Node hands the handler the signal *name*, and upstream maps it through its
  BSD-numbered table, so Linux exits 30/31 for USR1/USR2 too. `syscall.SIGUSR1/2` do not exist on
  Windows, so `ShutdownSignals` has `_windows.go` (INT, TERM) and `_other.go` (all four)
  variants.
- **Shutdown log lines go through slog** (upstream uses `console.log`) at `info`, with the
  exact message text, so they keep the JSON field contract of compatibility §8.
- **Request log `call:` payload is `{"request":<redacted>}`.** Upstream prints the whole
  grpc-js call object, minus `call`, `canceled` and `_`-keys. Its other fields (metadata
  internals) have no Go equivalent and are not part of anything users search for. The prefix
  wording (`new request - driver: … method: … call: `) is kept byte for byte.
  `driver:` is the upstream class name (`driver.UpstreamClass`), as `driver.constructor.name`
  is. The `handler error` text is `err.Error()`; upstream adds a JS stack trace, which Tarn
  puts in a `stack` attribute only for panics.
- **Redaction lives in `internal/logging`** (its `ARCHITECTURE.md` row says "request
  redaction"). `protosanitizer` runs first, then upstream's top-level `secret` rule. CSI only
  marks top-level fields `csi_secret`, so the two rules overlap, and the upstream rule also
  catches non-CSI values.
- **Lock order follows `ARCHITECTURE.md`, not upstream's exact sequence.** Upstream checks
  locks, writes the volume-context cache, then adds locks. Tarn takes the locks first, then runs
  the hook. With a no-op hook in this request the difference cannot be seen. Upstream's check
  and add is not atomic across `await`. `TryLock` is atomic, which only removes a race.
- **`AbortedError` lists all request keys**, JSON-encoded with `SetEscapeHTML(false)` and no
  trailing newline, as `JSON.stringify`.
- **Socket path:** `unix://` is stripped case-insensitively. (Upstream's prefix check is
  case-insensitive but its strip is case-sensitive; Tarn treats `UNIX://` as a prefix instead of
  a literal path, which is the only sensible reading.) The mode is validated with
  `strconv.ParseUint(mode, 8, 32)` before any listener opens.
- **TCP address:** `cmd/tarn` uses `net.JoinHostPort`, so IPv6 addresses bind. The start-up
  log line keeps `BindAddress()` (unbracketed), as upstream.
- **Startup behaviour:** `driver.New` runs before the start-up line, as upstream's factory
  call does. Because no driver is ported, a real run of `cmd/tarn` now always ends with
  `driver <name> is not implemented in this build`. The startup tests inject a constructor
  through an unexported `runWith`.
- **Identity defaults are `CONTROLLER_SERVICE` + `ONLINE`, as the request says**, instead of
  upstream's base `["UNKNOWN"]`. Most upstream drivers set these two in their constructors.
  `IdentityOptions.Default*` lets request 03 set per-driver defaults (for example `UNKNOWN` for
  base, no `ONLINE` for objectivefs/node-manual). An empty list in config yields an empty list,
  mirroring JS `[] || default`.
- **csi-sanity focus without a ginkgo import.** csi-test v5 `sanity.Test` builds its own
  ginkgo suite and has no skip option. The harness sets the focus through the ginkgo flags,
  which ginkgo v2 attaches to `flag.CommandLine`: `flag.Set("ginkgo.focus", opts.Focus)` before
  `sanity.Test`. That keeps `github.com/onsi/ginkgo/v2` out of `go.mod` as a direct dependency
  (it is not on the allow-list).
  **Fallback (approved by the user):** if the flag route does not take effect with csi-test
  v5.6.0, the harness instead uses `sanity.GinkgoTest(&cfg)` + `ginkgo.RunSpecs(t, …,
  suiteConfig)` with `suiteConfig.FocusStrings = []string{opts.Focus}`. It then imports
  `github.com/onsi/ginkgo/v2` (and `gomega`'s `RegisterFailHandler` if needed) directly, as a
  test-only dependency. The same task then adds ADR `docs/decisions/0018-ginkgo-test-dependency.md`
  with a row in `docs/decisions/README.md`, and allow-list rows in `docs/toolchain.md` at the
  versions csi-test v5.6.0 already requires. The direct import is only allowed in `test/sanity`.
  Ginkgo forbids a second `RunSpecs` in one process, so each package calls `Run` once. Later
  drivers each get their own package under `test/sanity/<driver>`.
- **Short socket paths in tests.** macOS limits `sun_path` to 104 bytes, and `t.TempDir()`
  under `/var/folders/…` with long test names can exceed it. Tests and the harness use
  `os.MkdirTemp("", "tarn-")` and remove the directory with `t.Cleanup`.
- **No `golang.org/x/sync`, no go-grpc-middleware.** The chain is `grpc.ChainUnaryInterceptor`
  with hand-written interceptors. CSI has no streaming RPCs.

## Contract changes

None to `docs/compatibility.md`. Every observable behaviour here ports upstream. The Tarn
additions (manifest, `TARN_*`, lock backends) are already listed there.

## Risks

- Ginkgo's flag binding is an implementation detail of ginkgo v2. If `flag.Set("ginkgo.focus")`
  does not take effect, the approved fallback applies: a direct ginkgo import in `test/sanity`,
  ADR 0018 and an allow-list row. ADR 0018 is assumed to be the next free number. If another
  change takes it first, the implementer uses the next free number.
- csi-test v5 brings ginkgo, gomega and yaml.v2 into `go.sum` as indirect dependencies. They are
  linked only into test binaries and `test/sanity`.
- `GracefulStop` waits for in-flight RPCs indefinitely, as upstream's `tryShutdown` does. The
  kubelet's grace period bounds it.
