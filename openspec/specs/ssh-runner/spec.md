# ssh-runner Specification

## Purpose

TBD - created by archiving change add-command-runner-ssh. Update Purpose after archive.

## Requirements

### Requirement: sshConnection options

`sshexec.DecodeOptions(cfg *config.Config) (Options, error)` SHALL decode the `sshConnection` section: `host`, `port` (default 22), `username`, `password`, `privateKey`, `passphrase`, `keepaliveInterval` (ms, default 10000 when absent, 0 disables), `readyTimeout` (ms, default 20000), `hostKey`, `knownHostsFile`. Unknown keys SHALL be ignored. Ports the option handling of upstream `src/utils/zfs_ssh_exec_client.js` `SshClient` constructor (ssh2 defaults).

#### Scenario: Upstream example config

- **WHEN** `DecodeOptions` reads `reference/democratic-csi/examples/zfs-generic-iscsi.yaml` loaded with `config.Load`
- **THEN** `Host` is `server address`, `Port` 22, `Username` `root`, `PrivateKey` starts with `-----BEGIN RSA PRIVATE KEY-----`, keep-alive interval 10s and ready timeout 20s

#### Scenario: Explicit zero keep-alive

- **WHEN** `sshConnection` has `keepaliveInterval: 0`
- **THEN** the decoded keep-alive interval is 0 (keep-alives disabled), not the 10000 ms default

#### Scenario: Numeric password after JSON coercion

- **WHEN** `sshConnection.password` is the YAML string `"123456"`, which config loading coerces to the number 123456
- **THEN** `Options.Password` is the string `123456`

#### Scenario: Invalid type

- **WHEN** `sshConnection.port` is the string `twenty-two`
- **THEN** `DecodeOptions` returns an error naming `sshConnection.port`

### Requirement: Client construction validates without connecting

`sshexec.New(opts Options, deps Deps) (*Client, error)` SHALL validate the options and MUST NOT dial. It SHALL fail when `host` is empty, when both `hostKey` and `knownHostsFile` are set, when `hostKey` is not a valid authorized_keys line, when `knownHostsFile` cannot be read or parsed, or when `privateKey` cannot be parsed (encrypted keys need `passphrase`). Error messages name the offending key.

#### Scenario: Missing host

- **WHEN** `New` is called with an empty `Host`
- **THEN** it returns an error containing `sshConnection.host`

#### Scenario: Both host key settings

- **WHEN** `New` is called with both `HostKey` and `KnownHostsFile` set
- **THEN** it returns an error naming both keys

#### Scenario: No dial at construction

- **WHEN** `New` is called with a valid `Host` pointing at a test server
- **THEN** the server has accepted no TCP connection after `New` returns

#### Scenario: Encrypted key with passphrase

- **WHEN** `New` gets a passphrase-encrypted ed25519 `PrivateKey` and the matching `Passphrase`
- **THEN** it returns a client without error, and a later `Run` authenticates with that key

### Requirement: Authentication

The client SHALL offer public-key authentication when `privateKey` is set and password authentication when `password` is set, public key first, as ssh2 does in upstream `zfs_ssh_exec_client.js` `connect`. Authentication failure SHALL make `Run` return an error and SHALL NOT be retried in a loop.

#### Scenario: Password auth

- **WHEN** the test server accepts user `root` with password `s3cret!` and the client is configured with those
- **THEN** `Run` of `echo hi` succeeds with stdout `hi\n`

#### Scenario: Key auth

- **WHEN** the test server accepts only an ed25519 public key generated in the test and the client has the matching private key in OpenSSH PEM form
- **THEN** `Run` succeeds

#### Scenario: Wrong password

- **WHEN** the client uses password `wrong-pass-123` and the server rejects it
- **THEN** `Run` returns an error that is not an `*command.ExitError` and whose text does not contain `wrong-pass-123`

### Requirement: Host key policy

Without `hostKey` and `knownHostsFile` the client SHALL accept any server host key (upstream ssh2 default, no `hostVerifier`). With `hostKey` it SHALL accept only that key. With `knownHostsFile` it SHALL accept only keys listed for `[host]:port` (or `host` on port 22) in that OpenSSH known_hosts file. A rejected key SHALL fail `Run` with an error mentioning host key verification.

#### Scenario: Default accepts any key

- **WHEN** the client has no host key settings and the server presents a freshly generated key
- **THEN** `Run` succeeds

#### Scenario: Pinned key matches

- **WHEN** `hostKey` is the server's public key in authorized_keys form
- **THEN** `Run` succeeds

#### Scenario: Pinned key mismatch

- **WHEN** `hostKey` is a different ed25519 public key
- **THEN** `Run` fails with an error containing `host key` and the server executes no command

#### Scenario: known_hosts

- **WHEN** `knownHostsFile` is a temp file listing `[127.0.0.1]:<port>` with the server key, and a second client uses a file listing another key
- **THEN** the first client's `Run` succeeds and the second's fails with a host key error

### Requirement: Lazy shared connection

