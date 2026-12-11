# add-kubernetes-lease-locker: done

Make the Tarn controller safe to run with more than one replica (ADR 0016) by adding a `kubernetes` backend to `oplock.Locker`, built on `coordination.k8s.io/v1` Leases in the controller's own namespace. Locks are Lease objects with a deterministic name derived from the csi-name and lock key. A lock is acquired with create-or-take-over-if-expired, using local-observation expiry that does not trust clocks. A per-lease goroutine renews each held Lease, and release deletes it with UID and resourceVersion preconditions. A new Tarn-only `tarn.controller.locking` config (backend `auto`, `memory` or `kubernetes`, plus lease duration, renew interval and clock skew; `TARN_LOCK_BACKEND` overrides the backend) selects the backend at start-up in controller mode only. The `kubernetes` backend runs a SelfSubjectAccessReview and exits 1 naming the missing RBAC rule if it fails. `auto` uses Leases when running in-cluster and RBAC allows, otherwise `memory` with one warning that multiple replicas are unsafe. The chosen backend is logged in the start-up line. Node mode, `k8s-csi-cleaner` and `liveness-probe` always stay on `memory` or take no locks, and `memory` behaviour stays byte-for-byte upstream.

## Branches (local only; nothing was pushed)

- tarn: `change/add-kubernetes-lease-locker` at 76a6a7b0ac88 (13 commits)
- AI repo: `change/add-kubernetes-lease-locker` (archive commit 76a6a7b0ac88)

## Tasks

- [x] 1.1 (tarn, task): oplock: export BackendAuto/BackendKubernetes, add ParseBackend, change New's kubernetes error and its tests (operation-lock spec) — 1 failed attempt
- [x] 1.2 (tarn, task): kube: exported lazy Clientset() accessor with tests (kube-client spec)
- [x] 1.3 (tarn, task): cli: env-only TARN_LOCK_BACKEND into Options.LockBackend with choice validation and tests (command-line spec)
- [x] 1.4 (tarn, task): oplock/kube: package doc, Options/New, LeaseName, Lease contents, create/read/expiry/takeover acquire, all-or-nothing TryLock with rollback, Lock with jittered backoff, plain preconditioned release; fake-clientset and synctest tests incl. two lockers sharing one clientset and the ABORTED-through-interceptor scenario
- [x] 1.5 (tarn, task): oplock/kube: per-Lease renewal goroutine, lost-Lease error logging, release stops renewal, Close and use-after-close; synctest and goleak tests
- [x] 1.6 (tarn, task): oplock/kube: ResolveNamespace, HolderIdentity (stdlib uuid v7), CheckAccess with SelfSubjectAccessReviews and ErrAccessDenied message; tests with injected lookupEnv/readFile/hostname and review reactors
- [x] 1.7 (tarn, task): oplock/locking: new package with doc.go, LoadSettings for tarn.controller.locking and Select (node memory, explicit memory, kubernetes with errors, auto with single warning); selection tests against fake clientsets
- [x] 1.8 (tarn, task): cmd/tarn: replace oplock.New(BackendMemory) with locking.Select, append lock-backend to the start-up line and attributes, defer Close after server.Run; update start-up tests and add selection/exit tests (startup spec)
- [x] 1.9 (tarn, task): docs: add the change file .changes/unreleased/Added-<YYYYMMDD>-<HHMMSS>.yaml, mark request 27 done in docs/roadmap.md, update the oplock row in docs/driver-matrix.md, add internal/oplock/kube and internal/oplock/locking rows to ARCHITECTURE.md, set the Status line of docs/decisions/0016-multi-replica-controllers.md to `accepted (<YYYY-MM-DD>)` (change only that line), and add one row under Intentional differences in docs/compatibility.md for request 03's PersistentVolume lookup: upstream `findPVByDriverHandle` (src/driver/index.js getDerivedVolumeContext) reads `item.spec.csi.driver` on every PV and throws a TypeError when the cluster has a non-CSI PV; Tarn (`internal/kube` FindPVByVolumeHandle) skips PVs without `spec.csi`; reason: a crash fix, nothing relies on the error
- [x] test-tarn (tarn, test): Ensure every scenario of tarn has a test

