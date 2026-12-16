## ADDED Requirements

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
