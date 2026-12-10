# 0011. Linux in production, darwin for development, Windows for nodes

Status: proposed (2026-12-10) — set to accepted once reviewed

## Context

The gates run on the developer's machine (macOS). Upstream runs on Linux and on Windows nodes.

## Decision

Every package builds and its unit tests pass on darwin and linux. OS-specific code sits in
`_linux.go`/`_windows.go` with an `_other.go` stub returning `errors.ErrUnsupported`. Root- or
tool-dependent tests are integration tests (`TARN_INTEGRATION=1`, build tag
`integration`). `GOOS=windows go build ./...` must succeed from request 23 on; CI checks it.

## Consequences

- Agents can verify everything locally.
- Linux-only behaviour is covered by fakes in unit tests and by integration tests in CI.
