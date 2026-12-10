# add-grpc-server-identity: done

Request 02 ports the serving half of democratic-csi's bin/democratic-csi and src/driver/factory.js to Go. The scope is: a gRPC server on TCP and/or a unix socket (stale socket removal, socket permissions, both listeners at once, graceful stop on SIGINT/SIGTERM/SIGUSR1/SIGUSR2 with upstream's log lines); the interceptor chain (panic recovery, redacted request/response logging, operation locks, error mapping); internal/oplock with upstream's lockKeysFromRequest keys and a Locker with an in-memory backend; csiservice adapters (Controller only in controller mode, Node only in node mode); the Driver interface and driver.New recognising all 34 names with the specified errors for unknown and unported names; a minimal Identity service; a reusable in-process csi-sanity harness in test/sanity; and cmd/tarn serving until a signal arrives. Out of scope: real Controller/Node logic, the volume-context cache, upstream diagnostics, and CSI 1.12-1.14 RPCs.

## Branches (local only; nothing was pushed)

- tarn: `change/add-grpc-server-identity` at da9cbd7495ae (14 commits)
- AI repo: `change/add-grpc-server-identity` (archive commit da9cbd7495ae)

## Tasks

- [x] 1.1 (tarn, task): internal/oplock: KeysFor, Locker, memory backend, New(Backend), ErrLocked, AbortedError, tests
- [x] 1.2 (tarn, task): internal/logging: Redact (protosanitizer + top-level secret rule), tests
- [x] 1.3 (tarn, task): internal/driver: Driver interface, Deps, New over the 34 names, Names, UpstreamClass, tests
- [x] 1.4 (tarn, task): internal/driver/base: minimal Identity (GetPluginInfo, GetPluginCapabilities from config, Probe), tests
- [x] 1.5 (tarn, task): internal/csiservice: Identity/Controller/Node adapters forwarding upstream's RPC set, Register by mode, tests
- [x] 1.6 (tarn, task): internal/server: listeners, socket handling, interceptor chain, Run with graceful shutdown, ShutdownSignals, tests with goleak
- [x] 1.7 (tarn, task): test/sanity: Run harness and Identity-only csi-sanity test
- [x] 1.8 (tarn, task): cmd/tarn: driver initialisation, Locker, serve until signal, injectable runWith, updated tests
- [x] 1.9 (tarn, task): Change file and roadmap row 02 done
- [x] fix-tarn-1-1 (tarn, review-fix): Fix review finding (internal/server/interceptors.go:129): For wrapped status errors grpc v1.85.1 FromError sets the message to the wrapper's err.Error(), so fmt.Errorf("delete: %
- [x] test-tarn (tarn, test): Ensure every scenario of tarn has a test
- [x] suite-tarn-1 (tarn, suite-fix): Fix the full-suite failures in tarn
- [x] suite-tarn-2 (tarn, suite-fix): Fix the full-suite failures in tarn

## Spec

Archived as `openspec/changes/archive/2026-12-10-add-grpc-server-identity`.

## Review findings

- review:tarn: [nice] internal/server/interceptors.go:72 This duplicates the encoding in oplock.AbortedError and logging.Redact, which already produce compact JSON without HTML escaping for a []string.
- review:tarn: [nice] openspec/changes/add-grpc-server-identity/specs/request-pipeline/spec.md:50 Errors reaching the log interceptor are already gRPC status errors, so err.Error() is 'rpc error: code = Internal desc = boom'. That contradicts the spec's own Error line scenario ('error: boom'). The code logs status.Convert(err).Message(), which is right.

## Risks and things not checked

