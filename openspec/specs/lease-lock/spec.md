# lease-lock Specification

## Purpose

TBD - created by archiving change add-kubernetes-lease-locker. Update Purpose after archive.

## Requirements

### Requirement: Lease locker construction

`internal/oplock/kube` SHALL provide `New(cs kubernetes.Interface, opts Options) (*Locker, error)`
with `Options{Namespace, CSIName, Holder string; LeaseDuration, RenewInterval, MaxClockSkew time.Duration; Logger *slog.Logger}`.
`*Locker` MUST implement `oplock.Locker`. An empty `Namespace`, `CSIName` or `Holder`, or a
non-positive `LeaseDuration` or `RenewInterval`, MUST return an error. Ports `bin/democratic-csi`
`operationLock` (ADR 0016).

#### Scenario: Valid options
- **WHEN** `New(fake.NewClientset(), Options{Namespace: "csi", CSIName: "org.democratic-csi.nfs", Holder: "ctrl-0_u1", LeaseDuration: 60s, RenewInterval: 15s, MaxClockSkew: 10s})` is called
- **THEN** it returns a non-nil `*Locker`, a nil error, and the value satisfies `oplock.Locker`

#### Scenario: Missing namespace
- **WHEN** `New` is called with `Namespace: ""`
- **THEN** it returns a nil `*Locker` and a non-nil error

### Requirement: Lease name

The Lease for key `k` SHALL be named `tarn-lock-` followed by the first 20 lowercase hex
characters of `sha256(CSIName + "\x00" + k)`, in `Options.Namespace`. Different CSI names MUST
give different Lease names for the same key.

#### Scenario: Deterministic name
- **WHEN** `LeaseName("org.democratic-csi.nfs", "volume_id_v1")` is computed
- **THEN** it equals `"tarn-lock-"` + `hex(sha256("org.democratic-csi.nfs\x00volume_id_v1"))[:20]` and is 30 characters long

#### Scenario: CSI name separates
- **WHEN** the names for key `volume_id_v1` are computed with CSI names `a` and `b`
- **THEN** the two names differ

### Requirement: Lease contents

A Lease created or taken over SHALL carry labels `app.kubernetes.io/managed-by: tarn` and
`app.kubernetes.io/component: lock`, annotations `tarn/lock-key: <key>` and
`tarn/csi-name: <CSIName>`, `holderIdentity` `Options.Holder`, `leaseDurationSeconds` from
`Options.LeaseDuration`, and `acquireTime` = `renewTime` = now.

#### Scenario: Created Lease
- **WHEN** `TryLock(ctx, "volume_id_v1")` succeeds on an empty fake clientset with `Holder` `ctrl-0_u1` and `LeaseDuration` 60s
- **THEN** the Lease `LeaseName(csiName, "volume_id_v1")` exists in the namespace with those labels and annotations, `holderIdentity` `ctrl-0_u1`, `leaseDurationSeconds` 60, and non-nil equal `acquireTime` and `renewTime`

### Requirement: Acquire by create

To take a key, the locker SHALL create its Lease. Success means the key is held. A key already
held by the same `*Locker` MUST be reported as held without any API call, as the memory
backend does.

#### Scenario: Free key
- **WHEN** `TryLock(ctx, "a")` is called and no Lease exists
- **THEN** it returns a release func and a nil error, and exactly one `create` action on `leases` was recorded

#### Scenario: Held in the same process
- **WHEN** `a` is held by locker L and `TryLock(ctx, "a")` is called on L again
- **THEN** it returns an error satisfying `errors.Is(err, oplock.ErrLocked)` and no new API action is recorded

### Requirement: Contention across replicas

On `AlreadyExists` the locker SHALL read the Lease. If it is not expired (see Expiry), the key
is held: `TryLock` MUST return an error satisfying `errors.Is(err, oplock.ErrLocked)` whose text
names the held key, so the interceptor answers `ABORTED` with upstream's message.

