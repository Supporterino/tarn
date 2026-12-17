# Fixtures for the tool-output parsers

Every file is byte-exact tool output with no comment lines (JSON cannot carry any), so the
provenance is recorded here.

**None of these files was recorded on a live host.** The session that added them ran on macOS
(darwin/arm64), which has none of `lsblk`, `blkid` or `xfs_info`. Each file is therefore
**hand-written to the exact output format of the named tool and version**, with values chosen to
be internally consistent (sizes, partition offsets, inode counts). Replace them with real
recordings from a Linux host when one is at hand; the tests only depend on the values listed in
`parse_test.go`, which would then need updating with them. Integration tests on real hosts
(`docs/testing.md`, layer 4) cover the real tool output.

| File | Tool, version | Command | Host | Origin |
| --- | --- | --- | --- | --- |
| `lsblk-abJO-sdb.json` | util-linux 2.39.3 | `lsblk -a -b -J -O /dev/sdb` | Debian 12 style host, GPT disk `sdb` (10 GiB) with `sdb1` (ext4) and `sdb2` (xfs) | hand-written, format of util-linux 2.39.3 (numeric `-b` sizes, `-O` columns, `null` strings) |
| `lsblk-ablJO.json` | util-linux 2.39.3 | `lsblk -a -b -l -J -O` | host with two loop devices and a virtio disk `vda` with two partitions; `-l` makes the list flat | hand-written, format of util-linux 2.39.3 |
| `lsblk-abJO-iscsi.json` | util-linux 2.39.3 | `lsblk -a -b -J -O /dev/sdc` | node with an iSCSI session; disk `sdc` (5 GiB), `"tran":"iscsi"` | hand-written, format of util-linux 2.39.3 |
| `lsblk-abJO-nvme.json` | util-linux 2.39.3 | `lsblk -a -b -J -O /dev/nvme0n1` | node with an NVMe-oF namespace `nvme0n1` (10 GiB), `"tran":"nvme"` | hand-written, format of util-linux 2.39.3 |
| `blkid-p-o-export-ext4-part.txt` | util-linux 2.39.3 | `blkid -p -o export /dev/sdb1` | ext4 partition 1 of the GPT disk `sdb` (matches `lsblk-abJO-sdb.json`) | hand-written, format of util-linux 2.39.3 |
| `blkid-p-o-export-ext4.txt` | util-linux 2.39.3 | `blkid -p -o export /dev/loop0` | ext4 directly on a loop device | hand-written, format of util-linux 2.39.3 |
| `blkid-p-o-export-xfs.txt` | util-linux 2.39.3 | `blkid -p -o export /dev/loop0` | xfs directly on a loop device | hand-written, format of util-linux 2.39.3 |
| `df-i-ext4.txt` | coreutils 9.4 | `df -i /mnt/v` | 1 GiB ext4 on `/dev/loop0` mounted at `/mnt/v` (mke2fs default 16384 bytes per inode: 65536 inodes) | hand-written, format of coreutils 9.4 |
| `df-i-nfs.txt` | coreutils 9.4 | `df -i /mnt/nfs` | NFS mount `192.168.1.10:/export/data` at `/mnt/nfs`; NFS reports no inode counts, so df prints `-` | hand-written, format of coreutils 9.4 |
| `xfs_info-loop.txt` | xfsprogs 6.6.0 | `xfs_info /mnt/v` | 1 GiB loop device `/dev/loop0` formatted with default `mkfs.xfs`, mounted at `/mnt/v` | hand-written, format of xfsprogs 6.6.0 |

The `lsblk -O` JSON of util-linux before 2.37 prints sizes with `-b` as quoted strings; that
variant is not a fixture, `TestParseLsblk` covers it with an inline hand-written document.
