# 0002. Go 1.27 and the toolchain directive

Status: proposed (2026-12-10) — set to accepted once reviewed

## Context

Go 1.27.5 is current (Go 1.27 released 2026-08-19). It adds the standard `uuid` and
`encoding/json/v2` packages, which remove two third-party dependencies.

## Decision

`go.mod` declares `go 1.27` and `toolchain go1.27.5`. We support the two latest Go releases and
move the `go` line forward when a new release adds something we use. `CGO_ENABLED=0` for every
binary. Lint with golangci-lint v2 (`.golangci.yml`).

## Consequences

- Contributors need Go ≥ 1.27; the toolchain directive downloads the exact patch release.
- New JSON code uses `encoding/json/v2`; UUIDs come from `uuid`.
