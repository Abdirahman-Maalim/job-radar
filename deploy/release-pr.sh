#!/usr/bin/env bash
# Opens a pull request that releases the images CI just published. Run by CI on main, after
# publishing. Merging the pull request is the deployment; this script never merges.
set -euo pipefail

file=deploy/k8s/overlays/local/kustomization.yaml
# What the Dockerfile copies into the images. Other changes need no release.
paths=(Dockerfile .dockerignore go.mod go.sum cmd internal db/migrations web)

released=$(sed -n 's/^# Release: //p' "$file")
if git diff --quiet "$released" "$GITHUB_SHA" -- "${paths[@]}"; then
  echo "Nothing to release: the images' files haven't changed since ${released:0:7}."
  exit 0
fi

deploy/release.sh "$GITHUB_SHA"

changes=$(git log --format='- %s' "$released..$GITHUB_SHA" -- "${paths[@]}")
count=$(wc -l <<< "$changes")
title="release: $(head -n 1 <<< "$changes" | sed -E 's/^- ([a-z]+(\([^)]*\))?!?: )?//; s/ \(#[0-9]+\)$//')"
if ((count > 1)); then title+=" (and $((count - 1)) more)"; fi
body="Releases the images from ${GITHUB_SHA:0:7}:"$'\n\n'"$changes"

# The commit is made through the API, so no token is stored in git's settings.
api=repos/$GITHUB_REPOSITORY/git
branch=release/${GITHUB_SHA:0:7}
tree=$(jq -n --arg base "$(git rev-parse "$GITHUB_SHA^{tree}")" --arg path "$file" --rawfile content "$file" \
  '{base_tree: $base, tree: [{path: $path, mode: "100644", type: "blob", content: $content}]}' |
  gh api "$api/trees" --input - --jq .sha)
commit=$(jq -n --arg message "$title"$'\n\n'"$body" --arg tree "$tree" --arg parent "$GITHUB_SHA" \
  '{message: $message, tree: $tree, parents: [$parent]}' |
  gh api "$api/commits" --input - --jq .sha)
gh api "$api/refs" -f ref="refs/heads/$branch" -f sha="$commit" --silent 2>/dev/null ||
  gh api -X PATCH "$api/refs/heads/$branch" -f sha="$commit" -F force=true --silent # a second run

open=$(gh pr list --state open --limit 100 --json number,headRefName,author,isCrossRepository \
  --jq '.[] | select(.author.is_bot and (.isCrossRepository | not) and (.headRefName | startswith("release/"))) | "\(.number) \(.headRefName)"')
if ! grep -q " $branch\$" <<< "$open"; then
  gh pr create --base main --head "$branch" --title "$title" --body "$body"
fi

# This release contains the older ones that were never merged.
while read -r number head; do
  if [[ -n $number && $head != "$branch" ]]; then
    gh pr close "$number" --delete-branch --comment "Replaced by $branch, which includes these changes."
  fi
done <<< "$open"
