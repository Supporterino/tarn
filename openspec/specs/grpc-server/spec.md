# grpc-server Specification

## Purpose

TBD - created by archiving change add-grpc-server-identity. Update Purpose after archive.

## Requirements

### Requirement: Server entry point

`internal/server` SHALL expose
`Run(ctx context.Context, cfg server.Config, signals <-chan os.Signal) (exitCode int, err error)`.
`Run` never reads flags, env or process signals itself. Transport credentials MUST be
insecure, as upstream (the socket is the security boundary). Ported from `bin/democratic-csi`
(bind logic).

#### Scenario: No listener
- **WHEN** `Run` is called with empty `TCPAddress` and `Socket`
- **THEN** it returns exit code 1 and an error containing `must listen on tcp and/or unix socket`

### Requirement: Server configuration fields

`server.Config` SHALL carry:

- `TCPAddress` (`host:port`, port `0` allowed);
- `Socket` (path, optionally prefixed with `unix://`, case-insensitive);
- `SocketMode` (octal string);
- `Controller` and `Node`;
- `Driver`, `DriverLabel`, `Locker` and `Logger`;
- an optional `VolumeContext` recorder (nil: no-op).

#### Scenario: unix:// prefix
- **WHEN** `Socket` is `unix://<dir>/csi.sock`
- **THEN** the socket file is created at `<dir>/csi.sock` and `Probe` succeeds over it

#### Scenario: Invalid socket mode
- **WHEN** `Run` is called with a socket and `SocketMode` `rw-r--r--`
- **THEN** it returns exit code 1 and an error containing `server-socket-permissions-mode`, before any listener is opened

### Requirement: Listeners

`Run` SHALL listen on `TCPAddress` first, when it is set, then on the socket, when it is set.
Both MAY be active at once. If any bind or chmod fails, `Run` MUST close every listener it
opened and return exit code 1 with the error. Ported from `bin/democratic-csi` (the
`bindAsync` block).

#### Scenario: Both listeners
- **WHEN** `Run` gets `TCPAddress` `127.0.0.1:0` and a socket in a short temp directory, with an Identity-only driver
- **THEN** `Probe` succeeds over the TCP listener and over the socket

### Requirement: Stale socket removal

Before binding, `Run` SHALL remove an existing file at the socket path only if that file is a
socket. A non-socket file makes the bind fail. Ported from `bin/democratic-csi`
(`fsStat.isSocket()` then `fs.unlinkSync`).

#### Scenario: Stale socket replaced
- **WHEN** a unix socket file from a closed listener already exists at the socket path
- **THEN** `Run` removes it, binds, and `Probe` succeeds

#### Scenario: Regular file is not removed
- **WHEN** a regular file exists at the socket path
- **THEN** `Run` returns exit code 1 with an error and the file still exists

### Requirement: Socket permissions

After binding, `Run` SHALL `chmod` the socket to `SocketMode` parsed as octal, as Node's
`fs.chmodSync` does with a string. Ported from `bin/democratic-csi` (`fs.chmodSync`).

#### Scenario: Permissions applied
- **WHEN** `SocketMode` is `0660`
- **THEN** the socket file's permission bits are `0660` (the check is skipped where the filesystem does not keep socket modes)

### Requirement: Service registration by mode

The Identity service SHALL always be registered. The Controller service MUST be registered only
when `Config.Controller` is true, and the Node service only when `Config.Node` is true.
Registration goes through `internal/csiservice`. Ported from `bin/democratic-csi` `getServer`.

#### Scenario: Node only
- **WHEN** `Run` gets `Controller: false, Node: true` with an Identity-only driver
- **THEN** `ControllerGetCapabilities` returns `Unimplemented` with a message containing `unknown service csi.v1.Controller`, and `NodeGetCapabilities` returns `Unimplemented` with the message `method NodeGetCapabilities not implemented`

### Requirement: CSI service adapters forward upstream's RPCs

`csiservice.Register(s, d, controller, node)` SHALL install adapters that forward upstream's RPC
set to `d.Identity()`, `d.Controller()` or `d.Node()`, with the handler `ctx` unchanged. The
set is 3 Identity, 13 Controller and 8 Node RPCs, as listed in `bin/democratic-csi`
`getServer`.

