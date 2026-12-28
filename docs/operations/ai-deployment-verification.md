# AI deployment verification harness and runbook

This runbook describes the operator-run verification harness for the optional
AI assistant capability. It prepares and collects the non-secret evidence
required by DCS-504 and produces a checklist with `pass`, `fail`,
`unavailable`, and `limited` statuses plus next steps.

The harness does **not** accept release evidence, does **not** open the
real-user AI activation gate, and is not a substitute for the owner verifying
the deployed environment. `AI_ACTIVATION_VERIFIED` stays `false` (or unset) and
real-user AI stays disabled until the owner reviews the evidence and accepts
the release gate in DCS-504.

## What the harness checks

`cmd/assistant-verify` reports:

- actual non-secret versions, topology, and configuration for the app,
  assistant worker, Temporal server, Temporal schema tool, Temporal Go SDK, and
  application database;
- whether the real-user activation gate is closed, and whether an
  AI-disabled deployment remains healthy and usable;
- Temporal namespace separation and Temporal persistence database separation;
- restore-time deletion replay gate and pending deletion state;
- provider review items for OpenAI agreement, account, region, data handling,
  retention, model access, pricing, spending controls, and user notice;
- backup/restore, retention/deletion/tombstone replay, restart and
  ambiguous-outcome reconciliation, actor-bound service authentication,
  authorization, isolation, approval/grant revocation, and budget controls;
- disposable synthetic provider and browser smoke checks.

The report distinguishes **configured**, **verified**, and **enabled**:
`configured` means the required worker/Temporal settings are present,
`verified` is always `false` because the harness never accepts release
evidence, and `enabled` reflects the installation activation gate.

## Command

Run from a source checkout of the deployed version:

```sh
go run ./cmd/assistant-verify -format markdown
```

Default invocation is non-secret, offline, read-only, and makes no network,
database, Temporal, or provider calls. It produces a complete checklist with
`unavailable`/`limited` statuses and next steps for checks that were not
observed.

Flags:

| Flag | Default | Effect |
|---|---|---|
| `-format` | `json` | Output `json` or `markdown`. |
| `-output` | stdout | Write the non-secret report to a file with mode `0600`. |
| `-live` | `false` | Explicit opt-in to read-only live probes: app/worker health, Temporal `GetSystemInfo`/`DescribeNamespace`, application database version/schema/recovery state, and schema tool `--version`. |
| `-provider-smoke` | `false` | Explicit opt-in to one short synthetic OpenAI Responses API request. Requires a separate disposable project confirmation and key. |
| `-timeout` | `10s` | Per-probe timeout. |

Exit status is `0` when the report is generated without `fail` checks, `1`
when any check fails (the report is still written), and `2` for usage errors.
`unavailable` and `limited` checks do not fail the command; they remain visible
for the owner to complete or record as gaps.

Every report contains `releaseEvidenceAccepted: false` and an
`activationGateAction` stating that the harness never opens the gate. The
report is redacted before rendering: secrets, tokens, connection strings,
signed URLs, and provider keys are removed or replaced with `[REDACTED]`.

## Operator-supplied non-secret values

Use environment variables from the deployment or non-secret operator values.
Never pass secrets on command lines or place them in repository files.

| Variable | Purpose |
|---|---|
| `AI_VERIFY_APP_URL` | App origin for read-only `/health/live` and `/health/ready` probes. |
| `AI_VERIFY_APP_VERSION` | Deployed app version/revision (from image/release metadata), declared if not live-observable. |
| `AI_VERIFY_WORKER_VERSION` | Deployed assistant worker version/revision. |
| `AI_VERIFY_TEMPORAL_VERSION` | Deployed Temporal server version when not observed live. |
| `AI_VERIFY_TEMPORAL_SCHEMA_VERSION` | Deployed Temporal schema tool version when not observed live. |
| `AI_VERIFY_TEMPORAL_DATABASE_NAME` | Non-secret Temporal PostgreSQL database name for the separation check. |
| `AI_VERIFY_APP_DATABASE_VERSION` | Application database engine version when not observed live. |
| `AI_VERIFY_TEMPORAL_SCHEMA_BIN` | Optional path to `temporal-schema` or `temporal` used by the schema-tool version probe. |
| `AI_VERIFY_PROVIDER_MODEL` | Approved OpenAI model identifier for the explicit provider smoke check. |
| `AI_VERIFY_PROVIDER_DISPOSABLE_PROJECT` | Must be `true` before `-provider-smoke` runs; attests the key belongs to a separate disposable OpenAI project. |
| `AI_VERIFY_PROVIDER_API_KEY` | Secret key for the explicit provider smoke only. Never write it to the report, ticket, shell history, or repository. Delete or rotate the disposable key after verification. |

