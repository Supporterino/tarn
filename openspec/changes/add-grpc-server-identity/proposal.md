# Proposal: add-grpc-server-identity

## Why

Tarn parses its flags and loads the driver config, then exits with "server not implemented".
To work as a drop-in replacement for democratic-csi it must serve CSI over gRPC the way
`bin/democratic-csi` does. That means the same listeners and socket handling, the same request
log lines, the same operation-lock behaviour and messages, the same shutdown sequence and exit
codes, and a driver factory that accepts exactly upstream's 34 driver names. Later requests
(03 onward) also need a server, a `Driver` interface and an in-process csi-sanity harness to
build on.

## What Changes

- `internal/oplock`: `KeysFor(method, req)` (port of `src/utils/general.js`
  `lockKeysFromRequest`), the `Locker` interface (`TryLock` all-or-nothing in sorted order,
  `Lock` waits until the key is free or `ctx` ends), the `memory` backend, a `Backend`
  selection point for request 27, and upstream's `ABORTED` message.
- `internal/logging`: `Redact`. It strips `csi_secret` fields with `protosanitizer` and
  replaces every top-level field whose name contains `secret` with `redacted` (upstream
  `requestHandlerProxy`).
- `internal/driver`: the `Driver` interface from `ARCHITECTURE.md`, `Deps`, and `New`
  recognising all 34 names. An unknown name fails with `invalid csi driver: <name>`. A known
  name fails with `driver <name> is not implemented in this build`, because no driver lands in
  this request. Also `Names()` and `UpstreamClass()`.
- `internal/driver/base`: a minimal Identity service. `GetPluginInfo` returns `--csi-name`,
  the Tarn version and the manifest. `GetPluginCapabilities` reads the capabilities from
  config and defaults to `CONTROLLER_SERVICE` + `ONLINE`. `Probe` reports ready.
- `internal/csiservice`: adapters for `csi.IdentityServer`, `csi.ControllerServer` and
  `csi.NodeServer` that forward exactly upstream's RPC set to a `driver.Driver`. Every other RPC
  stays `UNIMPLEMENTED`. Controller is registered only in `controller` mode, Node only in
  `node` mode.
- `internal/server`:
  - TCP and/or unix socket listeners. A stale socket is removed before bind, then the socket
    is `chmod`-ed to the configured mode.
  - The interceptor chain: recover → log → oplock → volume-context hook (no-op) → handler →
    error mapping.
  - Graceful stop on SIGINT/SIGTERM/SIGUSR1/SIGUSR2 with upstream's log lines and exit codes.
- `test/sanity`: a harness that serves a given `driver.Driver` on a temp unix socket and runs
  csi-sanity. In this request it runs only the Identity specs against an Identity-only test
  driver.
- `cmd/tarn`: logs `initializing csi driver: <name>`, calls `driver.New` and the start-up
  line, then serves until a signal arrives. The signal sets the exit code. **Behaviour
  change:** a valid config no longer ends with "server not implemented". Today it ends with
  `driver <name> is not implemented in this build` (exit 1), because no driver is ported yet.

## Capabilities

### New Capabilities

- `grpc-server`: listeners, socket handling, CSI service adapters and registration by mode,
  graceful shutdown.
- `request-pipeline`: the interceptor chain, request/response logging, error mapping.
- `operation-lock`: lock keys, `Locker`, the memory backend, the `ABORTED` message.
- `driver-factory`: the `Driver` interface, `Deps`, `New` over the 34 names.
- `identity-service`: the minimal Identity implementation.
- `sanity-harness`: the reusable in-process csi-sanity helper.

### Modified Capabilities

- `startup`: driver initialisation, serving until a signal, signal exit codes. "Server not
  implemented yet" is removed.
- `logging`: request redaction.

## Impact

- Repo `tarn` (`.`) only.
- New modules, all on the `docs/toolchain.md` allow-list:
  - `github.com/container-storage-interface/spec` v1.14.0
  - `google.golang.org/grpc` v1.85.1
  - `google.golang.org/protobuf` v1.36.12
  - `github.com/kubernetes-csi/csi-lib-utils` v0.25.0
  - tests only: `github.com/kubernetes-csi/csi-test/v5` v5.6.0 and `go.uber.org/goleak`
    v1.3.0
  - `golang.org/x/sync` is allowed but not needed.
  - Fallback only: if csi-sanity cannot be focused through ginkgo's flags, `test/sanity`
    imports `github.com/onsi/ginkgo/v2` directly (test-only, approved). That adds ADR 0018 and
    a `docs/toolchain.md` allow-list row.
- User-visible: CSI over gRPC on the configured listeners, upstream's request log wording,
  upstream's shutdown lines and exit codes (2/15/30/31). Nothing in `docs/compatibility.md`
  changes. The startup behaviour change above is visible, but it is expected while no driver is
  ported.
- No contracts configured; no stored data touched.
