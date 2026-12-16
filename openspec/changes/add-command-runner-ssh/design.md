# Design: add-command-runner-ssh

## Context

Upstream runs programs four different ways: `LocalCliExecClient.exec` (`cp.exec` of an unescaped
string, no timeout, rejects *and* resolves on error), `SshClient` (ssh2, `_rexec` on one shared
connection or `_nexec` per command when `SSH_REUSE_CONNECTION == "0"`, resolves
`{stdout, stderr, code, signal}` even on failure, retries forever on `Not connected`), and an
`exec` per utility (`controller-client-common`, `mount.js`, `iscsi.js`, `nvmeof.js`, `restic.js`,
`kopia.js`) that `spawn`s argv, optionally prefixes `sudo`, kills with SIGTERM on `options.timeout`
and rejects `{code, stdout, stderr}` on a non-zero exit. Tarn replaces all of them with one
`command.Runner` (ADR 0006), a local implementation, an ssh implementation and a strict fake.
Nothing imports these packages yet; requests 05, 06, 11, 16 and 18 do.

## API

```go
// internal/command
type Cmd struct {
	Name    string
	Args    []string
	Stdin   io.Reader     // nil: empty stdin
	Env     []string      // "K=V", appended to the parent env (Local) / via `env` (ssh)
	Dir     string
	Sudo    bool
	Timeout time.Duration // >0 bound, 0 runner default, <0 none
}
type Result struct{ Stdout, Stderr []byte; ExitCode int } // -1: not started / killed / signalled
type Runner interface{ Run(ctx context.Context, c Cmd) (Result, error) }

type ExitError struct {
	Result   Result
	TimedOut bool  // the command's own timeout fired
	Err      error // ErrTimeout, ctx.Err(), or nil for a plain non-zero exit
}
func (e *ExitError) Error() string
func (e *ExitError) Unwrap() error
var ErrTimeout, ErrUnexpectedCall error

func Output(ctx context.Context, r Runner, c Cmd) ([]byte, error)
func CombinedErrorMessage(r Result) string

type Local struct {
	SudoPath       string        // default "sudo"
	DefaultTimeout time.Duration // applied when Cmd.Timeout == 0
	KillGrace      time.Duration // SIGTERM → SIGKILL, default 5s (exec.Cmd.WaitDelay)
}
type Timeouts struct{ Mount, Filesystem, ISCSI, NVMeoF, Restic, Kopia time.Duration }
func LoadTimeouts(lookupEnv func(string) (string, bool), logger *slog.Logger) Timeouts

func NewFake(tb testing.TB, opts ...FakeOption) *Fake // Ordered(), Lenient()
type Expectation struct{ Argv []string; Stdin *string; Result Result; Err error }
func (f *Fake) Expect(e ...Expectation)
func (f *Fake) Calls() []Call // Call{Cmd Cmd; Stdin []byte}

// internal/sshexec
type Options struct{ Host string; Port int; Username, Password, PrivateKey, Passphrase string;
	KeepaliveInterval, ReadyTimeout time.Duration; HostKey, KnownHostsFile string }
func DecodeOptions(cfg *config.Config) (Options, error)
type Deps struct{ Logger *slog.Logger; LookupEnv func(string) (string, bool); SudoPath string }
func New(opts Options, deps Deps) (*Client, error) // implements command.Runner
func (c *Client) Close() error
var ErrClosed error
func QuoteCommand(argv []string) string
```

## Decisions

