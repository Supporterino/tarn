## ADDED Requirements

### Requirement: GetDeviceHolders

`Filesystem.GetDeviceHolders(ctx, device)` SHALL resolve `device` with `Realpath` and return
`/dev/<name>` for every entry of `/sys/block/<base>/holders`, in directory order, read from the
injected sys tree. For a partition (no `/sys/block/<base>`) it SHALL read
`/sys/class/block/<base>/holders`. A missing holders directory SHALL be an empty list. Off Linux,
the default tree SHALL return `errors.ErrUnsupported`. Tarn addition (iSCSI last-user rule).

#### Scenario: Held by a dm device
- **WHEN** `/dev/sdc` resolves to `/dev/sdc` and the injected tree has `block/sdc/holders/dm-1`
- **THEN** the result is `["/dev/dm-1"]`

#### Scenario: Partition held by a dm device
- **WHEN** `/dev/sdc2` resolves to `/dev/sdc2`, the tree has no `block/sdc2` and has `class/block/sdc2/holders/dm-2`
- **THEN** the result is `["/dev/dm-2"]`

#### Scenario: No holders directory
- **WHEN** the tree has no `block/sdd/holders`
- **THEN** the result is empty and there is no error
