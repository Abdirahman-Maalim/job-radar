# Deployment

## Ansible (`deploy/ansible`)

### k3s (`playbooks/k3s.yml`)

Installs k3s on a server: a pinned version, with the binary checked against the release's
SHA-256 list. Traefik and ServiceLB are disabled (traffic arrives through Cloudflare Tunnel),
secrets are encrypted at rest, and the kubeconfig is readable only by the admin user.

```bash
cd deploy/ansible
ansible-playbook playbooks/k3s.yml --check --diff   # dry run
ansible-playbook playbooks/k3s.yml                  # a second run should report changed=0
```

`inventory/local.yml` targets this machine. The production server gets its own inventory.

To upgrade k3s, change `k3s_version` in `roles/k3s/defaults/main.yml` in a PR. To see the
current stable version:

```bash
curl -s -o /dev/null -w '%{redirect_url}\n' https://update.k3s.io/v1-release/channels/stable
```
### Server security (`playbooks/harden.yml`)

```bash
make server-check    # what would change
make server-harden   # do it
make server-keep     # after signing in from another window
```

| What | How |
|---|---|
| SSH | Keys only, one user, no root. Tunnels only to the server's own ports |
| Firewall | Only port 22 is open, also when a container publishes a port. One address may open 10 SSH connections a minute |
| Updates | Ubuntu's security updates install every day; the server restarts at 02:30 when a new kernel needs it (not on the local VM) |
| Kernel | Ignores route changes from neighbours; hides kernel messages and addresses from programs without root rights |

**It can't lock you out for good.** It stops before changing anything if the user has no SSH key. The SSH
and firewall rules undo themselves after 10 minutes unless they are kept: on another machine
Ansible does that after signing in again, on this machine `make server-keep` does. By hand: `make server-undo`.

The rules are in their own nftables table, `job_radar`, so they and Kubernetes don't touch each
other's. See what they dropped: `sudo nft list chain inet job_radar incoming`.

To open a port, add it to `hardening_open_tcp_ports` in the server's inventory.

## Kubernetes (`deploy/k8s`)

`base/` is the same everywhere; `overlays/` holds what differs per environment.

```bash
make k8s-operators     # CloudNativePG and Sealed Secrets: pinned versions, checksum-verified
make k8s-barman-cloud  # CloudNativePG's backup plugin, the same way
make k8s-argocd        # ArgoCD, the same way
make k8s-seal          # encrypt the secrets in .env into overlays/local/app-secrets.yaml
make k8s-seal-backups  # try the backup keys in .env and encrypt them into backup-keys.yaml
make k8s-gitops        # ArgoCD deploys main, now and after every merge
make k8s-seed          # the companies to scan (first time only)
make k8s-open          # site on localhost:8080, caught emails on localhost:8025
make k8s-argocd-open   # ArgoCD on localhost:8088
```

Only the cluster that sealed `app-secrets.yaml` can decrypt it. After changing a secret in
`.env`, or on a new cluster: `make k8s-seal`, then merge the changed file.

### Releases

ArgoCD keeps the cluster equal to `overlays/local` on `main`. A deployment goes in order:
settings, secrets and database, then migrations, then the programs. If the migrations fail,
the old programs keep running. Changes made by hand are put back. The database and its
namespace are never deleted, even if their files disappear from git.

After every merge that changes the programs, CI publishes the images and opens a release pull
request (`deploy/release-pr.sh`). It only changes the digests in `overlays/local/kustomization.yaml`,
and merging it is the deployment. A newer release closes an older one that wasn't merged. To run
the checks on it, press "Approve workflows to run" in the pull request. This needs one setting:
Settings > Actions > General > "Allow GitHub Actions to create and approve pull requests".

```bash
make k8s-release COMMIT=44e299a   # an older commit: a rollback
make k8s-release                  # the newest commit on main, if CI couldn't open the release
```

Commit that change in a pull request of your own. A rollback doesn't undo migrations, so a migration must leave the previous
version working: add first, remove in a later release.

### Trying code before merging

```bash
make k8s-images    # build the images and load them into k3s
make k8s-local     # pause ArgoCD and run them (overlays/dev)
make k8s-gitops    # go back to main
```

The scanner runs hourly. To run it now:

```bash
kubectl create job -n job-radar --from=cronjob/scanner scan-now
```

Two checks:

```bash
make k8s-check      # manifests against the Kubernetes schemas; needs no cluster, runs in CI
make k8s-netcheck   # what each program can reach on the running cluster
```

`base/network.yaml` blocks all traffic, then opens what each program needs. A program that
needs a new connection needs a rule there first.

## Images

