#!/bin/sh
set -u

head=$(git rev-parse --verify HEAD) || exit 1
status=$(git status --porcelain) || exit 1
if [ -n "$status" ]; then
  echo "Pre-PR checks require a clean working tree; commit or stash changes first." >&2
  exit 1
fi
printf 'Checking commit %s (clean working tree)\n' "$head"
case "${1:-}" in
  "")
    targets="generated-parity lint fast-tests-after-parity test-go build deps-check"
    mode=fast
    ;;
  --full)
    targets="frontend-deps lint test-unit race test-go deps-check workflow-check generate-check build frontend-build secret-check scaffold-smoke"
    mode=full
    ;;
  *)
    echo "Usage: $0 [--full]" >&2
    exit 2
    ;;
esac
failed=""
lint_passed=false
for target in $targets; do
  if [ "$target" = frontend-build ] && [ "$lint_passed" = true ]; then
    continue
  fi
  printf '\n=== %s ===\n' "$target"
  if make "$target"; then
    if [ "$target" = lint ]; then lint_passed=true; fi
  else
    failed="$failed $target"
    if [ "$target" = generated-parity ]; then break; fi
  fi
done
if [ -n "${PR_BODY_FILE:-}" ]; then
  printf '\n=== PR UX review body ===\n'
  if node scripts/check-current-pr-ux-review.mjs --local --body-file "$PR_BODY_FILE"; then
    printf 'PR UX review body validated from %s.\n' "$PR_BODY_FILE"
  else
    failed="$failed pr-ux-review"
  fi
fi
if [ "$mode" = full ]; then
  if [ -n "${PR_BODY_FILE:-}" ]; then
    printf '\nNot run: PostgreSQL, browser smoke, vulnerability, container, fuzz, and CodeQL; verify remaining checks in CI or run separately.\n'
  else
    printf '\nNot run: PostgreSQL, browser smoke, vulnerability, container, fuzz, CodeQL, and PR UX evidence; validate the PR body record with: node scripts/check-current-pr-ux-review.mjs --local --json; verify remaining checks in CI or run separately.\n'
  fi
else
  if [ -n "${PR_BODY_FILE:-}" ]; then
    printf '\nNot run: race, workflow, security/vulnerability downloads, scaffold smoke, PostgreSQL, browser smoke, container, fuzz, and CodeQL; run `make full-check` for full local pre-PR coverage.\n'
  else
    printf '\nNot run: race, workflow, security/vulnerability downloads, scaffold smoke, PostgreSQL, browser smoke, container, fuzz, CodeQL, and PR UX evidence; run `make full-check` for full local pre-PR coverage and validate the PR body record with: node scripts/check-current-pr-ux-review.mjs --local --json.\n'
  fi
fi
final_head=$(git rev-parse --verify HEAD) || exit 1
status=$(git status --porcelain) || exit 1
if [ "$final_head" != "$head" ] || [ -n "$status" ]; then
  echo "Working tree or HEAD changed during verification; results are invalid." >&2
  exit 1
fi
if [ -n "$failed" ]; then
  echo "Failed checks:$failed" >&2
  exit 1
fi
printf 'All local checks passed at %s.\n' "$head"
