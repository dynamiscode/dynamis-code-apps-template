# Agent contract

This repository is the Dynamis Code Apps Go template. Keep changes bounded,
maintainable, and evidenced.

## Context order

1. `docs/README.md` routes task-specific reading.
2. Implemented contracts, migrations, and accepted records under
   `docs/decisions/` define behavior and architecture.
3. `docs/capabilities.md` records conformance evidence and deferred triggers.
4. Repository-local skills define recurring procedures; they do not override
   the sources above.

## Before changing anything

1. Inspect `git status` and preserve unrelated work.
2. Read the task route in `docs/README.md` and the files to change and call.
3. Reuse existing use cases, policies, middleware, and adapters.

## Architecture invariants

- Follow [architecture](docs/architecture.md) and [coding standards](CODING_STANDARDS.md)
  for current behavior. Follow accepted records under `docs/decisions/` for
  approved changes; for the frontend migration, follow [ADR 0021](docs/decisions/0021-tanstack-start-frontend.md)
  and the [private UI API contract](docs/private-ui-api.md).
- MCP tools never access SQL or execute arbitrary shell commands.
- Follow the [WebMCP contract](docs/web.md#webmcp-progressive-enhancement) when changing browser-agent behavior.
- Keep SSE for one-way realtime delivery; add WebSockets only for measured
  bidirectional needs.
- Treat existing Go-rendered pages as migration source only. Do not add or extend
  Go page handlers, templates, UI assets, or HTMX behavior.
- Build new browser UI in the separate TanStack Start SSR service with React,
  shadcn/ui, and Vercel UI SDK, not Vercel AI SDK. For AI work, follow the
  scoped architecture and safeguards in [ADR 0029](docs/decisions/0029-ai-integration-amendment-proposed.md).
- Do not add an ORM, DI container, broker, cache, protocol, or additional backend
  service until its trigger in `docs/capabilities.md` is accepted.
- Pass workspace scope explicitly. Deny authorization by default in shared
  application policy, never only in a handler.

## Change obligations

- Use `make fast-check` by default; use `make full-check` for release-level checks.
  Hosted CI selects automatic path tiers from changed files; no labels are required.
- For test design, test removal, or CI changes, follow
  [test and CI practices](docs/development.md#test-and-ci-practices).
- Before opening a PR, run `make pre-pr` on a clean committed tree; it defaults to
  the fast checks, and `make full-check` covers the full local pre-PR set.
  When the workspace `pr-checks` skill is available, use it to watch and diagnose
  PR checks; otherwise use `gh pr checks` and `gh run view <run-id> --log-failed`
  (see [development](docs/development.md#pull-requests-and-merge-guidance) and
  [diagnose CI failures](docs/development.md#diagnose-ci-failures)).
- Start a PR body from `.github/pull_request_template.md`. Validate a browser UX
  record with `node scripts/check-current-pr-ux-review.mjs --local --json` when the
  PR has a browser UX record or changes UX paths; the automatic UX tier and release
  gate require it. PRs without UX-path changes do not require UX evidence after
  every push.
- Changes to `frontend/src/server` with a starter counterpart must sync `internal/scaffold/starter/base/frontend/` in the same commit (grep the twin for changed literals).
- After editing `internal/scaffold/**/*.tmpl`, run `make scaffold-smoke`; its generated
  frontend build catches template syntax errors. `make lint` also runs the fast
  `scripts/check-scaffold-frontend-syntax.mjs` generated-TSX check.

- For every module, follow [interaction design](docs/interaction-design.md) even
  without local skills. Choose inline edits, contextual menus, task panels,
  guided steps, confirmations or full pages by outcome. Never map each action
  to a tab. Preserve permissions, capabilities, recovery and return paths.
- Before adding a browser control, check the [navigation patterns](docs/design-language.md#navigation-patterns)
  and [failure cases](docs/interaction-design.md#regression-cases-for-shared-controls).
  Find the shared owner and test a second consumer when changing shared behavior.
  Keep reusable decisions in the relevant standard and regression tests in the suite.
  Keep task logs and review evidence in the PR or linked artifacts.
- For new browser journeys or meaningful interaction or visual changes, follow
  [UX review](docs/ux-review.md) and the `ux-workflow` skill. Deep rendered-browser
  evidence gates UX-path PRs and releases; missing evidence blocks that gate,
  and automated checks alone do not establish usability.
- For browser work, exercise the TanStack frontend against the Go service using
  `node scripts/table-browser-fixture.mjs` and its printed origin. Keep synthetic
  fixtures out of production. Stage editor or engagement settings changes must run
  `make browser-regression`; `frontend/ssr-regression.test.mjs` covers the
  stage editor.

- When working in parallel agent worktrees or swarms, do not edit CHANGELOG.md
  directly on feature branches; changelog updates are aggregated at release or
  PR merge time.
- Never log or commit credentials, authorization headers, session values,
  invitation values, connection strings, or signed URLs.
- Record an approved deviation under `docs/decisions/exceptions/` before
  violating an invariant. Expired exceptions are non-conforming.
- Write approval text in an exception record only when the user tells you to
  approve it in the current conversation. Never edit an existing approval line
  on your own.

Keep this root contract short. Add nested `AGENTS.md` files only when a subtree
has genuinely different rules.

## Agent skills

### Vercel UI SDK

Before using ui-sdk (`@ui-sdk/react`/`@ui-sdk/core`, pinned in `frontend/package.json`), follow the `ui-sdk` skill if it is installed, and read `frontend/node_modules/@ui-sdk/react/docs/llms.txt`. To build a new component, also search `frontend/node_modules/@ui-sdk/react/docs/core.md` by heading, and read `rendering.md` next to it.

### Domain docs

Single-context: `GLOSSARY.md` at root (created lazily) and ADRs in `docs/decisions/`. See `docs/agents/domain.md`.
