GOVULNCHECK_VERSION ?= v1.7.0
ACTIONLINT_VERSION ?= v1.7.12
GITLEAKS_VERSION ?= v8.30.1

.PHONY: setup setup-hooks fmt-check lint test test-go fast-check full-check ci-local vet race deps-check secret-check vuln-check workflow-check ci-policy-check fuzz-smoke generate-check build frontend-deps frontend-deps-check frontend-build frontend-check settings-manifest-check frontend-test frontend-dev image docker-smoke accessibility-smoke browser-smoke browser-regression browser-regression-file browser-regression-assistant webmcp-smoke starter-webmcp-smoke scaffold-smoke scaffold-generate-smoke scaffold-preflight scaffold-preflight-quick scaffold-frontend-check verify test-unit fast-tests test-postgres test-postgres-routing logger-injection commit-msg-hook submitbutton-check migration-history-check repo-reference-check test-wiring-check

setup: setup-hooks
	test -f .env || cp .env.example .env
	go mod download
	$(MAKE) frontend-deps

setup-hooks:
	if git rev-parse --is-inside-work-tree >/dev/null 2>&1; then git config core.hooksPath .githooks && test "$$(git config --get core.hooksPath)" = .githooks && git config --local rerere.enabled true && test "$$(git config --get rerere.enabled)" = true; fi

fmt-check:
	test -z "$$(gofmt -l $$(find . -name '*.go' -not -path './vendor/*'))"

doc-links:
	node --test scripts/check-doc-link-anchors.test.mjs
	node --test scripts/check-review-images.test.mjs
	node --test scripts/check-pr-ux-review.test.mjs scripts/ux-review-workflow.test.mjs
	node scripts/check-review-images.mjs
	./scripts/check-doc-links.sh
	node --test scripts/check-formal-verification.test.mjs
	node scripts/check-formal-verification.mjs

test-unit: fast-tests
	cd frontend && node --test cost-lot-form.test.mjs stock-access.test.mjs
	node --test scripts/webmcp-smoke.test.mjs
	node --test scripts/table-browser-fixture.test.mjs
	node --test scripts/browser-lock.test.mjs
	sh scripts/test-postgres-routing.sh
	sh scripts/test-postgres-workflow.sh

.PHONY: generated-parity fast-tests-after-parity
generated-parity: frontend-deps-check
	node scripts/check-generated-parity.mjs

fast-tests: generated-parity fast-tests-after-parity

fast-tests-after-parity: frontend-test
	node --test scripts/generate-settings-manifest.test.mjs
	node --test scripts/check-generated-parity.test.mjs
	node --test scripts/pre-push-gate.test.mjs
	node --test scripts/change-check.test.mjs
	node --test scripts/pr-security-inventory.test.mjs
	node --test scripts/ui-sdk-verify.test.mjs scripts/visual-regression.test.mjs
	node --test scripts/watch-ci.test.mjs scripts/ci-runner-wait.test.mjs scripts/pre-pr-check.test.mjs scripts/pre-push.test.mjs
	sh scripts/test-compare-baselines.sh
	bash scripts/test-ci-paths.sh

test-postgres:
	sh scripts/test-postgres.sh

test-postgres-routing:
	sh scripts/test-postgres-routing.sh

lint: ci-policy-check fmt-check vet doc-links logger-injection commit-msg-hook migration-history-guard scaffold-preflight-quick frontend-check settings-manifest-check scaffold-frontend-check submitbutton-check repo-reference-check test-wiring-check

settings-manifest-check:
	cd frontend && npm run --silent settings:check

submitbutton-check:
	./scripts/check-submitbutton-appform.sh

repo-reference-check:
	node --test scripts/check-repo-references.test.mjs
	node scripts/check-repo-references.mjs

test-wiring-check:
	node --test scripts/check-test-wiring.test.mjs
	node scripts/check-test-wiring.mjs

migration-history-guard:
	go test ./scripts/check-numeric-history
	go run ./scripts/check-numeric-history

MIGRATION_BASE_REF ?= origin/main

migration-history-check:
	@if git rev-parse --verify -q "$(MIGRATION_BASE_REF)" >/dev/null 2>&1; then \
		sh scripts/check-migration-history.sh "$(MIGRATION_BASE_REF)" HEAD; \
	else \
		echo "Skipping migration history check: $(MIGRATION_BASE_REF) not found (run git fetch origin)."; \
	fi

logger-injection:
	./scripts/check-logger-injection.sh
	./scripts/test-check-logger-injection.sh

commit-msg-hook:
	./scripts/test-commit-msg-hook.sh
	sh scripts/test-verify-commit.sh

test: test-unit test-go

test-go:
	go test -timeout 30m ./...

vet:
	go vet ./...

race:
	go test -race -timeout 30m ./...

deps-check:
	go mod verify

secret-check:
	go run github.com/zricethezav/gitleaks/v8@$(GITLEAKS_VERSION) dir --redact --no-banner --exit-code 1 .

vuln-check:
	go run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...

workflow-check:
	go run github.com/rhysd/actionlint/cmd/actionlint@$(ACTIONLINT_VERSION)
	./scripts/test-check-action-pins.sh
	./scripts/test-release-workflow-nonpublishing.sh
	PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s .release
	./scripts/check-action-pins.sh

ci-policy-check:
	node scripts/check-ci-policy.mjs
	node --test scripts/check-ci-policy.test.mjs

fuzz-smoke:
	go test ./internal/portability -run '^$$' -fuzz FuzzParseImport -fuzztime 2s
	go test ./internal/webhooks -run '^$$' -fuzz FuzzValidateURL -fuzztime 2s
	go test ./internal/identity -run '^$$' -fuzz FuzzValidatePublicHTTPSURL -fuzztime 2s

