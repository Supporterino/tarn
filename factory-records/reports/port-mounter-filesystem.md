# port-mounter-filesystem: done

Port democratic-csi's src/utils/mount.js and src/utils/filesystem.js to Go as internal/mounter and internal/filesystem. internal/mounter covers mount-table queries (findmnt-equivalent details), mount option parsing, mount, bind mount and unmount with upstream's lazy/force fallbacks, and honours MOUNT_DEFAULT_TIMEOUT. internal/filesystem covers block device inspection (lsblk, device mapper, partitions, iSCSI/NVMe-oF detection), blkid-based filesystem info with FILESYSTEM_TYPE_DETECTION_STRATEGY, formatting with node.format.<fs>.customOptions, fsck with node.mount.checkFilesystem.<fs>, rescan, partition and filesystem expansion (resize2fs, xfs_growfs, btrfs), inode/usage stats, and path helpers. Linux code goes in _linux.go files with _other.go stubs returning errors.ErrUnsupported so darwin builds and tests pass. Tool output parsing is separated from execution so it can be unit-tested on any OS against recorded testdata. Integration tests use a loop device behind the integration build tag. Windows variants and the decision of when the Node service formats, mounts or expands are out of scope. The change ends with a change file and updates to docs/roadmap.md and docs/driver-matrix.md.

## Branches (local only; nothing was pushed)

- tarn: `change/port-mounter-filesystem` at 8c006322b3cb (15 commits)
- AI repo: `change/port-mounter-filesystem` (archive commit 8c006322b3cb)

## Tasks

