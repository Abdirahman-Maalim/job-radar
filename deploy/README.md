# Deployment

## Ansible (`deploy/ansible`)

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
## Kubernetes (`deploy/k8s`)

`base/` is the same everywhere; `overlays/` holds what differs per environment.

```bash
make k8s-operators   # CloudNativePG and Sealed Secrets: pinned versions, checksum-verified
make k8s-images      # build the images and load them into k3s
make k8s-seal        # encrypt the secrets in .env into overlays/local/app-secrets.yaml
make k8s-local       # job-radar on this machine's k3s
make k8s-seed        # the companies to scan (first time only)
make k8s-open        # site on localhost:8080, caught emails on localhost:8025
```

Only the cluster that sealed `app-secrets.yaml` can decrypt it. After changing a secret in
`.env`, or on a new cluster: `make k8s-seal`, then `make k8s-local`.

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
