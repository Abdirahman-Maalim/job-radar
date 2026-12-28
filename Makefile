-include .env
export

# Pinned security tool versions: upgrade on purpose, not by accident
GOVULNCHECK_VERSION := v1.10.0
STATICCHECK_VERSION := v0.8.2
GOSEC_VERSION       := v2.30.0
KUBECONFORM_VERSION := v0.8.0

# Pinned by digest: Trivy's releases were briefly compromised in March 2026 (CVE-2026-33634)
TRIVY_IMAGE := aquasec/trivy:0.77.0@sha256:6c905f47039ccead7e05e9c452b9a880e02d5a410d7eb6b70fa71fd9f7f54a36
IMAGES      := api scanner matcher notifier migrate
CNPG_VERSION := 1.31.0
CNPG_SHA256  := 8c21ba315125dc9b32f7c7e91dd25afd417b13865d5d4b1fd924b3387a404520
SEALED_VERSION  := 0.41.2
SEALED_SHA256   := 5973b18ef77ae91e464bac62542a12c48844a08da69d80e45a8fc7f0d67fe205
KUBESEAL_SHA256 := 8a73c0b252f6c0e8752a7a749da51f55a6e99dc5603e3bd29ed3c00ff9e82db2
BARMAN_VERSION  := 0.16.0
BARMAN_SHA256   := aee614683892dd4b44ff9f7afaca55254f1c28de17abbaa0552bf2e1228f7155
ARGOCD_VERSION  := 3.6.7
ARGOCD_SHA256   := d66136c93d0bb5af563e5dc784dfdf1276e13a2e2dbcd559454c84ebebcfbb04

# Schemas for k8s-check: Kubernetes itself, then CloudNativePG, Sealed Secrets and ArgoCD
K8S_VERSION  := 1.37.4
K8S_SCHEMAS  := https://raw.githubusercontent.com/yannh/kubernetes-json-schema/d1c4696e4196b30341bd6831f1eaead0585ce936
CRD_SCHEMAS  := https://raw.githubusercontent.com/datreeio/CRDs-catalog/949aa8790a8382b195262b7b0655f7c91989fb62

.PHONY: web web-check run test test-integration build fmt vet db-net db-up db-down db-logs db-reset db-migrate db-status db-roles notify db-seed discover discover-links discover-retry discover-boards scan db-setup db-psql mail-up mail-down reclassify match up down images image-scan config-scan k8s-operators k8s-images k8s-seal k8s-local k8s-argocd k8s-gitops k8s-argocd-open k8s-release k8s-seed k8s-open k8s-check k8s-netcheck k8s-seal-monitoring k8s-monitoring grafana grafana-test k8s-barman-cloud k8s-seal-backups backup-now restore-test-r2 restore-test-b2 server-check server-harden server-keep server-undo tools sec vuln lint secrets payments-csv

db-migrate:
	go run ./cmd/migrate up

db-status:
	go run ./cmd/migrate status

db-roles:
	@test -n "$(APP_DB_PASSWORD)" || (echo "APP_DB_PASSWORD is not set in .env"; exit 1)
	@test -n "$(SCANNER_DB_PASSWORD)" || (echo "SCANNER_DB_PASSWORD is not set in .env"; exit 1)
	@test -n "$(MATCHER_DB_PASSWORD)" || (echo "MATCHER_DB_PASSWORD is not set in .env"; exit 1)
	@test -n "$(NOTIFIER_DB_PASSWORD)" || (echo "NOTIFIER_DB_PASSWORD is not set in .env"; exit 1)
	cat db/roles.sql db/grants.sql | docker exec -i -e APP_DB_PASSWORD -e SCANNER_DB_PASSWORD -e MATCHER_DB_PASSWORD -e NOTIFIER_DB_PASSWORD jobradar-db psql -q -v ON_ERROR_STOP=1 -U jobradar -d jobradar

notify:
	go run ./cmd/notifier -once