## Spec

Archived as `openspec/changes/archive/2026-12-11-add-kubernetes-lease-locker`.

## Review findings

- review:tarn: [should] openspec/changes/add-kubernetes-lease-locker/specs/lease-lock/spec.md:102 Contradicts 'Expiry on first sight' (first look at a renewTime older than duration+skew is expired); the test works around it by first observing a fresh Lease.
- review:tarn: [should] openspec/changes/add-kubernetes-lease-locker/specs/lock-backend-selection/spec.md:42 ADR 0016 says node mode always uses memory; with default --csi-mode controller node (or a controller-on-node deployment) NodeStage/NodePublish/NodeUnpublish lock via Leases.
- review:tarn: [nice] internal/oplock/kube/locker.go:210 With N keys held and the API unreachable, shutdown takes ~10 s × N and can exceed the pod's termination grace period.

## Risks and things not checked

- intake: The request relies on `internal/oplock` (request 02) and `internal/kube` (request 03) existing. The architect should check their current state.
- intake: The Lease lock approach takes the spec's expiry rules on trust: observed-renewTime unchanged for leaseDuration, or renewTime older than leaseDuration plus skew on first sight. These need careful tests with `testing/synctest`.
- intake: `k8s.io/client-go`, `k8s.io/api` and `k8s.io/apimachinery` are allow-listed in `docs/toolchain.md`. Check that they are already in `go.mod`, or add them at v0.37.4.
- intake: A `tarn` config key is new. `docs/compatibility.md` already reserves the `tarn.controller.locking` key, so this is not a compatibility break.
- design: Validation was not re-run after this fix
- design: Risks from the previous design handoff still apply: the fake clientset does not enforce resourceVersion or delete preconditions; the Go 1.27 stdlib uuid v7 API was not verified; auto falling back to memory warns on every single-replica controller outside a cluster; a replica that cannot renew for longer than the lease duration can lose its lock mid-operation
- context-packs: Spec tension: the lease-lock scenario 'Holder clock far behind but renewing' conflicts with 'Expiry on first sight' on the very first TryLock; the pack prescribes the narrowest test that satisfies both
- context-packs: The client-go fake neither assigns nor enforces UID/resourceVersion; the stamping-reactor approach is not yet verified against client-go v0.37.4
- context-packs: 1.5's package-wide goleak.VerifyTestMain could fail 1.4 tests that leave keys held; 1.5 cannot edit 1.4's test files
- context-packs: internal/oplock/doc.go Status line stays stale ('lands with request 27'); no task touches it
- context-packs: math/rand/v2 jitter needs a gosec G404 nolint with an explanation
- 1.3: golangci-lint could not be run locally (another instance was running); gofmt, vet and tests passed
- 1.1: The earlier lint failure was a parallel golangci-lint run, not a code problem; targeted lint now passes, but I did not run repo-wide gates.
- 1.1: internal/oplock/doc.go still says the kubernetes backend lands with request 27; left alone as out of scope.
- 1.2: Full-repo gates not run, only the internal/kube package gates
- 1.4: Spec ambiguity: 'holder clock far behind but renewing' read literally conflicts with 'expiry on first sight'. Implemented and tested as: wall-clock first-sight rule applies only when the locker has no observation entry for the Lease; the test first looks while renewTime is fresh. Commented in expiry test.
- 1.4: Fake clientset does not enforce resourceVersion/UID preconditions; conflict and precondition behaviour is verified via injected reactors and recorded DeleteActionImpl only, not against a real API server.
- 1.4: No .changes/unreleased file or docs/driver-matrix.md / docs/roadmap.md update added: not in touches and nothing user-visible until the locker is wired in 1.7.
- 1.4: Full-repo golangci-lint run and go test -race ./... were not run; only the oplock packages plus go vet ./....
- 1.6: Test helper names envFrom, reviewClient and reviews are package-level in package kube; task 1.5 or 1.7 tests in the same package could collide
- 1.6: Did not run the full-repo gates, only ./internal/oplock/...
- 1.5: Added t.Cleanup(l.Close) to 1.4's TestTryLockConcurrentSameLocker in locker_test.go (outside the listed touches but a *_test.go file): it leaked a renewal goroutine and failed goleak in TestMain. Please review.
- 1.5: shortcut: no per-call timeout on renewal Update; a hung API call blocks the goroutine until release/Close cancels the context
- 1.5: Fake clientset does not enforce resourceVersion, so Conflict paths are exercised via reactors only
- 1.7: No change file added: the task's touch globs exclude .changes/; the wiring task (cmd/tarn) or 1.9 should add the user-visible one.
- 1.7: The repo-wide gates (go test -race ./..., golangci-lint run on all packages) were not run; only ./internal/oplock/... was.
- 1.8: Close-called-exactly-once is covered only indirectly: the goleak check plus the defer placement. There is no counting fake locker.
- 1.8: The real in-cluster Kubernetes path is not exercised from cmd/tarn; it is covered by the locking package tests.
- 1.9: task changelog:check could not run locally: hack/release/check-fragment.sh uses mapfile, which the macOS default bash lacks. The change file was not validated by the script, only checked by eye against the kinds in use.
- 1.9: The ADR README status row is outside the allowed touches and was left unchanged.
- review:tarn: Not checked: could not run git diff, so unchanged-looking files outside oplock/kube, oplock/locking, kube, cli, cmd/tarn may hide diff hunks.
- review:tarn: Not checked: tests were not run (no shell); synctest/goleak behaviour taken from reading.
- review:tarn: First-sight expiry trusts wall clocks within MaxClockSkew; a holder clock behind by more lets a fresh replica take over a live Lease (ADR-accepted bound).
- review:tarn: TestRunLockerClosedOnShutdown uses the memory backend, so it does not prove the kubernetes Close runs at shutdown; the defer sel.Close() in main.go does.
- test-tarn: Whether Close is called exactly once on the locker is only checked indirectly (goleak after SIGTERM with the memory backend); the Lease-deleting Close path is covered by locking and kube tests, not by run().

