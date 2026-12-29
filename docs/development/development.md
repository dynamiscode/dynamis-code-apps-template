# Development

## Setup

```sh
make setup
set -a; . ./.env; set +a
go run ./cmd/server
```

Running `make setup` configures `.githooks` and installs dependencies. Refresh only the hook path with `make setup-hooks`. The hooks check Go formatting, conflict markers, and staged migration ordering on commit, reject AI attribution trailers in commit messages, and run path-aware pre-push checks except for known documentation-only updates. `make lint` tests the commit-message hook.

Use `make fast-check` as the default local verification. It runs `ci-policy-check`, `lint` (formatting, vet, doc links, migration-history guard, scaffold preflight/syntax, frontend typecheck/build, and repository guards), `fast-tests` (frontend unit tests and focused script tests), `test-go`, `build`, and `deps-check`. It does not run `npm ci`, Playwright, Docker/PostgreSQL, browser smoke, Storybook, scaffold smoke, race tests, or downloaded workflow/security tools; run `make frontend-deps` once before it if `frontend/node_modules` is missing.

Use `make full-check` for release-level local verification. It is a superset of `fast-check` and adds `frontend-deps`, `test-unit`, `race`, `workflow-check`, `generate-check`, `secret-check`, and `scaffold-smoke`. `make verify` remains the full verification target used by `sh scripts/verify-commit.sh HEAD`, and `make ci-local` remains an optional heavyweight local target. Hosted CI selects automatic path tiers from changed files: Go changes run Go/race/PostgreSQL/vulnerability/CodeQL/fuzz checks; scaffold changes run scaffold/storybook smoke; browser/UX changes run browser smoke/regression, accessibility, and UX review; container inputs run container/SBOM; workflow/script changes run secrets/workflow checks. Docs-only PRs run documentation checks only. No labels are required.

Run `make pre-pr` on a clean commit. The default gate stops on generated-file drift before building the frontend. Fix the reported mirror and rerun. After parity passes, the gate reports failures across the remaining targets. Changes to HEAD or the working tree invalidate the result. Use `PR_BODY_FILE=/tmp/pr-body.md make pre-pr` to check the PR record in the same run. Hosted CI and applicable rendered UX review still apply.
`make setup` also enables git rerere for this repo (`rerere.enabled`), which records conflict resolutions and replays them when the same conflict recurs, such as when rebasing stacked branches.

Use Go 1.26 or newer; the module records the development toolchain. Run
`make test-postgres` for identity, files, and scheduling tests against fresh
databases in a disposable container using CI's pinned PostgreSQL 18 image. Docker
is required. The container binds only to localhost, stores data in temporary
memory, and is removed on exit.

For affected packages, pass whitespace-separated local Go package paths:

```sh
make test-postgres POSTGRES_PACKAGES='./internal/currency ./internal/catalog/... ./internal/transactions'
```

Paths must start with `./`, refer to existing directories, and may end in
`/...`. The selected packages run serially with caching disabled against the
disposable container, not an existing `POSTGRES_TEST_URL`. All their tests run,
including tests that use PostgreSQL.

To run only the migration tests, pass a Go test name pattern:

```sh
make test-postgres POSTGRES_PACKAGES=./internal/platform/database \
  POSTGRES_TEST_RUN='Test(IdentifiedMigration|Migration|PostgresIdentifiedMigration)'
```

`POSTGRES_TEST_RUN` requires `POSTGRES_PACKAGES` and is passed as one `go test
-run` argument. The script requires Node.js to bound Docker commands. It waits
up to 60 seconds for readiness, prints container logs on failure, and removes
only the container it started. Run `make test-postgres-routing` and
`sh scripts/test-postgres-workflow.sh` for the offline argument-routing, failure,
and cleanup checks.

If Docker is unavailable, use the pull request's `postgres` CI job. Inspect its
test results and confirm the required PostgreSQL migration tests ran rather than
skipped; a skipped test is not a pass.

To compare two baseline snapshots, run:

