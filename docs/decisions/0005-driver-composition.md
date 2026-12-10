# 0005. Drivers by composition, not inheritance

Status: proposed (2026-12-10) — set to accepted once reviewed

## Context

Upstream drivers form a class hierarchy (`CsiBaseDriver` → `ControllerZfsBaseDriver` →
`ControllerZfsGenericDriver`), with subclasses overriding hook methods like `createShare`.

## Decision

A driver is a value implementing `driver.Driver` (`Identity()`, `Controller()`, `Node()`).
Shared behaviour is embedded (`base.Base`) or delegated (`zfs.Controller` with a `ShareBackend`,
`node.Service` with attachers). Hook methods become small interfaces declared where they are
consumed. `driver.New` is an explicit switch over the 34 names, like `factory.js`; no `init()`
registration.

## Consequences

- Each driver package is testable alone with fakes for its backend.
- Behaviour upstream gets from overriding is visible as an interface method, which makes the
  differences between drivers explicit.
