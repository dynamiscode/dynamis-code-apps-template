#!/bin/sh
set -eu

root=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
work=$(mktemp -d "${TMPDIR:-/tmp}/dynamis-topology.XXXXXX")
project="dcs326-$$"
port=$((20000 + $$ % 20000))
app="$work/ledger"
compose() { docker compose --project-name "$project" --file "$app/compose.yaml" "$@"; }
cleanup() {
  compose down --volumes --remove-orphans >/dev/null 2>&1 || true
  rm -rf "$work"
}
trap cleanup EXIT HUP INT TERM

cd "$root"
go run ./cmd/scaffold \
  -output "$app" -name Ledger -module example.com/acme/ledger \
  -repository https://github.com/acme/ledger \
  -security-url https://github.com/acme/ledger/security/advisories/new \
  -maintainer @acme/platform \
  -source https://github.com/dynamiscode/dynamis-code-apps-template \
  -version 0.1.0 -commit 0123456789abcdef0123456789abcdef01234567 \
  -capabilities Core,Identity,Agent

export GO_UI_SERVICE_TOKEN="$(openssl rand -hex 32)"
export PUBLIC_LIMIT_HMAC_SECRET="$(openssl rand -hex 32)"
export PUBLIC_ORIGIN="http://127.0.0.1:$port"
export PUBLIC_HTTP_BIND="127.0.0.1:$port"
export HTTP_SECURE=true
compose config --quiet
compose up --build -d

for attempt in $(seq 1 90); do
  if curl --fail --silent --max-time 2 "http://127.0.0.1:$port/" >"$work/home"; then
    break
  fi
  if [ "$attempt" -eq 90 ]; then
    compose logs >&2
    echo 'edge did not become ready' >&2
    exit 1
  fi
  sleep 1
done
grep -q 'Cue Ledger' "$work/home"
if grep -Fq "$GO_UI_SERVICE_TOKEN" "$work/home" || grep -Fq 'http://go:8081' "$work/home"; then
  echo 'private frontend configuration reached the browser response' >&2
  exit 1
fi

status=$(curl --silent --show-error --output "$work/private" --write-out '%{http_code}' \
  --max-time 5 "http://127.0.0.1:$port/_internal/ui/v1/health")
test "$status" = 404
status=$(curl --silent --show-error --output "$work/api" --write-out '%{http_code}' \
  --max-time 5 -X GET "http://127.0.0.1:$port/api/v1/auth/login")
test "$status" = 405
status=$(curl --silent --show-error --output "$work/mcp" --write-out '%{http_code}' \
  --max-time 5 -X POST "http://127.0.0.1:$port/mcp")
test "$status" = 401
for service in go frontend; do
  id=$(compose ps -q "$service")
  test -n "$id"
  published=$(docker inspect --format '{{range $port, $bindings := .HostConfig.PortBindings}}{{range $bindings}}{{if .HostPort}}{{.HostPort}}{{end}}{{end}}{{end}}' "$id")
  test -z "$published" || { echo "$service port was published to the host" >&2; exit 1; }
done

compose stop --timeout 20 edge frontend
compose exec -T go wget -q -T 2 -O /dev/null http://127.0.0.1:8081/health/ready
compose stop --timeout 20 go
for service in edge frontend go; do
  id=$(compose ps --all -q "$service")
  test -n "$id"
  exit_code=$(docker inspect --format '{{.State.ExitCode}}' "$id")
  test "$exit_code" = 0 || { echo "$service exited with status $exit_code" >&2; exit 1; }
done
printf '%s\n' 'Topology smoke passed: one-origin routing, private API rejection, server-only configuration, readiness, and ordered graceful shutdown.'
