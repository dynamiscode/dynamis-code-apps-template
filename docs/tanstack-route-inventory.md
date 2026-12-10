# TanStack UI route inventory

Status: planning artifact; no application routes or UI have been implemented.

The current Go router has **72 distinct rendered screen/state families**. Each row below maps one screen to one page ticket. Count aliases as one screen when they invoke the same handler and page family; count separate editor modes and page states separately when the user-facing workflow differs. Exclude redirects, protocol callbacks, SSE, data endpoints, downloads, and mutations from the page count.

Canonical paths are proposals for TanStack Start, not a promise to preserve old URLs. Use workspace short IDs in workspace paths. All Go authorization remains authoritative and is rechecked for each private UI API operation.

## Global, account, and invitation — 22 screens

| # / ticket | Screen | Current GET route | Proposed canonical route | Access and visible states |
|---|---|---|---|---|
| 01 / DCS-368 | Public intake | `/intake/{token}` | `/intake/$token` | Public token; open, unavailable/expired, invalid submission, generic confirmation. |
| 02 / DCS-355 | Sign-in | `/login` | `/login` | Public; credentials, errors, safe return, MFA/OIDC handoff. |
| 03 / DCS-358 | MFA challenge | `/mfa` | `/mfa` | Partial-auth session; TOTP, recovery code, passkey, cancel, invalid/expired challenge. |
| 04 / DCS-354 | First-owner setup | `/setup` | `/setup` | Public setup gate; available/unavailable, validation, completion. |
| 05 / DCS-367 | OAuth authorization | `/oauth/authorize` | `/oauth/authorize` | Authenticated consent; valid/denied/invalid request. Registered only when MCP resource is configured. |
| 06 / DCS-362 | Account | `/account` | `/account` | Authenticated current user; profile, theme, notification preferences, validation. |
| 07 / DCS-361 | Email verification | `/account/verify-email/{secret}` | `/account/verify-email/$token` | Public token flow; valid, expired, already-complete, failure. |
| 08 / DCS-359 | Password-reset request | `/password-reset` | `/password-reset` | Public; request form and generic confirmation. |
| 09 / DCS-360 | Password-reset token | `/password-reset/{secret}` | `/password-reset/$token` | Public valid-token flow; invalid/expired token, validation, success. |
| 10 / DCS-366 | Notifications inbox | `/notifications` | `/notifications` | Authenticated; unread/read, empty, paginated. SSE updates are a separate non-page contract. |
| 11 / DCS-352 | Workspace selection | `/` | `/` | Authenticated; one workspace resolves directly, many show picker, none show permitted create/join or empty state. |
| 12 / DCS-370 | Recoverable workspaces | `/recoverable-workspaces` | `/workspaces/recoverable` | Authenticated eligible user; list, recover confirmation, unavailable/recovery error. |
| 13 / DCS-369 | Workspace-creator administration | `/instance/workspace-allowances` | `/admin/workspace-allowances` | Instance administrator with MFA; allowance values and validation. |
| 14 / DCS-363 | Session management | `/sessions` | `/account/sessions` | Authenticated current user; active sessions, current session, revoke action and errors. |
| 15 / DCS-364 | Security settings | `/security` | `/account/security` | Authenticated current user; TOTP/passkey state, add/remove, recovery and errors. |
| 16 / DCS-365 | Account language | `/settings/language` | `/account/language` | Authenticated current user; automatic, English, Spanish. |
| 17 / DCS-387 | Invitation landing | `/invitations/{secret}` | `/invitations/$token` | Invitation secret; existing/new account, invited email and offered role, expired/unavailable. |
| 18 / DCS-382 | Invitation email proof | `/invitations/{secret}/verify` | `/invitations/$token/verify` | New-account invitation proof; valid/invalid/expired email token and safe continuation. |
| 19 / DCS-388 | Invitation continuation | `/invitations/continue` | `/invitations/continue` | Authenticated invitation handoff; accepted, denied, stale, or unavailable invitation. |
| 20 / DCS-389 | Managed-invitation start | `/managed-invitations/{secret}` | `/managed-invitations/$token` | Managed-workspace invitation secret; start, expired, already-used. |
| 21 / DCS-390 | Managed-invitation continuation | `/managed-invitations/continue` | `/managed-invitations/continue` | Account/sign-in handoff; valid, denied, expired, safe return. |
| 22 / DCS-391 | Managed-invitation verification | `/managed-invitations/verify/{secret}` | `/managed-invitations/verify/$token` | Email-proof token; valid, invalid, expired, completion. |

## Managed-workspace pages and workspace home — 10 screens

