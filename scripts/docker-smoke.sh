#!/bin/sh
set -eu

project="dynamis-code-smoke-$$"
requested_port="${SMOKE_PORT:-0}"
port="$requested_port"
cookies="$(mktemp /tmp/dynamis-code-smoke-cookies.XXXXXX)"
override="$(mktemp /tmp/dynamis-code-smoke-compose.XXXXXX.yaml)"
# Smoke-only credential for the private UI API; never leaves this script's temp files.
service_credential="docker-smoke-private-ui-service-secret"
public_port="$requested_port"
if [ "$public_port" = "0" ]; then
  public_port=8080
fi
cat >"$override" <<EOF
services:
  app:
    environment:
      PRIVATE_UI_SERVICE_CREDENTIAL: $service_credential
      APP_PUBLIC_URL: http://127.0.0.1:$public_port
EOF
compose="docker compose -p $project -f compose.yaml -f $override"

cleanup() {
  rm -f "$cookies" "$override"
  APP_PORT="$requested_port" $compose down --volumes --remove-orphans >/dev/null 2>&1 || true
}
trap cleanup EXIT INT TERM

BOOTSTRAP_ADMIN_EMAIL=smoke@example.com \
BOOTSTRAP_ADMIN_WORKSPACE=Smoke \
BOOTSTRAP_ADMIN_PASSWORD=smoke-password-123 \
APP_PORT="$requested_port" $compose up --build --detach
if [ "$port" = "0" ]; then
  port="$($compose port app 8080 | head -1 | awk -F: '{print $NF}')"
fi

attempt=0
until curl --fail --silent --show-error "http://127.0.0.1:$port/health/ready" >/dev/null; do
  attempt=$((attempt + 1))
  if [ "$attempt" -ge 60 ]; then
    APP_PORT="$requested_port" $compose logs app
    exit 1
  fi
  sleep 1
done

curl --fail --silent --show-error "http://127.0.0.1:$port/health/live" >/dev/null
curl --fail --silent --show-error "http://127.0.0.1:$port/api/openapi.json" | grep -q '"openapi":"3.1.0"\|"openapi": "3.1.0"'

# API login: sets session/csrf cookies and returns csrfToken. Send the session
# cookie explicitly; curl will not resend Secure cookies over plain HTTP.
login_response="$(curl --fail --silent --show-error -c "$cookies" \
  -H 'Content-Type: application/json' \
  --data '{"email":"smoke@example.com","password":"smoke-password-123"}' \
  "http://127.0.0.1:$port/api/v1/auth/login")"
printf '%s' "$login_response" | grep -q '"csrfToken":"'
session_secret="$(awk '$6 == "session" { print $7 }' "$cookies")"
test -n "$session_secret"
shell_context="$(curl --fail --silent --show-error \
  -H "Authorization: Bearer $service_credential" \
  -H "Cookie: session=$session_secret" \
  "http://127.0.0.1:$port/_internal/ui/v1/shell-context")"
printf '%s' "$shell_context" | grep -q '"name":"Smoke"'
workspace_id="$(printf '%s' "$shell_context" | sed -n 's/.*"currentWorkspaceId":\([0-9]*\).*/\1/p')"
test -n "$workspace_id"
curl --fail --silent --show-error \
  -H "Authorization: Bearer $service_credential" \
  -H "Cookie: session=$session_secret" \
  "http://127.0.0.1:$port/_internal/ui/v1/workspaces/$workspace_id/home" | grep -q '"workspaceName":"Smoke"'

APP_PORT="$requested_port" $compose restart app >/dev/null
if [ "$requested_port" = "0" ]; then
  port="$($compose port app 8080 | head -1 | awk -F: '{print $NF}')"
fi
attempt=0
until curl --fail --silent --show-error "http://127.0.0.1:$port/health/ready" >/dev/null; do
  attempt=$((attempt + 1))
  if [ "$attempt" -ge 30 ]; then
    exit 1
  fi
  sleep 1
done
curl --fail --silent --show-error \
  -H "Authorization: Bearer $service_credential" \
  -H "Cookie: session=$session_secret" \
  "http://127.0.0.1:$port/_internal/ui/v1/workspaces/$workspace_id/home" | grep -q '"workspaceName":"Smoke"'
