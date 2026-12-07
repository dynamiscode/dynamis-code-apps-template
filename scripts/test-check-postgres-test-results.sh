#!/bin/sh
set -eu

script=$(CDPATH= cd -- "$(dirname "$0")" && pwd)/check-postgres-test-results.sh
results=$(mktemp)
trap 'rm -f "$results" "$results.tmp" "$results.packages"' EXIT
package=example.com/dynamis-code/apps-template/internal/platform/database
for test in \
	TestEngagementActionCompletionUpgrade/postgres \
	TestPostgresEngagementNameUpgrade \
	TestPostgresWorkspaceCurrenciesUpgrade \
	TestPostgresRemoveItemsUpgrade \
	TestPostgresIdentifiedMigrationsApplyInOrderAndResume \
	TestPostgresIdentifiedMigrationDivergenceLeavesDatabaseUnchanged \
	TestPostgresIdentifiedMigrationDivergenceLeavesDatabaseUnchanged/template \
	TestPostgresIdentifiedMigrationDivergenceLeavesDatabaseUnchanged/company \
	TestPostgresIdentifiedMigrationFailureRollsBack \
	TestPostgresIdentifiedMigrationDraftHistory \
	TestPostgresIdentifiedMigrationDraftHistory/populated=false \
	TestPostgresIdentifiedMigrationDraftHistory/populated=true \
	TestPostgresIdentifiedMigrationReviewedCompanyFirst \
	TestPostgresIdentifiedMigrationCompatibleInstallOrders \
	TestPostgresIdentifiedMigrationCompatibleInstallOrders/fresh \
	TestPostgresIdentifiedMigrationCompatibleInstallOrders/template-first \
	TestPostgresIdentifiedMigrationCompatibleInstallOrders/company-first \
	TestPostgresIdentifiedMigrationReviewedFailureRollsBack \
	TestPostgresIdentifiedMigrationAdvisoryLock; do
	printf '{"Package":"%s","Test":"%s","Action":"pass"}\n' "$package" "$test" >> "$results"
done
sh "$script" "$results" >/dev/null
for action in skip fail; do
	cp "$results" "$results.tmp"
	printf '{"Package":"%s","Test":"TestPostgresIdentifiedMigrationCompatibleInstallOrders/fresh","Action":"%s"}\n' "$package" "$action" >> "$results.tmp"
	if sh "$script" "$results.tmp" >/dev/null 2>&1; then
		echo "expected $action to fail" >&2
		exit 1
	fi
done
head -n 3 "$results" > "$results.tmp"
if sh "$script" "$results.tmp" >/dev/null 2>&1; then
	echo 'expected missing test to fail' >&2
	exit 1
fi
printf '%s\n' "$package" > "$results.packages"
printf '{"Package":"%s","Action":"pass"}\n' "$package" >> "$results"
sh "$script" "$results" "$results.packages" >/dev/null
for action in pass skip fail; do
	cp "$results" "$results.tmp"
	printf '{"Package":"%s","Action":"%s"}\n' "$package" "$action" >> "$results.tmp"
	if sh "$script" "$results.tmp" "$results.packages" >/dev/null 2>&1; then
		echo "expected duplicate package $action to fail" >&2
		exit 1
	fi
done
printf '%s\n' "$package" "$package" > "$results.packages"
if sh "$script" "$results" "$results.packages" >/dev/null 2>&1; then
	echo 'expected duplicate expected package to fail' >&2
	exit 1
fi
printf '%s\n' "$package" example.com/missing > "$results.packages"
if sh "$script" "$results" "$results.packages" >/dev/null 2>&1; then
	echo 'expected missing package to fail' >&2
	exit 1
fi
printf '%s\n' "$package" > "$results.packages"
printf '{"Package":"%s","Action":"pass"}\n' "$package" > "$results.tmp"
if sh "$script" "$results.tmp" "$results.packages" >/dev/null 2>&1; then
	echo 'expected missing migration tests to fail' >&2
	exit 1
fi
printf '%s\n' example.com/other > "$results.packages"
printf '{"Package":"example.com/other","Action":"skip"}\n' > "$results.tmp"
sh "$script" "$results.tmp" "$results.packages" >/dev/null
printf '{"Package":"example.com/unexpected","Action":"pass"}\n' >> "$results.tmp"
if sh "$script" "$results.tmp" "$results.packages" >/dev/null 2>&1; then
	echo 'expected unexpected package to fail' >&2
	exit 1
fi
echo 'PostgreSQL result gate checks passed'