Existing deployment variables used by the AI capability (`AI_ACTIVATION_VERIFIED`,
`AI_RESTORE_REPLAY_REQUIRED`, `AI_RESTORE_REPLAY_TOKEN`, `ENCRYPTION_KEY`,
`DATABASE_DRIVER`, `SQLITE_PATH` or `DATABASE_URL`, `ASSISTANT_WORKER_URL`,
`ASSISTANT_WORKER_SERVICE_CREDENTIAL`, `TEMPORAL_ADDRESS`, `TEMPORAL_NAMESPACE`,
`TEMPORAL_TASK_QUEUE`) are read for configuration and probes. Their values are
redacted; only non-secret booleans, driver, and non-secret topology names are
reported.

## Runbook

### 1. Prepare and verify the AI-disabled deployment

1. Confirm `AI_ACTIVATION_VERIFIED` is unset or `false`. Never enable it to run
   checks.
2. Run the default offline checklist:

   ```sh
   go run ./cmd/assistant-verify -format markdown -output ai-verify-checklist.md
   ```

3. Verify the ordinary app with AI worker/Temporal variables unset:
   set `AI_VERIFY_APP_URL` and run:

   ```sh
   AI_VERIFY_APP_URL=https://app.example.com \
     go run ./cmd/assistant-verify -live -format markdown
   ```

   The `ai.activation-gate-closed` and `ai.disabled-deployment-usable` checks
   should pass, and the report must show `releaseEvidenceAccepted: false` and
   `enabled: false`.

