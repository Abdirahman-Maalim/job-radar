# job-radar

[![CI](https://github.com/Abdirahman-Maalim/job-radar/actions/workflows/ci.yml/badge.svg)](https://github.com/Abdirahman-Maalim/job-radar/actions/workflows/ci.yml)

Free job alerts for translators and interpreters in **every language pair**.
Sign up with up to three language pairs, and job-radar watches company career pages and job boards and emails you matching jobs.

> Status: early development. The backend sign-up flow is done; job scanning, matching and the website are next.

## Tech stack
- **Go** API (standard library `net/http`, `pgx`, `goose` migrations)
- **PostgreSQL 17**
- **GitHub Actions** CI: tests, `govulncheck`, `staticcheck`, `gosec`, `gitleaks`, migration round-trip tests
- Planned: Docker, k3s on Oracle Cloud, Terraform, Ansible, ArgoCD (GitOps), Cloudflare

## Security by design
- Double opt-in sign-up; confirmation tokens are single-use, expire after 24h, and are stored only as SHA-256 hashes
- The API connects as a least-privilege database role that cannot create or drop tables (verified in CI)
- Strict JSON input validation plus database `CHECK` constraints
- Per-IP and per-email rate limiting; identical responses to prevent account enumeration
- Security headers, request IDs, no secrets or query strings in logs
- Pinned tool versions and GitHub Actions pinned to commit SHAs
- See [docs/security-conventions.md](docs/security-conventions.md) and [SECURITY.md](SECURITY.md)

## Run locally
Requires Go, Docker and make.

```bash
cp .env.example .env        # then set your own passwords (openssl rand -hex 16)
make db-up mail-up          # Postgres + Mailpit (local fake mail inbox on :8025)
make db-setup               # migrations + least-privilege app role
make run                    # API on :8080
```

| Command | What it does |
|---|---|
| `make test` | Unit tests with the race detector |
| `make sec` | Vulnerability, lint, security and secret scans |
| `make db-status` | Shows applied migrations |

## API
| Method | Path | Purpose |
|---|---|---|
| GET | `/healthz` | Liveness: the process is up |
| GET | `/readyz` | Readiness: the database is reachable |
| POST | `/api/signup` | Register; sends a confirmation email |
| POST | `/api/confirm` | Confirm with the emailed token |