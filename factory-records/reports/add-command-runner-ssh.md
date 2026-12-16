# add-command-runner-ssh: done

Build the single way Tarn runs external programs. Add internal/command with Cmd, Result, Runner, ExitError, Output and CombinedErrorMessage helpers, a Local runner (process-group kill on cancel, optional sudo prefix, per-tool default timeouts from the *_DEFAULT_TIMEOUT env vars) and a strict Fake runner for tests (ordered or unordered expectations, stdin matching, failure on unexpected or unconsumed calls, call recorder). Add internal/sshexec, which runs the same commands on a remote host over a lazily connected, pooled, keep-alive ssh connection (sshConnection config, reconnect, per-command sessions, the one POSIX argv quoting function, optional host key and known_hosts verification, no secrets in logs or errors). One connection per config is reused by default; SSH_REUSE_CONNECTION can override that default. Cover both packages with unit tests, a quoting fuzz test, an in-process ssh server test and goleak. Replaces upstream zfs_local_exec_client.js, zfs_ssh_exec_client.js and the ad-hoc child_process calls. Excludes the zfs command builder and chroot wrapping (request 05).

## Branches (local only; nothing was pushed)

- tarn: `change/add-command-runner-ssh` at 6325767948c8 (20 commits)
- AI repo: `change/add-command-runner-ssh` (archive commit 6325767948c8)

## Tasks