#### Scenario: Forwarding
- **WHEN** a driver whose Controller records calls is registered and `DeleteVolume` is called with a context carrying a deadline
- **THEN** the driver's `DeleteVolume` gets the same request and a context with that deadline, and its response is returned

#### Scenario: Full upstream set forwarded
- **WHEN** each of `GetPluginInfo`, `GetPluginCapabilities`, `Probe`, `CreateVolume`, `DeleteVolume`, `ControllerPublishVolume`, `ControllerUnpublishVolume`, `ValidateVolumeCapabilities`, `ControllerGetVolume`, `ListVolumes`, `GetCapacity`, `ControllerGetCapabilities`, `CreateSnapshot`, `DeleteSnapshot`, `ListSnapshots`, `ControllerExpandVolume`, `NodeStageVolume`, `NodeUnstageVolume`, `NodePublishVolume`, `NodeUnpublishVolume`, `NodeGetVolumeStats`, `NodeExpandVolume`, `NodeGetCapabilities` and `NodeGetInfo` is called on the adapters of a recording driver
- **THEN** the driver records each call exactly once

### Requirement: Other RPCs stay unimplemented

The adapters embed the `csi.Unimplemented*Server` types. Every RPC outside upstream's set MUST
return `Unimplemented`, including the CSI v1.12–1.14 additions. When the driver returns nil for
a service, every RPC of that service MUST return `Unimplemented`.

#### Scenario: Outside upstream's set
- **WHEN** `ControllerModifyVolume` is called on the adapter, even though the driver's Controller implements it
- **THEN** the result is `Unimplemented` and the driver is not called

#### Scenario: Nil service
- **WHEN** the driver's `Controller()` returns nil and `CreateVolume` is called on the adapter
- **THEN** the result is `Unimplemented`

### Requirement: Graceful shutdown on signals

When a signal arrives on `signals`, `Run` SHALL log these `info` records with this exact text
and then return `<N>`:

1. `running server shutdown, exit code: <N> (<NAME>)`;
2. after a graceful gRPC stop that waits for in-flight RPCs:
   `grpc server gracefully closed all connections`;
3. `removed grpc socket <path>`, only if a socket was still there and was removed;
4. `server fully shutdown, exiting`.

Ported from `bin/democratic-csi` (signal handlers).

#### Scenario: SIGTERM
- **WHEN** a running server with a socket receives `syscall.SIGTERM` on the channel
- **THEN** `Run` returns 15 and a nil error, the socket file no longer exists, and the log holds, in order, `running server shutdown, exit code: 15 (SIGTERM)`, `grpc server gracefully closed all connections` and `server fully shutdown, exiting`

#### Scenario: In-flight request completes
- **WHEN** a signal arrives while a handler is blocked, and the handler is then released
- **THEN** the client gets the handler's response, and `Run` returns only after that

### Requirement: Signal exit codes

Exit codes SHALL follow upstream's `signalMapping` on every OS: `SIGINT` 2, `SIGTERM` 15,
`SIGUSR1` 30, `SIGUSR2` 31. `server.ShutdownSignals()` returns all four on non-Windows systems,
and `SIGINT` and `SIGTERM` on Windows.

#### Scenario: Exit code table
- **WHEN** the shutdown runs once for each of `SIGINT`, `SIGUSR1` and `SIGUSR2`
- **THEN** `Run` returns 2, 30 and 31 and logs `(SIGINT)`, `(SIGUSR1)` and `(SIGUSR2)`

### Requirement: Shutdown on context end

When `ctx` ends, `Run` SHALL perform shutdown steps 2–4 (no `exit code` line), return 0 with a
nil error, and leave no goroutines behind.

#### Scenario: Context cancelled
- **WHEN** the context of a running server with a socket is cancelled
- **THEN** `Run` returns 0, the socket file no longer exists, and the log ends with `server fully shutdown, exiting`

#### Scenario: No goroutine leaks
- **WHEN** the `internal/server` tests finish
- **THEN** `goleak.VerifyTestMain` reports no leaked goroutines
