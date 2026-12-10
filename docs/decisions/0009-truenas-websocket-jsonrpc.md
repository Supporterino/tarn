# 0009. TrueNAS over websocket JSON-RPC only

Status: proposed (2026-12-10) — set to accepted once reviewed

## Context

On `next`, every TrueNAS driver talks to `/api/current` over a websocket (JSON-RPC 2.0); the
REST client in `src/driver/freenas/http/` is unused. TrueNAS deprecated its REST API in 25.04
and removed it in TrueNAS 26. TrueNAS 26 also added `auth.login_ex` (SCRAM-SHA-512 mutual
authentication for API keys) and deprecated `auth.login` and `auth.login_with_api_key` for removal
in TrueNAS 27.

## Decision

`internal/clients/truenas` is a JSON-RPC 2.0 client over `github.com/coder/websocket` with:
connect-on-demand and reconnect with backoff; authentication with `auth.login_ex` where the
server offers it, falling back to upstream's `auth.login_with_api_key` / `auth.login` on older
releases (an API key over plain `ws://` is refused, as upstream); per-call timeouts from `ctx`,
`core.job_wait`-style job polling, version detection, and typed methods for exactly the calls the
drivers make. Tests replay recorded transcripts against an in-process server.

## Consequences

- No REST code path; older FreeNAS releases without `/api/current` are not supported (upstream
  `next` does not support them either).
