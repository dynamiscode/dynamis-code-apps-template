# UX responsiveness implementation map

This map describes the `ux-responsiveness` implementation branch. It does not
describe `main` until the changes are merged. Source paths are relative to the
repository root. The app uses Go, templ, htmx 4.0.1, and Alpine.

Each row tracks the named behavior, not a claim that an entire page is
finished. The next action is an implementation or validation target. A review
target is not a confirmed defect.
The Dependencies column lists prerequisites for the unfinished work in that
row. `None` means no other map row must finish first. It does not mean that
the row is complete or that its files have an exclusive owner. Conditional
items require the stated evidence only if an agent proposes the enhancement.
The lane table below assigns each row to one primary worker.


| Implementation status | Meaning |
|---|---|
| Applied | The named behavior exists in the implementation worktree. The evidence is source or the focused checks noted below, not a certification of every state. |
| Partial | Some named behavior exists. The row identifies the remaining work or coverage. |
| Validate | Review or test the named journey before deciding whether it needs a change. |
| Conditional | Implement only after a measured need, usage evidence, or a specific journey justifies it. |
| Blocked | The named behavior needs an unavailable environment or a compatible design before it can be completed safely. |
| Not applicable | Do not apply the suggested enhancement to this behavior because it would conflict with its security or correctness boundary. |

For common form, list, modal, and notification behavior, also use the shared
component rows. For metrics and fixture limits, see the
[browser measurement method](ui-measurement.md). See [web behavior](web.md)
and the [UX standard](ux.md) for existing product requirements.

## Workspace and product screens

`{workspaceId}`, `{clientId}`, `{engagementId}`, and other placeholders are
route parameters. List rows include their table, card, empty, filtered,
permission, error, and no-JavaScript states unless the next action names a
specific subset.

| ID | Screen or route | Implemented behavior and next action | Implementation status | Source | Dependencies |
|---|---|---|---|---|---|
| P01 | `/` workspace selection | Empty membership, recovery, multi-workspace navigation, and denied workspace access are checked. Administration links wrap at 320px. | Applied | `internal/browsertest/ux_home_cards_test.go`, `internal/web/ux_pending_clients_test.go` | None |
| P02 | `/workspaces/{workspaceId}` | Restricted features remain hidden, and dashboard failures return an error. Stage-page intent warms a private, token-free fragment; navigation reauthorizes and revalidates it before use. Full pages remain no-store. | Applied | `internal/web/dashboard_fragment_cache_test.go`, `internal/browsertest/dashboard_navigation_test.go` | None |
| P03 | `/workspaces/{workspaceId}/clients` | Permissions, edit conflicts, saved-view changes, search retry, sort races, stream recovery, and past-end page recovery are checked. | Applied | `internal/web/clients_list_test.go`, `internal/browsertest/clients_list_test.go`, `internal/browsertest/ux_list_recovery_test.go` | None |
| P04 | `/workspaces/{workspaceId}/clients/new`, `/workspaces/{workspaceId}/clients/result` | Validation, create-only privacy, intake duplicate warnings, pending feedback, and create-dialog focus restoration are checked. | Applied | `internal/web/clients_test.go`, `internal/browsertest/ux_pending_clients_test.go`, `internal/browsertest/ux_pending_components_test.go` | None |
| P05 | `/workspaces/{workspaceId}/clients/{clientId}` | Inline conflict retry, permissions, archived-field draft recovery, delete return paths, focus, and narrow long-text reflow are checked. | Applied | `internal/web/client_lifecycle_test.go`, `internal/web/client_values_test.go`, `internal/browsertest/ux_client_detail_test.go` | None |
| P06 | `/workspaces/{workspaceId}/client-fields` | Field types, option lifecycle, permissions, and destructive confirmation are checked. Delete controls appear only when both required permissions are present. | Applied | `internal/web/client_fields.go`, `internal/web/client_fields_test.go`, `internal/browsertest/client_fields_actions_test.go` | None |
| P07 | `/workspaces/{workspaceId}/engagements` | Search history, filters, sort, paging, failed-search recovery, and keyboard focus are checked. Past-end pages no longer report no matches. | Applied | `internal/web/engagement_list_test.go`, `internal/browsertest/ux_pending_engagement_test.go`, `internal/browsertest/ux_list_recovery_test.go` | None |
| P08 | `/workspaces/{workspaceId}/engagements/new` | A delayed, failed client search retains the draft and loading state; retry and selection succeed. | Applied | `internal/browsertest/ux_pending_engagement_test.go` | None |
| P09 | `/workspaces/{workspaceId}/engagements?view=board`, `/workspaces/{workspaceId}/engagements/board` | Mobile keyboard controls, read-only permissions, and large-board pagination with a native list link are checked. | Applied | `internal/browsertest/engagement_responsive_test.go`, `internal/browsertest/ux_pending_engagement_test.go` | None |
| P10 | `/workspaces/{workspaceId}/clients/{clientId}/engagements/{engagementId}` | Conflict and permission recovery preserve drafts. Return links preserve list, board, and client context. Clearing an action ignores an unrelated invalid owner. | Applied | `internal/web/engagement_test.go`, `internal/browsertest/ux_pending_engagement_test.go` | None |
| P11 | `/workspaces/{workspaceId}/engagement-stages` | Stage permissions, stale archives, stale reorders, and malformed reorder recovery are checked. Keyboard reordering persists without JavaScript. | Applied | `internal/web/engagement.go`, `internal/web/engagement_test.go`, `internal/browsertest/ux_pending_engagement_test.go` | None |
| P12 | `/workspaces/{workspaceId}/engagements/due` | Due filters, owner filtering, paging, stale rescheduling, late edits, and native completion are checked. | Applied | `internal/web/action_queue_test.go`, `internal/browsertest/action_queue_test.go` | None |
| P13 | `/workspaces/{workspaceId}/catalog` | Per-price revisions reject stale browser edits and preserve drafts, including after legacy writes or ABA. SQLite and PostgreSQL race checks and browser retry with and without JavaScript pass. Existing unconditional API price writes remain last-write-wins. | Applied | `internal/catalog/price_revision_test.go`, `internal/browsertest/ux_catalog_price_conflict_test.go`, `docs/api.md` | None |
| P14 | `/workspaces/{workspaceId}/scheduling` | Read-only and write-only permissions are checked. A delayed booking conflict retains its rejected draft, and an adjacent booking succeeds after retry. | Applied | `internal/web/scheduling_test.go`, `internal/browsertest/ux_pending_scheduling_test.go` | None |
| P15 | `/workspaces/{workspaceId}/transactions` | Native corrections, filtered history, permissions, picker failure, edit conflicts, and off-page draft recovery are checked. Off-page details no longer appear as list rows. | Applied | `internal/web/transactions_history_test.go`, `internal/web/transactions_test.go`, `internal/browsertest/ux_pending_transactions_boundary_test.go` | None |
| P16 | `/workspaces/{workspaceId}/transactions/totals` | Custom ranges retain invalid drafts and respect workspace-local dates. Controlled-clock browser checks cover this-month and last-month rollover across a leap day in Pacific/Kiritimati. | Applied | `internal/browsertest/ux_totals_preset_rollover_test.go`, `internal/browsertest/ux_pending_transactions_boundary_test.go` | None |
| P17 | `/workspaces/{workspaceId}/settings/transactions`, `/workspaces/{workspaceId}/settings/transactions/categories`, `/workspaces/{workspaceId}/settings/transactions/methods` | Owner, admin, member, and viewer permissions are checked. Invalid and duplicate submissions retain error feedback and drafts; corrected saves redirect to settings. | Applied | `internal/web/transactions_settings_test.go` | None |
| P18 | `/workspaces/{workspaceId}/intake` | Save failures and canceled rotation retain consent drafts. Revocation, token privacy, clipboard failure, and the no-JavaScript fallback are checked. | Applied | `internal/web/intake_security_recovery_test.go`, `internal/browsertest/ux_intake_recovery_test.go`, `internal/browsertest/ux_pending_intake_test.go` | None |
| P19 | `/intake/{token}` | Invalid and disabled links, capacity failures, draft-preserving validation, and successful native submission are checked. Intake tokens do not expire in the current model. | Applied | `internal/web/intake_test.go`, `internal/browsertest/public_intake_test.go`, `internal/browsertest/ux_pending_intake_test.go` | None |
| P20 | `/workspaces/{workspaceId}/files` | Search preserves selected files. Progress, lost responses, native cancellation, and retry after a proxy interrupts an upload after 32 KiB are checked. | Applied | `internal/browsertest/files_test.go`, `internal/browsertest/ux_transfer_interruption_test.go` | None |
| P21 | `/workspaces/{workspaceId}/files/{fileId}/copy`, `/workspaces/{workspaceId}/files/{fileId}/versions` | Copy preserves validated list filters and page context. Version downloads, denial, interruption after data transfer, and retry with exact contents are checked. | Applied | `internal/web/ux_pending_files_test.go`, `internal/browsertest/ux_version_interruption_test.go` | None |
| P22 | `/workspaces/{workspaceId}/settings/management/features/files` | File export, denied access, restricted-feature owner recovery, and download are covered by focused handler checks. | Applied | `internal/web/files_export.templ`, `internal/web/ux_pending_files_test.go` | None |

