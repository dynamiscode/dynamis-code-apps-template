#!/usr/bin/env bash
set -euo pipefail

event="${1:?event name required}"

if [[ "$event" != pull_request ]]; then
  printf '%s\n' \
    web=true ux=false run=true docs=false full=true \
    go=true checks=true scaffold=true container=true js=true codeql_js=true
  exit 0
fi

# CI tests GitHub's PR merge commit, whose first parent is the base it was built against.
git rev-parse --verify HEAD^2 >/dev/null
# Do not publish skip decisions on a failed diff. Treat renames as changes to both paths.
outputs=$(
  git diff --name-only --no-renames -z HEAD^1 HEAD -- | {
    web=false ux=false run=false docs=true full=false
    go=false checks=false scaffold=false container=false js=false codeql_js=false
    seen=false
    while IFS= read -r -d '' path; do
      seen=true
      case "$path" in
        *.go|go.mod|go.sum|go.work|api/*|internal/*|cmd/*|scripts/*|Makefile|.github/workflows/*|frontend/*)
          checks=true ;;
      esac
      case "$path" in
        internal/scaffold/starter/*frontend*|frontend/*|internal/uiapi/*|internal/httpapi/*|cmd/server/*|cmd/bootstrap-admin/*|cmd/webmcpfixture/*|scripts/*browser*)
          web=true ux=true run=true docs=false js=true
          case "$path" in internal/scaffold/*) scaffold=true ;; esac ;;
        internal/scaffold/*|cmd/scaffold/*)
          scaffold=true go=true run=true docs=false ;;
        *.go|go.mod|go.sum|go.work|api/*|internal/*|cmd/*)
          go=true run=true docs=false ;;
        scripts/*|Makefile|.github/workflows/*)
          run=true docs=false
          case "$path" in
            *.js|*.mjs|*.cjs|*.ts|*.tsx|*.jsx) js=true ;;
          esac ;;
        AGENTS.md|docs/README.md|docs/development/development.md|.github/pull_request_template.md)
          run=true ;;
        Dockerfile|Dockerfile.*|.dockerignore)
          run=true docs=false ;;
        ux-evidence/*.md|ux-evidence/*.log|ux-evidence/*.json) checks=true ;;
        docs/evidence/*|docs/ux-evidence/*|docs/reviews/*|ux-evidence/*)
          case "$path" in
            *.md|*.png|*.jpg|*.jpeg|*.gif|*.webp|*.avif|*.svg) checks=true ;;
            *) web=true ux=true run=true docs=false ;;
          esac ;;
        docs/*.md|README.md|CHANGELOG.md|VERSION|CODE_OF_CONDUCT.md|CODING_STANDARDS.md|CONTRIBUTING.md|DESIGN.md|GLOSSARY.md|PRODUCT.md|SECURITY.md|SUPPORT.md)
          ;;
        # Shared or unknown inputs use the conservative browser fallback.
        *) web=true ux=true run=true docs=false ;;
      esac
      case "$path" in
        Dockerfile|Dockerfile.*|.dockerignore|go.mod|go.sum|frontend/package.json|frontend/package-lock.json|cmd/*|api/*)
          container=true ;;
      esac
    done
    if [ "$seen" = false ]; then docs=false; fi
    # JavaScript CodeQL also covers pull requests where Go CodeQL is skipped.
    if [ "$js" = true ] || [ "$go" != true ]; then codeql_js=true; fi
    printf '%s\n' \
      "web=$web" "ux=$ux" "run=$run" "docs=$docs" "full=$full" \
      "go=$go" "checks=$checks" "scaffold=$scaffold" "container=$container" "js=$js" "codeql_js=$codeql_js"
  }
)
printf '%s\n' "$outputs"
