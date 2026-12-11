# operation-lock Specification

## Purpose

TBD - created by archiving change add-grpc-server-identity. Update Purpose after archive.

## Requirements

### Requirement: Controller lock keys

`oplock.KeysFor(method string, req any) []string` SHALL return upstream's keys for the
controller methods:

- `CreateVolume` → `create_volume_name_<name>`;
- `DeleteVolume` and `ControllerExpandVolume` → `volume_id_<volume_id>`;
- `CreateSnapshot` → `create_snapshot_name_<name>`, then `volume_id_<source_volume_id>`;
- `DeleteSnapshot` → `snapshot_id_<snapshot_id>`.

Ported from `src/utils/general.js` `lockKeysFromRequest`.

#### Scenario: Controller rows
- **WHEN** `KeysFor` is called for each of these methods with `name` `n1`, `volume_id` `v1`, `source_volume_id` `src1` and `snapshot_id` `s1` (as the type allows)
- **THEN** it returns `["create_volume_name_n1"]`, `["volume_id_v1"]` (for both DeleteVolume and ControllerExpandVolume), `["create_snapshot_name_n1","volume_id_src1"]` and `["snapshot_id_s1"]`

### Requirement: Node lock keys

`KeysFor` SHALL return `volume_id_<volume_id>` for `NodeStageVolume`, `NodeUnstageVolume`,
`NodePublishVolume`, `NodeUnpublishVolume` and `NodeExpandVolume`. Ported from
`src/utils/general.js` `lockKeysFromRequest`.

#### Scenario: Node rows
- **WHEN** `KeysFor` is called for each of the five methods with `volume_id` `v1`
- **THEN** each call returns `["volume_id_v1"]`

### Requirement: No lock keys otherwise

`KeysFor` SHALL return an empty slice in two cases:

- any other method, including `NodeGetVolumeStats`, Identity, `List*`, `*GetCapabilities` and
  `NodeGetInfo`;
- a `req` that is not the request type belonging to `method`.

Ported from `src/utils/general.js` `lockKeysFromRequest` (`default` branch).

#### Scenario: Unlocked methods
- **WHEN** `KeysFor` is called for `NodeGetVolumeStats`, `Probe` and `ListVolumes`
- **THEN** each call returns an empty slice

#### Scenario: Mismatched request type
- **WHEN** `KeysFor("CreateVolume", &csi.DeleteVolumeRequest{VolumeId: "v1"})` is called
- **THEN** it returns an empty slice

### Requirement: Locker interface

`internal/oplock` SHALL declare
`Locker { TryLock(ctx, keys ...string) (release func(), err error); Lock(ctx, key string) (release func(), err error) }`.
`release` MUST be safe to call more than once. The package MUST have no package-level mutable
state. Ported from `bin/democratic-csi` `operationLock` (ADR 0016).

#### Scenario: Double release
- **WHEN** `TryLock(ctx, "a")` succeeds and `release` is called twice
- **THEN** nothing panics and `TryLock(ctx, "a")` succeeds again

### Requirement: Backend selection

`internal/oplock` SHALL export `BackendAuto` (`"auto"`), `BackendMemory` (`"memory"`) and
`BackendKubernetes` (`"kubernetes"`). `oplock.New(b Backend) (Locker, error)` SHALL return the
memory backend for `BackendMemory`. For `BackendKubernetes` it MUST return the error
`operation lock backend "kubernetes" needs a Kubernetes client; build it with internal/oplock/kube`;
for any other value `unknown operation lock backend "<b>"`.

#### Scenario: Memory backend
- **WHEN** `New(BackendMemory)` is called
- **THEN** it returns a usable `Locker` and a nil error

#### Scenario: Unknown backend
- **WHEN** `New("kubernetes")` and `New("bogus")` are called
- **THEN** both return a nil `Locker` and an error; the first error's text is `operation lock backend "kubernetes" needs a Kubernetes client; build it with internal/oplock/kube` and the second is `unknown operation lock backend "bogus"`

### Requirement: TryLock is all or nothing

`TryLock` on the memory backend SHALL remove duplicate keys, then acquire every key in sorted
order, or none. If any key is held, it MUST release what it took and return `oplock.ErrLocked`
(matched with `errors.Is`). With zero keys it MUST succeed and hold nothing. If `ctx` is already
done, it MUST return `ctx.Err()`.

#### Scenario: Second key held
- **WHEN** `b` is held and `TryLock(ctx, "a", "b")` is called
- **THEN** it returns `ErrLocked`, and afterwards `TryLock(ctx, "a")` succeeds

#### Scenario: No keys
- **WHEN** `TryLock(ctx)` is called with no keys
- **THEN** it returns a nil error

### Requirement: Lock waits for the key

`Lock` SHALL block until the key is free, then hold it. If `ctx` ends first, it MUST return
`ctx.Err()` and hold nothing.

#### Scenario: Waits until released
- **WHEN** `a` is held, `Lock(ctx, "a")` is called in a goroutine, and the holder releases after the goroutine has started waiting
- **THEN** `Lock` returns a nil error only after the release

#### Scenario: Cancellation
- **WHEN** `a` is held and `Lock` is called with a context that is cancelled while waiting
- **THEN** `Lock` returns `context.Canceled` and `a` is still held only by the first holder

### Requirement: Aborted message

`oplock.AbortedError(keys []string) error` SHALL return `codes.Aborted` with the message
`operation locked due to in progress operation(s): <keys>`. `<keys>` is the JSON array of
**all** keys of the request, in `KeysFor` order, encoded like `JSON.stringify`: no spaces and no
HTML escaping. Ported from `bin/democratic-csi` `requestHandlerProxy`.

#### Scenario: Message text
- **WHEN** `AbortedError([]string{"create_snapshot_name_n1", "volume_id_<v>&1"})` is called
- **THEN** the status code is `Aborted` and the message is `operation locked due to in progress operation(s): ["create_snapshot_name_n1","volume_id_<v>&1"]`

### Requirement: Backend names

`oplock.ParseBackend(s string) (Backend, error)` SHALL accept exactly `auto`, `memory` and
`kubernetes` (case-sensitive) and return the matching constant; anything else MUST return an
error `invalid operation lock backend "<s>" (choices: auto, memory, kubernetes)`.

#### Scenario: Valid names
- **WHEN** `ParseBackend` is called with `auto`, `memory` and `kubernetes`
- **THEN** it returns `BackendAuto`, `BackendMemory` and `BackendKubernetes` with nil errors

#### Scenario: Invalid name
- **WHEN** `ParseBackend("Memory")` is called
- **THEN** the error text is `invalid operation lock backend "Memory" (choices: auto, memory, kubernetes)`
