# Design: port-mounter-filesystem

## Context

Upstream's node code talks to the host through two helper classes: `Mount`
(`src/utils/mount.js`, `findmnt`/`mount`/`umount`) and `Filesystem`
(`src/utils/filesystem.js`, `lsblk`, `blkid`, `mkfs.*`, fsck tools, resize tools, `sfdisk`,
`growpart`, `multipath`, `df`, sysfs). `src/driver/index.js` constructs both without `sudo` and
decides *when* to call them (request 07). This change ports the two classes as
`internal/filesystem` and `internal/mounter` on top of `command.Runner` (request 04), so every
call is argv, faked in tests and bounded by the upstream timeouts.

Package direction: `mounter` imports `filesystem` (upstream `Mount` holds a `Filesystem` for
`realpath` and `isBlockDevice`); `filesystem` never imports `mounter`.

## API sketch

```go
// internal/filesystem
type Options struct {
	Runner            command.Runner
	Sudo              bool
	Timeout           time.Duration // FILESYSTEM_DEFAULT_TIMEOUT; 0 → Cmd.Timeout -1 (none)
	DetectionStrategy string        // FILESYSTEM_TYPE_DETECTION_STRATEGY; "" → "lsblk"
	Dev, Sys          fs.FS         // nil → platform default (/dev, /sys on Linux)
	WriteSys          func(name string, data []byte) error // name relative to /sys; nil → platform default
	Logger            *slog.Logger  // nil discards
}
func New(Options) *Filesystem
func NewHost(*slog.Logger, command.Timeouts, func(string) (string, bool)) (*Filesystem, error)
type BlockDevice struct{ Name, KName, Path, MajMin, PKName, Type, Tran, FsType, PtType string; Size int64; Children []BlockDevice }
type InodeInfo struct{ Device, MountPath string; InodesTotal, InodesUsed, InodesFree int64 }
type XfsInfo struct{ Device string; InodeSize, AgCount, AgSize, SectorSize, BlockSize, DataBlocks, LogBlocks int64 }
func ParseXfsInfo([]byte) (XfsInfo, error)
func (*Filesystem) GetXfsInfo(ctx context.Context, path string) (XfsInfo, error)

// internal/mounter
type Paths struct{ Mount, Umount, Findmnt string }
type Options struct {
	Runner     command.Runner
	Filesystem *filesystem.Filesystem
	Paths      Paths
	Sudo       bool
	Timeout    time.Duration // MOUNT_DEFAULT_TIMEOUT; 0 → 30s
	Logger     *slog.Logger
}
func New(Options) *Mounter
func NewHost(*slog.Logger, command.Timeouts, *filesystem.Filesystem) (*Mounter, error)
type MountDetails struct{ Source, Target, FsType, Label, Options string; Avail, Size, Used int64 }
func UmountForceArgs() []string // fresh []string{"--force", "--lazy"} on every call
```

Every method that runs a tool takes `ctx` first. Method names follow the spec.

## Decisions

1. **No `k8s.io/mount-utils`, `k8s.io/utils` or `golang.org/x/sys`.** mount-utils runs tools
   through its own `exec.Interface` and reads `/proc/self/mountinfo`, which bypasses
   `command.Runner` (sudo, timeouts, `command.Fake`) and differs from upstream's `findmnt`
   semantics (`--nofsroot`, exit 1 = no result). Nothing here needs a syscall.
   *Rejected:* wrapping `SafeFormatAndMount` / `ResizeFs`: they build their own mkfs/resize argv
   and options, which would not be byte-compatible with upstream's.
2. **Portable core, host wiring in `_linux.go`.** All argv building, parsing and decisions are in
   build-tag-free files so the `command.Fake` tests run in the darwin gates. Only `NewHost`, the
   default `/dev`/`/sys` `fs.FS` and the default sysfs writer are in `host_linux.go`;
   `host_other.go` returns `errors.ErrUnsupported`. *Rejected:* whole implementations in
   `_linux.go`: the gates (darwin) would never run the argv tests.
3. **Device-mapper map without a shell** (ADR 0006). Upstream runs an `sh -c` loop over
   `ls -la /dev/mapper/*` and `/sys/block/<dm>/slaves/`. The port reads the same data through
   `fs.ReadDir` and `fs.ReadLink` (Go ≥ 1.25 `fs.ReadLinkFS`; `os.DirFS` and `fstest.MapFS`
   implement it), so tests use `fstest.MapFS`. Entry order is the mapper name order (`ls`).
4. **`Realpath` runs `realpath`.** Keeps GNU semantics (a missing last component resolves) and
   the Fake seam. *Rejected:* `filepath.EvalSymlinks` (fails on a missing last component, not
   fakeable).
5. **Upstream's effective behaviour is kept, including quirks** (compatibility first):
   - `IsBlockDevice` is true for any absolute non-`//` path when `realpath` succeeds and `lsblk`
     lists at least one device (`Array.some` with an async callback is always truthy).
     `IsBindMountedBlockDevice` (volume stats for block volumes) only works *because* of this:
     a bind-mounted device file never appears in `lsblk`, so a "correct" check would break it.
   - `GetBlockDeviceLastPartition` compares minors as strings; blkid and mount option values are
     cut at the second `=`; `Umount` treats exit 32 as success (util-linux also uses 32 for
     "target is busy", so the busy retry only fires for other exit codes, as upstream);
     `ExpandPartition` swallows every growpart failure; `DeviceIsMounted`/`GetDeviceMounts`
     realpath `//…` sources while `DeviceIsMountedAtPath` does not.
