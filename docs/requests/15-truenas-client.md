# Refined request

<!-- Tarn (Go port of democratic-csi), request 15: TrueNAS JSON-RPC websocket client and API. Run: loomwright run --request docs/requests/15-truenas-client.md -->

## Original

Port `src/driver/freenas/websocket/index.js` (client) and `src/driver/freenas/websocket/api.js`
(typed API) as `internal/clients/truenas`: a JSON-RPC 2.0 client over websocket to
`<protocol>://<host>:<port>/api/current` with authentication, reconnects, timeouts, events and job
waiting, plus typed methods for every middleware call the TrueNAS drivers make. Support TrueNAS
26's `auth.login_ex` with fallback to the legacy login methods.

## Clarifications

- **scope**:
  - Client: `httpConnection` config (`protocol` http/https → ws/wss, `host`, `port`, `apiKey`, `username`, `password`, `allowInsecure`, timeouts); lazy connect; reconnect with backoff; re-authentication after reconnect; refuse an API key over `ws://` (upstream message); per-call id correlation, `ctx` deadlines; `TrueNASError` carrying the JSON-RPC error (code, message, `data.reason`, `extra`) and `TimeoutError`; `core.subscribe`/`unsubscribe` and `collection_update` events; log cleansing of credentials in sent and received frames.
  - Authentication: `auth.login_ex` (API key with SCRAM-SHA-512 where offered, password otherwise) when the server supports it, else `auth.login_with_api_key` / `auth.login`; decide detection (e.g. `auth.mechanism_choices`) in design and record it.
  - API layer (`api.js`): version detection (`system.version`, major/minor, semver), resource find by properties, property normalisation (user vs system properties, key/value arrays), Dataset{Create,Delete,Set,Inherit,Get,GetResource,GetSnapshots,GetDatasets,DestroySnapshots}, Snapshot{Set,Get,Create,Delete}, NFS/SMB share create/delete, iSCSI global config, target, extent, target-extent CRUD, NVMe-oF (`nvmet`) global config, subsystem, namespace, port-subsystem CRUD (with zvol path normalisation), `CloneCreate`, `ReplicationRunOnetime`, `CoreWaitForJob`/`CoreGetJob(s)`, `FilesystemSetperm`, `FilesystemChown`.
  - An in-process test server (`truenastest`) that replays JSON-RPC transcripts (`testdata/*.jsonl`) and can inject disconnects and errors.
- **out-of-scope**:
  - The drivers (requests 16, 17).
  - The legacy REST API (ADR 0009).
- **verification**:
  - Client tests against `truenastest`: auth paths (login_ex, api key, password, refused ws+apiKey), reconnect and re-auth mid-call, timeout, error decoding, event fan-out, concurrent calls, `goleak` clean.
  - API tests per method against transcripts recorded from TrueNAS 25.10 and 26 (store which release each transcript came from; where no recording exists yet, build the transcript from the TrueNAS API docs and mark it `synthetic`).
  - Credentials never appear in logs (assert on captured log output).
  - `task check` passes.
- **constraints**:
  - Module allowed: `github.com/coder/websocket`. JSON with `encoding/json/v2`.
  - Supported TrueNAS releases: the ones upstream `next` supports (SCALE 24.04 through TrueNAS 26); list them as a requirement and fail Probe with a clear message on older ones.
- **extra**:
  - Upstream: `reference/democratic-csi/src/driver/freenas/websocket/index.js`, `src/driver/freenas/websocket/api.js`; CI configs `ci/configs/truenas/api/26/*.yaml`.
  - TrueNAS 26 removed the REST API and added `auth.login_ex`; `auth.login` and `auth.login_with_api_key` are deprecated for removal in TrueNAS 27 (TrueNAS 26 release notes).
  - Depends on: 03 (semver, cache, logging).

## Instructions for the architect

Treat the clarifications as part of the request. If they conflict with the original, the
clarification wins. Keep anything not named here out of scope. If a question only a human can
answer remains, list it in the handoff `openQuestions`; the factory asks it and records the
Q&A in `openspec/changes/<id>/questions.md`.

Project rules for this port:

- Read `AGENTS.md`, `ARCHITECTURE.md`, `docs/compatibility.md`, `docs/toolchain.md` and
  `docs/testing.md` before designing.
- Naming (ADR 0015): everything a user sees is Tarn (`tarn` binary, `TARN_*` env vars for new
  settings, `github.com/Supporterino/tarn` module); every identifier upstream stores or reads
  (ZFS properties, `democratic-csi.org/` parameters, `DEMOCRATIC_CSI_*` env vars, driver names)
  stays exactly as upstream has it.
- Read the upstream code cited under **extra** in `reference/democratic-csi/` before writing the
  spec. Every behaviour a user, Kubernetes or a storage system can observe becomes a requirement
  with at least one scenario, and the requirement names the upstream file and function it ports.
- Plan tests against `command.Fake`, replayed transcripts and golden files. Nothing in the unit
  suite may need root, Linux, a real tool or the network; it must pass on macOS.
- Split tasks by package and give every task `repo: "."`, `deps` and `touches`, so tasks in
  independent packages run in parallel and tasks in one package run in order.
- Only add modules from the allow-list in `docs/toolchain.md`.
- The last task adds one change file `.changes/unreleased/<Kind>-<YYYYMMDD>-<HHMMSS>.yaml`
  (kind `Added` for newly ported behaviour unless the request says otherwise, one user-facing
  sentence; format in `docs/releasing.md`) and updates this request's row in `docs/roadmap.md`
  (and `docs/driver-matrix.md` where a driver or building block changes status). Never edit
  `CHANGELOG.md`, create tags or set a version anywhere.
- Never edit anything under `reference/`.
