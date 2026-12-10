#!/usr/bin/env bash
# Tags a merged release PR and creates the GitHub release.
#
#   hack/release/tag.sh            # on main, HEAD must be "chore(release): VERSION"
#
# Prints "version=VERSION" (for $GITHUB_OUTPUT). The release notes are .changes/VERSION.md.
# Tags have no "v" prefix (ADR 0017).
set -euo pipefail

subject="$(git log -1 --format=%s)"
version="${subject#chore(release): }"
version="${version%% (#*)}"   # squash merges append " (#123)"
[[ "$version" =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?$ ]] ||
  { echo "HEAD is not a release commit: $subject" >&2; exit 1; }
[ -f ".changes/$version.md" ] || { echo "missing .changes/$version.md" >&2; exit 1; }

if git rev-parse -q --verify "refs/tags/$version" >/dev/null; then
  echo "tag $version exists, skipping" >&2
else
  git tag -a "$version" -m "Tarn $version"
  git push origin "refs/tags/$version"
fi

if ! gh release view "$version" >/dev/null 2>&1; then
  args=(--title "Tarn $version" --notes-file ".changes/$version.md" --verify-tag)
  [[ "$version" == *-* ]] && args+=(--prerelease)
  gh release create "$version" "${args[@]}"
fi
printf 'version=%s\n' "$version"
