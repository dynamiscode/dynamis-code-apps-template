# Data lifecycle

The application stores ordinary personal data. Workspace access is denied by
default, transport uses TLS in production, and deployment storage and backups
must be encrypted at rest. Database backups contain credential hashes and are
sensitive even though plaintext secrets are never stored.

## Persisted-field catalog

`Export` means the authorized `dynamis-code.workspace/v1` workspace export. `Backup`
means the complete encrypted database backup described in
[operations](../operations/operations.md).

| Owner / table | Fields and class | Purpose | Retention, export, correction, deletion |
|---|---|---|---|
| database / `schema_migrations_streamed` | `stream`, `migration_id`, `checksum`, `position`, `applied_at` (internal) | Applied schema history | Installation lifetime; backup only; changed only by migrations. |
| identity / `users` | `id`, `created_at` (internal); `email`, `display_name`, nullable `locale`, `timezone`, `theme`, nullable `email_verified_at` (personal); `password_hash` (secret) | Account, local login, profile, and preferences | Account lifetime; workspace exports include member email but not profile or password data; authenticated profile correction is available; deletion removes the account after ownership transfer. Automatic locale is stored as NULL. |
| identity / `external_identities` | `id`, `user_id`, `provider_id`, `created_at` (internal); `issuer`, `subject`, `email` (personal) | Stable OIDC account binding | Account lifetime; excluded from export; linking is explicit. |
| identity / `instance_admins` | `user_id`, `created_at` (internal) | Separate installation administration | Assignment lifetime; excluded from workspace export; bootstrap-managed. |
| identity / `workspaces` | `id`, `created_at` (internal); `name` (personal user content); `locale` (`en`/`es`) | Tenant boundary and browser/email fallback | Workspace lifetime; all fields, including locale, export; workspace deletion/correction is not exposed. |
| identity / `workspace_members` | `id`, `workspace_id`, `user_id`, `role`, `created_at` (personal/internal) | Scoped authorization | Membership lifetime; workspace is implied by the export envelope and other fields export; role correction uses authorized membership changes; final-owner protection applies. |
| identity / `sessions` | `id`, `user_id`, `auth_method`, `oidc_provider_id`, timestamps (personal/internal); `secret_hash`, `csrf_hash` (secret) | Browser authentication and revocation | At most 10 active per user; expired sessions and revocations older than 30 days are pruned; excluded from export; users may list/revoke their sessions. |
| identity / `invitations` | IDs, `email`, `role`, timestamps (personal/internal); `secret_hash` (secret) | Bounded membership invitation lifecycle | Active until accepted, revoked, or expired; completed records older than 365 days are pruned; excluded from export; resend rotates the secret. |
| identity / `invitation_return_handoffs` | `invitation_id`, lifecycle timestamps (internal); `token_hash`, `binding_hash` (secret) | Short-lived browser-bound return after invitation sign-in | At most ten minutes and capped at invitation expiry; expired rows are pruned and resend/revoke delete active rows; excluded from export; invitation deletion cascades. Raw invitation secrets are never stored. |
| identity / `api_tokens` | IDs, `name`, `scopes`, timestamps (personal/internal); `secret_hash` (secret) | Scoped API/MCP credentials | Active until expiry/revocation; inactive records older than 365 days are pruned; excluded from export; scope changes and revocation are audited. |
| identity / `oauth_clients`, `oauth_grants`, `oauth_tokens` | IDs, client name, redirect URIs, scopes, auth level, timestamps (personal/internal); `secret_hash` (secret) | Built-in MCP OAuth clients, consent grants, and single-use codes, access tokens, and rotating refresh tokens | Grant lifetime until revocation or account deletion; codes last 60 seconds, access tokens 15 minutes, refresh tokens 30 days; expired-record pruning is follow-up work; excluded from export; account deletion cascades grants and tokens; consent is revocable through `/oauth/revoke`. |
| identity / `scim_tokens` | IDs, workspace, creator, timestamps (internal); `secret_hash` (secret) | Dedicated workspace SCIM bearer credentials | One active credential per workspace; secret is shown once; inactive records older than 365 days are pruned; excluded from export; creation, rotation, and revocation are audited. |
| identity / `scim_users`, `scim_groups` | Workspace mappings, external IDs, roles, active/version state, timestamps (internal) | Stable SCIM identity and role-group versions | Workspace lifetime; excluded from export; deactivation retains mappings for safe reactivation; owner mappings never appear in groups. |
| identity / `oidc_transactions` | `provider_id`, `redirect_uri`, timestamps (internal); all hash fields (secret) | Single-use OIDC state, PKCE, nonce, and browser binding | Ten-minute active lifetime; expired records are pruned; excluded from export; no correction. |
| identity / `mfa_challenges` | user, purpose, authentication method, attempt and lifecycle timestamps (internal); token hash, WebAuthn state, encrypted enrollment secret (secret) | Single-use MFA login and factor-enrollment challenges | Five-minute active lifetime; expired and consumed records are pruned after 30 days; excluded from export; no correction. |
| identity / `email_verifications`, `password_resets` | user, email where applicable, timestamps (internal); token hash (secret) | Single-use account recovery and verification | Twenty-four-hour single-use lifetime; expired and consumed records are pruned; excluded from export; account deletion cascades. |
| identity / notification preference tables | user/workspace, notification type, enabled, updated timestamp (personal) | User and workspace in-app delivery preference | Account or membership lifetime; excluded from workspace export; account deletion and member removal clean up. |
| lists / `list_column_preferences` | workspace, user, list and column keys, visibility (personal) | Explicit deviations from each list's declared column defaults | Account or workspace lifetime; excluded from workspace export; account/workspace deletion cascades; permanent Client custom-field deletion removes that field's overrides in the field deletion transaction. |
| identity / `notifications` | IDs, recipient, optional workspace, type, title, body, timestamps (personal) | In-app notification inbox and SSE delivery | One-year retention; read state is user-correctable; excluded from workspace export; account/workspace deletion cascades. |
| identity / `audit_events` | IDs, types, actions, outcome, timestamps (internal); actor, workspace, request, source address, metadata (personal) | Security and administrative evidence | Append-only during normal operation; default 365-day retention; workspace events export and the redacted latest-100 browser projection are available to owners/admins; maintenance deletes expired events and records its own prune event. No product correction. |
| identity / `bootstrap_state` | `id`, `completed_at` (internal) | Enforce one-time first-owner bootstrap | Installation lifetime; backup only; never reset by application behavior. |
| platform / `idempotency_records` | hashes, IDs, operation, result, timestamps (internal; hashes treated as secret) | Retained legacy create replay records | Exact 24-hour expiry; pruned after expiry; excluded from export; no correction. |
| platform / `use_case_idempotency_records` | key and request hashes, principal/workspace/operation keys, result, timestamps (internal; hashes and result treated as secret because responses can contain personal data) | Durable replay records for idempotent registry use cases | Exact 24-hour expiry; pruned after expiry; excluded from export; no correction. |
| webhooks / `webhooks` | IDs, workspace, name, endpoint URL, selected event names, timestamps (internal/configuration); encrypted secret (secret) and its key version (internal) | Workspace event delivery registration | Workspace lifetime or explicit deletion; excluded from export; secret rotates through authorized management and is never returned after creation. |
| email / `workspace_email_settings` | workspace, provider, sender address and name, host, port, username, sender domain status, Resend webhook endpoint token (personal/configuration); encrypted password, Resend API key, Postmark Server API token, Postmark Account API token, and Resend webhook signing secret (secret), each with its key version (internal) | Workspace-scoped invitation and Resend delivery webhook configuration | Workspace lifetime; replaced on save; secrets and the webhook endpoint token are never returned after save except the authorized settings URL; excluded from export; cascades on workspace deletion. |
| email / `workspace_email_webhook_events` | workspace, provider, provider event id, event type, provider message id, outcome, received timestamp (internal) | Deduplicate verified Resend delivery webhook events per workspace | Workspace lifetime; no message content, recipient address, or signing secret is stored; excluded from export; cascades on workspace deletion. |
| intake / `public_intake_links` | workspace, consent text (configuration); token hash and encrypted token (secret); key version (internal) | Workspace public intake link and consent | Workspace lifetime; consent is editable and the token can be rotated or disabled; excluded from workspace export, included in backups; workspace deletion cascades. Legacy hash-only links remain valid but cannot be retrieved until rotated. |
| intake / `intake_offerings` | workspace, catalog entry and price references (internal) | Owner-selected active catalog price options exposed on the public intake form | Workspace lifetime; owner publication can be removed; workspace, entry or price deletion cascades. Included in authorized workspace export as short-ID references only when catalog, price and currency access is verified. |
| intake / `intake_offering_requests` | engagement, client, catalog entry and price references; informational name, price mode/amount/currency, variant and eligibility snapshot; request key hash, request digest and recorded timestamp (internal/user content) | Informational timestamped catalog interest captured with an intake submission | Workspace lifetime; retained as historical evidence; catalog entries or prices with requests cannot be deleted; authorized workspace export includes the snapshot only when engagement, client, catalog, price and currency access is verified. The snapshot is not a sale, contract or binding price. |
| clients / `intake_consent_text`, `intake_consent_version` | accepted public intake consent statement and its version hash (configuration) | Reviewed consent snapshot recorded with offering requests | Retained with the client and included in authorized client export; cleared only with client or workspace deletion. Legacy generic submissions without a reviewed version keep these columns empty. |
| clients / `client_promotional_withdrawal_tokens` | workspace, client, bound address, grant version, creation/consumption/invalidation timestamps (internal); token hash only (secret) | Single-use promotional withdrawal capability links | Token hash and lifecycle metadata retained with the client; raw token is never stored or exported; address or grant changes invalidate outstanding rows; client or workspace deletion cascades; excluded from workspace export and included in backups. |
| clients / `client_email_dispatches` and `client_email_dispatch_events` | workspace, client, purpose, template, source reference, recipient address, grant version, status, attempt and outcome timestamps, provider message id, safe error category, requester ids, idempotency key and request hash (internal) | Verified consent-aware email dispatch, retry limits, suppression and provider outcome evidence | Retained with the client; client or workspace deletion cascades; status metadata is included in authorized bounded workspace export without idempotency keys, request hashes, tokens, credentials, or message bodies; included in backups. |
| clients / `client_followup_settings` | workspace, enabled state, approved template subject/body, revision, update actor and timestamps (configuration/internal) | Owner/admin-approved complimentary follow-up template and enablement | Workspace lifetime; workspace deletion cascades; changed configuration is audited and suppresses pending follow-ups; included in authorized bounded workspace export only for callers with workspace-wide follow-up read access, without credentials or secrets. |
| clients / `client_follow_ups` | workspace, client, complimentary attendance event and booking reference, purpose, channel, approved template/revision and rendered subject/body, recipient address, scheduled time, status, suppression reason, dispatch reference, request key, creator/canceler and timestamps (user content/internal); request key excluded from export | One idempotent consent-aware follow-up per complimentary attendance event | Retained with the client and event; client or workspace deletion cascades; authorized bounded workspace export includes follow-up snapshots and outcome references only when both client and `client_followups:read` access allow those rows, never request keys, idempotency keys, tokens, hashes or credentials; included in backups. |
| platform / `public_rate_limit_windows` | keyed hash only, fixed window start, count, expiry (internal; keyed hashes treated as secret) | Shared PostgreSQL public limiter counters for multi-instance frontends | Short window lifetime; expired rows are pruned on consumption; excluded from workspace export; keyed hashes contain no raw source address, token, or query string. |
| clients / `possible_duplicate` | inferred match flag (personal) | Staff review of intake submissions | Retained and exported with the client; removed with client or workspace deletion. |
| webhooks / `webhook_deliveries` | IDs, webhook/event references, event type, bounded payload, attempt/status/timestamps, HTTP status, redacted error category (internal; payload personal) | Durable at-least-once Client event delivery and bounded delivery history | Pending rows remain until delivery settles; delivered/failed rows retained 365 days and pruned by maintenance; excluded from export; cascade on webhook deletion. |
| webhooks / `webhook_events` | Integer key (short ID for `eventId` and `Webhook-Id`), workspace, event type, creation time (internal) | Shared event identity for one Client change across its deliveries | Removed by maintenance once no delivery references it (after the delivery history window); excluded from export; cascade on workspace deletion. |
| catalog / `catalog_entries` and `catalog_prices` | workspace, name, optional duration, name/duration revision, archive marker; price mode, decimal amount, currency, variant and optional eligibility (internal/user content) | Active workspace catalog; revision prevents stale entry edits | Workspace lifetime or deletion of an unused entry; workspace and entry deletion cascade. Included in database backups and authorized workspace export. Owners and admins can edit entries and edit or remove price rows. |
| inventory / `inventory_cost_lots`, `inventory_cost_lot_revisions`, `inventory_cost_lot_order`, `inventory_cost_lot_sources` | Workspace, catalog item, source movements and attributed quantities, exact unit cost and currency, acquisition date, recorded order, evidence reference, reason, attestation, optional file reference, actor and timestamps (financial user content and internal data); operation keys, request hashes and replay snapshots (internal) | Supported costs, explicit source attribution and retained corrections for existing uncosted stock | Workspace lifetime. Owners and administrators record and correct supported costs; corrections affecting consumed units are blocked. Authorized owner/admin bounded exports include lot records, revision history, source attribution, and evidence availability; they exclude operation keys, request hashes, replay snapshots, and file bytes. Revisions with a referenced file report `evidenceAvailable` and include `evidenceFileId` only when the file is `ready` and the caller has `files:read`. File bytes require a separate backup. |
| inventory / `inventory_cost_allocations`, `inventory_cost_returns` | Workspace, stock movement and source references, allocated or returned quantities, dates, exact cost and currency snapshots, and original allocation links (financial user content and internal data) | Retained per-lot consumption and return provenance | Workspace lifetime. Return history references the original allocation and does not erase it. Authorized bounded exports include allocations, returns, exact cost and currency snapshots, and original allocation links when the movement resolves to an explicit same-workspace sale or consumption source and any return matches its original allocation source; missing, unknown, cross-workspace, or unreadable sources deny the export without partial output. |
| catalog / `catalog_entry_revision_seeds` | entry numeric key and last name/duration revision (internal metadata) | Prevent stale edits after a deleted SQLite entry ID is reused | Retained after entry or workspace deletion for the database lifetime; contains no workspace ID or entry content. Included in backups, excluded from workspace export. |
| reply sources / `reply_sources`, `reply_source_approvals` | workspace, source content, catalog references and revisions, archive state, approval snapshot, actor and timestamp (user content/internal) | Owner/admin review of sources for optional reply drafts | Workspace lifetime; workspace deletion cascades. Authorized bounded exports include source content and approval history. Approval does not transmit content or enable AI. |
| scheduling / `scheduling_resources`, `scheduling_working_hours`, `workspaces.time_zone` | workspace, resource name, optional member user, weekly local time ranges and IANA time zone (internal/user content) | Workspace bookable resources and shared time zone | Workspace lifetime; workspace deletion cascades and membership or account removal clears the user link. Included in database backups and authorized workspace export. Owners and admins can edit. |
| scheduling / `scheduling_bookings` | workspace, resource, catalog entry, optional engagement, UTC start and end, status (internal/user content) | Resource schedule | Workspace lifetime; deletion cascades with the workspace. Client deletion clears the engagement link; referenced catalog entries cannot be deleted. Included in database backups and authorized workspace export. |
| scheduling / `scheduling_group_session_moves` | workspace, session booking, old and new resource and UTC times, actor, expected version, idempotency key and timestamp (internal/user content) | Preserve reviewed session move history and idempotent replay | Workspace lifetime; workspace and session deletion cascade. Included in authorized bounded workspace export; actor IDs are hidden without member read access. |
| scheduling / `scheduling_checkin_codes` | workspace, booking, reservation, user, grant hash, public key, random code identifier and expiry/consumption timestamps (internal and security-sensitive) | Bind a short-lived signed code to a customer reservation and prevent replay | Active for five minutes or until consumed. Issuing a code removes expired rows in that workspace; expired rows may remain until a later issuance or deletion of the workspace, booking, reservation or user. Excluded from workspace export; included in encrypted backups. |
| currency / `workspace_currencies` | workspace, currency code, decimal precision, default marker (workspace configuration) | Shared workspace currency policy for catalog prices and transactions | Workspace lifetime; owner/admin correction. Currencies used in catalog prices or finance accounts cannot be removed; workspace deletion cascades. Included in backups and authorized workspace export. |
| transactions / `transactions_entries`, `transactions_payment_methods`, `transactions_expense_categories` | workspace, direction, description, amount, currency, method, method display name and enabled state, date, optional client, category and note, creator and timestamp, revision, void actor/time/reason and correction/refund links; category name and archive state (personal/user content) | Money-in and money-out records, workspace payment configuration and expense classification | Workspace lifetime; workspace deletion cascades. Owners and admins can confirm revision-checked entry edits with atomic per-field audit, rename or disable methods, and rename or archive categories. Edits preserve creation metadata and refund links and enforce refund integrity. Methods and categories are not deleted, preserving historical references. Permanent client deletion clears the client link while preserving the entry. Included in database backups and authorized workspace export. |
| transactions / `transactions_create_receipts` | Workspace, authenticated user, request UUID, SHA-256 of normalized input and entry ID (internal) | Verify a private UI creation and suppress duplicate effects on retry | Retained until workspace or account deletion cascades. Backup only. Excluded from workspace export. |
| finance / `finance_accounts`, `finance_account_movements`, `finance_account_revisions` | Workspace, account name and currency, opening amount and date, support reference, movement source, actor and timestamps, archive state, and revision history (financial user content and internal data) | Cash and bank account balances and history | Retained for the workspace lifetime. Authorized workspace exports include account history and required currency and member references; operation keys are excluded. A plain reference does not verify a document. |
| finance / `finance_card_payable_credits` | Workspace, card, card purchase, payable and supplier links, unique supplier credit-note reference, amount, currency, effective date, status (`applied` or `pending_review`), reason, actor and timestamps (financial user content and internal data); operation key, request hash and replay snapshot (internal) | Supplier credits against card purchases, held without mutation when exceeding available card liability or when inventory-linked | Retained for the workspace lifetime. Applied credits reduce card liability and recognized supplier expense without cash movement; excess and inventory-linked credits remain pending review. Authorized bounded exports include applied and pending_review credit records with required card, purchase, payable and supplier references; operation keys, request hashes and replay snapshots are excluded. |
| finance / `finance_stripe_events`, `finance_provider_collections`, `finance_stripe_collection_attestations` | Workspace, provider identity and event, received amount and currency, collection amount, evidence reference, reason, optional file reference, actor and timestamp (financial user content and internal data) | Reconcile Stripe collection evidence without changing financial history | Retained for the workspace lifetime. Authorized exports include collection and attestation history and accessible file metadata, but exclude operation keys and file bytes. Missing evidence remains unresolved. A plain reference does not verify a document. |
| finance / `finance_expected_expense_reviews` | Workspace, forecast, actor, creation time, request hash and token hash (internal and secret) | Bind a bill conversion to its reviewed details | A review expires after 15 minutes. Conversion removes reviews for the forecast; a new review prunes expired reviews in that workspace. Expired rows may remain until another review or workspace deletion. Reviews are excluded from workspace export but remain in backups until backup retention expires. |
| clients / `client_timeline_entries` | workspace, client, author, type, channel, direction, correction, timestamp and request identity (internal/personal); text (personal user content) | Append-only client history and manually recorded messages | Client or workspace lifetime; client/workspace deletion cascades; author account deletion anonymizes author and preserves entries and corrections. Authorized entries are included in workspace export and database backups; request identities are excluded from export. |
| clients / `review_cases`, `review_case_resolutions` | workspace, client, assignee, source, actor and timestamps (internal/personal); reason, next action and resolution (personal user content) | Staff review and resolution | Client or workspace lifetime; deletion cascades. Authorized workspace export includes visible cases, resolutions and required source entries, subject to export limits. Request identities are excluded. |
| engagement / `engagement_stages` | workspace, position, kind, archive state (internal); name (user content) | Workspace-owned ordered stages | Workspace lifetime; workspace deletion cascades; included in database backups and workspace export. Stages can be reordered or archived; this slice does not expose correction or deletion. |
| engagement / `engagement_stage_history` | workspace, engagement, actor, stages, timestamp (personal/internal) | Append-only history of stage moves | Engagement or workspace lifetime; deletion cascades; actor ID remains after account deletion. Included in backups and workspace export when Clients is enabled, including retained actor user short IDs. Audit events for the same moves follow ordinary audit retention. |
| engagement / `engagements` | workspace, client, stage, assignee, agreement file key, active-action version counter (internal); name, notes, quote status, amount, sent date and agreement flag (user content) | Work associated with one client | Client or workspace lifetime; client deletion removes engagements and workspace deletion cascades; included in backups and workspace export. Assignees must be members when assigned; membership removal or account deletion clears the reference. A referenced file cannot be deleted until the reference is cleared. Migration 000042 snapshots names for existing rows; legacy rows can have a NULL name. |
| engagement / `engagement_next_actions` | workspace, engagement, owner, version (internal); text and due date (user content) | Follow-up for an engagement | Engagement lifetime; workspace deletion cascades; included in backups and workspace export. Writers can replace or clear the action. Each write advances an engagement-scoped counter retained across clearing; active reads expose its version. The owner must be a member when assigned; membership removal or account deletion clears the owner reference and advances the version. |
| engagement / `engagement_action_history` | workspace, engagement, owner, actor, outcome, UTC timestamp; text and due date (personal user content) | Durable snapshots of replaced, cleared, completed, and reopened actions; the shared service reopens a completed snapshot only into an empty active slot using the expected engagement action counter | Engagement lifetime; engagement, client or workspace deletion cascades. Membership removal or account deletion clears affected owner and actor references. Included in backups and workspace export. |
| files / `files` | Integer key (public as the file short ID), workspace/owner, object key, original name, detected MIME, size, SHA-256, status, timestamps (personal user content/internal) | Workspace-scoped private file metadata and object reconciliation | Workspace lifetime; permitted file-reference metadata is included in authorized workspace export, but file bytes require a separate backup; owner deletion sets owner NULL; live object deletion/reconciliation is not exposed in this slice. Valid transitions are Pending -> Ready and Pending -> Failed; Pending and Failed rows remain quota-reserved until cleaned up by operator reconciliation or `CleanupStaleFiles`. |
| platform / `background_jobs` | IDs, workspace, handler kind, deduplication key, bounded payload, status/attempt/lease/timestamps, redacted error category (internal; payload personal) | Durable retry and lease ownership for bounded asynchronous handlers | Pending and leased rows remain until settlement; settled rows retained 365 days and pruned by maintenance; excluded from export; workspace deletion cascades. |
| ai / `workspace_ai_settings`, `ai_workspace_models`, `ai_role_grants`, `ai_member_grants`, `ai_user_preferences`, `workspace_ai_skill_settings` | workspace, provider, allowed models and reasoning levels, role/user grants, user defaults, disabled skills, revisions, timestamps (configuration/personal); encrypted provider credential and key version (secret) | Workspace-owned optional assistant configuration and access policy | Workspace lifetime; replaced on authorized saves; credential never returned to the browser or export; workspace deletion cascades. Excluded from workspace export. |
| ai / `ai_conversations`, `ai_messages`, `ai_runs`, `ai_run_events`, `ai_run_delegations`, `ai_operations`, `ai_tool_calls`, `ai_action_approvals`, `ai_approvals` | workspace, author, title, messages, run status/dispatch/outcome/budget fields, events, tool activity/arguments, approval proposals/decisions, hash-only delegations, timestamps (personal/private user content and internal state) | Durable private assistant conversations, queued work, approvals and reconciliation state | Private to the author; no owner read access and excluded from workspace export. Default fixed 90-day inactivity retention measured from last user or assistant activity; a pending approval alone does not reset the clock. User deletion, membership removal and workspace deletion immediately mark deletion requested, cancel pending approvals, request run cancellation and hide content while a durable tombstone exists. Primary application-DB content is removed only after the run reaches a known terminal/canceled state and billable/outcome state is known; unknown/held outcomes retain the minimum operational state needed for reconciliation and remain `deletion_pending`. Tombstones and deletion identities survive retries and prevent revival. Audit events have separate 365-day retention and are not removed with conversations. Database backups retain these rows until the operator's backup retention expires, and provider logs follow provider retention; deleting from the active database does not immediately erase backups or provider logs. |
| ai / `ai_conversation_tombstones` | workspace, conversation key, unique deletion identity, reason (`user_requested`, `inactivity_expiry`, `membership_removed`, `workspace_deleted`, `restore_replay` or legacy), state, requested/completed/replayed timestamps (internal) | Durable deletion request and no-revival identity scoped to workspace and conversation | Retained after content removal to reject revival and replay on restore; contains no conversation content; excluded from workspace export; included in encrypted backups and exported only to the operator tombstone journal. Restore replay must apply this journal before private conversations or workers are made available; unresolved replay keeps AI disabled. |
| ai / `ai_recovery_proofs` | single-row hash of the operator restore replay token and replay timestamp (internal; hash-only) | Proves deletion-tombstone replay ran on a restored database | Retained until the next restore; never contains the raw token; excluded from workspace export. Absence or mismatch keeps AI and private conversations unavailable after restore. |

