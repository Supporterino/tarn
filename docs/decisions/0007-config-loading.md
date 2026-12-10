# 0007. Config loading reproduces upstream's quirks

Status: proposed (2026-12-10) — set to accepted once reviewed

## Context

Upstream expands `$VAR`/`${VAR}` in every config string and then tries `JSON.parse`, turning
`"true"` into a boolean and `" 42 "` into a number, and turning `pa$word` into `pa`. Existing
configs depend on the useful half of this.

## Decision

`internal/config` reproduces the algorithm exactly, verified by
`internal/config/testdata/expandenv-golden.json`. The config is kept as a raw tree with dotted-path
access (for the many `_.get` reads) plus typed section decoding next to each consumer. YAML is
parsed with 1.2 core-schema semantics (`go.yaml.in/yaml/v4`). Unknown keys are ignored. A
`--strict-env` style escape hatch is out of scope until someone asks.

## Consequences

- Every upstream example config is part of the test corpus.
- The quirk is documented in `docs/compatibility.md` so users are not surprised.
