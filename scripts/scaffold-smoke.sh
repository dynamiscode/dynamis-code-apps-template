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
# shellcheck disable=SC2086
go run "$root/cmd/scaffold" -output "$work/core" $common -capabilities Core,Identity
for path in internal/capabilities/agent capabilities/agent internal/capabilities/files capabilities/files internal/capabilities/clients capabilities/clients internal/capabilities/catalog capabilities/catalog internal/capabilities/transactions capabilities/transactions; do
  test ! -e "$work/core/$path"
done

go run "$root/cmd/scaffold" -output "$work/app" $common -capabilities Core,Identity,Agent,Files,Clients,Catalog,Transactions
(cd "$work/app" && go build ./cmd/...)
(cd "$work/app" && go run ./cmd/server >"$work/go.log" 2>&1) &
go_pid=$!
for attempt in $(seq 1 40); do
  if curl --fail --silent http://127.0.0.1:8080/ >"$work/go-response"; then break; fi
  kill -0 "$go_pid" 2>/dev/null || { cat "$work/go.log" >&2; exit 1; }
  sleep 0.25
done
grep -q 'Go service is running' "$work/go-response"
kill "$go_pid"
wait "$go_pid" 2>/dev/null || true
go_pid=

(cd "$work/app/frontend" && npm ci && npm run build)
(cd "$work/app/frontend" && npm run dev -- --host 127.0.0.1 --port 3001 >"$work/frontend.log" 2>&1) &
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
printf '%s\n' 'Scaffold smoke passed: capability omissions, independent Go build/start, and independent frontend build/start.'
