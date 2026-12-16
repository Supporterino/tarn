## ADDED Requirements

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
