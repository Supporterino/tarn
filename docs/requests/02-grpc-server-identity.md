# Refined request

<!-- Tarn (Go port of democratic-csi), request 02: gRPC server, interceptors, driver factory and Identity. Run: loomwright run --request docs/requests/02-grpc-server-identity.md -->

## Original

Port the serving half of `bin/democratic-csi` and `src/driver/factory.js`: a gRPC server on TCP
and/or a unix socket with upstream's socket handling and graceful shutdown, the interceptor chain
(panic recovery, redacted request/response logging, operation locks, error mapping), the CSI
service adapters, and `driver.New` recognising all 34 driver names. Ship the Identity service and
an in-process csi-sanity harness that later requests reuse.

## Clarifications

- **scope**:
  - `internal/server`: listeners for `--server-address:--server-port` and `--server-socket` (with or without `unix://`), removal of a stale socket file before bind, `chmod` to `--server-socket-permissions-mode`, both listeners at once, graceful stop on SIGINT/SIGTERM/SIGUSR1/SIGUSR2 with socket removal and upstream's shutdown log lines.
  - Interceptor chain in the order given in `ARCHITECTURE.md` (Request path): recover, log, oplock, volume-context-cache hook (no-op until request 03 supplies the cache), handler, error mapping (`status` errors pass, others → `codes.Internal` with the error text).
  - Request logging with upstream wording (`new request - driver: %s method: %s call: %j`, `new response - …`, `handler error - …`), redacting every request field whose name contains `secret` as `redacted`, plus `protosanitizer`.
  - `internal/oplock`: `KeysFor(method, req)` exactly as `lockKeysFromRequest`; a `Locker` interface (ADR 0016) with `TryLock(ctx, keys...) (release, error)` (all keys or none, acquired in sorted order) and `Lock(ctx, key) (release, error)` (waits until free or `ctx` ends); the `memory` implementation (in-process, upstream behaviour); conflict on `TryLock` → `codes.Aborted` `operation locked due to in progress operation(s): [...]` (JSON array of keys, as upstream). The `kubernetes` backend arrives in request 27; leave a `Backend` selection point for it.
  - `internal/csiservice`: adapters implementing `csi.IdentityServer`, `csi.ControllerServer`, `csi.NodeServer` (embedding the `Unimplemented*` types) that delegate to a `driver.Driver`; Controller registered only with `--csi-mode` controller, Node only with node.
  - `internal/driver`: the `Driver` interface from `ARCHITECTURE.md`, `Deps` (logger, cli options, cache placeholder), and `New` switching over all 34 names: unknown → `invalid csi driver: <name>`; known but unported → `driver <name> is not implemented in this build`.
  - A minimal Identity implementation good enough for the harness: `GetPluginInfo` (`--csi-name`, Tarn build version as `vendor_version`, manifest entries `product: tarn` and `compatible_with: democratic-csi 1.9.5`), `GetPluginCapabilities` and `Probe` from config with defaults `CONTROLLER_SERVICE` + `ONLINE` expansion (request 03 generalises this).
  - `test/sanity`: helper that starts the server on a temp unix socket and runs `sanity.Test` with a given config; used now with a tiny in-test driver that only serves Identity, with the Controller/Node sanity specs skipped.
  - `cmd/tarn` now serves until a signal arrives.
- **out-of-scope**:
  - Real Controller and Node logic (later requests).
  - The volume context cache itself (request 03).
  - Upstream's `LOG_MEMORY_USAGE`, `MANUAL_GC`, `LOG_GRPC_SESSIONS` diagnostics.
  - RPCs new in CSI v1.12–1.14: they stay `UNIMPLEMENTED`.
- **verification**:
  - Server tests over a temp unix socket and `127.0.0.1:0`: both listeners, stale socket replaced, permissions applied (skip the mode check on filesystems that ignore it), graceful stop removes the socket.
  - Interceptor tests: panic → `Internal`; plain error → `Internal` with its text; status error passes; secrets absent from captured logs (`node_stage_secrets`, `secrets`, a custom field containing `secret`).
  - oplock tests: one table row per method in `lockKeysFromRequest`; a second concurrent call on the same key gets `Aborted` with upstream's message; the key is released after errors too; `TryLock` on two keys where the second is held acquires neither; `Lock` waits and honours `ctx` cancellation.
  - Factory test: all 34 names recognised, an unknown name rejected with the exact message.
  - csi-sanity Identity specs pass through `test/sanity`.
  - `goleak` clean for `internal/server`; `task check` passes.
- **constraints**:
  - Modules allowed: `github.com/container-storage-interface/spec`, `google.golang.org/grpc`, `google.golang.org/protobuf`, `github.com/kubernetes-csi/csi-lib-utils`, `github.com/kubernetes-csi/csi-test/v5` (tests), `golang.org/x/sync`, `go.uber.org/goleak` (tests).
  - Insecure credentials only, as upstream (the socket is the security boundary).
  - Handler `ctx` carries the gRPC deadline; do not detach it.
- **extra**:
  - Upstream: `reference/democratic-csi/bin/democratic-csi` (`requestHandlerProxy`, `getServer`, the signal handlers, the bind logic at the end), `src/utils/general.js` `lockKeysFromRequest`, `src/driver/factory.js`.
  - Upstream also creates `/etc/nvme/hostid` and `hostnqn` at start-up; that moves to request 09.
  - Depends on: 01.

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