The client SHALL dial on the first `Run`, not before, and SHALL reuse that one connection for later and concurrent `Run` calls; concurrent first calls SHALL share a single dial. Ports `zfs_ssh_exec_client.js` `connect`/`_rexec`.

#### Scenario: One connection for many commands

- **WHEN** 10 `Run` calls are made concurrently on a fresh client
- **THEN** all succeed and the test server counts exactly 1 TCP connection and 10 exec sessions

### Requirement: SSH_REUSE_CONNECTION

Connection reuse SHALL be on unless `SSH_REUSE_CONNECTION` (unprefixed, read through `Deps.LookupEnv` at `New`) is exactly `0`; then each `Run` SHALL dial its own connection and close it after the command. Ports `zfs_ssh_exec_client.js` `exec`/`_nexec`.

#### Scenario: Reuse disabled

- **WHEN** `SSH_REUSE_CONNECTION=0` and 3 sequential `Run` calls are made
- **THEN** the server counts 3 TCP connections and each is closed after its command

#### Scenario: Other values keep reuse

- **WHEN** `SSH_REUSE_CONNECTION` is `1`, `false` or unset and 3 sequential `Run` calls are made
- **THEN** the server counts 1 TCP connection

### Requirement: One session per command

Each `Run` SHALL open a new exec session, send `Cmd.Stdin` (then EOF), and collect stdout and stderr separately. Exit status 0 SHALL return a nil error; a non-zero status SHALL return an `*command.ExitError` with that `ExitCode`; an exit signal SHALL give `ExitCode` -1. Ports the `{stdout, stderr, code, signal}` result of `zfs_ssh_exec_client.js` `_rexec`.

#### Scenario: Exit code and stderr

- **WHEN** the server answers command `fail` by writing `bad thing\n` to stderr and exiting 3
- **THEN** `Run` returns `Result{Stderr: "bad thing\n", ExitCode: 3}` and an `*ExitError` whose `Error()` is `bad thing (exit code 3)`

#### Scenario: Stdin reaches the remote command

- **WHEN** `Run` sends `Cmd{Name: "cat", Stdin: strings.NewReader("abc")}` to a server that echoes stdin
- **THEN** `Result.Stdout` is `abc`

### Requirement: Remote command line

The remote command line SHALL be `QuoteCommand(argv)` where argv is `[SudoPath, "-n"]` when `Cmd.Sudo` (SudoPath from `Deps`, default `sudo`), then `["env", K=V…]` when `Cmd.Env` is set, then `[Name, Args...]`; a non-empty `Cmd.Dir` SHALL prefix `cd <quoted dir> && `. Env entries not of the form `NAME=value` with `NAME` matching `[A-Za-z_][A-Za-z0-9_]*` SHALL be rejected before any session opens.

#### Scenario: Sudo, env and dir

- **WHEN** `Run` gets `Cmd{Name: "zfs", Args: ["list", "a b"], Sudo: true, Env: ["LANG=C"], Dir: "/tmp/x y"}`
- **THEN** the server receives exactly `cd '/tmp/x y' && sudo -n env LANG=C zfs list 'a b'`

#### Scenario: Invalid env entry

- **WHEN** `Run` gets `Cmd{Name: "zfs", Env: ["1BAD=x"]}`
- **THEN** it returns an error and the server receives no exec request

### Requirement: POSIX quoting

`QuoteCommand(argv []string) string` SHALL be the only function turning argv into a remote command line (ADR 0006). Words SHALL be joined by one space; a word of only `[A-Za-z0-9_@%+=:,./-]` stays bare, an empty word becomes `''`, any other word is wrapped in single quotes with each `'` written as `'\''`. Replaces the unescaped `buildCommand` of upstream `zfs_ssh_exec_client.js`.

#### Scenario: Examples

- **WHEN** `QuoteCommand` gets `["zfs", "set", "a=b c", "", "it's", "$HOME"]`
- **THEN** it returns `zfs set 'a=b c' '' 'it'\''s' '$HOME'`

#### Scenario: Round trip fuzz

- **WHEN** a fuzz test splits its input on `\x00` into an argv, quotes it with `QuoteCommand` and parses the result with a test-only POSIX word splitter (single quotes, double quotes, backslash; no shell)
- **THEN** the parsed argv equals the input argv for every input

### Requirement: Reconnect on a broken connection

When the shared connection is closed or broken, the next `Run` SHALL discard it, dial a new connection and run the command. If opening the session fails on a connection that was believed open, the client SHALL redial once and retry the session once. A command that already started MUST NOT be retried; losing the connection mid-command SHALL return an error that is not an `*ExitError`. Ports the retry in `zfs_ssh_exec_client.js` `_rexec`.

#### Scenario: Server drops the connection between commands

- **WHEN** the server closes the TCP connection after the first command completes and a second `Run` follows
- **THEN** the second `Run` succeeds and the server counts 2 TCP connections

#### Scenario: Connection lost mid-command

