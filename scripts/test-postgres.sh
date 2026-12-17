#!/bin/sh
set -eu

if [ -n "${POSTGRES_PACKAGES:-}" ]; then
	set -f
	# Package arguments are whitespace-separated, never evaluated as shell code.
	set -- $POSTGRES_PACKAGES
	[ "$#" -gt 0 ] || { echo 'POSTGRES_PACKAGES must contain package paths' >&2; exit 2; }
	for package do
		case "$package" in
			./...|./[A-Za-z0-9_]* ) ;;
			*) echo "Invalid package path: $package" >&2; exit 2 ;;
		esac
		case "$package" in
			*[!A-Za-z0-9_./-]*|*//*|*/../*|*/..|*/./*|*/.|*/.../*)
				echo "Invalid package path: $package" >&2; exit 2 ;;
		esac
		case "$package" in
			./...) directory=. ;;
			*/...) directory=${package%/...} ;;
			*) directory=$package ;;
		esac
		[ -d "$directory" ] || { echo "Package directory not found: $directory" >&2; exit 2; }
	done
fi
if [ -n "${POSTGRES_TEST_RUN:-}" ] && [ -z "${POSTGRES_PACKAGES:-}" ]; then
	echo 'POSTGRES_TEST_RUN requires POSTGRES_PACKAGES' >&2
	exit 2
fi

docker_bounded() {
	timeout=$1
	shift
	node -e '
		const { spawnSync } = require("node:child_process");
		const timeout = Number(process.argv[1]) * 1000;
		const result = spawnSync("docker", process.argv.slice(2), { stdio: "inherit", timeout, killSignal: "SIGKILL" });
		if (result.error) {
			console.error(result.error.message);
			process.exit(result.error.code === "ETIMEDOUT" ? 124 : 1);
		}
		process.exit(result.status === null ? 1 : result.status);
	' "$timeout" "$@"
}

if ! command -v docker >/dev/null 2>&1; then
	echo 'Docker is required for PostgreSQL tests. Install Docker or use PostgreSQL CI.' >&2
	exit 1
fi
if ! docker_bounded 10 info >/dev/null 2>&1; then
	echo 'Docker is unavailable. Start the Docker daemon or use PostgreSQL CI.' >&2
	exit 1
fi

name="dynamis-code-test-pg-$$"
if ! docker_bounded 120 run -d --name "$name" --tmpfs /var/lib/postgresql -e POSTGRES_DB=dynamis_code_test -e POSTGRES_USER=postgres -e POSTGRES_HOST_AUTH_METHOD=trust -p 127.0.0.1::5432 postgres:18.7-alpine3.24@sha256:35e905948140421ac0f2eb620a4c387d3d9de12d20e6654f14917dbd2851e0df >/dev/null; then
	echo 'Could not start the PostgreSQL test container. Check Docker output or use PostgreSQL CI.' >&2
	exit 1
fi
trap 'docker_bounded 10 rm -f "$name" >/dev/null 2>&1 || true' EXIT
ready=false
attempts=0
deadline=$(($(date +%s) + 60))
while [ "$attempts" -lt 600 ]; do
	remaining=$((deadline - $(date +%s)))
	[ "$remaining" -gt 0 ] || break
	[ "$remaining" -le 10 ] || remaining=10
	if docker_bounded "$remaining" exec "$name" pg_isready -h 127.0.0.1 -U postgres -d dynamis_code_test >/dev/null 2>&1; then
		ready=true
		break
	else
		status=$?
	fi
	attempts=$((attempts + 1))
	[ "$status" -ne 124 ] && [ "$(date +%s)" -lt "$deadline" ] || break
done
if [ "$ready" != true ]; then
	echo 'PostgreSQL test container did not become ready within 60 seconds. Container logs:' >&2
	docker_bounded 10 logs "$name" >&2 || true
	exit 1
fi
port=$(docker_bounded 10 port "$name" 5432/tcp | head -n1 | sed 's/.*://')
case "$port" in
	''|*[!0-9]*) echo 'Could not determine the PostgreSQL test container port.' >&2; exit 1 ;;
esac
if [ -n "${POSTGRES_PACKAGES:-}" ]; then
	if [ -n "${POSTGRES_TEST_RUN:-}" ]; then
		POSTGRES_TEST_URL="postgres://postgres@127.0.0.1:$port/dynamis_code_test?sslmode=disable" go test -p 1 "$@" -run "$POSTGRES_TEST_RUN" -count=1
	else
		POSTGRES_TEST_URL="postgres://postgres@127.0.0.1:$port/dynamis_code_test?sslmode=disable" go test -p 1 "$@" -count=1
	fi
else
	POSTGRES_TEST_URL="postgres://postgres@127.0.0.1:$port/dynamis_code_test?sslmode=disable" go test -p 1 ./internal/identity/... ./internal/files/... -count=1
	docker_bounded 10 exec "$name" createdb -U postgres scheduling_test
	POSTGRES_TEST_URL="postgres://postgres@127.0.0.1:$port/scheduling_test?sslmode=disable" go test ./internal/scheduling/... -count=1
fi
