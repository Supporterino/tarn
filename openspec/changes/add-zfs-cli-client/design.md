# Design: add-zfs-cli-client

## Context

Upstream's `Zetabyte` (`src/utils/zfs.js`) builds argv for `zfs`/`zpool`, prefixes `chroot` and
`sudo` in `exec` (L1602–1618), and hands the argv to an executor. Every real executor joins argv
with spaces for a shell: `LocalCliExecClient` (`cp.exec`), `ZfsSshProcessManager` (ssh) and the
default instance in `src/driver/index.js`. That is why values are wrapped with `escapeShell`. Errors
are plain `Error(stderr)`, and drivers branch with `err.toString().includes("…")`. No driver calls
`zpool`. Capacity comes from `zfs get avail`. `send_receive` runs `/bin/sh -c '<sudo> zfs send … |
<sudo> zfs receive …'`, inside the chroot when one is set.

`internal/command` (Runner, Local, Fake, ExitError) and `internal/sshexec` (Client, QuoteCommand)
exist from request 04. `internal/clients/zfs` and `internal/driver/zfs` are `doc.go` stubs.

## API

```go
// internal/clients/zfs
type Paths struct{ ZFS, Zpool, Sudo, Chroot string }
type Options struct {
	Paths      Paths
	Sudo       bool
	Chroot     string
	Timeout    time.Duration // 0 → 10m, <0 none
	Idempotent bool
}
func OptionsFromConfig(cfg *config.Config, defaults Options) (Options, error)
func New(r command.Runner, o Options) *Client

type API interface { // implemented by *Client and *zfstest.ZFS
	Create(ctx, dataset string, o CreateOptions) error
	Destroy(ctx, name string, o DestroyOptions) error
	Snapshot(ctx, name string, o SnapshotOptions) error
	Rollback(ctx, snapshot string, o RollbackOptions) error
	Clone(ctx, snapshot, dataset string, o CloneOptions) error
	Promote(ctx, dataset string) error
	Rename(ctx, src, dst string, o RenameOptions) error
	List(ctx, dataset string, props []string, o ListOptions) (ListResult, error)
	Set(ctx, dataset string, props map[string]string) error
	Get(ctx, dataset string, props []string, o GetOptions) (map[string]map[string]Property, error)
	Inherit(ctx, dataset, property string, o InheritOptions) error
	Unmount(ctx, dataset string) error
	Upgrade(ctx, dataset string, o UpgradeOptions) error
	Remap(ctx, dataset string) error
	SendReceive(ctx, source string, sendArgs []string, target string, recvArgs []string) error
	ZpoolList(ctx, pools, props []string) (ListResult, error)
	ZpoolGet(ctx, pools, props []string) (map[string]map[string]Property, error)
	ZpoolStatus(ctx, pool string) (string, error)
}

type Op string // OpCreate, OpDestroy, OpSnapshot, … one per method
type Error struct{ Op Op; Kind error; Err error } // Error() = Err.Error(); Is(Kind); Unwrap() = Err
var ErrNotExist, ErrExists, ErrBusy, ErrHasDependentClones, ErrHasChildren, ErrNotMounted error
func Classify(stderr string) error
func IdempotentTolerates(op Op, err error) bool

type Value string // IsSet, Int64, Bool
type Property struct{ Value, Received Value; Source string }
type ListResult struct{ Properties []string; Rows [][]string; Indexed []map[string]Value }
// helpers: ErrorString, IsSnapshot, Extract{SnapshotName,DatasetName,Pool,ParentDatasetName,LeafName},
// IsPropertyValueSet, IsUserProperty, DefaultZFSListProperties, DefaultZpoolListProperties,
// ParseTable, ParsePropertyList

// internal/command
type Pipeline struct{ From, To Cmd; Timeout time.Duration }
func (p Pipeline) Validate() error
type PipeRunner interface{ RunPipeline(ctx context.Context, p Pipeline) (Result, error) }
// implemented by Local, *Fake, *sshexec.Client
```

