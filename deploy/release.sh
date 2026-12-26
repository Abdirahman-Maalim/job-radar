#!/usr/bin/env bash
# Points an overlay at the images CI published for a commit on main (default: the newest).
# An older commit is a rollback. Usage: deploy/release.sh [commit]
set -euo pipefail

file=deploy/k8s/overlays/${OVERLAY:-local}/kustomization.yaml
commit=$(git rev-parse --verify "${1:-origin/main}^{commit}")
git merge-base --is-ancestor "$commit" origin/main || { echo "$commit is not on main"; exit 1; }

edits=()
for t in api scanner matcher notifier migrate; do
  image=ghcr.io/abdirahman-maalim/job-radar-$t
  digest=$(docker buildx imagetools inspect "$image:$commit" 2>&1 | awk '/^Digest:/ && !d { d = $2 } END { print d }') || true
  if ! [[ $digest =~ ^sha256:[0-9a-f]{64}$ ]]; then
    echo "No published $t image for ${commit:0:7}. Is CI on main finished and green?"
    exit 1
  fi
  edits+=(-e "s|\(name: job-radar-$t,.*digest: \"\)sha256:[0-9a-f]*|\1$digest|")
done
sed -i "${edits[@]}" -e "s|^# Release: .*|# Release: $commit|" "$file"
echo "$file now uses the images from ${commit:0:7}: $(git log -1 --format=%s "$commit")"