generate-check:
	before="$$(git diff -- api/contract.gen.go)"; \
	go generate ./api; \
	after="$$(git diff -- api/contract.gen.go)"; \
	test "$$before" = "$$after"
	go test ./internal/usecases/contractgen ./internal/appmodules/root -run '^(TestGeneratedContractsMatchSnapshots|TestComposedContractsMatchSnapshots)$$'


frontend-deps:
	cd frontend && npm ci

frontend-deps-check:
	@test -d frontend/node_modules || { echo "frontend/node_modules is missing; run 'make frontend-deps' first." >&2; exit 1; }

frontend-build: frontend-deps-check
	cd frontend && npm run build

frontend-check: frontend-build
	cd frontend && npx tsc --noEmit

frontend-test: frontend-deps-check
	cd frontend && npm test

frontend-dev: frontend-deps-check
	cd frontend && npm run dev
build:
	go build ./cmd/...

image:
	docker build --build-arg VERSION="$${VERSION:-dev}" --build-arg VCS_REF="$${VCS_REF:-unknown}" --build-arg CREATED="$${CREATED:-unknown}" --build-arg SOURCE="$${SOURCE:-local}" -t "dynamis-code-apps-template:$${VERSION:-dev}" .

docker-smoke:
	./scripts/docker-smoke.sh

webmcp-smoke:
	./scripts/webmcp-smoke.sh

starter-webmcp-smoke:
	./scripts/starter-webmcp-smoke.sh

accessibility-smoke:
	cd frontend && node --test accessibility-origin-guard.test.mjs accessibility-smoke.test.mjs browser-smoke.test.mjs
	./scripts/accessibility-smoke.sh

browser-smoke: accessibility-smoke webmcp-smoke starter-webmcp-smoke browser-regression

browser-regression:
	cd frontend && node --test --test-concurrency=1 ssr-regression.test.mjs ssr-regression-clients.test.mjs ssr-regression-finance.test.mjs ssr-regression-platform.test.mjs ssr-reconciliation-safety.test.mjs ssr-stripe-exceptions.test.mjs
	cd frontend && bun test ./assistant-notes.integration.test.mjs

browser-regression-file:
	@test -n "$(FILE)" || { echo "FILE is required (browser regression test file)" >&2; exit 2; }
	cd frontend && node --test --test-concurrency=1 "$(FILE)"

browser-regression-assistant:
	cd frontend && bun test ./assistant-notes.integration.test.mjs

scaffold-preflight: scaffold-preflight-quick

scaffold-preflight-quick:
	go test ./internal/scaffold ./cmd/scaffold

scaffold-frontend-check: frontend-check
	node scripts/check-scaffold-frontend-syntax.mjs

scaffold-smoke:
	sh scripts/scaffold-smoke.sh

# Lightweight generated-app proof for ci-local: generate the minimal app, compile
# and vet it, and prove its frontend lockfile is in sync with `npm ci`. The full
# scaffold-smoke (all capability sets, live servers, frontend builds) stays in
# `verify`/`pre-pr` because it starts services and builds every app.
scaffold-generate-smoke:
	@work=$$(mktemp -d); trap 'rm -rf "$$work"' EXIT; \
	go run ./cmd/scaffold -output "$$work/minimal" -name Ledger -module example.com/acme/ledger -repository https://github.com/acme/ledger -security-url https://github.com/acme/ledger/security/advisories/new -maintainer @acme/platform -source https://github.com/dynamiscode/dynamis-code-apps-template -version 0.1.0 -commit 0123456789abcdef0123456789abcdef01234567 -capabilities Core,Identity && \
	cd "$$work/minimal" && go build ./... && go vet ./... && cd frontend && npm ci

# ci-local mirrors the CI jobs that run without Docker, Postgres, or browser smoke.
# race (go test -race -timeout 30m ./...) replaces plain go test to avoid running the suite twice.
# lint already includes doc-links, migration-history-guard, scaffold-preflight-quick,
# and frontend-check; migration-history-check adds the CI base-ref history guard and
# scaffold-generate-smoke adds the generated-app build/lockfile proof.
# Excluded (CI-only): workflow-check, vuln-check, docker-smoke, accessibility-smoke,
# webmcp-smoke, scaffold-smoke (full multi-app live smoke; see scaffold-generate-smoke),
# browser-regression, and the Postgres job. browser-regression stays CI-only because it
# needs the separate Playwright Chromium install (see docs/development/development.md) and drives
# real browser servers with a 15m timeout; run `make browser-regression` explicitly
# after installing the driver. See docs/development/development.md.
ci-local: frontend-deps lint test-unit race deps-check generate-check build secret-check migration-history-check scaffold-generate-smoke

# fast-check is the default local verification: static/type checks, non-service
# tests, and builds without npm ci, race, Docker/PostgreSQL, browser, Storybook,
# scaffold smoke, or downloaded tools. full-check is a superset of fast-check
# plus the heavy pre-pr set.
fast-check: generated-parity ci-policy-check lint fast-tests test-go build deps-check

full-check: frontend-deps lint test-unit race test-go deps-check workflow-check generate-check build frontend-build secret-check scaffold-smoke
	@if [ -n "$${PR_BODY_FILE:-}" ]; then node scripts/check-current-pr-ux-review.mjs --local --body-file "$$PR_BODY_FILE"; fi

.PHONY: change-check pre-pr
change-check:
	node scripts/change-check.mjs $(ARGS)

pre-pr:
	sh scripts/pre-pr-check.sh

verify: frontend-deps lint test-unit race test-go deps-check workflow-check generate-check build scaffold-smoke