Payment-method audit metadata includes the stable method identifier and the
before/after display name and enabled state. It follows ordinary audit retention
and workspace export. The browser audit projection shows only validated method
identifiers, not method names or other method metadata. Category create and
archive events show the category name; rename events show the previous and new names.
Transaction edit audit metadata records the field, revision, and change marker.
For `client_id`, `note`, and `description`, it omits both old and new values.
Other fields include before and after values where policy permits; currency
changes also record before and after amounts for exact rescaling. Audit history
cannot reconstruct omitted sensitive values.

Migration `template_20200101000102_b12886ac-9145-43f3-9b75-35689bb931ec_transaction_description.sql` adds a description; existing
entries receive an empty value.

The approved stage-settings change uses migration `000066` to normalize stage
positions in open, won, and lost order. It preserves the previous order within
each kind, including archived stages. The migration is forward-only. Create and
verify a pre-upgrade backup; restoring it discards subsequent writes. Follow the
[upgrade procedure](../operations/operations.md#backup-and-restore).

For a confirmed stage type change, the server checks the full stage snapshot
(IDs, names, kinds, archive states, and order) and the count of all engagements
in the stage in the same serializable transaction. A stale snapshot or count
rejects the change. The type, order, and audit update atomically; engagement and
history rows remain unchanged. See the
[approved workflow decisions](../domain/engagement-workflow-decisions.md).

Workspace currency settings apply to Catalog and Transactions. With no saved
settings, USD with two decimal places is the default. A saved configuration has
exactly one default and retains legacy precision; a noncanonical default is
allowed only if it was already the default. New transactions require an
enabled canonical currency and compatible precision. An edit may retain its
unchanged legacy currency; changing it requires an enabled canonical destination
and exact conversion without overflow. Incompatible legacy precision blocks
the change.

Every row is included in database backup until the operator's backup retention
expires. Production fixtures must never contain copied production data.

Workspace owners and admins can view the latest 100 events for their workspace
at Settings → Audit history, using the existing `workspace:export` permission.
The browser projection omits metadata except the category names described above,
workspace IDs, target IDs other than validated payment-method IDs, request IDs,
and source addresses. Older workspace events remain available through the
authorized bounded export. Members, viewers, and cross-workspace requests are
denied. No public instance-wide audit endpoint exists. Only the deployment
operator may inspect instance events through restricted database access.
Normal application code inserts audit rows but never updates or deletes them;
the retention command is the sole deletion path.

Files are standalone workspace resources, not generic attachments. Local bytes
live under the configured storage path; S3 bytes live in the configured private
bucket/prefix. S3 URLs expire according to `STORAGE_SIGNED_URL_TTL`. The initial
allowlist rejects executable, HTML, SVG, archive, and mismatched
extension/signature content. Background scanning, orphan reconciliation,
durable deletion, and workspace deletion require the deferred Background Jobs
trigger; this slice leaves bounded metadata hooks and adds no worker.

## Resource and identity deletion

Membership removal, account deletion and workspace deletion trigger the AI conversation lifecycle hooks in the same serializable identity transaction: pending approvals are canceled, active runs are stopped and delegations revoked, tombstones are recorded, and affected private conversations immediately become inaccessible. Content removal waits for known terminal/canceled and billable/outcome state; partial cancellation, unavailable Temporal/app state or ambiguous external outcomes remain `deletion_pending` and are reconciled by the background worker or `cmd/assistant-maintenance`. Workspace cleanup refuses to delete retained workspace rows while AI deletion tombstones or content remain unresolved. Restoring a workspace never revives deleted private conversations.

The operator-run verification harness in [AI deployment verification](../operations/ai-deployment-verification.md)
prepares a non-secret checklist for application and Temporal encrypted backup,
restore, retention, deletion, tombstone replay, and no-revival evidence. It
does not execute backups or restores, does not accept release evidence, and
keeps AI disabled for real users until DCS-504 evidence is accepted. Deletion
from the active database does not immediately erase encrypted backups, provider
logs, or legal-hold copies.

Account deletion is available after local-password reauthentication and is
refused for users who still own a workspace. Ownership transfer is required
first; deletion then cascades account credentials, memberships, external
identities, preferences, and notifications, and removes invitations created by
the account. The deletion audit event retains the user ID and safe metadata but
no credential or profile content. File metadata remains in its workspace with `ownerUserId: null`. Workspace deletion remains unavailable.

## Portability

`GET /api/v1/workspaces/{workspaceId}/export` requires `workspace:export`
and workspace membership. The synchronous JSON attachment uses
`dynamis-code.workspace/v1` and includes export time, workspace, members,
audit events, and an explicit exclusion list. When the Clients profile is
enabled it also includes `clients`, `clientTimeline`, `clientFields`, `clientFieldOptions`, and
`engagements`, `engagementNextActions`, `engagementActionHistory`, and `engagementStageHistory`; archived clients and fields are included. Authorized communication exports include `communicationPreferences`, `emailDispatches`, `outboundMessages`, `followUps`, and `followUpSettings`; request keys, idempotency keys, tokens, hashes, credentials, and inaccessible metadata are excluded. Authorized finance exports include `financeReceivableReminders` and `financeReceivableReminderSettings` without queue payloads, request keys, idempotency keys, tokens, or provider credentials. Authorized review cases and their linked timeline sources are exported as `reviewCases` and `reviewCaseSources`. All profiles include
`engagementStages`, including archived stages. Engagements include their current
stage, client, quote, assignee, and agreement references. Action snapshots include nullable owner and actor user short IDs; stage history includes actor user short IDs, including IDs retained after account deletion. Authorized exports also include workspace currencies, scheduling records, and, when enabled, catalog and transaction records and permitted file-reference metadata. File bytes are excluded and require a separate backup; the export `excluded` list names `fileBytes` and `warnings` states that file bytes are excluded. If required related-record access cannot be proved, the export is denied rather than returning partial relationships. Custom values are keyed by field short ID. Defaults
limit the export to 1,000 records and 4 MiB. Over-limit exports fail with `409 export-limit`; no server-side
download copy remains.

Authorized inventory exports include stock, movements, purchases and purchase
lots, authorized cost lots with revision history and source attribution, sales
and their costs and receipts, consumptions and their cost amounts, and
allocation and return provenance. Allocation and return exports resolve their
explicit same-workspace sale or consumption source and verify linked records in
the same snapshot; missing, unknown, cross-workspace, or unreadable sources deny
the export without partial output. Sale provenance requires `prices:read`,
`currencies:read`, and `members:read` in addition to inventory and catalog
reads. Consumption provenance requires `transactions:read`,
`expense_categories:read`, and `currencies:read` in addition to inventory and
catalog reads. Sale receipts require `finance_accounts:read`,
`transactions:read`, and `payment_methods:read`, plus record-level access to the
linked transaction. Cost-lot revisions with a referenced file report
`evidenceAvailable` and include `evidenceFileId` only when the file is `ready`
and the caller has `files:read`; file bytes remain excluded and require a
separate backup. Inventory sections share the export's record and byte limits.

Private assistant conversations and all associated messages, run events, tool
activity, approvals, delegations, provider credentials and deletion tombstones
are excluded from workspace export (listed in `excluded` as
`privateAssistantConversations`, `assistantConversationContent`,
`assistantRunEvents`, `assistantApprovals`, `assistantToolActivity`,
`assistantDelegations`, `assistantProviderCredentials` and
`assistantDeletionTombstones`). Action audit events follow separate 365-day
audit retention and omit prompt/completion content and sensitive arguments.

Items are no longer included, and the former Items-only import routes are
removed. Workspace export is not an operator backup or restore mechanism.
WebMCP can prepare the authorized browser export link, but cannot return the
export content or submit a mutation.

Webhook registrations and delivery history are not part of workspace export;
endpoint URLs and delivery payloads can contain integration or personal data,
and encrypted secrets are deployment-sensitive. Database backups containing
these rows remain sensitive.

Webhook delivery survives request disconnection through the background job
queue. No public long-running-operation resource, cancellation contract, or
browser/REST job administration exists; add those only when a product action
needs user-visible progress or cancellation beyond the bounded handler model.