#### Scenario: Two replicas share a clientset
- **WHEN** lockers L1 (holder `p1_u1`) and L2 (holder `p2_u2`) share one fake clientset and L1 holds `volume_id_v1`
- **THEN** `L2.TryLock(ctx, "volume_id_v1")` returns `ErrLocked` naming `volume_id_v1`, and the Lease still has holder `p1_u1`

#### Scenario: ABORTED through the interceptor
- **WHEN** L1 holds `volume_id_v1`, `L2.TryLock(ctx, oplock.KeysFor("DeleteVolume", &csi.DeleteVolumeRequest{VolumeId: "v1"})...)` fails, and the error is mapped as the server's lock interceptor does (`errors.Is(err, oplock.ErrLocked)` → `oplock.AbortedError(keys)`)
- **THEN** the result is `codes.Aborted` with message `operation locked due to in progress operation(s): ["volume_id_v1"]`

### Requirement: Expiry judged by local observation

A read Lease SHALL count as expired when its `holderIdentity` and `renewTime` are unchanged
since this locker first observed them and at least the Lease's `leaseDurationSeconds`
(`Options.LeaseDuration` when unset) has passed on the local monotonic clock since then. A
change of either value restarts the observation. Mirrors client-go leader election.

#### Scenario: Stale after local observation
- **WHEN** inside `synctest`, a Lease held by `p1_u1` with `leaseDurationSeconds` 60 and `renewTime` = now is seen by L2 (`TryLock` fails), 61 s pass without the Lease changing, and L2 calls `TryLock` again
- **THEN** the second call succeeds and the Lease's holder is L2's

#### Scenario: Renewed holder is not expired
- **WHEN** the same setup, but the Lease's `renewTime` is updated after 30 s and L2 retries at 61 s
- **THEN** the retry returns `ErrLocked`

### Requirement: Expiry on first sight

A Lease seen for the first time SHALL count as expired only when its `renewTime` (else
`acquireTime`) is older than `leaseDurationSeconds` + `Options.MaxClockSkew` by the local wall
clock. A Lease with neither time is not expired on first sight. This frees keys of a crashed
holder without trusting clocks within the skew. A holder whose clock lags by more than
`MaxClockSkew` can be taken over on first sight; once observed, local observation decides.

#### Scenario: Crashed holder
- **WHEN** a Lease for `a` exists with `leaseDurationSeconds` 60 and `renewTime` 71 s ago, `MaxClockSkew` 10s, and L has never seen it
- **THEN** `L.TryLock(ctx, "a")` succeeds and takes over the Lease

#### Scenario: Within clock skew
- **WHEN** the same Lease has `renewTime` 65 s ago
- **THEN** `L.TryLock(ctx, "a")` returns `ErrLocked`

#### Scenario: Holder clock far behind but renewing
- **WHEN** L first observed the Lease while its `renewTime` was fresh (its first `TryLock` returned `ErrLocked`), and afterwards the holder's `renewTime` lags 5 minutes behind L's clock but changes every 15 s between L's observations
- **THEN** every later `TryLock` by L returns `ErrLocked`, because the observed changes restart local observation (a Lease first seen with that lag would instead be taken over, as in "Crashed holder")

### Requirement: Takeover with optimistic update

An expired Lease SHALL be taken over with an `Update` carrying the read `resourceVersion`,
setting the Lease contents and incrementing `leaseTransitions`. `Conflict` MUST mean held
(`ErrLocked`); `NotFound` on update or read MUST retry the create, at most 3 attempts in all,
then count as held.

#### Scenario: Takeover conflict
- **WHEN** an expired Lease is read and a reactor returns `Conflict` on the `update`
- **THEN** `TryLock` returns `ErrLocked` and holds nothing

#### Scenario: Transitions counted
- **WHEN** an expired Lease with `leaseTransitions` 2 is taken over
- **THEN** the updated Lease has `leaseTransitions` 3 and the new holder

