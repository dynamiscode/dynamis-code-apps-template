# DCS-497 rendered browser evidence

- **Ticket**: DCS-497 — Audit assistant actions
- **Branch**: `dcs-483-ai-assistant` (integration)
- **Tested revision**: `988dab7817790c9fba99fa7968259994a507fde5` (merged integration revision of DCS-497 onto DCS-494; feature commit `0e61f5bf`)
- **Tested at**: 2026-12-16T09:22:26Z (re-driven on merged revision)
- **Environment**: disposable local stack with isolated SQLite database and synthetic users/records. Go UI backend on `127.0.0.1:19870`, built TanStack Start frontend on `127.0.0.1:19890`, and a deterministic local fake worker on `127.0.0.1:19910` that calls the real private worker protocol. The fake worker uses the synthetic model `gpt-approved` and synthetic provider key only; no real provider, network, money, Temporal service, or deployment calls were made. `AI_ACTIVATION_VERIFIED=true` was set for this disposable run only.
- **Accounts**: owner `dcs497-owner@example.invalid` (multi-workspace owner); authorized read-only auditor `dcs497-reader@example.invalid` (custom role with `workspace:read`, `members:read`, `audit:read`); denied member `dcs497-denied@example.invalid` (member role without `audit:read`). All synthetic data and passwords are test-only.

## Journey and observed outcomes

| Step | Action | Observed outcome | Evidence |
| --- | --- | --- | --- |
| 1 | Owner configures an approved model, enables AI, then opens Ask AI and sends real prompts handled by the deterministic fake worker. | Owner creates private conversations and invokes supported `clients_update_v1` proposals through the real Go services. Pending, rejected, invalid-argument, ambiguous-outcome and approved-executed runs are recorded. Approved execution updates client id 1 to version 2 through the supported client update use case. | `00-owner-assistant-approval.png`, `db-verification.json` |
| 2 | Owner deletes the failed private conversation from the Conversations page. | Conversation messages are removed (`ai_messages` count 0) and `assistant.conversation.deleted` is recorded; assistant audit row count does not shrink (14 before, 15 after). | `db-verification.json`, step `conversation-deleted-audit-preserved` in `browser-drive.json` |
| 3 | Owner opens Settings → Audit history on desktop (1280×900). | Newest-first history includes AI actions with accessible labels for operation, approval decision, mode and truthful outcomes: Pending, Denied, Successful, Failed and Unknown. Target summary wraps long synthetic client text. No prompt body, completion body, sensitive arguments, metadata, request detail or source address appears; no exception-use label appears because no exception is enabled. Keyboard focus reaches the table region and arrow keys are handled. | `01-owner-audit-desktop.png`, `browser-drive.json` step `owner-audit-desktop` |
| 4 | Owner narrows to 390×844 and horizontally scrolls the focusable table region. | Document and body widths equal 390 (no page overflow); no table cell overflows its bounded box; long target text wraps. Focus stays on the table region while scrolling with the keyboard. | `02-owner-audit-narrow.png`, `02b-owner-audit-narrow-actions.png`, step `owner-audit-narrow` |
| 5 | Owner switches to isolated workspace 2 and opens its Audit history. | Empty state `No audit events.` renders; workspace 1 AI operations and long target label are absent. | `03-workspace-isolation-empty.png`, step `workspace-isolation-empty` |
| 6 | A corrupt legacy actor key is inserted into workspace 2 so the real backend returns 500, then removed and retried. | Route error boundary renders `Unable to load this page` with a `Try again` action; deleting the corrupt row and activating `Try again` recovers to the empty audit history. | `04-error-state.png`, steps `audit-error-state`, `audit-error-recovered` |
| 7 | Owner switches account language to Español and opens Audit history at 390×844. | Spanish title, description, field labels and outcome/decision/mode labels render (`Historial de auditoría`, `Acción de IA`, `Decisión de aprobación`, `Pendiente`, `Denegado`, `Correcto`, `Fallido`, `Desconocido`, `Requiere aprobación`). No sensitive content leaks; no horizontal document overflow. | `05-owner-audit-spanish-narrow.png`, step `owner-audit-spanish-narrow` |
| 8 | Member without `audit:read` opens Audit history directly. | Denied screen shows `Audit history not available` and `Audit history is not available with your current permissions.` No audit rows or target labels are disclosed. | `06-denied-member.png`, step `denied-member` |
| 9 | Authorized read-only auditor opens workspace 1 Audit history. | Auditor reads the same AI action, decision, mode and outcome entries, including actor email and long target label, without prompt/argument content. | `07-reader-audit-desktop.png`, step `reader-audit` |
| 10 | Authorized auditor opens workspace 2 Audit history as a non-member. | Shell renders `Page not found`; no workspace 1 audit data is exposed. | `08-reader-cross-workspace.png`, step `reader-cross-workspace` |

## Backend and database verification

`db-verification.json` records the disposable database state after the journey:

- Client after approved action: display name `DCS497-ARGUMENT-SECRET` (synthetic marker), version 2.
- Approvals: pending proposal (no decision yet), rejected proposal (`reject` / outcome `rejected`), completed approved proposal (`approve` / outcome `succeeded`).
- Runs include awaiting approval, stopped after approval rejection, `outcome_unknown` / `unknown` from the ambiguous failure, and completed.
- Audit metadata scan found zero rows containing the synthetic prompt or argument markers.
- Required assistant audit event types are present after conversation deletion: proposed, decided, executed, run started, tool executed, run failed and conversation deleted.
- Browser run recorded zero unexpected page errors, console errors or 5xx responses (the injected error-state 500 and the non-member 404 were expected and excluded).

## Gaps and limits

- The audit history `unavailable` branch (404 from the audit endpoint) is not reachable interactively when the workspace layout has already validated live membership; it is covered by `internal/uiapi/audit_history_test.go` (non-member 404) and the route loader branch. The browser exercised the equivalent non-member cross-workspace shell denial as `Page not found`.
- Exception use is not enabled by ADR 0030 in this build, so real operations produce `exceptionUsed: false` and the UI does not show the exception label. True exception-use projection and label mapping are covered by focused Go/frontend tests.
- Loading is rendered by the existing `RoutePending` route boundary; the deterministic local stack loaded too quickly to capture a distinct loading frame.
- No real OpenAI/provider, Temporal deployment, or production-readiness claim is made; activation remains closed for real users. Representative-user testing remains recommended.
