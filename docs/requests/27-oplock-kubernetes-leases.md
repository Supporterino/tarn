# Refined request

<!-- Tarn (Go port of democratic-csi), request 27: Kubernetes Lease lock backend for multiple controller replicas. Run: loomwright run --request docs/requests/27-oplock-kubernetes-leases.md -->

## Original

Make the controller safe to run with more than one replica (ADR 0016): implement the
`kubernetes` backend of `oplock.Locker` on `coordination.k8s.io/v1` Leases, select the backend
with the new `tarn.controller.locking` config (default `auto`), and verify at start-up that the
service account may use Leases. Nothing changes for a single replica on the `memory` backend.

## Clarifications

- **scope**:
  - `internal/oplock/kube`: `Locker` on Leases in the controller's own namespace (`TARN_LOCK_NAMESPACE`, else `POD_NAMESPACE`, else the service-account namespace file). Lease name `tarn-lock-<first 20 hex of sha256(csi-name + NUL + key)>`, labels `app.kubernetes.io/managed-by: tarn` and `app.kubernetes.io/component: lock`, annotations `tarn/lock-key` and `tarn/csi-name`, `holderIdentity` `<pod name>_<process uuid v7>`.
  - `TryLock`: create each Lease; on `AlreadyExists` read it and take it over only if expired, using an `Update` with the read `resourceVersion` (a conflict means held); otherwise release the keys already taken and return the held keys, so the caller answers `ABORTED` with upstream's message. `Lock`: the same, polling with jittered backoff until free or `ctx` ends.
  - Expiry without trusting clocks: a Lease counts as expired when its `renewTime` has not changed for `leaseDurationSeconds` as observed locally (client-go leader-election style), or when `renewTime` is older than `leaseDurationSeconds` + `maxClockSkewSeconds` on first sight (a crashed holder).
  - Renewal: one goroutine per held Lease renews every `renewIntervalSeconds`; a failed renewal is retried and, if the Lease was lost, logged at error level with the key (the operation is not interrupted). Release deletes the Lease with `UID` + `resourceVersion` preconditions; NotFound or Conflict on release is ignored.
  - Config (new, Tarn-only, under the top-level `tarn` key that upstream ignores): `tarn.controller.locking.backend` = `auto` (default) | `memory` | `kubernetes`, `leaseDurationSeconds` (default 60), `renewIntervalSeconds` (default 15), `maxClockSkewSeconds` (default 10); env `TARN_LOCK_BACKEND` overrides the backend.
  - Backend selection at start-up, controller mode only (node mode always uses `memory`): `kubernetes` → a `SelfSubjectAccessReview` for get/create/update/delete on `leases` in the namespace must pass, else exit 1 naming the missing RBAC rule; `auto` → `kubernetes` when running in-cluster and the review passes, otherwise `memory` with one warning line explaining that multiple replicas are unsafe; `memory` → upstream behaviour. Log the chosen backend in the start-up line.
  - `k8s-csi-cleaner` and `liveness-probe` never take locks.
- **out-of-scope**:
  - Leader election for the driver itself (the sidecars already elect leaders).
  - Garbage-collecting Leases left by a different `--csi-name`.
  - Metrics.
- **verification**:
  - Unit tests against `k8s.io/client-go/kubernetes/fake` with reactors injecting `AlreadyExists`, `Conflict` and API errors, and `testing/synctest` for time: acquire, contention → `ABORTED`, takeover of an expired Lease, no takeover of a live one under clock skew, renewal keeps a long operation's Lease, lost Lease is logged, release with stale `resourceVersion` is harmless, multi-key `TryLock` is all-or-nothing.
  - Two `oplock` instances sharing one fake clientset behave like two replicas: a key held by one is `ABORTED` on the other.
  - Selection tests: `auto` in-cluster with and without RBAC, `kubernetes` without RBAC exits with the rule in the message, node mode stays `memory`.
  - `goleak` clean (renewal goroutines stop on release and on shutdown); `task check` passes.
- **constraints**:
  - Works with the upstream democratic-csi Helm chart as is: its controller ClusterRole already grants `coordination.k8s.io` `leases` get/watch/list/delete/update/create, and it already passes `--leader-election` to the sidecars.
  - With `memory` (or `auto` outside a cluster) behaviour is byte-for-byte upstream's; the compatibility contract is unchanged.
  - Modules: only `k8s.io/client-go`, `k8s.io/api`, `k8s.io/apimachinery` (already approved).
- **extra**:
  - Upstream: `reference/democratic-csi/bin/democratic-csi` (`operationLock` and the TODO about replicas > 1 above it), `src/utils/general.js` `lockKeysFromRequest`, `src/driver/controller-zfs-generic/index.js` (the four `async-mutex` mutexes).
  - Design: `docs/decisions/0016-multi-replica-controllers.md`.
  - Depends on: 02 (`Locker` interface), 03 (`internal/kube`). Run it right after 03 so every driver is built against it; it does not block other requests.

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
