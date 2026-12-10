# 0014. One request per change, upstream as an in-repo reference

Status: proposed (2026-12-10) — set to accepted once reviewed

## Context

Loomwright runs one OpenSpec change at a time, with one human approval per change. Agents need the
upstream code to port it.

## Decision

The port is split into the ordered requests in `docs/requests/` (see `docs/roadmap.md`), each
sized for one change. A read-only snapshot of upstream lives in `reference/democratic-csi` and stays
in the Graphify graph. Requests cite upstream by path and function name.

## Consequences

- Reviewers compare Go against the cited JavaScript.
- `reference/` is deleted when the roadmap is done.