## Decisions

1. **Values go raw into argv.** `escapeShell` only protected the value from the shell that the
   upstream executors spawn, and that shell removed the quotes again. So `zfs` received the raw
   value, and the port passes `k=v` as one argv element. Over ssh, `QuoteCommand` gives the
   remote shell the same word. Rejected: copying `escapeShell`, which would put literal quotes
   into ZFS properties.
2. **The client builds the sudo prefix itself** (`[Paths.Sudo, "-n", …]`, `Cmd.Sudo` false)
   instead of using the runner's `SudoPath`. This honours `zfs.cli.paths.sudo` with no wiring.
   One ssh runner can also serve tools with different sudo settings (the zfs-generic share
   strategies have their own `sudoEnabled`), and argv tests show sudo directly. This replaces the
   note in request 04's design, which planned to put the path into the runner. Order is upstream's:
   chroot inside, sudo outside.
3. **`send | receive` is a `command.Pipeline`.** Locally it is two processes and an `os.Pipe`. Over
   ssh it is one line, `quote(From) | quote(To)`, built in `sshexec` from the same `remoteLine`
   helper. ADR 0019 extends ADR 0006 with this one structured shape. Each stage gets the
   chroot/sudo prefix and uses `Paths.ZFS`. Upstream hard-codes `zfs` and puts chroot around
   `/bin/sh`. Using the configured path matches every other command, and per-stage chroot
   has the same effect without needing a shell inside the chroot. `Dir` and `To.Stdin` are
   rejected, so the remote line can never be `cd … && a | b`. Exit status: locally the call fails
   if either stage fails. Over ssh the remote shell reports `To`'s status (POSIX sh has no
   portable `pipefail`), which is upstream's behaviour. In practice `receive` fails whenever
   `send` does, because its stream is truncated or empty.
4. **Error classification is a typed wrapper, not new message text.** `*zfs.Error` keeps
   `ExitError`'s text (`<stderr> (exit code N)` or `Process killed due to timeout.`), so the
   substrings upstream drivers and users search for stay present. `Is` matches the sentinel.
   `Unwrap` reaches the runner error. The classes are exactly the substrings upstream drivers
   check (`dataset does not exist`, `dataset already exists`, `destination … exists`, `snapshot/
   filesystem has dependent clones`, `filesystem has children`, `dataset is busy`/`target is
   busy`). `ErrNotMounted` is added for the unmount rule. "Has dependent snapshots" in the request
   maps to `ErrHasChildren`, because ZFS reports snapshots as children.
5. **Idempotency is client-wide** (`Options.Idempotent`). Every upstream driver sets
   `idempotent: true` on the instance. The only per-call use (`unmount`) passes the same value.
   `IdempotentTolerates` is exported so `zfstest` applies the identical rule.
6. **Upstream argv quirks kept:** `-Hp` always on list/get, `-p` always on destroy, `all` for empty
   get lists, default list properties for nil/empty. **Upstream bugs not copied**, with argv
   unchanged for every call upstream drivers make: `zfs get` depth is not offered (upstream
   drops it); `inherit` and `zpool` flags read the constructor options, so they were always off,
   and the port's flags default to off; `zfs upgrade -a` crashed upstream and works here.
   `zpool status`'s "no pools" comparison never matched upstream; the state-line rule alone gives
   the same result.
7. **Tarn additions the clarifications ask for:** `create -s`, `list -s/-S`, `zpool get` (an empty
   stub upstream). All default off or are new methods, so no upstream call changes. `zpool status`
   is ported because upstream implements it and it is read-only. The 22 other `zpool` methods are
   stubs that return `errors.ErrUnsupported`.
8. **Property constants live in `internal/driver/zfs`**, not in the client. They are
   democratic-csi semantics (what the controller stores), while `clients/zfs` is a generic
   `zfs` wrapper that `zfstest` mirrors. Every consumer (zfsgeneric, zfslocal, truenas) already
   imports `driver/zfs` per `ARCHITECTURE.md`. A test parses `docs/compatibility.md` §5, so the
   list cannot drift.
