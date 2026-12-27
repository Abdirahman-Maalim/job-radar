#!/usr/bin/env bash
# Tries the backup keys in .env, then encrypts them for the cluster. Only the encrypted file is
# written. The read key for B2 and nothing else stays out of the cluster.
set -euo pipefail
. "$(dirname "$0")/lib.sh"
need R2_ENDPOINT R2_ACCESS_KEY_ID R2_SECRET_ACCESS_KEY \
  B2_ENDPOINT B2_BUCKET B2_KEY_ID B2_KEY B2_READ_KEY_ID B2_READ_KEY BACKUP_PASSWORD
[ ${#BACKUP_PASSWORD} -ge 32 ] || { echo "BACKUP_PASSWORD is too short. Make one with: openssl rand -hex 32"; exit 1; }
[[ $R2_ENDPOINT =~ ^https://[0-9a-f]{32}(\.eu)?\.r2\.cloudflarestorage\.com$ ]] ||
  { echo "R2_ENDPOINT must look like https://ACCOUNT_ID.r2.cloudflarestorage.com, with nothing after it"; exit 1; }

r2() {
  RCLONE_CONFIG_R2_ENDPOINT=$R2_ENDPOINT RCLONE_CONFIG_R2_ACCESS_KEY_ID=$R2_ACCESS_KEY_ID \
    RCLONE_CONFIG_R2_SECRET_ACCESS_KEY=$R2_SECRET_ACCESS_KEY \
    docker run --rm -i --read-only --cap-drop ALL --user 1000:1000 \
    -e RCLONE_CONFIG=/dev/null -e RCLONE_CONFIG_R2_TYPE=s3 -e RCLONE_CONFIG_R2_PROVIDER=Cloudflare \
    -e RCLONE_CONFIG_R2_REGION=auto -e RCLONE_CONFIG_R2_NO_CHECK_BUCKET=true -e RCLONE_CONFIG_R2_ENDPOINT \
    -e RCLONE_CONFIG_R2_ACCESS_KEY_ID -e RCLONE_CONFIG_R2_SECRET_ACCESS_KEY "$rclone_image" --retries 1 "$@"
}

file=job-radar-backups/$BACKUP_FOLDER/key-test
echo works | r2 rcat "r2:$file"
[ "$(r2 cat "r2:$file")" = works ]
r2 deletefile "r2:$file"
echo "OK    R2: the key writes, reads and deletes in job-radar-backups"

b2 write upload /b2.sh key-test >/dev/null
[ "$(b2 read download key-test | sha256sum)" = "$(sha256sum < deploy/k8s/base/b2.sh)" ]
echo "OK    B2: one key writes, the other reads it back and decrypts it"
if b2 write download key-test >/dev/null 2>&1; then
  echo "FAIL  B2: B2_KEY can read as well. Make a key of type Write Only."
  exit 1
fi
echo "OK    B2: the cluster's key can't read"

out=deploy/k8s/overlays/local/backup-keys.yaml
trap 'rm -f "$out.tmp"' EXIT
seal() { # seal <secret name>, with KEY=value lines on standard input
  kubectl create secret generic "$1" -n job-radar --from-env-file=/dev/stdin --dry-run=client -o yaml |
    .cache/k8s/kubeseal --controller-namespace kube-system --format yaml >> "$out.tmp"
}
: > "$out.tmp"
printf '%s=%s\n' ENDPOINT "$R2_ENDPOINT" ACCESS_KEY_ID "$R2_ACCESS_KEY_ID" SECRET_ACCESS_KEY "$R2_SECRET_ACCESS_KEY" | seal backup-r2
printf '%s=%s\n' B2_ENDPOINT "$B2_ENDPOINT" B2_BUCKET "$B2_BUCKET" B2_KEY_ID "$B2_KEY_ID" B2_KEY "$B2_KEY" \
  BACKUP_PASSWORD "$BACKUP_PASSWORD" | seal backup-b2
[ "$(grep -c '^kind: SealedSecret' "$out.tmp")" -eq 2 ]
mv "$out.tmp" "$out"
echo "wrote $out (encrypted, safe to commit)"