## Workspace administration and settings

| ID | Screen or route | Implemented behavior and next action | Implementation status | Source | Dependencies |
|---|---|---|---|---|---|
| W01 | `/workspaces/{workspaceId}/settings` | Direct links enforce permissions; unavailable client, catalog, transaction, and file features are hidden from navigation. | Applied | `internal/web/ux_pending_admin_denial_test.go`, `internal/web/ux_pending_clients_test.go` | None |
| W02 | `/workspaces/{workspaceId}/settings/general` | Save, invalid locale and notification preferences, denied access, and write-only privacy are checked. | Applied | `internal/web/email_settings_test.go`, `internal/web/general_settings_writeonly_test.go`, `internal/web/handler_test.go` | None |
| W03 | `/workspaces/{workspaceId}/settings/currencies` | Readable and write-only browser saves reject stale and ABA revisions, including changes from older writers, and retain drafts. No public currency-write API exists. | Applied | `internal/currency/currency_revision_test.go`, `internal/browsertest/ux_currency_revision_test.go` | None |
| W04 | `/workspaces/{workspaceId}/settings/email` | Provider verification, denied and redacted failures, and SMTP, Resend, and Postmark delivery are checked with local fixtures. | Applied | `internal/web/email_settings_test.go`, `internal/web/email_settings_resend_test.go`, `internal/web/ux_pending_admin_recovery_test.go`, `internal/workspaceemail/` | None |
| W05 | `/workspaces/{workspaceId}/settings/intake-email-authority`, `/workspaces/{workspaceId}/settings/reminder-authority` | Denied access, revoked or expired selections, and save failures preserve safe recovery. Reminder authority offers only the caller's token, matching the service authorization policy. | Applied | `internal/web/integration_authority.templ`, `internal/web/ux_pending_admin_authority_test.go`, `internal/browsertest/ux_pending_identity_test.go` | None |
| W06 | `/workspaces/{workspaceId}/settings/roles`, `/workspaces/{workspaceId}/settings/roles/{roleId}` | Stale drafts, permission loss, CSRF, destructive confirmation, and browser recovery are checked. An unconfirmed deletion can request another impact preview. | Applied | `internal/web/roles_test.go`, `internal/browsertest/ux_role_recovery_test.go` | None |
| W07 | `/workspaces/{workspaceId}/settings/members` | Failed mutations retain permitted target and role drafts without exposing blind-management data. Service failures, permission loss, self-removal, and notification-failure redirects are checked. | Applied | `internal/web/members_role_test.go`, `internal/web/member_failure_recovery_test.go` | None |
| W08 | `/workspaces/{workspaceId}/ownership` | Reauthentication, denied and stale transfers, cancellation after recipient removal, retry, and successful transfer are checked in handler and browser journeys. | Applied | `internal/web/ownership_transfer_test.go`, `internal/browsertest/ux_ownership_recovery_test.go` | None |
| W09 | `/workspaces/{workspaceId}/settings/invitations` | Draft recovery, expiry, confirmations, and permission boundaries are checked. The invitation table remains visible and keyboard-scrollable at 320px; invitation readers do not gain role-name access. | Applied | `internal/browsertest/ux_invitation_list_history_test.go`, `internal/web/invitation_administration_test.go` | None |
| W10 | `/workspaces/{workspaceId}/settings/tokens`, `/workspaces/{workspaceId}/settings/member-tokens` | Failed readback retains only the new one-time token without caching it. Scope loss, session revocation, member-token failures, and target concealment are checked. | Applied | `internal/web/credential_settings_test.go`, `internal/web/personal_token_permission_test.go`, `internal/web/member_tokens_test.go` | None |
| W11 | `/workspaces/{workspaceId}/settings/webhooks` | Denied and failed actions, one-time secrets, actionable encryption errors, and pending feedback during a delayed browser request are checked. | Applied | `internal/web/webhooks_test.go`, `internal/browsertest/ux_webhook_recovery_test.go` | None |
| W12 | `/workspaces/{workspaceId}/settings/webhooks/{webhookId}/deliveries` | Pending, delivered, failed, retry, long-error redaction, and responsive history states are checked with local delivery fixtures. | Applied | `internal/web/webhook_retry_recovery_test.go`, `internal/browsertest/webhooks_test.go` | None |
| W13 | `/workspaces/{workspaceId}/settings/provisioning` | Failed post-create readback retains the one-time secret without caching it. Denied mutations, permission loss, and create/revoke failures are checked. | Applied | `internal/web/credential_settings_test.go`, `internal/web/credential_permission_recovery_test.go` | None |
| W14 | `/workspaces/{workspaceId}/settings/export`, `/workspaces/{workspaceId}/settings/export/download` | Denial and localized slow-download guidance are checked. A workspace JSON download is interrupted after partial transfer and retried successfully; Chrome reports cancellation through DevTools. Native download UI validation was skipped at the user's request. | Applied | `internal/web/export_authorization_test.go`, `internal/browsertest/ux_export_interruption_test.go` | None |
| W15 | `/workspaces/{workspaceId}/settings/audit` | Failed-load retry, native fallback, permissions, narrow long-value wrapping, and workspace-locale fragments are checked. Ambiguous system or redacted actors use a neutral localized label. | Applied | `internal/web/audit_test.go`, `internal/browsertest/ux_audit_long_value_test.go` | None |
| W16 | `/workspaces/{workspaceId}/settings/deletion`, `/recoverable-workspaces` | Confirmation, restrictions, MFA return paths, stale reviews, scheduling, restoration, unavailable managers, and storage failures are checked. Recovery links back to workspace selection. | Applied | `internal/web/workspace_lifecycle_failures_test.go`, `internal/browsertest/workspace_lifecycle_test.go` | None |
| W17 | `/instance/workspace-allowances` | Review counts and attribution completeness are compared under the same creator lock as the save. Stale reviews, limits, CSRF, permissions, and failure draft recovery are checked. | Applied | `internal/identity/workspace_creator_admin.go`, `internal/identity/workspace_creator_admin_test.go`, `internal/web/workspace_creator_review_test.go` | None |
| W18 | `/workspaces/{workspaceId}/settings/managed-workspaces` | Each send starts with a durable unknown status. Administrators can check whether Postmark accepted a tracked invitation without resending it. A missing record, a different or unsupported provider, an older untracked message, or an expired Postmark record remains inconclusive; check with the recipient before resending. Provider acceptance does not confirm inbox delivery. | Partial | `internal/web/managed_workspace_delivery_recovery_test.go`, `internal/identity/managed_workspace_delivery_test.go`, `internal/platform/mail/postmark_test.go`, [Postmark search](https://postmarkapp.com/developer/api/messages-api#outbound-message-search) | Exact outcomes for generic SMTP and untracked or expired provider records require a durable delivery authority; do not retry automatically |
| W19 | `/workspaces/{workspaceId}/settings/managed-workspaces/presets`, `/workspaces/{workspaceId}/settings/managed-workspaces/presets/invite`, `/workspaces/{workspaceId}/settings/managed-workspaces/presets/apply/{targetId}` | Stale reviews, denied targets, and draft recovery are checked. A deleted preset can be detached explicitly while preserving controls and requiring a fresh review. | Applied | `internal/web/management_presets_journey_test.go`, `internal/browsertest/ux_admin_draft_recovery_test.go` | None |
| W20 | `/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/grants`, `/workspaces/{workspaceId}/settings/management` | Manager and target journeys, stale revisions, invalid review tokens, drafts, approval retry, and forged permission-denied submissions are checked. | Applied | `internal/web/managed_grants_denial_test.go`, `internal/browsertest/managed_workspace_grants_test.go` | None |
| W21 | `/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/connections` | Denial, stale review, CSRF, load failure, confirmation, cancellation, and fallback restoration are checked. | Applied | `internal/web/managed_connections_test.go`, `internal/workspaceemail/managed_test.go`, `internal/browsertest/ux_connections_recovery_test.go` | None |
| W22 | `/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/limits`, `/workspaces/{workspaceId}/settings/management/limits` | Browser, REST, MCP, and CLI updates require reviewed revisions and reject stale or ABA changes. Write-only callers can obtain the revision without seeing limits. Existing API clients must add the precondition. | Applied | `internal/identity/managed_limits_revision_race_test.go`, `internal/httpapi/managed_workspace_grants_test.go`, `internal/mcpserver/managed_workspace_grants_test.go` | None |
| W23 | `/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/features`, `/workspaces/{workspaceId}/settings/management/features` | Per-feature revisions reject stale and ABA browser actions, including changes by older writers. Both native and JavaScript journeys show current state and permit retry. Existing unconditional callers remain last-write-wins. | Applied | `internal/identity/managed_feature_revision_test.go`, `internal/browsertest/managed_workspace_feature_conflict_test.go` | None |

## Account, authentication, and public screens

| ID | Screen or route | Implemented behavior and next action | Implementation status | Source | Dependencies |
|---|---|---|---|---|---|
| A01 | `/setup` | Invalid token, expired CSRF, retry, completed-setup unavailability, rate limiting, and a no-JavaScript setup journey are checked. Errors retain non-secret fields without retaining passwords or setup tokens. | Applied | `internal/web/setup_recovery_test.go`, `internal/browsertest/ux_setup_nojs_test.go` | None |
| A02 | `/login`, `/auth/oidc/{providerId}`, `/auth/oidc/{providerId}/callback` | A test-only HTTPS issuer checks token-exchange failure, replay rejection, and local-login retry. An opt-in live test also verifies a public demo issuer rejects an invalid code and local login still works. The production registry rejects loopback issuers. | Applied | `internal/web/oidc_provider_fixture_test.go`, `internal/web/oidc_public_probe_test.go`, [Duende demo issuer](https://demo.duendesoftware.com/) | None |
| A03 | `/mfa` | Expired and locked challenges return to login; storage failures retain challenge cookies. TOTP, recovery, passkey, attempt-limit recovery, and CSRF-protected cancellation with server-side challenge revocation are checked. | Applied | `internal/web/ux_mfa_cancel_test.go`, `internal/browsertest/ux_mfa_cancel_test.go`, `internal/web/mfa_security_test.go` | None |
| A04 | `/password-reset`, `/password-reset/{secret}` | Invalid, expired, used, and delivery-failure states preserve generic recovery and do not expose account existence or reset secrets. | Applied | `internal/web/handler_test.go`, `internal/web/ux_pending_identity_test.go` | None |
| A05 | `/account/verify-email/{secret}` | Success, expired and already-used links, and unconfigured or failed delivery are checked without exposing the verification secret. | Applied | `internal/web/handler_test.go`, `internal/web/ux_pending_identity_test.go` | None |
| A06 | `/oauth/authorize` | Malformed requests, PKCE, redirect safety, permissions, keyboard focus, and native denial are checked. Approval requires a workspace; denial does not. | Applied | `internal/web/mcp_consent.go`, `internal/web/mcp_consent_test.go`, `internal/browsertest/mcp_consent_test.go` | None |
| A07 | `/account` | Profile and notification drafts survive validation and save errors. Password failures do not echo secrets; local-session restrictions and browser retry are checked. | Applied | `internal/web/account_regression_test.go`, `internal/browsertest/ux_account_recovery_test.go` | None |
| A08 | `/settings/language`, `/language` | Safe and external return paths, invalid selections, localized errors, and preference reset are checked. | Applied | `internal/web/handler_test.go` | None |
| A09 | `/security` | Removal requires confirmation, recovery codes survive status-load failure, and an invalid authenticator signature permits retry. A test-only HTTPS issuer checks linked-provider failure, secret protection, replay rejection, and retry. Native WebAuthn cancellation validation was skipped at the user's request. | Applied | `internal/browsertest/passkey_test.go`, `internal/web/oidc_provider_fixture_test.go` | None |
| A10 | `/sessions` | Current, stale, denied, and expired revocations are checked. Storage failures return server errors rather than invalid-session conflicts, without exposing secrets. | Applied | `internal/identity/session.go`, `internal/web/management.go`, `internal/web/sessions_test.go` | None |
| A11 | `/notifications` | Recipient isolation, connection limits, revoked and expired sessions, reconnect, and full offline recovery are checked. The rendered cursor prevents duplicate unread counts. | Applied | `internal/web/notification_stream_permissions_test.go`, `internal/browsertest/ux_notifications_offline_test.go` | None |
| A12 | `/invitations/{secret}`, `/invitations/{secret}/verify`, `/invitations/continue` | Expired, revoked, and consumed handoffs, wrong-account retry, successful acceptance, and revocation between validation and acceptance are checked. | Applied | `internal/web/invitation_continuation_test.go`, `internal/web/invitation_race_test.go` | None |
| A13 | `/managed-invitations/{secret}`, `/managed-invitations/continue`, `/managed-invitations/verify/{secret}` | Expired and mismatched handoffs, wrong-account and authority-loss retry, and registration recovery are checked. A failed session creation keeps the handoff for sign-in and successful continuation. | Applied | `internal/web/managed_invitation_continuation_test.go`, `internal/browsertest/ux_managed_invite_return_test.go` | None |
| A14 | Generic error, unavailable, and permission pages | Seven statuses, localized titles, safe navigation, and sensitive-data exclusion are checked. A restricted-member browser journey checks keyboard recovery with and without JavaScript. Screen-reader validation was skipped at the user's request. | Applied | `internal/browsertest/ux_permission_error_page_test.go`, `internal/web/error_pages_test.go` | None |
| A15 | Credentials, one-time secrets, consent, financial writes, and destructive actions | Keep server authorization, confirmation, and native fallbacks. Do not preload secrets or show irreversible outcomes as successful before the server confirms them. | Not applicable | `internal/web/security.templ`, `internal/web/transactions.templ`, `internal/web/mcp_consent.go` | None |

## Supporting GET endpoints

These endpoints support screens rather than rendering separate pages. Their
response, authorization, error, and recovery behavior still affects the UI.

| ID | Endpoint | Implemented behavior and next action | Implementation status | Source | Dependencies |
|---|---|---|---|---|---|
| E01 | `/notifications/events`, `/workspaces/{workspaceId}/clients/events` | Both streams reconnect after interruptions and full offline mode. Recipient/workspace isolation, session revocation, membership loss, and replay are checked. | Applied | `internal/web/notification_stream_permissions_test.go`, `internal/browsertest/ux_full_offline_test.go`, `internal/browsertest/ux_notifications_offline_test.go` | None |
| E02 | `/workspaces/{workspaceId}/transactions/client-options` | Slow and failed searches retain the transaction draft and fall back to native search. Empty search, pagination, limits, workspace isolation, and denied access are checked. | Applied | `internal/web/transactions_test.go`, `internal/browsertest/ux_pending_transactions_test.go`, `internal/browsertest/ux_pending_components_test.go` | None |
| E03 | `/workspaces/{workspaceId}/files/operations`, `/workspaces/{workspaceId}/files/{fileId}/operation` | Request-body interruption, operation authorization, lost-response recovery, browser interruption after 32 KiB, retry, and cancellation are checked. | Applied | `internal/web/ux_pending_files_test.go`, `internal/browsertest/ux_transfer_interruption_test.go` | None |
| E04 | `/workspaces/{workspaceId}/files/{fileId}/content` | Download content, attachment headers, version downloads, missing storage, and permission denial are covered by focused handler checks. | Applied | `internal/web/files.go`, `internal/web/ux_pending_files_test.go` | None |

## Dialogs and interactive components

| ID | Element or component | Implemented behavior and next action | Implementation status | Source | Dependencies |
|---|---|---|---|---|---|
| D01 | Workspace drawer, navigation, breadcrumbs, account menu, skip link | Mobile owner, member, settings, public login, workspace cards, and breadcrumbs have keyboard checks. Screen-reader validation was skipped at the user's request. | Applied | `internal/browsertest/ux_shell_accessibility_test.go`, `internal/browsertest/ux_home_cards_test.go` | None |
| D02 | Client create, edit-field, archive, and delete dialogs | Browser checks cover keyboard cancellation, focus, dirty drafts, field-conflict recovery, delete confirmation, archive, and unsupported-dialog or no-JavaScript fallback. | Applied | `internal/browsertest/ux_dialog_fallback_test.go`, `internal/browsertest/ux_client_action_dialogs_test.go`, `internal/browsertest/clients_list_test.go` | None |
| D03 | Catalog create, edit, price, archive, and delete dialogs | Creation protects dirty drafts and supports native fallback. Browser checks cover inline and price conflicts, draft recovery, stale archive or delete, and permission loss. | Applied | `internal/browsertest/ux_catalog_price_conflict_test.go`, `internal/browsertest/ux_catalog_action_dialogs_test.go` | None |
| D04 | Engagement create, detail, stage move, notes, and action controls | Browser checks cover keyboard cancellation, creation, stage movement, notes-conflict retry, draft recovery, and no-JavaScript queue completion. | Applied | `internal/browsertest/ux_engagement_actions_test.go`, `internal/browsertest/ux_edit_dialogs_test.go` | None |
| D05 | Transaction record and detail dialogs | Browser checks cover keyboard cancellation, focus after list refresh, native void confirmation, and a stale void that preserves the confirmed reason and shows an error in the dialog. | Applied | `internal/browsertest/ux_edit_dialogs_test.go`, `internal/browsertest/ux_transaction_action_dialogs_test.go` | None |
| D06 | Confirmation dialogs, checkboxes, and destructive forms | Member, authenticator, role, and workspace removal or deletion support keyboard cancellation and reject unconfirmed requests server-side. | Applied | `internal/browsertest/ux_destructive_controls_test.go`, `internal/browsertest/ux_workspace_delete_confirmation_test.go`, `internal/browsertest/ux_security_confirm_test.go` | None |
| D07 | Search, filter, scope, sort, pagination, and page-size controls | Client, file, member, engagement, catalog, and transaction browser checks cover applicable list controls, history, permissions, races, and retained drafts. | Applied | `internal/browsertest/ux_member_list_state_test.go`, `internal/browsertest/ux_catalog_filter_columns_test.go`, `internal/browsertest/ux_transaction_list_state_test.go` | None |
| D08 | Saved views, columns, row menus, bulk actions, and filter chips | Browser checks cover client menus, file filters, member view and column changes with pending drafts, and engagement board switching through filtered history. | Applied | `internal/browsertest/ux_member_columns_test.go`, `internal/browsertest/ux_board_selection_history_test.go` | None |
| D09 | Tables, cards, scroll regions, and responsive layouts | Audit and webhook histories, workspace administration links, and long client timeline entries are checked at 320px. The full native-browser zoom visual check was skipped at the user's request. | Applied | `internal/browsertest/ux_home_cards_test.go`, `internal/browsertest/ux_timeline_layout_test.go` | None |
| D10 | Text, textarea, select, checkbox, radio, toggle, date, time, and currency inputs | Password reset, account preferences, credential scope and expiry errors, native date keyboard recovery, date/time ranges, and checkbox interaction are checked with and without JavaScript. | Applied | `internal/browsertest/ux_credential_fields_test.go`, `internal/browsertest/ux_native_date_keyboard_test.go`, `internal/browsertest/ux_form_widgets_test.go` | None |
| D11 | Entry picker, client picker, currency picker, and dependent fields | Transaction, engagement, and catalog pickers have keyboard and no-JavaScript checks. Stale stage and currency selections are rejected with recoverable drafts. | Applied | `internal/browsertest/ux_picker_accessibility_test.go`, `internal/browsertest/ux_picker_consumers_test.go`, `internal/browsertest/ux_catalog_currency_picker_test.go` | None |
| D12 | Notes editor, preview, inline editors, and split detail view | Keyboard cancellation and conflict recovery are checked for client and engagement editors. Native notes retry retains the draft; shared blur validation preserves server errors. | Applied | `internal/browsertest/ux_inline_keyboard_test.go`, `internal/browsertest/ux_client_detail_test.go` | None |
| D13 | Upload, progress, download, copy, and version controls | Native progress exposes its changing accessible value. Upload, export, and version interruptions and safe retries are checked; copy retains return context. | Applied | `internal/browsertest/ux_feedback_accessibility_test.go`, `internal/browsertest/ux_transfer_interruption_test.go`, `internal/browsertest/ux_version_interruption_test.go` | None |
| D14 | Loading indicators, status lines, alerts, toasts, and empty states | Client loading and no-results recovery, file upload feedback, and file and invitation empty-state recovery are browser-tested. | Applied | `internal/browsertest/ux_empty_states_test.go`, `internal/browsertest/ux_feedback_accessibility_test.go`, `internal/browsertest/ux_empty_feedback_test.go` | None |
| D15 | Client and notification live-update widgets | Both streams reconnect after interruptions and full offline mode. Client drafts survive recovery and notification replay avoids double-counting. | Applied | `internal/browsertest/ux_full_offline_test.go`, `internal/browsertest/ux_notifications_offline_test.go` | None |
| D16 | Theme, language, tabs, menus, disclosures, and local controls | Keyboard theme and language choices persist; account menus and client disclosures work without JavaScript and after swaps. No direct production use of the custom tabs atom was found. | Applied | `internal/browsertest/ux_account_menu_keyboard_test.go`, `internal/browsertest/ux_local_disclosures_test.go`, `internal/browsertest/ux_theme_preference_test.go` | None |

## Reusable atom inventory

The following groups map the remaining reusable elements by source file.
Presence of an atom does not prove that a production screen uses it or that
its states have been reviewed. Identify its consumers before changing it;
validate keyboard, accessible names, responsive behavior, and fallbacks where
the element is interactive.

| ID | Element files under `internal/web/components/atoms/` | Next action | Implementation status | Dependencies |
|---|---|---|---|---|
| C01 | `anchor`, `button`, `link`, `label`, `field`, `input`, `textarea`, `select`, `checkbox`, `radio`, `toggle`, `file_input`, `otp`, `validator` | Form labels, validation associations, keyboard controls, upload rejection, and nonsecret draft recovery have focused consumer browser checks. | Applied | None |
| C02 | `date_picker`, `time_slot_picker`, `filter`, `active_search`, `pagination`, `infinite_scroll`, `lazy_load` | Native date keyboard and date/time range recovery and pager history are checked. No direct production calls were found for custom picker, infinite-scroll, or lazy-load atoms. | Applied | None |
| C03 | `modal`, `drawer`, `dropdown`, `popover`, `collapse`, `accordion`, `tabs`, `menu`, `megamenu`, `sidebar`, `navbar`, `dock`, `fab` | The directly used dropdown atom and product dialogs and menus have keyboard and narrow-screen checks. No direct production calls were found for the other listed atoms. | Applied | None |
| C04 | `alert`, `badge`, `banner`, `indicator`, `loading`, `progress`, `radial_progress`, `skeleton`, `status`, `toast`, `tooltip` | Browser checks cover audit and client loading, upload progress, notification and session badges, and webhook delivery feedback in actual consumers. | Applied | None |
| C05 | `table`, `list`, `card`, `breadcrumbs`, `timeline`, `steps`, `stats`, `chart`, `scrollarea`, `resizable` | History tables, workspace cards, breadcrumbs, and long client timeline entries are checked at 320px. The full native-browser zoom visual check was skipped at the user's request. | Applied | None |
| C06 | `avatar`, `aura`, `carousel`, `chat`, `countdown`, `diff`, `divider`, `features`, `footer`, `hero`, `hover_3d_card`, `hover_gallery`, `join`, `kbd`, `mask` | No direct production consumer was found in authored templates; `Avatar` is composed inside the unused `Chat` atom. Reassess if a consumer is added. | Not applicable | None |
| C07 | `mockup_browser`, `mockup_code`, `mockup_phone`, `mockup_window`, `rating`, `stack`, `swap`, `testimonial`, `text_rotate`, `theme_controller` | `MockupCode` displays readable, headed recovery codes in `security.templ`; no direct production consumer was found for the other listed atoms. Screen-reader validation was skipped at the user's request. | Applied | None |

## Composed component inventory

Names below are `.templ` files under the named component directory. The
interaction-specific rows above describe behavior already in use.

| ID | Component files | Next action | Implementation status | Dependencies |
|---|---|---|---|---|
| C08 | `molecules/alerts`, `back_link`, `buttons`, `empty_state`, `highlight`, `linked_card`, `page_heading`, `skip_link`, `status_line`, `text_field` | Browser checks cover form error associations, empty-state recovery, pending status, webhook feedback, and shell keyboard navigation. | Applied | None |
| C09 | `molecules/currency_picker`, `entry_editor`, `entry_field`, `inline_editor`, `notes_editor` | Catalog, transaction, and engagement pickers, client and engagement editors, and catalog price conflict recovery are browser-tested. | Applied | None |
| C10 | `molecules/list_add_menu`, `list_column_heading`, `list_columns_menu`, `list_filter_menu`, `list_page_size`, `list_pager`, `list_row_menu`, `list_scope`, `list_search` | Browser checks cover client and file controls, member view and column recovery, and transaction picker draft recovery. | Applied | None |
| C11 | `organisms/account_header`, `dashboard_header`, `home_navigation`, `navigation`, `settings_sidebar` | Owner, member, and settings mobile navigation, keyboard order, focus return, and no-JavaScript fallback are checked. Screen-reader validation was skipped at the user's request. | Applied | None |
| C12 | `organisms/list_actions`, `list_filters`, `list_screen`, `list_table`, `list_views` | Client, file, engagement, member, transaction, and mobile invitation consumers have focused browser checks. Invitations have no search or filter history controls. | Applied | None |
| C13 | `templates/head`, `workspace` | Settings and public login shells have 320px keyboard and no-JavaScript checks. Native login and list search remain usable when Alpine or htmx fails; CSP is checked. | Applied | None |

## Applied interactions with focused checks

These rows record the checked behavior, not every state of the parent page.
The source and test paths refer to the implementation worktree.

| ID | Interaction | Applied behavior | Implementation status | Evidence |
|---|---|---|---|---|
| V01 | Client list search and saved views | Search updates in place, retains current sort and saved-view context, and protects an unsubmitted view name. | Applied | `internal/browsertest/clients_list_test.go` |
| V02 | File and member list search | Search updates in place with one request. File selection and unsubmitted member-role changes remain protected. | Applied | `internal/browsertest/files_test.go`, `internal/browsertest/members_test.go` |
| V03 | Currency search | Search retains the settings draft and allows recovery from failed requests. | Applied | `internal/browsertest/catalog_currency_test.go` |
| V04 | Transaction list | Search, sorting, paging, and picker state retain current context. Ordinary search and sorting work without JavaScript. | Applied | `internal/browsertest/transactions_test.go` |
| V05 | Action queue | Filtering and paging retain URL state. Unsubmitted rescheduling drafts are protected, and native completion remains available. | Applied | `internal/browsertest/action_queue_test.go` |
| V06 | Scheduling and engagement mobile controls | Focused checks cover narrow booking recovery, engagement controls, long names, and native bulk actions. | Applied | `internal/browsertest/scheduling_test.go`, `internal/browsertest/engagement_responsive_test.go` |
| V07 | Audit and webhook history | History tables provide keyboard-focusable scrolling and localized instructions at narrow widths without JavaScript. | Applied | `internal/browsertest/history_responsive_test.go` |
| V08 | Security factors and passkeys | Factor removal requires confirmation, security errors retain controls, and unsupported passkey enrollment is explained. | Applied | `internal/web/auth_journeys_test.go`, `internal/browsertest/security_recovery_test.go`, `internal/web/assets/mfa.test.mjs` |
| V09 | Notification stream | Focused tests cover disconnect, terminal failure, pending updates, and replay after reconnect. | Applied | `internal/web/assets/notifications.test.mjs`, `internal/browsertest/admin_test.go` |
| V10 | Restricted workspace dashboard | Restricted client features do not break the home page or appear in its navigation. Unexpected dashboard errors remain visible as failures. | Applied | `internal/web/ux_pending_clients_test.go` |
| V11 | Failed transaction pickers | Entry and inline remote search failures preserve the query and restore focus to the native search control. | Applied | `internal/web/assets/entry-field.test.mjs`, `internal/browsertest/ux_pending_components_test.go` |
| V12 | File copy and downloads | Copy retains validated return context; version downloads, missing files, and access restrictions are checked. | Applied | `internal/web/ux_pending_files_test.go`, `internal/browsertest/ux_pending_files_test.go` |
| V13 | Account profile validation | Native profile validation preserves non-secret fields; the profile error response does not echo an injected password field. | Applied | `internal/web/ux_pending_identity_test.go`, `internal/browsertest/ux_pending_identity_test.go` |
| V14 | Client and notification streams | Real browser tests cover stream interruptions and full offline recovery. Client drafts survive; notification counts do not double-count replayed events. | Applied | `internal/browsertest/ux_full_offline_test.go`, `internal/browsertest/ux_notifications_offline_test.go` |
| V15 | Intake copy | Clipboard failure leaves the link selected for manual copy; the copy button is hidden without JavaScript. | Applied | `internal/browsertest/ux_pending_intake_test.go` |
| V16 | Narrow and forced-colors samples | Client and account samples use keyboard focus and accessible-name checks in emulated forced colors; the 320px native drawer works without JavaScript. | Applied | `internal/browsertest/ux_pending_forced_colors_test.go`, `internal/browsertest/ux_pending_components_test.go` |
| V17 | Booking conflict | A delayed conflicting booking preserves the rejected draft; an adjacent booking succeeds after retry. | Applied | `internal/browsertest/ux_pending_scheduling_test.go` |

## Cross-cutting implementation plan

| ID | Pattern or validation | Implemented behavior and next action | Implementation status | Evidence | Dependencies |
|---|---|---|---|---|---|
| X01 | Partial swaps and inline saves | Client, catalog, engagement, and transaction editing retain drafts and errors in focused checks. Catalog price conflicts retain the draft and allow retry. | Applied | `internal/web/components/molecules/inline_editor.templ`, `internal/browsertest/ux_catalog_price_conflict_test.go` | None |
| X02 | URL and history | Client, file, member, engagement, catalog, and transaction list journeys retain applicable query context through Back and Forward. Engagement search protects newer drafts from older responses. | Applied | `internal/browsertest/ux_engagement_history_test.go`, `internal/browsertest/ux_catalog_filter_columns_test.go`, `internal/browsertest/ux_transaction_list_state_test.go` | None |
| X03 | Multi-region updates | Client filter, saved-view, and column context survives deferred concurrent refresh. Catalog filtering, sorting, and history retain correct rows; catalog does not offer column configuration. | Applied | `internal/browsertest/ux_list_oob_test.go`, `internal/browsertest/ux_catalog_filter_columns_test.go` | None |
| X04 | Debounce, loading, and request synchronization | Client, file, and engagement browser journeys cover delayed or superseded searches, loading, failure recovery, and latest-result correctness. | Applied | `internal/browsertest/ux_file_search_race_test.go`, `internal/browsertest/ux_engagement_history_test.go`, `internal/browsertest/ux_list_failure_states_test.go` | None |
| X05 | Preserved state | Client and engagement drafts, file selection, member role changes, and transaction picker drafts are protected through tested updates and recovery. | Applied | `internal/browsertest/ux_full_offline_test.go`, `internal/browsertest/ux_member_list_state_test.go`, `internal/browsertest/ux_transaction_list_state_test.go` | None |
| X06 | Progressive loading | Audit history provides loading feedback, failure recovery, retry, and a no-JavaScript fallback. Add other lazy regions only where the interaction benefits users. | Applied | `internal/browsertest/ux_lazy_history_test.go`, `internal/web/audit.templ` | None |
| X07 | Boosted navigation | Workspace-home stage pagination uses htmx 4 boosted links with loading feedback and retains the shell. Browser checks cover title, focus, Back/Forward, errors, redirects, and the no-JavaScript fallback. Other workspace navigation remains ordinary links. | Applied | `internal/browsertest/dashboard_navigation_test.go`, `internal/web/assets/dashboard-navigation.js` | None |
| X08 | Swap transitions | Catalog status filters use an htmx view transition with a 120ms duration. Reduced-motion mode disables the transition animations. Browser checks cover filtering, keyboard use, and history in both modes. | Applied | `internal/browsertest/ux_catalog_filter_columns_test.go`, `internal/web/assets/app.css` | None |
| X09 | Preloading | With the user's approval, dashboard stage pagination warms a token-free private fragment on intent. Every use rechecks authorization and validates the exact content; changed content returns 200, unchanged content 304. Full pages and errors remain no-store. The browser may retain the private fragment locally. | Applied | `internal/web/dashboard_fragment_cache_test.go`, `internal/browsertest/dashboard_navigation_test.go` | None |
| X10 | Load more | Main lists retain numbered pagination at the user's direction. No load-more control is implemented. Audit history remains limited to the latest 100 events by ADR 0006. | Not applicable | `docs/decisions/0006-workspace-audit-history.md`, `internal/files/service.go` | None |
| X11 | Optimistic updates | Marking a notification read gives immediate feedback, restores the unread state on failure, and allows retry. A successful response reloads server-confirmed state. Financial, security, and irreversible actions remain server-confirmed. | Applied | `internal/web/assets/notifications.test.mjs`, `internal/browsertest/ux_notifications_offline_test.go` | None |
| X12 | Local feedback | Client row disclosures and account menus support keyboard operation and native fallback. Theme and language choices persist; disclosures reinitialize after swaps. | Applied | `internal/browsertest/ux_local_disclosures_test.go`, `internal/browsertest/ux_account_menu_keyboard_test.go` | None |
| X13 | htmx 4 lifecycle and errors | Shared handlers use htmx 4 events. Focused checks cover response safety, canceled or failed searches, loading cleanup, and successful retry. | Applied | `internal/browsertest/ux_htmx_abort_test.go`, `internal/web/assets/htmx-transport.test.mjs` | None |
| X14 | Offline and live-update recovery | Both streams recover after full offline mode without double-counting. Offline drafts survive submission failure and retry; notes also recover after a concurrent-edit conflict. | Applied | `internal/browsertest/ux_offline_submit_test.go`, `internal/browsertest/ux_offline_editor_test.go`, `internal/browsertest/ux_notifications_offline_test.go` | None |
| X15 | Accessibility | Keyboard, 320px, emulated forced-colors, and reduced-motion checks cover selected client and account samples. Screen-reader and full native-browser zoom validation were skipped at the user's request. | Applied | `internal/browsertest/ux_pending_forced_colors_test.go`, `docs/accessibility.md` | None |
| X16 | Failure and permission coverage | Focused checks cover credentials, invitations, webhooks, export, audit, managed workspaces, stage validation, and stale member-removal denial followed by authorized recovery. | Applied | `internal/browsertest/ux_route_failure_recovery_test.go`, `internal/browsertest/ux_denied_recovery_test.go` | None |
| X17 | Field performance | Production usage evidence was waived at the user's request. Real-user INP, server response, and task-completion time were not measured; synthetic timings are not field INP. | Not applicable | `docs/ui-measurement-workspace.md` | None |
| X18 | Server and main-thread performance | Notes-editor assets load only on client and engagement pages, including dynamic editors. Login and account pages do not request them. No field-performance gain is claimed. | Applied | `internal/browsertest/notes_editor_test.go`, `internal/browsertest/modal_consistency_test.go` | None |
| X19 | Stable layout and motion | Spanish long names and timeline text fit at 320px. Delayed search and portrait, square, and landscape notes images reserve stable space under reduced motion; images use a 16:9 contain box. | Applied | `internal/browsertest/ux_layout_stability_test.go`, `internal/browsertest/ux_image_layout_test.go`, `internal/browsertest/ux_long_localization_test.go` | None |
| X20 | Security and privacy | Keep credentials and one-time material out of speculative requests, persistent drafts, browser history caches, and logs. Keep consent and sensitive writes server-confirmed. | Applied | `docs/htmx-review-438.md` | None |

## Parallel work graph

The independent lanes can start together. An edge to integration means that
the coordinator incorporates and verifies that lane's completed changes.
Prerequisite gates block only the named work, not the other lanes.

```mermaid
flowchart LR
  Dispatch["Dispatch independent lanes"] --> Shell["Shell and navigation"]
  Dispatch --> Clients["Clients"]
  Dispatch --> Engagement["Engagement"]
  Dispatch --> Commerce["Catalog and transactions"]
  Dispatch --> Intake["Intake"]
  Dispatch --> Files["Files"]
  Dispatch --> Admin["Workspace administration"]
  Dispatch --> Identity["Account and live streams"]
  Dispatch --> Shared["Shared components"]
  Dispatch --> Evidence["Cross-cutting evidence"]
  Shell --> Integrate["Integrate and verify completed slices"]
  Clients --> Integrate
  Engagement --> Integrate
  Commerce --> Integrate
  Intake --> Integrate
  Files --> Integrate
  Admin --> Integrate
  Identity --> Integrate
  Shared --> Integrate
  Evidence --> Integrate
  Migration["Price revision migration: applied"] --> Price["P13 price conflict recovery: applied"]
  Price --> CatalogDialogs["D03 price dialog recovery"]
  Price --> EditorPrices["C09 and X01 price editing"]
  Issuer["Public demo issuer rejection and local retry: verified"] --> OIDC["A02 provider-failure coverage: applied"]
  WebAuthn["Linked-provider error test passed; native cancellation skipped"] --> SecurityCancel["A09 security coverage: applied"]
  DownloadUI["Native download UI validation: skipped by user"] --> Export["W14 export checks: applied"]
  CurrencyRevision["Currency revision guard: applied"] --> Currency["W03 stale-write protection: applied"]
  LimitsRevision["Conditional limits API: applied"] --> Limits["W22 API stale-write protection: applied"]
  FeatureRevision["Feature revision migration: applied"] --> Features["W23 browser stale action protection: applied"]
  PostmarkLookup["Postmark acceptance lookup"] --> ManagedDelivery["W18 provider-supported recovery"]
  DurableStatus["Durable authority for unsupported or expired records"] --> RemainingDelivery["W18 remaining exact outcomes"]
  AssistiveTech["Screen-reader validation: skipped by user"] --> ErrorFocus["A14 error-page checks: applied"]
  AssistiveTech --> DrawerAccess["D01 navigation checks: applied"]
  AssistiveTech --> ShellAccess["C11 shell checks: applied"]
  AssistiveTech --> RecoveryCodes["C07 recovery-code checks: applied"]
  AssistiveTech --> Accessibility["X15 accessibility checks: applied"]
  Zoom["Full native-browser zoom validation: skipped by user"] --> Accessibility
  Zoom --> TablesZoom["D09 responsive table checks: applied"]
  Zoom --> AtomZoom["C05 table and timeline checks: applied"]
  Telemetry["Production telemetry not available"] --> INP["X17 field measurement: waived by user"]
  NavigationProof["Dashboard navigation, history, focus and error checks: verified"] --> Boost["X07 boosted navigation: applied"]
  MotionProof["Catalog motion and reduced-motion checks: verified"] --> Transition["X08 transitions: applied"]
  PrefetchProof["Dashboard authorization, content and cache revalidation: verified"] --> Preload["X09 private fragment preloading: applied"]
  UsageProof["Main lists retain numbered pagination: user decision"] --> LoadMore["X10 load more: not applicable"]
  RollbackProof["Notification rollback and retry: verified"] --> Optimistic["X11 optimistic updates: applied"]
  SlowJourney["Unnecessary notes-editor asset requests: verified"] --> Performance["X18 targeted performance work: applied"]
```

| Lane | Primary rows | Ownership and coordination |
|---|---|---|
| Shell and navigation | P01–P02, D01, C11, C13 | Own workspace shell and navigation. Coordinate `handler.go` and `localization.go` with the integration owner. |
| Clients | P03–P06, D02 | Own client pages, fields, and their focused tests. Ask the shared-components owner for shared picker or list changes. |
| Engagement | P07–P12, D04 | Own engagement, board, stage, and action-queue pages. Coordinate shared list changes with the shared-components owner. |
| Catalog and transactions | P13–P17, D03, D05, E02, W03 | Own catalog, scheduling, transactions, and currency settings. P13's migration gate applies only to price conflict recovery. |
| Intake | P18–P19 | Own intake settings and public intake pages. Coordinate client creation and email-authority changes with their lane owners. |
| Files | P20–P22, D13, E03–E04 | Own file pages, operations, and tests. Keep browser mid-transfer interruption distinct from lost-response recovery. |
| Workspace administration | W01–W02, W04–W23 | Own settings and managed-workspace pages. Within the lane, assign one owner for each shared template, including `webhooks.templ` and `credential_settings.templ`. |
| Account and live streams | A01–A15, D15, E01 | Own authentication, account, invitations, notifications, and stream tests. Coordinate client-stream changes with Clients and shared JavaScript with the integration owner. |
| Shared components | C01–C10, C12, D06–D12, D14, D16, X01–X06, X12–X13, X19–X20 | Own shared atoms, molecules, list components, and their focused tests. Validate affected consumers with their lane owners. |
| Cross-cutting evidence | X07–X11, X14–X18 | Own evidence gathering and accessibility or performance checks. Do not turn conditional items into implementation tasks without their stated gate. |

Assign each file to one writer at a time. The integration owner controls
`internal/web/assets/alpine-components.js`, shared shell and routing files,
generated `*_templ.go` files, and this map. Other lanes propose changes to
those files rather than editing them concurrently. The owner generates
templates and runs affected cross-lane checks after each integration batch.
Use isolated fixtures and separate test processes for parallel browser work.

## Verification and sequencing

1. Pick a row and establish its fixture, permissions, viewport, locale, and
   baseline. Do not treat an untested state as a defect.
2. Implement the smallest supported change and preserve native behavior,
   authorization, user input, and error recovery.
3. Run the focused handler, JavaScript, and browser checks for that row. Check
   empty, loading, success, error, permission, keyboard, mobile, and
   no-JavaScript states where applicable.
4. Record the checks and update the row's status. Verify privacy, authorization,
   and recovery for speculative or optimistic interactions. Do not claim field
   performance gains without measurements.

The focused browser work already covers selected client, file, member,
transaction, queue, scheduling, engagement, audit, webhook, security, and
notification journeys. It does not establish complete route, screen-reader,
offline, production-performance, locale, theme, or browser coverage.
