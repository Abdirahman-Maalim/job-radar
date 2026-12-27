#!/bin/sh
# The copy at Backblaze B2, encrypted here with BACKUP_PASSWORD. Runs in the rclone image:
# "upload" in the cluster (backup.yaml), the rest from deploy/backup/.
set -eu

host=${B2_ENDPOINT#https://}
case $host in
  s3.*.backblazeb2.com) ;;
  *) echo "B2_ENDPOINT must look like s3.REGION.backblazeb2.com" >&2; exit 1 ;;
esac
region=${host#s3.}

export RCLONE_CONFIG=/dev/null
export RCLONE_CONFIG_B2_TYPE=s3 RCLONE_CONFIG_B2_PROVIDER=Other
export RCLONE_CONFIG_B2_ENDPOINT="https://$host" RCLONE_CONFIG_B2_REGION="${region%%.*}"
export RCLONE_CONFIG_B2_ACCESS_KEY_ID="$B2_KEY_ID" RCLONE_CONFIG_B2_SECRET_ACCESS_KEY="$B2_KEY"
export RCLONE_CONFIG_B2_NO_CHECK_BUCKET=true
export RCLONE_CONFIG_COPY_TYPE=crypt RCLONE_CONFIG_COPY_REMOTE="b2:$B2_BUCKET"
export RCLONE_CONFIG_COPY_FILENAME_ENCRYPTION=off RCLONE_CONFIG_COPY_DIRECTORY_NAME_ENCRYPTION=false
RCLONE_CONFIG_COPY_PASSWORD=$(printf %s "$BACKUP_PASSWORD" | rclone obscure -)
export RCLONE_CONFIG_COPY_PASSWORD

case $1 in
  upload) # upload <file> [name]
    name=${3:-jobradar-$(date -u +%Y-%m-%dT%H%M%S).dump}
    # The cluster's key may only write, so rclone must not look anything up.
    export RCLONE_CONFIG_B2_NO_HEAD=true RCLONE_CONFIG_B2_NO_HEAD_OBJECT=true
    rclone copyto --use-json-log --log-level ERROR --no-check-dest "$2" "copy:$BACKUP_FOLDER/$name"
    echo "{\"level\":\"INFO\",\"msg\":\"second copy uploaded\",\"name\":\"$name\"}"
    ;;
  newest) rclone lsf --files-only --include 'jobradar-*' "copy:$BACKUP_FOLDER" | sort | tail -n 1 ;;
  download) rclone cat "copy:$BACKUP_FOLDER/$2" ;; # download <name>
  *) echo "unknown command: $1" >&2; exit 1 ;;
esac