1. **Non-zero exit is an error (`*ExitError`), and the `Result` is returned too.** Matches the
   utility `exec`s that reject `{code, stdout, stderr}`; callers that need the code (zfs "dataset
   does not exist") use `errors.As`. Rejected: resolving with a code like `SshClient`, because
   every caller would have to remember to check it.
2. **Error text never contains argv or env.** Upstream logs argv only after tool-specific
   redaction (`mount.js` `password=`, `iscsi.js` `node.session.auth.password`). Runners therefore
   do not log commands at all; the request-06+ wrappers log their own redacted line, as upstream
   utilities do. `CombinedErrorMessage` is `<trimmed stderr> (exit code N)` / `exit code N`;
   timeouts say `Process killed due to timeout.` (`zfs.js` `zfsErrorStr`).
3. **Per-tool timeouts are per runner, not keyed by tool name.** Upstream applies a timeout per
   utility class (`mount.js` for mount/umount/findmnt, `iscsi.js` for iscsiadm, …), not per
   binary. `Cmd` has no tool field, so `LoadTimeouts` returns a `Timeouts` struct and each later
   wrapper builds `Local{DefaultTimeout: t.ISCSI}`. Rejected: a name→timeout map in `Local`
   (fragile: `mount.js` runs several binaries, and sudo/chroot change the name).
4. **One parse rule for all six timeout variables:** digits only, `0` keeps the default, anything
   else logs `invalid <VAR> set: <value>` and keeps the default (the `mount.js` rule). Upstream's
   other utilities pass the raw env string to `spawn`, which rejects a string timeout, so any
   value set there broke the tool; the stricter rule is the only meaningful one.
   `FILESYSTEM_DEFAULT_TIMEOUT` is applied when set; upstream left it commented out, so its
   default stays "no timeout".
5. **Process group + SIGTERM then SIGKILL.** `SysProcAttr.Setpgid` and `exec.Cmd.Cancel` signal
   `-pid` (`local_unix.go`, build tag `unix`); `WaitDelay = KillGrace` escalates. `local_other.go`
   (`!unix`, i.e. Windows) kills the process only — Windows nodes still need `Local`, so it is not
   an `ErrUnsupported` stub. No grandchild test: spawning one would need a shell.
6. **`sudo -n`** (request) with a configurable path; upstream's `sudo` without `-n` could hang on a
   password prompt. The sudo path is a runner field; request 05 feeds `zfs.cli.paths.sudo`.
7. **Fake is strict by default**, reports with `tb.Errorf` (never `FailNow`, so calls from server
   goroutines are safe), matches `[Name, Args...]` exactly and only matches stdin when the
   expectation sets it. Sudo/env/dir are not part of matching; tests assert them via `Calls()`.
   Fake self-tests use a struct embedding `testing.TB` that records `Errorf` and runs `Cleanup`
   functions on demand.
8. **`SSH_REUSE_CONNECTION`:** reuse unless the value is exactly `0` — this is upstream's actual
   rule (`exec`), and the intake answer ("reuse on default") agrees. Read once at `New` through
   `Deps.LookupEnv`; no package state.
9. **No global pool.** "One connection per config" = one `*Client` per `sshConnection`, holding at
   most one connection; the driver owns and shares that client. A package-level pool would be
   mutable global state (AGENTS.md).
10. **Reconnect once, never re-run a started command.** Upstream loops forever on `Not connected`;
    the port redials once when opening the session fails and otherwise returns the error, so
    non-idempotent commands (`zfs destroy`) never run twice.
11. **Keep-alive** = `keepalive@openssh.com` with want-reply every interval, close after 3
    consecutive failures (ssh2 `keepaliveCountMax` default 3); `readyTimeout` default 20000 ms
    (ssh2 default, https://github.com/mscdex/ssh2#client-methods). Handshake deadline is set on the
    `net.Conn`, since `ssh.ClientConfig.Timeout` only covers the TCP dial.
12. **Env and dir over ssh** use `env K=V … cmd` and `cd <dir> && …` in the quoted line, because
    sshd's default `AcceptEnv` refuses `Setenv`. Env names are validated so an entry cannot turn
    into the command word. Consequence: env values are visible in the remote process list (noted
    in the `Cmd.Env` doc comment).
13. **Quoting:** bare for `[A-Za-z0-9_@%+=:,./-]+`, `''` for empty, single quotes with `'\''`
    otherwise. Only `QuoteCommand` does this; the fuzz test round-trips through a test-only POSIX
    word splitter (no shell). NUL bytes are rejected by `Run` before quoting.
14. **Option decoding** accepts JSON numbers for string keys (`password: "123456"` becomes a number
    after upstream's JSON coercion; JS `String()` text is used) and numbers for `port`, ms
    durations. `passphrase` is included although the request does not list it: ssh2 receives the
    whole `sshConnection` object upstream, so encrypted keys work there and must keep working.
15. **Host keys:** default accept-any (ssh2 without `hostVerifier`); `hostKey` (authorized_keys
    line, `ssh.FixedHostKey`) or `knownHostsFile` (`x/crypto/ssh/knownhosts`), mutually exclusive.
    These are Tarn-only keys under `sshConnection`, not under top-level `tarn` as
    `docs/compatibility.md` §2 asks — the request names them there and upstream ignores them, so
    ADR 0018 records the exception and the compatibility page documents both keys. There is no
    `docs/user` config reference yet (request 26); the doc comments on `Options` are the source
    it will be generated from.
16. **Redaction:** `Options` implements `String`, `GoString` and `slog.LogValuer` with secrets as
    `redacted`; key-parse errors are re-created with fixed text instead of wrapping parser output.
    Logs (debug: connect, reconnect, close) carry only host, port, username.
17. **Tests:** an in-process server (`server_test.go`) on `127.0.0.1:0` built with
    `x/crypto/ssh`, with host and client keys generated in the test (no committed keys). It parses
    each exec request with the test word splitter and dispatches to scripted handlers (`echo`,
    `cat`, `fail`, `hang`, drop-connection, ignore-keepalive); it never runs a program. It counts
    TCP connections, sessions and keep-alives. `goleak.VerifyTestMain` in both packages.
    `command.Local` tests use `true`, `false`, `printf`, `cat`, `printenv`, `pwd`, `sleep` by argv.

## Contract changes

None to CSI, volume ids, ZFS properties or `volume_context`. New optional config keys
`sshConnection.hostKey`, `sshConnection.knownHostsFile`; `sshConnection.passphrase` now honoured
(as upstream). Go API above becomes the base for requests 05+.

## Risks

- Behaviour differences, all deliberate: one redial instead of an endless retry; `sudo -n`; strict
  timeout-variable parsing; `FILESYSTEM_DEFAULT_TIMEOUT` now honoured; numeric passwords accepted.
- `x/crypto/ssh` and ssh2 may differ in offered algorithms; old appliances with only legacy
  algorithms (ssh-rsa SHA-1, CBC ciphers) may fail to connect. Not covered by unit tests; request
  26's integration tests should cover real TrueNAS/ZFS hosts.
- Keep-alive and reconnect tests use real time with short intervals on loopback sockets
  (`testing/synctest` cannot bubble real network I/O); they assert generous upper bounds to stay
  stable under `-race`.
