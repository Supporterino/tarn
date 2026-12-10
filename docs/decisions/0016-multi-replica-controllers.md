# 0016. Multiple controller replicas

Status: proposed (2026-12-10) — set to accepted once reviewed

## Context

Upstream democratic-csi keeps three kinds of controller state in process memory, and its own
source says this only works reliably with one controller replica:

1. the operation lock (`operationLock` in `bin/democratic-csi`), which returns `ABORTED` when a
   second call touches a volume or snapshot that is already being worked on;
2. the zfs-generic tool mutexes (`targetCliMutex`, `nvmetCliMutex`, `spdkCliMutex`, `pcsMutex`)
   that stop two `targetcli`/`nvmetcli`/`spdkcli`/`pcs` runs from rewriting a server's config at
   once (#504);
3. the `ListVolumes`/`ListSnapshots` result cache that pagination tokens point into.

With `controller.replicaCount` > 1 the upstream Helm chart runs every sidecar with
`--leader-election`, but each sidecar elects its own leader. The provisioner leader and the
snapshotter leader can sit in different pods and call different driver processes, so a delete
and a snapshot of one volume can run concurrently, two pods can run `targetcli` against the same
server, and a page token issued by one pod is unknown to the other.

Tarn must support several controller replicas.

## Decision

**One locking abstraction.** `internal/oplock.Locker` has `TryLock(ctx, keys...)` (all or
nothing, fail fast → the interceptor answers `ABORTED` with upstream's message) and
`Lock(ctx, key)` (wait until free or `ctx` ends). The request interceptor uses `TryLock` with the
upstream keys; the zfs-generic drivers use `Lock` with keys `zfs-generic:<host>:<tool>` instead of
in-process mutexes. No other package holds a mutex for cross-request coordination.

**Two backends.** `memory` is upstream's in-process behaviour. `kubernetes` stores each held key
as a `coordination.k8s.io/v1` Lease in the controller's namespace: create to acquire, take over
only expired Leases with an optimistic `Update`, renew while the operation runs, delete with
preconditions to release. Expiry is judged by locally observed renewals, as in client-go leader
election, so clock skew between nodes does not break mutual exclusion. A crashed replica's keys
free themselves after the lease duration (default 60 s).

**Selection.** New, Tarn-only config under the top-level `tarn` key (upstream ignores it):

```yaml
tarn:
  controller:
    locking:
      backend: auto            # auto | memory | kubernetes
      leaseDurationSeconds: 60
      renewIntervalSeconds: 15
      maxClockSkewSeconds: 10
```

`TARN_LOCK_BACKEND` overrides `backend`. `auto` (the default) picks `kubernetes` when the
controller runs in a cluster and a `SelfSubjectAccessReview` shows it may use Leases, otherwise
`memory` with one warning. `kubernetes` fails start-up if the RBAC is missing. Node mode always
uses `memory`: there is exactly one node plugin per node.

**Stateless pagination.** `ListVolumes`/`ListSnapshots` sort by id and return an opaque,
versioned cursor encoding the last id, so any replica can continue a listing. A malformed token
is still `ABORTED invalid starting_token: …`.

## Consequences

- With the upstream chart, raising `controller.replicaCount` is enough: its ClusterRole already
  grants Lease access and its sidecars already elect leaders.
- One replica outside a cluster, or without Lease RBAC, behaves exactly like upstream.
- Each mutating controller call costs 2–3 extra API requests per lock key; negligible next to
  the storage operations.
- Pagination tokens change format. They are opaque by the CSI spec and upstream's were
  process-local, so nothing that persists them breaks; listed under intentional differences.
- A replica that loses its Lease mid-operation (API outage longer than the lease) logs an error
  and finishes the operation; another replica may then start a conflicting one. The lease
  duration is the knob for that trade-off.
- Implemented by request 27; requests 02, 10, 11–13, 17 and 26 build on it.