### Requirement: TryLock all or nothing

`TryLock` SHALL remove duplicate keys and acquire them in sorted order. If one key is held or
an API call fails, it MUST release the keys it already took (deleting their Leases) and
return; a cancelled `ctx` returns `ctx.Err()` before any API call. Zero keys succeed holding
nothing. Ports `oplock` memory semantics.

#### Scenario: Second key held
- **WHEN** another locker holds `b` and `TryLock(ctx, "b", "a")` is called
- **THEN** it returns `ErrLocked` naming `b`, and afterwards no Lease for `a` exists

#### Scenario: API error rolls back
- **WHEN** a reactor returns an `InternalError` on `create` for the Lease of `b` and `TryLock(ctx, "a", "b")` is called
- **THEN** the error is not `ErrLocked`, `errors.Is` finds the API error, it names key `b`, and no Lease for `a` remains

#### Scenario: Cancelled context
- **WHEN** `TryLock` is called with an already cancelled context
- **THEN** it returns `context.Canceled` and no API action is recorded

### Requirement: Lock waits with backoff

`Lock(ctx, key)` SHALL retry the acquisition while the key is held, sleeping a jittered backoff
that starts near 250 ms, doubles, and never exceeds 5 s. When `ctx` ends first it MUST return
an error satisfying `errors.Is(err, ctx.Err())` and hold nothing. API errors other than
contention are retried the same way.

#### Scenario: Waits for release
- **WHEN** inside `synctest`, L1 holds `a`, L2 calls `Lock(ctx, "a")` in a goroutine, and L1 releases after 3 s
- **THEN** `Lock` returns a nil error after the release and no later than 8 s after the start

#### Scenario: Context ends
- **WHEN** L1 holds `a` and L2's `Lock` context has a 2 s timeout
- **THEN** `Lock` returns an error satisfying `errors.Is(err, context.DeadlineExceeded)` and the Lease's holder is still L1's

### Requirement: Renewal while held

Each held Lease SHALL have one goroutine that sets `renewTime` to now with an `Update` every
`RenewInterval`. On `Conflict` it re-reads the Lease and retries if it is still ours (same UID
and holder). A failed renewal is retried after a 1–2 s jittered backoff. The operation is never
interrupted.

#### Scenario: Long operation keeps its Lease
- **WHEN** inside `synctest`, L1 holds `a` with `LeaseDuration` 60s and `RenewInterval` 15s for 5 minutes while L2 retries `TryLock(ctx, "a")` every 10 s
- **THEN** every L2 attempt returns `ErrLocked` and the Lease's `renewTime` advanced at least 19 times

#### Scenario: Transient renewal error
- **WHEN** a reactor fails the first renewal `update` with an `InternalError`
- **THEN** a later renewal succeeds and no `operation lock lease lost` record is logged

### Requirement: Lost Lease is logged

When renewal finds the Lease gone or held by someone else, or no renewal has succeeded for
`LeaseDuration`, the locker SHALL log one `error` record `operation lock lease lost` with
attributes `key`, `lease` and `reason`, stop renewing that Lease and keep the key marked held
until release. It MUST log at most once per acquisition.

#### Scenario: Lease deleted behind our back
- **WHEN** L holds `a` and the Lease is deleted directly through the clientset before the next renewal
- **THEN** after the renewal interval exactly one `error` record `operation lock lease lost` with `key` `a` is logged, and the operation's `release` still returns normally

#### Scenario: Renewals keep failing
- **WHEN** every renewal `update` fails with an `InternalError` for longer than `LeaseDuration`
- **THEN** exactly one `operation lock lease lost` record with `key` `a` is logged

### Requirement: Release by preconditioned delete

