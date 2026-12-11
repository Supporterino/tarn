# lock-backend-selection Specification

## Purpose

TBD - created by archiving change add-kubernetes-lease-locker. Update Purpose after archive.

## Requirements

### Requirement: Locking settings

`internal/oplock/locking.LoadSettings(cfg *config.Config, envBackend string) (Settings, error)`
SHALL read `tarn.controller.locking.backend` (default `auto`), `leaseDurationSeconds` (60),
`renewIntervalSeconds` (15) and `maxClockSkewSeconds` (10). A non-empty `envBackend`
(`TARN_LOCK_BACKEND`) overrides the config backend. Upstream ignores the `tarn` key (ADR 0016).

#### Scenario: Defaults
- **WHEN** the config has no `tarn` key and `envBackend` is empty
- **THEN** the settings are backend `auto`, lease duration 60 s, renew interval 15 s, max clock skew 10 s

#### Scenario: Config values
- **WHEN** the config has `tarn.controller.locking` with `backend: kubernetes`, `leaseDurationSeconds: 30`, `renewIntervalSeconds: "5"` and `maxClockSkewSeconds: 0`
- **THEN** the settings are backend `kubernetes`, 30 s, 5 s and 0 s (the string `"5"` is a number after upstream's JSON coercion)

#### Scenario: Environment wins
- **WHEN** the config has `backend: kubernetes` and `envBackend` is `memory`
- **THEN** the backend is `memory`

### Requirement: Invalid locking settings

`LoadSettings` SHALL reject a backend other than `auto`, `memory` or `kubernetes` with
`invalid tarn.controller.locking.backend "<v>" (choices: auto, memory, kubernetes)`; a
`leaseDurationSeconds` that is not a positive 32-bit integer; a `renewIntervalSeconds` that is
not a positive integer below `leaseDurationSeconds`; a negative or non-integer
`maxClockSkewSeconds`. Each error names its key.

#### Scenario: Bad backend
- **WHEN** the config has `backend: etcd`
- **THEN** the error text is `invalid tarn.controller.locking.backend "etcd" (choices: auto, memory, kubernetes)`

#### Scenario: Renew interval too long
- **WHEN** `leaseDurationSeconds: 10` and `renewIntervalSeconds: 10`
- **THEN** the error text contains `tarn.controller.locking.renewIntervalSeconds`

#### Scenario: Non-integer duration
- **WHEN** `leaseDurationSeconds: abc`
- **THEN** the error text contains `tarn.controller.locking.leaseDurationSeconds`

### Requirement: Node-only mode uses memory

`locking.Select(ctx, Params) (Result, error)` SHALL return the `memory` backend
(`oplock.New(oplock.BackendMemory)`) without reading the locking settings, calling the
Kubernetes API or logging when `Params.Controller` is false. `Result` carries `Locker`,
`Backend` and an idempotent `Close func()`. When controller mode is active, combined with node
mode or not, the selected backend locks every RPC of the process, node RPCs included.

#### Scenario: Node-only with kubernetes requested
- **WHEN** `Select` runs with `Controller: false`, `TARN_LOCK_BACKEND=kubernetes` and an invalid `tarn.controller.locking.backend: etcd`
- **THEN** it returns backend `memory`, a nil error, no log record, and the fake clientset recorded no action

### Requirement: Memory backend on request

With backend `memory` in controller mode, `Select` SHALL return `oplock.New(oplock.BackendMemory)`
without calling the Kubernetes API and without a warning, so behaviour is upstream's
(`bin/democratic-csi` `operationLock`).

#### Scenario: Explicit memory
- **WHEN** `Select` runs with `Controller: true` and settings backend `memory` in a cluster (in-cluster env set)
- **THEN** it returns backend `memory`, no `warn` record is logged and no API action is recorded

### Requirement: Kubernetes backend required

With backend `kubernetes` in controller mode, `Select` SHALL require `KUBERNETES_SERVICE_HOST`
and `KUBERNETES_SERVICE_PORT` (via `Params.LookupEnv`), a clientset from `Params.Kube`, a
namespace from `kube.ResolveNamespace`, a holder from `kube.HolderIdentity` and a passing
`kube.CheckAccess`, bounded by a 10 s timeout. Any failure MUST return an error and no locker.

#### Scenario: Kubernetes with RBAC
- **WHEN** in-cluster env is set, `POD_NAMESPACE=csi`, and the fake clientset allows every review
- **THEN** `Select` returns backend `kubernetes` and a `*kube.Locker`, and `Close` deletes its held Leases

#### Scenario: Kubernetes without RBAC
- **WHEN** the same, but the reviews for `update` and `delete` are denied
- **THEN** `Select` returns an error whose text is `operation lock backend "kubernetes" needs RBAC rule: apiGroups: ["coordination.k8s.io"], resources: ["leases"], verbs: ["update","delete"], namespace: csi`

#### Scenario: Kubernetes outside a cluster
- **WHEN** `KUBERNETES_SERVICE_HOST` is unset
- **THEN** `Select` returns an error containing `operation lock backend "kubernetes"` and `KUBERNETES_SERVICE_HOST`, and the clientset factory was never called

### Requirement: Auto backend

With backend `auto` in controller mode, `Select` SHALL choose `kubernetes` when every
`kubernetes` precondition passes. Otherwise it MUST return `memory` and log exactly one `warn`
record `using the memory operation lock backend (<reason>): running more than one controller replica is unsafe`.

#### Scenario: Auto in a cluster with RBAC
- **WHEN** in-cluster env is set, `POD_NAMESPACE=csi` and every review is allowed
- **THEN** the backend is `kubernetes` and no `warn` record is logged

#### Scenario: Auto in a cluster without RBAC
- **WHEN** in-cluster env is set and the `create` review is denied
- **THEN** the backend is `memory` and exactly one `warn` record is logged whose message starts with `using the memory operation lock backend (` and contains `"create"` and `running more than one controller replica is unsafe`

#### Scenario: Auto outside a cluster
- **WHEN** `KUBERNETES_SERVICE_HOST` is unset
- **THEN** the backend is `memory`, the warning reason is `not running in a Kubernetes cluster`, and the clientset factory was never called

#### Scenario: Auto with a failing access review
- **WHEN** in-cluster env is set and the review reactor returns an `InternalError`
- **THEN** the backend is `memory` and exactly one `warn` record is logged