Every merge to `main` that passes CI publishes one image per program, for amd64 and arm64:
`ghcr.io/abdirahman-maalim/job-radar-{api,scanner,matcher,notifier,migrate}`, tagged with the
full commit hash. The run's summary page lists their digests. There is no `latest` tag:
deployments name an exact digest.

To check that an image was built by this repository's CI on `main`:

```bash
gh attestation verify oci://ghcr.io/abdirahman-maalim/job-radar-api:<commit> \
  --repo Abdirahman-Maalim/job-radar --source-ref refs/heads/main
```

## Monitoring (`deploy/monitoring`)

A collector (Grafana Alloy) in its own namespace sends to Grafana Cloud:

- **Metrics:** disk, memory and processor use, the database's state, and ArgoCD's view of job-radar
- **Logs:** everything from job-radar except health checks; from the rest, warnings and errors only
- **Events:** Kubernetes' own warnings, such as an image that can't be pulled

It can read pods, logs, events and measurements, but no secrets, and it can't change anything.
Its key may only send data. `config.alloy` names every metric that may leave the cluster, to
stay inside the free plan (10,000 series, 50 GB of logs).

```bash
make k8s-seal-monitoring   # encrypt GRAFANA_CLOUD_TOKEN from .env into token.yaml
make k8s-monitoring        # install it, and again after a change here
```

ArgoCD doesn't manage it, because it needs read access to the whole cluster.

### Alerts and dashboard (`deploy/monitoring/grafana`)

`alerts.go` holds every alert and `dashboard.go` the dashboard. `make grafana` writes them to
Grafana Cloud, where the alerts are read-only, so git stays the one place to change them. Alerts
arrive by email with a link to their section in [docs/runbooks.md](../docs/runbooks.md).

```bash
make grafana        # install or update; needs GRAFANA_URL, GRAFANA_ADMIN_TOKEN and ALERT_EMAIL in .env
make grafana-test   # add an alert that fires at once; run "make grafana" to remove it
```

Writing alerts needs a token with the Admin role, and only while these commands run: give it an
expiry of one day and make a new one when an alert changes.

Tests fail when an alert has no runbook, uses a metric `config.alloy` doesn't send, or looks for
a log message no program writes. A server that is off sends nothing and raises no alert, which
suits a laptop. Production needs one for silence as well.

## Backups (`deploy/backup`)

| | Cloudflare R2 | Backblaze B2 |
|---|---|---|
| What | the whole database server, and every change since | an export of the database |
| Made by | CloudNativePG's Barman Cloud plugin | `pg_dump` and rclone (CronJob `dump`) |
| When | 01:10 UTC, and changes within 5 minutes | 01:40 UTC |
| Goes back to | any moment of the last 30 days | any night of the last 30 days |
| Encrypted | by Cloudflare | here, with `BACKUP_PASSWORD`, before it leaves |
| The cluster's key can | read, write and delete in one bucket | only write in one bucket |

Two tools, two companies and two formats, so one mistake can't spoil both. The cluster can't read
or delete what is at B2: a lifecycle rule on that bucket removes copies after 30 days.

```bash
make backup-now        # both now, without waiting for the night
make restore-test-r2   # restore R2's into a second database on the cluster, compare, delete it
make restore-test-b2   # restore B2's into a throwaway container on this machine and compare
```

Run both restore tests every month and after every change here.

### Restoring for real

A mistake (rows deleted, the server fine): change `restore-r2.yaml` to stop before it happened,
`recovery: { source: r2, recoveryTarget: { targetTime: "2027-01-31 09:00:00+00" } }`, apply it, copy the
missing rows from `postgres-restore`, and delete it.

The server is gone:

1. Build a new one: Ansible, then the commands under Kubernetes above, up to `make k8s-seal-backups`.
   `.env` has every key. Keep a copy of `.env` in a password manager, or this can't be done.
2. In `base/postgres.yaml`, replace `bootstrap` with the `bootstrap` and `externalClusters` of
   `deploy/backup/restore-r2.yaml`, and add `serverName: postgres-2` to the plugin's parameters, so the
   new database doesn't write over the old one's backups.
3. Merge, then `make k8s-gitops`. When the site works: `make backup-now`.

**Then delete again whoever left after the backup's moment**, or they get emails they stopped. Stop the
notifier first (`kubectl scale -n job-radar deployment/notifier --replicas=0`). In Grafana, Explore, Loki:

```
{namespace="job-radar", container="api"} |~ "account deleted|alerts stopped"
```

For each `user_id` since that moment: `account deleted` means `DELETE FROM users WHERE id = '…'`, `alerts stopped`
means `UPDATE users SET status = 'unsubscribed', updated_at = now() WHERE id = '…'`. Grafana keeps logs for 14 days.

If R2 is gone too, start with an empty database and load B2's copy, as `restore-b2.sh` does.