db-seed:
	docker exec -i jobradar-db psql -q -v ON_ERROR_STOP=1 -U jobradar -d jobradar < db/seed/companies.sql
	@if [ -f db/seed/discovered.sql ]; then \
		docker exec -i jobradar-db psql -q -v ON_ERROR_STOP=1 -U jobradar -d jobradar < db/seed/discovered.sql; fi

# Discovery output lives in .cache/ (git-ignored), not /tmp, so a reboot can't wipe a
# finished run. Progress: tail -f .cache/discover/discover.log
DISCOVER_DIR := .cache/discover
# Another list: make discover LIST=db/seed/watchlist-more.txt
LIST ?= db/seed/watchlist.txt

# Finds each watch-list company's ATS board; writes SQL to review, never to the database.
discover:
	@mkdir -p $(DISCOVER_DIR)
	go run ./cmd/discover -in $(LIST) -retry-file $(DISCOVER_DIR)/retry.txt \
		> $(DISCOVER_DIR)/discovered.sql 2> $(DISCOVER_DIR)/discover.log
	@grep 'discovery finished' $(DISCOVER_DIR)/discover.log
	@echo "Review $(DISCOVER_DIR)/discovered.sql, then copy the lines you trust into db/seed/discovered.sql"

# Fast pass: careers-page links only, no name guesses. Also reports which careers systems
# we can't read yet ("unsupported_systems" in the last log line), to decide what to add.
discover-links:
	@mkdir -p $(DISCOVER_DIR)
	go run ./cmd/discover -links-only -in $(LIST) -retry-file $(DISCOVER_DIR)/retry.txt \
		> $(DISCOVER_DIR)/discovered-links.sql 2> $(DISCOVER_DIR)/discover-links.log
	@grep 'discovery finished' $(DISCOVER_DIR)/discover-links.log
	@grep "can't read yet" $(DISCOVER_DIR)/discover-links.log | sed 's/.*"company":"\([^"]*\)".*"systems":"\([^"]*\)".*/  \1: \2/' || true
	@echo "Review $(DISCOVER_DIR)/discovered-links.sql, then copy the lines you trust into db/seed/discovered.sql"

# Re-checks only the companies the last run could not check. ONLY=workable asks just that
# system, slowly, after it refused.
discover-retry:
	@test -s $(DISCOVER_DIR)/retry.txt || { echo "Nothing to retry: run make discover first"; exit 1; }
	go run ./cmd/discover -in $(DISCOVER_DIR)/retry.txt -retry-file $(DISCOVER_DIR)/retry-next.txt $(if $(ONLY),-only $(ONLY) -rate 0.2) \
		> $(DISCOVER_DIR)/discovered-retry.sql 2> $(DISCOVER_DIR)/discover-retry.log
	@mv $(DISCOVER_DIR)/retry-next.txt $(DISCOVER_DIR)/retry.txt
	@grep 'discovery finished' $(DISCOVER_DIR)/discover-retry.log
	@echo "Review $(DISCOVER_DIR)/discovered-retry.sql; still unchecked: $(DISCOVER_DIR)/retry.txt"

# Reads the job titles of about 34,000 boards and keeps the companies with language jobs, in
# found.sql. Takes a few hours and about 2 GB; stop it at any time and run it again to go on.
# The lists: "StoreSignal ATS job boards directory" (CC BY 4.0) and public-ats-job-feeds (MIT).
SWEEP_DIR := .cache/sweep
BOARDS_CSV  := https://raw.githubusercontent.com/storesignalhq/ats-job-boards/a20afe04faf38f3535d00067e5aa419fd7e11e2c/boards.csv
BOARDS_JSON := https://raw.githubusercontent.com/jayraj0975/public-ats-job-feeds/347fc782e10d5ccdd43aca996d1a13c2d9eaf608/data/seed_slugs.json
discover-boards:
	@mkdir -p $(SWEEP_DIR)
	@test -s $(SWEEP_DIR)/boards.csv || curl -fsSL -o $(SWEEP_DIR)/boards.csv $(BOARDS_CSV)
	@test -s $(SWEEP_DIR)/boards.json || curl -fsSL -o $(SWEEP_DIR)/boards.json $(BOARDS_JSON)
	@cd $(SWEEP_DIR) && printf '%s\n' \
		"7cc30c064cbf83ef752ecfeda45f3f3805f29b7f0fe0b1d128e9c88fd9516909  boards.csv" \
		"e0362c4670a7d41e2a19bf8ad126aa57161a09b7d49998164f2e70823cc02d1c  boards.json" | sha256sum -c --quiet -
	@go run ./cmd/discover -sweep $(SWEEP_DIR) -rate 1 2>> $(SWEEP_DIR)/sweep.log

