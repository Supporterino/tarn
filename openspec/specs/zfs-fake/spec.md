# zfs-fake Specification

## Purpose

TBD - created by archiving change add-zfs-cli-client. Update Purpose after archive.

## Requirements

### Requirement: In-memory ZFS construction

`zfstest.New(o Options, pools ...Pool) *ZFS` SHALL return a concurrency-safe in-memory ZFS that implements `zfs.API`. `Pool{Name string; Size int64}` creates the pool and its root filesystem. `Options{Idempotent bool; Now func() time.Time}` sets the same tolerance as `zfs.Options.Idempotent`, using `zfs.IdempotentTolerates`, and the clock for `creation` (default `time.Now`). It runs no commands and starts no goroutines.

#### Scenario: Root dataset exists

- **WHEN** `New(Options{}, Pool{Name: "tank", Size: 10 << 30})` is listed with `List(ctx, "tank", []string{"name", "type"}, ListOptions{})`
- **THEN** the result has one row `tank`, `filesystem`

#### Scenario: Concurrent use

- **WHEN** 20 goroutines create distinct filesystems under `tank` under `-race`
- **THEN** all 20 exist afterwards and the race detector reports nothing

### Requirement: Errors look like real ZFS

Every failure SHALL be a `*zfs.Error` whose `Op` names the operation, whose `Err` is a `*command.ExitError` with exit code 1 and the stderr text real OpenZFS prints, and whose `Kind` is `zfs.Classify` of that text. Callers therefore branch the same way against the fake and the real client.

#### Scenario: Missing dataset

- **WHEN** `Get(ctx, "tank/nope", nil, GetOptions{})` runs
- **THEN** the error text is `cannot open 'tank/nope': dataset does not exist (exit code 1)` and `errors.Is(err, zfs.ErrNotExist)` is true

### Requirement: Create filesystems and volumes

`Create` SHALL add a filesystem, or a volume when `Size > 0`, with the given properties. A missing parent SHALL fail with `cannot create '<n>': parent does not exist` unless `Parents` is set, which creates the missing filesystems. An existing name SHALL fail with `cannot create '<n>': dataset already exists`. A volume that is not sparse and is larger than the pool's free space SHALL fail with `cannot create '<n>': out of space`.

#### Scenario: Parents

- **WHEN** `Create(ctx, "tank/a/b/c", CreateOptions{Parents: true})` runs on an empty pool
- **THEN** `tank/a`, `tank/a/b` and `tank/a/b/c` exist as filesystems

#### Scenario: Existing dataset

- **WHEN** `tank/a` exists and a non-idempotent fake runs `Create(ctx, "tank/a", CreateOptions{})`
- **THEN** `errors.Is(err, zfs.ErrExists)` is true; with `Idempotent: true` the call returns nil

#### Scenario: Volume larger than the pool

- **WHEN** a 1 GiB pool gets `Create(ctx, "tank/v", CreateOptions{Size: 2 << 30})`
- **THEN** the call fails with stderr containing `out of space`; with `Sparse: true` it succeeds

### Requirement: Space accounting

Each dataset SHALL report `used`, `available`, `referenced`, `volsize`, `refreservation`, `refquota`, `quota` and `creation`. A volume's `refreservation` is its `volsize` unless it is sparse or the property was set (`0` or `none` means none). `used` is the larger of `refreservation` and `referenced`, plus the `used` of children and snapshots. `available` is pool free space, capped by `refquota` and ancestor `quota`. `SetReferenced(name, n)` simulates written data.

#### Scenario: Thick and thin volumes

- **WHEN** a 10 GiB pool has a 1 GiB thick volume `tank/v1` and a 1 GiB volume `tank/v2` created with `refreservation=0`
- **THEN** `tank` reports `used` 1073741824, `available` 9663676416, and `ZpoolList` reports `allocated` 1073741824 and `free` 9663676416

#### Scenario: Refquota caps available

- **WHEN** filesystem `tank/fs` has `refquota=1048576` and `SetReferenced("tank/fs", 1024)`
- **THEN** `Get` of `available` on `tank/fs` returns 1047552

### Requirement: Snapshots

`Snapshot` SHALL record `<dataset>@<name>` with the dataset's `referenced` value at that time, an increasing creation order and the given properties. A missing dataset SHALL fail with `cannot open '<dataset>': dataset does not exist`. An existing snapshot SHALL fail with `cannot create snapshot '<n>': dataset already exists`. Snapshots report `type` `snapshot`, `used` 0 and `mountpoint` `-`.

#### Scenario: Snapshot of a missing dataset

