#!/usr/bin/env bash
set -euo pipefail

script=$(CDPATH= cd -- "$(dirname "$0")" && pwd)/ci-paths.sh
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
repo="$work/repo"
git init -q "$repo"
cd "$repo"
git config user.name Test
git config user.email test@example.invalid
git config commit.gpgsign false
git config diff.renames true
fixture_dir=frontend
fixture_path="$fixture_dir/fixture.mjs"
mkdir "$fixture_dir"
printf 'browser source\n' > "$fixture_path"
git add .
git commit -qm base
base=$(git rev-parse HEAD)

expect() {
  local event_name=$1 event_path=$2 web=$3 ux=$4 run=$5 docs=$6 full=$7 go=$8 checks=$9 scaffold=${10} container=${11} js=${12} actual expected codeql_js=false
  if [[ "$js" == true || "$go" != true ]]; then codeql_js=true; fi
  actual=$(GITHUB_EVENT_PATH="$event_path" bash "$script" "$event_name")
  expected=$(printf 'web=%s\nux=%s\nrun=%s\ndocs=%s\nfull=%s\ngo=%s\nchecks=%s\nscaffold=%s\ncontainer=%s\njs=%s\ncodeql_js=%s\n' \
    "$web" "$ux" "$run" "$docs" "$full" "$go" "$checks" "$scaffold" "$container" "$js" "$codeql_js")
  if [[ "$actual" != "$expected" ]]; then
    printf '%s: expected\n%s\nactual\n%s\n' "$case_name" "$expected" "$actual" >&2
    exit 1
  fi
}

merge_pr() {
  local head merge
  git add -A
  git commit -qm change --allow-empty
  head=$(git rev-parse HEAD)
  merge=$(git commit-tree "HEAD^{tree}" -p "$base" -p "$head" -m 'PR merge')
  git checkout -q --detach "$merge"
}

while IFS='|' read -r case_name path web ux run docs full go checks scaffold container js; do
  git checkout -q --detach "$base"
  path=${path//FIXTURE_FRONTEND/$fixture_dir}
  mkdir -p "$(dirname "$path")"
  printf 'change\n' > "$path"
  merge_pr
  expect pull_request '' "$web" "$ux" "$run" "$docs" "$full" "$go" "$checks" "$scaffold" "$container" "$js"
done <<'CASES'
root docs|README.md|false|false|false|true|false|false|false|false|false|false
docs only|docs/operations/operations.md|false|false|false|true|false|false|false|false|false|false
review screenshot|ux-evidence/old/a.png|false|false|false|true|false|false|true|false|false|false
review notes|ux-evidence/run/evidence.md|false|false|false|true|false|false|true|false|false|false
review archive|docs/ux-evidence/a.jpg|false|false|false|true|false|false|true|false|false|false
review script|ux-evidence/test.js|true|true|true|false|false|false|false|false|false|false
visual baseline|FIXTURE_FRONTEND/.storybook/visual-baselines/ui.png|true|true|true|false|false|false|true|false|false|true
release version|VERSION|false|false|false|true|false|false|false|false|false|false
 scaffold guidance|docs/development/development.md|false|false|true|true|false|false|false|false|false|false
pr template|.github/pull_request_template.md|false|false|true|true|false|false|false|false|false|false
browser helper|scripts/browser-lock.mjs|true|true|true|false|false|false|true|false|false|true
frontend code|FIXTURE_FRONTEND/src/example.tsx|true|true|true|false|false|false|true|false|false|true
generated starter|internal/scaffold/starter/base/frontend/index.tsx.tmpl|true|true|true|false|false|false|true|true|false|true
scaffold command|cmd/scaffold/main.go|false|false|true|false|false|true|true|true|true|false
go service|internal/finance/accounts.go|false|false|true|false|false|true|true|false|false|false
scaffold go template|internal/scaffold/starter/capabilities/finance/app/internal/finance/accounts.go.tmpl|false|false|true|false|false|true|true|true|false|false
shared module input|go.mod|false|false|true|false|false|true|true|false|true|false
shared API input|api/openapi.json|false|false|true|false|false|true|true|false|true|false
workflow|.github/workflows/ci.yml|false|false|true|false|false|false|true|false|false|false
docker image input|Dockerfile.assistant-worker|false|false|true|false|false|false|false|false|true|false
unknown input|tooling/new-browser-config.toml|true|true|true|false|false|false|false|false|false|false
CASES

case_name='rename from frontend to docs'
git checkout -q --detach "$base"
mkdir -p docs
git mv "$fixture_path" docs/fixture.md
merge_pr
expect pull_request '' true true true false false false true false false true

case_name='frontend filename with a newline'
git checkout -q --detach "$base"
printf 'change\n' > "$fixture_dir/"$'new\nfixture.mjs'
merge_pr
expect pull_request '' true true true false false false true false false true

case_name='empty PR'
git checkout -q --detach "$base"
merge_pr
expect pull_request '' false false false false false false false false false false

full_label="$work/full-label.json"
printf '%s\n' '{"pull_request":{"labels":[{"name":"full-ci"}]}}' > "$full_label"
case_name='full-ci label ignored for docs'
git checkout -q --detach "$base"
mkdir -p docs/operations
printf 'change\n' > docs/operations/operations.md
merge_pr
expect pull_request "$full_label" false false false true false false false false false false

case_name='other label with full-ci text in body'
other_label="$work/other-label.json"
printf '%s\n' '{"pull_request":{"body":"\"name\": \"full-ci\"","labels":[{"name":"other"}]}}' > "$other_label"
git checkout -q --detach "$base"
printf 'change\n' > "$fixture_dir/other.mjs"
merge_pr
expect pull_request "$other_label" true true true false false false true false false true

git checkout -q --detach "$base"
case_name='empty PR for shallow clone'
merge_pr
git clone -q --no-local --depth=2 "$repo" "$work/depth-2"
(cd "$work/depth-2" && case_name='depth-2 PR' expect pull_request '' false false false false false false false false false false)

git clone -q --no-local --depth=1 "$repo" "$work/depth-1"
cd "$work/depth-1"
if bash "$script" pull_request > "$work/outputs" 2> "$work/error"; then
  echo 'expected an incomplete PR checkout to fail' >&2
  exit 1
fi
test ! -s "$work/outputs"

for case_name in merge_group push schedule workflow_dispatch; do
  expect "$case_name" '' true false true false true true true true true true
done

echo 'CI path filters passed'
