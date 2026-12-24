# syntax=docker/dockerfile:1
# Dockerfile syntax 1 (BuildKit): enables the RUN --mount cache mounts below.

# ─── Stage 1: frontend ──────────────────────────────────────────────────────────────
# Turns web/src (TypeScript, CSS, fonts) into internal/web/assets, which the api
# program embeds (internal/web/web.go: //go:embed templates/*.html assets).
# Same steps as `make web`. Build-only: nothing from this stage is shipped except
# the assets folder, copied by stage 2.
#
# node:26-slim: Node 26 LTS (supported to April 2029) on Debian without compilers.
# Pinned by digest: the base image can't change without this line changing.

FROM --platform=$BUILDPLATFORM node:26-slim@sha256:d1bc497dd8ceb2b022365a924f667bca16d1cfe64079911ede70f426a8346818 AS frontend

# /src/web mirrors the repo, so the build's ../internal/web/assets lands in
# /src/internal/web/assets. Build tools run as "node" (uid 1000), not root.
WORKDIR /src/web
RUN mkdir -p /src/internal/web/assets && chown -R node:node /src
USER node

# Package list on its own layer: the install step is cached until it changes.
COPY --chown=node:node web/package.json web/package-lock.json ./

# npm ci: exact lockfile versions, each checked against its sha512 hash.
# --ignore-scripts: no package install scripts (esbuild's platform binary arrives as
#   a normal package). The npm cache mount stays on the build machine, outside the image.
RUN --mount=type=cache,target=/home/node/.npm,uid=1000,gid=1000 \
    npm ci --ignore-scripts --no-audit --no-fund

# Source: only what the build reads. Local node_modules and assets are excluded by
# .dockerignore.
COPY --chown=node:node web/tsconfig.json ./
COPY --chown=node:node web/src ./src
COPY --chown=node:node web/public ./public

# Type check, then build: a type error fails the image build.
RUN npm run --silent check && npm run --silent build

# ─── Stage 2: build ──────────────────────────────────────────────────────────────
# Compiles the five programs (api, scanner, matcher, notifier, migrate) into static
# executables. The website assets from stage 1, the HTML and email templates and the
# SQL migrations are embedded into them (//go:embed), so each program is one file
# that needs nothing else at run time. Build-only: only /out is used by stage 3.
#
# golang:1.27.5: the same Go as `toolchain go1.27.5` in go.mod, the VM and CI.

FROM --platform=$BUILDPLATFORM golang:1.27.5@sha256:69a66737734b5ce5a8fd0d5f4a6f2cfa052d4c5771d9617947b0603680551deb AS build

WORKDIR /src

# CGO_ENABLED=0: pure Go, no C libraries; the programs run on distroless (no libc).
# GOTOOLCHAIN=local: only this image's Go is used, never a downloaded one; a version
#   mismatch with go.mod fails the build.
# GOFLAGS: -trimpath leaves no build-machine paths in the programs; -buildvcs=false
#   because .git is excluded from the build (.dockerignore).
ENV CGO_ENABLED=0 \
    GOTOOLCHAIN=local \
    GOFLAGS="-trimpath -buildvcs=false"

# Modules on their own layer (cached until go.mod or go.sum change).
# go mod verify: every module is checked against its hash in go.sum.
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download && go mod verify

# Only what the five programs are built from (checked with `go list -deps`).
COPY cmd ./cmd
COPY internal ./internal
COPY db/migrations ./db/migrations

# The built website from stage 1, in the folder web.go embeds. Copied after the
# source, so it replaces internal/web/assets (only README.txt in git).
COPY --from=frontend /src/internal/web/assets ./internal/web/assets

# TARGETOS/TARGETARCH: what the image is built for, filled in by BuildKit. Go compiles for
# another processor by itself, so amd64 and arm64 images need no emulation.
ARG TARGETOS TARGETARCH

# -ldflags "-s -w": no debug symbols; smaller programs, same behaviour.
# Cache mounts for modules and compiled packages stay on the build machine.
# `|| exit 1`: one program failing fails the whole step.
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    for p in api scanner matcher notifier migrate; do \
        GOOS=$TARGETOS GOARCH=$TARGETARCH go build -ldflags="-s -w" -o "/out/$p" "./cmd/$p" || exit 1; \
    done

# ─── Stage 3: runtime images, one per program ─────────────────────────────────────
# What is deployed. Each image holds one program on distroless: CA certificates
# (HTTPS to Paystack, job sources, SMTP) and timezone data, but no shell, package
# manager or tools. Settings and secrets come from environment variables at start;
# nothing is stored in the images.
#
# static-debian13: for static Go programs (CGO_ENABLED=0), about 2 MB.
# :nonroot: runs as uid/gid 65532. Programs are owned by root (read and run only), so
#   a running program can't modify itself. None of them writes files, so they also run
#   on a read-only filesystem.

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5 AS runtime
USER 65532:65532
LABEL org.opencontainers.image.source="https://github.com/Abdirahman-Maalim/job-radar" \
      org.opencontainers.image.licenses="Proprietary"

# scanner: reads careers systems and job boards every SCAN_INTERVAL.
FROM runtime AS scanner
COPY --from=build /out/scanner /scanner
ENTRYPOINT ["/scanner"]

# matcher: pairs new jobs with users.
FROM runtime AS matcher
COPY --from=build /out/matcher /matcher
ENTRYPOINT ["/matcher"]

# notifier: sends alert emails and renewal reminders.
FROM runtime AS notifier
COPY --from=build /out/notifier /notifier
ENTRYPOINT ["/notifier"]

# migrate: database migrations, run once per release before the others start.
# CMD is the default argument: `up`; another command can be given at run time.
FROM runtime AS migrate
COPY --from=build /out/migrate /migrate
ENTRYPOINT ["/migrate"]
CMD ["up"]

# api: website, sign-up, settings and the Paystack webhook, on PORT (8080).
# Last stage, so a plain `docker build .` builds the api.
FROM runtime AS api
COPY --from=build /out/api /api
EXPOSE 8080
ENTRYPOINT ["/api"]