scan:
	go run ./cmd/scanner -once

db-setup: db-migrate db-roles

db-psql:
	docker exec -it jobradar-db psql -U jobradar -d jobradar

run: web
	go run ./cmd/api

test:
	go test ./... -race -count=1

# Database tests against your local Postgres (make db-setup first), as the real roles.
# The leading @ keeps make from printing the line: it holds database passwords.
test-integration:
	@TEST_OWNER_DATABASE_URL="$(MIGRATION_DATABASE_URL)" TEST_SCANNER_DATABASE_URL="$(SCANNER_DATABASE_URL)" \
		TEST_NOTIFIER_DATABASE_URL="$(NOTIFIER_DATABASE_URL)" TEST_APP_DATABASE_URL="$(DATABASE_URL)" \
		TEST_MATCHER_DATABASE_URL="$(MATCHER_DATABASE_URL)" \
		go test -race -count=1 -v ./internal/scanner ./internal/notifier ./internal/signup ./internal/manage ./internal/matcher ./internal/billing ./internal/listings

build: web
	CGO_ENABLED=0 go build -trimpath -o bin/api ./cmd/api

fmt:
	gofmt -w .

vet:
	go vet ./...

db-net:
	@docker network inspect jobradar-net >/dev/null 2>&1 || docker network create jobradar-net

db-up: db-net
	@test -n "$(POSTGRES_PASSWORD)" || (echo "POSTGRES_PASSWORD is not set (create .env from .env.example)"; exit 1)
	@if docker container inspect jobradar-db >/dev/null 2>&1; then \
		docker start jobradar-db >/dev/null && echo "jobradar-db already exists: started"; \
	else \
		docker run -d --name jobradar-db --network jobradar-net --restart unless-stopped \
			-e POSTGRES_USER=jobradar -e POSTGRES_DB=jobradar -e POSTGRES_PASSWORD \
			-p 127.0.0.1:5432:5432 -v jobradar-pgdata:/var/lib/postgresql/data \
			--health-cmd "pg_isready -U jobradar -d jobradar" --health-interval 5s --health-timeout 3s --health-retries 10 \
			postgres:17.12; \
	fi

db-down:
	docker rm -f jobradar-db

db-logs:
	docker logs -f jobradar-db

db-reset:
	@test "$(APP_ENV)" = "development" || (echo "db-reset is only allowed when APP_ENV=development"; exit 1)
	@printf "This permanently deletes ALL local database data. Type 'yes' to continue: "; \
		read ans; [ "$$ans" = "yes" ] || (echo "Cancelled."; exit 1)
	docker rm -f jobradar-db
	docker volume rm jobradar-pgdata

mail-up: db-net
	@if docker container inspect jobradar-mail >/dev/null 2>&1; then \
		docker start jobradar-mail >/dev/null && echo "jobradar-mail already exists: started"; \
	else \
		docker run -d --name jobradar-mail --network jobradar-net --restart unless-stopped \
			-p 127.0.0.1:1025:1025 -p 127.0.0.1:8025:8025 axllent/mailpit@sha256:1f1a10999bb1ff72519f4d2693b1e08d878dd90f3beeb6abb5ecf1889f960721; \
	fi

mail-down:
	docker rm -f jobradar-mail

up:
	@test -f .env || (echo ".env is missing (create it from .env.example)"; exit 1)
	@docker volume inspect jobradar-pgdata >/dev/null 2>&1 || docker volume create jobradar-pgdata >/dev/null
	docker compose up --build -d
	docker compose ps

down:
	docker compose down