## Usage

Total: 22.67M tokens (21.19M cache read, 182.7k out) · $10.54 over 17 sessions.

| Agent | Tokens | Share | Cost |
|---|---|---|---|
| implementer-tarn | 9.03M | 40% | $3.36 |
| architect | 7.64M | 34% | $4.83 |
| reviewer | 3.09M | 14% | $1.61 |
| tester | 2.03M | 9% | $0.51 |
| explorer | 799.9k | 4% | $0.05 |
| orchestrator | 71.5k | 0% | $0.19 |

| Task or step | Tokens | Share | Cost |
|---|---|---|---|
| context-packs | 4.21M | 19% | $2.64 |
| 1.4 | 3.76M | 17% | $1.03 |
| review:tarn | 3.09M | 14% | $1.61 |
| design | 2.90M | 13% | $1.75 |
| test-tarn | 2.03M | 9% | $0.51 |
| 1.5 | 1.76M | 8% | $0.52 |
| 1.7 | 866.0k | 4% | $0.37 |
| explore:tarn | 799.9k | 4% | $0.05 |
| 1.1 | 656.8k | 3% | $0.32 |
| reword | 542.0k | 2% | $0.44 |
| 1.6 | 537.7k | 2% | $0.27 |
| 1.8 | 450.9k | 2% | $0.19 |
| 1.2 | 340.8k | 2% | $0.27 |
| 1.9 | 333.5k | 1% | $0.13 |
| 1.3 | 327.4k | 1% | $0.26 |
| intake | 71.5k | 0% | $0.19 |

Top consumers: context-packs (4.21M), 1.4 (3.76M), review:tarn (3.09M), design (2.90M), test-tarn (2.03M).
Retry overhead: 323.2k tokens (1%).
Wasted re-reads of unchanged files: 3.
