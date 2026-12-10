# 0010. log/slog with upstream level names and redaction

Status: proposed (2026-12-10) — set to accepted once reviewed

## Context

Upstream logs with winston in JSON, with levels error..silly, and redacts request fields whose
names contain `secret`.

## Decision

`internal/logging` builds a `*slog.Logger` (JSON handler by default, text via
`TARN_LOG_FORMAT=text`) with custom levels `verbose` (-2) and `silly` (-8) and their
upstream names in output. Request logging redacts upstream's way and also runs
`protosanitizer`. Loggers are passed explicitly; there is no package-level logger.

## Consequences

- No third-party logging library.
- Existing log searches on message text keep working because the request/response wording is kept.
