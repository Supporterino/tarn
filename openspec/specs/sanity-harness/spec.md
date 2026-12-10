# sanity-harness Specification

## Purpose

TBD - created by archiving change add-grpc-server-identity. Update Purpose after archive.

## Requirements

### Requirement: In-process csi-sanity harness

`test/sanity` SHALL export `Run(t *testing.T, d driver.Driver, opts Options)` for tests of this
and later requests. `Options` has three fields:

- `Controller` and `Node` (bool);
- `Focus`, a ginkgo focus regexp (empty: all specs);
- `Configure func(*sanity.TestConfig)`.

`Run` serves `d` with `server.Run` and runs csi-test v5 against it. It needs no root, no
network and no real tools, on macOS and Linux.

#### Scenario: Identity specs pass
- **WHEN** `test/sanity`'s own test calls `Run` with an Identity-only test driver built on `base.NewIdentity`, `Controller` and `Node` false, and `Focus` `Identity Service`
- **THEN** the csi-sanity Identity specs (GetPluginInfo, GetPluginCapabilities, Probe) pass

### Requirement: Harness lifecycle

`Run` SHALL do the following, cleaning up even when specs fail:

1. create a short temp directory (macOS limits socket paths to 104 bytes);
2. serve on `<dir>/csi.sock` with a memory `Locker` and a discard logger;
3. wait until the socket accepts connections;
4. run the specs with `Address` `unix://<dir>/csi.sock` and target and staging paths under the
   directory;
5. cancel the server's context and remove the directory.

#### Scenario: Cleanup
- **WHEN** the Identity-only harness run finishes
- **THEN** the temp directory no longer exists and the server has stopped

### Requirement: Spec focus

`Focus` SHALL restrict which csi-sanity specs run. The harness first sets ginkgo's
`ginkgo.focus` flag. If that has no effect, it may use a direct `github.com/onsi/ginkgo/v2`
suite configuration, only in `test/sanity`, with ADR 0018 and an allow-list row in
`docs/toolchain.md` in the same change. Ginkgo runs once per test binary, so a package calls
`Run` at most once.

#### Scenario: Controller and Node specs skipped
- **WHEN** the Identity-only harness runs with `Focus` `Identity Service`
- **THEN** no Controller or Node spec runs
