# command-runner Specification

## Purpose

TBD - created by archiving change add-command-runner-ssh. Update Purpose after archive.

## Requirements

### Requirement: Command and result types

`internal/command` SHALL define `Cmd{Name string; Args []string; Stdin io.Reader; Env []string; Dir string; Sudo bool; Timeout time.Duration}`, `Result{Stdout, Stderr []byte; ExitCode int}` and `Runner` with `Run(ctx, Cmd) (Result, error)`. Every runner SHALL run `Name` with `Args` as separate argv elements and MUST NOT invoke a shell. Replaces the joined strings of upstream `src/utils/zfs_local_exec_client.js` `buildCommand`/`exec`.

#### Scenario: Argument with shell metacharacters is passed verbatim

- **WHEN** `Local.Run` runs `Cmd{Name: "printf", Args: ["%s", "a b;$(x)|'\""]}`
- **THEN** `Result.Stdout` is exactly `a b;$(x)|'"`, `ExitCode` is 0 and the error is nil

#### Scenario: Argument containing a NUL byte is rejected

- **WHEN** any runner in this change receives a `Cmd` whose `Name` or an `Args` element contains `\x00`
- **THEN** `Run` returns a non-nil error that is not an `*ExitError`, and no process or remote session is started

### Requirement: Non-zero exit is an ExitError carrying the result

When the program exits with a non-zero code, `Run` SHALL return the full `Result` and a `*command.ExitError` whose `Result` field holds the same stdout, stderr and exit code. A zero exit SHALL return a nil error. Ports the `reject({code, stdout, stderr})` shape of upstream `src/driver/controller-client-common/index.js` `exec` and `src/utils/mount.js` `exec`.

#### Scenario: false exits 1

- **WHEN** `Local.Run` runs `Cmd{Name: "false"}`
- **THEN** the returned error satisfies `errors.As(err, &*command.ExitError)` with `Result.ExitCode == 1`, and the returned `Result.ExitCode` is 1

#### Scenario: true exits 0

- **WHEN** `Local.Run` runs `Cmd{Name: "true"}`
- **THEN** the error is nil and `Result.ExitCode` is 0

### Requirement: Start failures are plain errors

When the program cannot be started (not found, not executable, invalid `Dir`), `Run` SHALL return a wrapped error that is not an `*ExitError`, with `Result.ExitCode` set to -1. The error MUST wrap the underlying cause so `errors.Is(err, exec.ErrNotFound)` works for a missing program.

#### Scenario: Missing program

- **WHEN** `Local.Run` runs `Cmd{Name: "tarn-no-such-program-xyz"}`
- **THEN** `errors.Is(err, exec.ErrNotFound)` is true, `errors.As(err, &*command.ExitError)` is false and `Result.ExitCode` is -1

### Requirement: Upstream-like error text

`CombinedErrorMessage(Result) string` SHALL return the stderr with surrounding whitespace trimmed followed by ` (exit code N)`, or only `exit code N` when the trimmed stderr is empty. `ExitError.Error()` SHALL return `Process killed due to timeout.` when `TimedOut` is true (wording of upstream `src/utils/zfs.js` `zfsErrorStr`), `process killed: <cause>` when killed by cancellation, and `CombinedErrorMessage(Result)` otherwise. Neither SHALL include argv or env.

#### Scenario: stderr present

- **WHEN** `CombinedErrorMessage(Result{Stderr: []byte("cannot open 'tank/x': dataset does not exist\n"), ExitCode: 1})` is called
- **THEN** it returns `cannot open 'tank/x': dataset does not exist (exit code 1)`

#### Scenario: stderr empty

- **WHEN** `CombinedErrorMessage(Result{Stderr: []byte("  \n"), ExitCode: 2})` is called
- **THEN** it returns `exit code 2`

#### Scenario: Error text excludes arguments

- **WHEN** `Local.Run` runs `Cmd{Name: "false", Args: ["--password", "hunter2"]}`
- **THEN** `err.Error()` is `exit code 1` and does not contain `hunter2`

