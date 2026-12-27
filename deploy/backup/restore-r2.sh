#!/usr/bin/env bash
# Restores the backup at Cloudflare R2 into a second database on the cluster, up to the last
# change that was sent, compares it with the live one, and deletes it. The live one isn't touched.
set -euo pipefail
. "$(dirname "$0")/lib.sh"

tmp=$(mktemp -d)
cleanup() {
  kubectl delete -f deploy/backup/restore-r2.yaml --ignore-not-found >/dev/null
  rm -rf "$tmp"
}
trap cleanup EXIT
kubectl delete -f deploy/backup/restore-r2.yaml --ignore-not-found >/dev/null
live > "$tmp/live"
# Closes the current log file, so that it is sent now and not within 5 minutes.
kubectl exec -n job-radar postgres-1 -c postgres -- psql -Atq -d jobradar -c 'SELECT pg_switch_wal()' >/dev/null
sleep 20
kubectl apply -f deploy/backup/restore-r2.yaml >/dev/null
echo "Restoring from R2; this takes a few minutes"
kubectl wait cluster.postgresql.cnpg.io/postgres-restore -n job-radar --for=condition=Ready --timeout=15m >/dev/null
for try in $(seq 30); do # the operator restarts the new database once
  if kubectl exec -i -n job-radar postgres-restore-1 -c postgres -- psql -At -d jobradar \
    < deploy/backup/count.sql > "$tmp/copy" 2>/dev/null; then break; fi
  [ "$try" -lt 30 ] || { echo "FAIL  the restored database doesn't answer"; exit 1; }
  sleep 5
done
compare "$tmp/live" "$tmp/copy"
echo "OK    the backup at Cloudflare R2 can be restored"
