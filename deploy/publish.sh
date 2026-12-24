#!/usr/bin/env bash
# Builds every program for amd64 and arm64 and pushes it to GitHub's registry.
# Run by CI on main, after all checks pass. Writes images.sha256: each image and its digest.
set -euo pipefail

repo=ghcr.io/${GITHUB_REPOSITORY,,}
: > images.sha256
{ echo "### Images from ${GITHUB_SHA:0:7}"; echo '```yaml'; echo "images:"; } >> "$GITHUB_STEP_SUMMARY"

for t in api scanner matcher notifier migrate; do
  image=$repo-$t
  docker buildx build . --push --provenance=false \
    --platform linux/amd64,linux/arm64 --target "$t" \
    --label "org.opencontainers.image.revision=$GITHUB_SHA" \
    --tag "$image:$GITHUB_SHA" --metadata-file "$RUNNER_TEMP/$t.json"
  digest=$(jq -er '."containerimage.digest"' "$RUNNER_TEMP/$t.json")
  echo "${digest#sha256:}  $image" >> images.sha256
  echo "  - { name: job-radar-$t, newName: $image, digest: \"$digest\" }" >> "$GITHUB_STEP_SUMMARY"
done

echo '```' >> "$GITHUB_STEP_SUMMARY"
cat images.sha256
