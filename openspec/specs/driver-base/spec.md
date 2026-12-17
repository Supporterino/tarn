# driver-base Specification

## Purpose

TBD - created by archiving change port-driver-base. Update Purpose after archive.

## Requirements

### Requirement: Base construction

`base.New(cfg *config.Config, o Options) (*Base, error)` SHALL build a `*Base` that embeds the
request-02 `*Identity` (from `o.Identity`) and keeps the config and the injected dependencies
of `o` (CSI semver and name, env lookup, hostname, logger, renderer, PV finder, volume context
cache). There is no package-level mutable state. An invalid capability or `csi.access_modes`
list is a construction error. Ported from `src/driver/index.js` `constructor`.

#### Scenario: Identity reused
- **WHEN** `New` gets `o.Identity{Name: "org.democratic-csi.nfs", Version: "0.1.0"}` and an empty config
- **THEN** `GetPluginInfo` on the `Base` returns name `org.democratic-csi.nfs` and vendor version `0.1.0`

#### Scenario: Invalid capability name
- **WHEN** the config has `service.controller.capabilities.rpc: [NOT_A_CAP]`
- **THEN** `New` fails with an error that contains `NOT_A_CAP` and `service.controller.capabilities.rpc`

#### Scenario: Invalid access mode list
- **WHEN** the config has `csi.access_modes: "SINGLE_NODE_WRITER"` (a string, not a list)
- **THEN** `New` fails with an error that contains `csi.access_modes`

### Requirement: Capability defaults gated by CSI version

`base.GatedCapabilities{Always []string; Gates []Gate}`, with
`Gate{Constraint string; Add []string}`, SHALL resolve for a CSI semver to `Always` followed by
the `Add` lists of the gates whose constraint holds, in declaration order. Ported from the
`semver.satisfies(this.ctx.csiVersion, …)` blocks in `src/driver/controller-zfs/index.js`.

#### Scenario: Gates applied in order
- **WHEN** `{Always: [A], Gates: [{">=1.3.0", [B]}, {">=1.5.0", [C]}]}` is resolved for `1.2.0`, `1.3.0`, `1.5.0` and `1.9.0`
- **THEN** the results are `[A]`, `[A B]`, `[A B C]` and `[A B C]`

### Requirement: Gate constraint syntax

Gate constraints SHALL use npm semver syntax (`>=1.3.0`), checked with
`Masterminds/semver/v3`. Resolving with an unparsable constraint MUST return an error.

#### Scenario: Bad constraint
- **WHEN** a gate has the constraint `>>1`
- **THEN** resolving returns an error that names `>>1`

### Requirement: Controller capabilities

`ControllerGetCapabilities` SHALL advertise one RPC capability per name, in order:

- `service.controller.capabilities.rpc` when it is a list;
- the driver's `Options.ControllerDefaults` resolved for `--csi-version` when the key is missing;
- `UNKNOWN` when the key is present but null.

An empty list advertises nothing. Ported from `src/driver/index.js` `ControllerGetCapabilities`
and the constructors' `"rpc" in …` checks.

#### Scenario: Configured list
- **WHEN** the config has `service.controller.capabilities.rpc: [CREATE_DELETE_VOLUME, EXPAND_VOLUME]`
- **THEN** the response has exactly the RPC types `CREATE_DELETE_VOLUME` and `EXPAND_VOLUME`, in that order, for every CSI version

#### Scenario: Null list
- **WHEN** the config has `service.controller.capabilities.rpc:` with no value
- **THEN** the response has exactly the RPC type `UNKNOWN`

#### Scenario: Empty list
- **WHEN** the config has `service.controller.capabilities.rpc: []`
- **THEN** the response has no capabilities

### Requirement: Node capabilities

`NodeGetCapabilities` SHALL follow the same rules as the controller capabilities, with
`service.node.capabilities.rpc` and `Options.NodeDefaults`, and the node RPC enum. Ported from
`src/driver/index.js` `NodeGetCapabilities`.

