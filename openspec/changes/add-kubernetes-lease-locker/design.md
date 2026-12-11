# Design: add-kubernetes-lease-locker

## Context

Upstream (`reference/democratic-csi/bin/democratic-csi`, `operationLock` and the TODO above it)
keeps lock keys in a process-local `Set`; the zfs-generic driver adds four `async-mutex`
mutexes (`src/driver/controller-zfs-generic/index.js`). Both are only safe with one controller
replica. ADR 0016 moves all cross-request coordination behind `oplock.Locker` and adds a
Lease-backed `kubernetes` backend. The keys (`src/utils/general.js` `lockKeysFromRequest`),
`oplock.ErrLocked`, `AbortedError` and the memory backend are unchanged.

Today `cmd/tarn` hard-codes `oplock.New(BackendMemory)`; `oplock.New("kubernetes")` returns
"not implemented"; `internal/kube.Client` hides its clientset; nothing reads the pod namespace.

## Package layout

| Package | Owns |
| --- | --- |
| `internal/oplock` | `Locker`, keys, memory backend, `Backend` names, `ParseBackend` |
| `internal/oplock/kube` (new, package `kube`) | Lease `Locker`, `LeaseName`, `ResolveNamespace`, `HolderIdentity`, `CheckAccess`, `ErrAccessDenied` |
| `internal/oplock/locking` (new) | `LoadSettings` (`tarn.controller.locking`), `Select` |
| `internal/kube` | adds exported `Clientset()` |
| `internal/cli` | `Options.LockBackend` from `TARN_LOCK_BACKEND` |
| `cmd/tarn` | calls `locking.Select`, logs `lock-backend`, defers `Close` |

`internal/oplock/kube` imports `internal/oplock` (for `ErrLocked`), so `oplock.New` cannot build
the Lease backend without an import cycle. Decision: `oplock.New` stays memory-only and returns a
pointer to `internal/oplock/kube` for `kubernetes`; `locking.Select` is the one place that builds
either backend. `locking` imports the lease package as `lockkube` to avoid the clash with
`internal/kube`. Rejected: one package for locker + selection (mixes config/start-up with the
lock algorithm and serialises the tasks); a `Close` on the `Locker` interface (the memory backend
and every caller would grow a method only the Lease backend needs).

## Lease locker

- **Name**: `tarn-lock-` + first 20 hex of `sha256(csiName + "\x00" + key)` (80 bits; key
  characters are not DNS-safe, so they go into the `tarn/lock-key` annotation instead).
- **Local map**: keys held by this `*Locker` are tracked in memory; a re-entrant `TryLock` is
  `ErrLocked` without an API call (memory-backend semantics).
- **Acquire** (per key, keys deduplicated and sorted): `Create` → held. `AlreadyExists` →
  `Get` → expired? → `Update` with the read `resourceVersion` (holder, times, duration, labels,
  annotations, `leaseTransitions+1`). `Conflict` → held. `NotFound` → retry create (≤ 3 attempts).
  Any other API error → roll back and return it wrapped with key and Lease name; the request
  interceptor maps it to `codes.Internal` (the external-provisioner retries).
- **TryLock error**: `fmt.Errorf("%w: key %q is held", oplock.ErrLocked, key)`; it stops at the
  first held key. The interceptor still builds upstream's `ABORTED` message from all request
  keys (`AbortedError(keys)`), so "return the held keys" from the request is satisfied by the
  error text without changing the message contract.
- **Expiry** (client-go `leaderelection` style): an observation map keyed by Lease name stores
  `{holder, renewTime, observedAt (monotonic)}`. Unchanged values for the Lease's
  `leaseDurationSeconds` since `observedAt` → expired. First sight: expired only if `renewTime`
  (else `acquireTime`) is older than duration + `maxClockSkew` by wall clock. Entries are dropped
  when this locker takes the Lease, on `NotFound`, and when older than 2 × lease duration.
- **Lock**: loop over the single-key acquire with a jittered (±20 %) exponential backoff from
  250 ms, capped at 5 s; returns `fmt.Errorf("lock %q: %w", key, ctx.Err())` like memory.
- **Renewal**: one goroutine per held Lease, ticking every `renewInterval`, `Update` with the
  last known object and `renewTime = now`. `Conflict` → re-read; same UID and holder → adopt
  the new `resourceVersion` and retry; otherwise lost. Transient error → retry after 1–2 s. Lost
  (NotFound, other holder, or no success for `leaseDuration`) → one `error` record
  `operation lock lease lost` (`key`, `lease`, `reason`), stop renewing, keep the key held until
  release (ADR 0016: the operation is not interrupted).
