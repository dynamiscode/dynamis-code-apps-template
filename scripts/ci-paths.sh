#!/usr/bin/env bash
set -euo pipefail

event="${1:?event name required}"
event_path="${2:-${GITHUB_EVENT_PATH:-}}"

if [[ "$event" != pull_request ]]; then
  printf '%s\n' web=true ux=false run=true docs=false full=true
  exit 0
fi

full=false
if [[ -n "$event_path" && -r "$event_path" ]]; then
  if node -e '
    const event = JSON.parse(require("fs").readFileSync(process.argv[1], "utf8"));
    const labels = event?.pull_request?.labels ?? [];
    process.exit(labels.some((label) => label?.name === "full-ci") ? 0 : 1);
  ' "$event_path" 2>/dev/null; then
    full=true
  fi
fi

# CI tests GitHub's PR merge commit, whose first parent is the base it was built against.
git rev-parse --verify HEAD^2 >/dev/null
# Do not publish skip decisions on a failed diff. Treat renames as changes to both paths.
outputs=$(
  git diff --name-only --no-renames -z HEAD^1 HEAD -- | {
    web=false ux=false run=false docs=true seen=false
    while IFS= read -r -d '' path; do
      seen=true
      case "$path" in
        # Match the browser UX record's PR source scope, including generated starters.
        internal/*|frontend/*|cmd/server/*|cmd/bootstrap-admin/*|cmd/webmcpfixture/*|cmd/scaffold/*)
          web=true ux=true run=true docs=false ;;
        AGENTS.md|docs/README.md|docs/development.md)
          run=true ;;
        docs/*.md|README.md|CHANGELOG.md|CODE_OF_CONDUCT.md|CODING_STANDARDS.md|CONTRIBUTING.md|DESIGN.md|GLOSSARY.md|PRODUCT.md|SECURITY.md|SUPPORT.md)
          ;;
        # Shared or unknown inputs use the fast fallback in CI.
        *) web=true run=true docs=false ;;
      esac
    done
    if [ "$seen" = false ]; then docs=false; fi
    printf '%s\n' "web=$web" "ux=$ux" "run=$run" "docs=$docs" "full=$full"
  }
)
printf '%s\n' "$outputs"
