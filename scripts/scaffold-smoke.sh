#!/bin/sh
set -eu

root=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
cd "$root"

work=$(mktemp -d "${TMPDIR:-/tmp}/dynamis-scaffold.XXXXXX")
go_pid=
front_pid=
api_pid=
cleanup() {
  [ -z "$go_pid" ] || kill "$go_pid" 2>/dev/null || true
  [ -z "$front_pid" ] || kill "$front_pid" 2>/dev/null || true
  [ -z "$api_pid" ] || kill "$api_pid" 2>/dev/null || true
  rm -rf "$work"
}
trap cleanup EXIT HUP INT TERM

ports=$(node --input-type=module -e '
import net from "node:net";
const servers = [];
for (let index = 0; index < 10; index++) {
  const server = net.createServer();
  await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
  servers.push(server);
}
console.log(servers.map((server) => server.address().port).join(" "));
for (const server of servers) server.close();
')
set -- $ports
minimal_port=$1
agent_only_port=$2
agent_clients_port=$3
files_only_port=$4
catalog_only_port=$5
clients_catalog_port=$6
transactions_port=$7
full_port=$8
frontend_port=$9
shift 9
ssr_port=$1

go build -o "$work/scaffold" ./cmd/scaffold
common="-name Ledger -module example.com/acme/ledger -repository https://github.com/acme/ledger -security-url https://github.com/acme/ledger/security/advisories/new -maintainer @acme/platform -source https://github.com/dynamiscode/dynamis-code-apps-template -version 0.1.0 -commit 0123456789abcdef0123456789abcdef01234567"

# Generate and verify capability variants in parallel on the runner's 4 cores.
printf '%s\n' \
  'minimal Core,Identity' \
  'files-only Core,Identity,Files' \
  'catalog-only Core,Identity,Catalog' \
  'agent-only Core,Identity,Agent' \
  'agent-clients Core,Identity,Agent,Clients' \
  'clients-catalog Core,Identity,Agent,Clients,Catalog' \
  'transactions Core,Identity,Agent,Clients,Transactions' \
  'full Core,Identity,Agent,Files,Clients,Catalog,Transactions' |
  SCAFFOLD="$work/scaffold" OUTPUT="$work" COMMON="$common" xargs -P 4 -n 2 sh -c '
    set -eu
    # shellcheck disable=SC2086
    "$SCAFFOLD" -output "$OUTPUT/$1" $COMMON -capabilities "$2"
  ' sh

for adapter in clients transactions; do
  test ! -e "$work/agent-only/internal/appmodules/agent/$adapter.go"
  test ! -e "$work/agent-only/internal/mcpserver/$adapter.go"
done
test -e "$work/agent-clients/internal/appmodules/agent/clients.go"
test -e "$work/agent-clients/internal/mcpserver/clients.go"
test ! -e "$work/agent-clients/internal/appmodules/agent/transactions.go"
test ! -e "$work/agent-clients/internal/mcpserver/transactions.go"
for adapter in clients transactions; do
  test -e "$work/transactions/internal/appmodules/agent/$adapter.go"
  test -e "$work/transactions/internal/mcpserver/$adapter.go"
done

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
  templates
do
  test ! -e "$work/minimal/$path"
done

# Strip variant directory paths so Go can reuse unchanged builds and tests.
printf '%s\n' minimal files-only catalog-only agent-only agent-clients clients-catalog transactions full |
  WORK="$work" xargs -P 4 -n 1 sh -c '
    set -eu
    cd "$WORK/$1"
    go build -trimpath ./cmd/...
    go test -trimpath ./internal/...
    go build -trimpath -o "$WORK/$1-server" ./cmd/server
  ' sh

start_go() {
  app=$1
  port=$2
  cd "$work/$app"
  HTTP_SECURE=false \
    HTTP_ADDRESS="127.0.0.1:$port" \
    APP_PUBLIC_URL="http://127.0.0.1:$port" \
    GO_UI_SERVICE_TOKEN="scaffold-smoke-service-token" \
    SQLITE_PATH="$work/$app.db" \
    "$work/$app-server" >"$work/$app.log" 2>&1 &
  go_pid=$!
  cd "$root"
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

expect_route_status() {
  app=$1
  port=$2
  method=$3
  route=$4
  expected=$5
  actual=$(curl --silent --show-error --output "$work/$app-route-response" \
    --write-out '%{http_code}' --max-time 5 -X "$method" \
    "http://127.0.0.1:$port$route")
  if [ "$actual" != "$expected" ]; then
    echo "$app $method $route returned HTTP $actual, want $expected" >&2
    exit 1
  fi
}

start_go minimal "$minimal_port"
expect_route_status minimal "$minimal_port" GET /health/live 200
expect_route_status minimal "$minimal_port" GET /health/ready 200
grep -q '"paths"' "$work/minimal-openapi.json"
if grep -q '"/api/v1/workspaces/{workspaceId}/clients' "$work/minimal-openapi.json" ||
  grep -q '"/api/v1/workspaces/{workspaceId}/files' "$work/minimal-openapi.json" ||
  grep -q '"/api/v1/workspaces/{workspaceId}/catalog' "$work/minimal-openapi.json" ||
  grep -q '"/api/v1/workspaces/{workspaceId}/transactions' "$work/minimal-openapi.json"; then
  echo "minimal app exposes optional capability routes" >&2
  exit 1
fi
expect_route_status minimal "$minimal_port" PATCH "/api/v1/workspaces/test-workspace/clients" 404
expect_route_status minimal "$minimal_port" POST /mcp 404
kill "$go_pid"
if ! wait "$go_pid" 2>/dev/null; then
  cat "$work/minimal.log" >&2
  echo "minimal Go service did not shut down cleanly" >&2
  exit 1
fi
go_pid=

start_go agent-only "$agent_only_port"
if grep -q '"/api/v1/workspaces/{workspaceId}/clients' "$work/agent-only-openapi.json" ||
  grep -q '"/api/v1/workspaces/{workspaceId}/transactions' "$work/agent-only-openapi.json"; then
  echo "Agent-only app exposes omitted Clients or Transactions routes" >&2
  exit 1
fi
expect_route_status agent-only "$agent_only_port" POST /mcp 401
expect_route_status agent-only "$agent_only_port" PATCH "/api/v1/workspaces/test-workspace/clients" 404
kill "$go_pid"
wait "$go_pid" 2>/dev/null || true
go_pid=

start_go agent-clients "$agent_clients_port"
grep -q '"/api/v1/workspaces/{workspaceId}/clients' "$work/agent-clients-openapi.json"
if grep -q '"/api/v1/workspaces/{workspaceId}/transactions' "$work/agent-clients-openapi.json"; then
  echo "Agent+Clients app exposes omitted Transactions routes" >&2
  exit 1
fi
expect_route_status agent-clients "$agent_clients_port" PATCH "/api/v1/workspaces/test-workspace/clients" 405
expect_route_status agent-clients "$agent_clients_port" PATCH "/api/v1/workspaces/test-workspace/transactions/entries" 404
kill "$go_pid"
wait "$go_pid" 2>/dev/null || true
go_pid=
start_go files-only "$files_only_port"
grep -q '"/api/v1/workspaces/{workspaceId}/files' "$work/files-only-openapi.json"
expect_route_status files-only "$files_only_port" PATCH "/api/v1/workspaces/test-workspace/files" 405
expect_route_status files-only "$files_only_port" PATCH "/api/v1/workspaces/test-workspace/clients" 404
kill "$go_pid"
wait "$go_pid" 2>/dev/null || true
go_pid=

start_go catalog-only "$catalog_only_port"
grep -q '"/api/v1/workspaces/{workspaceId}/catalog' "$work/catalog-only-openapi.json"
if grep -q '"/api/v1/workspaces/{workspaceId}/clients' "$work/catalog-only-openapi.json" ||
  grep -qE 'listSchedulingBookings|setSchedulingEngagement' "$work/catalog-only-openapi.json"; then
  echo "Catalog-only app exposes Clients or composite scheduling routes" >&2
  exit 1
fi
expect_route_status catalog-only "$catalog_only_port" PATCH "/api/v1/workspaces/test-workspace/catalog" 405
expect_route_status catalog-only "$catalog_only_port" PATCH "/api/v1/workspaces/test-workspace/clients" 404
expect_route_status catalog-only "$catalog_only_port" POST "/api/v1/workspaces/test-workspace/scheduling/resources/test-resource/bookings" 404
kill "$go_pid"
wait "$go_pid" 2>/dev/null || true
go_pid=

start_go clients-catalog "$clients_catalog_port"
grep -q '"/api/v1/workspaces/{workspaceId}/clients' "$work/clients-catalog-openapi.json"
grep -q 'listSchedulingBookings' "$work/clients-catalog-openapi.json"
grep -q 'setSchedulingEngagement' "$work/clients-catalog-openapi.json"
expect_route_status clients-catalog "$clients_catalog_port" PATCH "/api/v1/workspaces/test-workspace/clients" 405
expect_route_status clients-catalog "$clients_catalog_port" POST "/api/v1/workspaces/test-workspace/scheduling/resources/test-resource/bookings" 401
kill "$go_pid"
wait "$go_pid" 2>/dev/null || true
go_pid=

start_go transactions "$transactions_port"
grep -q '"/api/v1/workspaces/{workspaceId}/clients' "$work/transactions-openapi.json"
grep -q '"/api/v1/workspaces/{workspaceId}/transactions' "$work/transactions-openapi.json"
if grep -q 'listSchedulingBookings' "$work/transactions-openapi.json" ||
  grep -q 'setSchedulingEngagement' "$work/transactions-openapi.json"; then
  echo "Transactions app without Catalog exposes Catalog scheduling operations" >&2
  exit 1
fi
expect_route_status transactions "$transactions_port" PATCH "/api/v1/workspaces/test-workspace/transactions/entries" 405
expect_route_status transactions "$transactions_port" PATCH "/api/v1/workspaces/test-workspace/catalog" 404
kill "$go_pid"
wait "$go_pid" 2>/dev/null || true
go_pid=

start_go full "$full_port"
grep -q '"/api/v1/workspaces/{workspaceId}/clients' "$work/full-openapi.json"
grep -q '"/api/v1/workspaces/{workspaceId}/transactions' "$work/full-openapi.json"
grep -q '"/api/v1/workspaces/{workspaceId}/files' "$work/full-openapi.json"
grep -q '"/api/v1/workspaces/{workspaceId}/catalog' "$work/full-openapi.json"
grep -q 'listSchedulingBookings' "$work/full-openapi.json"
grep -q 'setSchedulingEngagement' "$work/full-openapi.json"
expect_route_status full "$full_port" PATCH "/api/v1/workspaces/test-workspace/files" 405
expect_route_status full "$full_port" PATCH "/api/v1/workspaces/test-workspace/clients" 405
expect_route_status full "$full_port" PATCH "/api/v1/workspaces/test-workspace/catalog" 405
expect_route_status full "$full_port" PATCH "/api/v1/workspaces/test-workspace/transactions/entries" 405

(cd "$work/full/frontend" && npm ci && npm run build && npm run --silent settings:check)
(cd "$work/full/frontend" && exec env PUBLIC_ORIGIN="http://127.0.0.1:$frontend_port" GO_UI_API_URL="http://127.0.0.1:$full_port" GO_UI_SERVICE_TOKEN=scaffold-smoke-service-token PUBLIC_LIMIT_HMAC_SECRET=scaffold-smoke-public-limit-secret ./node_modules/.bin/vite --host 127.0.0.1 --port "$frontend_port" >"$work/frontend.log" 2>&1) &
front_pid=$!
for attempt in $(seq 1 600); do
  if curl --silent --include "http://127.0.0.1:$frontend_port/" >"$work/frontend-response" 2>/dev/null && grep -qiE 'Cue Ledger|location: /login' "$work/frontend-response"; then break; fi
  kill -0 "$front_pid" 2>/dev/null || { cat "$work/frontend.log" >&2; exit 1; }
  sleep 0.25
done
if ! grep -qiE 'Cue Ledger|location: /login' "$work/frontend-response" 2>/dev/null; then
  echo "frontend dev server never served Cue Ledger or signed-out redirect; log:" >&2
  tail -20 "$work/frontend.log" >&2
  exit 1
fi
kill "$front_pid"
wait "$front_pid" 2>/dev/null || true
front_pid=
kill "$go_pid"
wait "$go_pid" 2>/dev/null || true
go_pid=

# Exercise the real SSR route against an unauthenticated private API response.
cat >"$work/private-ui.js" <<'EOF'
import { createServer } from 'node:http'
import { writeFileSync } from 'node:fs'

const server = createServer((request, response) => {
  if (!request.url.startsWith('/_internal/ui/v1/session') && !request.url.startsWith('/_internal/ui/v1/shell-context') ||
      request.headers.authorization !== 'Bearer ssr-service-secret' ||
      request.headers.cookie !== 'session=ssr-session-secret') {
    response.writeHead(500).end()
    return
  }
  writeFileSync(process.env.PRIVATE_UI_SEEN, 'yes')
  response.writeHead(401, {
    'Cache-Control': 'private, no-store',
    'Content-Type': 'application/problem+json',
  }).end('{"status":401,"detail":"signed out"}')
})
server.listen(0, '127.0.0.1', () => {
  writeFileSync(process.env.PRIVATE_UI_PORT_FILE, String(server.address().port))
})
EOF
PRIVATE_UI_PORT_FILE="$work/api-port" PRIVATE_UI_SEEN="$work/api-seen" \
  node "$work/private-ui.js" &
api_pid=$!
for attempt in $(seq 1 40); do
  [ -s "$work/api-port" ] && break
  sleep 0.25
done
test -s "$work/api-port"
# Keep npm ci and Vite output away from concurrent checkout checks.
mkdir -p "$work/ssr"
tar -cf "$work/frontend.tar" --exclude=node_modules --exclude=.output --exclude=dist --exclude=.env --exclude='.env.*' frontend
tar -xf "$work/frontend.tar" -C "$work/ssr"
(cd "$work/ssr/frontend" && npm ci && npm run build)
PRIVATE_UI_API_URL="http://127.0.0.1:$(cat "$work/api-port")" \
  PRIVATE_UI_SERVICE_CREDENTIAL=ssr-service-secret PUBLIC_ORIGIN="http://127.0.0.1:$ssr_port" \
  PUBLIC_LIMIT_HMAC_SECRET=scaffold-ssr-public-limit-secret \
  PORT="$ssr_port" HOST=127.0.0.1 node "$work/ssr/frontend/.output/server/index.mjs" >"$work/ssr-frontend.log" 2>&1 &
front_pid=$!
for attempt in $(seq 1 600); do
  if curl --fail --silent --max-time 30 --include --cookie 'session=ssr-session-secret; csrf=csrf-secret; unrelated=private-marker' \
    "http://127.0.0.1:$ssr_port/" >"$work/ssr-response"; then break; fi
  kill -0 "$front_pid" 2>/dev/null || { cat "$work/ssr-frontend.log" >&2; exit 1; }
  sleep 0.25
done
if [ ! -s "$work/api-seen" ]; then
  echo "SSR fake API never called; frontend log tail:" >&2
  tail -20 "$work/ssr-frontend.log" >&2
  exit 1
fi
grep -q '307' "$work/ssr-response"
grep -q 'location: /login?return_to=%2F' "$work/ssr-response"
grep -qi 'cache-control: private, no-store' "$work/ssr-response"
for secret in ssr-session-secret csrf-secret ssr-service-secret private-marker; do
  if grep -q "$secret" "$work/ssr-response"; then
    echo "SSR response leaked $secret" >&2
    exit 1
  fi
done
kill "$front_pid"
wait "$front_pid" 2>/dev/null || true
front_pid=
kill "$api_pid"
wait "$api_pid" 2>/dev/null || true
api_pid=
printf '%s\n' 'Scaffold and signed-out SSR smoke passed.'