#### Scenario: Node defaults
- **WHEN** the config has no `service` key and `NodeDefaults` is `{Always: [STAGE_UNSTAGE_VOLUME, GET_VOLUME_STATS], Gates: [{">=1.5.0", [SINGLE_NODE_MULTI_WRITER]}]}` with `--csi-version` 1.5.0
- **THEN** the response has `STAGE_UNSTAGE_VOLUME`, `GET_VOLUME_STATS`, `SINGLE_NODE_MULTI_WRITER`

### Requirement: Capability gating matches upstream defaults

With the controller-zfs filesystem defaults (`src/driver/controller-zfs/index.js` constructor)
as `ControllerDefaults` and `NodeDefaults`, and no `service` key in the config, the advertised
lists SHALL differ by `--csi-version` exactly as upstream's do.

#### Scenario: Controller gating table
- **WHEN** `ControllerDefaults` = `{Always: [CREATE_DELETE_VOLUME, LIST_VOLUMES, GET_CAPACITY, CREATE_DELETE_SNAPSHOT, LIST_SNAPSHOTS, CLONE_VOLUME, EXPAND_VOLUME], Gates: [{">=1.3.0", [GET_VOLUME]}, {">=1.5.0", [SINGLE_NODE_MULTI_WRITER]}]}` and `ControllerGetCapabilities` is called for 1.2.0, 1.3.0 and 1.5.0
- **THEN** 1.2.0 gives the 7 `Always` names, 1.3.0 adds `GET_VOLUME`, and 1.5.0 adds `GET_VOLUME` then `SINGLE_NODE_MULTI_WRITER`

#### Scenario: Node gating table
- **WHEN** `NodeDefaults` = `{Always: [STAGE_UNSTAGE_VOLUME, GET_VOLUME_STATS], Gates: [{">=1.5.0", [SINGLE_NODE_MULTI_WRITER]}]}` and `NodeGetCapabilities` is called for 1.2.0, 1.3.0 and 1.5.0
- **THEN** 1.2.0 and 1.3.0 give the 2 names, and 1.5.0 adds `SINGLE_NODE_MULTI_WRITER`

### Requirement: Node info

`NodeGetInfo` SHALL return `node_id` = the value of `CSI_NODE_ID` from the injected env lookup
when non-empty, else the injected hostname function's result (default `os.Hostname`), with
`max_volumes_per_node` 0 and no topology. A hostname error is returned wrapped. Ported from
`src/driver/index.js` `NodeGetInfo`.

#### Scenario: CSI_NODE_ID wins
- **WHEN** the env has `CSI_NODE_ID=node-a` and the hostname is `host-b`
- **THEN** the response has `node_id` `node-a` and `max_volumes_per_node` 0

#### Scenario: Hostname fallback
- **WHEN** `CSI_NODE_ID` is unset or empty and the hostname is `host-b`
- **THEN** `node_id` is `host-b`

### Requirement: Parameter normalisation prefixes

`(*Base).NormalizedParameters(params, driver, instanceID)` SHALL return a new map: `params`
without keys starting with `democratic-csi.org/`, plus, for each such key, its suffix after
every matching prefix of `democratic-csi.org/<instanceID>/`, `democratic-csi.org/<driver>/` and
`democratic-csi.org/`. Empty `driver`/`instanceID` default to `cfg.Driver()`/`cfg.InstanceID()`;
a still-empty value disables its prefix. Ported from `src/driver/index.js`
`getNormalizedParameters`.

#### Scenario: Instance key leaves the extra key
- **WHEN** instance `inst1`, driver `zfs-generic-nfs`, params `{"democratic-csi.org/inst1/k": "1", "fsType": "ext4"}`
- **THEN** the result is `{"k": "1", "inst1/k": "1", "fsType": "ext4"}`

#### Scenario: Driver and base keys
- **WHEN** params `{"democratic-csi.org/zfs-generic-nfs/a": "x", "democratic-csi.org/b": "y"}`, driver `zfs-generic-nfs`, no instance id
- **THEN** the result is `{"a": "x", "zfs-generic-nfs/a": "x", "b": "y"}`

#### Scenario: Key matching instance and driver prefixes
- **WHEN** instance id `nfs1` and driver `nfs1` (equal), params `{"democratic-csi.org/nfs1/k": "v"}`
- **THEN** the result is `{"k": "v", "nfs1/k": "v"}`