- [x] 1.1 (tarn, task): command: Cmd, Result, Runner, ExitError (Error/Unwrap, TimedOut, Err), ErrTimeout, ErrUnexpectedCall, Output, CombinedErrorMessage and the package doc (status line removed, upstream files cited); table-driven tests for the error text and Output (command-runner spec: types, ExitError, error text, Output)
- [x] 1.2 (tarn, task): command: Local runner (argv builder with sudo -n and SudoPath, stdin/env/dir, separate stdout/stderr capture, NUL rejection, start failures, timeout selection, process-group SIGTERM then SIGKILL via Cancel/WaitDelay in local_unix.go with a !unix fallback, context cancellation) and LoadTimeouts for the six *_DEFAULT_TIMEOUT variables; tests with true/false/printf/cat/printenv/pwd/sleep via argv only, sudo asserted on the built argv, captured slog warnings, goleak VerifyTestMain
- [x] 1.3 (tarn, task): command: Fake runner (NewFake, Ordered, Lenient, Expect, exact argv and optional stdin matching, canned results and ExitError, Err passthrough, cancelled context, tb.Errorf reporting, unconsumed check at Cleanup, Calls recorder, mutex for concurrency); self-tests through a recording fake testing.TB, incl. concurrent calls under -race
- [x] 1.4 (tarn, task): sshexec: QuoteCommand (bare/empty/single-quote rules), a test-only POSIX word splitter, example tests and FuzzQuoteCommand round trip with seed corpus (ssh-runner spec: POSIX quoting)
- [x] 1.5 (tarn, task): sshexec: Options with DecodeOptions (defaults, explicit zero keep-alive, numbers for string keys, typed errors naming the key), redacting String/GoString/LogValue, auth method and host key callback construction (accept-any, hostKey, knownHostsFile, mutual exclusion, passphrase-encrypted keys, fixed-text parse errors); add golang.org/x/crypto v0.61.0; tests incl. loading reference/democratic-csi/examples/zfs-generic-iscsi.yaml and keys generated in the test — 1 failed attempt
- [x] 1.6 (tarn, task): sshexec: Client (New validation without dialling, Deps, lazy single-flight connect with readyTimeout handshake deadline, shared connection, SSH_REUSE_CONNECTION=0 per-command connections, one session per Run with stdin and separate output, exit status/signal mapping to ExitError, remote line composition with sudo/env/cd via QuoteCommand and env validation, NUL rejection, Cmd.Timeout and cancellation with signal KILL, Close/ErrClosed, debug logs with host/port/username only) and package doc; in-process x/crypto/ssh test server with scripted handlers and counters; tests for auth, host key policy, reuse, concurrency, exit codes, stdin, composition, timeout, cancel, redaction, goleak VerifyTestMain
- [x] 1.7 (tarn, task): sshexec: reconnect (discard closed connection, one redial when opening a session fails, no retry of a started command, mid-command loss error) and keep-alive loop (keepalive@openssh.com every interval, close after 3 consecutive failures, stops on close, disabled at 0); extend the test server with drop-connection and ignore-keepalive modes; tests with short real intervals and goleak
- [x] 1.8 (tarn, task): docs: add the change file .changes/unreleased/Added-<YYYYMMDD>-<HHMMSS>.yaml (one sentence: Tarn runs storage tools locally or over ssh without a shell, with optional ssh host key verification), mark request 04 done in docs/roadmap.md, add ADR docs/decisions/0018-ssh-host-key-verification.md with its README row (Tarn-only sshConnection.hostKey/knownHostsFile keys, accept-any default), document sshConnection.hostKey, knownHostsFile and passphrase plus the *_DEFAULT_TIMEOUT parsing rule in docs/compatibility.md (§1, §2) and the four deliberate differences (one redial, sudo -n, timeout parsing, FILESYSTEM_DEFAULT_TIMEOUT honoured) under Intentional differences, and update the Cmd snippet in ARCHITECTURE.md to include Dir and Timeout
- [x] fix-tarn-1-1 (tarn, review-fix): Fix review finding (internal/sshexec/hostkey.go:22): On a host with RSA, ECDSA and ed25519 keys, x/crypto picks its preferred type; a pinned key of another type always fails
- [x] fix-tarn-1-2 (tarn, review-fix): Fix review finding (internal/command/local_test.go:59): No scenario tag for e.g. 'Argument with shell metacharacters is passed verbatim', 'false exits 1', 'Missing program', 'C
- [x] test-tarn (tarn, test): Ensure every scenario of tarn has a test
- [x] fix-tarn-2-1 (tarn, review-fix): Fix review finding (internal/sshexec/client.go:223): With reuse off, concurrent Runs do their ssh handshakes one at a time. For example, 20 concurrent Runs with a 200 ms han
- [x] fix-tarn-2-2 (tarn, review-fix): Fix review finding (internal/command/local_unix.go:37): Wait returns when the group leader exits. If the leader dies on SIGTERM but another process in the group ignores it (for
- [x] fix-tarn-3-1 (tarn, review-fix): Fix review finding (internal/sshexec/session.go:94): x/crypto Session.Wait waits for its stdin copy goroutine. If Cmd.Stdin is an io.Pipe that is never closed and the remote
- [x] fix-tarn-3-2 (tarn, review-fix): Fix review finding (internal/sshexec/client.go:133): Changing one message in session.go silently turns off the one redial, or stops the 'lost while running' rewrap. TestReco
- [x] fix-tarn-4-1 (tarn, review-fix): Fix review finding (internal/sshexec/session.go:135): Wait returns only when the peer answers or the connection ends. Against a silent dead host, Run blocks past its timeout:
- [x] fix-tarn-5-1 (tarn, review-fix): Fix review finding (internal/sshexec/session.go:98): Both wait for a server reply and ignore ctx and Cmd.Timeout. When a host goes silent but its connection still looks open
- [x] fix-tarn-6-1 (tarn, review-fix): Fix review finding (internal/sshexec/session.go:135): Every other command running on the shared connection fails as 'connection lost'. One short timeout under load breaks unr
- [x] fix-tarn-7-1 (tarn, review-fix): Fix review finding (internal/command/local.go:114): When the process exits 0 but a child it started still holds stdout or stderr open, Wait returns exec.ErrWaitDelay after 

## Spec

Archived as `openspec/changes/archive/2026-12-16-add-command-runner-ssh`.

## Review findings

- review:tarn: [nice] internal/sshexec/client.go:303 If the timeout fires as the handshake finishes, the AfterFunc can set a past deadline after line 308, so a dead connection gets cached.
- review:tarn: [nice] internal/sshexec/client.go:41 fmt %+v and the slog text handler do not call String() on unexported fields, so formatting a *Client would print the secrets.

## Risks and things not checked

- intake: Reuse by default differs from upstream, where SSH_REUSE_CONNECTION is opt-in. The user confirmed reuse by default, so this should be recorded as an intentional difference in docs/compatibility.md. The architect should also decide how the env var turns reuse off (for example an explicit false value).
- intake: The new sshConnection.hostKey and knownHostsFile keys are Tarn-only additions. They must be documented in the config reference and must not change the default of accepting any host key.
- intake: I did not read docs/requests/04-command-runner-ssh.md or the upstream exec files. The architect must read them.
- intake: Tests must not use a shell, not even sh -c, and must pass on macOS without network or root.
- design: Shell access was denied: OpenSpec validation and graphify queries were not run; file reads only.
- design: x/crypto/ssh may lack legacy algorithms some appliances need; only request-26 integration tests would catch it.
- design: Env values passed over ssh are visible in the remote process list.
- design: Keep-alive/reconnect tests rely on real short intervals over loopback (synctest cannot bubble network I/O); could be flaky under -race.
- design: No grandchild process-group test is possible without a shell.
- design: There is no config reference yet (docs/user comes in request 26); hostKey/knownHostsFile are documented in docs/compatibility.md and the Options doc comments instead.
- context-packs: Not checked against x/crypto v0.61.0 source: signal exit status 128+, x509.IncorrectPasswordError for wrong passphrase, SendRequest serialising global requests; ssh2 readyTimeout/null semantics recalled, upstream ssh2 source not in repo
- context-packs: x/crypto Session.Wait waits for the stdin copier, so a never-ending Cmd.Stdin reader can delay Run's return after timeout or cancel; not covered by tests
- context-packs: 1.5 pack allows an exported OptionError type, which is not in design.md
- context-packs: 1.8 Intentional-differences rows and change-file sentence are draft wording for the implementer to polish
- 1.1: doc.go and the ErrUnexpectedCall comment link to [Local] and [Fake], which don't exist until tasks 1.2 and 1.3; the lint run didn't flag it
- 1.1: The scenario 'Error text excludes arguments' (false --password hunter2) is not tested here; it needs Local from 1.2
- 1.4: QuoteCommand does not handle NUL bytes; callers (Client.Run, task 1.6) must reject them. Documented in the doc comment.
- 1.4: No change file added: the package is internal and not user-visible yet.
- 1.3: A stdin mismatch is reported only when the argv matched; with ordered unconsumed argv mismatch it reports the argv difference first
- 1.3: fake_test.go reads f.exps directly in one test (same package); that test would need updating if the internals change
- 1.2: The Windows fallback was only compiled with GOOS=windows go vet, not run.
- 1.2: No test covers grandchild processes (it would need a shell) or the SIGKILL escalation, because sleep dies on SIGTERM.
- 1.2: Sudo behaviour is checked only on the built argv; sudo is never executed.
- 1.5: If the gate runs golangci-lint concurrently with another instance (for example another parallel task), it can hit the same transient error again.
- 1.6: A Cmd.Stdin reader that blocks forever would keep Run waiting after a timeout or kill, because x/crypto Session.Wait also waits for the stdin copier.
- 1.6: No .changes/unreleased entry added (outside touches; the runner is not yet reachable by users).
- 1.6: Close does not interrupt commands running on per-command connections when SSH_REUSE_CONNECTION=0; they finish and close themselves.
- 1.6: Package doc already mentions keep-alives and one reconnect, which land in task 1.7.
- 1.7: session.go (not editable) has no typed error for open-session failures; client.go matches the prefix 'sshexec: open session:' so rewording it there would silently disable the redial
- 1.7: Connection loss is detected via io.EOF/net.ErrClosed/*ssh.ExitMissingError in the error chain; other transport errors are returned without discarding the connection (watcher/keepalive handle them)
- 1.7: Whole-repo gates (go vet ./..., go test ./...) and the change file in .changes/unreleased were not run/added by me
- 1.7: Task 1.8 must still document upstream's endless _rexec retry under Intentional differences
- 1.8: task changelog:check could not run on this machine (check-fragment.sh uses bash mapfile, missing in the macOS shell); the file format was checked by hand against existing fragments
- 1.8: ADR status is 'proposed' as instructed
- review:tarn: Shell was denied, so the diff was reviewed from the branch's working tree (HEAD is change/add-command-runner-ssh), not via git diff; files deleted or changed outside internal/command and internal/sshexec were not seen.
- review:tarn: Tests, gates and graphify queries were not run.
- review:tarn: Remote quoting puts newlines inside single quotes; csh as the remote login shell (FreeNAS root default) rejects that. Not a spec issue, but matters for later TrueNAS ssh drivers.
- review:tarn: Local with Sudo and Env passes env to sudo, so sudoers env_reset may drop it; ssh puts env after sudo. This matches upstream but the two runners behave differently.
- review:tarn: The ssh stdin copier can outlive Run (marked with a shortcut: comment).
- fix-tarn-1-1: known_hosts @cert-authority and hashed-host entries are only handled as far as knownhosts.KeyError.Want reports them; a CA-only host gets the library default algorithms
- fix-tarn-1-1: known_hosts changes after New are not reflected in the offered algorithms, same as the callback itself
- fix-tarn-1-2: The spec's 'Key auth' scenario text describes a known_hosts check, which looks like a copy/paste error in the spec; TestAuthKey is tagged with its name only.
- fix-tarn-1-2: Some tests cover scenarios whose spec names differ slightly (e.g. TestClose carries 'Close stops everything'); the goleak part of that scenario is checked by the package TestMain, not by TestClose itself.
- fix-tarn-1-2: Did not run the full go test -race ./... or repo-wide lint, only the two touched packages.
- test-tarn: Gate commands were run only for internal/command and internal/sshexec (tests, vet, gofmt, golangci-lint), not the whole repo.
- test-tarn: The NUL-byte scenario for 'any runner' is covered for Local and sshexec (validateCmd and Run); Fake is not a process runner and has no NUL check.
- fix-tarn-2-1: Full go test ./... not run, only the sshexec package; no change file added since this fixes unreleased code
- fix-tarn-2-2: Test relies on init/launchd reaping the orphaned child promptly (polls up to 5s with kill(pid,0)); passed on macOS, not run on Linux
- fix-tarn-3-1: A copier goroutine blocked in Read on a never-ending reader outlives Run until the reader returns or is closed (marked with a shortcut comment)
- fix-tarn-3-1: The stdin goroutine may read from the caller's Stdin after Run returns
- fix-tarn-3-1: Did not run the full ./... gates, only the sshexec package; did not confirm the new test fails on the old code
- fix-tarn-3-2: No test drives runSession's real wrapping through the redial path; the table test only checks the predicates
- fix-tarn-4-1: Only internal/sshexec was run with -race, not the full repo test suite.
- fix-tarn-4-1: No change file added; the fix looks unreleased, but add one if sshexec has shipped.
- fix-tarn-4-1: The 5s grace period is not configurable by users.
- fix-tarn-5-1: The new test was not run against the pre-fix code to confirm it fails there
- fix-tarn-5-1: Gates run only for internal/sshexec, not the whole repo
- fix-tarn-5-1: A command may have started remotely when cancel hits during Start; result carries no stdout/stderr in that case
- fix-tarn-6-1: A cancelled call against a host that never answers the channel open now takes up to killGrace (default 5s) to return instead of returning at once.
- fix-tarn-6-1: SIGKILL after Start is best effort; servers that ignore the signal rely on the channel close to end the remote command.
- fix-tarn-7-1: Output of a zero-exit command may be truncated when a child kept the pipe open past KillGrace; no error signals this.
- fix-tarn-7-1: The test leaves a background 'sleep 3' running briefly after it finishes; it exits by itself.
- fix-tarn-7-1: Unix-only test; the Windows build is unchanged by this fix.

## Shortcuts (Ponytail)

- tarn:internal/sshexec/session.go:166 — a Read blocked on c.Stdin cannot be interrupted, so this goroutine lives

## Usage

Total: 39.53M tokens (37.01M cache read, 267.4k out) · $19.37 over 32 sessions.

| Agent | Tokens | Share | Cost |
|---|---|---|---|
| implementer-tarn | 17.18M | 43% | $5.70 |
| reviewer | 14.51M | 37% | $8.43 |
| architect | 6.24M | 16% | $4.74 |
| explorer | 888.8k | 2% | $0.05 |
| tester | 568.4k | 1% | $0.23 |
| orchestrator | 143.8k | 0% | $0.20 |

| Task or step | Tokens | Share | Cost |
|---|---|---|---|
| review:tarn | 14.51M | 37% | $8.43 |
| context-packs | 3.72M | 9% | $2.70 |
| design | 2.52M | 6% | $2.04 |
| fix-tarn-4-1 | 2.35M | 6% | $0.60 |
| 1.6 | 1.84M | 5% | $0.67 |
| 1.5 | 1.71M | 4% | $0.56 |
| fix-tarn-1-2 | 1.35M | 3% | $0.37 |
| fix-tarn-1-1 | 1.33M | 3% | $0.36 |
| 1.7 | 1.23M | 3% | $0.41 |
| fix-tarn-6-1 | 1.01M | 3% | $0.33 |
| explore:tarn | 888.8k | 2% | $0.05 |
| fix-tarn-3-1 | 839.2k | 2% | $0.24 |
| 1.4 | 791.4k | 2% | $0.28 |
| fix-tarn-5-1 | 770.1k | 2% | $0.25 |
| fix-tarn-2-1 | 616.1k | 2% | $0.19 |
| 1.1 | 605.5k | 2% | $0.24 |
| test-tarn | 568.4k | 1% | $0.23 |
| 1.2 | 564.0k | 1% | $0.30 |
| 1.8 | 553.9k | 1% | $0.21 |
| fix-tarn-2-2 | 512.9k | 1% | $0.17 |
| fix-tarn-7-1 | 418.0k | 1% | $0.14 |
| 1.3 | 358.5k | 1% | $0.23 |
| fix-tarn-3-2 | 343.9k | 1% | $0.15 |
| intake | 143.8k | 0% | $0.20 |

Top consumers: review:tarn (14.51M), context-packs (3.72M), design (2.52M), fix-tarn-4-1 (2.35M), 1.6 (1.84M).
Retry overhead: 334.4k tokens (1%).
Wasted re-reads of unchanged files: 6.
