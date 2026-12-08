#!/bin/sh
set -eu

mode=${1:-affected}
case "$mode" in
	quick|affected)
		if [ "$#" -gt 2 ]; then
			echo "Usage: sh scripts/profile-preflight.sh [quick|affected [base-ref]|full|profile name]" >&2
			exit 2
		fi
		base=${2:-origin/main}
		root=$(git rev-parse --show-toplevel)
		cd "$root"
		git rev-parse --verify --quiet "$base^{commit}" >/dev/null || {
			echo "Profile preflight: base commit not found: $base" >&2
			exit 2
		}
		# Shared application code can affect any generated profile; do not guess which.
		set -- cmd/ internal/ api/ scripts/ go.mod go.sum Makefile package.json package-lock.json .env.example
		tracked=$(git diff --no-renames --name-only "$base" -- "$@")
		untracked=$(git ls-files --others --exclude-standard -- "$@")
		if [ -z "$tracked$untracked" ]; then
			echo "Profile preflight: no generated application code changes; skipped."
			exit 0
		fi
		if [ "$mode" = quick ]; then
			echo "Profile preflight: checking profile constraints (base: $base)."
			go test -count=1 ./cmd/template-init -run '^(TestCatalogProfileRequiresIdentity|TestParseProfilesClientsRequiresIdentityAndAgent|TestParseProfilesTransactionsRequiresIdentityAndClients)$' </dev/null
			go run ./scripts/check-numeric-history </dev/null
			exec go test -count=1 ./internal/platform/backup -run '^TestMigrationCrossPackageSmoke$' </dev/null
		fi
		echo "Profile preflight: shared code changed; testing all profiles (base: $base)."
		;;
	full)
		[ "$#" -eq 1 ] || { echo "Profile preflight: full takes no arguments" >&2; exit 2; }
		echo "Profile preflight: testing all profiles."
		;;
	profile)
		[ "$#" -eq 2 ] || { echo "Profile preflight: specify a profile" >&2; exit 2; }
		case "$2" in
			catalog) pattern='Catalog|SchedulingRESTProfileRewrites' ;;
			files) pattern='Files|FileProfile|NoFiles' ;;
			clients) pattern='Clients|ClientCascade' ;;
			agent) pattern='Agent' ;;
			transactions) pattern='Transactions|CurrencyOAuthScopeProfileMatrix|ClientCascadeOAuthScopeProfile' ;;
			*) echo "Profile preflight: unknown profile: $2" >&2; exit 2 ;;
		esac
		echo "Profile preflight: testing selected profile: $2."
		exec go test -count=1 -timeout 30m ./cmd/template-init -run "$pattern" </dev/null
		;;
	*) echo "Profile preflight: unknown mode: $mode" >&2; exit 2 ;;
esac
exec go test -count=1 -timeout 30m ./cmd/template-init </dev/null
