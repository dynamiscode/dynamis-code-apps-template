# Operations

Stripe collection reconciliation requires a stop-the-world upgrade: stop all old writers before applying the migration, and do not restart them afterward. Old binaries can bypass received-amount and hold checks; the database does not enforce a mixed-version writer gate. Inventory each deployment's migration and company-stream history, test the selected profile and any reviewed conversion on restored copies, and follow the migration review procedure before release. Keep unresolved collections on hold; future refund mutations must check the same hold under the same transaction and locking protocol. Restoring a pre-upgrade backup loses subsequent writes; do not roll back to an old writer against an upgraded database.

Catalog revision migration 000056 initializes existing entry revisions to 1 without changing entry data. Follow the stop-the-world upgrade procedure below: old binaries do not increment revisions and must not run alongside the new version. Rolling back to an old binary loses stale-write protection; restore a pre-upgrade backup to remove the schema, losing subsequent writes.

The revision migrations add revisions for currency settings, managed limits, managed features, and catalog prices. Follow the stop-the-world upgrade procedure below. Older application versions can submit unconditional writes and do not protect their own stale forms. Rolling back to an older binary removes that protection; restoring a pre-upgrade backup also loses subsequent writes.

The managed-invitation delivery-status migration records the latest send status. Earlier invitations remain unknown because a recorded failure can belong to an older send attempt. Older application versions cannot maintain the new status; do not run them after the upgrade.

Workspace currency settings are shared by Catalog and Transactions. With no saved settings, USD with two decimal places is the default. Existing currency codes and legacy precision are retained. New transactions require an enabled canonical currency; an edit may keep an unchanged legacy currency, while a currency change requires exact conversion to an enabled canonical destination. Currency settings are included in database backups. Rolling back the schema requires restoring a pre-upgrade backup; restoring loses subsequent writes.

## Health, telemetry, and limits

`/health/live` checks only process life. `/health/ready` performs a database
ping with a 2-second default timeout. Shutdown stops accepting traffic, drains
HTTP work for up to 10 seconds, flushes telemetry, and closes the database.

Logs are structured and correlate `request_id` with the W3C `trace_id`.
Configure an optional OTLP/HTTP base endpoint with
`OTEL_EXPORTER_OTLP_ENDPOINT`; the application sends to `/v1/traces` and
`/v1/metrics`. Empty endpoint keeps instrumentation active without a backend.
Telemetry records no paths, query values, bodies, credentials, or user data.
Slow request phases of at least 500 ms log `slow request phase` with
`request_id`, operation, phase, and duration only. Database statement-level
timing remains unverified: the Railway-managed PostgreSQL verification
instance does not currently expose `pg_stat_statements`. An operator must
enable the extension on the target instance and collect statement statistics
before treating query cost as measured.

Metrics:

- `http.server.request.count` and `http.server.request.duration` by method and status;
- `http.client.request.count` and `http.client.request.duration` by method and status;
- `auth.failure.count` for HTTP 401 responses;
- `database.health.check.count` and `.duration` by health result;
- `realtime.stream.active` and `realtime.stream.rejected.count`;
- `resource.limit.rejected.count` by bounded resource type;
- `background.job.count` by bounded handler kind and result status.

Default limits are 100 concurrent ordinary requests, 120 requests per source
per minute, 10 authentication attempts per source per minute, 1 MiB request
bodies, 100 SSE streams per instance and 5 per user, 10 active sessions per
user, 1,000 export records, and 4 MiB per export payload.
Files default to 16 MiB per object and 1 GiB per workspace. Local storage uses
`data/files`; S3-compatible storage uses the configured private bucket and
prefix. File upload routes apply the object limit separately from the global
HTTP body limit. Downloads use application routes that recheck `files:read`.
S3 presigned download URLs issued by an earlier version remain valid until they
expire or their signing credential or policy is rotated; changing application
permissions does not revoke those URLs. Monitor local filesystem capacity or
object-store quota separately from database capacity. Database backups contain
file metadata, not local object
bytes; back up `STORAGE_LOCAL_PATH` separately when using the local driver.
SQLite uses one database connection; PostgreSQL defaults to four open and two
idle. OIDC calls use a 10-second client timeout. Limits return bounded 409 or
429 errors with remediation or `Retry-After` as applicable.

