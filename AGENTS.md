# Agent contract

Check `git status` and preserve unrelated work. Use the [task index](docs/README.md)
to open the relevant contract and skill. Trace callers and tests before editing.
Implemented contracts, migrations and accepted [decisions](docs/decisions/README.md)
take precedence over skills. Review against [coding standards](docs/development/standards.md).

For known strings, use a package-scoped text search. If semantic search reports
`ranking budget expired` or a provider usage limit, switch to `git grep` or
`rg` in the relevant package instead of retrying the failed service. Use the
language server for symbol references.

## Boundaries

- Follow [architecture](docs/architecture/architecture.md). Pass workspace scope explicitly.
  Deny by default in shared policy. Never log or commit credentials, authorization
  headers, session or invitation values, connection strings or signed URLs.
- MCP tools never access SQL or run arbitrary shell commands. Use SSE for
  one-way updates. Require measured bidirectional needs for WebSockets.
  Require an accepted [capability trigger](docs/template/capabilities.md) before adding
  an ORM, DI container, broker, cache, protocol or backend service.
- Build browser UI in TanStack Start SSR with React, shadcn/ui and Vercel UI SDK
  (not Vercel AI SDK). Go pages and HTMX are migration sources only.
  Follow [ADR 0021](docs/decisions/0021-tanstack-start-frontend.md) and the
  [private UI API](docs/contracts/private-ui-api.md). For AI follow
  [ADR 0029](docs/decisions/0029-ai-integration-amendment-proposed.md).
- Record approved [exceptions](docs/decisions/exceptions/README.md) before
  deviating. Expired exceptions fail. Only record approval explicitly granted
  this conversation. Never edit existing approval lines on your own.

## Change triggers

- Browser journeys: follow [interaction design](docs/design/interaction.md#choose-by-task)
  and use the [isolated fixture](docs/development/development.md#change-workflow).
  Keep synthetic fixtures out of production.
  For shared controls check [navigation](docs/design/visual-language.md#navigation-patterns)
  and test a second consumer. For meaningful changes use `ux-workflow` and
  [UX review](docs/design/review.md). For UI SDK work use `ui-sdk` and its
  [installed documentation](docs/design/ui-sdk.md#sources-and-version-pin).
- Frontend server changes: sync starter counterparts in the same commit.
  After scaffold template edits run `make scaffold-smoke`.
- Tests and CI: follow [test practices](docs/development/development.md#test-and-ci-practices).
  Run `make fast-check` by default, `make full-check` for releases.
  Give each shared check one owner. Start long checks in the background once
  their inputs settle. Continue independent work, then wait for the result
  before reporting success. If inputs change, rerun the affected checks.
- PRs: run `make pre-pr` on a clean commit. Use the [PR template](.github/pull_request_template.md)
  and [merge guidance](docs/development/development.md#pull-requests-and-merge-guidance).
  Validate UX records locally for UX-path changes or when a record is present.
  In parallel worktrees leave CHANGELOG.md to merge or release aggregation.

## Worktree lookup

For branch and checkout paths, use `git worktree list --porcelain` instead
of computing status for every worktree. Run `git status --short --branch`
in the selected checkout before editing. Use the full Worktrunk listing
when you need its conflict or merge checks.