### Requirement: Output helper

`Output(ctx, r Runner, c Cmd) ([]byte, error)` SHALL call `r.Run(ctx, c)` and return `Result.Stdout` together with the error from `Run` unchanged.

#### Scenario: Stdout returned on success

- **WHEN** `Output` is called with a `Fake` expecting argv `["zfs", "list"]` returning stdout `tank\n`
- **THEN** it returns `[]byte("tank\n")` and a nil error

#### Scenario: Error returned on failure

- **WHEN** `Output` is called with a `Fake` returning `Result{Stdout: "partial", Stderr: "boom", ExitCode: 1}`
- **THEN** it returns `[]byte("partial")` and an `*ExitError` whose `Error()` is `boom (exit code 1)`

### Requirement: Local runner executes argv with stdin, env and dir

`command.Local` SHALL run commands with `exec.CommandContext`, write `Cmd.Stdin` to the process stdin (empty stdin when nil), append `Cmd.Env` entries to the parent environment, run in `Cmd.Dir` when non-empty, and capture stdout and stderr separately and completely.

#### Scenario: Stdin is delivered

- **WHEN** `Local.Run` runs `Cmd{Name: "cat", Stdin: strings.NewReader("line1\nline2\n")}`
- **THEN** `Result.Stdout` is `line1\nline2\n`

#### Scenario: Stdout and stderr are separate

- **WHEN** `Local.Run` runs `Cmd{Name: "cat", Args: ["/tarn-no-such-file"]}`
- **THEN** `Result.Stdout` is empty, `Result.Stderr` is non-empty and mentions `/tarn-no-such-file`, and the error is an `*ExitError`

#### Scenario: Env is appended

- **WHEN** `Local.Run` runs `Cmd{Name: "printenv", Args: ["TARN_TEST_VAR"], Env: ["TARN_TEST_VAR=abc"]}`
- **THEN** `Result.Stdout` is `abc\n`

#### Scenario: Dir is honoured

- **WHEN** `Local.Run` runs `Cmd{Name: "pwd", Dir: d}` with `d` a `t.TempDir()`
- **THEN** `Result.Stdout`, trimmed and with symlinks resolved, equals `d` with symlinks resolved

### Requirement: Local sudo prefix

When `Cmd.Sudo` is true, `Local` SHALL execute argv `[<SudoPath>, "-n", Name, Args...]`, where `SudoPath` defaults to `sudo`. When false, argv SHALL be `[Name, Args...]`. Ports the `options.sudo` handling of upstream `controller-client-common/index.js` `exec` and `mount.js`/`iscsi.js` `exec` (`options.paths.sudo`); `-n` is added so a password prompt fails instead of hanging.

#### Scenario: Default sudo path

- **WHEN** the argv builder of `Local{}` is given `Cmd{Name: "zfs", Args: ["list"], Sudo: true}`
- **THEN** the argv is `["sudo", "-n", "zfs", "list"]` (asserted without executing)

#### Scenario: Configured sudo path

- **WHEN** the argv builder of `Local{SudoPath: "/usr/local/bin/sudo"}` is given `Cmd{Name: "zfs", Args: ["list"], Sudo: true}`
- **THEN** the argv is `["/usr/local/bin/sudo", "-n", "zfs", "list"]`

#### Scenario: No sudo

- **WHEN** the argv builder is given `Cmd{Name: "zfs", Args: ["list"]}`
- **THEN** the argv is `["zfs", "list"]`

### Requirement: Local timeouts kill the process group

`Local` SHALL start each process in its own process group (Unix). The effective timeout is `Cmd.Timeout` when positive, none when negative, and `Local.DefaultTimeout` when zero (0 = none). On expiry it SHALL send SIGTERM to the group (upstream default `killSignal`), then SIGKILL after `KillGrace` (default 5s), and return `*ExitError{TimedOut: true}` with `ExitCode` -1 and `errors.Is(err, command.ErrTimeout)` true.

#### Scenario: Cmd timeout fires

