#!/usr/bin/env bash
# Restores the newest copy at Backblaze B2 into a database that exists only for this test, and
# compares it with the live one. Needs neither R2 nor the cluster's keys.
set -euo pipefail
. "$(dirname "$0")/lib.sh"
need B2_ENDPOINT B2_BUCKET B2_READ_KEY_ID B2_READ_KEY BACKUP_PASSWORD
B2_KEY_ID='' B2_KEY=''

tmp=$(mktemp -d)
name=job-radar-restore-test
trap 'docker rm -fv $name >/dev/null 2>&1 || true; rm -rf "$tmp"' EXIT

dump=$(b2 read newest)
[ -n "$dump" ] || { echo "No copy at B2 yet. Make one with: make backup-now"; exit 1; }
echo "Restoring $dump"
docker rm -fv $name >/dev/null 2>&1 || true
# No network, and no password to guess: only "docker exec" gets in.
docker run -d --name $name --network none -e POSTGRES_HOST_AUTH_METHOD=trust -e POSTGRES_DB=jobradar "$postgres_image" >/dev/null
for _ in $(seq 60); do docker exec $name pg_isready -q -h 127.0.0.1 -U postgres && break; sleep 1; done
b2 read download "$dump" | docker exec -i $name pg_restore -U postgres -d jobradar --no-owner --no-privileges --exit-on-error
docker exec -i $name psql -At -U postgres -d jobradar < deploy/backup/count.sql > "$tmp/copy"
live > "$tmp/live"
compare "$tmp/live" "$tmp/copy"
echo "OK    the copy at Backblaze B2 can be restored"
