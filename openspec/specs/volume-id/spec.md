# volume-id Specification

## Purpose

TBD - created by archiving change port-driver-base. Update Purpose after archive.

## Requirements

### Requirement: Hash strategies

`volumeid.Hash(strategy, s string) (string, error)` SHALL hash the UTF-8 bytes of `s`. The
strategy is matched case-insensitively: `md5` gives lowercase hex; `crc8` (npm `crc` 4.3.2
`crc8`), `crc16` (npm `crc` 4.3.2 `crc16`, CRC-16/ARC) and `crc32` (`hash/crc32` IEEE) give the
unsigned checksum as a decimal string. CRC-8 and CRC-16 are implemented in the package. Ported
from `src/utils/general.js` `md5`, `crc8`, `crc16`, `crc32`.

#### Scenario: Golden vectors
- **WHEN** `Hash` runs for each vector in `internal/volumeid/testdata/upstream-golden.json` with each of `md5`, `crc8`, `crc16`, `crc32`
- **THEN** each result equals the vector's value, for example `pvc-8f1b2c3d-4e5f-4a6b-9c7d-0e1f2a3b4c5d` → md5 `2ffdaecb4e86d2588da8b2d245a58d29`, crc8 `19`, crc16 `64084`, crc32 `510418227`

#### Scenario: Empty and non-ASCII input
- **WHEN** `Hash` runs on `""` and on `ünïcødé-volume`
- **THEN** `""` gives crc8 `0`, crc16 `0`, crc32 `0`, md5 `d41d8cd98f00b204e9800998ecf8427e`, and `ünïcødé-volume` gives crc8 `216`, crc16 `18957`, crc32 `543245592`

#### Scenario: Case-insensitive strategy
- **WHEN** `Hash("MD5", "a")` and `Hash("Crc32", "a")` run
- **THEN** they return `0cc175b9c0f1b6a831c399e269772661` and `3904355907`

#### Scenario: Unknown strategy
- **WHEN** `Hash("Sha1", "a")` runs
- **THEN** it returns `status.Error(codes.InvalidArgument, "unkown hash strategy: Sha1")`, keeping upstream's spelling and the original case

### Requirement: Volume id length

`volumeid.Validate(id string) error` SHALL first check the length in UTF-16 code units, as
JavaScript's `String.length` counts. More than 128 → InvalidArgument
`generated volume_id '<id>' is too large`; fewer than 1 → InvalidArgument
`generated volume_id '<id>' is too small`. Ported from `src/driver/index.js`
`getVolumeIdFromCall`.

#### Scenario: Too large
- **WHEN** `Validate` gets 129 × `a`
- **THEN** the error is InvalidArgument `generated volume_id 'aaa…a' is too large` (the full id)

#### Scenario: UTF-16 length
- **WHEN** `Validate` gets 64 × `ü` (128 UTF-16 units, 256 bytes)
- **THEN** the error is the invalid-characters error, not too large

#### Scenario: Too small
- **WHEN** `Validate` gets `""`
- **THEN** the error is InvalidArgument `generated volume_id '' is too small`

#### Scenario: Valid id
- **WHEN** `Validate` gets `pvc-1_a`
- **THEN** it returns nil

### Requirement: Volume id characters

After the length checks, `Validate` SHALL reject any character outside `[A-Za-z0-9_-]` with
InvalidArgument `generated volume_id '<id>' contains invalid characters: '<chars>'`. Then it
rejects a non-alphanumeric first character with InvalidArgument
`generated volume_id '<id>' must begin with alphanumeric character`. Ported from
`src/driver/index.js` `getVolumeIdFromCall`.

#### Scenario: Valid characters
- **WHEN** `Validate` gets `A9_-x`
- **THEN** it returns nil

### Requirement: Invalid character list

The `<chars>` list SHALL name each offending character once, in order of first occurrence,
concatenated without separators (upstream `String.prototype.concat(...new Set(...))`).
Characters are code points, so a multi-byte character appears whole.

#### Scenario: De-duplicated list
- **WHEN** `Validate` gets `ns.name-[1].x[2]`
- **THEN** the error is InvalidArgument `generated volume_id 'ns.name-[1].x[2]' contains invalid characters: '.[]'`

#### Scenario: Non-ASCII characters
- **WHEN** `Validate` gets `ünïcødé-volume`
- **THEN** the message ends with `contains invalid characters: 'üïøé'`

#### Scenario: Leading non-alphanumeric
- **WHEN** `Validate` gets `_abc` and `-abc`
- **THEN** both get InvalidArgument `generated volume_id '<id>' must begin with alphanumeric character`

### Requirement: Volume id from name

`volumeid.FromName(name, params, opts Options) (string, error)` SHALL, in order: reject an empty
name (InvalidArgument `volume name is required`); render a non-empty `opts.IDTemplate` with
`opts.Renderer` and `{name, parameters}`, where an empty result is InvalidArgument
`generated volume_id is empty, idTemplate may be invalid`; apply `Hash` for a non-empty
`opts.HashStrategy`; then `Validate`. A render error is wrapped (it becomes `Internal`). Ported
from `getVolumeIdFromCall`.

#### Scenario: Name required
- **WHEN** `FromName("", nil, Options{})` runs
- **THEN** the error is InvalidArgument `volume name is required`

#### Scenario: Plain name
- **WHEN** `FromName("pvc-8f1b2c3d-4e5f-4a6b-9c7d-0e1f2a3b4c5d", nil, Options{})` runs
- **THEN** it returns the name unchanged

#### Scenario: Template then hash
- **WHEN** `FromName("pvc-1", {"csi.storage.k8s.io/pvc/namespace":"db","csi.storage.k8s.io/pvc/name":"data-postgres-0"}, {IDTemplate: "{{ parameters.[csi.storage.k8s.io/pvc/namespace] }}-{{ parameters.[csi.storage.k8s.io/pvc/name] }}", HashStrategy: "crc32"})` runs
- **THEN** it returns `Hash("crc32", "db-data-postgres-0")`

#### Scenario: Empty template result
- **WHEN** `FromName("pvc-1", nil, {IDTemplate: "{{ parameters.missing }}"})` runs
- **THEN** the error is InvalidArgument `generated volume_id is empty, idTemplate may be invalid`

#### Scenario: Template produces invalid characters
- **WHEN** `FromName("pvc-1", {"csi.storage.k8s.io/pvc/namespace":"db"}, {IDTemplate: "{{ parameters.[csi.storage.k8s.io/pvc/namespace] }}/{{ name }}"})` runs
- **THEN** the error is InvalidArgument `generated volume_id 'db/pvc-1' contains invalid characters: '/'`

#### Scenario: Hash rescues an invalid name
- **WHEN** `FromName("ns-name-[1]", nil, {HashStrategy: "md5"})` runs
- **THEN** it returns `b9cb2177fc3ee07dbfd3f8021fd2e706`
