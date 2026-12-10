# 0006. Run tools as argv, never through a shell

Status: proposed (2026-12-10) — set to accepted once reviewed

## Context

The driver's job is running storage tools with user-influenced input (dataset names, share
names, CHAP secrets). Upstream builds command strings in several places.

## Decision

All tool execution goes through `command.Runner` with `Cmd{Name, Args, Stdin, Env, Sudo}`.
Locally that is `exec.CommandContext`; over ssh the argv is quoted for the remote POSIX shell in
exactly one function in `internal/sshexec`. Scripts upstream pipes to `targetcli`, `nvmetcli` or
`pcs` are passed on stdin. gosec G204 is disabled in `.golangci.yml` for that reason, and only
that rule.

## Consequences

- Injection is impossible by construction outside the one quoting function, which has its own
  fuzz test.
- Tests script `command.Fake` with exact argv, which doubles as documentation of what runs.