9. **One shared `zfs.API` interface in the client package.** The request requires that `zfstest`
   implements "the same interface". Request 10 may still declare a narrower consumer-side
   interface in `driver/zfs`, and both implementations satisfy it automatically.
10. **`OptionsFromConfig` reads only `zfs.cli.sudoEnabled` and `zfs.cli.paths.*`.** These are
    the keys upstream `controller-zfs-generic/index.js` and `freenas/ssh.js` `getZetabyte` read;
    neither reads `zfs.chroot`, so a zfs-generic or freenas-ssh config that carries it must not
    start chrooting. `OptionsFromConfig` therefore leaves `Chroot` as passed in `defaults`.
    `zfs-local-ephemeral-inline` is the only upstream reader of `zfs.chroot`; its driver request
    sets `Options.Chroot` itself, applies its own path defaults, does not read `sudoEnabled`, and
    drops the chroot (and switches to `/usr/local/bin` paths) when
    `DEMOCRATIC_CSI_IS_CONTAINER=true`, as `zfs-local-ephemeral-inline/index.js` `getZetabyte`
    does. Empty config strings keep the default (upstream's constructor replaces empty paths with
    its defaults). Task 1.6's title still lists `zfs.chroot` among the keys; the spec governs.
11. **Property maps are emitted in sorted key order.** Upstream uses insertion order. Go maps have
    none, and ZFS applies all `-o`/`set` assignments of one command together, so only the argv
    order changes.
12. **zfstest** is a mutex-guarded tree with a creation sequence for ordering and an injectable
    clock for `creation`. It has no goroutines. Its error texts are those of OpenZFS 2.2
    (`lib/libzfs/libzfs_dataset.c`, `libzfs_util.c`), run through the same `Classify`.
    `FailNext` simulates busy datasets. Accounting covers what the controller reads (`used`,
    `available`, `referenced`, `volsize`, `refquota`, `refreservation`). It does not simulate
    compression, real data or `written`.
13. **Fixtures.** `testdata/zfs-list-Hp.txt`, `zfs-get-Hp.txt`, `zpool-list-Hp.txt`,
    `zpool-status.txt` and `testdata/stderr/<sentinel>.txt` each start with a `#` comment naming
    the OpenZFS version. Tests strip that line. ZFS is not in the golden-oracle table: the parsing
    being ported is trivially specified, and the rows come from the tool, not from upstream JS.

## Contract changes

- No change to CSI, volume ids, `volume_context`, config keys or ZFS property names/values.
- Internal Go API: `command.Pipeline`/`PipeRunner` (new; `Local`, `Fake` and `sshexec.Client`
  implement it), the `clients/zfs` API above, and the constants in `driver/zfs`.
- `docs/compatibility.md` gets one Intentional-differences row: `send | receive` runs as two argv
  processes or a quoted remote pipeline with the configured `zfs` path and per-stage chroot, not
  `/bin/sh -c` with `zfs` from `PATH`.

## Risks

- **Fixtures are not recorded from a live host by the factory.** The implementer cannot run
  `zfs`. Fixture rows and stderr strings are transcribed from OpenZFS 2.2 output formats and
  libzfs message strings, and they are marked as such in the comment line. A human should replace
  them with real captures when convenient (request 26 integration tests).
- **Different exit status semantics** for local and ssh pipelines (decision 3).
- **`Paths.ZFS` instead of `zfs` in `send | receive`.** On a host where `/sbin/zfs` does not exist
  but `zfs` is on `PATH`, upstream's pipeline worked while its other commands failed. The port
  fails consistently, and the fix is `zfs.cli.paths.zfs`.
- `zfstest` is a model, not ZFS. Edge cases outside the listed scenarios (bookmarks, holds,
  encryption, `-F` receive) are not simulated and return success or are ignored.
