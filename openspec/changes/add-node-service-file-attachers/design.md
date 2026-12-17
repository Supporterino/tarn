# Design: add-node-service-file-attachers

## Context

Upstream implements every Node RPC in one class, `CsiBaseDriver` (`src/driver/index.js`), with
`switch (node_attach_driver)` and `switch (access_type)` blocks inside each RPC and Windows /
csi-proxy branches next to the POSIX one. Request 06 ported the host helpers
(`internal/mounter`, `internal/filesystem`); request 03 ported `base.Base` (capabilities,
normalised parameters, derived volume context). This change ports the POSIX branches of the six
volume RPCs as `internal/node.Service` and the four file attachers. No driver is wired yet.

Only `NodeStageVolume` and `NodePublishVolume` carry a `volume_context`; Unstage, Unpublish,
Stats and Expand decide from what is mounted (upstream does the same). So only Stage dispatches
to an attacher; Publish only checks that the name is registered.

## API sketch

```go
// internal/node
type Mounter interface { // satisfied by *mounter.Mounter
	PathIsMounted(ctx, path) (bool, error)
	DeviceIsMountedAtPath(ctx, device, path) (bool, error)
	GetMountDetails(ctx, path string, extraOutput, extraArgs []string) (mounter.MountDetails, error)
	GetMountPointDevice(ctx, path) (string, error)
	IsBindMountedBlockDevice(ctx, path) (bool, error)
	Mount(ctx, source, target string, opts []string) error
	BindMount(ctx, source, target string, opts []string) error
	Umount(ctx, target string, opts []string) error
	UmountWithFallback(ctx, target string) error
}
type Filesystem interface { // HostFilesystem(*filesystem.Filesystem) adds PathExists/IsDir
	PathExists(path) (bool, error); IsDir(path) (bool, error)
	Mkdir, Rmdir(ctx, path, opts); Touch(ctx, path, opts); Rm(ctx, opts); Dirname(ctx, path)
	IsBlockDevice, DeviceIsFormatted(ctx, dev) (bool, error)
	GetBlockDevice(ctx, dev) (filesystem.BlockDevice, error)
	GetDeviceFilesystemInfo(ctx, dev) (map[string]string, error)
	IsDeviceMapperDevice(ctx, dev) (bool, error); GetDeviceMapperDeviceSlaves(ctx, dev) ([]string, error)
	RescanDevice(ctx, dev) error; ExpandFilesystem(ctx, dev, fs string, opts []string) error
	GetInodeInfo(ctx, path) (filesystem.InodeInfo, error)
}
type StageRequest struct {
	VolumeID, StagingPath string
	Block                 bool              // access_type block
	VolumeContext         map[string]string // resolved, read-only
	Secrets               map[string]string // normalised, read-only
	MountFlags            []string          // assembled copy; attacher may extend
	VolumeMountGroup      string            // "" when not gated in
	Mounter               Mounter           // for attachers that stage themselves (hostpath)
}
type StageResult struct { Device, FsType string; MountFlags []string; Done bool }
type Attacher interface { Name() string; Stage(ctx, *StageRequest) (StageResult, error) }
type BlockDetacher interface { Detach(ctx, dev filesystem.BlockDevice) (handledAll bool, err error) } // 08, 09
type NamespaceRescanner interface { RescanNamespaces(ctx, device string) error }               // 09
type Options struct {
	Base *base.Base; Mounter Mounter; Filesystem Filesystem; Attachers []Attacher
	AssertCapabilities func(caps []*csi.VolumeCapability, nodeAttachDriver string) (bool, string)
	Detachers map[string]BlockDetacher; NamespaceRescanner NamespaceRescanner; Logger *slog.Logger
}
func New(Options) (*Service, error)
func FileAttachers() []Attacher
func FileCapabilities() base.GatedCapabilities
func HostFilesystem(*filesystem.Filesystem) Filesystem
```

Files: `node.go` (Options, New, Service, delegation), `context.go` (volume context
resolution), `flags.go` (stage flag assembly), `retry.go`, `attacher.go` + `attach_nfs.go`,
`attach_smb.go`, `attach_lustre.go`, `attach_hostpath.go`, `stage.go`, `unstage.go`,
`publish.go` (publish + unpublish), `stats.go`, `expand.go`, `host.go` (HostFilesystem).

## Decisions

1. **Consumer-side interfaces, two kinds of tests.** `mounter.Mounter` and
   `filesystem.Filesystem` are concrete, so `internal/node` declares the subsets it uses.
   Argv requirements are tested with the *real* `mounter.New`/`filesystem.New` over a strict
   `command.Fake` (byte-exact argv, real redaction); csi-sanity and stateful flows use
   `internal/node/nodetest`, an in-memory host (mount table, created paths). *Rejected:* only
   hand-written fakes (would not pin argv); only `command.Fake` (csi-sanity needs state).
