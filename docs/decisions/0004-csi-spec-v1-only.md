# 0004. Serve csi.v1 from spec v1.14.0; --csi-version gates capabilities

Status: proposed (2026-12-10) — set to accepted once reviewed

## Context

Upstream loads one of 14 `.proto` files chosen by `--csi-version`, but always resolves the
`csi.v1` package from it, so the 0.x protos (package `csi.v0`) never worked. CSI v1.x is
wire-compatible across minors.

## Decision

The port compiles against `github.com/container-storage-interface/spec` v1.14.0 and serves the
Identity, Controller and Node services. `--csi-version` is still required and validated, and it
gates advertised capabilities exactly where upstream calls `semver.satisfies(csiVersion, ...)`.
RPCs added in v1.12–1.14 (GroupController, SnapshotMetadata, GetSnapshot, health, modify) return
`UNIMPLEMENTED` until a request implements them.

## Consequences

- One generated API, no proto loading at runtime.
- The Helm chart's `--csi-version` keeps meaning what it meant.