| # / ticket | Screen | Current GET route | Proposed canonical route | Access and visible states |
|---|---|---|---|---|
| 23 / DCS-373 | Workspace deletion | `/workspaces/{workspaceId}/settings/deletion` | `/workspaces/$workspaceId/settings/deletion` | Workspace owner; confirm/cancel, blocked or failed deletion. |
| 24 / DCS-374 | Managed-workspace overview | `/workspaces/{workspaceId}/settings/managed-workspaces` | `/workspaces/$workspaceId/settings/managed-workspaces` | Managing owner/admin; empty/list states and applicable delegated-management controls. |
| 25 / DCS-375 | Management presets | `/workspaces/{workspaceId}/settings/managed-workspaces/presets` | `/workspaces/$workspaceId/settings/managed-workspaces/presets` | Managing owner/admin; list, empty state, unavailable preset. |
| 26 / DCS-376 | Preset editor: invitation mode | `/workspaces/{workspaceId}/settings/managed-workspaces/presets/invite` | `/workspaces/$workspaceId/settings/managed-workspaces/presets/invitations/new` | Managing owner/admin; invite-specific preset fields, validation, safe submit. |
| 27 / DCS-377 | Preset editor: target mode | `/workspaces/{workspaceId}/settings/managed-workspaces/presets/apply/{targetId}` | `/workspaces/$workspaceId/settings/managed-workspaces/presets/apply/$targetId` | Managing owner/admin; target workspace, snapshot application, invalid/stale target. |
| 28 / DCS-378 | Managed grants | `/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/grants`; alias `/workspaces/{workspaceId}/settings/management` | `/workspaces/$workspaceId/settings/managed-workspaces/$targetId/grants` | Applicable management grant; view/edit exercise and delegation rights, denied/stale state. Aliases merge into one screen. |
| 29 / DCS-379 | Managed connections | `/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/connections` | `/workspaces/$workspaceId/settings/managed-workspaces/$targetId/connections` | Applicable management grant; connection list, edit/apply, invalid or unavailable target. |
| 30 / DCS-380 | Managed limits | `/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/limits`; alias `/workspaces/{workspaceId}/settings/management/limits` | `/workspaces/$workspaceId/settings/managed-workspaces/$targetId/limits` | Applicable management grant; limits and validation. Aliases merge into one screen. |
| 31 / DCS-381 | Managed features | `/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/features`; alias `/workspaces/{workspaceId}/settings/management/features` | `/workspaces/$workspaceId/settings/managed-workspaces/$targetId/features` | Applicable management grant; feature state, restriction and error states. Aliases merge into one screen. |
| 32 / DCS-353 | Workspace home / resume dashboard | `/workspaces/{workspaceId}` | `/workspaces/$workspaceId` | Workspace resource reader; due/overdue actions, open-stage counts, shortcuts, and up to five readable client/engagement activity events. No client totals, transaction summaries, or cross-workspace analytics. |

## Workspace product pages — 22 screens

