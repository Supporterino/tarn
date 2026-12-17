## ADDED Requirements

### Requirement: ListMounts

`Mounter.ListMounts(ctx)` SHALL run `findmnt --list --output source,target,fstype -b -J` with the
configured findmnt path and return every entry as `MountDetails` (Source, Target, FsType). It SHALL
leave out `--nofsroot`, so a bind mount of a file keeps its `[/<path>]` root in Source. Exit 1 SHALL
be an empty list, and other failures SHALL be returned. Tarn addition (used by the iSCSI last-user
rule).

#### Scenario: Bind of a device node
- **WHEN** findmnt prints a JSON list with `{"source": "udev[/sdc]", "target": "/stage/v2/block_device", "fstype": "devtmpfs"}`
- **THEN** `ListMounts` returns that entry with Source `udev[/sdc]`, and the Fake saw no `--nofsroot`

#### Scenario: Empty table
- **WHEN** findmnt exits 1
- **THEN** `ListMounts` returns an empty list and no error