The application runs one bounded database-backed worker loop per process.
Background jobs are workspace-scoped and use at-least-once delivery. Claims use
a one-minute lease and handlers receive at most five attempts with exponential
retry. A provider can accept a delivery before the worker records success, so
retries can produce duplicates. Metrics and logs contain only handler kind,
status, attempt, and redacted failure category; they never contain payloads,
URLs, secrets, or authorization values.
Queue claims compare UTC RFC3339Nano timestamps in chronological order,
including timestamps already stored before this fix.

Email jobs use workspace mail settings and persist the recipient, subject, and
body in the job payload. A worker crash after delivery can result in a duplicate
email. Settled jobs follow the background-job retention period.

Run retention at least daily:

```sh
go run ./cmd/maintain
```

It removes expired transient records, including invitation return handoffs, old
inactive credentials including SCIM credentials, expired public links, expired
audit history, and stale realtime replay in one transaction, then appends a safe
summary audit event. Invitation paths are redacted in request logs; query values,
bodies, and cookies are not logged.
`AUDIT_RETENTION` defaults to 365 days.
Assistant conversation retention is fixed at 90 days of inactivity (measured
from the last user or assistant activity; a pending approval alone does not
reset the clock) and is not owner-configurable. The assistant worker reconciles
expiry and deletion-pending conversations every minute; operators can run it
explicitly:

```sh
go run ./cmd/assistant-maintenance reconcile
go run ./cmd/assistant-maintenance recovery-state
```

Operators preparing DCS-504 evidence can run the read-only deployment report
`go run ./cmd/assistant-verify -format markdown` (add `-live` only for explicit
read-only deployment probes; see [AI deployment verification](ai-deployment-verification.md)).
The harness never accepts release evidence or enables AI for real users.

On expiry, user deletion, membership removal or workspace deletion, pending
approvals are canceled, active-run cancellation is requested, and a durable
workspace+conversation tombstone/deletion identity is recorded before deletion
starts. Application-database content is removed only after a known
terminal/canceled run state and known outcome/billable state; unavailable
workers/Temporal, partial cancellation, ambiguous external outcomes, held
budget reservations or unknown operations keep the conversation inaccessible
and `deletion_pending` for reconciliation. DCS-489 budget work must keep
reserved/unknown budget state visible to this blocker before releasing quota.
`assistant.conversation.deleted` audit outcomes (`pending`, `success`) and
independent 365-day audit events are retained; audit pruning does not delete
conversations or tombstones.

Backups and provider retention are separate: deleting conversation content
from the active application database does not immediately erase encrypted
database backups, provider logs, or legal-hold copies. Backups follow the
operator's encrypted backup retention; provider-side retention follows the
actual account/contract (for example OpenAI default abuse-monitoring retention
can be up to 30 days, and no zero-retention claim is made without verified
account evidence). Legal holds must be applied by a documented operator
procedure (an isolated encrypted copy and case record) rather than inferred
from user input; the application exposes no legal-hold flag.
Transaction edits produce atomic per-field audit events. Audit metadata omits
old and new `client_id`, `note`, and `description` values, so it cannot reconstruct
those values. Other permitted fields include before and after values; currency
changes also include before and after amounts. Audit events follow this retention.
Engagement stage history is retained separately for the engagement lifetime and
is unaffected by audit pruning; database backups include it.

## Webhook delivery

