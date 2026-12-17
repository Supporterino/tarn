## ADDED Requirements

### Requirement: Read-only accessors for the node service

`*base.Base` SHALL expose `Config() *config.Config` (the loaded config, never a copy that
diverges), `CSIVersion() *semver.Version` (the `--csi-version` passed in `Options`, possibly nil)
and `HasNodeCapability(name string) bool` (true when the resolved node RPC capability list,
configured or default, contains the enum value named `name`; unknown names are false). None of
them modifies `Base`.

#### Scenario: Configured node capabilities
- **WHEN** `service.node.capabilities.rpc` is `[STAGE_UNSTAGE_VOLUME, VOLUME_MOUNT_GROUP]`
- **THEN** `HasNodeCapability("VOLUME_MOUNT_GROUP")` is true and `HasNodeCapability("VOLUME_CONDITION")` is false

#### Scenario: Default node capabilities
- **WHEN** the config has no `service` key and `NodeDefaults` is `{Always: [STAGE_UNSTAGE_VOLUME, GET_VOLUME_STATS], Gates: [{">=1.5.0", [SINGLE_NODE_MULTI_WRITER]}]}` with `--csi-version` 1.5.0
- **THEN** `HasNodeCapability("SINGLE_NODE_MULTI_WRITER")` is true and `HasNodeCapability("VOLUME_MOUNT_GROUP")` is false

#### Scenario: Unknown name
- **WHEN** `HasNodeCapability("NOT_A_CAPABILITY")` is called
- **THEN** it returns false

#### Scenario: Version and config
- **WHEN** `Base` was built with `CSIVersion` 1.5.0 and config `c`
- **THEN** `CSIVersion().String()` is `1.5.0` and `Config()` is `c`