| # / ticket | Screen | Current GET route | Proposed canonical route | Access and visible states |
|---|---|---|---|---|
| 33 / DCS-403 | Transaction settings overview | `/workspaces/{workspaceId}/settings/transactions` | `/workspaces/$workspaceId/settings/transactions` | Transactions-enabled workspace; overview and read/write permissions. |
| 34 / DCS-404 | Expense categories | `/workspaces/{workspaceId}/settings/transactions/categories` | `/workspaces/$workspaceId/settings/transactions/categories` | Transactions-enabled; add/rename/archive, history retention, validation. |
| 35 / DCS-405 | Payment methods | `/workspaces/{workspaceId}/settings/transactions/methods` | `/workspaces/$workspaceId/settings/transactions/payment-methods` | Transactions-enabled; add/rename/enable/disable; at least one method stays enabled. |
| 36 / DCS-406 | Transactions list | `/workspaces/{workspaceId}/transactions` | `/workspaces/$workspaceId/transactions` | Transactions-enabled; search, filters, sort, pagination, create, list-context detail/correction states. |
| 37 / DCS-407 | Catalog | `/workspaces/{workspaceId}/catalog` | `/workspaces/$workspaceId/catalog` | Catalog-enabled; active/archived, empty, create/edit/archive, price validation. |
| 38 / DCS-409 | Resource schedule | `/workspaces/{workspaceId}/scheduling` | `/workspaces/$workspaceId/scheduling` | Scheduling-enabled; workspace time zone, booking, overlap/out-of-hours, read-only state. |
| 39 / DCS-410 | Engagement-stage settings | `/workspaces/{workspaceId}/engagement-stages` | `/workspaces/$workspaceId/settings/engagement-stages` | Workspace stage readers; owner/admin editing, reorder, archive, empty and stale-snapshot confirmation. |
| 40 / DCS-411 | Intake settings | `/workspaces/{workspaceId}/intake` | `/workspaces/$workspaceId/settings/intake` | Authorized workspace owner/admin; public link, consent text, enabled/disabled, no-open-stage state. |
| 41 / DCS-412 | Clients list | `/workspaces/{workspaceId}/clients` | `/workspaces/$workspaceId/clients` | Client readers; search, filters, sorting, paging, empty and archived states. |
| 42 / DCS-413 | New client | `/workspaces/{workspaceId}/clients/new` | `/workspaces/$workspaceId/clients/new` | Client writer; required fields, optional details, validation, duplicate warning, discard confirmation. |
| 43 / DCS-414 | Client write result | `/workspaces/{workspaceId}/clients/result` | `/workspaces/$workspaceId/clients/result` | Authorized writer; success, conflict/recovery, missing result. |
| 44 / DCS-415 | Client detail | `/workspaces/{workspaceId}/clients/{clientId}` | `/workspaces/$workspaceId/clients/$clientId` | Client reader/writer; contact/custom values, related engagements, timeline, archived and empty states. |
| 45 / DCS-421 | Engagement detail | `/workspaces/{workspaceId}/clients/{clientId}/engagements/{engagementId}` | `/workspaces/$workspaceId/engagements/$engagementId` | Engagement reader/writer; stage, activity, notes, action, quote, agreement, assignee, invalid/stale edits. |
| 46 / DCS-417 | Engagement list | `/workspaces/{workspaceId}/engagements` | `/workspaces/$workspaceId/engagements` | Engagement reader/writer; search, stage/assignee filters, sorting, paging, bulk move, empty state. |
| 47 / DCS-418 | New engagement | `/workspaces/{workspaceId}/engagements/new` | `/workspaces/$workspaceId/engagements/new` | Engagement writer; client selection, name, stage, notes, invalid input, no-open-stage state. |
| 48 / DCS-419 | Engagement board | `/workspaces/{workspaceId}/engagements/board` | `/workspaces/$workspaceId/engagements/board` | Engagement reader/writer; stage groups, empty columns, move confirmation, permission-hidden controls. |
| 49 / DCS-420 | Due-action queue | `/workspaces/{workspaceId}/engagements/due` | `/workspaces/$workspaceId/engagements/actions` | Action reader/writer; overdue/today/upcoming/undated/completed, owner filters, paging, reschedule/complete/reopen and stale conflicts. |
| 50 / DCS-416 | Client-field settings | `/workspaces/{workspaceId}/client-fields` | `/workspaces/$workspaceId/settings/client-fields` | Client-field administrator; create/archive/restore/delete, options, invalid and in-use states. |
| 51 / DCS-422 | Files list | `/workspaces/{workspaceId}/files` | `/workspaces/$workspaceId/files` | Files-enabled workspace; upload/list/download, operation progress/error, permission-hidden controls. |
| 52 / DCS-383 | File copy | `/workspaces/{workspaceId}/files/{fileId}/copy` | `/workspaces/$workspaceId/files/$fileId/copy` | Files reader/writer; copy destination, confirmation/result, invalid or unavailable file. |
| 53 / DCS-401 | File versions | `/workspaces/{workspaceId}/files/{fileId}/versions` | `/workspaces/$workspaceId/files/$fileId/versions` | Files-enabled workspace; version history, version upload, empty and failure states. |
| 54 / DCS-426 | Files export settings | `/workspaces/{workspaceId}/settings/management/features/files` | `/workspaces/$workspaceId/settings/files/export` | Applicable workspace/management permission; export feature state and validation. |

## Workspace administration — 18 screens

