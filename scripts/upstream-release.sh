#!/usr/bin/env bash
# Opens an issue when cloudbase/garm has a release that this branch does not hold.
# Needs gh with GH_TOKEN, GITHUB_REPOSITORY, and a checkout with all history.
set -euo pipefail

upstream=cloudbase/garm
tag="$(gh api "repos/$upstream/releases/latest" --jq .tag_name)"
[[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || {
    echo "unexpected release name: $tag" >&2
    exit 1
}

git fetch --quiet "https://github.com/$upstream.git" "refs/tags/$tag"
if git merge-base --is-ancestor FETCH_HEAD HEAD; then
    echo "$tag is already in this branch"
    exit 0
fi

title="Task: move to upstream release $tag"
known="$(gh issue list --repo "${GITHUB_REPOSITORY:?}" --state all --limit 1000 --json title --jq '.[].title')"
if grep -qxF -- "$title" <<<"$known"; then
    echo "there is already an issue for $tag"
    exit 0
fi
gh issue create --repo "$GITHUB_REPOSITORY" --title "$title" --body "cloudbase/garm released [$tag](https://github.com/$upstream/releases/tag/$tag).

Done when: \`main_bluerival\` holds it, the changes that it contains are gone from the list in FORK.md, and a release of this fork is published. FORK.md says how."
