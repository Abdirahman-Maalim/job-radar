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
make k8s-operators   # CloudNativePG: pinned version, checksum-verified
make k8s-images      # build the images and load them into k3s
make k8s-local       # job-radar on this machine's k3s
```