- **WHEN** `Snapshot(ctx, "tank/nope@s", SnapshotOptions{})` runs
- **THEN** `errors.Is(err, zfs.ErrNotExist)` is true

#### Scenario: Snapshot is listed

- **WHEN** `tank/a@s1` is created and `List(ctx, "tank/a", []string{"name"}, ListOptions{Types: []string{"snapshot"}})` runs
- **THEN** the rows are exactly `[["tank/a@s1"]]`

### Requirement: Clones and origin

`Clone` SHALL create a dataset of the snapshot's type with `origin` set to the snapshot and `referenced` copied from it, and add the clone to the snapshot's `clones` property. A missing snapshot SHALL fail with `dataset does not exist`. An existing target SHALL fail with `dataset already exists`. Non-clones report `origin` `-`.

#### Scenario: Clone records origin

- **WHEN** `Clone(ctx, "tank/a@s", "tank/b", CloneOptions{})` runs
- **THEN** `Get` of `origin` on `tank/b` returns `tank/a@s` and `clones` on `tank/a@s` returns `tank/b`

### Requirement: Promote

`Promote(clone)` SHALL move the origin filesystem's snapshots up to and including the origin snapshot to the clone, keeping their names after `@`. The former origin filesystem becomes a clone of `<clone>@<snap>`, and the clone takes the old origin's `origin`. Clones of moved snapshots follow them. A dataset that is not a clone SHALL fail with `cannot promote '<n>': not a cloned filesystem`.

#### Scenario: Promote swaps the dependency

- **WHEN** `tank/a` has snapshots `s1`, `s2`, `s3`, `tank/b` is cloned from `tank/a@s2`, and `Promote(ctx, "tank/b")` runs
- **THEN** `tank/b@s1` and `tank/b@s2` exist, `tank/a@s3` still exists, `origin` of `tank/a` is `tank/b@s2` and `origin` of `tank/b` is `-`

#### Scenario: Not a clone

- **WHEN** `Promote(ctx, "tank/a")` runs on a dataset without origin
- **THEN** the error text contains `not a cloned filesystem`

### Requirement: Destroy with dependents refused

`Destroy` SHALL fail as real ZFS does. Snapshots or children without `-r`/`-R` give `cannot destroy '<n>': filesystem has children` (`volume has children` for volumes). With `-r`, dependent clones outside the tree give `filesystem has dependent clones`. A snapshot with clones gives `snapshot has dependent clones`. `-R` also destroys the clones. Missing datasets give `dataset does not exist`, missing snapshots `could not find any snapshots to destroy; check snapshot names.`

#### Scenario: Children without recursion

- **WHEN** `tank/a@s` exists and `Destroy(ctx, "tank/a", DestroyOptions{})` runs
- **THEN** `errors.Is(err, zfs.ErrHasChildren)` is true and `tank/a` still exists

#### Scenario: Snapshot with clones

- **WHEN** `tank/b` is a clone of `tank/a@s` and `Destroy(ctx, "tank/a@s", DestroyOptions{})` runs
- **THEN** `errors.Is(err, zfs.ErrHasDependentClones)` is true

#### Scenario: Recursive with outside clones

- **WHEN** `tank/b` is a clone of `tank/a@s` and `Destroy(ctx, "tank/a", DestroyOptions{Recursive: true, Force: true})` runs
- **THEN** `errors.Is(err, zfs.ErrHasDependentClones)` is true and the error text contains `filesystem has dependent clones`

#### Scenario: Dependents flag

- **WHEN** the same tree gets `Destroy(ctx, "tank/a", DestroyOptions{Dependents: true})`
- **THEN** `tank/a`, `tank/a@s` and `tank/b` are gone

### Requirement: Deferred destroy and snapshot ranges

`Defer` on a snapshot with clones SHALL succeed and mark the snapshot. It is removed when its last clone is destroyed. Without clones it is destroyed at once. `<dataset>@%` names all snapshots of the dataset, and of its descendants with `Recursive`.

#### Scenario: Deferred snapshot goes with its last clone

- **WHEN** `tank/b` is a clone of `tank/a@volume-source-for-volume-b`, the snapshot is destroyed with `Defer: true`, then `tank/b` is destroyed
- **THEN** the first call returns nil with the snapshot still listed, and after the second call the snapshot no longer exists

#### Scenario: All snapshots

- **WHEN** `tank/a` has `s1` and `s2` and `Destroy(ctx, "tank/a@%", DestroyOptions{})` runs
- **THEN** both snapshots are gone and `tank/a` remains