Webhook delivery uses a database-backed outbox and `webhook.delivery` job
written with each item mutation. The worker claims the job with a lease, sends
signed requests with a 10-second timeout, and retries up to five attempts with
1s, 2s, 4s, and 8s delays. A 2xx response settles a delivery; other responses
and network failures are recorded as redacted categories. Delivery history is
available through the workspace REST endpoint and is retained for 365 days
after settlement. Consumers must deduplicate by `Webhook-Id`.

The queue is intentionally database-backed and bounded. Run PostgreSQL before
multiple application instances; replace it with a shared broker only when
database ownership or measured delivery volume no longer meets the target.

## Backup and restore

Recovery owner: deployment operator. Production targets: hourly backups,
RPO 1 hour, RTO 4 hours, hourly copies retained 24 hours, daily copies retained
30 days, and an isolated restore verification every 30 days. Alert when the
newest successful backup exceeds 1 hour or restore verification exceeds 30
days. Protect backup files and manifests as sensitive data.

SQLite uses `VACUUM INTO` for a consistent snapshot:

```sh
DATABASE_DRIVER=sqlite SQLITE_PATH=data/app.db \
  go run ./cmd/dbtool backup -file backups/app.db
DATABASE_DRIVER=sqlite SQLITE_PATH=data/app.db \
  go run ./cmd/dbtool restore -file backups/app.db \
  -target data/restored.db -max-age 25h
```

Restore refuses an existing target. Verify the restored file, stop the
application, replace the configured database through a recoverable operator
move, then start and check readiness and smoke behavior.

PostgreSQL uses `pg_dump` custom format and `pg_restore`; both tools must match
the server's supported major version. Credentials enter child processes only
through `PG*` environment values, never arguments:

```sh
DATABASE_DRIVER=postgres DATABASE_URL="$DATABASE_URL" \
  go run ./cmd/dbtool backup -file backups/app.dump
DATABASE_DRIVER=postgres DATABASE_URL="$EMPTY_RESTORE_DATABASE_URL" \
  go run ./cmd/dbtool restore -file backups/app.dump -max-age 25h
```

PostgreSQL restore refuses a non-empty public schema. Both paths verify the
SHA-256 manifest, reject corrupt or over-age evidence, restore into isolation,
and verify migration history. A backup is valid only after the isolated
restore test passes.

Database backups do not contain plaintext application secrets. Deployment
secrets (`DATABASE_URL`, OIDC client secret, OTLP headers, TLS keys) remain in
the deployment secret store. Back up that store separately, test recovery,
rotate access, and treat loss of an unrecoverable encryption root as permanent
loss of encrypted data.

### Assistant restore-time deletion replay

Private assistant conversations are restored only after authoritative deletion
tombstones are replayed. Keep the operator tombstone journal (exported by
`go run ./cmd/assistant-maintenance export-tombstones -file <journal>`)
encrypted outside backups and refresh it after deletions. On restore into an
isolated database, set `AI_RESTORE_REPLAY_REQUIRED=true` and a fresh unique
`AI_RESTORE_REPLAY_TOKEN`; before starting the application or assistant worker
run:

```sh
AI_RESTORE_REPLAY_REQUIRED=true AI_RESTORE_REPLAY_TOKEN="$AI_RESTORE_REPLAY_TOKEN" \
  go run ./cmd/assistant-maintenance replay-tombstones \
  -file <journal> -token "$AI_RESTORE_REPLAY_TOKEN"
```

Replay records each workspace+conversation tombstone with the same deletion
identity, immediately hides matched private conversations, cancels approvals,
revokes delegations and reconciles deletion; idempotent retries cannot revive
or duplicate effects. If replay is not run, fails, or uses the wrong token,
the recovered database keeps AI disabled with reason `restore_replay_required`
and exposes unresolved recovery state (`recovery-state`); do not enable AI or
start workers for real users until replay is proven. Pending cancellations or
unknown outcomes remain visible as `deletion_pending` and reconcile later.
actual Temporal/provider versions, encrypted backup retention, delete/restore
and no-revival evidence remain the DCS-504 deployment gate (AI stays disabled
for real users until accepted); these application tests do not certify a
deployment.

