#!/usr/bin/env bash
# Applies the GitHub repository settings for Tarn. Idempotent: run it again after changing it.
#
#   task github:settings            # or: hack/github/settings.sh [owner/repo]
#
# Needs the GitHub CLI logged in as a repository admin (`gh auth login`, scopes repo + workflow).
# Not covered by the API, do it in the web UI once:
#   - Settings → General → Social preview: upload brand/logo/social-preview.png
set -euo pipefail

REPO="${1:-Supporterino/tarn}"
api() { gh api -H "Accept: application/vnd.github+json" -H "X-GitHub-Api-Version: 2022-11-28" "$@"; }
step() { printf '\n==> %s\n' "$*"; }

command -v gh >/dev/null || { echo "gh not found: https://cli.github.com" >&2; exit 1; }
gh auth status >/dev/null || { echo "run: gh auth login" >&2; exit 1; }

step "metadata, features and merge settings"
api -X PATCH "repos/$REPO" --input - >/dev/null <<JSON
{
  "description": "Every pool, one driver. Kubernetes CSI driver for ZFS, TrueNAS, Synology, NFS, SMB, iSCSI and NVMe-oF: a drop-in Go port of democratic-csi.",
  "homepage": "https://pkg.go.dev/github.com/Supporterino/tarn",
  "has_issues": true,
  "has_projects": false,
  "has_wiki": false,
  "has_discussions": false,
  "allow_squash_merge": true,
  "allow_merge_commit": false,
  "allow_rebase_merge": false,
  "allow_auto_merge": true,
  "allow_update_branch": true,
  "delete_branch_on_merge": true,
  "squash_merge_commit_title": "PR_TITLE",
  "squash_merge_commit_message": "PR_BODY",
  "security_and_analysis": {
    "secret_scanning": { "status": "enabled" },
    "secret_scanning_push_protection": { "status": "enabled" }
  }
}
JSON

step "topics"
api -X PUT "repos/$REPO/topics" --input - >/dev/null <<JSON
{ "names": ["kubernetes", "csi", "csi-driver", "storage", "persistent-volumes", "zfs", "truenas",
            "synology", "nfs", "smb", "iscsi", "nvme-of", "go", "democratic-csi"] }
JSON

step "security: Dependabot alerts and fixes, private vulnerability reporting, code scanning"
api -X PUT "repos/$REPO/vulnerability-alerts" >/dev/null
api -X PUT "repos/$REPO/automated-security-fixes" >/dev/null
api -X PUT "repos/$REPO/private-vulnerability-reporting" >/dev/null
api -X PATCH "repos/$REPO/code-scanning/default-setup" --input - >/dev/null <<JSON
{ "state": "configured", "languages": ["go", "actions"], "query_suite": "default" }
JSON

step "actions: read-only GITHUB_TOKEN by default"
api -X PUT "repos/$REPO/actions/permissions/workflow" --input - >/dev/null <<JSON
{ "default_workflow_permissions": "read", "can_approve_pull_request_reviews": false }
JSON

step "labels (used by the issue templates, the changelog check and the release PR)"
label() { gh label create "$1" --repo "$REPO" --color "$2" --description "$3" --force >/dev/null; }
label bug             D9822B "Something works wrong or differently from democratic-csi"
label enhancement     6FA37A "New feature or improvement (opt-in after 1.0.0)"
label compatibility   1F3A4D "Behaviour differs from democratic-csi 1.9.5"
label breaking        B60205 "Changes behaviour of an existing config (needs an ADR and a major version)"
label dependencies    4A5560 "Dependency updates"
label documentation   CFE3EA "Docs only"
label security        B60205 "Security-relevant change"
label skip-changelog  EDEDED "No change file needed: users will not notice this change"
label "good first issue" 7057FF "Small, well-scoped, good for newcomers"
label "help wanted"   008672 "Extra attention is wanted"
label release       1F3A4D "The release PR (opened by the release workflow)"
for area in controller node zfs truenas synology clients windows image loomwright; do
  label "area/$area" C5DEF5 "Touches the $area area"
done

step "ruleset for the default branch (admins bypass, so Loomwright landings can be pushed directly)"
ruleset=$(cat <<JSON
{
  "name": "default-branch",
  "target": "branch",
  "enforcement": "active",
  "bypass_actors": [ { "actor_id": 5, "actor_type": "RepositoryRole", "bypass_mode": "always" } ],
  "conditions": { "ref_name": { "include": ["~DEFAULT_BRANCH"], "exclude": [] } },
  "rules": [
    { "type": "deletion" },
    { "type": "non_fast_forward" },
    { "type": "pull_request", "parameters": {
        "required_approving_review_count": 0,
        "dismiss_stale_reviews_on_push": true,
        "require_code_owner_review": false,
        "require_last_push_approval": false,
        "required_review_thread_resolution": true,
        "allowed_merge_methods": ["squash"] } },
    { "type": "required_status_checks", "parameters": {
        "strict_required_status_checks_policy": false,
        "required_status_checks": [ { "context": "check" }, { "context": "changelog" } ] } }
  ]
}
JSON
)
id=$(api "repos/$REPO/rulesets" --jq '.[] | select(.name == "default-branch") | .id' | head -n1)
if [ -n "$id" ]; then
  api -X PUT "repos/$REPO/rulesets/$id" --input - >/dev/null <<<"$ruleset"
else
  api -X POST "repos/$REPO/rulesets" --input - >/dev/null <<<"$ruleset"
fi

step "done: $(api "repos/$REPO" --jq '.html_url')"
echo "Remaining manual step: upload brand/logo/social-preview.png under Settings → General → Social preview."
