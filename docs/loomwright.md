# Developing Tarn with Loomwright

Tarn is built by [Loomwright](https://github.com/Supporterino/Loomwright): each request
in `docs/requests/` becomes one OpenSpec change that you approve, after which opencode agents
implement, test and review it on a local `change/<id>` branch.

## One-time setup

Requirements from Loomwright's README: git ≥ 2.31, opencode 2.x, OpenSpec 1.x–2.x,
Graphify 0.9.x, model provider credentials. Plus the Go toolchain from
[docs/toolchain.md](toolchain.md) (`go`, `task`, and `golangci-lint` on `PATH`; `task tools`
installs the linter), because the Go gates run locally.

```bash
git clone git@github.com:Supporterino/tarn.git
cd tarn
git config user.name "Supporterino"          # Loomwright commits and approvals use this identity
git config user.email "lars@roth-kl.de"

bunx @loomwright/cli@1.5.0 init   # or: npx @loomwright/cli@1.5.0 init
```

`init` (checked with Loomwright 1.5.0) detects a single-repo layout named after the checkout
folder (`tarn`, so the implementer agent is `implementer-tarn`) with only the `go` profile,
copies the four instruction files from `opencode.json` into `instructions.workspace`, renders
`.opencode/` and OpenSpec's `.agents/skills/`, adds its managed blocks to `AGENTS.md` and
`.gitignore`, installs the `pre-push` hook, builds the graph (about 2,500 nodes, most of them
from `reference/`) and commits `chore(factory): init v1.5.0`. Nothing under `reference/`
triggers another language profile (see `reference/README.md`).

Then tune the generated config in one follow-up commit:

```jsonc
// factory.config.jsonc
"gates": {
  // ...
  // empty on purpose: use the Go profile's scoped gates, not Taskfile tasks (see below)
  "scripts": {},
  // ...
},
"workflow": { "refine": true, "clarifyRounds": 5, "reviewRounds": 10, "rewords": true, /* ... */ }
```

The settings this repository runs with, and why:

| Key | Value | Why |
| --- | --- | --- |
| `gates.scripts` | `{}` | Go profile gates, scoped per task (see below) |
| `workflow.clarifyRounds` | `5` | porting raises many "what does upstream do here" questions |
| `workflow.reviewRounds` | `10` (the maximum) | keep re-reviewing after each fix round until a pass is clean |
| `workflow.rewords` | `true` | the architect may apply spec findings while a change runs |
| `artifacts.mode` | `git` | reports, approvals and token usage are committed under `factory-records/` (public in this repo) |
| `security.sandbox` | `off` | agent shells and gates run without the macOS sandbox; the shell parser, plugin, audit and git guards still apply |
| `runtime.turnTimeoutMinutes` | `180` | long agent turns on large upstream files |
| `parallel.maxAgents` / `maxGateProcesses` | `6` / `3` | more parallel tasks and gate runs |

```bash
git rm opencode.json   # init copied its instructions into factory.config.jsonc and .opencode/opencode.jsonc
git commit -am "chore(factory): use profile gates, two review rounds"
loomwright doctor      # expect: 4 gates from (profile), 4 instruction paths, all models available, records: git
git push               # Loomwright never pushes
```

`doctor` must list `golangci-lint run`, `go vet ./...` and `go test -race ./...` with source
`(profile)` (per task it scopes them to the changed packages), and the format gate with source
`(override)`. The override exists because Loomwright keeps Go's module cache in
`.factory/cache/go/mod`, and the profile's `gofmt -l .` walks into it and reports third-party
files; the override checks every `.go` file outside dot directories and `reference/`
(`task fmt:check` runs the same command). A model
reported as "not available to opencode" means the provider credentials are missing: export
`ANTHROPIC_API_KEY` or run `opencode auth login`.

**Gates and the Taskfile.** Loomwright runs a repo task instead of its profile command when
`Taskfile.yml` has a task named after a gate (`gates.scripts` defaults:
`format:check`, `lint`, `typecheck`, `test`, `test:affected`). This repo's `Taskfile.yml` only
collides on `lint` and `test`, and those run the same commands as the Go profile, so the gates
are correct either way. Setting `"gates": { "scripts": {} }` as above is still recommended: the
profile's lint gate then runs `golangci-lint run --new-from-rev=<base>` on a task's changes
instead of linting the whole repo, and `task` is no longer needed by the factory.

Keep `reference/**` **in** the graph (do not add it to `graph.exclude`): explorers find the
upstream function a task ports through it. `loomwright doctor` must show the four Go gates
resolved for the repo (`gofmt -l .`, `golangci-lint run`, `go vet ./...`, `go test -race ./...`).

## Running a request

```bash
loomwright run --request docs/requests/01-cli-config-logging.md
# read openspec/changes/<id>/ (proposal, design, specs, tasks.md)
loomwright approve <id>
# ... implementation, review, tests, full suite run on their own ...
loomwright status <id> --watch       # from a second terminal
git log change/<id>                  # review
loomwright land <id>
git push                             # land merges locally only; the release workflow
                                     # then updates the release PR from the change files
```

`.factory/` is gitignored by Loomwright, so the tracked copies of the requests live in
`docs/requests/`. The TUI's file picker ranks `.factory/requests/*.md` first; to see them there:

```bash
mkdir -p .factory/requests && cp docs/requests/*.md .factory/requests/
loomwright tui   # n, Tab, pick the request
```

## Approving a spec: checklist

Approval is the one human gate. Before `approve`, check the architect's change against:

- [ ] Every compatibility item the request names (flags, property names, `volume_context` keys,
      messages) appears as a requirement with a scenario in `specs/`.
- [ ] `tasks.md` tasks carry `repo`, `deps` and `touches`; tasks that touch the same package are
      ordered, independent packages can run in parallel.
- [ ] Tests are planned against `command.Fake`, transcripts or golden files, never real tools.
- [ ] No dependency outside the allow-list in `docs/toolchain.md`, or an ADR is part of the change.
- [ ] Nothing under `reference/` is edited.
- [ ] The last task adds one change file in `.changes/unreleased/` with the right kind and a
      user-facing sentence (`docs/releasing.md`), unless users will not notice the change.
- [ ] Out-of-scope items of the request did not creep in.

If the spec is close, edit it and `approve`; if a review finding later concerns the spec,
`loomwright reword <id>`.

## When a change pauses

A task that fails three times pauses the change with a report in `.factory/reports/<id>.md`.
Typical causes in this port and the fix:

| Cause | Fix |
| --- | --- |
| A test needs root or Linux | make it an integration test (`docs/testing.md` layer 4) or use the fake; `loomwright retry <id> --task <n>` |
| Upstream behaviour unclear | read the cited upstream function, add a golden vector to `hack/golden/gen.js`, commit it on the base branch, `resume` |
| Request too large | `abort`, split the request file in two, run them separately |
| Spec wrong | `loomwright reword <id>` |
