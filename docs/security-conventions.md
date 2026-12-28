# Security conventions

These rules apply to every change. A PR that breaks one needs a written reason.

## Code
- Validate all input at the edge (type, length, allowed values). Reject, don't "fix".
- SQL only through parameterized queries (pgx). Never build SQL with string concatenation.
- Never log secrets, tokens, passwords, email bodies, or query strings (tokens can live there).
- Log personal data (emails, names) only when needed, never in error messages returned to users.
- Errors to clients are generic ("invalid request"); details go to logs with the request ID.
- Every outbound HTTP call has a timeout and a size limit on the response.
- Random values for tokens use crypto/rand only. Store only a hash of tokens (SHA-256), never the token.
- Magic links expire (15 min for login, 24 h for email confirmation) and work once.

## HTTP
- Security headers, body size limit, panic recovery and request IDs on every route (internal/httpx).
- Server timeouts always set. No CORS wildcard: allow only our own site origins.
- Rate limit every public endpoint (sign-up, magic link, unsubscribe).

## Data and privacy
- Collect only the 10 fields the form needs. No phone, address, DOB or CV.
- Each program has its own database user with only the rights it needs (`db/grants.sql`). A new table gives none until a grant is added there.
- Unsubscribe and "delete my data" always work, without logging in.

## Secrets
- No secrets in Git, ever. Local: .env (git-ignored). Kubernetes: Sealed Secrets.
- Rotate any secret that touched a commit, a log, or a chat.

## Dependencies and supply chain
- Few dependencies; prefer the standard library. Each new one needs a reason in the PR.
- `make sec` must pass: govulncheck, staticcheck, gosec, gitleaks.
- Dependabot keeps Go modules, GitHub Actions and base images updated.
- CI pins tool versions and GitHub Actions by commit SHA.

## Containers and Kubernetes
- Distroless or scratch images, non-root user, read-only root filesystem, no shell.
- Pod Security "restricted", NetworkPolicies (deny by default), resource limits on every pod.
- Images are scanned (Trivy) and signed (GitHub attestations) in CI, and deployed by exact digest. The cluster doesn't check the signature.

## Servers
- SSH keys only, no root login, firewall default deny, automatic security updates (Ansible role `hardening`).
- No open inbound ports for the app: traffic only through Cloudflare Tunnel.