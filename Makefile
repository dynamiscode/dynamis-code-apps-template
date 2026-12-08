GOVULNCHECK_VERSION ?= v1.7.0
ACTIONLINT_VERSION ?= v1.7.12
GITLEAKS_VERSION ?= v8.30.1
ACTIONCHECK_TEST ?= go test ./scripts/actioncheck/...

.PHONY: setup setup-hooks fmt-check lint test ci-local vet race deps-check secret-check vuln-check workflow-check fuzz-smoke generate-check templ-generate templ-check test-templ-check css-build css-check build image docker-smoke accessibility-smoke browser-smoke browser-fixture-smoke browser-compile-check webmcp-smoke template-smoke profile-preflight profile-preflight-quick profile-preflight-full profile-preflight-profile test-profile-preflight verify js-check test-unit test-postgres test-postgres-routing logger-injection commit-msg-hook

setup: setup-hooks
	test -f .env || cp .env.example .env
	go mod download
	npm ci

setup-hooks:
	if git rev-parse --is-inside-work-tree >/dev/null 2>&1; then git config core.hooksPath .githooks && test "$$(git config --get core.hooksPath)" = .githooks && git config --local rerere.enabled true && test "$$(git config --get rerere.enabled)" = true; fi

fmt-check:
	test -z "$$(gofmt -l $$(find . -name '*.go' -not -path './vendor/*'))"

