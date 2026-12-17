GOVULNCHECK_VERSION ?= v1.7.0
ACTIONLINT_VERSION ?= v1.7.12
GITLEAKS_VERSION ?= v8.30.1

.PHONY: setup setup-hooks fmt-check lint test ci-local vet race deps-check secret-check vuln-check workflow-check fuzz-smoke generate-check build frontend-build frontend-check frontend-dev image docker-smoke accessibility-smoke browser-smoke browser-regression browser-compile-check webmcp-smoke starter-webmcp-smoke scaffold-smoke scaffold-preflight scaffold-preflight-quick scaffold-frontend-check verify test-unit test-postgres test-postgres-routing logger-injection commit-msg-hook submitbutton-check

setup: setup-hooks
	test -f .env || cp .env.example .env
	go mod download
	cd frontend && npm ci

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

test-unit:
	node --test scripts/change-check.test.mjs
	node --test frontend/src/webmcp.test.mjs
	node --test scripts/pr-security-inventory.test.mjs
	node --test scripts/webmcp-smoke.test.mjs
	node --test scripts/table-browser-fixture.test.mjs
	node --test scripts/watch-ci.test.mjs scripts/watch-pr-checks.test.mjs scripts/diagnose-pr-checks.test.mjs scripts/pre-pr-check.test.mjs scripts/pre-push.test.mjs
	sh scripts/test-postgres-routing.sh
	sh scripts/test-compare-baselines.sh
	sh scripts/test-postgres-workflow.sh

test-postgres:
	sh scripts/test-postgres.sh

test-postgres-routing:
	sh scripts/test-postgres-routing.sh

lint: fmt-check vet doc-links logger-injection commit-msg-hook browser-compile-check migration-history-guard scaffold-preflight-quick frontend-check scaffold-frontend-check submitbutton-check

submitbutton-check:
	./scripts/check-submitbutton-appform.sh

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
	go test ./internal/usecases/contractgen ./internal/appmodules/root -run '^(TestGeneratedContractsMatchSnapshots|TestComposedContractsMatchSnapshots)$$'


frontend-build:
	cd frontend && npm ci && node --test src/server/host-guard.test.mjs && npm run build

frontend-check: frontend-build
	cd frontend && npx tsc --noEmit

frontend-dev:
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
	./scripts/accessibility-smoke.sh

browser-smoke: accessibility-smoke webmcp-smoke starter-webmcp-smoke browser-regression

browser-regression:
	go test -tags browser -count=1 -timeout 15m ./internal/ssrtest -run '^TestSSR(ClientCustomFieldSelectAtNarrowWidth|EmailProviderValidationWithoutJavaScript|InvitationDraftRecovery|InvitationProofNative|PasswordResetNative|RemainingNativeFormsNoJavaScript|SetupWizard|SignInNative|WorkspaceSettingsNative)$$'

browser-compile-check:
	@set -e; for package in ./cmd/browsersmoke ./cmd/webmcpfixture ./internal/ssrtest; do \
		go test -tags browser -vet=off -c -o /dev/null "$$package"; \
	done

scaffold-preflight:
	go test ./internal/scaffold ./cmd/scaffold

scaffold-preflight-quick:
	go test ./internal/scaffold ./cmd/scaffold

scaffold-frontend-check: frontend-check
	node scripts/check-scaffold-frontend-syntax.mjs

scaffold-smoke:
	sh scripts/scaffold-smoke.sh

# ci-local mirrors the CI jobs that run without Docker, Postgres, or browser smoke.
# race (go test -race -timeout 30m ./...) replaces plain go test to avoid running the suite twice.
# Excluded (CI-only): workflow-check, vuln-check, docker-smoke, accessibility-smoke,
# webmcp-smoke, scaffold-smoke, and the Postgres job. See docs/development.md.
ci-local: lint test-unit race deps-check generate-check build secret-check

.PHONY: change-check pre-pr
change-check:
	node scripts/change-check.mjs $(ARGS)

pre-pr:
	sh scripts/pre-pr-check.sh

verify: lint test-unit race deps-check workflow-check generate-check build scaffold-smoke
