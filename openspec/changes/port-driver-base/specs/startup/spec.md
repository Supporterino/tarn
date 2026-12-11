## MODIFIED Requirements

### Requirement: Driver initialisation

`run` SHALL log `initializing csi driver: <driver>` at `info`, then call the constructor
(`driver.New` in production) with the shared `driver.Deps` (see Shared dependencies) and the
config. If the call fails, `run` MUST log the error at `error`, write it as one line to stderr,
and return 1 without the start-up line. Ported from `bin/democratic-csi` (`factory` try/catch).

#### Scenario: Unported driver
- **WHEN** `run` gets valid flags and a config with `driver: nfs-client`, using the real `driver.New`
- **THEN** the exit code is 1, stderr is `driver nfs-client is not implemented in this build` followed by a newline, and stdout has no `starting csi server` record

#### Scenario: Unknown driver
- **WHEN** the config has `driver: nfs`
- **THEN** the exit code is 1 and stderr is `invalid csi driver: nfs` followed by a newline

### Requirement: Server configuration from options

`run` SHALL build `server.Config` from the options:

- `TCPAddress` = `net.JoinHostPort(ServerAddress, ServerPort)` when both are set, else empty;
- `Socket` = `BindSocket()`;
- `SocketMode` = `ServerSocketPermissionsMode`;
- `Controller` and `Node` from `CSIModes`;
- `DriverLabel` = `driver.UpstreamClass(cfg.Driver())`;
- `VolumeContext` = the `Deps.VolumeContext` given to the constructor.

#### Scenario: Node-only mode
- **WHEN** the injected run has `--csi-mode=node`
- **THEN** `NodeGetCapabilities` over the socket reaches the Node adapter and `ControllerGetCapabilities` returns `Unimplemented` (`unknown service`)

#### Scenario: Volume context recorded under csi-sanity
- **WHEN** the injected run has `CSI_SANITY=1` in environ, its node records the `Deps`, and `NodeStageVolume` (volume `v1`, context `{"a":"b"}`) is called over the socket
- **THEN** `Deps.VolumeContext.Get("v1")` returns `{"a":"b"}, true`

## ADDED Requirements

### Requirement: Shared dependencies

`run` SHALL build one `driver.Deps` with: `Logger` and `Options`; `Cache` =
`driver.NewCache()`; `LookupEnv` over `environ`; `Kube` = `kube.New(nil)` (lazy, so nothing
connects at start-up); `Templates` = `tmpl.NewRenderer()`; and `VolumeContext` =
`base.NewVolumeContextCache(LookupEnv, Logger)`. It MUST NOT read the process environment
directly.

#### Scenario: Dependencies passed
- **WHEN** an injected constructor records its `Deps` and environ contains `CSI_NODE_ID=n1`
- **THEN** `Cache`, `Kube`, `Templates` and `VolumeContext` are non-nil, and `LookupEnv("CSI_NODE_ID")` returns `n1, true`

#### Scenario: No cluster needed
- **WHEN** the valid-run scenario runs outside a Kubernetes cluster
- **THEN** start-up succeeds, because the kube client is not built until first use
