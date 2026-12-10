## 1. tarn

- [x] 1.1 internal/oplock: KeysFor, Locker, memory backend, New(Backend), ErrLocked, AbortedError, tests
  - repo: tarn
  - deps: none
  - touches: internal/oplock/**, go.mod, go.sum
- [x] 1.2 internal/logging: Redact (protosanitizer + top-level secret rule), tests
  - repo: tarn
  - deps: 1.1
  - touches: internal/logging/**, go.mod, go.sum
- [x] 1.3 internal/driver: Driver interface, Deps, New over the 34 names, Names, UpstreamClass, tests
  - repo: tarn
  - deps: 1.1
  - touches: internal/driver/*.go
- [x] 1.4 internal/driver/base: minimal Identity (GetPluginInfo, GetPluginCapabilities from config, Probe), tests
  - repo: tarn
  - deps: 1.2
  - touches: internal/driver/base/**
- [x] 1.5 internal/csiservice: Identity/Controller/Node adapters forwarding upstream's RPC set, Register by mode, tests
  - repo: tarn
  - deps: 1.3
  - touches: internal/csiservice/**
- [x] 1.6 internal/server: listeners, socket handling, interceptor chain, Run with graceful shutdown, ShutdownSignals, tests with goleak
  - repo: tarn
  - deps: 1.1, 1.2, 1.5
  - touches: internal/server/**, go.mod, go.sum
- [x] 1.7 test/sanity: Run harness and Identity-only csi-sanity test
  - repo: tarn
  - deps: 1.4, 1.6
  - touches: test/sanity/**, go.mod, go.sum, docs/decisions/0018-*.md, docs/decisions/README.md, docs/toolchain.md
- [x] 1.8 cmd/tarn: driver initialisation, Locker, serve until signal, injectable runWith, updated tests
  - repo: tarn
  - deps: 1.3, 1.4, 1.6
  - touches: cmd/tarn/**
- [x] 1.9 Change file and roadmap row 02 done
  - repo: tarn
  - deps: 1.7, 1.8
  - touches: .changes/unreleased/Added-*.yaml, docs/roadmap.md

### Notes per task

1.1: Implements specs/operation-lock. Add `github.com/container-storage-interface/spec`
v1.14.0 and `google.golang.org/grpc` v1.85.1 (pulls `google.golang.org/protobuf`). `KeysFor`
type-switches on the `*csi.*Request` types. The memory backend is a mutex plus a
`map[string]chan struct{}`. `Lock` waiters select on the channel and `ctx.Done()`. `AbortedError`
uses a `json.Encoder` with `SetEscapeHTML(false)` and trims the newline. Test names cite
`src/utils/general.js lockKeysFromRequest` and `bin/democratic-csi operationLock`. Update the
`Status:` line in `doc.go`.

1.2: Implements specs/logging (Request and response redaction). Add
`github.com/kubernetes-csi/csi-lib-utils` v0.25.0. Make `google.golang.org/protobuf` a direct
requirement. Tests use real `csi` request types and assert that secret values are absent.

1.3: Implements specs/driver-factory. Every recognised name returns the
not-implemented error. Keep the name → class table in one unexported function (no package
vars). Cite `src/driver/factory.js factory`. Update the `Status:` line in `doc.go`.

1.4: Implements specs/identity-service. Read the capabilities with `cfg.Get`. Validate enum
names against `csi.PluginCapability_Service_Type_value` and
`csi.PluginCapability_VolumeExpansion_Type_value`. Add `doc.go` if missing, citing
`src/driver/index.js`. Tests load small YAML configs from `t.TempDir()` with `config.Load`.

1.5: Implements specs/grpc-server (CSI service adapters). Each adapter method checks for a
nil service and returns `status.Error(codes.Unimplemented, "method <M> not implemented")`.
Tests call the adapters directly and use in-test fake servers (no mocking framework).

1.6: Implements specs/grpc-server (except adapters) and specs/request-pipeline. Add
`go.uber.org/goleak` v1.3.0 (`goleak.VerifyTestMain`). Socket tests use
`os.MkdirTemp("", "tarn-")` because of macOS's 104-byte socket path limit. Skip the mode
assertion if `Stat` shows the filesystem ignored it. Interceptor tests use an in-test driver
and capture logs with `logging.New(..., &buf)`. Clients use
`grpc.NewClient` with insecure credentials. Put signals in `signals_windows.go` / `signals_other.go`
(`//go:build !windows`). Cite `bin/democratic-csi requestHandlerProxy`, `getServer` and the signal
handlers.

1.7: Implements specs/sanity-harness. Add `github.com/kubernetes-csi/csi-test/v5` v5.6.0.
Import it as `csisanity`. Set the focus with `flag.Set("ginkgo.focus", …)` before
`csisanity.Test` (design: preferred, no direct ginkgo import). If the focus does not take
effect, use the approved fallback instead:

- `csisanity.GinkgoTest` + `ginkgo.RunSpecs` with `SuiteConfig.FocusStrings`, importing
  `github.com/onsi/ginkgo/v2` directly, only in `test/sanity`;
- write `docs/decisions/0018-ginkgo-test-dependency.md` (test-only, why: csi-test has no skip
  option) and add its row to `docs/decisions/README.md`;
- add allow-list rows for ginkgo (and gomega if imported) at the versions csi-test v5.6.0
  requires to `docs/toolchain.md`.

Without the fallback, leave the docs untouched. Put `doc.go` and `harness.go` (non-test, exported
`Run`, `Options`) in `test/sanity`, with the Identity-only test in `identity_test.go`.

1.8: Implements specs/startup. `main` calls `signal.Notify(ch, server.ShutdownSignals()...)`.
`run` calls `runWith(..., driver.New, ch)`. Rewrite `TestRunStartupSequence` /
`TestRunExitCodes`: the "server not implemented" expectations go, and the real `driver.New`
cases now expect `driver nfs-client is not implemented in this build`. Start-up message tests use
an injected Identity-only driver and send `syscall.SIGTERM` once the socket exists. Update the
package comment.

1.9: Add one change file `.changes/unreleased/Added-<YYYYMMDD>-<HHMMSS>.yaml` with
`kind: Added`, a `time:` and one sentence such as "Tarn now serves the CSI Identity service over
gRPC on the configured TCP address and unix socket, with democratic-csi's request logging,
operation locks and shutdown behaviour." Set row 02 in `docs/roadmap.md` to `done`.
`docs/driver-matrix.md` has no status column for building blocks, so leave it unchanged. Never
edit `CHANGELOG.md`.