- **WHEN** `Local.Run` runs `Cmd{Name: "sleep", Args: ["30"], Timeout: 100*time.Millisecond}`
- **THEN** `Run` returns in under 5 seconds with an `*ExitError` where `TimedOut` is true, `Result.ExitCode` is -1, `errors.Is(err, command.ErrTimeout)` is true and `err.Error()` is `Process killed due to timeout.`

#### Scenario: Runner default timeout applies

- **WHEN** `Local{DefaultTimeout: 100*time.Millisecond}.Run` runs `Cmd{Name: "sleep", Args: ["30"]}`
- **THEN** it returns in under 5 seconds with `TimedOut` true

#### Scenario: Negative timeout disables the default

- **WHEN** `Local{DefaultTimeout: time.Nanosecond}.Run` runs `Cmd{Name: "true", Timeout: -1}`
- **THEN** the error is nil

### Requirement: Local cancellation kills the process group

When the caller's context is cancelled or its deadline passes before the process exits, `Local` SHALL kill the process group as on timeout and return an `*ExitError` with `TimedOut` false, `ExitCode` -1, and `Err` set to the context error, so `errors.Is(err, context.Canceled)` (or `context.DeadlineExceeded`) is true. A context already done before start SHALL return the context error without starting the process.

#### Scenario: Cancel while running

- **WHEN** `Local.Run` runs `sleep 30` and the context is cancelled 100 ms later
- **THEN** `Run` returns in under 5 seconds, `errors.Is(err, context.Canceled)` is true, the `*ExitError` has `TimedOut` false, and no goroutine is leaked (`goleak`)

#### Scenario: Context already cancelled

- **WHEN** `Local.Run` is called with a cancelled context and `Cmd{Name: "true"}`
- **THEN** it returns an error with `errors.Is(err, context.Canceled)` true and `Result.ExitCode` -1

### Requirement: Default timeouts from environment

`LoadTimeouts(lookupEnv, logger) Timeouts` SHALL read the unprefixed `MOUNT_`, `FILESYSTEM_`, `ISCSI_`, `NVMEOF_`, `RESTIC_` and `KOPIA_DEFAULT_TIMEOUT` (milliseconds). Defaults: Mount, ISCSI, NVMeoF 30s; Restic, Kopia 90s; Filesystem none. A value of only digits SHALL replace the default, except `0`, which keeps it silently; any other non-empty value SHALL log a warning `invalid <VAR> set: <value>` and keep the default. Ports `src/utils/mount.js` (top-level `DEFAULT_TIMEOUT`).

#### Scenario: Nothing set

- **WHEN** `LoadTimeouts` runs with an empty environment
- **THEN** it returns `Mount=30s, Filesystem=0, ISCSI=30s, NVMeoF=30s, Restic=90s, Kopia=90s` and logs nothing

#### Scenario: Valid values

- **WHEN** the environment has `ISCSI_DEFAULT_TIMEOUT=45000` and `FILESYSTEM_DEFAULT_TIMEOUT=120000`
- **THEN** `ISCSI` is 45s, `Filesystem` is 120s and the others keep their defaults

#### Scenario: Invalid value is logged and ignored

- **WHEN** the environment has `MOUNT_DEFAULT_TIMEOUT=30s`
- **THEN** `Mount` is 30s (the default) and one warning record with message `invalid MOUNT_DEFAULT_TIMEOUT set: 30s` is logged

#### Scenario: Zero keeps the default

- **WHEN** the environment has `KOPIA_DEFAULT_TIMEOUT=0`
- **THEN** `Kopia` is 90s and nothing is logged

### Requirement: Fake runner expectations

`command.NewFake(tb testing.TB, opts...)` SHALL return a concurrency-safe `*Fake` implementing `Runner`. `Expect(...Expectation)` registers `Expectation{Argv []string; Stdin *string; Result Result; Err error}`. A call matches when `[Name, Args...]` equals `Argv` exactly and, if `Stdin` is non-nil, the call's full stdin equals it. Each expectation is consumed by one call. Unordered (default) uses the first unconsumed match; `Ordered()` requires the next unconsumed one.