#### Scenario: Input not modified
- **WHEN** `NormalizedParameters` runs on a map
- **THEN** the caller's map is unchanged

### Requirement: Parameter normalisation precedence

When several keys normalise to the same name, the value from the most specific prefix SHALL
win: `<instanceID>/` over `<driver>/` over the bare `democratic-csi.org/` prefix over an
unprefixed key. This makes upstream's map-order-dependent result deterministic.
`NormalizedParameterValue(params, key, driver, instanceID) (string, bool)` reads one key of the
result. Ported from `src/driver/index.js` `getNormalizedParameterValue`.

#### Scenario: Most specific wins
- **WHEN** instance `inst1`, driver `nfs-client`, params `{"k": "0", "democratic-csi.org/k": "1", "democratic-csi.org/nfs-client/k": "2", "democratic-csi.org/inst1/k": "3"}`
- **THEN** `NormalizedParameterValue(params, "k", "", "")` returns `"3", true`, also when repeated 100 times

#### Scenario: Prefixed beats plain
- **WHEN** params `{"k": "0", "democratic-csi.org/k": "1"}`
- **THEN** `k` is `"1"`

### Requirement: Merged driver options

`(*Base).MergedOptions(overlays []map[string]any) *config.Config` SHALL return a deep clone of
the config. For each overlay in order, if it has the path `zfs.zvolBlocksize` (even with a null
value), that value is set at `zfs.zvolBlocksize` in the clone. No other key is applied, and the
loaded config MUST NOT change; this deliberately fixes upstream's leak. Ported from
`getMergedDriverOptions`.

#### Scenario: Allow-listed key applied
- **WHEN** the config has `zfs: {zvolBlocksize: 16K, datasetParentName: tank/k8s}` and overlays are `[{zfs: {zvolBlocksize: 32K, datasetParentName: evil}}, {}]`
- **THEN** the result has `zfs.zvolBlocksize` `32K` and `zfs.datasetParentName` `tank/k8s`

#### Scenario: Last overlay wins
- **WHEN** overlays are `[{zfs: {zvolBlocksize: 32K}}, {zfs: {zvolBlocksize: 64K}}]`
- **THEN** the result has `zfs.zvolBlocksize` `64K`

#### Scenario: Base config untouched
- **WHEN** `MergedOptions([{zfs: {zvolBlocksize: 32K}}])` runs, and then `MergedOptions(nil)`
- **THEN** the second result and the original config still have `zfs.zvolBlocksize` `16K`

#### Scenario: Missing zfs section created
- **WHEN** the config has no `zfs` key and the overlay is `{zfs: {zvolBlocksize: 8K}}`
- **THEN** the result has `zfs.zvolBlocksize` `8K`

### Requirement: Volume id from the config

`(*Base).VolumeID(name string, params map[string]string) (string, error)` SHALL call
`volumeid.FromName` with `IDTemplate` = `_private.csi.volume.idTemplate`, `HashStrategy` =
`_private.csi.volume.idHash.strategy` (missing, null or `""` → unset) and the base's renderer.
It reads them on every call. A non-string, non-null value is a plain error naming the key,
which becomes `Internal`, as upstream's TypeError does. Ported from `src/driver/index.js`
`getVolumeIdFromCall`.

#### Scenario: Config template and hash
- **WHEN** the config has `_private: {csi: {volume: {idTemplate: "{{ name }}", idHash: {strategy: MD5}}}}` and `VolumeID("a", nil)` is called
- **THEN** the result is `0cc175b9c0f1b6a831c399e269772661`

#### Scenario: No private settings
- **WHEN** the config has no `_private` key and `VolumeID("pvc-1", nil)` is called
- **THEN** the result is `pvc-1`

#### Scenario: Non-string template
- **WHEN** the config has `_private.csi.volume.idTemplate: 123`
- **THEN** `VolumeID` returns a non-status error that contains `_private.csi.volume.idTemplate`

### Requirement: Mount flag value

`base.GetMountFlagValue(flags []string, flag string) (string, bool)` SHALL scan `flags` from the
last to the first. For the first entry that starts with `<flag>=`, it returns the text between
the first and the second `=` (empty when there is none) and true. With no match it returns
`"", false`. Ported from `src/driver/index.js` `getMountFlagValue`.