- **Release**: stop and join the goroutine, then `Delete` with `Preconditions{UID,
  ResourceVersion}` on `context.WithTimeout(context.WithoutCancel(acquireCtx), 10s)`.
  `NotFound`/`Conflict` ignored (a taken-over Lease has a new resourceVersion; a re-created one a
  new UID, so we never delete someone else's lock). Other errors → `warn`; the Lease expires.
- **Close**: releases everything, joins goroutines, then rejects new calls. `cmd/tarn` defers it
  after `server.Run` (whose `GracefulStop` already lets in-flight handlers release).
- **Time**: `time.Now`, `time.Ticker`, `time.Sleep` directly; tests run inside
  `testing/synctest` bubbles, so no clock interface is needed. Jitter uses `math/rand/v2`
  top-level functions (no package state of ours).
- **Holder**: `<HOSTNAME or os.Hostname()>_<uuid v7>` from the standard-library `uuid` package
  (`docs/toolchain.md`); generated once in `Select` per process.

## Selection

`Select(ctx, Params{Controller, Config, EnvBackend, CSIName, LookupEnv, ReadFile, Hostname, Kube, Logger})`:

1. `!Controller` (node-only) → memory, nothing read, nothing logged. A process running both
   controller and node mode (the default `--csi-mode controller node`) goes through the steps
   below, and the one selected locker serves every RPC, so with `kubernetes` its node RPCs
   (`NodeStage`, `NodePublish`, `NodeUnpublish`, …) also lock through Leases.
2. `LoadSettings(cfg, EnvBackend)`; error → returned (exit 1).
3. `memory` → memory.
4. `kubernetes`/`auto` → in-cluster check (`KUBERNETES_SERVICE_HOST` and `_PORT` from
   `LookupEnv`, matching the existing volume-context rule in `docs/compatibility.md` §1) →
   `Kube.Clientset()` → `ResolveNamespace` → `HolderIdentity` → `CheckAccess` (10 s timeout)
   → `lockkube.New`. For `kubernetes` the first failure is the error; for `auto` it becomes the
   reason in the single warning and memory is used.

The env check comes before the clientset so tests on a developer machine never depend on the
real process environment (`rest.InClusterConfig` reads `os.Getenv`).

## Config and env

`tarn.controller.locking.{backend,leaseDurationSeconds,renewIntervalSeconds,maxClockSkewSeconds}`
via `cfg.GetString`/`cfg.GetInt` (accepts the numbers produced by upstream's JSON coercion).
`TARN_LOCK_BACKEND` is env-only, validated by `cli` the same way as `TARN_LOG_FORMAT`, and wins over the config. Settings are read only in controller mode, so a
node DaemonSet sharing the config never fails on them.

## Contract changes

None to `docs/compatibility.md`: the `tarn` key and the Lease backend are already recorded
(§2, Intentional differences, ADR 0016). Visible additions: the trailing
`, lock-backend: <b>` on the start-up line (attribute `lock_backend`) and, for `auto` falling
back in controller mode, one `warn` record. Memory-backend behaviour and lock/`ABORTED` texts
are byte-for-byte unchanged.

## Assumptions (narrowest reading)

- "Pod name" is `HOSTNAME` (Kubernetes sets it to the pod name; the upstream chart sets no
  `POD_NAME`), falling back to `os.Hostname()`.
- ADR 0016's "node mode always uses `memory`" is read as node-only mode: `Select` decides on
  `CSIModes` containing `controller`, so combined controller+node processes use the selected
  backend for node RPCs too (one locker per process; the server takes a single `Locker`).
- Expiry on first sight trusts wall clocks only up to `maxClockSkew`: a live holder whose clock
  lags further can be taken over by a locker that has never seen its Lease. Once a locker has
  observed a Lease, changes in `renewTime` keep it held whatever the lag.
- The warning is emitted whenever `auto` falls back in controller mode, including outside a
  cluster (the request says "one warning"); explicit `memory` silences it.
- On API errors during `TryLock` the RPC fails with `codes.Internal` rather than `ABORTED`;
  failing closed is safer than serving without a lock.
- `internal/server` is unchanged; `Lock()` gains callers in later requests (zfs-generic).

## Risks

- `k8s.io/client-go/kubernetes/fake` does not enforce `resourceVersion` on update or delete
  preconditions; tests inject `Conflict` with reactors and assert the preconditions on the
  recorded actions.
- A replica that cannot renew for longer than the lease duration may lose its lock while the
  operation continues (ADR 0016 trade-off); logged at `error`.
- Each locked RPC adds 2–3 API calls per key. In combined controller+node mode with the
  `kubernetes` backend this includes node RPCs, which then also fail while the API server is
  unreachable.
- The standard-library `uuid` package (Go 1.27) is assumed per `docs/toolchain.md`; if its API
  differs, the implementer adapts `HolderIdentity` without adding a module.