`release` SHALL stop the Lease's renewal goroutine, then delete the Lease with `Preconditions`
`UID` and the last known `resourceVersion`, using a 10 s timeout on a context detached from the
caller's cancellation. `NotFound` and `Conflict` MUST be ignored; other errors are logged at
`warn`. `release` is idempotent.

#### Scenario: Release frees the key
- **WHEN** L1 holds `a`, calls `release`, and L2 then calls `TryLock(ctx, "a")`
- **THEN** the `delete` action carried L1's UID and resourceVersion preconditions and L2 succeeds

#### Scenario: Stale resourceVersion is harmless
- **WHEN** a reactor returns `Conflict` on the `delete`
- **THEN** `release` returns, nothing panics, no `warn` or `error` record is logged, and a second `release` makes no API call

### Requirement: Shutdown

`(*Locker).Close()` SHALL release every key still held and wait for all renewal goroutines to
exit. After `Close`, `TryLock` and `Lock` MUST return an error and take nothing. `Close` is
idempotent.

#### Scenario: No leaked goroutines
- **WHEN** a test acquires three keys, releases one, and calls `Close` twice
- **THEN** `goleak.VerifyNone` passes and no Lease remains in the namespace

#### Scenario: Use after close
- **WHEN** `TryLock(ctx, "a")` is called after `Close`
- **THEN** it returns a non-nil error that is not `ErrLocked` and no API action is recorded

### Requirement: Lock namespace

`ResolveNamespace(lookupEnv, readFile)` SHALL return, in order, the first non-empty value of
`TARN_LOCK_NAMESPACE`, `POD_NAMESPACE`, or the trimmed content of
`/var/run/secrets/kubernetes.io/serviceaccount/namespace`. If none is found it MUST return an
error telling to set `TARN_LOCK_NAMESPACE` or `POD_NAMESPACE`.

#### Scenario: Precedence
- **WHEN** `TARN_LOCK_NAMESPACE=a`, `POD_NAMESPACE=b` and the file holds `c\n`
- **THEN** the result is `a`; without `TARN_LOCK_NAMESPACE` it is `b`; with only the file it is `c`

#### Scenario: Nothing available
- **WHEN** neither variable is set and `readFile` returns `fs.ErrNotExist`
- **THEN** an error containing `TARN_LOCK_NAMESPACE` is returned

### Requirement: Holder identity

`HolderIdentity(lookupEnv, hostname)` SHALL return `<pod name>_<uuid>`, where the pod name is
`HOSTNAME` from `lookupEnv`, else `hostname()`, and the uuid is a fresh standard-library UUID
version 7 generated once per process. A failing `hostname` with no `HOSTNAME` MUST return an
error.

#### Scenario: Pod name from HOSTNAME
- **WHEN** `HOSTNAME=tarn-controller-5d8f-abcde` is set
- **THEN** the result matches `^tarn-controller-5d8f-abcde_[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`

### Requirement: RBAC access review

`CheckAccess(ctx, cs, namespace)` SHALL create one `SelfSubjectAccessReview` per verb `get`,
`create`, `update`, `delete` on group `coordination.k8s.io`, resource `leases`, in the
namespace. If any is denied it MUST return an error satisfying `errors.Is(err, ErrAccessDenied)`
with text `operation lock backend "kubernetes" needs RBAC rule: apiGroups: ["coordination.k8s.io"], resources: ["leases"], verbs: [<denied verbs>], namespace: <ns>`.
An API failure is returned wrapped.

#### Scenario: All allowed
- **WHEN** a reactor answers every review with `status.allowed: true`
- **THEN** `CheckAccess` returns nil after exactly four `create` actions on `selfsubjectaccessreviews`

#### Scenario: Delete denied
- **WHEN** the reactor denies only `delete`
- **THEN** the error satisfies `errors.Is(err, ErrAccessDenied)` and its text is `operation lock backend "kubernetes" needs RBAC rule: apiGroups: ["coordination.k8s.io"], resources: ["leases"], verbs: ["delete"], namespace: csi`