#### Scenario: Last occurrence wins
- **WHEN** flags are `["username=a", "noatime", "username=b"]` and flag is `username`
- **THEN** the result is `"b", true`

#### Scenario: Value truncated at second equals sign
- **WHEN** flags are `["password=p=q"]` and flag is `password`
- **THEN** the result is `"p", true`

#### Scenario: Empty and absent values
- **WHEN** flags are `["username="]`, then `["usernamex=1", "noatime"]`, with flag `username`
- **THEN** the results are `"", true` and `"", false`

### Requirement: Access modes

`(*Base).AccessModes(cap *csi.VolumeCapability, defaults []string) []string` SHALL return the
`csi.access_modes` list from the config, as is, when it is set and not null. Otherwise it returns
a copy of `defaults`, with `MULTI_NODE_MULTI_WRITER` appended when `cap` has block access and
the list lacks it. Ported from `getAccessModes` in `src/driver/controller-zfs/index.js` and
`src/driver/freenas/api.js` (upstream 1.8.2 block rule).

#### Scenario: Block adds multi-writer
- **WHEN** no `csi.access_modes` is set, defaults are the zfs volume list (without `MULTI_NODE_MULTI_WRITER`) and the capability has block access
- **THEN** the result is the defaults followed by `MULTI_NODE_MULTI_WRITER`

#### Scenario: Mount unchanged
- **WHEN** the same defaults are used with mount access
- **THEN** the result equals the defaults

#### Scenario: Override has no block rule
- **WHEN** the config has `csi.access_modes: [SINGLE_NODE_WRITER]` and the capability has block access
- **THEN** the result is exactly `[SINGLE_NODE_WRITER]`

### Requirement: Capability assertion

`(*Base).AssertCapabilities(caps []*csi.VolumeCapability, r CapabilityRules) (bool, string)`
SHALL check each capability in order and stop at the first failure. It returns `true, ""` when
all pass. `CapabilityRules{AllowBlock bool; FsTypes []string; AccessModes []string}` selects
upstream's filesystem-style (`AllowBlock` false) or volume-style checks. Ported from
`assertCapabilities` in `src/driver/controller-zfs/index.js` and
`src/driver/controller-client-common/index.js`.

#### Scenario: All valid
- **WHEN** `AllowBlock` false, `FsTypes [nfs]`, zfs filesystem access modes, and one mount capability with fs_type `nfs` and mode `MULTI_NODE_MULTI_WRITER`
- **THEN** the result is `true, ""`

#### Scenario: Empty fs_type allowed
- **WHEN** the mount capability has an empty fs_type
- **THEN** the fs_type check passes

### Requirement: Capability assertion messages

On failure the message SHALL be upstream's text:

- with `AllowBlock` false, a non-mount capability → `invalid access_type <block|undefined>`;
- a mount capability with a non-empty fs_type outside `FsTypes` → `invalid fs_type <fs>`;
- a mode outside `AccessModes(cap, r.AccessModes)` → `invalid access_mode, <MODE>` (nil
  access_mode reads as `UNKNOWN`).

With `AllowBlock` true, block capabilities skip the fs_type check.

#### Scenario: Block rejected filesystem-style
- **WHEN** `AllowBlock` false and the capability has block access
- **THEN** the result is `false, "invalid access_type block"`

#### Scenario: Bad fs_type
- **WHEN** the mount capability has fs_type `ext4` and `FsTypes` is `[nfs]`
- **THEN** the result is `false, "invalid fs_type ext4"`

#### Scenario: Bad access mode
- **WHEN** `AllowBlock` true, access modes are the zfs volume list, and a mount capability has mode `MULTI_NODE_MULTI_WRITER`
- **THEN** the result is `false, "invalid access_mode, MULTI_NODE_MULTI_WRITER"`

#### Scenario: Block multi-writer allowed volume-style
- **WHEN** the same rules get a block capability with mode `MULTI_NODE_MULTI_WRITER`
- **THEN** the result is `true, ""`

#### Scenario: First failure reported
- **WHEN** the first capability has a bad fs_type and the second a bad mode
- **THEN** the message is the fs_type message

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