images:
	@for t in $(IMAGES); do docker build -q --target $$t -t job-radar-$$t:dev . >/dev/null || exit 1; echo "built job-radar-$$t:dev"; done

image-scan:
	@mkdir -p .cache/trivy
	@for t in $(IMAGES); do \
		docker save job-radar-$$t:dev -o .cache/trivy/$$t.tar || exit 1; \
		docker run --rm --read-only --tmpfs /tmp --cap-drop ALL --security-opt no-new-privileges \
			--user "$$(id -u):$$(id -g)" -e HOME=/tmp \
			-v "$(CURDIR)/.cache/trivy:/work" -e TRIVY_CACHE_DIR=/work/db \
			$(TRIVY_IMAGE) image --input /work/$$t.tar --scanners vuln --disable-telemetry --skip-version-check \
			--severity HIGH,CRITICAL --ignore-unfixed --exit-code 1 --no-progress --timeout 15m || exit 1; \
	done

config-scan:
	@mkdir -p .cache/trivy
	@docker run --rm --read-only --tmpfs /tmp --cap-drop ALL --security-opt no-new-privileges \
		--user "$$(id -u):$$(id -g)" -e HOME=/tmp \
		-v "$(CURDIR):/src:ro" -v "$(CURDIR)/.cache/trivy:/work" -e TRIVY_CACHE_DIR=/work/db \
		$(TRIVY_IMAGE) config --quiet --disable-telemetry --skip-version-check --skip-dirs .cache --severity HIGH,CRITICAL --exit-code 1 --timeout 15m /src

SEALED_URL := https://github.com/bitnami-labs/sealed-secrets/releases/download/v$(SEALED_VERSION)

k8s-operators:
	@mkdir -p .cache/k8s
	curl -fsSL -o .cache/k8s/cnpg.yaml https://github.com/cloudnative-pg/cloudnative-pg/releases/download/v$(CNPG_VERSION)/cnpg-$(CNPG_VERSION).yaml
	curl -fsSL -o .cache/k8s/sealed.yaml $(SEALED_URL)/controller.yaml
	curl -fsSL -o .cache/k8s/kubeseal.tar.gz $(SEALED_URL)/kubeseal-$(SEALED_VERSION)-linux-arm64.tar.gz
	echo "$(CNPG_SHA256)  .cache/k8s/cnpg.yaml" | sha256sum -c -
	echo "$(SEALED_SHA256)  .cache/k8s/sealed.yaml" | sha256sum -c -
	echo "$(KUBESEAL_SHA256)  .cache/k8s/kubeseal.tar.gz" | sha256sum -c -
	tar -xzf .cache/k8s/kubeseal.tar.gz -C .cache/k8s kubeseal
	kubectl apply --server-side -f .cache/k8s/cnpg.yaml
	kubectl apply --server-side -f .cache/k8s/sealed.yaml
	kubectl wait -n cnpg-system --for=condition=Available deployment/cnpg-controller-manager --timeout=20m
	kubectl wait -n kube-system --for=condition=Available deployment/sealed-secrets-controller --timeout=20m

k8s-images: images
	@for t in $(IMAGES); do docker save job-radar-$$t:dev | sudo k3s ctr images import - >/dev/null || exit 1; echo "loaded job-radar-$$t:dev"; done

# Encrypts these .env values with this cluster's public key. Only the encrypted file is written.
SEALED_KEYS := UNSUBSCRIBE_SECRET UNSUBSCRIBE_SECRET_PREVIOUS SMTP_USERNAME SMTP_PASSWORD PAYSTACK_SECRET_KEY PAYSTACK_PLAN_MONTHLY PAYSTACK_PLAN_YEARLY JOOBLE_KEYS ADZUNA_APP_ID ADZUNA_APP_KEY
SEALED_FILE := deploy/k8s/overlays/local/app-secrets.yaml