4. Run a disposable synthetic browser smoke against the deployed frontend. Use
   invented credentials and workspace data, and do not use production data.
   Install frontend dependencies and a browser as described in the
   [accessibility setup](../design/accessibility.md#automated-checks). Set `A11Y_PASSWORD`
   through a secret-injection mechanism, then run from the repository root:

   ```sh
   A11Y_BASE_URL=https://app.example.com \
   A11Y_EMAIL=disposable-owner@example.test \
   A11Y_LOCALE=en \
     node frontend/accessibility-smoke.mjs
   ```

   Exercise ordinary sign-in, workspace navigation, records, and account flows
   to confirm the optional AI capability is absent or inert and does not block
   ordinary use. Record the command, date, and outcome without credentials.

### 2. Deploy the verification stack

Use a disposable workspace, a separate OpenAI project, and a separate Temporal
namespace. Do not reuse production data or provider credentials.

- Deploy `cmd/assistant-worker` separately from the app on private networking.
- Deploy Temporal Server separately with a dedicated schema tool and its own
  PostgreSQL database and credentials. A shared PostgreSQL installation is
  allowed only with separate databases, schemas, and credentials. An app using
  SQLite still needs Temporal PostgreSQL.
- Configure a dedicated non-default `TEMPORAL_NAMESPACE` for verification and
  `TEMPORAL_TASK_QUEUE` matching the worker.
- Configure a dedicated `ASSISTANT_WORKER_SERVICE_CREDENTIAL` in the deployment
  secret store. Never record it.
- Keep `AI_ACTIVATION_VERIFIED=false` for real users. Saving a workspace
  preference while the gate is closed must not send a real-user model request.

### 3. Collect versions, topology, and configuration

Run the live report with explicit operator opt-in. Live probes are read-only and
use only the configured deployment values. The database probe reads engine
version, migration head, and assistant recovery state; it does not create or
migrate the database.

```sh
AI_VERIFY_APP_URL=https://app.example.com \
AI_VERIFY_APP_VERSION='<image version/revision>' \
ASSISTANT_WORKER_URL=http://worker.internal:8090 \
AI_VERIFY_WORKER_VERSION='<worker image version/revision>' \
TEMPORAL_ADDRESS=temporal.internal:7233 \
TEMPORAL_NAMESPACE=ai-verify \
AI_VERIFY_TEMPORAL_DATABASE_NAME=temporal_ai \
AI_VERIFY_TEMPORAL_SCHEMA_VERSION='<matching schema tool version>' \
DATABASE_DRIVER=postgres \
DATABASE_URL='<from secret store>' \
  go run ./cmd/assistant-verify -live -format markdown -output ai-verify-report.md
```

For SQLite use `DATABASE_DRIVER=sqlite` and `SQLITE_PATH=<path>`; the harness
checks that the file exists and does not create it. For PostgreSQL, keep
`DATABASE_URL` in the environment or secret-injection mechanism; do not place
it in shell history or evidence.

Record the actual pinned versions and topology in DCS-504 evidence:

- app version/commit;
- assistant worker version/commit;
- Temporal Server version observed from `GetSystemInfo`;
- matching Temporal schema tool version observed from `--version`;
- Temporal Go SDK version; confirm the deployed worker uses the same pinned
  version;
- application database engine version and schema migration head;
- Temporal namespace name, observed state/retention, and confirmation that it is
  dedicated to verification;
- Temporal PostgreSQL database name and confirmation of separate databases,
  schemas, and credentials;
- any failed or unavailable checks, with the exact reason. Do not convert an
  unavailable check into a pass.

The harness cannot observe the Temporal persistence database name through the
Temporal API; the database-separation check is operator-declared configuration
and remains `limited` until confirmed in deployment configuration. A schema
tool version is observed only when the binary is installed in `PATH` on the
machine running the harness.

### 4. OpenAI account and provider review

Complete these checks from the actual account, contract, and approved privacy
materials. Do not paste API keys, credentials, or contract secrets into DCS-504
or the repository.

- **Agreement/terms:** review the signed OpenAI agreement and data-processing
  terms for the account; record non-secret organization/account identifiers and
  review date.
- **Account configuration:** confirm account ownership, billing owner, project
  separation, member access, and use of a disposable project for verification.
- **Region/data residency:** confirm the actual processing region/data-residency
  setting and record the approved region.
- **Data handling:** confirm the app uses Responses API foreground streaming
  with `store: false` and no hosted shell, remote MCP, file uploads, web search,
  or background mode. Allowed data is user-entered prompts and minimum
  necessary authorized text fields after owner opt-in; never credentials,
  authentication secrets, raw files, hidden fields, or unapproved regulated
  data classes.
- **Retention:** `store: false` is not zero retention. OpenAI default
  abuse-monitoring retention may be up to 30 days and has endpoint-specific
  exceptions. Zero Data Retention or Modified Abuse Monitoring requires
  separate account entitlement approval; make no zero-retention claim without
  that evidence. Record provider-log and backup-retention limits.
- **Model access and pricing:** record the approved workspace model allowlist,
  reasoning capabilities, input/output limits, and current prices for each
  model. Fail closed when a bound or price is unknown.
- **Spending controls:** configure project-level OpenAI budget/rate limits as a
  second boundary, alongside workspace USD 50 and user USD 10 monthly caps
  (configurable down, UTC calendar month reset), 20 requests/user/minute, 100
  requests/workspace/minute, and 4,096 output tokens per request. Record the
  residual risk of delayed or unknown provider billing.
- **User notice:** review the customer-facing notice covering OpenAI
  processing, data classes, retention, region, workspace budget limits, private
  conversations, and that personal API keys are out of scope.

Model access can be observed with one explicit synthetic provider request. This
makes a billable provider call, so it must only be run with a separate
disposable project and explicit confirmation; it never runs by default or in
CI:

```sh
AI_VERIFY_PROVIDER_DISPOSABLE_PROJECT=true \
AI_VERIFY_PROVIDER_MODEL='<approved model>' \
AI_VERIFY_PROVIDER_API_KEY='<disposable project key from secret store>' \
  go run ./cmd/assistant-verify -provider-smoke -format markdown
```

The harness sends one short synthetic prompt, never prints the key or response
content, and reports only whether the request completed and the stop reason.
It does not verify agreement, retention, pricing, or workspace budgets. Delete
or rotate the disposable project key after the check.

### 5. Application and Temporal backup, restore, retention, deletion, and reconciliation

The harness does not execute backups or restores. Run these operator checks
with disposable copies and record non-secret results, timestamps, and gaps.

1. **Application encrypted backup/restore:** follow
   [operations](operations.md#backup-and-restore). Create a backup with
   `cmd/dbtool backup`, verify its SHA-256 manifest and age, restore into an
   isolated empty SQLite file or PostgreSQL database with `cmd/dbtool restore`,
   confirm migration history and readiness, and confirm encrypted storage at
   rest. Never restore over the live database.
2. **Temporal persistence backup/restore:** back up the Temporal PostgreSQL
   database with the matching schema tool version, verify encryption and
   retention, restore into an isolated database, and confirm namespace/workflow
   history recovery. Record the actual Temporal server, schema tool, and
   PostgreSQL versions.
3. **Retention/deletion/tombstones/no-revival:** with disposable workspace data,
   exercise 90-day inactivity expiry, user deletion, membership removal, and
   workspace deletion. Confirm pending approvals cancel, active runs request
   cancellation, content is removed only after a known terminal state and known
   billable outcome, and `deletion_pending` remains visible while uncertain.
   Export the operator tombstone journal and replay it after restoring an old
   backup:

   ```sh
   go run ./cmd/assistant-maintenance export-tombstones -file <journal>
   AI_RESTORE_REPLAY_REQUIRED=true AI_RESTORE_REPLAY_TOKEN='<fresh token>' \
     go run ./cmd/assistant-maintenance replay-tombstones \
       -file <journal> -token "$AI_RESTORE_REPLAY_TOKEN"
   ```

   Confirm deleted conversations do not revive, replay is idempotent, and an
   unproven or wrong token keeps AI disabled with `restore_replay_required`.
4. **Restart and ambiguous outcomes:** run focused deterministic tests:

   ```sh
   go test ./internal/assistant/... ./internal/workspaceai/... ./internal/uiapi/...
   ```

   In the deployed environment with disposable data, restart the assistant
   worker and Temporal during an in-flight run. Confirm persisted state
   reconnects, ambiguous dispatch/provider outcomes remain `outcome_unknown`
   with reserved budget held (no blind retry), and reconciliation either proves
   the outcome or keeps it held.

The harness's `recovery.restore-replay-gate` check observes current recovery
state via a read-only database query when `-live` is supplied; a pending
deletion or unresolved replay is reported as `limited` or `fail`, never pass.

### 6. Security, authorization, and budget checks

Run the focused tests and exercise the deployed private boundary with
disposable workspaces and users:

```sh
go test ./internal/assistant/... ./internal/workspaceai/... ./internal/uiapi/...
```

Verify in the deployed environment:

- the worker authenticates with the dedicated service credential; the backend
  issues scoped actor/workspace/run delegations with expiry, same-session
  renewal, revocation, replay protection, and audit; a caller-supplied identity
  alone is rejected;
- current membership, role permissions, AI enablement, model/tool policy, and
  record state are rechecked on protected operations and tool dispatch;
- cross-workspace reads, writes, and reference resolution are denied and do not
  disclose foreign records;
- Require approval is the default; approvals bind actor, workspace, operation,
  exact arguments, and preconditions; changed effects require fresh approval;
  revoking AI access, membership, role, Auto/Unrestricted grants, or stopping a
  run cancels pending approvals without revival;
- workspace and per-user budgets, request limits, fail-closed pricing,
  serializable reservations, reconciliation, and held unknown/overage charges
  behave as documented. Do not run real-money tests or enable unrestricted
  exceptions.

No ADR 0030 action exception is enabled; destructive operations keep mandatory
human approval and require independent security and recovery approval before
any exception. Record any proposed exception with the
[standards exception template](../decisions/exceptions/README.md); an unsigned or
expired record authorizes nothing.

### 7. Disposable synthetic browser smoke

Run the accessibility smoke command from step 1 with disposable credentials.
With a disposable workspace, also verify in the deployed browser: open/close the
assistant panel, navigate while keeping conversation and draft, record/list
references resolve against current authorization, approval flow, reconnect to a
run, conversation history and deletion, owner settings, keyboard/focus behavior,
and honest unavailable/error states. Do not use production data or capture
credentials or session values. Capture only inspected synthetic evidence.

For DCS-505 itself, no UI changed: this harness is a backend CLI and runbook, so
rendered UX review is not required for the harness change itself. DCS-504's
deployed browser verification remains required before the release gate is
accepted.

## Recording evidence and limitations

Write the non-secret report and a short dated summary to DCS-504 (or attach the
report where the owner keeps evidence). Include:

- report schema/commit, date, format, and whether `-live`/`-provider-smoke` was
  used;
- actual versions/topology/config values observed or declared, with source;
- each check status and observed result, including every `fail`, `unavailable`,
  and `limited` item and its next step;
- provider, backup/restore, security, and browser evidence fields with no
  secrets;
- explicit gaps and failed checks.

Never record credentials, tokens, connection strings, signed URLs, provider
keys, or customer data. Never edit `AI_ACTIVATION_VERIFIED` to `true` as part of
recording evidence: the owner accepts DCS-504 evidence separately and keeps
real-user AI disabled if authoritative state, provider agreement, recovery
evidence, or the activation gate is uncertain. The harness itself never
accepts release evidence.

Harness limitations:

- live probes are read-only observations of health, Temporal version/namespace,
  database engine/schema/recovery state, and schema tool version; they do not
  exercise application mutations or prove provider/storage guarantees;
- provider agreement, account, region, retention, pricing, spending-control,
  and user-notice items require operator review; only one synthetic model
  access smoke can be observed;
- backup/restore encryption, retention/deletion, tombstone replay, restart,
  ambiguous-outcome reconciliation, authorization, isolation, approval,
  revocation, and budgets require the operator-run procedures above;
- no real OpenAI, Temporal, PostgreSQL, or network calls run in default
  invocation, CI, or automated harness tests; deterministic tests use fake
  fixtures only.

## Automated harness tests

```sh
go test ./internal/assistant/verify ./cmd/assistant-verify -count=1
```

The tests use fake environment values, fake clock, fake HTTP transports, and
injected Temporal/database/provider probes. They cover parsing, status
classification, activation-gate failure, provider opt-in guards, redaction of
credentials/tokens/connection strings/signed URLs, version parsing, and
rendered report guarantees without real services or network access.
