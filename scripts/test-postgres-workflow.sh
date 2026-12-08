#!/bin/sh
set -eu
root=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir "$work/bin"
REAL_NODE=$(command -v node)
export REAL_NODE
cat > "$work/bin/docker" <<'EOF'
#!/bin/sh
printf '%s\n' "$*" >> "$DOCKER_CALLS"
case "$1" in
	info)
		[ "${SCENARIO:-}" != hung ] || exec "$REAL_NODE" -e 'setInterval(() => {}, 1000)'
		[ "${SCENARIO:-}" != unavailable ]
		;;
	run) [ "${SCENARIO:-}" != startup ] ;;
	exec) [ "${SCENARIO:-}" != timeout ] || exit 124 ;;
	port) echo '127.0.0.1:54321' ;;
	logs) echo 'postgres startup log' ;;
esac
EOF
cat > "$work/bin/go" <<'EOF'
#!/bin/sh
printf '%s |' "$POSTGRES_TEST_URL" > "$GO_CALLS"
printf ' <%s>' "$@" >> "$GO_CALLS"
printf '\n' >> "$GO_CALLS"
EOF
chmod +x "$work/bin/docker" "$work/bin/go"
export PATH="$work/bin:$PATH" DOCKER_CALLS="$work/docker" GO_CALLS="$work/go"
cd "$root"

POSTGRES_PACKAGES=./internal/platform/database POSTGRES_TEST_RUN='Test(PostgresIdentifiedMigration|Migration)' sh scripts/test-postgres.sh
printf '%s\n' 'postgres://postgres@127.0.0.1:54321/dynamis_code_test?sslmode=disable | <test> <-p> <1> <./internal/platform/database> <-run> <Test(PostgresIdentifiedMigration|Migration)> <-count=1>' > "$work/expected"
cmp "$work/expected" "$GO_CALLS"
grep -q '^rm -f dynamis-code-test-pg-' "$DOCKER_CALLS"

for scenario in unavailable hung startup timeout; do
	: > "$DOCKER_CALLS"
	rm -f "$GO_CALLS"
	if SCENARIO="$scenario" POSTGRES_PACKAGES=./internal/platform/database sh scripts/test-postgres.sh > "$work/output" 2>&1; then
		echo "accepted $scenario" >&2; exit 1
	fi
	[ ! -e "$GO_CALLS" ] || { echo "ran tests after $scenario" >&2; exit 1; }
	case "$scenario" in
		unavailable|hung) grep -q 'Docker is unavailable' "$work/output" ;;
		startup) grep -q 'Could not start the PostgreSQL test container' "$work/output" ;;
		timeout)
			grep -q 'did not become ready within 60 seconds' "$work/output"
			grep -q 'postgres startup log' "$work/output"
			[ "$(grep -c '^exec .* pg_isready ' "$DOCKER_CALLS")" -eq 1 ]
			grep -q '^rm -f dynamis-code-test-pg-' "$DOCKER_CALLS"
			;;
	esac
	if [ "$scenario" != timeout ] && grep -q '^rm ' "$DOCKER_CALLS"; then
		echo "removed an unowned container after $scenario" >&2; exit 1
	fi
done

echo 'Postgres workflow checks passed'