2. **Attacher = stage-time hook only.** The clarification lists stage, unstage, publish,
   unpublish, stats and expand on the attacher interface, but the CSI requests for the last four
   have no `volume_context`, and upstream's code for them is attacher-independent. The interface
   therefore has `Stage` only; Unstage's per-transport work is the `BlockDetacher` hook (keyed by
   `lsblk` `tran`), Expand's NVMe rescan the `NamespaceRescanner` hook. Requests 08/09 fill them.
   *Rejected:* six-method attachers with identical generic bodies (dead indirection).
3. **Stage format/fsck branch deferred.** The shared mount path here covers fs-type defaults,
   the idempotency `findmnt`, the fs-type flags and `mount`; the `isBlockDevice` expand hooks are
   kept (they return false without a command for `host:share` and `//host/share`). Partitioning,
   formatting and fsck (`is_block` attachers) arrive with request 08's first block attacher.
4. **Faithful quirks kept:** the staging dir is created before the attacher lookup; Publish does
   not assert capabilities and ignores `volume_mount_group`;
   block stats look at `<volume_path>/block_device` even when `volume_path` itself is the bind;
   Expand maps any exit code 1 from `findmnt`/`realpath`/`lsblk` to `NOT_FOUND` and swallows other
   lookup errors; missing `volume_context` values interpolate as `undefined`.
5. **Where upstream crashes, the port returns a defined result** (listed in
   `docs/compatibility.md`): `smb` with a block capability stages like `nfs` instead of a
   `TypeError`; a capability with no access type is treated as mount with no flags; a non-string
   `node.mount.mount_flags` is `INTERNAL` `node.mount.mount_flags: want a string`.
   **No `volume_condition`.** Upstream adds `{abnormal: false, message: "OK"}` to
   `NodeGetVolumeStats` for CSI ≥ 1.3.0 when `VOLUME_CONDITION` is advertised. The pinned CSI spec
   v1.14.0 defines neither `VolumeCondition` nor `VOLUME_CONDITION` (and `base` rejects that name
   in the config), so the port never sets the field. *Rejected:* a hand-rolled proto extension
   (breaks wire compatibility with `csi.v1`). This needs an Intentional differences row in
   `docs/compatibility.md`.
6. **Derived volume context fallback (Tarn addition).** Only for an empty Stage/Publish
   `volume_context`, and only when `Base.VolumeContextDriver()` is non-empty, so the upstream
   message `unknown/unsupported node_attach_driver: undefined` is unchanged otherwise.
7. **Request mutation.** Upstream pushes into `capability.mount.mount_flags`; the port clones it,
   so retries and the logged request do not change.
8. **Capabilities and version come from `base.Base`** through new read-only accessors
   (`Config`, `CSIVersion`, `HasNodeCapability`) rather than duplicated `Options` fields, so the
   gate reads the same resolved list `NodeGetCapabilities` advertises.
9. **Retries.** A port of `GeneralUtils.retry` in `retry.go` (attempts, minimum attempt time,
   optional condition), ctx-aware, tested with `testing/synctest`. Unmount retries reuse
   `mounter.UmountWithFallback`; the stale-mount force path before it (findmnt timeout) lives in
   the service and calls `Umount(path, mounter.UmountForceArgs())`.
10. **Secrets.** Credentials travel in the `mount -o` argv as upstream does (visible in the
    process table on the node, unchanged behaviour). The service never logs requests, secrets or
    flags; the mounter redacts `password=` in its command log; errors name program and target.
11. **csi-sanity** runs in a new package `test/sanity/node` (ginkgo allows one `Run` per
    package) with a test-only driver: a minimal controller that creates hostpath volumes in a
    temp dir and returns `{node_attach_driver: hostpath, path}`, plus `node.Service` over
    `nodetest`. No root.

## Contract changes

None to flags, env vars, config keys, `volume_context` keys or stored state. New Go API in
`internal/node` and three accessors on `base.Base`. Three intentional-difference rows in
`docs/compatibility.md` (decisions 5 and 6).

## Risks

- `NodeExpandVolume` on an nfs/smb mount with the default `lsblk` detection strategy returns
  `NOT_FOUND` (realpath of `host:/share` exits 1), as upstream. File drivers do not advertise
  `EXPAND_VOLUME`, so a CO does not call it; kept for parity.
- `IsBlockDevice` is true for any absolute device when `lsblk` lists something (request 06
  decision 5), so a hostpath volume on a disk-backed directory takes the block branches in
  Unstage (one `lsblk`) and Expand (rescan, 2 s wait, fs grow of the host filesystem). This is
  upstream behaviour; the integration test documents it.
- No driver uses the service yet; capability defaults per driver are applied in requests 11, 14,
  15, 18, 20 via `node.FileCapabilities()`.
- The integration test needs Linux, root and `mount`/`umount`/`findmnt`; it never runs in gates.
