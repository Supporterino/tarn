#!/usr/bin/env bash
# Opens or updates the release PR for VERSION on the branch release/next.
#
#   hack/release/release-pr.sh 0.2.0
#
# Rebuilds release/next from the current main every time: changie batches the change files
# into .changes/VERSION.md and regenerates CHANGELOG.md; the PR title is
# "chore(release): VERSION", which hack/release/tag.sh recognises after the squash merge.
# Needs: git, changie, gh (GH_TOKEN). Pre-release versions (0.2.0-rc.1) keep the change files so
# the final release collects them again.
set -euo pipefail

version="${1:?usage: release-pr.sh VERSION}"
branch="release/next"
title="chore(release): $version"

git config user.name "${GIT_AUTHOR_NAME:-github-actions[bot]}"
git config user.email "${GIT_AUTHOR_EMAIL:-41898282+github-actions[bot]@users.noreply.github.com}"

git switch -C "$branch"
if [[ "$version" == *-* ]]; then
  changie batch "$version" --keep
else
  changie batch "$version" --remove-prereleases
fi
changie merge
git add -A .changes CHANGELOG.md
git commit -m "$title"
git push --force origin "$branch"

body="$(cat ".changes/$version.md")

---
Merging this PR (squash) tags \`$version\` and publishes the release. It is rebuilt on every
push to \`main\`; do not push to \`$branch\` by hand."

pr="$(gh pr list --head "$branch" --state open --json number --jq '.[0].number // empty')"
if [ -n "$pr" ]; then
  gh pr edit "$pr" --title "$title" --body "$body"
else
  gh pr create --base main --head "$branch" --title "$title" --body "$body" --label skip-changelog
fi