- **WHEN** the server closes the connection while command `hang` runs
- **THEN** `Run` returns a non-`*ExitError` error, the command is not sent again, and a following `Run` succeeds on a new connection

### Requirement: Keep-alives

With a positive keep-alive interval the client SHALL send a `keepalive@openssh.com` global request with want-reply on the shared connection every interval. After 3 consecutive failed or unanswered keep-alives (ssh2 `keepaliveCountMax`) it SHALL close the connection so the next `Run` reconnects. Keep-alives SHALL stop when the connection closes.

#### Scenario: Keep-alives are sent

- **WHEN** the interval is 20 ms and the connection is idle for 200 ms after one `Run`
- **THEN** the server has received at least 3 `keepalive@openssh.com` requests

#### Scenario: Unanswered keep-alives close the connection

- **WHEN** the server stops replying to global requests and the interval is 20 ms
- **THEN** within 1 second the client closes the connection, and the next `Run` dials a new one

### Requirement: Ready timeout

Dialling plus the ssh handshake and authentication SHALL complete within `readyTimeout` (ssh2 `readyTimeout`, default 20000 ms) and within the caller's context; otherwise `Run` SHALL fail with an error that mentions the timeout and close the TCP connection.

#### Scenario: Server never completes the handshake

- **WHEN** a listener accepts TCP but never speaks ssh and `readyTimeout` is 100 ms
- **THEN** `Run` returns within 2 seconds with an error containing `timeout`

### Requirement: Remote timeout and cancellation

`Cmd.Timeout` (positive) SHALL bound a remote command; on expiry or caller cancellation the client SHALL send signal `KILL` to the session, close the session and return an `*command.ExitError` with `ExitCode` -1 and `TimedOut`/`Err` set as for `command.Local`. The shared connection SHALL stay usable.

#### Scenario: Timeout

- **WHEN** `Run` sends `hang` with `Timeout: 100*time.Millisecond`
- **THEN** it returns within 2 seconds with `TimedOut` true and `errors.Is(err, command.ErrTimeout)`, and a following `Run` on the same connection succeeds

#### Scenario: Cancellation

- **WHEN** the context of a `hang` command is cancelled after 100 ms
- **THEN** `Run` returns with `errors.Is(err, context.Canceled)` true

### Requirement: Secrets are redacted

`password`, `passphrase` and `privateKey` MUST NOT appear in any log record, any error returned by `DecodeOptions`, `New` or `Run`, or `fmt` output (`%v`, `%+v`, `%#v`) and `slog` output of `Options`, where they SHALL render as `redacted` when set. Logs SHALL name only host, port and username.

#### Scenario: Formatting options

- **WHEN** `Options{Host: "h", Password: "pw-123", PrivateKey: "KEYDATA"}` is formatted with `%v`, `%+v`, `%#v` and logged with `slog`
- **THEN** no output contains `pw-123` or `KEYDATA`, and each contains `redacted`

#### Scenario: Errors and logs during failures

- **WHEN** a client with password `pw-123` and an unparsable private key `KEYDATA-garbage` is created, and another with password `pw-123` fails authentication, with logs captured at the most verbose level
- **THEN** no returned error and no captured log line contains `pw-123` or `KEYDATA-garbage`

### Requirement: Close

`Client.Close()` SHALL close the shared connection, stop keep-alives and make later `Run` calls fail with `sshexec.ErrClosed`; it SHALL be safe to call more than once and leave no goroutine running.

#### Scenario: Close stops everything

- **WHEN** a client runs one command, then `Close` is called twice
- **THEN** both calls return nil, a later `Run` returns an error wrapping `ErrClosed`, and `goleak` reports no leaked goroutine

### Requirement: Remote pipeline

`sshexec.Client` SHALL implement `command.PipeRunner`. `RunPipeline` SHALL validate the pipeline, then send one remote line: the remote line of `From` (sudo, env, program, all through `QuoteCommand`), then ` | `, then the remote line of `To`. Execution is as `Run`, with `Pipeline.Timeout` as the timeout. The exit status is the remote shell's, which is `To`'s, as with upstream's `/bin/sh -c`. Replaces `src/utils/zfs.js` `send_receive` over `ZfsSshProcessManager`.

#### Scenario: Line sent to the server

- **WHEN** `RunPipeline` runs `From: Cmd{Name: "zfs", Args: ["send", "tank/a@s"], Sudo: true}`, `To: Cmd{Name: "zfs", Args: ["receive", "tank/b c"], Sudo: true}` against the test server
- **THEN** the server receives exactly `sudo -n zfs send tank/a@s | sudo -n zfs receive 'tank/b c'`

#### Scenario: Non-zero status

- **WHEN** the server answers the pipeline line with exit status 1 and stderr `cannot receive new filesystem stream: destination 'tank/b' exists`
- **THEN** `RunPipeline` returns an `*command.ExitError` with `Result.ExitCode` 1 and that stderr

#### Scenario: Invalid pipeline opens no session

- **WHEN** `To.Dir` is non-empty
- **THEN** `RunPipeline` returns a plain error and the server sees no session