- intake: Intake did not read the project files (ARCHITECTURE.md, docs/compatibility.md, docs/toolchain.md, docs/testing.md); the architect must read them and the cited upstream code.
- design: openspec validate was not run in this session; requirement lengths were checked by eye, and 'Testable entry point' is the closest to the 500-character limit.
- design: ADR 0018 is assumed to be the next free number for the approved ginkgo fallback.
- design: Ginkgo runs once per test binary, so each package may call the sanity harness only once.
- context-packs: Not checked against module source: the csi-test v5.6.0 TestConfig field names and the protosanitizer v0.25.0 String() encoding. The packs tell implementers to verify both.
- context-packs: The free-port reservation in tests has a small race window.
- context-packs: The spec wording 'main SHALL subscribe' is met through run(). A strict reviewer may flag it.
- 1.1: The memory Locker has no fairness: waiters in Lock race for a key on release.
- 1.1: task check was not run; only go build ./..., go test -race ./... and the oplock lint/vet were.
- 1.2: go mod tidy bumped indirect genproto/googleapis/rpc to v0.0.0-20260825221802-da73d73af1c5, required by csi-lib-utils
- 1.2: Only the top level is scanned for 'secret' keys, matching upstream; nested non-csi_secret fields rely on protosanitizer
- 1.3: UpstreamClass does a linear scan over 34 entries and rebuilds the slice each call; fine for startup use, not for hot paths
- 1.3: task check (whole repo) not run; only go build/vet ./... and the driver package gates
- 1.4: Whole-repo `task check` was not run, only the package-scoped gates.
- 1.5: task check (whole repo) not run; only the csiservice package gates were run
- 1.5: No change file added; no user-visible change until the server wiring task
- 1.6: The 'removed grpc socket' log line is only emitted when a socket file survives listener close, which is rare, and no test covers it.
- 1.6: The in-flight test uses a 100ms select timeout to assert Run has not returned yet.
- 1.6: Did not run task check (only its component gates).
- 1.7: flag.Set("ginkgo.focus") is process-global and sticky: a later Run call with an empty Focus in the same process would keep the old focus. ginkgo allows one RunSpecs per process anyway, and each package calls Run once.
- 1.7: tidy added golang.org/x/sync v0.23.0 as an indirect dependency, below the 0.25.0 in the allow-list; it is not imported yet, so a later request that imports it should bump it.
- 1.7: Ran the gates but not task check or task vuln.
- 1.8: No change file added (scope limited to cmd/tarn/**); an earlier task may cover it
- 1.8: Serving tests poll for the socket with a 5ms sleep loop (10s deadline) as specified
- 1.8: Free-port probing has a small inherent race window
- 1.8: Repo-wide golangci-lint run was blocked by another running lint process; only the cmd/tarn lint run completed
- 1.8: task check was not run
- 1.9: task changelog:check could not run: hack/release/check-fragment.sh uses mapfile, which this macOS shell lacks. I did not run task check or task release:preview.
- review:tarn: Could not run git diff or the tests (shell permission denied); the diff boundary was inferred from the files on the branch.
- review:tarn: Did not inspect csi-lib-utils protosanitizer v0.25.0 source; relied on TestRedact for the JSON shape.
- review:tarn: Did not check that flag.Set("ginkgo.focus") alone filters csi-sanity specs; TestIdentityOnly only shows it indirectly by passing.
- review:tarn: Run does not validate Config.Driver != nil; a nil driver would make every RPC panic (recovered as Internal). Only internal callers exist today.
- fix-tarn-1-1: A custom error whose GRPCStatus() returns nil would map to a nil error; not handled, as grpc's own status types never do this
- test-tarn: TestRunPermissionsApplied (existing) and the socket-mode check in TestRunServerConfigFromOptions only log or skip when the filesystem does not keep socket modes, as the spec allows; on such filesystems the chmod is unverified.
- test-tarn: The sanity-harness Cleanup scenario's 'server has stopped' half is only checked indirectly (temp dir removed after Run); there is no explicit assertion that the socket stops accepting connections.
- test-tarn: The exit-code table test and the user-signal assertions are in a !windows file; the Windows ShutdownSignals set (SIGINT and SIGTERM only) has no test.
- suite-tarn-1: The format gate will fail again if it runs `gofmt -l .` from the main checkout root, because .factory/cache holds third-party files that gofmt cannot parse. It needs to run in the worktree or exclude .factory/.
- suite-tarn-2: The format gate fails again if it runs from a directory that contains .factory/cache. Run it from the worktree root or make it skip .factory/. gofmt has no ignore mechanism, so this can't be fixed inside the repo.

## Usage

Total: 23.38M tokens (21.73M cache read, 212.3k out) · $11.90 over 19 sessions.

| Agent | Tokens | Share | Cost |
|---|---|---|---|
| implementer-tarn | 8.07M | 35% | $3.15 |
| architect | 7.22M | 31% | $4.97 |
| reviewer | 5.45M | 23% | $3.03 |
| tester | 1.32M | 6% | $0.47 |
| explorer | 1.25M | 5% | $0.10 |
| orchestrator | 71.6k | 0% | $0.19 |

| Task or step | Tokens | Share | Cost |
|---|---|---|---|
| review:tarn | 5.45M | 23% | $3.03 |
| design | 4.06M | 17% | $3.07 |
| context-packs | 3.16M | 14% | $1.89 |
| 1.6 | 1.58M | 7% | $0.71 |
| test-tarn | 1.32M | 6% | $0.47 |
| 1.8 | 1.31M | 6% | $0.45 |
| explore:tarn | 1.25M | 5% | $0.10 |
| 1.7 | 808.4k | 3% | $0.24 |
| 1.1 | 709.8k | 3% | $0.30 |
| 1.4 | 614.5k | 3% | $0.27 |
| 1.5 | 548.8k | 2% | $0.36 |
| fix-tarn-1-1 | 483.4k | 2% | $0.14 |
| suite-tarn-2 | 478.2k | 2% | $0.14 |
| 1.3 | 419.4k | 2% | $0.17 |
| suite-tarn-1 | 396.3k | 2% | $0.13 |
| 1.9 | 394.8k | 2% | $0.11 |
| 1.2 | 325.3k | 1% | $0.13 |
| intake | 71.6k | 0% | $0.19 |

Top consumers: review:tarn (5.45M), design (4.06M), context-packs (3.16M), 1.6 (1.58M), test-tarn (1.32M).
Retry overhead: 0 tokens (0%).
Wasted re-reads of unchanged files: 7.
