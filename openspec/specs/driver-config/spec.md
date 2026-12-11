# driver-config Specification

## Purpose

TBD - created by archiving change add-cli-config-logging. Update Purpose after archive.

## Requirements

### Requirement: Load the driver YAML

`config.Load(path string, getenv func(string) string)` SHALL parse the file at `path` as one
YAML document with YAML 1.2 core-schema semantics, as js-yaml 4 does. The result MUST be kept
as a raw tree of `map[string]any`, `[]any` and scalars, with string map keys. YAML merge keys
(`<<`) MUST be applied. Ported from `bin/democratic-csi` (`configParser`, `yaml.load`).

#### Scenario: YAML 1.2 booleans
- **WHEN** a config contains `a: yes`, `b: no`, `c: on`, `d: off`, `e: true`
- **THEN** `Get("a")`…`Get("d")` return the strings `yes`, `no`, `on`, `off` and `Get("e")` returns the bool `true`

#### Scenario: Merge keys
- **WHEN** a config contains `base: &b {x: 1}` and `derived: {<<: *b, y: 2}`
- **THEN** `Get("derived.x")` is int64 1 and `Get("derived.y")` is int64 2

### Requirement: Unknown keys are kept

`Load` SHALL keep unknown keys in the tree and never fail because of them
(`docs/compatibility.md` §2).

#### Scenario: Unknown keys kept
- **WHEN** a config contains `driver: nfs-client` and `someOtherDriverSection: {x: 1}`
- **THEN** `Load` succeeds and `Get("someOtherDriverSection.x")` returns 1

### Requirement: Load errors

`Load` SHALL return an error containing `failed parsing config file: <path>` in these cases: the
file is missing or unreadable, the YAML is invalid, the document is empty, or the top-level
value is not a mapping. Ported from `bin/democratic-csi` (`configParser` catch).

#### Scenario: Missing file
- **WHEN** `Load` is called with a path that does not exist
- **THEN** it returns an error containing `failed parsing config file: <path>`

#### Scenario: Not a mapping
- **WHEN** the file contains only `- a` (a sequence) or is empty
- **THEN** `Load` returns an error containing `failed parsing config file: <path>`

### Requirement: expandenv of string values

`Load` SHALL replace each match of `\$\{?[a-zA-Z_]+[a-zA-Z0-9_]*\}?` in every string value, at
any depth, with `getenv(name)`. `name` is the match with each character outside `[A-Za-z0-9_]`
removed, and an unset variable gives `""`. Map keys and non-string scalars MUST NOT change.
Ported from `src/utils/general.js` `expandenv` (via `bin/democratic-csi` `traverse`).

#### Scenario: Map keys are not expanded
- **WHEN** a config contains the key `$HOST` with the value `$HOST` and `HOST=h`
- **THEN** `Get("$HOST")` returns `h`, and the key is still `$HOST`

#### Scenario: Nested strings in sequences
- **WHEN** a config contains `list: ["${PORT}", {inner: "${FLAG}"}]` with `PORT=443` and `FLAG=true`
- **THEN** `Get("list.0")` is int64 443 and `Get("list.1.inner")` is bool true

#### Scenario: Non-string scalars untouched
- **WHEN** a config contains `port: 443` and `ratio: 1.5` as YAML numbers
- **THEN** `Get("port")` is int64 443 and `Get("ratio")` is float64 1.5

### Requirement: JSON coercion of expanded strings

`Load` SHALL run each expanded string through ECMAScript `JSON.parse` semantics, allowing
surrounding JSON whitespace. On success the parsed value replaces the string; otherwise the
expanded string is kept. Ported from `bin/democratic-csi` (`JSON.parse` in the traverse loop).

#### Scenario: Golden vectors
- **WHEN** each `input` of `internal/config/testdata/expandenv-golden.json` is loaded as a string value, with the file's `env` served by `getenv`
- **THEN** the resulting value equals the vector's `value` in both value and type, after number normalisation

#### Scenario: Notable golden cases
- **WHEN** the golden inputs `${PORT}`, `1e3`, ` 42 `, `${FLAG}`, `null`, `007`, `0x10`, `"quoted"`, `pa$word` and `$HOST}` are loaded
- **THEN** they become int64 443, int64 1000, int64 42, bool true, nil, `007`, `0x10`, `quoted`, `pa` and `truenas.local`

### Requirement: Number normalisation

Every number in the tree, whether it came from YAML or from JSON coercion, SHALL be an `int64`
when integral and in range, and a `float64` otherwise. JavaScript has one number type, so
consumers must see one representation.

#### Scenario: Same value from YAML and from JSON
- **WHEN** a config contains `a: 443` and `b: "443"`
- **THEN** `Get("a")` and `Get("b")` both return int64 443

### Requirement: Path lookup

`Get(path string) (any, bool)` SHALL resolve paths with lodash `_.get` semantics. Paths split on
`.`, and the segments `[N]` and plain `N` index sequences. When the whole path is a key of the
top-level map, that key is used as is. Ported from the lodash `_.get` reads throughout upstream
(for example `src/driver/index.js`).

#### Scenario: Nested and indexed paths
- **WHEN** a config contains `zfs: {datasetParentName: tank/k8s}` and `items: [{name: a}]`
- **THEN** `Get("zfs.datasetParentName")` returns `tank/k8s, true`, and `Get("items[0].name")` and `Get("items.0.name")` both return `a, true`

