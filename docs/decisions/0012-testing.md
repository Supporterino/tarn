# 0012. Fakes, transcripts and golden files; no real tools in unit tests

Status: proposed (2026-12-10) — set to accepted once reviewed

## Context

The driver's correctness is mostly "the right commands and API calls in the right order".

## Decision

See `docs/testing.md`: `command.Fake` in strict mode, replayed API transcripts, upstream-generated
golden files, in-process csi-sanity, and opt-in integration tests. Standard `testing` plus
`go-cmp`; no assertion or mocking libraries.

## Consequences

- Reviewers can read a test's fake script as the spec of what the driver runs.
- Recorded outputs must name the tool version they came from.
