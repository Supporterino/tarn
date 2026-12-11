## ADDED Requirements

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
