## Why

Upstream democratic-csi keeps its operation lock in process memory (`bin/democratic-csi`
`operationLock`, with a TODO saying it only works with one controller replica). With
`controller.replicaCount` > 1 the sidecars elect separate leaders, so two controller pods can
work on the same volume at once. ADR 0016 decides that Tarn holds lock keys as
`coordination.k8s.io/v1` Leases so several controller replicas are safe, while a single replica
on the `memory` backend behaves exactly like upstream.

## What Changes

- New package `internal/oplock/kube`: an `oplock.Locker` on Leases in the controller's own
  namespace (deterministic Lease names, create-or-take-over-if-expired, clock-skew-safe expiry,
  one renewal goroutine per held Lease, release by delete with UID + resourceVersion
  preconditions, `Close` for shutdown). It also resolves the namespace and holder identity and
  runs the `SelfSubjectAccessReview` RBAC check.
- New package `internal/oplock/locking`: reads the Tarn-only `tarn.controller.locking` config
  (`backend` `auto` | `memory` | `kubernetes`, `leaseDurationSeconds`, `renewIntervalSeconds`,
  `maxClockSkewSeconds`) and picks the backend at start-up in controller mode. Node-only mode
  always uses `memory`; a combined controller+node process uses the selected backend for all
  its RPCs, node RPCs included.
- `internal/cli`: new env-only `TARN_LOCK_BACKEND` overrides the config backend.
- `internal/oplock`: `ParseBackend`, exported `BackendAuto`/`BackendKubernetes`; `oplock.New`
  still builds only `memory`.
- `internal/kube`: exported `(*Client).Clientset()` so the lock backend shares the lazy client.
- `cmd/tarn`: start-up uses the selection instead of a hard-coded `memory` locker, appends
  `lock-backend: <backend>` to the start-up line, and closes the locker on shutdown.
- `auto` falling back to `memory` in controller mode logs one warning that more than one
  controller replica is unsafe; `kubernetes` without RBAC exits 1 naming the missing rule.
- `k8s-csi-cleaner` and `liveness-probe` never take locks (unchanged).

## Capabilities

### New Capabilities

- `lease-lock`: the Lease-backed `Locker` (naming, acquire, takeover, expiry, renewal, release,
  shutdown, namespace, holder identity, access review).
- `lock-backend-selection`: the `tarn.controller.locking` settings, `TARN_LOCK_BACKEND`
  precedence and start-up backend choice.

### Modified Capabilities

- `operation-lock`: backend names and `oplock.New` errors (`kubernetes` is no longer
  "not implemented"; it is built by `internal/oplock/kube`).
- `startup`: start-up sequence uses the backend selection; the start-up line gains
  `lock-backend`; the locker is closed on shutdown.
- `command-line`: `TARN_LOCK_BACKEND`.
- `kube-client`: exported clientset accessor.

## Impact

- Repo: `tarn` (`.`) only. Packages `internal/oplock`, `internal/oplock/kube` (new),
  `internal/oplock/locking` (new), `internal/kube`, `internal/cli`, `cmd/tarn`; docs
  (`ARCHITECTURE.md`, `docs/roadmap.md`, `docs/driver-matrix.md`) and one change file.
- Kubernetes API: creates, reads, updates and deletes `coordination.k8s.io/v1` Leases named
  `tarn-lock-<20 hex>` in the controller namespace; creates `SelfSubjectAccessReviews`. The
  upstream Helm chart's controller ClusterRole already grants this.
- Compatibility: no contract in `docs/compatibility.md` changes. `tarn.controller.locking` is
  already listed as the Tarn-only config key (§2) and ADR 0016 already lists the Lease backend
  under intentional differences. The start-up line gains a trailing `, lock-backend: <b>`
  (upstream prefix unchanged) and, with `auto` outside a cluster, one extra warning record.
- Modules: none added; `k8s.io/client-go`, `k8s.io/api`, `k8s.io/apimachinery` v0.37.4 are
  already required.
