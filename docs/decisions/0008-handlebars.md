# 0008. Handlebars via a vendored, patched raymond

Status: proposed (2026-12-10) — set to accepted once reviewed

## Context

Users put Handlebars 4.7.8 templates in configs. Go's `text/template` has a different syntax.
`github.com/mailgun/raymond/v2` implements Handlebars but escapes HTML differently
(Handlebars escapes `` ` `` and `=` and writes `&#x27;`), and its last release is from 2022.

## Decision

Copy raymond v2.0.48 (MIT) into `internal/tmpl/raymond`, keep its LICENSE, patch its escape
function to Handlebars 4.7.8's table, and expose only `(*Renderer).Render(template string, data any)
(string, error)` on a `*Renderer` from `tmpl.NewRenderer()` (no package state) with a
compiled-template cache. `internal/tmpl/testdata/upstream-golden.json`
is the oracle; new template shapes found in configs get new vectors.

## Consequences

- We own a small vendored package; it changes only when the golden corpus demands it.
- No other package imports raymond directly.
