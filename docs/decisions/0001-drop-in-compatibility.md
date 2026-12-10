# 0001. Drop-in compatibility with upstream

Status: proposed (2026-12-10) — set to accepted once reviewed

## Context

Tarn, the Go port, replaces democratic-csi (Node.js, `next` @ `8797b2c`). Thousands of PVs exist whose
`volumeHandle`, `volumeAttributes` and on-array metadata were written by upstream.

## Decision

The port is a drop-in replacement: same flags, env vars, driver config YAML, driver names,
volume and snapshot id formats, ZFS user properties, share naming, `volume_context` keys, log
wording and image layout. The full list is `docs/compatibility.md`, which is a requirement
document, not a guideline. Deliberate breaks are listed there under "Intentional differences" and
each needs an ADR.

## Consequences

- Every request cites the upstream functions it ports and turns their observable behaviour into
  spec scenarios.
- Byte-exact behaviour is tested against values generated from upstream (`hack/golden/`).
- Refactoring the *internals* is free; changing what a storage system or Kubernetes sees is not.