k8s-seal:
	@test -n "$$UNSUBSCRIBE_SECRET" || (echo "UNSUBSCRIBE_SECRET is not set in .env"; exit 1)
	@for k in $(SEALED_KEYS); do printf '%s=%s\n' "$$k" "$$(printenv $$k)"; done \
		| kubectl create secret generic app-secrets -n job-radar --from-env-file=/dev/stdin --dry-run=client -o yaml \
		| .cache/k8s/kubeseal --controller-namespace kube-system --format yaml > $(SEALED_FILE).tmp \
		&& test -s $(SEALED_FILE).tmp && mv $(SEALED_FILE).tmp $(SEALED_FILE) || { rm -f $(SEALED_FILE).tmp; exit 1; }
	@echo "wrote $(SEALED_FILE) (encrypted, safe to commit)"

# ArgoCD deploys main by itself. This tries uncommitted code instead: it pauses ArgoCD and
# runs the images from make k8s-images. make k8s-gitops goes back to main.
k8s-local:
	@if kubectl get application job-radar -n argocd >/dev/null 2>&1; then \
		kubectl patch application job-radar -n argocd --type=merge -p '{"spec":{"syncPolicy":{"automated":null}}}' >/dev/null \
		&& echo "ArgoCD paused: make k8s-gitops returns to main"; fi
	kubectl delete job migrate -n job-radar --ignore-not-found
	kubectl apply -k deploy/k8s/overlays/dev
	kubectl wait -n job-radar --for=condition=Complete job/migrate --timeout=5m
	kubectl rollout restart -n job-radar deployment/api deployment/matcher deployment/notifier
	@for d in mail api matcher notifier; do kubectl rollout status -n job-radar deployment/$$d --timeout=5m || exit 1; done

k8s-argocd:
	@mkdir -p .cache/k8s
	curl -fsSL -o .cache/k8s/argocd.yaml https://raw.githubusercontent.com/argoproj/argo-cd/v$(ARGOCD_VERSION)/manifests/install.yaml
	echo "$(ARGOCD_SHA256)  .cache/k8s/argocd.yaml" | sha256sum -c -
	kubectl kustomize --load-restrictor=LoadRestrictionsNone deploy/argocd | kubectl apply --server-side --force-conflicts -f -
	kubectl wait --for=condition=Established crd/applications.argoproj.io crd/appprojects.argoproj.io --timeout=2m
	kubectl apply --server-side --force-conflicts -f deploy/argocd/project.yaml
	kubectl wait -n argocd --for=condition=Available deployment --all --timeout=20m
	kubectl rollout status -n argocd statefulset/argocd-application-controller --timeout=10m

# Hands job-radar to ArgoCD: from now on the cluster follows main.
k8s-gitops:
	kubectl apply --server-side --force-conflicts -f deploy/argocd/application.yaml

k8s-argocd-open:
	@echo "ArgoCD: http://localhost:8088   user: admin   (Ctrl+C to stop)"
	kubectl port-forward -n argocd svc/argocd-server 8088:80

# CI opens the release PR by itself. This is for a rollback (COMMIT=<hash>), or if that fails.
k8s-release:
	git fetch -q origin main
	deploy/release.sh $(COMMIT)

k8s-seed:
	cat db/seed/companies.sql db/seed/discovered.sql | kubectl exec -i -n job-radar postgres-1 -c postgres -- psql -q -v ON_ERROR_STOP=1 -d jobradar -c 'set role jobradar' -f -

# The collector's key for Grafana Cloud (GRAFANA_CLOUD_TOKEN in .env), encrypted like k8s-seal.
k8s-seal-monitoring:
	@test -n "$$GRAFANA_CLOUD_TOKEN" || (echo "GRAFANA_CLOUD_TOKEN is not set in .env"; exit 1)
	@printf 'TOKEN=%s\n' "$$GRAFANA_CLOUD_TOKEN" \
		| kubectl create secret generic grafana-cloud -n monitoring --from-env-file=/dev/stdin --dry-run=client -o yaml \
		| .cache/k8s/kubeseal --controller-namespace kube-system --format yaml > deploy/monitoring/token.yaml.tmp \
		&& test -s deploy/monitoring/token.yaml.tmp && mv deploy/monitoring/token.yaml.tmp deploy/monitoring/token.yaml \
		|| { rm -f deploy/monitoring/token.yaml.tmp; exit 1; }
	@echo "wrote deploy/monitoring/token.yaml (encrypted, safe to commit)"

