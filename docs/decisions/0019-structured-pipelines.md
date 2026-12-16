# 0019. Structured two-stage pipelines

Status: proposed (2026-12-16) — set to accepted once reviewed

## Context

Upstream `src/utils/zfs.js` `send_receive` runs `/bin/sh -c '<sudo> zfs send … | <sudo> zfs receive …'`.
It is the only pipeline the zfs drivers need: detached volumes and snapshots copy a snapshot
into a new dataset. ADR 0006 forbids shell strings.

## Decision

Extend ADR 0006 with one structured shape, `command.Pipeline{From, To Cmd; Timeout}`, run through
`command.PipeRunner`.

- `command.Local` runs two processes joined by an `os.Pipe`, each in its own process group;
  a timeout or cancellation kills both.
- `command.Fake` scripts it as one expectation, `From… "|" To…`.
- `sshexec.Client` sends one remote line, `remoteLine(From) + " | " + remoteLine(To)`, built with
  the same `QuoteCommand` as every other command.
- `Pipeline.Validate` rejects `To.Stdin`, any `Dir` (so the remote line is never `cd … && a | b`)
  and NUL bytes.
- The zfs client gives each stage its own chroot and sudo prefix and uses `zfs.cli.paths.zfs`,
  instead of upstream's chroot around `/bin/sh` and a bare `zfs`.

## Consequences

- There is still no shell locally and one quoting function remotely.
- Exit status differs by transport: locally the call fails if either stage fails; over ssh the
  remote shell reports the status of `To` (there is no portable `pipefail`; upstream behaves the
  same). In practice `receive` fails when `send` does.
- A host where `zfs` is only on `PATH` needs `zfs.cli.paths.zfs`. Upstream's pipeline happened to
  work there while its other commands failed.
- Only two stages; this is not a general pipeline facility.
