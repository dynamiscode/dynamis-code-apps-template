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
  local actual expected
  actual=$(bash "$script" "$1")
  expected=$(printf 'web=%s\nux=%s\nrun=%s\n' "$2" "$3" "$4")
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

while IFS='|' read -r case_name path web ux scaffold; do
  git checkout -q --detach "$base"
  path=${path//FIXTURE_FRONTEND/$fixture_dir}
  mkdir -p "$(dirname "$path")"
  printf 'change\n' > "$path"
  merge_pr
  expect pull_request "$web" "$ux" "$scaffold"
done <<'CASES'
root docs|README.md|false|false|false
docs only|docs/operations.md|false|false|false
scaffold guidance|docs/development.md|false|false|true
browser helper|scripts/browser-lock.mjs|true|false|true
frontend code|FIXTURE_FRONTEND/src/example.tsx|true|true|true
generated starter|internal/scaffold/starter/base/frontend/index.tsx.tmpl|true|true|true
scaffold command|cmd/scaffold/main.go|true|true|true
shared module input|go.mod|true|false|true
shared API input|api/openapi.json|true|false|true
workflow|.github/workflows/ci.yml|true|false|true
unknown input|tooling/new-browser-config.toml|true|false|true
CASES

case_name='rename from frontend to docs'
git checkout -q --detach "$base"
mkdir -p docs
git mv "$fixture_path" docs/fixture.md
merge_pr
expect pull_request true true true

case_name='frontend filename with a newline'
git checkout -q --detach "$base"
printf 'change\n' > "$fixture_dir/"$'new\nfixture.mjs'
merge_pr
expect pull_request true true true

case_name='empty PR'
git checkout -q --detach "$base"
merge_pr
expect pull_request false false false

git clone -q --no-local --depth=2 "$repo" "$work/depth-2"
(cd "$work/depth-2" && expect pull_request false false false)

git clone -q --no-local --depth=1 "$repo" "$work/depth-1"
cd "$work/depth-1"
if bash "$script" pull_request > "$work/outputs" 2> "$work/error"; then
  echo 'expected an incomplete PR checkout to fail' >&2
  exit 1
fi
test ! -s "$work/outputs"

for case_name in merge_group push schedule; do
  expect "$case_name" true false true
done

echo 'CI path filters passed'