k8s-monitoring:
	kubectl apply -k deploy/monitoring
	kubectl rollout status -n monitoring deployment/alloy --timeout=10m

# The alerts and the dashboard, from deploy/monitoring/grafana to Grafana Cloud.
grafana:
	@go run ./deploy/monitoring/grafana

# The same, plus an alert that fires at once. "make grafana" takes it away again.
grafana-test:
	@go run ./deploy/monitoring/grafana -test

# CloudNativePG's backup plugin. Its two certificates are made once, on this machine, and kept
# only in the cluster. To renew them, delete both secrets and run this again.
k8s-barman-cloud:
	@mkdir -p .cache/k8s
	curl -fsSL -o .cache/k8s/barman-cloud.yaml https://github.com/cloudnative-pg/plugin-barman-cloud/releases/download/v$(BARMAN_VERSION)/manifest.yaml
	echo "$(BARMAN_SHA256)  .cache/k8s/barman-cloud.yaml" | sha256sum -c -
	@for c in client server; do \
		kubectl get secret barman-cloud-$$c-tls -n cnpg-system >/dev/null 2>&1 && continue; \
		name=barman-cloud; if [ $$c = client ]; then name=barman-cloud-client; fi; \
		dir=$$(mktemp -d); \
		openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -noenc -days 3650 -subj "/CN=$$name" \
			-addext "subjectAltName=DNS:$$name" -addext "extendedKeyUsage=$${c}Auth" -keyout $$dir/key -out $$dir/crt 2>/dev/null \
		&& kubectl create secret tls barman-cloud-$$c-tls -n cnpg-system --cert=$$dir/crt --key=$$dir/key; \
		code=$$?; rm -rf $$dir; [ $$code = 0 ] || exit 1; \
	done
	kubectl kustomize --load-restrictor=LoadRestrictionsNone deploy/barman-cloud | kubectl apply --server-side -f -
	kubectl rollout status -n cnpg-system deployment/barman-cloud --timeout=10m

# Tries the backup keys in .env, then encrypts them for the cluster.
k8s-seal-backups:
	@bash deploy/backup/seal-keys.sh

# Both backups now, without waiting for the night.
backup-now:
	@n=now-$$(date -u +%Y%m%d-%H%M%S); \
	printf '%s\n' 'apiVersion: postgresql.cnpg.io/v1' 'kind: Backup' "metadata: { name: $$n, namespace: job-radar }" \
		'spec: { cluster: { name: postgres }, method: plugin, pluginConfiguration: { name: barman-cloud.cloudnative-pg.io } }' \
		| kubectl create -f - \
	&& kubectl create job -n job-radar --from=cronjob/dump dump-$$n \
	&& kubectl wait -n job-radar backup.postgresql.cnpg.io/$$n --for=jsonpath='{.status.phase}'=completed --timeout=10m \
	&& for i in $$(seq 120); do \
		case $$(kubectl get job -n job-radar dump-$$n -o jsonpath='{.status.conditions[?(@.status=="True")].type}') in \
			*Complete*) echo "job.batch/dump-$$n complete"; exit 0 ;; \
			*Failed*) echo "The export to Backblaze failed:"; kubectl logs -n job-radar -l job-name=dump-$$n --all-containers --tail=5; exit 1 ;; \
		esac; sleep 5; \
	done; echo "The export to Backblaze is still running after 10 minutes"; exit 1

# Practise the worst day: restore a backup and compare it with the live database.
restore-test-r2:
	@bash deploy/backup/restore-r2.sh

restore-test-b2:
	@bash deploy/backup/restore-b2.sh

# Server security (deploy/ansible). SERVER=name picks inventory/name.yml; "local" is this machine.
SERVER ?= local
HARDEN  = cd deploy/ansible && ansible-playbook -i inventory/$(SERVER).yml playbooks/harden.yml

server-check: # what would change; changes nothing
	$(HARDEN) --check --diff

server-harden:
	$(HARDEN)