js-check:
	for f in internal/web/assets/*.js; do node --check "$$f"; done

doc-links:
	node --test scripts/check-doc-link-anchors.test.mjs
	node --test scripts/check-review-images.test.mjs
	node --test scripts/check-pr-ux-review.test.mjs scripts/ux-review-workflow.test.mjs
	node scripts/check-review-images.mjs
	./scripts/check-doc-links.sh
	node --test scripts/check-formal-verification.test.mjs
	node scripts/check-formal-verification.mjs

web-conformance:
	@flags="$$(go env GOFLAGS)" && experiments="$$(go env GOEXPERIMENT)" && work="$$(go env GOWORK)" && test -z "$$flags$$experiments" && { test -z "$$work" || test "$$work" = off; } || { echo "Unsupported Go output build overrides"; exit 1; }
	./scripts/check-web-conformance.sh
	node --test scripts/check-js-actions.test.mjs
	node scripts/check-js-actions.mjs
	$(ACTIONCHECK_TEST)
	go run ./scripts/actioncheck/cmd

test-unit:
	node --test internal/web/assets/*.test.mjs
	node --test scripts/pr-security-inventory.test.mjs
	node --test scripts/check-action-links.test.mjs
	node --test scripts/webmcp-smoke.test.mjs
	node --test scripts/watch-ci.test.mjs scripts/watch-pr-checks.test.mjs scripts/race-shard.test.mjs scripts/pre-pr-check.test.mjs
	sh scripts/test-postgres-routing.sh
	sh scripts/test-compare-baselines.sh
	sh scripts/test-postgres-workflow.sh

test-postgres:
	sh scripts/test-postgres.sh

test-postgres-routing:
	sh scripts/test-postgres-routing.sh

lint: fmt-check vet js-check doc-links web-conformance logger-injection commit-msg-hook test-templ-check test-profile-preflight browser-compile-check migration-history-guard

migration-history-guard:
	go test ./scripts/check-numeric-history
	go run ./scripts/check-numeric-history

logger-injection:
	./scripts/check-logger-injection.sh
	./scripts/test-check-logger-injection.sh

commit-msg-hook:
	./scripts/test-commit-msg-hook.sh
	sh scripts/test-verify-commit.sh

test: test-unit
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
	./scripts/check-action-pins.sh

fuzz-smoke:
	go test ./internal/portability -run '^$$' -fuzz FuzzParseImport -fuzztime 2s
	go test ./internal/webhooks -run '^$$' -fuzz FuzzValidateURL -fuzztime 2s
	go test ./internal/identity -run '^$$' -fuzz FuzzValidatePublicHTTPSURL -fuzztime 2s

generate-check:
	before="$$(git diff -- api/contract.gen.go)"; \
	go generate ./api; \
	after="$$(git diff -- api/contract.gen.go)"; \
	test "$$before" = "$$after"

templ-generate:
	go generate ./internal/web

templ-check:
	go tool templ generate -path internal/web -check

test-templ-check:
	sh scripts/test-templ-check.sh

css-build:
	npm run build:css

css-check:
	tmp="$$(mktemp)"; \
	trap 'rm -f "$$tmp"' EXIT; \
	npm exec -- tailwindcss -i internal/web/tailwind.css -o "$$tmp" --minify; \
	cmp "$$tmp" internal/web/assets/components.css

.PHONY: notes-check
notes-check:
	set -e; tmp="$$(mktemp -d)"; \
	trap 'rm -rf "$$tmp"' EXIT; \
	npm exec -- esbuild internal/web/assets/notes-editor-source.mjs --bundle --minify --format=iife --outfile="$$tmp/notes-editor.js"; \
	cmp "$$tmp/notes-editor.js" internal/web/assets/notes-editor.js; \
	cmp "$$tmp/notes-editor.css" internal/web/assets/notes-editor.css

build:
	go build ./cmd/...

image:
	docker build --build-arg VERSION="$${VERSION:-dev}" --build-arg VCS_REF="$${VCS_REF:-unknown}" --build-arg CREATED="$${CREATED:-unknown}" --build-arg SOURCE="$${SOURCE:-local}" -t "dynamis-code-apps-template:$${VERSION:-dev}" .

docker-smoke:
	./scripts/docker-smoke.sh

webmcp-smoke:
	./scripts/webmcp-smoke.sh

accessibility-smoke:
	./scripts/accessibility-smoke.sh

browser-smoke:
	go test -tags browser -count=1 -v -timeout 30m ./internal/browsertest/... ./cmd/browsersmoke ./cmd/preview ./cmd/screenshot

browser-compile-check:
	@set -e; for package in ./internal/browsertest ./cmd/browsersmoke ./cmd/preview ./cmd/screenshot; do \
		go test -tags browser -vet=off -c -o /dev/null "$$package"; \
	done

browser-fixture-smoke:
	go test -tags browser -count=1 -v -timeout 10m ./internal/browsertest -run '^(TestFixtureIsolationConcurrent|TestListFilterFieldSelectionStaysLocalAndReloadCloses|TestResponsiveListComponent|TestOIDCCompletesVerifiedCallback|TestSetupWizardCreatesOwnerThenDisables|TestFormUXPatterns)$$'

profile-preflight:
	sh scripts/profile-preflight.sh affected "$(or $(BASE),origin/main)"

profile-preflight-quick:
	sh scripts/profile-preflight.sh quick "$(or $(BASE),origin/main)"

profile-preflight-full:
	sh scripts/profile-preflight.sh full

profile-preflight-profile:
	sh scripts/profile-preflight.sh profile "$(PROFILE)"

test-profile-preflight:
	sh scripts/test-profile-preflight.sh

template-smoke:
	set -eu; work="$$(mktemp -d /tmp/dynamis-code-template-smoke.XXXXXX)"; \
	go run ./cmd/template-init -output "$$work/app" -name "Smoke App" -module example.com/smoke/app -repository https://github.com/smoke/app -security-url https://github.com/smoke/app/security/advisories/new -maintainer @smoke/maintainers -profiles Core,Identity,Agent -source https://example.com/dynamis-code/template -commit 0000000000000000000000000000000000000000; \
	(cd "$$work/app" && ./scripts/check-doc-links.sh && make web-conformance ACTIONCHECK_TEST=true && go test ./...); \
	go run ./cmd/template-init -output "$$work/core-app" -name "Smoke Core App" -module example.com/smoke/core-app -repository https://github.com/smoke/core-app -security-url https://github.com/smoke/core-app/security/advisories/new -maintainer @smoke/maintainers -profiles Core,Identity -source https://example.com/dynamis-code/template -commit 0000000000000000000000000000000000000000; \
	(cd "$$work/core-app" && ./scripts/check-doc-links.sh && make web-conformance)

# ci-local mirrors the CI jobs that run without Docker, Postgres, or browser smoke.
# race (go test -race -timeout 30m ./...) replaces plain go test to avoid running the suite twice.
# Excluded (CI-only): workflow-check, vuln-check, docker-smoke, accessibility-smoke,
# webmcp-smoke, template-smoke, and the Postgres job. See docs/development.md.
ci-local: lint test-unit race deps-check generate-check templ-check css-check notes-check build secret-check

.PHONY: pre-pr
pre-pr:
	sh scripts/pre-pr-check.sh

verify: lint test-unit race deps-check workflow-check generate-check templ-check css-check notes-check build template-smoke
