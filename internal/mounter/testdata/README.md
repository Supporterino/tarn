# mounter test data

Fixtures for `ParseFindmnt` (`internal/mounter/parse_test.go`).

| File | Command line (util-linux `findmnt`) | Origin |
| --- | --- | --- |
| `findmnt-J-mountpoint-avail.json` | `findmnt --mountpoint /mnt/v --output source,target,fstype,label,options,avail,size,used -b -J --nofsroot` | hand-written |
| `findmnt-J-mountpoint.json` | `findmnt --mountpoint /mnt/v --output source,target,fstype,label,options -b -J --nofsroot` | hand-written |
| `findmnt-J-source.json` | `findmnt --source /dev/loop0 --output source,target,fstype,label,options -b -J --nofsroot` | hand-written |
| `findmnt-J-tree.json` | `findmnt -J --output source,target,fstype,label,options -b` | hand-written |

Every file is **hand-written** in the exact layout of util-linux 2.37 and newer, which prints
byte counts (`-b`) as JSON numbers and `null` for an empty label. No file is a recording from a
real host: they were written on a macOS development machine that has no `findmnt`. Replace them
with recordings (and update this table) when someone has a Linux host at hand; the tests only
rely on the values described in them.

util-linux older than 2.37 prints the same counts as numeric strings; that case is covered by an
inline document in the test.
