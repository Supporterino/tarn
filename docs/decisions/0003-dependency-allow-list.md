# 0003. A dependency allow-list instead of ad-hoc additions

Status: proposed (2026-12-10) — set to accepted once reviewed

## Context

The Loomwright Go standard forbids agents from adding modules that `go.mod` does not require.
A port from scratch must add modules; leaving that to each agent would produce three websocket
libraries and two YAML parsers.

## Decision

`docs/toolchain.md` holds the approved modules with minimum versions and the request that first
needs each. Adding a listed module is allowed in any change; anything else needs a new ADR in the
same change. The standard library comes first (slog, uuid, json/v2, os/exec, net/http, hash/crc32).

## Consequences

- `docs/toolchain.md` is one of the workspace instruction files, so every agent reads it.
- Reviewers flag a `go.mod` diff that is not on the list.
