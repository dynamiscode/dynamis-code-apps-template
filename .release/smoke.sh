#!/usr/bin/env bash
set -euo pipefail

root=$PWD
candidates=$1
project="dcs-release-smoke-${GITHUB_RUN_ID:-$$}"
work=$(mktemp -d)
port=$((20000 + $$ % 20000))
export PUBLIC_HTTP_BIND="127.0.0.1:$port"
export PUBLIC_ORIGIN="http://127.0.0.1:$port"
export GO_UI_SERVICE_TOKEN
GO_UI_SERVICE_TOKEN=$(openssl rand -hex 32)

files=(-f "$work/override.json")
compose() { docker compose -p "$project" "${files[@]}" "$@"; }
cleanup() {
    local status=$?
    if ((status)); then compose logs >&2 || true; fi
    compose down --volumes --remove-orphans || true
    rm -rf "$work"
}
trap cleanup EXIT

check_index_set() {
    jq -e --argjson roles "$1" 'keys == $roles and all(.[]; test("^ghcr\\.io/[a-z0-9._-]+/[a-z0-9._-]+@sha256:[a-f0-9]{64}$"))' "$candidates" >/dev/null
}

if [[ -f capabilities/manifest.json ]]; then
    if [[ $candidates == --build ]]; then
        files=(-f "$root/compose.yaml")
        compose up --build --wait --wait-timeout 180
    else
        check_index_set '["backend","edge","frontend"]'
        files=(-f "$root/compose.yaml" "${files[@]}")
        jq '{services:{go:{image:.backend}, frontend:{image:.frontend}, edge:{image:.edge}}}' "$candidates" > "$work/override.json"
        compose up --no-build --pull always --wait --wait-timeout 180
    fi
    curl --silent --show-error --fail --max-time 5 "$PUBLIC_ORIGIN/healthz" >/dev/null
    curl --silent --show-error --fail --max-time 5 "$PUBLIC_ORIGIN/" > "$work/home"
    if [[ $candidates == --build ]]; then grep -Fq -- "$2" "$work/home"; fi
    if grep -Fqe "$GO_UI_SERVICE_TOKEN" -e 'http://go:8081' "$work/home"; then
        printf '%s\n' 'The browser response contains private service configuration.' >&2
        exit 1
    fi
    [[ $(curl --silent --show-error --output /dev/null --write-out '%{http_code}' --max-time 5 "$PUBLIC_ORIGIN/_internal/ui/v1/health") == 404 ]]
    if jq -e 'index("Identity") != null' capabilities/manifest.json >/dev/null; then
        [[ $(curl --silent --show-error --output /dev/null --write-out '%{http_code}' --max-time 5 "$PUBLIC_ORIGIN/api/v1/auth/login") == 405 ]]
    fi
    if jq -e 'index("Agent") != null' capabilities/manifest.json >/dev/null; then
        [[ $(curl --silent --show-error --output /dev/null --write-out '%{http_code}' --max-time 5 -X POST "$PUBLIC_ORIGIN/mcp") == 401 ]]
    fi
    for service in go frontend; do
        id=$(compose ps -q "$service")
        [[ -n $id ]]
        [[ -z $(docker inspect --format '{{range $bindings := .HostConfig.PortBindings}}{{range $bindings}}{{.HostPort}}{{end}}{{end}}' "$id") ]]
    done
    compose stop --timeout 20 edge frontend
    compose exec -T go wget -q -T 2 -O /dev/null http://127.0.0.1:8081/health/ready
    services=(edge frontend go)
else
    check_index_set '["backend","frontend"]'
    jq --arg origin "$PUBLIC_ORIGIN" --arg credential "$GO_UI_SERVICE_TOKEN" --arg binding "$PUBLIC_HTTP_BIND" '
        {services:{go:{image:.backend, environment:{APP_PUBLIC_URL:$origin,PRIVATE_UI_SERVICE_CREDENTIAL:$credential}},
                   frontend:{image:.frontend,environment:{PUBLIC_ORIGIN:$origin, PRIVATE_UI_API_URL:"http://go:8080",PRIVATE_UI_SERVICE_CREDENTIAL:$credential},
                             ports:[$binding+":3000"], depends_on:{go:{condition:"service_healthy"}}}}}' "$candidates" > "$work/override.json"
    compose up --no-build --pull always --wait --wait-timeout 180
    curl --silent --show-error --fail --max-time 5 "$PUBLIC_ORIGIN/" > "$work/home"
    if grep -Fqe "$GO_UI_SERVICE_TOKEN" -e 'http://go:8080' "$work/home"; then
        printf '%s\n' 'The browser response contains private service configuration.' >&2
        exit 1
    fi
    services=(frontend go)
fi

compose stop --timeout 20
for service in "${services[@]}"; do
    id=$(compose ps --all -q "$service")
    [[ -n $id && $(docker inspect --format '{{.State.ExitCode}}' "$id") == 0 ]]
done
printf '%s\n' 'Topology smoke passed: readiness, routing, server-only configuration, and graceful shutdown.'
