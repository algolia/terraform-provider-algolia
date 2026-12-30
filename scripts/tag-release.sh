#!/usr/bin/env bash
set -euo pipefail

if [[ ! ${1:-} =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo "usage: make tag VERSION=x.y.z" >&2
  exit 1
fi

tag="v$1"
repo=algolia/terraform-provider-algolia
sha=$(gh pr list --repo "$repo" --base main --head "release/$tag" --state merged \
  --json isCrossRepository,mergeCommit --jq 'map(select(.isCrossRepository == false))[0].mergeCommit.oid // empty')

git fetch origin main
if [[ -z "$sha" || $(git show "$sha:RELEASE_NOTES.md" | sed -n '1p') != "# $tag" ]]; then
  echo "No matching release PR merged into main for $tag" >&2
  exit 1
fi
if ! git diff --quiet "$sha" FETCH_HEAD -- RELEASE_NOTES.md; then
  echo "The release notes for $tag were changed or reverted on main" >&2
  exit 1
fi

GH_REPO="$repo" SHA="$sha" python3 scripts/verify-release.py
git tag -s "$tag" "$sha" -m "$tag"
git push origin "refs/tags/$tag"