# On the server itself. Without this, SSH and the firewall go back to what they were after 10 minutes.
server-keep:
	@sudo systemctl stop server-undo.timer && echo "Kept: the SSH and firewall rules stay"

server-undo:
	sudo /usr/local/sbin/server-undo

k8s-open:
	@echo "Site: http://localhost:8080   Emails: http://localhost:8025   (Ctrl+C to stop)"
	@trap 'trap "" TERM; kill 0' INT TERM; \
	kubectl port-forward -n job-radar svc/api 8080:80 >/dev/null & \
	kubectl port-forward -n job-radar svc/mail 8025:8025 >/dev/null & wait

# Every setting in the manifests exists in this Kubernetes version. Needs no cluster.
k8s-check:
	@mkdir -p .cache/k8s
	kubectl kustomize deploy/k8s/overlays/local > .cache/k8s/rendered.yaml
	kubectl kustomize deploy/k8s/overlays/dev > .cache/k8s/rendered-dev.yaml
	kubectl kustomize deploy/monitoring > .cache/k8s/rendered-monitoring.yaml
	@mkdir -p .cache/k8s/schemas; for i in 1 2 3; do \
		go run github.com/yannh/kubeconform/cmd/kubeconform@$(KUBECONFORM_VERSION) -strict -summary -kubernetes-version $(K8S_VERSION) \
			-cache .cache/k8s/schemas \
			-schema-location '$(K8S_SCHEMAS)/{{.NormalizedKubernetesVersion}}-standalone{{.StrictSuffix}}/{{.ResourceKind}}{{.KindSuffix}}.json' \
			-schema-location '$(CRD_SCHEMAS)/{{.Group}}/{{.ResourceKind}}_{{.ResourceAPIVersion}}.json' \
			.cache/k8s/rendered.yaml .cache/k8s/rendered-dev.yaml .cache/k8s/rendered-monitoring.yaml \
			deploy/argocd/project.yaml deploy/argocd/application.yaml deploy/backup/restore-r2.yaml > .cache/k8s/check.txt 2>&1; code=$$?; \
		grep -q "failed downloading" .cache/k8s/check.txt || break; \
		echo "A schema could not be downloaded; trying again."; sleep 15; \
	done; cat .cache/k8s/check.txt; exit $$code

# What each program can reach, tested on the running cluster.
k8s-netcheck:
	bash deploy/k8s/netcheck.sh

reclassify:
	go run ./cmd/scanner -reclassify

match:
	go run ./cmd/matcher -once

tools:
	go install golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION)
	go install honnef.co/go/tools/cmd/staticcheck@$(STATICCHECK_VERSION)
	go install github.com/securego/gosec/v2/cmd/gosec@$(GOSEC_VERSION)

sec: vuln lint secrets

vuln:
	govulncheck ./...

lint:
	go vet ./...
	staticcheck ./...
	gosec -quiet ./...

secrets:
	docker run --rm -v "$(CURDIR):/repo" ghcr.io/gitleaks/gitleaks@sha256:c00b6bd0aeb3071cbcb79009cb16a60dd9e0a7c60e2be9ab65d25e6bc8abbb7f detect --source /repo --no-banner
# A month of payments as CSV for tax filing (default: this month), into .cache/.
MONTH ?= $(shell date +%Y-%m)
payments-csv:
	@echo "$(MONTH)" | grep -Eq '^[0-9]{4}-(0[1-9]|1[0-2])$$' || { echo "MONTH must look like 2026-12"; exit 1; }
	@mkdir -p .cache
	docker exec -i jobradar-db psql -q -v ON_ERROR_STOP=1 -U jobradar -d jobradar -v month="$(MONTH)" \
		< db/reports/payments.sql > .cache/payments-$(MONTH).csv
	@echo "Wrote .cache/payments-$(MONTH).csv"

# The site's TypeScript and CSS -> internal/web/assets (embedded into the API binary).
# npm ci installs exactly package-lock.json; --ignore-scripts runs no dependency scripts.
web:
	cd web && npm ci --ignore-scripts --no-fund --silent && npm run --silent check && npm run --silent build

web-check:
	cd web && npm run check && npm audit --audit-level=high
