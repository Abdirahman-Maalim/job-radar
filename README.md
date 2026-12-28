# job-radar

[![CI](https://github.com/Abdirahman-Maalim/job-radar/actions/workflows/ci.yml/badge.svg)](https://github.com/Abdirahman-Maalim/job-radar/actions/workflows/ci.yml)

Language job alerts (interpreting, translation, transcription, AI training) in **every language pair**.
Sign up with your language pairs: job-radar watches company career pages, finds the
jobs that fit your languages, type of work and work mode, and emails them to you.

| Plan | Price | Language pairs | New jobs arrive |
|------|-------|----------------|-----------------|
| Free | $0 | 1 | after a delay (`FREE_DELIVERY_DELAY`, 12h in production) |
| Paid | $5/month or $53/year; in Kenya KES 650 or KES 6,900 | up to 6 | at once |

A user is on the paid plan while a row in `subscriptions` has `paid_until` in the future.
Only the payment provider's signed webhook writes that table, never a user's own request.
After a paid plan ends, extra pairs stay saved but unused until the user upgrades again.

> **Status:** sign-up, scanning (12 careers systems plus the Jooble and Adzuna job boards),
> matching, HTML email alerts, self-service settings, the website and Paystack billing all
> work end to end. The stack runs in containers locally, and on k3s (installed by Ansible)
> with CloudNativePG, Sealed Secrets, network policies and ArgoCD, watched from Grafana Cloud,
> with alerts by email and a [runbook](docs/runbooks.md) for each. The database is backed up to two
> companies, and [restoring it](deploy/README.md#backups-deploybackup) is practised.
> Next: Terraform and Cloudflare for production on Oracle Cloud.

## How it works

```
 company career pages            PostgreSQL                         subscribers
 (12 careers systems)
  Greenhouse, Lever,   scanner   ┌──────────┐  matcher   ┌───────────┐  notifier
  Ashby, Workable,   ──────────► │   jobs   │ ─────────► │  matches  │ ──────────► email digest
  SmartRecruiters,   classifies  └──────────┘  language, └───────────┘  instant/daily/
  Recruitee, Breezy, languages &               service,                 weekly, with
  BambooHR,          service type,             work mode,               one-click unsubscribe
  Teamtailor,        work mode, countries      location
  Personio, Workday,
  UKG
```

| Service | What it does |
|---|---|
| `cmd/api` | The website (pages embedded in the binary) and its API: sign-up with double opt-in, confirm, unsubscribe, settings, payments; daily clean-up of old data |
| `cmd/scanner` | Reads each company's ATS board, classifies every job (languages, service type, work mode, countries from the location, work type), stores the language jobs and closes those that disappear |
| `cmd/matcher` | Matches open jobs to active subscribers by language, service, work mode, work type and location; new subscribers get the last 30 days in two welcome emails |
| `cmd/notifier` | Emails due matches as a digest, several users at a time; a short lease keeps two copies from emailing the same user at once |
| `cmd/discover` | Finds which ATS a company uses (careers-page links first, then name guesses) and prints SQL to review |
| `cmd/migrate` | Database migrations (goose, embedded in the binary) |

**Location rules.** On-site and hybrid jobs go to people in that country, and in their city when
they gave one. Remote jobs (or jobs that don't say) go to people in the countries the posting names,
or who chose those countries under "countries I can work for". A job whose location names no
country we recognise (a region such as "EMEA", "Worldwide", or plain "Remote") goes to everyone, so
nobody misses a job because a location couldn't be read.

**Work type.** Freelance, full-time or part-time comes from the careers system's own employment
type (Lever, Ashby, SmartRecruiters, Breezy, Recruitee, Personio) and from the title ("Part Time",
"Contract Interpreter"). A job that doesn't say goes to everyone. When neither title nor location
says how the job is done, specific phrases in the description do ("fully remote", "hybrid role").

## Website

`web/` holds the site's TypeScript and CSS; `make web` type-checks it and builds it with esbuild
into `internal/web/assets`, which the Go API embeds and serves next to its HTML templates. No
framework: a few hundred lines of TypeScript, about 20 KB per page, two build dependencies
(TypeScript and esbuild), installed with `npm ci --ignore-scripts`. Pages are served with a strict
Content Security Policy (only our own scripts and styles, nothing inline, no third parties), and
email links carry their token after `#`, which never reaches a server and is removed from the
address bar as soon as the page reads it. Fonts (Inter and Space Grotesk, OFL) are bundled and
served from our own domain, so no font service sees our visitors.

**Scripts and styles:** their addresses carry a version made from the content (`home.js?v=…`), so
after a release no browser mixes a new page with a script it kept from the old one.

**Home page:** the two language boxes at the top fill in the sign-up form further down. The page
says "over 200 companies"; a test counts the companies in `db/seed` and fails if that stops being
true. Free members get new jobs after `FREE_DELIVERY_DELAY`, so the page promises hourly checks
and not hourly emails.

**Public job pages:** `/jobs` lists every language with open jobs and `/jobs/somali` shows one
language's newest 50. The API rebuilds them every 10 minutes and serves them from memory, so
visitors never cause a database query. New jobs appear there after `PUBLIC_JOBS_DELAY` (24h), so
subscribers see them first. Jobs from Jooble and Adzuna are left out: they are allowed in emails
only. `/sitemap.xml` lists the languages with jobs; pages opened from email links are `noindex`.

Payment options follow the visitor's country: people in Kenya see M-Pesa and prices in
shillings, everyone else sees card and prices in US dollars. The page uses the country header
from the proxy (`VISITOR_COUNTRY_HEADER`), and the API independently allows only the way to pay that
belongs to the country given at sign-up.

**My alerts** (`/manage`) opens from the link in every alert email. People change their
languages and settings, go instant or add M-Pesa time, update or cancel their card on Paystack,
stop or restart alerts, and ask for the link that deletes their account. There are no accounts or passwords: the
signed link is the key, it lives only in the page's memory, and anyone without one can ask for
a fresh link by email (the answer never shows whether an address is subscribed).

## Job boards

Besides companies' own careers systems, the scanner can search **Jooble** and **Adzuna**
(set `JOOBLE_KEYS`, `ADZUNA_APP_ID` and `ADZUNA_APP_KEY`). Each board-and-country pair is a
row in `companies`, scanned every few hours to stay inside the free plans' daily limits.
- **No duplicates:** a board job that's also on the employer's own system (same company,
  title and place) is skipped, and the board's copy closes as soon as the employer lists it.
- **Closing:** a board shows only its best matches, so its jobs close after 7 days unseen,
  not after one missed scan.
- **Credit:** emails say "via Adzuna" or "via Jooble", linked to the board (Jooble: to that
  country's site). The boards' own job links are never changed.
- **Jooble keys:** one per country, from that country's site (`ke.jooble.org/api/about`).- **Keys:** never written to logs: errors from the HTTP client carry no URLs.

## Tech stack
- **Go** (standard library `net/http` and `log/slog`, `pgx`, `goose`)
- **PostgreSQL 17**
- **GitHub Actions** CI: unit tests, database tests run as each production role, migration
  round trips, an end-to-end email test with Mailpit, `govulncheck`, `staticcheck`, `gosec`, `gitleaks`; plus CodeQL code scanning
- **Docker:** one multi-stage Dockerfile builds a distroless, non-root image per program; Compose runs the full stack; CI scans every image with Trivy
  and, on main, publishes each image to GitHub's registry with a signed record of its origin
- **Ansible** installs k3s (pinned version, checksum-verified binary) and secures the server: SSH keys only, a closed firewall, automatic security updates (see [deploy/README.md](deploy/README.md))
- **Kubernetes** runs the programs, the CloudNativePG database and Sealed Secrets (`deploy/k8s`)
- **Network policies** block everything by default; each program reaches only what it needs
- **ArgoCD** keeps the cluster equal to `main`: migrations first, then the new programs; it never deletes the database
- Planned: Terraform, Cloudflare Tunnel, Prometheus and Grafana on Oracle Cloud
## Security by design
- **Least privilege in the database.** Each service connects as its own role, with column-level
  grants: the scanner can't read users, the matcher can't read emails, the notifier can't read
  names or language pairs. CI proves each limit.
- **Double opt-in.** Confirmation tokens are single-use, expire after 24 hours and are stored only
  as SHA-256 hashes. The confirmation email lists the chosen language pairs, so nobody can
  quietly subscribe someone else to alerts they didn't choose.
- **One-click unsubscribe** (RFC 8058) with HMAC-signed links.
- **Safe HTML emails.** Every email has a plain-text and an HTML version. Job titles and
  companies come from the internet, so the HTML is built only with `html/template`, which
  escapes them, and only `http(s)` links can become clickable. The person's own name never
  appears in an email, so nobody can use the sign-up form to put their text in front of others.
- **Self-service without accounts.** Every alert email has a signed "manage" link that expires
  after 7 days and is signed for a different purpose than unsubscribe links. It goes in an
  `Authorization` header, never in a URL the server logs. Deleting an account takes a second
  link, emailed on request and valid for one hour. It removes the account
  from the live database at once; backups expire after about 30 days.
- **SSRF protection.** Outbound requests can only reach public IPs on ports 80 and 443;
  ATS slugs and websites are validated before any request.
- **Data minimization.** Unconfirmed sign-ups, used tokens and old matches are deleted on a schedule.
- No secrets or email addresses in logs; identical responses to prevent account enumeration;
  per-IP rate limits; security headers; strict JSON input validation plus database `CHECK` constraints.
  - **Locked-down containers.** Distroless images with no shell or package manager, running as uid 65532
  with a read-only root filesystem, all Linux capabilities dropped and `no-new-privileges`. The database
  network is internal (no internet); only the API and scanner can reach out, and every published port
  binds to `127.0.0.1`. Base images are pinned by digest, and CI fails on fixable HIGH/CRITICAL vulnerabilities.
- Pinned tool versions, and GitHub Actions pinned to commit SHAs.
- See [docs/security-conventions.md](docs/security-conventions.md) and [SECURITY.md](SECURITY.md).

## Run locally
Requires Go, Docker and make.

```bash
cp .env.example .env        # then set your own passwords (openssl rand -hex 16)
make db-up mail-up          # Postgres + Mailpit (local fake mail inbox on :8025)
make db-setup               # migrations + least-privilege roles
make db-seed                # starter companies
make run                    # API on :8080
```

Then, in another terminal:
```bash
make scan                   # read every company's job board
make match                  # match jobs to confirmed subscribers
make notify                 # send the due emails (see them at localhost:8025)
```

| Command | What it does |
|---|---|
| `make test` | Unit tests with the race detector |
| `make test-integration` | Database tests against your local Postgres, as the real roles |
| `make sec` | Vulnerability, lint, security and secret scans |
| `make discover` | Find ATS boards for the companies in `db/seed/watchlist.txt` (`LIST=db/seed/watchlist-more.txt` for the longer list) |
| `make discover-boards` | Read about 34,000 public job boards and list the companies that hire for language work |
| `make reclassify` | Re-run the classifier over stored jobs after improving its rules |
| `make db-status` | Show applied migrations |

## Run with Docker
Requires Docker with Compose v2 and make.

```bash
cp .env.example .env        # then set your own passwords (openssl rand -hex 16)
make up                     # creates the data volume if needed, builds and starts everything
make db-seed                # starter companies (needs Go; the database is on 127.0.0.1:5432)
```

Compose starts the database and Mailpit, runs the migrations and creates the roles, then starts
the API (localhost:8080), matcher and notifier. The scanner only runs on demand:

```bash
docker compose --profile scan run --rm scanner -once
docker compose logs -f api   # follow a service's logs
make down                    # stop everything; the data volume is kept
```

| Command | What it does |
|---|---|
| `make images` | Build every program image |
| `make image-scan` | Trivy vulnerability scan of each image |
| `make config-scan` | Trivy misconfiguration scan of the repo |

`make up` and `make db-up` use the same container names, so stop one setup
(`make down`, or `make db-down mail-down`) before starting the other.

## Deployment
Production runs on k3s. See [deploy/README.md](deploy/README.md).

## API
| Method | Path | Purpose |
|---|---|---|
| GET | `/healthz` | Liveness: the process is up |
| GET | `/readyz` | Readiness: the database is reachable |
| GET | `/jobs`, `/jobs/{language}` | Open jobs by language |
| GET | `/sitemap.xml`, `/robots.txt` | For search engines |
| POST | `/api/signup` | Register; sends a confirmation email listing the chosen pairs |
| POST | `/api/confirm` | Confirm with the emailed token |
| POST | `/api/unsubscribe` | One-click unsubscribe with a signed token |
| PUT | `/api/alerts` | Stop or restart alerts (settings token) |
| POST | `/api/manage/link` | Email a fresh "manage your alerts" link (same answer for any address) |
| GET | `/api/preferences` | See your settings (`Authorization: Bearer <link token>`) |
| PUT | `/api/preferences` | Change them; validated exactly like sign-up |
| POST | `/api/account/delete-link` | Email a link that deletes the account (settings token; cancel a card subscription first) |
| DELETE | `/api/account` | Delete everything about you, with the token from that email |
| POST | `/api/billing/checkout` | Start paying: `{"interval": "month"\|"year", "method": "card"\|"mobile_money"}`, answers Paystack's checkout URL |
| POST | `/api/billing/manage` | Link to Paystack's page to update the card or cancel |
| POST | `/api/webhooks/paystack` | Paystack events, signature-checked |

### Payments

Paystack takes the money: **cards** pay in US dollars, subscribe and renew on Paystack's side;
in Kenya, **M-Pesa** buys a prepaid month or year in shillings. Paystack charges a card what its plan
says, so checkout first checks that the plan matches our dollar price. Only Paystack's signed webhook makes anyone paid, and job-radar then asks
Paystack directly what was paid (`/transaction/verify`) before granting anything; the page a customer
returns to after paying is never trusted. Each event is applied once, every payment is recorded in a
`payments` ledger kept for tax (no names or emails; it outlives deleted accounts), and
`make payments-csv MONTH=2026-12` exports a month. Without `PAYSTACK_SECRET_KEY` billing is off and these
endpoints answer 503.
