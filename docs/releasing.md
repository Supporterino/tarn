# Releasing Tarn

Versions follow [Semantic Versioning](https://semver.org/) **without a `v` prefix**: tags,
release names, image tags and `tarn --version` all read `0.3.0`, never `v0.3.0` (ADR 0017).
What the numbers promise is in ADR 0015: `0.x` is the parity phase, `1.0.0` is cut when the
roadmap is done, and anything that breaks an existing config after that needs a major version.

## 1. Every change adds a change file

Each user-visible change — a PR, a Loomwright change, a direct commit — adds one file to
`.changes/unreleased/`. [changie](https://github.com/miniscruff/changie) batches them into the
changelog at release time; `CHANGELOG.md` is generated and never edited by hand.

```bash
task changelog:new                                        # interactive
task changelog:new -- --kind Fixed --body "zfs-generic-iscsi: keep CHAP secrets out of the logs."
```

The file can also be written by hand (agents do this). Name it
`.changes/unreleased/<Kind>-<YYYYMMDD>-<HHMMSS>.yaml`:

```yaml
kind: Fixed
body: "zfs-generic-iscsi: keep CHAP secrets out of the logs."
time: 2026-12-11T10:15:00.000000+01:00
```

| Kind | Use for | Bump |
| --- | --- | --- |
| `Added` | new drivers, settings, commands, ported upstream behaviour | minor |
| `Changed` | behaviour a user notices changes | major (minor before 1.0.0) |
| `Deprecated` | something will go away | minor |
| `Removed` | something went away | major (minor before 1.0.0) |
| `Fixed` | bugs, including differences from democratic-csi | patch |
| `Security` | vulnerabilities, secret handling | patch |

The body is one sentence for users, in the voice of `brand/BRAND.md`: say what changed for
them, name the driver or setting, no internal package names unless they are the point. A
change nobody using Tarn would notice (CI, refactors, tests, docs typos) needs no change file;
on a PR, add the `skip-changelog` label instead. The `changelog` PR check enforces this and
rejects unknown kinds and empty bodies (`task changelog:check` runs it locally).

## 2. The release PR

On every push to `main`, the `release` workflow
(`.github/workflows/release.yml`, scripts in `hack/release/`):

1. works out the next version from the change files (`hack/release/next-version.sh`): the
   largest bump any kind asks for, `0.1.0` for the first release, and **never 1.0.0 by itself**
   before 1.0.0 (a major bump is capped at minor);
2. rebuilds the branch `release/next` from `main`, runs `changie batch <version>` and
   `changie merge`, and commits `chore(release): <version>`;
3. opens or updates the PR **"chore(release): <version>"** with the release notes as its body.

Nothing to release (no change files) means no PR. Never push to `release/next` yourself; it is
rebuilt on every run.

`task release:preview` shows locally what the next release PR would contain.

## 3. Merging releases

Squash-merge the release PR. The `release` workflow sees the `chore(release): <version>` commit
on `main`, then:

1. tags it `<version>` (annotated, no `v`) and creates the GitHub release with
   `.changes/<version>.md` as notes (`hack/release/tag.sh`);
2. builds and publishes the binaries and images for that tag (request 25 adds this job:
   goreleaser, `ghcr.io/supporterino/tarn`, SBOM, cosign signature).

### Image tags

| Tag | Moves on |
| --- | --- |
| `0.3.1` | never (one per release) |
| `0.3` | every `0.3.x` release |
| `0` | every `0.x.y` release |
| `latest` | every non-pre-release |
| `next` | every push to `main` (development builds, not a release) |

Pre-releases (`0.4.0-rc.1`) get only their exact tag and are marked as pre-release on GitHub.

## Special cases

- **Pre-release:** run the `release` workflow by hand (Actions → release → Run workflow) with
  version `0.4.0-rc.1`. The change files stay in place (`changie batch --keep`), so the final
  `0.4.0` collects them again and drops the pre-release notes (`--remove-prereleases`).
- **1.0.0:** run the workflow by hand with version `1.0.0` once the roadmap is done.
- **Reference refresh:** when `reference/` moves to a newer democratic-csi, the same PR updates
  `compatible_with` in `GetPluginInfo`, `docs/compatibility.md`, the golden files, and adds a
  `Changed` change file naming the new upstream version.

## Tokens

| Token | What it is for | How to get it |
| --- | --- | --- |
| `RELEASE_TOKEN` (Actions secret) | the `release` workflow: push `release/next`, open/edit the release PR, push tags, create releases | fine-grained personal access token, see below |
| `GITHUB_TOKEN` | everything else in CI; request 25's image build (`packages: write`, `id-token: write` for keyless cosign) | automatic, permissions are declared per workflow |
| your `gh` login | `task github:settings` | `gh auth login` in a browser; the default scopes are enough for the repo owner |

`RELEASE_TOKEN` is needed in practice. The workflow falls back to `GITHUB_TOKEN`, but GitHub
rejects pushes that bring changes under `.github/workflows/` from a token without the
workflows permission, and `GITHUB_TOKEN` can never have it. `release/next` is rebuilt from
`main`, so the first release PR after any workflow change would fail to push. Without it, PRs
opened by the workflow also get no CI run.

Create it at GitHub → Settings → Developer settings → Personal access tokens → Fine-grained
tokens → Generate new token:

- **Resource owner:** Supporterino; **Repository access:** only `Supporterino/tarn`
- **Repository permissions:**
  - Contents: Read and write (push `release/next` and tags, create releases)
  - Pull requests: Read and write (open and edit the release PR, set its label)
  - Workflows: Read and write (push branches whose history changes workflow files)
  - Metadata: Read (added automatically)
- **Expiration:** the longest you accept, plus a reminder to rotate it.

Store it as a repository secret:

```bash
gh secret set RELEASE_TOKEN --repo Supporterino/tarn   # paste the token when asked
```

With a personal token the release PR is opened as you, so you cannot approve it yourself; the
ruleset requires no approvals, so you can still merge it. A GitHub App with the same three
permissions avoids tying releases to a personal account, but the workflow then needs an
`actions/create-github-app-token` step to mint the token.

## Go modules and the missing `v`

Go only treats `v`-prefixed tags as module versions. Without them,
`go install github.com/Supporterino/tarn/cmd/tarn@0.3.0` does not resolve and pkg.go.dev shows
pseudo-versions. Tarn ships as images and release binaries, so this is accepted (ADR 0017);
`go install …@latest` and `@<commit>` still work.