#### Scenario: Unordered matching

- **WHEN** a Fake expects `["zfs","list"]` then `["zpool","list"]` and is called with `zpool list` then `zfs list`
- **THEN** both calls get their canned results and the test does not fail

#### Scenario: Ordered mismatch fails

- **WHEN** a Fake with `Ordered()` expects `["zfs","list"]` then `["zpool","list"]` and is called with `zpool list` first
- **THEN** the fake `testing.TB` records an error naming both the expected and the received argv, and `Run` returns an error wrapping `command.ErrUnexpectedCall`

#### Scenario: Stdin must match

- **WHEN** a Fake expects `["targetcli"]` with `Stdin` `"ls\n"` and is called with stdin `"exit\n"`
- **THEN** the call is unexpected and is reported as in strict mode

### Requirement: Fake canned results

A matched expectation SHALL return its `Result`; when `Result.ExitCode` is non-zero the error SHALL be an `*ExitError` carrying that `Result`, exactly as real runners do. When `Expectation.Err` is non-nil it SHALL be returned as the error with `Result.ExitCode` -1. A context already done SHALL return the context error without consuming or recording anything.

#### Scenario: Non-zero canned exit

- **WHEN** an expectation returns `Result{Stderr: "dataset does not exist", ExitCode: 1}`
- **THEN** `Run` returns that result and an `*ExitError` whose `Error()` is `dataset does not exist (exit code 1)`

#### Scenario: Start failure

- **WHEN** an expectation sets `Err: exec.ErrNotFound`
- **THEN** `Run` returns `errors.Is(err, exec.ErrNotFound)` true and `Result.ExitCode` -1

### Requirement: Fake strict mode

By default a Fake is strict: an unexpected call SHALL be reported with `tb.Errorf` and return an error wrapping `ErrUnexpectedCall`; at `tb.Cleanup` every unconsumed expectation SHALL be reported with `tb.Errorf`. With `Lenient()` neither is reported; unexpected calls still return `ErrUnexpectedCall`. Failures MUST use `Errorf`, never `FailNow`, so calls from other goroutines are safe.

#### Scenario: Unexpected call in strict mode

- **WHEN** a strict Fake with no expectations is called with `zfs destroy tank/a`
- **THEN** the fake `testing.TB` has exactly one recorded error containing `zfs destroy tank/a`, and `Run` returns an error wrapping `ErrUnexpectedCall`

#### Scenario: Unconsumed expectation at cleanup

- **WHEN** a strict Fake expects `["zfs","list"]` and the fake `testing.TB` runs its cleanups without any call
- **THEN** the fake `testing.TB` records one error containing `zfs list`

#### Scenario: Lenient mode

- **WHEN** a Fake with `Lenient()` gets an unexpected call and has an unconsumed expectation at cleanup
- **THEN** the fake `testing.TB` records no error and the call returns an error wrapping `ErrUnexpectedCall`

### Requirement: Fake call recorder

`Fake.Calls()` SHALL return a copy of every call received in order, expected or not, as `Call{Cmd Cmd; Stdin []byte}` where `Cmd` keeps `Name`, `Args`, `Env`, `Dir`, `Sudo` and `Timeout` and `Stdin` holds the bytes read (the stored `Cmd.Stdin` is nil).

#### Scenario: Calls are recorded with flags

- **WHEN** a Fake receives `Cmd{Name: "zfs", Args: ["list"], Sudo: true, Stdin: strings.NewReader("x")}`
- **THEN** `Calls()` has one entry with `Cmd.Name` `zfs`, `Cmd.Args` `["list"]`, `Cmd.Sudo` true and `Stdin` `[]byte("x")`

#### Scenario: Concurrent calls

- **WHEN** 20 goroutines each call a lenient Fake once under `-race`
- **THEN** `Calls()` has 20 entries and the race detector reports nothing

### Requirement: Pipeline type and PipeRunner interface

