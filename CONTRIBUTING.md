# Contributing to Tarn

Thanks for helping. Tarn is a drop-in replacement for democratic-csi, so most contributions are
"make Tarn behave exactly like upstream here" — the bar is the compatibility contract in
[docs/compatibility.md](docs/compatibility.md).

## Before you start

- Read [ARCHITECTURE.md](ARCHITECTURE.md), [docs/compatibility.md](docs/compatibility.md) and
  [AGENTS.md](AGENTS.md) (the rules apply to humans too).
- Open an issue first for anything larger than a bug fix, so we can agree on the approach.
- Anything that changes what a user or a storage system sees needs an ADR in
  [docs/decisions/](docs/decisions/).

## Development

Needs Go 1.27 and [Task](https://taskfile.dev).

```bash
task tools    # pinned golangci-lint and govulncheck
task check    # what CI runs: gofmt, go vet, golangci-lint, go test -race
task build    # bin/tarn
```

Releases are cut by merging the release PR; see [docs/releasing.md](docs/releasing.md).

Unit tests never run real storage tools, need root or reach the network; see
[docs/testing.md](docs/testing.md). Integration tests run with `task test:integration` on Linux
as root.

Most of the port is built with [Loomwright](https://github.com/Supporterino/Loomwright) from the
requests in [docs/requests/](docs/requests/); see [docs/loomwright.md](docs/loomwright.md). Hand-written
changes are just as welcome and follow the same rules.

## Pull requests

- One topic per PR, with tests. Behaviour ported from upstream cites the upstream file and
  function (`reference/democratic-csi/...`).
- Commits follow [Conventional Commits](https://www.conventionalcommits.org/), scoped by area:
  `feat(config): …`, `fix(node): …`, `docs(compat): …`.
- Add a change file for anything users notice: `task changelog:new` (format and kinds in
  [docs/releasing.md](docs/releasing.md)). `CHANGELOG.md` is generated, never edited. Changes
  users never notice get the `skip-changelog` label instead.
- Never edit `reference/`.

## Repository settings

The GitHub settings (description, topics, merge rules, labels, security features, the
default-branch ruleset) are kept as code in `hack/github/settings.sh`. Maintainers apply changes
with `task github:settings`. Admins bypass the ruleset, so changes landed with Loomwright can be
pushed to `main` directly; everyone else goes through a squash-merged PR with green `check` and `changelog` checks.

## Licence

By contributing you agree that your contribution is licensed under the [MIT licence](LICENSE).
