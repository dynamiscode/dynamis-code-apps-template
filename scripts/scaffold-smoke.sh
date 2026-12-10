#!/bin/sh
set -eu

root=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
cd "$root"

work=$(mktemp -d "${TMPDIR:-/tmp}/dynamis-scaffold.XXXXXX")
go_pid=
front_pid=
cleanup() {
  [ -z "$go_pid" ] || kill "$go_pid" 2>/dev/null || true
  [ -z "$front_pid" ] || kill "$front_pid" 2>/dev/null || true
  rm -rf "$work"
}
trap cleanup EXIT HUP INT TERM

common="-name Ledger -module example.com/acme/ledger -repository https://github.com/acme/ledger -security-url https://github.com/acme/ledger/security/advisories/new -maintainer @acme/platform -source https://github.com/dynamiscode/dynamis-code-apps-template -version 0.1.0 -commit 0123456789abcdef0123456789abcdef01234567"
generate() {
  # shellcheck disable=SC2086
  go run "$root/cmd/scaffold" -output "$1" $common -capabilities "$2"
}

generate "$work/minimal" Core,Identity
generate "$work/files-only" Core,Identity,Files
generate "$work/catalog-only" Core,Identity,Catalog
generate "$work/heavy" Core,Identity,Agent,Clients,Transactions
generate "$work/full" Core,Identity,Agent,Files,Clients,Catalog,Transactions

for path in \
  internal/appmodules/agent \
  internal/appmodules/files \
  internal/appmodules/clients \
  internal/appmodules/catalog \
  internal/appmodules/transactions \
  internal/httpapi/files \
  internal/httpapi/clients \
  internal/httpapi/catalog \
  internal/httpapi/transactions \
  internal/appmodules/root \
  internal/appmodules/rootweb \
  internal/web \
  templates \
  cmd/template-init
do
  test ! -e "$work/minimal/$path"
done

for app in minimal files-only catalog-only heavy full; do
  (
    cd "$work/$app"
    go build ./cmd/...
    go test ./internal/appmodules/...
    go build -o "$work/$app-server" ./cmd/server
  )
done

start_go() {
  app=$1
  port=$2
  (
    cd "$work/$app"
    HTTP_SECURE=false \
      HTTP_ADDRESS="127.0.0.1:$port" \
      SQLITE_PATH="$work/$app.db" \
      "$work/$app-server"
  ) >"$work/$app.log" 2>&1 &
  go_pid=$!
  for attempt in $(seq 1 40); do
    if curl --fail --silent "http://127.0.0.1:$port/api/openapi.json" >"$work/$app-openapi.json"; then
      return
    fi
    kill -0 "$go_pid" 2>/dev/null || { cat "$work/$app.log" >&2; exit 1; }
    sleep 0.25
  done
  cat "$work/$app.log" >&2
  exit 1
}

start_go minimal 8080
grep -q '"paths"' "$work/minimal-openapi.json"
if grep -q '"/api/v1/workspaces/{workspaceId}/clients' "$work/minimal-openapi.json"; then
  echo "minimal app exposes Clients routes" >&2
  exit 1
fi
if grep -q '"/api/v1/workspaces/{workspaceId}/files' "$work/minimal-openapi.json" ||
  grep -q '"/api/v1/workspaces/{workspaceId}/catalog' "$work/minimal-openapi.json" ||
  grep -q '"/api/v1/workspaces/{workspaceId}/transactions' "$work/minimal-openapi.json"; then
  echo "minimal app exposes optional capability routes" >&2
  exit 1
fi
kill "$go_pid"
wait "$go_pid" 2>/dev/null || true
go_pid=

start_go heavy 8081
grep -q '"/api/v1/workspaces/{workspaceId}/clients' "$work/heavy-openapi.json"
if grep -q 'listSchedulingBookings' "$work/heavy-openapi.json" || grep -q 'setSchedulingEngagement' "$work/heavy-openapi.json"; then
  echo "Clients without Catalog exposes Catalog scheduling operations" >&2
  exit 1
fi
kill "$go_pid"
wait "$go_pid" 2>/dev/null || true
go_pid=

start_go full 8082
grep -q '"/api/v1/workspaces/{workspaceId}/clients' "$work/full-openapi.json"
grep -q '"/api/v1/workspaces/{workspaceId}/transactions' "$work/full-openapi.json"
grep -q '"/api/v1/workspaces/{workspaceId}/files' "$work/full-openapi.json"
grep -q '"/api/v1/workspaces/{workspaceId}/catalog' "$work/full-openapi.json"
grep -q 'listSchedulingBookings' "$work/full-openapi.json"
grep -q 'setSchedulingEngagement' "$work/full-openapi.json"
kill "$go_pid"
wait "$go_pid" 2>/dev/null || true
go_pid=

(cd "$work/full/frontend" && npm ci && npm run build)
(cd "$work/full/frontend" && npm run dev -- --host 127.0.0.1 --port 3001 >"$work/frontend.log" 2>&1) &
front_pid=$!
for attempt in $(seq 1 40); do
  if curl --fail --silent http://127.0.0.1:3001/ >"$work/frontend-response"; then break; fi
  kill -0 "$front_pid" 2>/dev/null || { cat "$work/frontend.log" >&2; exit 1; }
  sleep 0.25
done
grep -q 'TanStack Start frontend is running' "$work/frontend-response"
kill "$front_pid"
wait "$front_pid" 2>/dev/null || true
front_pid=
printf '%s\n' 'Scaffold smoke passed: generated Go module tests, representative Go builds and starts, and independent frontend build and start.'