#### Scenario: Top-level dotted key
- **WHEN** a config has the top-level key `a.b` with value `1` and no key `a`
- **THEN** `Get("a.b")` returns int64 1, true

#### Scenario: Private keys
- **WHEN** a config contains `_private: {csi: {volume: {idTemplate: "{{ name }}"}}}`
- **THEN** `Get("_private.csi.volume.idTemplate")` returns `{{ name }}, true`

### Requirement: Missing paths and typed getters

`Get` SHALL return `nil, false` for a missing key, an out-of-range index or traversal through a
scalar, and `nil, true` for a present `null`. `GetString`, `GetBool` and `GetInt` MUST return
the zero value and `false` when the path is missing or the value has another type. `GetInt`
accepts int64 and integral float64 values.

#### Scenario: Missing and wrong type
- **WHEN** `GetString("zfs.missing")` and `GetInt("zfs.datasetParentName")` are called on a config with `zfs: {datasetParentName: tank/k8s}`
- **THEN** both return the zero value and `false`

#### Scenario: Present null
- **WHEN** a config contains `a: null`
- **THEN** `Get("a")` returns `nil, true` and `Get("a.b")` returns `nil, false`

### Requirement: Typed section decoding

`Decode(path string, into any) error` SHALL decode the subtree at `path` into `into` with JSON
field-name semantics (struct `json` tags) and ignore unknown fields. When the path is missing,
it MUST leave `into` unchanged and return nil. A type mismatch MUST return an error that names
the path.

#### Scenario: Decode a section
- **WHEN** `Decode("zfs", &s)` runs, where `s` has `DatasetParentName string \`json:"datasetParentName"\``, and the config has `zfs: {datasetParentName: tank/k8s, other: 1}`
- **THEN** `s.DatasetParentName` is `tank/k8s` and the error is nil

#### Scenario: Missing section
- **WHEN** `Decode("nfs", &s)` runs on a config without `nfs`, with `s` pre-filled
- **THEN** `s` is unchanged and the error is nil

#### Scenario: Type mismatch
- **WHEN** `Decode("zfs", &s)` runs and `zfs` is the string `x`
- **THEN** the error message contains `zfs`

### Requirement: Driver and instance id

`Driver()` SHALL return the top-level `driver` string, or `""` when it is missing or not a
string. `InstanceID()` SHALL return the top-level `instance_id` formatted as JavaScript
`String()` would format it, or `""` when it is missing or null. Ported from
`bin/democratic-csi` (`options.driver`) and `src/driver/index.js` (`instance_id` reads).

#### Scenario: Driver and coerced instance id
- **WHEN** a config contains `driver: zfs-generic-nfs` and `instance_id: "1"`
- **THEN** `Driver()` is `zfs-generic-nfs` and `InstanceID()` is `1`

#### Scenario: Missing keys
- **WHEN** a config contains neither key
- **THEN** both accessors return the empty string

### Requirement: Real path of the config file

`Path()` SHALL return the real path of the loaded file, with symlinks resolved. When resolution
fails, it MUST return the path given to `Load`. Ported from `bin/democratic-csi`
(`fs.realpathSync` with fallback).

#### Scenario: Symlinked config
- **WHEN** `Load` is given a symlink in `t.TempDir()` that points to `real.yaml`
- **THEN** `Path()` returns the absolute resolved path of `real.yaml`

### Requirement: Upstream config corpus

Every `reference/democratic-csi/examples/*.yaml` and `reference/democratic-csi/ci/configs/**/*.yaml`
SHALL load with an empty environment, and `Driver()` MUST equal the file's top-level `driver`
key read with a plain YAML decode. `*.yaml.txt` files are not part of the corpus. The test MUST
fail if the corpus is empty (`docs/compatibility.md` §2).

#### Scenario: Every upstream config loads
- **WHEN** the corpus test loads each file
- **THEN** each load succeeds and `Driver()` equals that file's `driver` value

### Requirement: Config clone

`(*Config).Clone() *Config` SHALL return a config with the same path, driver and a deep copy of
the tree (maps and slices copied recursively). Changes to the clone MUST NOT be visible in the
original, and the reverse. It supports `getMergedDriverOptions` without upstream's shallow-copy
side effect (`src/driver/index.js`).

#### Scenario: Independent copies
- **WHEN** a config with `zfs: {zvolBlocksize: 16K}` and `list: [a]` is cloned, and the clone gets `Set("zfs.zvolBlocksize", "32K")` and element 0 of the clone's `list` slice (from `Get`) is overwritten with `b`
- **THEN** the original still returns `16K` and `[a]`, the clone returns `32K` and `[b]`, and both return the same `Path()` and `Driver()`

### Requirement: Config set

`(*Config).Set(path string, v any) error` SHALL set the value at a dotted path like lodash
`_.set` for map segments. Missing or non-map intermediate values are replaced by new maps.
Index segments are not supported: a path containing `[` returns an error naming the path and
changes nothing.

#### Scenario: Index path rejected
- **WHEN** `Set("a[0].b", 1)` runs
- **THEN** it returns an error containing `a[0].b` and the tree is unchanged

#### Scenario: Creates intermediate maps
- **WHEN** `Set("zfs.zvolBlocksize", "8K")` runs on a config without `zfs`
- **THEN** `Get("zfs.zvolBlocksize")` returns `8K, true` and `Get("zfs")` is a map

#### Scenario: Null value
- **WHEN** `Set("zfs.zvolBlocksize", nil)` runs
- **THEN** `Get("zfs.zvolBlocksize")` returns `nil, true`