| # / ticket | Screen | Current GET route | Proposed canonical route | Access and visible states |
|---|---|---|---|---|
| 55 / DCS-371 | Settings landing | `/workspaces/{workspaceId}/settings` | `/workspaces/$workspaceId/settings` | Workspace member; role-filtered settings links and feature availability. |
| 56 / DCS-408 | Currency settings | `/workspaces/{workspaceId}/settings/currencies` | `/workspaces/$workspaceId/settings/currencies` | Currency reader; owner/admin writes, enabled list, default selection, validation. |
| 57 / DCS-424 | Roles list | `/workspaces/{workspaceId}/settings/roles` | `/workspaces/$workspaceId/settings/roles` | Role reader/administrator; list, empty, permission-filtered actions. |
| 58 / DCS-425 | Role detail | `/workspaces/{workspaceId}/settings/roles/{roleId}` | `/workspaces/$workspaceId/settings/roles/$roleId` | Role administrator; permission matrix, not-found, save/conflict states. |
| 59 / DCS-384 | Members | `/workspaces/{workspaceId}/settings/members` | `/workspaces/$workspaceId/settings/members` | Member reader/administrator; filters, sorting, paging, role/removal controls, ownership restrictions. |
| 60 / DCS-385 | Ownership transfer | `/workspaces/{workspaceId}/ownership` | `/workspaces/$workspaceId/settings/ownership` | Current owner; fresh authentication, recipient acceptance, pending/failed transfer. |
| 61 / DCS-386 | Invitation administration | `/workspaces/{workspaceId}/settings/invitations` | `/workspaces/$workspaceId/settings/invitations` | Invitation manager; create/resend/revoke/copy, verification, expired and invalid states. |
| 62 / DCS-392 | API tokens | `/workspaces/{workspaceId}/settings/tokens` | `/workspaces/$workspaceId/settings/tokens` | Current-user token permissions; create secret once, revoke, empty/revoked states. |
| 63 / DCS-393 | Member tokens | `/workspaces/{workspaceId}/settings/member-tokens` | `/workspaces/$workspaceId/settings/member-tokens` | Authorized member-token manager; list, create/revoke, role and validation errors. |
| 64 / DCS-394 | Webhooks | `/workspaces/{workspaceId}/settings/webhooks` | `/workspaces/$workspaceId/settings/webhooks` | Owner/admin; create/rotate/delete, secret once, redacted history, missing-encryption warning. |
| 65 / DCS-395 | Webhook deliveries | `/workspaces/{workspaceId}/settings/webhooks/{webhookId}/deliveries` | `/workspaces/$workspaceId/settings/webhooks/$webhookId/deliveries` | Webhook reader; redacted delivery history, missing/invalid webhook. |
| 66 / DCS-396 | Email settings | `/workspaces/{workspaceId}/settings/email` | `/workspaces/$workspaceId/settings/email` | Owner/admin; provider/sender setup, read-only provider check, preserve stored secret, failure feedback. |
| 67 / DCS-397 | Intake email authority | `/workspaces/{workspaceId}/settings/intake-email-authority` | `/workspaces/$workspaceId/settings/authorities/intake-email` | Authorized owner/admin; authority selection, unavailable integration, validation. |
| 68 / DCS-398 | Reminder authority | `/workspaces/{workspaceId}/settings/reminder-authority` | `/workspaces/$workspaceId/settings/authorities/reminders` | Authorized owner/admin; authority selection, unavailable integration, validation. |
| 69 / DCS-399 | Provisioning | `/workspaces/{workspaceId}/settings/provisioning` | `/workspaces/$workspaceId/settings/provisioning` | Owner/admin; SCIM endpoint, credential shown once, rotate/revoke and confirmation. |
| 70 / DCS-400 | Workspace export settings | `/workspaces/{workspaceId}/settings/export` | `/workspaces/$workspaceId/settings/export` | Authorized export user; configure/export, private download handoff, errors. |
| 71 / DCS-402 | Audit history | `/workspaces/{workspaceId}/settings/audit` | `/workspaces/$workspaceId/settings/audit` | `AuditRead`; read-only, paginated history and empty state. |
| 72 / DCS-372 | General settings | `/workspaces/{workspaceId}/settings/general` | `/workspaces/$workspaceId/settings/general` | Owner/admin; workspace details and locale fallback, validation and save result. |

## Non-page migration contracts

These remain separate work items; they are not rendered pages and do not inflate the 72-screen count.

- **DCS-356 — OIDC sign-in initiation:** redirect/protocol handling, provider availability, state and safe return path. Current route: `/auth/oidc/{providerId}`.
- **DCS-357 — OIDC callback:** provider result, state validation, login/session handoff, workspace access and safe redirect. Current route: `/auth/oidc/{providerId}/callback`.
- **DCS-423 — Saved list-view preferences:** create/update/apply/delete/rename/default, filters/columns and URL state are controls embedded in list screens, not a standalone page.
- Other non-page contracts to retain in Go or proxy through the BFF: locale-cookie redirect; notification/client SSE; transaction client-options/totals; file-operation APIs; upload/download streams; workspace-export download; and all state-changing requests.
- No current workspace-import GET page is registered. DCS-401 is reassigned to the missing File versions screen. Do not add an import page unless a separately verified product requirement exists.

## Reconciliation and coverage

- DCS-352 through DCS-426 contains 72 page tickets mapped above and three non-page contract tickets (DCS-356, DCS-357, DCS-423).
- DCS-332 through DCS-349 remain canceled as superseded grouping tickets.
- DCS-319 owns this source inventory; DCS-322 owns route/ticket reconciliation; DCS-350 remains blocked until every page owner and non-page contract is complete.
- Workspace paths are private; current Go checks return 404 for malformed/unknown/non-member workspace IDs and 403 for missing permission. TanStack forwards the Go-issued opaque session and does not make authorization decisions.
- Route registrations and page facts: `internal/web/handler.go:187-423`, `internal/web/invitations.go:34-36`, and `docs/web.md`. Aliases and distinct states are supported by their named page handlers, including `transactions_settings.go:31-36`, `management_preset_apply.go:34-44,197-200`, `files_copy.go:79-83`, and `files_versions.go:47-50`.
