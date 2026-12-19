#!/usr/bin/env bash
set -euo pipefail

if [[ "${1:?event name required}" != pull_request ]]; then
  printf '%s\n' web=true ux=false run=true
  exit 0
fi

# CI tests GitHub's PR merge commit, whose first parent is the base it was built against.
git rev-parse --verify HEAD^2 >/dev/null
# Do not publish skip decisions on a failed diff. Treat renames as changes to both paths.
outputs=$(
  git diff --name-only --no-renames -z HEAD^1 HEAD -- | {
    web=false ux=false run=false
    while IFS= read -r -d '' path; do
      case "$path" in
        # Match the browser UX record's PR source scope, including generated starters.
        internal/*|frontend/*|cmd/server/*|cmd/bootstrap-admin/*|cmd/webmcpfixture/*|cmd/scaffold/*)
          web=true ux=true run=true ;;
        AGENTS.md|docs/README.md|docs/development.md)
          run=true ;;
        docs/*.md|README.md|CHANGELOG.md|CODE_OF_CONDUCT.md|CODING_STANDARDS.md|CONTRIBUTING.md|DESIGN.md|GLOSSARY.md|PRODUCT.md|SECURITY.md|SUPPORT.md)
          ;;
        # Shared or unknown inputs run both automated suites.
        *) web=true run=true ;;
      esac
    done
    printf '%s\n' "web=$web" "ux=$ux" "run=$run"
  }
)
printf '%s\n' "$outputs"
