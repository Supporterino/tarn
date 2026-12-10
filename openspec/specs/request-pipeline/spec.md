# request-pipeline Specification

## Purpose

TBD - created by archiving change add-grpc-server-identity. Update Purpose after archive.

## Requirements

### Requirement: Interceptor order

The server SHALL install one unary interceptor chain. From the outermost in, it runs:

1. recover;
2. log;
3. oplock;
4. volume-context hook;
5. handler;
6. error mapping, applied directly to the handler's result.

The handler MUST get the gRPC `ctx` with its deadline, not detached. Ported from
`bin/democratic-csi` `requestHandlerProxy` (`ARCHITECTURE.md`, Request path).

#### Scenario: Deadline reaches the handler
- **WHEN** a client calls `Probe` with a 5 s deadline
- **THEN** the handler's `ctx.Deadline()` reports a deadline

### Requirement: Method name

Every interceptor SHALL use the last `/`-separated segment of the gRPC `FullMethod` as the
method name.

#### Scenario: Short method name
- **WHEN** `/csi.v1.Controller/CreateVolume` is called
- **THEN** the log lines say `method: CreateVolume` and the lock keys come from `KeysFor("CreateVolume", req)`

### Requirement: Request log line

For every call the log interceptor SHALL write one `info` record
`new request - driver: <label> method: <Method> call: {"request":<json>}`. Here
`<json>` = `logging.Redact(req)` and `<label>` = `Config.DriverLabel`. The record carries the
attributes `driver` and `method`. Ported from `bin/democratic-csi` `requestHandlerProxy`.

#### Scenario: Request line
- **WHEN** `Probe` is called with driver label `ControllerNfsClientDriver`
- **THEN** the log holds `new request - driver: ControllerNfsClientDriver method: Probe call: {"request":{}}`

#### Scenario: Secrets absent from logs
- **WHEN** `NodeStageVolume` is called with `secrets: {"password": "hunter2"}` against a node that records calls
- **THEN** no captured log line contains `hunter2`, and the `new request` line contains `"secrets":"redacted"`

### Requirement: Response and error log lines

On success the log interceptor SHALL write one `info` record
`new response - driver: <label> method: <Method> response: <logging.Redact(resp)>`. On failure
it MUST instead write one `error` record
`handler error - driver: <label> method: <Method> error: <err.Error()>`. Ported from
`bin/democratic-csi` `requestHandlerProxy`.

#### Scenario: Response line
- **WHEN** `Probe` succeeds with driver label `ControllerNfsClientDriver`
- **THEN** a `new response - driver: ControllerNfsClientDriver method: Probe response: ` record follows the request line, and its JSON has `ready`

#### Scenario: Error line
- **WHEN** a handler returns `errors.New("boom")`
- **THEN** one `error` record `handler error - driver: <label> method: <Method> error: boom` is written and no `new response` record

### Requirement: Error mapping

An error that carries a gRPC status (`status.FromError` succeeds, wrapped errors included)
SHALL reach the client with its code and message unchanged. Any other non-nil error MUST become
`codes.Internal` with `err.Error()` as the message. Ported from `bin/democratic-csi`
`requestHandlerProxy` (`GrpcError` branch).

#### Scenario: Plain error
- **WHEN** a handler returns `fmt.Errorf("zfs list: %w", errors.New("exit 1"))`
- **THEN** the client gets `Internal` with the message `zfs list: exit 1`

#### Scenario: Status error passes
- **WHEN** a handler returns `status.Error(codes.NotFound, "volume v1 not found")`
- **THEN** the client gets `NotFound` with the message `volume v1 not found`

### Requirement: Panic recovery

A panic in a later interceptor or the handler SHALL be recovered. The client gets
`codes.Internal` with the message `panic: <value>`, and one `error` record
`handler error - driver: <label> method: <Method> error: panic: <value>` with a `stack`
attribute is written. The call's locks MUST be released and the server MUST keep serving.

#### Scenario: Panic becomes Internal
- **WHEN** a `DeleteVolume` handler for `v1` panics with `"kaboom"`, then a second `DeleteVolume` for `v1` is made
- **THEN** the first call gets `Internal` with message `panic: kaboom`, the second call reaches the handler (not `Aborted`), and the server is still serving

### Requirement: Operation lock in the chain

The oplock interceptor SHALL `TryLock` all of `oplock.KeysFor(method, req)` before the
handler, and log them first as the `debug` record `operation lock keys: <JSON array>`. On
`ErrLocked` it MUST return `oplock.AbortedError(keys)` without calling the handler. Keys are
released when the handler returns, fails or panics. Ported from `bin/democratic-csi`
`requestHandlerProxy` (`operationLock`).

#### Scenario: Concurrent call on the same key
- **WHEN** `DeleteVolume` for `v1` is blocked in its handler and a second `DeleteVolume` for `v1` arrives
- **THEN** the second call gets `Aborted` with the message `operation locked due to in progress operation(s): ["volume_id_v1"]`

#### Scenario: Released after an error
- **WHEN** `DeleteVolume` for `v1` returns an error, then `DeleteVolume` for `v1` is called again
- **THEN** the second call reaches the handler

#### Scenario: All request keys in the message
- **WHEN** `volume_id_src1` is held and `CreateSnapshot` with name `n1` and source `src1` arrives
- **THEN** the call gets `Aborted` with the message `operation locked due to in progress operation(s): ["create_snapshot_name_n1","volume_id_src1"]`, and `create_snapshot_name_n1` is not held afterwards

### Requirement: Volume context hook

The hook SHALL call `Config.VolumeContext.Set(ctx, volumeID, volumeContext)` in two places:

- before `NodeStageVolume` and `NodePublishVolume`, with the request's values;
- after a successful `CreateVolume`, with `volume.volume_id` and `volume.volume_context`.

With a nil recorder it does nothing. A recorder error is handled like a handler error. Ported
from `bin/democratic-csi` `requestHandlerProxy` (`setVolumeContextCache`).

#### Scenario: Recorder calls
- **WHEN** a recording `VolumeContext` is configured and `NodeStageVolume` (volume `v1`, context `{"a":"b"}`), `Probe` and a successful `CreateVolume` returning volume `v2` with context `{"c":"d"}` are called
- **THEN** the recorder saw exactly `(v1, {"a":"b"})` and then `(v2, {"c":"d"})`

#### Scenario: Nil recorder
- **WHEN** no recorder is configured and `NodeStageVolume` is called
- **THEN** the call reaches the node handler unchanged