`internal/command` SHALL define `Pipeline{From, To Cmd; Timeout time.Duration}` and `PipeRunner` with `RunPipeline(ctx, Pipeline) (Result, error)`: `From`'s stdout feeds `To`'s stdin. `Pipeline.Validate()` SHALL reject, with a plain error, a non-nil `To.Stdin`, a non-empty `Dir` in either stage, or a NUL byte. Stage `Timeout` fields are ignored. `Pipeline.Timeout` follows the `Cmd.Timeout` rule. Replaces upstream `src/utils/zfs.js` `send_receive` (`/bin/sh -c '… | …'`).

#### Scenario: To with stdin rejected

- **WHEN** `Validate` runs on a `Pipeline` whose `To.Stdin` is `strings.NewReader("x")`
- **THEN** it returns a non-nil error that is not an `*ExitError`

#### Scenario: Dir rejected

- **WHEN** `Validate` runs on a `Pipeline` whose `From.Dir` is `/tmp`
- **THEN** it returns a non-nil error

### Requirement: Local pipeline

`Local.RunPipeline` SHALL validate first, then start both stages as argv (each with its own sudo prefix and env) joined by an OS pipe, without a shell. `Result.Stdout` is `To`'s stdout. `Stderr` is `From`'s stderr followed by `To`'s. `ExitCode` is `To`'s if non-zero, else `From`'s. It SHALL return an `*ExitError` when either stage exits non-zero. A start failure of either stage is a plain error, and the other stage is killed.

#### Scenario: Data flows through

- **WHEN** `Local.RunPipeline` runs `From: printf "a\nb\n"`, `To: cat`
- **THEN** `Result.Stdout` is `a\nb\n` and the error is nil

#### Scenario: From fails

- **WHEN** `From` is `cat /tarn-no-such-file` and `To` is `cat`
- **THEN** the error is an `*ExitError`, `Result.ExitCode` is 1 and `Result.Stderr` mentions `/tarn-no-such-file`

#### Scenario: To fails

- **WHEN** `From` is `printf x` and `To` is `false`
- **THEN** the error is an `*ExitError` with `Result.ExitCode` 1

### Requirement: Local pipeline timeout and cancellation

On `Pipeline.Timeout` expiry, or `Local.DefaultTimeout` when it is zero, `Local.RunPipeline` SHALL kill both stages' process groups as `Run` does. It SHALL return `*ExitError{TimedOut: true}` with `ExitCode` -1. On context cancellation it SHALL kill both and return an `*ExitError` wrapping the context error. No goroutine may leak.

#### Scenario: Timeout kills both stages

- **WHEN** `Local.RunPipeline` runs `From: sleep 30`, `To: cat` with `Timeout: 100*time.Millisecond`
- **THEN** it returns in under 5 seconds, `errors.Is(err, command.ErrTimeout)` is true and `goleak` finds no leaked goroutine

#### Scenario: Cancellation

- **WHEN** the context is cancelled 100 ms into `From: sleep 30`, `To: cat`
- **THEN** `errors.Is(err, context.Canceled)` is true

### Requirement: Fake pipeline

`Fake.RunPipeline` SHALL validate, then match one expectation whose `Argv` is `From`'s argv, then `"|"`, then `To`'s argv. `Expectation.Stdin` is matched against `From.Stdin`. Results, errors, strict and lenient reporting work as for `Run`. It SHALL record two `Call`s in order, `From` then `To`.

#### Scenario: Matched pipeline

- **WHEN** a Fake expects `["zfs", "send", "tank/a@s", "|", "zfs", "receive", "tank/b"]` and `RunPipeline` is called with those stages
- **THEN** the call returns the canned result, and `Calls()` holds two entries with names `zfs` and args `["send","tank/a@s"]` and `["receive","tank/b"]`

#### Scenario: Unexpected pipeline

- **WHEN** a strict Fake with no expectations gets that pipeline
- **THEN** the fake `testing.TB` records an error containing `zfs send tank/a@s | zfs receive tank/b`, and the error wraps `ErrUnexpectedCall`