The operator-run harness in [AI deployment verification](ai-deployment-verification.md)
prepares the non-secret backup, restore, retention, deletion, tombstone replay,
and reconciliation checklist for DCS-504. It does not execute backups or
restores and does not accept deployment evidence; record observed results and
limitations in DCS-504 without credentials or connection strings.

## Upgrades and alerts

The authorization credential schema changes in this version support fresh
installations only. No migration for existing database data is included; do
not treat the general upgrade procedure below as an in-place migration for
those credentials.

The Transactions branch rewrites unreleased migrations under the
[approved exception](../decisions/exceptions/2026-11-26-transactions-migration-rewrite.md).
The current runner refuses databases with numeric migration history. Before
rebuilding a development database, stop writers, take a consistent backup, and
verify that it can be restored. Rebuilding deletes data; preserve any required
data through a separately reviewed export or conversion. See the
[migration lifecycle](../template/lifecycle.md#recover-from-incompatible-sql-or-divergent-histories).

Migration 000060 adds payment-method display names while retaining existing
method keys and entry links. Use the stop-the-world procedure below; older
binaries do not maintain display names. Rollback requires restoring a verified
pre-upgrade backup and loses later writes.

Migration 000055 adds nullable encrypted public intake tokens and key versions;
existing hash-only links remain valid but cannot be retrieved until rotated.
Configure and back up the encryption keyring before creating or rotating links.
Retain old key versions to retrieve previously encrypted tokens. Older binaries
can read the additive schema but do not maintain encrypted token fields, so do
not use them to rotate or disable links. Restore a pre-upgrade backup to remove
the schema, losing subsequent writes.

With the Catalog profile, migration 000048 adds booking storage. Back up before
upgrading; restore the backup to roll back the schema, losing changes made after
that backup. Booking data is included in database backups, not workspace export.

Migration 000030 permanently deletes all Items, Item realtime events, and public
sharing links. Audit history and unrelated workspace data remain. Before upgrade,
create and verify a backup and stop every application instance. Run the new
version once to apply migrations before restoring traffic. Older binaries cannot
run against the new schema; rollback requires restoring the pre-upgrade backup,
which also discards changes made since that backup.

Workspace, member, invitation, API token, item, webhook, background job, sharing, SCIM,
and MCP OAuth short IDs, the notification key, the MFA passkey key, and the audit event key changed the schema in place. Do not run this version against a
database that applied numbered migrations from an earlier build. The runner
refuses numeric history. Follow the backup and rebuild procedure above, or use a
reviewed conversion if data must be retained. Drain pending webhook deliveries
and jobs before rebuilding, because
they are not carried over. See the [workspace exception](../decisions/exceptions/2026-11-11-workspace-short-id-migration-rewrite.md),
the [webhook and job exception](../decisions/exceptions/2026-11-11-webhook-job-short-id-migration-rewrite.md),
and the [sharing, SCIM, and MCP OAuth exception](../decisions/exceptions/2026-11-11-sharing-scim-oauth-short-id-migration-rewrite.md),
the [notification exception](../decisions/exceptions/2026-11-12-notification-account-token-short-id-migration-rewrite.md),
the [MFA exception](../decisions/exceptions/2026-11-12-mfa-short-id-migration-rewrite.md),
and the [audit event exception](../decisions/exceptions/2026-11-12-audit-event-short-id-migration-rewrite.md).

Item IDs in webhook payloads, workspace exports, and audit metadata are item
short IDs. Earlier versions wrote 32-character hex. Consumers that stored that form must map
or re-key those values before reading events from this version.

Migration 000020 rebuilds the `files` table to integer keys. It is forward-only
and copies existing rows with their object keys, so it is safe to apply to a
database that already has 000016, but it takes a table rebuild, so run it inside
the stop-the-world window below.

Migration 000027 adds only the transient invitation return table and indexes.
Older binaries ignore the additive schema; rolling back interrupts active
handoffs, which expire within ten minutes. Invitation rows remain unchanged.

Upgrades are stop-the-world: create and verify a backup, stop the one SQLite
instance or all PostgreSQL application instances, start one new version to run
forward-only migrations, then check readiness and smoke paths before restoring
traffic. PostgreSQL migrations take a transaction advisory lock. All migration
steps and history writes share one transaction; interruption rolls them back.

For managed workspace upgrades, stop every application instance and background
worker before taking the backup and keep traffic blocked until every serving
binary supports managed workspace enforcement. Verify the database backup by
restoring it to an isolated environment with the intended rollback binary, and
preserve a matching object-store backup and encryption keys. Record the backup
time and deployed binary versions. Start one new binary to migrate, verify
readiness and existing workspace access and controls, then start only compatible
instances before restoring traffic. Keep older servers and tools isolated from
the upgraded database: they do not automatically reject its newer schema, and
can ignore management and lifecycle restrictions. In particular, an older
`dbtool` can open and migrate the upgraded database. Enforce isolation through
deployment controls and database access, not an assumed binary compatibility check.

To roll back, stop all instances and workers and block traffic. Restore the
verified pre-upgrade database and matching object-store backup, then start only
the compatible older binary and verify access before reopening traffic. This
discards later writes and cannot undo external effects such as sent email.
Restoring an older snapshot can revive invitations, sessions, API tokens, and
other credentials that were later revoked or expired; assess and revoke or
rotate affected access before reopening traffic. Do not use a database-only
rollback with mismatched object storage or keys.
Migration 000094 marks existing retained files and unverifiable staging as
accounting-uncertain until reconciliation establishes their usage. Stop all old
file writers as part of the upgrade; older binaries do not enforce this flag.
Do not restore traffic until the new version is running and reconciliation
alerts have been reviewed. Unknown staging or an S3-compatible backend without
provable writer quiescence can keep capacity blocked; do not clear its charge
without independently verified cleanup.
An upload rejected before object storage is contacted can release its
reservation after the owning process confirms its staging data was removed.
If that confirmation is lost in a crash or cleanup fails, the charge remains;
another instance cannot assume it removed staging on the original host.

Migration 000095 coordinates cleanup and retained-object checks across instances.
Scheduled passes inspect at most 16 stale operations, 16 reservations, and four
ready objects. Local ready-object verification uses durable checkpoints and
resumes after interruption; each category reads at most 16 MiB plus an EOF probe.
Confirmed S3 publications use a single renewable, rate-limited full-object
verification across instances. S3 writes are blocked by default. Set
`STORAGE_S3_CONFIRMED_PUT_SEMANTICS=true` only after verifying that successful
PUTs are final and `If-None-Match: *` atomically prevents competing creates for
the configured provider and endpoint. An explicit `STORAGE_S3_ENDPOINT` is
required when enabling this setting; publication proof is bound to that endpoint,
region, bucket, path-style mode, exact object key and writer token.
[Amazon S3 documents these conditional-write guarantees](https://docs.aws.amazon.com/AmazonS3/latest/userguide/conditional-writes.html);
other S3-compatible providers require their own evidence.
The setting is an operator assertion, not an automatic provider test. All
instances must use the same verified value. Stop every instance before changing
it: mixed settings allow an enabled instance to accept writes. Older binaries do
not enforce the marker or this setting; do not roll back to them with managed
file writes enabled. Preserve the database and object-store backup for recovery.

S3 writes and reconciliation also require `STORAGE_S3_VERSIONED_SNAPSHOTS=true`, separately
from the confirmed PUT setting. Set it only after verifying that the configured
provider returns non-null immutable version IDs, honors version-pinned range
reads, and prevents mutation or deletion of confirmed keys throughout
verification and charge transfer. This setting is an operator attestation, not
an automatic provider test. Enable bucket versioning and enforce the necessary
access and retention controls before enabling it. Verify these guarantees for
the exact endpoint and bucket; block incompatible providers rather than
enabling the setting or clearing uncertainty. Stop every instance before
changing the setting and use the same verified value on all instances.

S3 verification checkpoints the hash for the pinned immutable version and
resumes after interruption. A changed or unavailable version remains uncertain;
do not clear uncertainty or lower charges to work around verification failures.

Permanent removal of retained files is owned by DCS-305. Directly deleting a
file record is blocked until an authorized cleanup path can prove removal.

Legacy or ambiguous S3 keys have no writer completion proof and remain blocked.
For those keys, obtain provider evidence that every write and multipart operation
has stopped and identify an immutable object version for each exact key. Contact
the operator responsible for a verified migration of the retained lineage and
charges; a successful GET alone is not sufficient evidence, and operators must
not clear uncertainty manually.
Version-pinned reads or deletion of one version do not fence delayed writes.
Permanent S3 removal additionally requires provider-backed per-key fencing of
all in-flight and future writes, complete deletion of every object version and
delete marker, and authoritative confirmation that none remain. The current
adapter cannot establish that proof.

Migration 000003 declares the nullable item creator that deleting an account
relies on; migration 000009 is an empty placeholder kept for history. Migration 000013 preserves upgrades from
pre-merge SCIM-at-000010 and files-at-000012 histories while adding missing
schemas; migration 000014 applies the Files schema for both histories; migration
000015 applies the MFA schema after the SCIM and Files migrations and records
compatibility for databases that already applied MFA at version 12.
Migration 000039 adds the agreement flag and, with the Files profile, an
optional restricted file reference. It is additive; older binaries ignore it.
Migration 000044 rebuilds action history to permit completed and reopened outcomes,
preserving history IDs and rows, and adds an active-action version column. It
requires the stop-the-world procedure and a verified pre-upgrade backup. The
current service does not yet update the version or create those outcomes.
Binary rollback is safe only when the old binary accepts the new schema.
Otherwise restore the pre-upgrade backup. Future breaking schema work must use
expand-contract or publish its explicit outage and recovery procedure.

This version rewrites applied migrations for user short IDs
([exception](../decisions/exceptions/2026-11-13-users-short-id-migration-rewrite.md)).
A database that applied the earlier versions of those migrations cannot be
upgraded in place. Create a new database instead; existing accounts, sessions,
memberships, and API tokens are not carried across.

Measured 2026-08-25 on Apple M1 Pro, macOS 26.5, Go 1.27.0, SQLite: idle RSS
33.9 MiB and 0% CPU. A 5,000-request readiness run at concurrency 16 completed
in 0.749 seconds with zero failures (6,673 requests/second, 2.398 ms mean),
observed 61.5 MiB RSS and 63.1% of one CPU. SQLite used one connection and the
HTTP-only load used zero streams.

Alert targets:

- readiness failure for 2 consecutive checks or 1 minute;
- 5xx rate above 1% or p95 request latency above 500 ms for 5 minutes;
- RSS above 205 MiB, CPU above 80% of one core, or database pool saturation for 5 minutes;
- active streams above 80, any sustained stream/request/resource rejection, or authentication failures above 20 per minute for 5 minutes;
- backup/restore ages above the targets, certificate expiry below 14 days, or failed migration/security controls immediately.

## Troubleshooting

- Readiness `503`: inspect safe structured logs, validate configuration, and
  verify database reachability before routing traffic. Liveness may remain
  healthy while the required database is unavailable.
- SQLite lock or durability errors: confirm only one application instance uses
  the file and that `/data` is persistent local storage with UID/GID 65532
  write access.
- Migration failure: stop rollout, preserve logs, and verify the current
  database and backup before retrying. Restore the pre-upgrade backup when the
  old binary cannot read the new schema.
- Rejected requests or streams: compare the machine-readable error and
  `Retry-After` with configured request, rate, session, item, export, and SSE
  limits before raising capacity.
