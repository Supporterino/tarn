#!/usr/bin/env bash
# Fails unless the current branch adds a change file in .changes/unreleased/.
#
#   hack/release/check-fragment.sh [BASE]        # BASE defaults to origin/main
#
# Skipped for the release PR (HEAD_REF=release/next) and when LABELS contains skip-changelog.
# Also checks that every new change file names a kind from .changie.yaml.
set -euo pipefail

base="${1:-origin/main}"
if [ "${HEAD_REF:-}" = "release/next" ] || [[ ",${LABELS:-}," == *",skip-changelog,"* ]]; then
  echo "change file not required"
  exit 0
fi

mapfile -t added < <(git diff --name-only --diff-filter=A "$base...HEAD" -- '.changes/unreleased/*.yaml')
if [ "${#added[@]}" -eq 0 ]; then
  echo "no change file: run 'task changelog:new' (or add the skip-changelog label for changes users never notice)" >&2
  exit 1
fi

kinds="$(sed -n 's/^  - label: //p' .changie.yaml)"
status=0
for f in "${added[@]}"; do
  kind="$(sed -n 's/^kind: //p' "$f")"
  body="$(sed -n 's/^body: //p' "$f")"
  if ! grep -qxF "$kind" <<<"$kinds"; then
    echo "$f: unknown kind '$kind' (one of: $(tr '\n' ' ' <<<"$kinds"))" >&2
    status=1
  fi
  [ -n "$body" ] || { echo "$f: empty body" >&2; status=1; }
done
[ "$status" -eq 0 ] && echo "change files: ${added[*]}"
exit "$status"
