## ADDED Requirements

### Requirement: GetDeviceHolders

`Filesystem.GetDeviceHolders(ctx, device)` SHALL resolve `device` with `Realpath`. It SHALL return
`/dev/<name>` for every entry of `/sys/block/<base of realpath>/holders`, in directory order, read
from the injected sys tree. A missing holders directory SHALL be an empty list. Off Linux, the
default tree SHALL return `errors.ErrUnsupported`. Tarn addition (used by the iSCSI last-user
rule).

#### Scenario: Held by a dm device
- **WHEN** `/dev/sdc` resolves to `/dev/sdc` and the injected tree has `block/sdc/holders/dm-1`
- **THEN** the result is `["/dev/dm-1"]`

#### Scenario: No holders directory
- **WHEN** the tree has no `block/sdd/holders`
- **THEN** the result is empty and there is no error