```sh
bash scripts/compare-baselines.sh command [args...] -- command [args...]
```

Both commands must succeed and emit nonempty standard output. The script
compares their output byte for byte.

For manual Go test commands, set `POSTGRES_TEST_URL` to an isolated PostgreSQL
database (for example,
`postgres://postgres@127.0.0.1:5432/dynamis_code_test?sslmode=disable`).
Never point tests at a database containing data to keep.

The object-storage conformance suite in `internal/files` always runs against an
in-process S3-compatible endpoint. Set `S3_CONFORMANCE_ENDPOINT` and
`S3_CONFORMANCE_BUCKET` to run the same suite against a real endpoint. Provide
both neutral credentials `STORAGE_S3_ACCESS_KEY_ID` and
`STORAGE_S3_SECRET_ACCESS_KEY`; a partial pair is rejected. Leaving both unset
uses the AWS SDK workload/role credential chain (shared config or assigned
role). Never echo or commit credentials. Prefer HTTPS endpoints; loopback HTTP is allowed for local
development, while other HTTP endpoints need
`STORAGE_S3_ALLOW_INSECURE_HTTP=true` and expose credentials and presigned URLs.
Presigned GET URLs point at the configured endpoint, so a browser must be able
to reach it. The suite covers an object larger than 16 MiB that generic
S3-compatible endpoints reject when uploads carry unsolicited flexible checksum
encodings. Real-provider verification (for example MinIO or Railway) is still
required before enabling `STORAGE_S3_CONFIRMED_PUT_SEMANTICS` or
`STORAGE_S3_VERSIONED_SNAPSHOTS`; in-process coverage does not replace it. See
[deployment](../operations/deployment.md#cloudflare-r2-object-storage).

## Change workflow

1. Read `AGENTS.md`, inspect `git status`, and follow the route in
   [docs/README.md](../README.md).
2. Trace the affected use case, policy, repository, adapters, contracts, and
   tests. Keep workspace scope explicit.
3. Make one bounded change. Update OpenAPI, migrations, behavior docs, and
   capability evidence only when affected. Changelog timing follows the
   change obligations in [AGENTS.md](../../AGENTS.md).
4. Run `make change-check` during iteration. It selects checks for changed files
   relative to the merge base with `origin/main` and includes staged, unstaged,
   and untracked files. Documentation selects `doc-links` and
   `repo-reference-check`; ordinary Go files run only their package tests;
   frontend changes run frontend typecheck and tests; lockfile changes skip
   container installs and still run frontend checks; unknown paths select
   `make fast-check` as a fallback with a `full-check` hint. For a stacked PR,
   use `make change-check ARGS='--base <base-commit>'` with the actual base
   commit. `make full-check` remains available for release-level coverage.
   Hosted CI remains authoritative.
5. For parallel work, assign one owner to shared builds and browser fixtures.
   Workers run focused checks for their own changes; the owner runs shared
   checks after the related edits settle. For lockfile changes, also verify a
   clean Linux install for each affected app and generated starter.

Browser tests should wait for application-managed focus before sending keyboard input. Treat fixture rendering canceled by a client navigation as a canceled request, not a rendering failure.

For fast frontend unit tests, run `make frontend-test` from the repository root
or `npm test` from `frontend/`. The [frontend package script](../../frontend/package.json)
searches only `frontend/src/` for files matching `*.test.*`, `*.spec.*`,
`*_test.*`, or `*_spec.*` and runs each with Bun. `make test-unit` includes
`make frontend-test`. The SSR regression files and the assistant-notes
integration test are outside that search.

Browser regression checks use the frontend's Playwright installation. Install
Chromium with `cd frontend && npx playwright install chromium`. On a fresh
Linux host, add `--with-deps` to install browser system packages.

From the repository root, use these [Makefile targets](../../Makefile):

- Stage editor or engagement settings changes require `make browser-regression`.
- Run one SSR browser file with `make browser-regression-file FILE=ssr-regression.test.mjs`.
  Pass a filename relative to `frontend/`. These files use Node's test runner
  and the Playwright harness in `frontend/ssr-regression-harness.mjs`:
  `ssr-regression.test.mjs`, `ssr-regression-clients.test.mjs`,
  `ssr-regression-finance.test.mjs`, `ssr-regression-platform.test.mjs`,
  `ssr-reconciliation-safety.test.mjs`, and `ssr-stripe-exceptions.test.mjs`.
- Run the assistant-notes browser integration test on its own with
  `make browser-regression-assistant`. This runs
  `bun test ./assistant-notes.integration.test.mjs` from `frontend/`.
- Run `make browser-regression` for all six SSR files, followed by the Bun
  integration test. CI splits large SSR files by test-name pattern and runs the
  remaining SSR files and assistant-notes integration test as separate
  `browser-regression` shards.

Keep browser journey coverage in these JavaScript tests.

Run `node scripts/table-browser-fixture.mjs --status` to identify the host lock
owner, process, worktree and fixture port. A regression run has no single port.
Reuse an active fixture when appropriate. To restart your own stack, press
Ctrl-C in its terminal, confirm idle status and repeat the launch command.
Startup reclaims a dead process's lock. Leave other owners' stacks alone.

Run `node scripts/table-browser-fixture.mjs` for the default table data.
Add `--money` for a USD 125 overdue receivable, a USD 100 bill with USD 75
remaining, a USD 500 loan with a USD 100 installment and a EUR 60 card balance.
Compare owner and restricted member access. Restart to reset the temporary data.
Use the exact printed origin in a separate browser profile or context to avoid
sharing cookies and storage with another run. The fixture uses a private
temporary database, storage, and Vite cache. Stop it with Ctrl-C to terminate its
services and remove that data. Run `node --test scripts/table-browser-fixture.test.mjs`
for its focused cleanup and isolation checks.

Ordinary features stay vertical: application behavior first, transport
adapters second. Reuse shared authorization, Problem Details, audit,
telemetry, and rendering code. Add no optional capability until its trigger in
[capabilities](../template/capabilities.md) is accepted and recorded in a decision.

Localization changes keep embedded English and Spanish catalogs in exact key
parity, use named interpolation only for trusted catalog messages, preserve
escaped user content, and test browser precedence separately from stable
English REST/CLI/MCP contracts. Add plural support only when the first
count-dependent product message requires it.

New browser journeys and meaningful interaction or visual changes require deep
[rendered UX review](../design/review.md) for the UX-path and release UX gate. PRs
without UX-path changes do not require rendered evidence after every push or
`full-check`; a passing automated check does not substitute for deep review when
that gate runs.

The pre-push hook classifies pushed changes through `scripts/pre-push-gate.mjs`.
Documentation-only pushes skip checks. Frontend changes run the local
`frontend/node_modules/.bin/tsc --noEmit` (run `make frontend-deps` if it is missing; pre-push never downloads tools); API, contract, and generated changes run
`make generate-check`; migration and database changes run
`make migration-history-check migration-history-guard`; scaffold and starter
changes run `make scaffold-preflight-quick`; CI path-filter changes run
`bash scripts/test-ci-paths.sh`. Workflow changes run `make ci-policy-check`
and the UX review workflow test. Ordinary Go, secret-sensitive, and unknown
updates run no path-specific pre-push checks.
New-branch, multi-ref, and default updates run the offline fallback targets
`make migration-history-check migration-history-guard generate-check
scaffold-preflight-quick`; use `make change-check` or `make full-check`
explicitly for broader local checks. Run `make scaffold-smoke` to build and
start the generated Go and frontend services independently.

`node scripts/check-generated-parity.mjs` verifies that
`frontend/src/server/private-ui-schema.d.ts` matches
`api/private-ui-openapi.json`, that the starter private-UI schema and MCP
client fixture copies match their root sources, and that
`api/contract.gen.go` matches `api/openapi.json`. Run it after
`cd frontend && npm ci`; `make test-unit` also runs it. Regenerate with
`cd frontend && npm run generate:private-ui-types` or `go generate ./api`.

For a UX file copied verbatim into the base starter, add its path
relative to `frontend/src` to `scripts/starter-ux-mirrors.txt`. Run
`node scripts/check-generated-parity.mjs` before browser checks. If
either copy is missing or differs, inspect the change in both profiles.
Do not overwrite intentional SDK or capability differences. For
templates and adapters, exercise the same user journey in each profile.

```sh
make scaffold-preflight-quick
make scaffold-frontend-check
make scaffold-smoke
```

`make scaffold-frontend-check` renders the full generated starter and parses its
TypeScript/TSX with the frontend TypeScript compiler, catching malformed template
braces without a full generated-app build. `make lint` runs it after installing
frontend dependencies.

Run `make full-check` or `make verify` for release-level verification. Hosted CI
selects automatic path tiers from changed files. The scaffold smoke check also
verifies that the core-only selection omits optional capability files.

## Component previews

Storybook provides isolated component states for agents and developers. Use
synthetic data in stories and screenshots. Run these commands in `frontend/`
or in the generated starter's `frontend/` directory after installing dependencies:

```sh
npx playwright install chromium
npm run storybook
```

Open `http://127.0.0.1:6006` and select a story. Agents can discover story
IDs from `http://127.0.0.1:6006/index.json`: use entries whose `type` is
`story`. Storybook runs without the application backend.

With Storybook running, use a second terminal in the same frontend directory to
capture a story:

```sh
npm run storybook:screenshot -- components-button--primary /tmp/button.png
```

Replace the story ID and output path as needed. The screenshot captures the
bounding box of the first rendered story element. Sibling roots and portals
outside that box are excluded. To open a dialog and capture its portal, use a
viewport screenshot:

```sh
npm run storybook:screenshot -- components-dialog--default /tmp/dialog.png --viewport --click 'View project details'
```

Inspect screenshots before sharing them. Run `npm run build-storybook` to build
the static preview. Both frontends use the same port, so run one Storybook
server at a time.

With Storybook running, run the interaction and accessibility checks from the
same frontend directory:

```sh
node .storybook/check.mjs
```

The checks cover keyboard, focus, selection, validation, and axe accessibility
rules. Install Chromium and the frontend dependencies first, including
`axe-core`.

CI generates the starter separately and runs `npm ci` for both the template and
the generated starter. The Linux CI matrix starts each Storybook server, waits
for `index.json`, and runs the interaction and visual checks. Visual comparisons
use `mcr.microsoft.com/playwright:v1.66.0-noble@sha256:34fd38488e4367bb217f88795119f8f07eb2822ee8684d7f24d3430945319bbe`
on `linux/amd64`.

To check or update visual baselines, use that same container and platform.
Run `npm ci` inside the container, start Storybook, and run the following from
the frontend directory:

```sh
node .storybook/visual.mjs
node .storybook/visual.mjs --update
```

The first command compares screenshots. The second updates the selective
button, input, and dialog PNG baselines. Update only for an intended visual
change. Inspect each changed PNG before committing it, and review the baseline
changes alongside the component change. Do not generate baselines on macOS;
the visual check rejects them.

An isolated preview does not replace the deep [rendered UX review](../design/review.md)
for UX-path or release gates. There, drive the real application with disposable
data for every required journey, including its interactions, roles, and
responsive states.

## Catalog verification ladder

1. Run `go test ./internal/catalog ./internal/httpapi ./internal/uiapi ./api` for service invariants, authorization, REST, private UI API, and contract behavior.
2. Run `go test ./internal/scaffold ./cmd/scaffold` for capability validation and generated output.
3. Run `make fast-check` during iteration, then `make full-check` or `make verify` for release-level verification.
4. Run PostgreSQL catalog tests in a disposable container: `make test-postgres POSTGRES_PACKAGES=./internal/catalog`.
5. Run browser and accessibility smoke checks when changing catalog forms; record unavailable environments rather than claiming a pass.

## Feature completeness

For every feature, record its shared application behavior, authorization
boundary, and applicable surfaces before implementation. Implement eligible
REST, CLI, MCP, and WebMCP actions by default; record a concrete reason for
each omission. Respect profile boundaries and existing security exclusions.

- browser: routes, templates, CSRF, accessible controls, keyboard operation,
  and JavaScript-enabled interactions; no-JavaScript fallback is not required
  ([ADR 0036](../decisions/0036-javascript-first-interactions.md));
- browser-agent (WebMCP): for eligible page actions, follow the
  [WebMCP contract](../contracts/web.md#webmcp-progressive-enhancement), including its
  security exclusions, visible controls, JavaScript-enabled interaction
  coverage, and tests; no-JavaScript fallback is not required
  ([ADR 0036](../decisions/0036-javascript-first-interactions.md));
- REST/OpenAPI: bearer authorization, generated contract, limits, errors, and
  response redaction;
- CLI/MCP: expose eligible actions in the Agent profile; CLI calls REST and
  MCP calls shared application use cases;
- realtime: only when clients need change delivery, with scope and reconnect
  semantics;
- operations/data: persistence, migrations, export, retention, deletion, and
  recovery when durable data is involved;
- state lifecycle: entities with multi-step lifecycles define typed status enums,
  pure computed `Status(now)` methods, and `ValidateTransition` functions
  matching the [architecture](../architecture/architecture.md#domain-state-machines) pattern.
- async lifecycles: background queues, workers, and webhook deliveries use pure
  outcome evaluators matching the [architecture](../architecture/architecture.md#asynchronous-state-machines)
  pattern.

Mark each omitted surface with a reason in the phase brief or capability
ledger. A feature is complete only when every applicable surface has code,
focused tests, canonical documentation, and linked capability evidence.

## Agent environment and hook resilience

When running coding agents or AI orchestrators (e.g. Antigravity, Orca, Claude Code)
configured with lifecycle hooks (`PreInvocation`, `PreToolUse`, `PostToolUse`),
hook scripts must adhere to strict runtime boundaries:

1. **Non-blocking stdin**: Stdin reading should never wait indefinitely or employ
   long select timeouts. If stdin has no immediate data or EOF, hooks must continue
   immediately.
2. **Sub-second execution**: The agent CLI enforces strict timeouts on tool hooks
   (typically 2-5 seconds). Synchronous hooks that block on network requests or
   heavy computations will be terminated with `signal: killed`, failing tool calls.
3. **Graceful degradation**: Inability to contact telemetry or spooling endpoints
   must fall back cleanly without emitting errors or aborting tool execution.

Verify hook script timing and non-blocking behavior using:
```sh
./scripts/check-agent-hooks.sh /path/to/hook-script
```

## Tool economy and bounded navigation

To protect context windows and prevent output truncation during automated or
agent-assisted development:

- **Path-bounded searches**: Constrain search queries to target packages
  (e.g. `git grep <pattern> internal/<package>/`) rather than root-wide keyword
  dumps that traverse generated schemas, contracts, and HTML templates.
- **Symbol-scoped lookups**: Prefer type or definition lookups (e.g.
  `git grep "type <Name>"`) or LSP workspace symbol queries over generic
  substring matching.
- **Bounded file reads**: Read specific line ranges around relevant symbols
  rather than loading entire multi-thousand-line files unconditionally.

Claude Code entry points: root `CLAUDE.md` imports `AGENTS.md`, and
`.claude/skills` is a relative symlink to `../.agents/skills`, the single source
for every skill. Edit skills in `.agents/skills/` only. The permanent handoff
conformance test fails if the link changes.

## Pull requests and merge guidance

1. Start the pull request description from `.github/pull_request_template.md`.
    Complete the applicable verification fields and any browser UX review fields,
    including a reason for a non-visual exemption when that record applies.
    Include a clear summary, change list, and verification evidence.
    Target `main`. Hosted CI selects automatic path tiers from changed files;
    UX-path changes trigger the deep UX gate. When a browser UX record applies,
    validate it with
    `node scripts/check-current-pr-ux-review.mjs --local --body-file /tmp/pr-body.md`
    and, for a UX-path or release UX gate, rerun
    `node scripts/check-current-pr-ux-review.mjs --local --json` after updating
    the head or body. PRs without UX-path changes do not require UX evidence after every
    push. Before updating a validated review, follow the
    [local UX record validation and update order](../design/review.md#validate-and-update-the-pr-record).
2. Before requesting re-review or merging, reconcile every actionable review
   finding against the latest diff. Recheck fixes against the finding; add and
   run a focused regression check for behavior fixes. State why any finding
   remains unresolved.
3. Watch the current PR checks until they finish. In this workspace, use the
   `pr-checks` skill, which reads required checks from branch protection and
   active rulesets. Without the skill, use `gh pr checks` and
   `gh run watch <run-id> --exit-status`.
   For a stacked PR, use its actual base branch; rerun verification when either
   its head or base changes.
   Use this single watcher as the authority for PR checks. Do not start another
   watcher for the same PR. Cancelled optional duplicate runs are not failures;
   cancelled required checks and missing approving reviews are blockers. For a
   failure, inspect the failed workflow run with `gh run view <run-id> --log-failed`
   or use the `pr-checks` skill diagnostic, then follow the job log commands in
   [Diagnose CI failures](#diagnose-ci-failures).
   A `startup_failure` means Actions could not start a workflow. Check the
   workflow configuration and PR mergeability, then check whether GitHub offers
   a retry for that run. A timeout is inconclusive, not a passing check. Do not close
   and reopen a PR as a routine retry. PR state changes require explicit user
   action.
4. When merging via CLI, enable auto-merge so squashing occurs automatically
   once all required checks succeed:
   ```sh
   gh pr merge <pr-number> --squash --delete-branch --auto
   ```
5. In concurrent worktree workflows, merge conflicts frequently cluster in
   `CHANGELOG.md` under `## Unreleased`. When rebasing or merging `origin/main`,
   preserve all concurrent unreleased entries by keeping both sides of the
   conflict markers, ensuring no entries are dropped or duplicated.
6. Rebase onto `origin/main`, commit the candidate, then run
   `sh scripts/verify-commit.sh HEAD`. This clones the exact commit into a temporary
   directory, runs the existing `make verify` gate, and removes the
   temporary clone. It does not include staged, unstaged, untracked, or ignored
   files. Record the printed commit ID; rerun after any commit change. Use only
   a development environment: checks inherit environment variables and can use
   external services. CI remains authoritative for its additional jobs.

## Diagnose CI failures

For the current branch's pull request, run one scoped diagnostic before
opening a browser. In this workspace, use the `pr-checks` skill. Without it,
inspect `gh pr checks`, `gh pr view --json mergeStateStatus,statusCheckRollup,reviewDecision`,
and `gh run view <run-id> --log-failed`.

The diagnostic classifies failures conservatively:

- `ux_review`: run `node scripts/check-current-pr-ux-review.mjs --local --json`
  and correct the reported record or evidence gap. See
  [browser UX review](../design/review.md).
- `setup`: inspect workflow configuration and the reported setup failure.
- `external`: inspect the reported external check or service.
- `unknown`: inspect the reported check and its logs before choosing a fix.
  Code and test failures remain `unknown` when metadata cannot establish their
  cause.

A cancelled optional duplicate run is not a CI failure; a cancelled required
check or a missing approving review is a blocker. Resolve access or metadata
problems and rerun against the current PR head. A successful diagnostic reports
observed checks only. It does not establish that all required checks passed,
that merge blockers are clear, or that a rendered experience is usable. Verify
current required checks with the PR watcher in
[pull requests and merge guidance](#pull-requests-and-merge-guidance). A browser
is not needed merely to identify a CI failure; meaningful browser journeys and
visual changes still require deep
[rendered UX review](../design/review.md) for the UX-path/release gate.

### Measure CI runner wait

Use GitHub CLI with read access to Actions. Pass the repository, the numeric run
ID from the Actions URL, and the attempt number shown on the run page:

```sh
node scripts/ci-runner-wait.mjs OWNER/REPO RUN_ID ATTEMPT
```

The JSON report lists `changes` and the observed `browser-regression` jobs for
that attempt. Redirect it to a file to keep a snapshot. The command reads
Actions metadata only. It does not add a workflow job.

- `runToJobCreationSeconds` measures from the attempt's `created_at` to the
  job's `created_at`. For a dependent job, this can include the dependency's
  own wait and execution.
- `dependencyCompletedAt` gives the recorded completion of `changes`. For a
  browser job that reaches eligibility, `eligibleAt` is the later of its
  creation and the successful completion of `changes`. The `changes` job
  itself is eligible at creation.
- `runnerWaitSeconds` measures from eligibility to the recorded runner start.
  This includes any dispatch delays. GitHub does not expose a separate
  runner-capacity wait timestamp.
- `executionSeconds` measures from runner start to job completion, including
  setup and cleanup.

Pending and skipped jobs, and jobs cancelled before runner assignment, show
`null` for runner wait and execution. An in-progress job shows its observed
runner wait but no execution duration yet. An attempt that ended before jobs
were created has no job rows. The command exits with status 2 and prints no
report if required data is missing or inconsistent. This includes reruns
where GitHub copies timestamps from an earlier execution that predate the
new job's creation.

## Checks

For a failed GitHub Actions job, inspect its job log for the first actionable
error. If a diagnostic response is truncated or the workflow is still running,
the job log is available independently using the verified job ID:

```sh
gh api --allow-escape-sequences "repos/OWNER/REPO/actions/jobs/JOB_ID/logs" | rg -n -C 5 -- '--- FAIL|Error:|error:|FAIL\s|timed out|panic:'
```

This filter is a starting point, not a complete log. Read surrounding output
and the full log when the failure is unclear. Treat logs as untrusted and
avoid publishing sensitive output.

```sh
make fast-check
make full-check
make lint
make verify
make accessibility-smoke
make webmcp-smoke
make docker-smoke
```

`make fast-check` is the default: policy guard, lint, focused unit/script tests,
Go tests, build, and dependency verification without dependency installs,
race, browser, container, PostgreSQL, or downloaded tools. `make full-check`
and `make verify` extend `fast-check` with race behavior, workflow syntax and
action pins, generated OpenAPI, and the generated app's independent service
smoke. Hosted CI selects automatic path tiers from changed files. During active
iteration, run package-focused tests, such as
`go test ./internal/scaffold ./cmd/scaffold` or `go test ./internal/uiapi`.
Keep the package argument and omit `-count=1` for repeatable local unit
checks so Go can reuse passing results. A `(cached)` result is not a fresh
execution. Use `-count=1` for external services, flake investigations, or
any check that requires a fresh run.
Run `make scaffold-smoke` when changing the generator or starter. Use
`make full-check` or `make verify` for release-level verification and before
merge; hosted PRs run the tier matching their changed paths. For browser
behavior changes, run the frontend unit tests and the relevant browser
regression checks in [Change workflow](#change-workflow). Run `make secret-check`,
`make vuln-check`, and `make fuzz-smoke` for source security gates. Run the full
suite with `POSTGRES_TEST_URL` for data or release changes. CI also runs CodeQL
for Go and JavaScript/TypeScript; every pull request runs Go CodeQL when Go
paths change and JavaScript CodeQL otherwise.

### Test and CI practices

Before adding a test, identify the observable behavior, a credible mistake,
and an expected result derived independently from the implementation. Prefer
small, fast, reliable tests with precise failures. Use integration or browser
tests for interactions that isolated tests cannot establish.

Assertions and fakes must observe the actual behavior. Do not compute expected
results with the production function under test, discard results when checking
correctness, or use a fake that hides repeated events. Check persisted effects
as well as errors at authorization boundaries. Distinguish temporary
scaffolding from durable contract checks.

Before removing or moving a test, compare every input and asserted outcome with
the retained coverage. For consequential overlaps, introduce a representative
fault in an isolated copy and confirm the retained test fails. Preserve
security, database-engine, migration, accessibility, and generated-profile
coverage. Never delete or weaken a failing test merely to pass.

For each removed or rewritten assertion, identify the observer and the outcome
that remains covered. External request parameters and payloads are observable
to the receiving service; preserve their contract without pinning irrelevant
serialization details.

For repository-wide test reviews, keep a temporary file-level inventory with
the assigned reviewer and each file's status: assigned, reviewed, changed, or
unreviewed. Report every unreviewed file and do not claim a complete review
until every in-scope file is accounted for. Keep the inventory out of the
repository unless the task explicitly requests it.

Before changing CI selection, inventory the cases, subtests, build tags,
environment prerequisites, and required checks. Fail rather than silently skip
required CI prerequisites. Keep isolated databases for destructive migration
tests. A race-enabled parent does not automatically race-enable a subprocess.

For CI performance, compare equivalent runs and report wall time separately
from runner time. Measure the critical path and fixture setup before changing
test placement. A test running in two jobs may protect different environments;
preserve each distinct contract while removing repeated work.

### Verification checklist

Pull request CI checks migration history. It rejects changes to migrations at
the merge base and migrations removed or renamed in retained branch commits.
Run `sh scripts/check-migration-history.sh origin/main HEAD` locally. Squashing,
rebasing, or force-pushing can erase the relevant commits, so this check cannot
detect every migration applied from an unreleased branch. Coordinate databases
used during development before changing migration versions.

Prior to PR creation, verify changes with the following checklist:
- Run `make fast-check` (or `make pre-pr` for the clean-tree wrapper) so formatting, policy, lint, focused tests, and builds are caught before pushing.
- Run focused tests for affected Go packages; use `make full-check` or `make verify` for full-suite, race, and generated-app coverage.
- When adding, changing, or removing a mock, example, sample, demo, or fake, update the map in `.agents/skills/setup-generated-app/SKILL.md` and run `make doc-links`.
- Run `make accessibility-smoke`, `make webmcp-smoke`, `make browser-regression`, and `make docker-smoke` when interface or container delivery is affected; hosted CI runs them automatically on matching paths.
- Run security gates (`make secret-check`, `make vuln-check`, `make fuzz-smoke`) and database tests against PostgreSQL when applicable; hosted CI runs them automatically for matching paths.

## Worktree and branch lifecycle

When working in concurrent feature worktrees (e.g. through Herdr or `git worktree`), use absolute paths for worktree and file arguments, and verify the intended repository root with `git rev-parse --show-toplevel` before running repository commands. This repository has no worktree setup script; create and manage worktrees with `git worktree` or your tooling.

1. **Active checkout isolation**: Git prevents deleting a branch that is actively
   checked out in an attached worktree. Running `gh pr merge <pr> --squash --delete-branch`
   deletes the remote branch on GitHub, but purposefully skips local branch deletion
   while the worktree is still attached.
2. **Post-merge worktree cleanup**: To finalize cleanup after merging a PR:
   ```sh
   # Exit the worktree directory back to the root or parent workspace
   cd /path/to/main-repo

   # Remove the worktree and delete the local feature branch
   git worktree remove /path/to/worktree && git branch -d <branch-name>

   # Prune any stale worktree registration metadata
   git worktree prune
   ```

## Add a product feature

Add product behavior as a reviewed vertical change. Update shared use cases,
enabled surfaces, contracts, migrations, tests, navigation, documentation, and
capability evidence together.

Contribution and security-reporting rules live in
[CONTRIBUTING.md](../../CONTRIBUTING.md) and [SECURITY.md](../../SECURITY.md).
