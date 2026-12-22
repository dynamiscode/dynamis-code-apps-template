#!/bin/sh
set -eu

work="$(mktemp -d /tmp/dynamis-code-a11y.XXXXXX)"
api_port="${A11Y_API_PORT:-58089}"
port="${A11Y_PORT:-58090}"
api_pid=""
frontend_pid=""
credential="accessibility-private-ui-service-secret"

cleanup() {
  for pid in "$frontend_pid" "$api_pid"; do
    if [ -n "$pid" ]; then
      kill "$pid" >/dev/null 2>&1 || true
      wait "$pid" >/dev/null 2>&1 || true
    fi
  done
  rm -rf "$work"
}
trap cleanup EXIT INT TERM

bin="${BROWSER_SMOKE_BIN_DIR:-$work/bin}"
if [ -z "${BROWSER_SMOKE_BIN_DIR:-}" ]; then
  mkdir -p "$bin"
  go build -o "$bin/" ./cmd/server ./cmd/bootstrap-admin
fi
BOOTSTRAP_ADMIN_PASSWORD=a11y-password-123 DATABASE_DRIVER=sqlite SQLITE_PATH="$work/app.db" \
  "$bin/bootstrap-admin" -email a11y@example.com -workspace Accessibility >/dev/null
# Both services use the public frontend origin for CSRF and redirects.
MULTI_WORKSPACE_ENABLED=true MCP_OAUTH_ENABLED=true APP_PUBLIC_URL="http://127.0.0.1:$port" \
  PRIVATE_UI_SERVICE_CREDENTIAL="$credential" \
  HTTP_SECURE=false HTTP_REQUESTS_PER_MINUTE=10000 HTTP_AUTH_REQUESTS_PER_MINUTE=1000 \
  DATABASE_DRIVER=sqlite SQLITE_PATH="$work/app.db" HTTP_ADDRESS="127.0.0.1:$api_port" \
  "$bin/server" >"$work/server.log" 2>&1 &
api_pid=$!

attempt=0
until curl --fail --silent --max-time 10 "http://127.0.0.1:$api_port/health/ready" >/dev/null; do
  attempt=$((attempt + 1))
  if [ "$attempt" -ge 30 ]; then
    cat "$work/server.log"
    exit 1
  fi
  sleep 1
done

(cd frontend && npm ci >"$work/npm.log" 2>&1) || { cat "$work/npm.log"; exit 1; }
(
  cd frontend
  PRIVATE_UI_API_URL="http://127.0.0.1:$api_port" \
    PRIVATE_UI_SERVICE_CREDENTIAL="$credential" PUBLIC_ORIGIN="http://127.0.0.1:$port" \
    PUBLIC_LIMIT_HMAC_SECRET="accessibility-public-limit-secret" \
    exec ./node_modules/.bin/vite --host 127.0.0.1 --port "$port" --strictPort
) >"$work/frontend.log" 2>&1 &
frontend_pid=$!
attempt=0
until curl --fail --silent --max-time 10 "http://127.0.0.1:$port/login" >/dev/null; do
  attempt=$((attempt + 1))
  if [ "$attempt" -ge 60 ] || ! kill -0 "$frontend_pid" >/dev/null 2>&1; then
    cat "$work/frontend.log"
    exit 1
  fi
  sleep 1
done

for locale in en es; do
  A11Y_BASE_URL="http://127.0.0.1:$port" A11Y_EMAIL=a11y@example.com \
    A11Y_PASSWORD=a11y-password-123 A11Y_LOCALE="$locale" node frontend/accessibility-smoke.mjs
done
