# DCS-493 rendered browser evidence

- **Ticket**: DCS-493 — Grant and use Auto mode
- **Branch**: `dcs-493-auto-mode`
- **Tested revision**: `bd4192d` (merged integration tip `368ff743` including DCS-490 references; implementation `e7e56f0d`, width fix `2e249795`)
- **Tested at**: 2026-12-16T08:16:37.522Z
- **Environment**: disposable SQLite database with synthetic users and records; local Go backend, built frontend and deterministic fake worker. Fake provider key was `sk-fake-dcs493-synthetic-key` with model `gpt-approved`; the fake worker called the real Go worker protocol. No real provider, network, money, or deployment calls were made. The activation gate was open via environment only for this disposable run.

## Journey and observed outcomes

| Step | Action | Observed outcome | Evidence |
| --- | --- | --- | --- |
| 1 | Owner configures AI (key, approved model, budgets, Member role access), saves, enables AI, then toggles individual Auto for Auto Member using keyboard Space. | Settings saved and AI enabled. Auto review dialog opens with focus inside it and lists `Auto Member (dcs493-member1@example.invalid) — Gains Auto mode (Individual Auto grant)`. Confirm button confirms with Enter. Settings show `Current: Auto granted — Individual Auto grant`. | `01-owner-auto-review-dialog.png`, `02-owner-auto-granted.png` |
| 2 | Eligible member opens Ask AI, focuses the Mode select (accessible name `Mode`), selects Auto using ArrowDown. | Auto option is enabled; Mode value is `auto`; explanation says ordinary allowed changes may run automatically while high-risk and unclassified changes still need approval. | step log `member-selected-auto` |
| 3 | Member sends an ordinary update request. | Server-classified ordinary `clients_update_v1` ran automatically. UI shows `Ran automatically — completed` and the server note that Auto mode applied it; SQLite client version is 2 with display name `Synthetic Client Auto Updated 1`. | `03-member-auto-ordinary-completed.png` |
| 4 | Member sends a high-risk transaction update request in Auto. | Action paused with `Waiting for your decision`, `High-risk action`, and `approval required even in Auto mode`; target, consequences, state check and exact arguments visible. Approve button has accessible name including tool/target and is activated with keyboard Enter. | `04-member-auto-highrisk-pending.png`, `05-member-auto-highrisk-approved.png` |
| 5 | Member approves the high-risk proposal. | Approval completes and executes; SQLite approval row is `high_risk/financial`, decision `approve`, status `completed`; transaction revision becomes 2 with `Synthetic high risk change 1`. | `05-member-auto-highrisk-approved.png`, audit `assistant.approval.decided` + `assistant.approval.executed` |
| 6 | Member starts another high-risk request in Auto, then owner revokes individual Auto for Auto Member and confirms review dialog. | Review dialog lists `Loses Auto mode (No Auto grant)`. On save, pending approval is canceled with reason `auto_revoked`, run paused, conversation mode falls back to `require_approval` with reason `auto_revoked`, and member panel explains: `Auto mode was revoked for this conversation. It returned to Require approval.` Auto controls return to safe Require approval mode. | `06-owner-auto-revocation-review.png`, `07-member-auto-revoked-safe-mode.png` |
| 7 | Narrow viewport 390x844 on revoked conversation. | Mode explanation, tool activity and status remain readable; layout metrics: innerWidth 390, document scrollWidth 390, body scrollWidth 390, panel scrollWidth 390 (no horizontal overflow). | `08-member-auto-revoked-narrow.png` |
| 8 | Ineligible member (AI access, no Auto) opens Ask AI. | Auto option is disabled; `Require approval` remains selected; explanation states Auto is not granted and Require approval stays active. A forced disabled-select change hit the server and returned `This mode is not granted.`; mode returned to `require_approval`. | `09-member-ineligible-require-approval.png`, `10-member-ineligible-denied.png` |
| 9 | Ineligible member switches account language to Español and opens Ask AI at 390x844. | Spanish accessible labels/status: panel name `Preguntar a IA`, mode label `Modo`, options `Requiere aprobación` / `Automático`, explanation `El modo automático no está concedido para tu cuenta. Requiere aprobación sigue activo.` Full `Requiere aprobación` text is visible after the width fix. No horizontal overflow (all widths 390). | `11-member-ineligible-spanish-narrow.png` |

## Keyboard, focus and accessibility observations

- Owner Auto grant checkbox toggled with keyboard Space; Auto confirmation dialog opened with focus inside the dialog and was confirmed with Enter.
- Member Mode select has accessible name `Mode` (English) / `Modo` (Spanish) and was focused and changed with keyboard ArrowDown.
- High-risk Approve button was focused and activated with Enter; accessible name included `Approve: Update transaction — Transaction ...`.
- Status/help text is exposed through labelled controls and `role=status` regions; panel names are `Ask AI` / `Preguntar a IA`.
- Playwright recorded zero page errors and zero 5xx responses during the journey.

## Backend and audit verification from the disposable database

- Client after automatic ordinary action: `display_name = Synthetic Client Auto Updated 1`, `version = 2`.
- Transaction after approved high-risk action: `description = Synthetic high risk change 1`, `revision = 2`.
- Conversation 1 after revocation: `mode = require_approval`, `mode_reason = auto_revoked`; conversation 2 (ineligible member) remains `require_approval`.
- Runs: run 1 completed (auto), run 2 completed (auto mode with explicit approval), run 3 stopped (auto_revoked), run 4 completed (require_approval).
- Approvals: #1 `clients_update_v1 ordinary completed decision=auto`; #2 `transactions_update_v1 high_risk financial completed decision=approve`; #3 `transactions_update_v1 high_risk financial canceled error_code=auto_revoked`.
- Audit events include `assistant.approval.auto_approved`, `assistant.approval.executed`, `assistant.approval.proposed`, `assistant.approval.decided`, `assistant.approval.canceled` (reason `auto_revoked`), `assistant.run.paused`, `assistant.conversation.mode_fallback`, and `workspace_ai.updated` with auto grant changes.

## Inspection

All 11 PNGs were opened and visually checked. The final narrow Spanish screenshot was re-captured after committing the width fix and confirms the full `Requiere aprobación` mode label is visible. `evidence.json` contains the full structured step log, assertions, database rows and audit event rows.

## Gaps and limits

- No real deployed catalog action is unclassified in this build, so the browser journey exercises a real high-risk financial action pausing for approval; unclassified-action gating is covered by focused Go tests.
- No real OpenAI/provider, external network, money, deployment or production-readiness claim is made; the worker and provider credential were deterministic local fakes.
- Only 1280x900 desktop and 390x844 narrow viewports were exercised.
