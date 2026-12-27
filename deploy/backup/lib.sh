# Shared by the scripts here. They read .env through make and never print a value from it.
# shellcheck shell=bash
cd "$(dirname "${BASH_SOURCE[0]}")/../.."
rclone_image=$(sed -n 's/.*image: \(docker.io\/rclone[^ ]*\)/\1/p' deploy/k8s/base/backup.yaml)
postgres_image=$(sed -n 's/.*image: \(postgres:[^ ]*\)/\1/p' compose.yaml | head -n 1)
BACKUP_FOLDER=${BACKUP_FOLDER:-local}
export BACKUP_FOLDER

need() {
  local name
  for name in "$@"; do
    [ -n "${!name:-}" ] || { echo "$name is not set in .env"; exit 1; }
  done
}

# b2 <write|read> <b2.sh arguments>: with the cluster's key, or with the one only .env has.
b2() {
  local id=$B2_KEY_ID key=$B2_KEY
  if [ "$1" = read ]; then id=$B2_READ_KEY_ID key=$B2_READ_KEY; fi
  shift
  B2_KEY_ID=$id B2_KEY=$key docker run --rm -i --read-only --cap-drop ALL --user 1000:1000 \
    -e B2_ENDPOINT -e B2_BUCKET -e B2_KEY_ID -e B2_KEY -e BACKUP_PASSWORD -e BACKUP_FOLDER \
    -v "$PWD/deploy/k8s/base/b2.sh:/b2.sh:ro" --entrypoint sh "$rclone_image" /b2.sh "$@"
}

live() { kubectl exec -i -n job-radar postgres-1 -c postgres -- psql -At -d jobradar < deploy/backup/count.sql; }

# compare <file with the live numbers> <file with the copy's>. The copy is a little older, so it
# may differ a little; a table that is empty only there means it failed.
compare() {
  printf '%-15s %10s %10s\n' "" live copy
  join -a 1 -e - -o 0,1.2,2.2 <(sort "$1") <(sort "$2") |
    awk '{ printf "%-15s %10s %10s\n", $1, $2, $3 } $3 == "-" || ($2 > 0 && $3 == 0) { bad = 1 }
         END { if (bad || !NR) { print "FAIL  the copy is not complete"; exit 1 } }'
}