### Requirement: Properties, inheritance and list

`Set` SHALL store properties; any name is accepted. `Get` and `List` SHALL report native and user properties. A property not set on a dataset is inherited from the nearest ancestor that sets it, with source `inherited from <ancestor>`. Non-inheritable: `volsize`, `volblocksize`, `refquota`, `refreservation`, `quota`, `reservation`, `origin`. Unset values are `-` with source `-`. `Inherit` removes the local value. `mountpoint` defaults to `/<name>` for filesystems.

#### Scenario: Inherited user property

- **WHEN** `tank` has `democratic-csi:managed_resource=true` set and `tank/a` has nothing set
- **THEN** `Get` on `tank/a` returns value `true` with source `inherited from tank`

#### Scenario: Unset user property

- **WHEN** `Get(ctx, "tank/a", []string{"democratic-csi:csi_volume_name"}, GetOptions{})` runs on a fresh dataset
- **THEN** the value is unset (`-`) and the source is `-`

### Requirement: List selection and order

`List` SHALL honour `Recursive`, `Depth` (descendants up to N levels), `Types` (`filesystem`, `volume`, `snapshot`, `all`), `SortAsc` and `SortDesc` (numeric when both values parse as integers, else byte order). The default order is by name, with snapshots after their dataset in creation order. Without `Recursive`/`Depth` only the named dataset is listed, or with `Types: snapshot` its snapshots. Missing names give `dataset does not exist`.

#### Scenario: Recursive snapshots sorted by creation

- **WHEN** a fake whose `Now` advances one second per call creates `tank/a@s1`, then `tank/b@s2`, and `List(ctx, "tank", []string{"name"}, ListOptions{Recursive: true, Types: []string{"snapshot"}, SortDesc: []string{"creation"}})` runs
- **THEN** the rows are `[["tank/b@s2"], ["tank/a@s1"]]`

### Requirement: Rename, rollback, unmount and other mutations

`Rename` SHALL move a dataset with its descendants and snapshots. It fails with `dataset already exists` for an existing target and `parent does not exist` without `Parents`. `Rollback` to a snapshot that is not the latest SHALL fail with `more recent snapshots or bookmarks exist` unless `Recent` is set, which destroys the newer snapshots. `Unmount` fails with `dataset does not exist` for missing names. `Upgrade` and `Remap` succeed on existing datasets.

#### Scenario: Rollback refused

- **WHEN** `tank/a` has `s1` then `s2` and `Rollback(ctx, "tank/a@s1", RollbackOptions{})` runs
- **THEN** the error text contains `more recent snapshots or bookmarks exist`; with `Recent: true` it succeeds and `tank/a@s2` is gone

#### Scenario: Rename moves snapshots

- **WHEN** `tank/a@s` exists and `Rename(ctx, "tank/a", "tank/b", RenameOptions{})` runs
- **THEN** `tank/b@s` exists and `tank/a` does not

### Requirement: Send and receive

`SendReceive(source, _, target, _)` SHALL create `target` as a new dataset of the source snapshot's type. It has the snapshot's `referenced` and `volsize`, no `origin` and no user properties (a plain `zfs send` stream), plus the snapshot `<target>@<snap>`. An existing target SHALL fail with `cannot receive new filesystem stream: destination '<target>' exists`. A missing source fails with `dataset does not exist`. Extra args are ignored.

#### Scenario: Detached copy

- **WHEN** `SendReceive(ctx, "tank/a@s", nil, "tank/c", nil)` runs
- **THEN** `tank/c` exists with `origin` `-`, `tank/c@s` exists, and destroying `tank/a@s` afterwards succeeds

#### Scenario: Destination exists

- **WHEN** `tank/c` already exists
- **THEN** `errors.Is(err, zfs.ErrExists)` is true

### Requirement: zpool views and fault injection

`ZpoolList`, `ZpoolGet` and `ZpoolStatus` SHALL report each pool's `name`, `size`, `allocated`, `free`, `cap` (integer percent), `health` `ONLINE` and `altroot` `-`. Unknown pools give `cannot open '<p>': no such pool`. `FailNext(op zfs.Op, name, stderr string)` makes the next matching call fail with that stderr, for example `dataset is busy`.

#### Scenario: Busy injected

- **WHEN** `FailNext(zfs.OpDestroy, "tank/a", "cannot destroy 'tank/a': dataset is busy")` is set and `Destroy(ctx, "tank/a", …)` runs twice
- **THEN** the first call satisfies `errors.Is(err, zfs.ErrBusy)` and leaves `tank/a`, and the second call destroys it
