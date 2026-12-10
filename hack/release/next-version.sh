#!/usr/bin/env bash
# Prints the next release version (no "v" prefix), or nothing when there is nothing to release.
#
#   FORCE=1.0.0 hack/release/next-version.sh   # force a version, e.g. the 1.0.0 parity release
#
# Rules (ADR 0017): the bump comes from the change kinds in .changes/unreleased (changie "auto");
# the first release is 0.1.0; before 1.0.0 a major bump is capped at minor, so 1.0.0 is only
# ever cut on purpose with FORCE.
set -euo pipefail
shopt -s nullglob

strip() { local v="${1#v}"; printf '%s' "$v"; }
valid() { [[ "$1" =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?$ ]]; }

if [ -n "${FORCE:-}" ]; then
  version="$(strip "$FORCE")"
  valid "$version" || { echo "invalid version: $FORCE" >&2; exit 1; }
  printf '%s\n' "$version"
  exit 0
fi

fragments=(.changes/unreleased/*.yaml)
[ "${#fragments[@]}" -gt 0 ] || exit 0

latest="$(strip "$(changie latest -r --skip-prereleases)")"
if [ "$latest" = "0.0.0" ]; then
  printf '0.1.0\n'
  exit 0
fi

next="$(strip "$(changie next auto)")"
if [ "${latest%%.*}" = "0" ] && [ "${next%%.*}" != "0" ]; then
  next="$(strip "$(changie next minor)")"
fi
printf '%s\n' "$next"