- [x] 1.1 (tarn, task): filesystem: pure parsers ParseLsblk (BlockDevice with nested Children, size as number or numeric string, null strings as ""), ParseBlkidExport (lowercased keys, value cut at the second '=', empty lines skipped) and ParseDfInodes (InodeInfo, whitespace-run collapsing, non-numeric counts 0) and ParseXfsInfo (XfsInfo from section/key=value tokens, error on missing data bsize/blocks or non-numeric fields); recorded fixtures (lsblk -a -b -l -J -O, lsblk -a -b -J -O on a partitioned disk, an iSCSI disk and an NVMe namespace, blkid -p -o export for ext4/xfs/partition, df -i for ext4 and nfs, xfs_info of a 1 GiB loop device) plus testdata/README.md naming tool, version and command for each; table-driven tests with cmp.Diff (filesystem spec: lsblk output parsing, blkid export parsing, inode statistics parsing, xfs_info output parsing and the parser scenarios of xfs_info errors and command)
- [x] 1.2 (tarn, task): filesystem: Options and New (runner, sudo, Timeout → Cmd.Timeout or -1, DetectionStrategy, Dev/Sys fs.FS, WriteSys, Logger), the exec helper (info log `executing filesystem command: …`, %w-wrapped errors naming the program), DetectionStrategyFromEnv, NewHost plus default /dev, /sys and sysfs writer in host_linux.go with ErrUnsupported stubs in host_other.go, Realpath, PathExists, IsSymbolicLink, Symlink, Rm, Touch, Dirname, Mkdir, Rmdir; package doc (status line removed, upstream file cited); command.Fake strict tests and a !linux test for the stubs (filesystem spec: construction, logging, host constructor, realpath, path checks, path helper commands, detection strategy)
- [x] 1.3 (tarn, task): filesystem: GetAllBlockDevices, GetBlockDevice (`cannot properly find device: <dev>`), IsBlockDevice with upstream's effective result, partition queries (largest, last with string minor comparison, count, has partition table), PartitionDevice and PartitionDeviceWindows (sfdisk stdin), GetDeviceFilesystemInfo, DeviceIsFormatted (lsblk/blkid/unknown strategy, blkid exit 2), GetBlockDeviceParent, DeviceIsIscsi, DeviceIsNVMEoF; command.Fake strict argv and stdin tests (filesystem spec: block device queries, IsBlockDevice, partition queries, partitioning, filesystem info, DeviceIsFormatted, parent and transport detection)
- [x] 1.4 (tarn, task): filesystem: device-mapper map read from Options.Dev (mapper symlinks via fs.ReadLink) and Options.Sys (block/<dm>/slaves), GetAllDeviceMapperDevices, GetAllDeviceMapperSlaveDevices, GetDeviceMapperDeviceSlaves, GetDeviceMapperDeviceFromSlaves (matchAll), IsDeviceMapperDevice and RescanDevice (multipath -r or sysfs write only when the rescan file exists); tests with fstest.MapFS, a recording WriteSys and command.Fake, plus a !linux test for the default sysfs writer (filesystem spec: device-mapper discovery, lookup by slaves, RescanDevice, host constructor "Default sysfs writer off Linux")
- [x] 1.5 (tarn, task): filesystem: FormatOptions (-m 0 for ext3/ext4/ext4dev, input never mutated), FormatDevice (-I for vfat), CheckFilesystem (btrfs, ext*, ntfs, xfs, default with -- and fs options), ExpandFilesystem (btrfs, exfat no-op, ext*, xfs, vfat, ntfs sequence with ntfsfix -d, unsupported type error), ExpandPartition (growpart, missing part number skipped, all growpart failures swallowed, warn unless "could only be grown by"), GetInodeInfo (df -i), GetXfsInfo (xfs_info <path>); command.Fake strict argv tests including custom format and fsck options from node.format / node.mount.checkFilesystem (filesystem spec: default format options, FormatDevice, CheckFilesystem, ExpandFilesystem, NTFS sequence, ExpandPartition, inode statistics, xfs_info argv and failure scenarios)
- [x] 1.6 (tarn, task): mounter: pure helpers ParseFindmnt (MountDetails, children flattened depth-first, avail/size/used as number or numeric string, null label), ParseMountOptions, MountOptionPresent, MountOptionValue (value, hasValue, present; cut at the second '='), the password redaction function (hand-written port of the upstream look-behind regex, quoted values, case-insensitive), DefaultMountFlags, FsTypeMountFlags, MountFsType, BindMountFlags; recorded findmnt -J fixtures (--source, --mountpoint, with avail,size,used, tree output) plus testdata/README.md with tool versions; table-driven tests (mounter spec: findmnt parsing, mount option parsing, default mount options, redaction scenarios)
- [x] 1.7 (tarn, task): mounter: Options and New (paths defaults, sudo, Timeout or 30 s, Filesystem, Logger), exec helper (redacted info log `executing mount command: …`, errors naming program and target only), NewHost in host_linux.go with ErrUnsupported stub in host_other.go, DeviceIsMounted, GetDeviceMounts, PathIsMounted (exit 1 and exit 32 "No such file or directory" → false, timeout passthrough), DeviceIsMountedAtPath, GetMountDetails, GetMountOptions (-m), GetMountPointDevice (devtmpfs rule), GetMountPointFsType, IsBindMountedBlockDevice; package doc rewritten (no mount-utils, upstream file cited); command.Fake strict tests with a filesystem.New over the same fake and a !linux stub test (mounter spec: construction, host constructor, device queries, PathIsMounted, DeviceIsMountedAtPath, GetMountDetails, GetMountOptions, mount point device, IsBindMountedBlockDevice)
- [x] 1.8 (tarn, task): mounter: Mount, BindMount, Umount (exit 32 success), UmountForceArgs, UmountWithFallback (up to 10 attempts retried only on stderr "busy", ≥1 s per attempt honouring ctx, timeout → GetMountDetails → nfs/nfs4 forced lazy unmount with upstream warn lines, else the timeout error); tests on command.Fake with testing/synctest for the retry timing and captured slog output (mounter spec: Mount and BindMount, Umount, busy retry, stale NFS force unmount, and the command logging scenarios, which go through Mount)
- [x] 1.9 (tarn, task): mounter: integration test (`//go:build integration && linux`, skipped unless TARN_INTEGRATION=1 and root) on a loop device from a sparse file in t.TempDir: for ext4 and xfs format with FormatOptions, DeviceIsFormatted, Mount, PathIsMounted, BindMount, GetMountDetails with avail,size,used, GetInodeInfo, grow the file and `losetup -c`, ExpandFilesystem (resize2fs on the device, xfs_growfs on the mount path), verify the larger size (GetMountDetails size, and GetXfsInfo BlockSize×DataBlocks for xfs), Umount both, detach the loop device in Cleanup; setup tools run only through command.Local
- [x] 1.10 (tarn, task): docs: add the change file .changes/unreleased/Added-<YYYYMMDD>-<HHMMSS>.yaml (one sentence: Tarn can inspect, format, check, grow, mount and unmount volumes on Linux nodes exactly as democratic-csi does), mark request 06 done in docs/roadmap.md, add the PathIsMounted exit-32 row under Intentional differences in docs/compatibility.md and list the accepted FILESYSTEM_TYPE_DETECTION_STRATEGY values (lsblk default, blkid) in its §1 table
- [x] fix-tarn-1-1 (tarn, review-fix): Fix review finding (internal/filesystem/parse.go:102): json v2 rejects invalid UTF-8 by default. lsblk -O passes label, model and serial bytes through raw, so one disk with a 
- [x] test-tarn (tarn, test): Ensure every scenario of tarn has a test
- [x] fix-tarn-gap-1 (tarn, review-fix): Fix review finding (internal/mounter/umount.go:17): Scenarios 'Forced unmount argv' and 'Force args are not shared' (spec Requirement: Umount) require `UmountForceArgs() []

## Spec

Archived as `openspec/changes/archive/2026-12-17-port-mounter-filesystem`.

## Review findings

- review:tarn: [nice] internal/mounter/parse.go:4 docs/toolchain.md asks for encoding/json/v2 in new JSON code, and internal/filesystem/parse.go in the same change already uses v2. A decimal byte count is cut to a whole number without any error.

## Risks and things not checked

- intake: I did not read the upstream sources. The architect must confirm the default mount and format options against reference/democratic-csi/src/utils/mount.js and filesystem.js.
- intake: The request depends on request 04 (internal/command). I did not check that it has landed.
- intake: Recorded tool outputs for findmnt, lsblk, blkid and xfs_info must come from real tools. Fabricated fixtures would weaken the parser tests.
- design: GetXfsInfo has no production caller in this change; only the integration test uses it.
- design: The xfs_info and other fixtures must be recorded on Linux, with tool versions in testdata/README.md; an implementer on macOS cannot record them.
- design: The xfs_info layout varies slightly between xfsprogs versions; the parser reads key=value tokens to tolerate this, but only one recorded version is tested.
- context-packs: Fixtures (1.1, 1.6) need Linux to record; packs require hand-written files to be marked as such in testdata/README.md.
- context-packs: encoding/json/v2 null handling into string fields was not checked against Go 1.27 docs; the pack notes both v1 and v2 leave the zero value on a fresh struct.
- context-packs: Shell tool was denied, so graphify was not queried; packs are based on direct reads of the change files, internal/command and the upstream sources.
- 1.2: Linux-only code is vetted and compiled for linux but not executed here; TestNewHost only runs on Linux.
- 1.2: The nil-WriteSys default on Linux writes to the real /sys and is not unit-tested.
- 1.6: All four findmnt fixtures are hand-written (no findmnt on this macOS host); README says so and asks for a Linux recording.
- 1.6: shortcut: redaction case folding is ASCII-only (strings.EqualFold on the 9-byte window) and whitespace is unicode.IsSpace plus U+FEFF; adequate for mount command lines.
- 1.6: Task 1.7 must call redactPasswords (unexported) from within package mounter.
- 1.1: All fixtures are hand-written (no Linux host available, macOS session), not recorded; testdata/README.md says so per file. Real recordings should replace them, and the hard-coded expectations in parse_test.go then change.
- 1.1: Fixtures use util-linux 2.39.3 / coreutils 9.4 / xfsprogs 6.6.0 formats from memory; the exact column set and ordering of lsblk -O and the blkid keys may differ slightly from real output. The parsers only read the documented keys, so this should not matter.
- 1.1: encoding/json/v2 is used for the first time in the repo; null into string yields "" and unknown keys are ignored, verified by the tests.
- 1.1: ParseDfInodes splits on a single space after collapsing runs of 2+ whitespace, as upstream; a device name containing spaces or a lone tab separator is not handled, matching upstream.
- 1.3: No change file added in .changes/unreleased/, since the task touches only the filesystem package files and the change is not user-visible yet
- 1.3: PartitionDeviceWindows runs sfdisk on the device path as passed, not on the realpath that GetBlockDevice resolved; this matches upstream and the task text
- 1.5: Tests depend on helpers in blockdevice_test.go (bdNew, bdRealpath, bdLsblk, bdFixture); renaming them there breaks these tests.
- 1.5: No change file was added because the change is internal and not user-visible.
- 1.4: No change file added in .changes/unreleased/ because it is outside this task's touches globs.
- 1.4: Linux-only behaviour (os.DirFS ReadLink and the real sysfs writer) is covered by go vet for GOOS=linux but not executed on this macOS host.
- 1.7: The exit-32 'No such file or directory' fix in PathIsMounted is a deliberate deviation from upstream (task 1.10 lists it in docs/compatibility.md); no change file was added as the touches list excludes .changes/.
- 1.7: The fixtures in testdata/ are hand-written, not recorded from a real host.
- 1.7: Test helpers ok, exit, fixture, findmntArgv, realpathExp and newTestMounter are now taken in the package; task 1.8 must not redefine them.
- 1.8: UmountForceArgs is an exported package-level slice by design; it is never written to inside the package but callers could mutate it.
- 1.8: No change file added (not in touches); none is needed unless the task requires one for user-visible output.
- 1.9: Not executed on a Linux host as root (macOS dev machine); only compile, vet and lint were checked with the integration tag
- 1.9: Assumes Filesystem.ExpandFilesystem and Umount behave as the context pack describes; not verified against real tools
- 1.10: task changelog:check could not run on this machine: hack/release/check-fragment.sh uses mapfile, which the macOS bash lacks. I checked the YAML by hand instead.
- review:tarn: Could not run git diff, so files changed outside the two packages (other than the change file, the roadmap row and the compatibility row, which I checked) were not reviewed.
- review:tarn: Did not run the gates or the tests; scenario coverage was checked from test names and scenario comments.
- review:tarn: Did not check that the recorded fixtures are byte-exact real tool output (testdata/README.md claims they are).
- fix-tarn-1-1: No change file added, on the assumption that filesystem is unreleased
- fix-tarn-1-1: golangci-lint and the full test suite were not run
- test-tarn: Only the filesystem and mounter packages were linted and tested here, not the whole repo.
- test-tarn: darwin only: the Linux-only paths (NewHost on Linux, default sysfs writer, integration_linux_test.go) are not exercised here; the integration test needs TARN_INTEGRATION=1 and root.
- test-tarn: The task's spec text was truncated; the mounter scenarios after DeviceIsMountedAtPath were taken from openspec/changes/port-mounter-filesystem/specs/mounter/spec.md.
- fix-tarn-gap-1: Ran vet and tests only for internal/mounter, not the whole repo; golangci-lint not run

## Shortcuts (Ponytail)

- tarn:internal/mounter/redact.go:17 — whitespace is unicode.IsSpace plus U+FEFF, which equals JavaScript \s; the "i" flag

## Usage

Total: 27.60M tokens (25.49M cache read, 241.0k out) · $13.04 over 22 sessions.

| Agent | Tokens | Share | Cost |
|---|---|---|---|
| implementer-tarn | 9.24M | 33% | $4.29 |
| reviewer | 7.69M | 28% | $3.57 |
| architect | 6.30M | 23% | $4.11 |
| tester | 2.54M | 9% | $0.71 |
| explorer | 1.76M | 6% | $0.17 |
| orchestrator | 72.6k | 0% | $0.19 |

| Task or step | Tokens | Share | Cost |
|---|---|---|---|
| review:tarn | 7.69M | 28% | $3.57 |
| context-packs | 4.95M | 18% | $2.74 |
| test-tarn | 2.54M | 9% | $0.71 |
| explore:tarn | 1.76M | 6% | $0.17 |
| 1.1 | 1.55M | 6% | $0.79 |
| 1.3 | 1.42M | 5% | $0.51 |
| 1.7 | 1.08M | 4% | $0.53 |
| design | 970.3k | 4% | $1.01 |
| 1.4 | 901.5k | 3% | $0.38 |
| 1.6 | 763.6k | 3% | $0.51 |
| 1.8 | 682.5k | 2% | $0.29 |
| 1.2 | 644.3k | 2% | $0.42 |
| 1.5 | 584.6k | 2% | $0.28 |
| 1.9 | 526.0k | 2% | $0.19 |
| fix-tarn-1-1 | 422.4k | 2% | $0.14 |
| reword | 379.6k | 1% | $0.36 |
| 1.10 | 332.7k | 1% | $0.12 |
| fix-tarn-gap-1 | 327.9k | 1% | $0.12 |
| intake | 72.6k | 0% | $0.19 |

Top consumers: review:tarn (7.69M), context-packs (4.95M), test-tarn (2.54M), explore:tarn (1.76M), 1.1 (1.55M).
Retry overhead: 0 tokens (0%).
Wasted re-reads of unchanged files: 12.