6. **Where upstream crashes, the port returns a clear error or the intended result:**
   unknown `ExpandFilesystem` type → `unsupported filesystem type for expand: <fs>`; children
   without a partition → error; empty blkid lines skipped; `PathExists` drops the Windows-only
   `UNKNOWN` retry. One of these is observable and listed in `docs/compatibility.md`:
   **`PathIsMounted` returns false for findmnt exit 32 with "No such file or directory"**,
   where upstream throws `TypeError: err.stderr.contains is not a function`.
7. **Unmount fallbacks live in `mounter.UmountWithFallback`** (the clarification puts them in
   scope): busy retry (10 attempts, ≥ 1 s each) and, on timeout, `--force --lazy` for `nfs`/`nfs4`
   with upstream's warn wording. The other stale-mount path (a `findmnt` timeout on
   `<staging>/block_device` before unmount) is a NodeUnstageVolume decision and stays in request
   07, which can call `Umount(target, UmountForceArgs())`. *Rejected:* only exporting the force
   args and leaving all fallback logic to 07 (contradicts the clarification). The force args are
   a function returning a new slice, not an exported `var`, because the repo forbids
   package-level mutable state (`AGENTS.md`): a caller writing into a shared slice would change
   every later forced unmount.
8. **Config values are arguments.** `node.format.<fs>.customOptions` and
   `node.mount.checkFilesystem.<fs>.{customOptions,customFilesystemOptions}` are passed to
   `FormatDevice`/`CheckFilesystem`; request 07 reads them. Upstream's defaults are pure helpers
   so they are pinned here: `FormatOptions` (`-m 0` for ext3/ext4/ext4dev), `-I` for vfat inside
   `FormatDevice`, `DefaultMountFlags` (`defaults` except objectivefs/oneclient),
   `FsTypeMountFlags` (`nouuid` for xfs), `MountFsType` (`ntfs` → `ntfs3`), `BindMountFlags`
   (`defaults`, `ro`).
9. **Timeouts.** Mounter commands use `Options.Timeout` (`command.Timeouts.Mount`, 30 s default,
   `MOUNT_DEFAULT_TIMEOUT`). Filesystem commands are unbounded unless `FILESYSTEM_DEFAULT_TIMEOUT`
   is set (`Cmd.Timeout = -1` otherwise, so a runner default never kills fsck or mkfs). A timeout
   is `*command.ExitError{TimedOut: true}` / `errors.Is(err, command.ErrTimeout)`.
10. **Logging.** `executing mount command: …` / `executing filesystem command: …` at info level
    (upstream prints them unconditionally). Password redaction ports the upstream regex
    `(?<=password=)(?:(["'])(?:\\\1|.)*?\1|[^,\s]+)` (case-insensitive) by hand, because RE2 has
    no look-behind or back-references. Errors wrap the `*command.ExitError` with the program
    name and target only, never mount options or stdin.
11. **`FILESYSTEM_TYPE_DETECTION_STRATEGY`** keeps its upstream name (no `DEMOCRATIC_CSI_`
    prefix, so ADR 0015 needs no `TARN_` alias). It is read once by `NewHost`; an unknown value
    fails at call time with upstream's message, as upstream does.
12. **Recorded fixtures.** JSON cannot carry a comment line, so `testdata/README.md` in each
    package names the tool, version and command line of every fixture; fixtures stay byte-exact
    tool output (no comment lines, so the parsers see real input).
13. **`xfs_info` is parsed (Tarn addition).** No upstream function runs `xfs_info`, but the
    user asked for it (questions.md). `ParseXfsInfo` (task 1.1) tracks the section name (text
    before the first `=`, carried over by continuation lines starting with `=`) and reads every
    `key=value` token, so it works for xfsprogs 4.x–6.x layouts; it fills `XfsInfo{Device;
    InodeSize, AgCount, AgSize, SectorSize, BlockSize, DataBlocks, LogBlocks int64}` (sizes from
    `meta-data`, `bsize`/`blocks` from `data`, `blocks` from `log`) and fails when `data` `bsize`
    or `blocks` is missing. `GetXfsInfo(ctx, path)` runs `xfs_info <path>` (task 1.5). No
    caller in this change besides the integration test, which checks `xfs_growfs` with it.
    *Rejected:* `xfs_info` only as raw `map[section]map[key]value` (untyped for callers);
    leaving it out (contradicts the answer).

## Contract changes

None to APIs, config keys, env vars or stored state. `docs/compatibility.md` gains one
intentional-difference row (decision 6).

## Risks

- Fixtures must be recorded on Linux (util-linux ≥ 2.37 for numeric JSON sizes, plus one
  older-style string variant written by hand and marked as such). An implementer on macOS cannot
  record them; the README must say which were recorded and on what.
- Request 07 must not use `IsBlockDevice` to tell directories from devices (decision 5).
- The integration test needs root, `losetup`, `mkfs.ext4`, `mkfs.xfs`, `resize2fs`, `xfs_growfs`,
  `xfs_info`; it never runs in the gates.
- `GetXfsInfo` has no production caller yet (decision 13); request 07 or later may use it, or it
  stays a diagnostic helper.
- `docs/driver-matrix.md` has no Status column for shared building blocks, so row 06 there needs no
  edit; only `docs/roadmap.md` changes status.
