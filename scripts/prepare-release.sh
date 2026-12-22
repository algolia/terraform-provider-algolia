#!/usr/bin/env bash
set -euo pipefail

if [[ $# -ne 1 || ! "$1" =~ ^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$ ]]; then
  echo "usage: $0 <major.minor.patch>" >&2
  exit 1
fi

cd "$(dirname "$0")/.."
version="$1"
git fetch origin main --tags
if [[ $(git branch --show-current) != main || $(git rev-parse HEAD) != "$(git rev-parse FETCH_HEAD)" ]]; then
  echo "start from an up-to-date main branch" >&2
  exit 1
fi
release_date=$(date '+%B %e, %Y' | sed 's/  / /g')
previous_version=$(
  git tag --list 'v*' --sort=-version:refname |
    awk '/^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$/ {
      sub(/^v/, "")
      print
      exit
    }'
)

version_is_greater() {
  local candidate_major candidate_minor candidate_patch current_major current_minor current_patch
  IFS=. read -r candidate_major candidate_minor candidate_patch <<<"$1"
  IFS=. read -r current_major current_minor current_patch <<<"$2"
  ((candidate_major > current_major)) ||
    ((candidate_major == current_major && candidate_minor > current_minor)) ||
    ((candidate_major == current_major && candidate_minor == current_minor && candidate_patch > current_patch))
}

if [[ -z "$previous_version" ]]; then
  echo "no stable release tag found; fetch tags before preparing a release" >&2
  exit 1
fi
if ! version_is_greater "$version" "$previous_version"; then
  echo "$version must be greater than the current release $previous_version" >&2
  exit 1
fi
if [[ $(head -n 1 CHANGELOG.md) != "## Unreleased" ]]; then
  echo "CHANGELOG.md must start with ## Unreleased" >&2
  exit 1
fi
if grep -q "^## ${version//./\\.} " CHANGELOG.md; then
  echo "CHANGELOG.md already contains release $version" >&2
  exit 1
fi
if [[ -n $(git status --porcelain -- . ':!RELEASE_NOTES.md') ]]; then
  echo "release preparation requires a clean worktree" >&2
  exit 1
fi
if [[ -f RELEASE_NOTES.md && -n $(git status --porcelain -- RELEASE_NOTES.md) ]]; then
  if [[ $(head -n 1 RELEASE_NOTES.md) != "# v$version" ]]; then
    echo "start RELEASE_NOTES.md with # v$version" >&2
    exit 1
  fi
  changes=$(tail -n +2 RELEASE_NOTES.md)
else
  changes=$(awk 'NR == 1 {next} /^## / {exit} {print}' CHANGELOG.md)
fi
if [[ ! $changes =~ [^[:space:]] ]]; then
  echo "add release notes to RELEASE_NOTES.md or CHANGELOG.md" >&2
  exit 1
fi

version_files=(
  README.md
  INSTALL.md
  examples/provider/provider.tf
  examples/ecommerce-search/versions.tf
  examples/ingestion-pipeline/versions.tf
  examples/media-search/versions.tf
  skills/algolia-terraform-provider/SKILL.md
)

for file in "${version_files[@]}"; do
  if ! grep -Eq "^[[:space:]]*version[[:space:]]*=[[:space:]]*\"${previous_version//./\\.}\"" "$file"; then
    echo "$file does not pin the current release $previous_version" >&2
    exit 1
  fi
done

notes_dir=$(mktemp -d)
notes="$notes_dir/RELEASE_NOTES.md"
rollback() {
  git restore --source=HEAD --staged --worktree -- CHANGELOG.md docs "${version_files[@]}"
  rm -f CHANGELOG.md.tmp
  rm -rf "$notes_dir"
}
trap rollback EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

for file in "${version_files[@]}"; do
  sed -i.bak "s/${previous_version//./\\.}/$version/g" "$file"
  rm "$file.bak"
done

awk -v heading="## $version ($release_date)" 'NR == 1 { print heading; next } { print }' \
  CHANGELOG.md > CHANGELOG.md.tmp
mv CHANGELOG.md.tmp CHANGELOG.md

make generate
git add -- CHANGELOG.md docs "${version_files[@]}"

if ! grep -Eq "^[[:space:]]*version[[:space:]]*=[[:space:]]*\"${version//./\\.}\"" \
  docs/index.md; then
  echo "generated provider documentation does not reference $version" >&2
  exit 1
fi
# A literal sweep missed media-search in two earlier releases because its provider
# constraint used `~> 0.1`. Inspect every Terraform file that declares this provider,
# including examples added after this script, and require an exact prepared pin.
while IFS= read -r -d '' terraform_file; do
  if grep -Eq 'source[[:space:]]*=[[:space:]]*"algolia/algolia"' "$terraform_file" &&
    ! grep -Eq "^[[:space:]]*version[[:space:]]*=[[:space:]]*\"${version//./\\.}\"" "$terraform_file"; then
    echo "$terraform_file does not pin algolia/algolia to $version" >&2
    exit 1
  fi
done < <(find examples -name '*.tf' -print0)
remaining_references=$(git grep -l -F "$previous_version" -- \
  README.md INSTALL.md AGENTS.md docs examples skills ':!CHANGELOG.md' || true)
if [[ -n "$remaining_references" ]]; then
  echo "the previous release version remains outside CHANGELOG.md:" >&2
  echo "$remaining_references" >&2
  exit 1
fi

cat > "$notes" <<EOF
# v$version
$changes

[Full changelog](https://github.com/algolia/terraform-provider-algolia/compare/v$previous_version...v$version)
EOF

while true; do
  git diff --cached -- . ':!RELEASE_NOTES.md'
  cat "$notes"
  read -r -p "[y] Sign, push and open PR, [e] edit release notes, [N] cancel: " answer
  case "$answer" in
    y|Y)
      [[ $(head -n 1 "$notes") == "# v$version" ]] && break
      echo "Edit the notes to restore the heading: # v$version" >&2
      ;;
    e|E) sh -c "$(git var GIT_EDITOR) \"\$1\"" sh "$notes" ;;
    n|N|"") exit 0 ;;
  esac
done

branch="release/v$version"
title="chore(release): prepare v$version"
git switch -c "$branch"
trap - EXIT INT TERM
mv "$notes" RELEASE_NOTES.md
rm -rf "$notes_dir"
git add -- RELEASE_NOTES.md
git commit -S -m "$title"
git push -u origin "$branch"
gh pr create --base main --head "$branch" --title "$title" --body-file RELEASE_NOTES.md
echo "After merging the PR, run: make tag VERSION=$version"
