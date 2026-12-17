# DCS-494 rendered browser evidence

- **Ticket**: DCS-494 — Grant and use Unrestricted mode
- **Branch**: `dcs-494-unrestricted-mode`
- **Tested revision**: `3c1048614fe86f7914ae696d34627dd2c5fa42c4` (implementation; integration tip `e9afc5c6a5a9db3e0f2ac3454e7b1e933b889400` already contained)
- **Tested at**: 2026-12-16T09:10:41.872Z–2026-12-16T09:10:48.606Z
- **Environment**: disposable SQLite database with synthetic owner, two member accounts, memberships, one client and one transaction; local Go backend on `127.0.0.1:19780`, built TanStack Start SSR frontend on `127.0.0.1:19790`, and a deterministic local fake worker on `127.0.0.1:19791` using the real Go worker protocol and a synthetic fake provider configuration for `gpt-approved`. No real provider, network, money, or deployment calls were made. The activation gate was set only for this disposable run (`AI_ACTIVATION_VERIFIED=true`). No approval exceptions were enabled; ADR 0030 exceptions remain disabled and DCS-496/DCS-504 remain open.

## Journeys and outcomes

| Step | Action | Observed outcome | Evidence |
| --- | --- | --- | --- |
| 1 | Owner configures AI (synthetic fake key, `gpt-approved`, Member role access, budgets), saves, enables AI, and checks Unrestricted controls before any Auto grant. | Settings and AI enabled. All Unrestricted role/member checkboxes are disabled, and the section explains both Auto and Unrestricted grants are required and no approval exceptions are enabled. | `01-owner-unrestricted-disabled-until-auto.png` |
| 2 | Owner toggles individual Auto for Unrestricted Member with keyboard Space, saves, reviews the Auto dialog (focus inside dialog) and confirms with Enter. | Auto review names Unrestricted Member and `Gains Auto mode (Individual Auto grant)`. After saving, Unrestricted Member has `Auto granted — Individual Auto grant`; ineligible member and role Unrestricted grants remain disabled. | Step log `owner-auto-review-dialog`, `owner-unrestricted-granted` |
| 3 | Owner toggles individual Unrestricted for Unrestricted Member with keyboard Space, saves, reviews the Unrestricted dialog and confirms with keyboard Enter. | Dialog lists affected member `Gains Unrestricted mode (Individual Unrestricted grant)`, explains both grants and that high-risk, unclassified and mandatory approvals remain binding with no approval exceptions. After saving, member shows `Unrestricted granted — Individual Unrestricted grant`. | `02-owner-unrestricted-review-dialog.png`, `03-owner-unrestricted-granted.png` |
| 4 | Eligible member opens Ask AI before a conversation exists. | New conversation is Require approval and the Unrestricted option is disabled; after sending a plain message, the created conversation remains Require approval until explicit activation. | `04-member-new-conversation-require-approval.png` |
| 5 | Eligible member selects Unrestricted in the chat header, views the warning, cancels with keyboard Enter, then reopens and confirms with keyboard Enter. | Warning names the conversation `Start an unrestricted conversation`, explains ordinary automatic changes, continuing high-risk/unclassified/mandatory approvals including destructive actions, permissions/policy/provider bounds, and that switching conversations returns to Require approval. Cancel keeps Require approval; confirm activates Unrestricted and the header/explanation show the active mode and continuing approvals. | `05-member-unrestricted-activation-warning.png`, `06-member-unrestricted-active.png` |
| 6 | Member sends an ordinary permitted client update in Unrestricted mode. | Server-classified ordinary `clients_update_v1` runs automatically and card shows `Ran automatically — completed` with `Ran automatically in Unrestricted mode by server classification` and the mandatory-approval note. SQLite client display name is `Synthetic Client Unrestricted Updated 1`, version 2. | `07-member-unrestricted-ordinary-completed.png` |
| 7 | Member sends a high-risk transaction update in Unrestricted mode, then approves via keyboard Enter. | Action pauses with `High-risk action (financial) — approval required even in Unrestricted mode`, exact arguments and target. Keyboard approval executes once; transaction revision 2 and description `Synthetic high risk change 1`; card shows Completed with decision approve and mode unrestricted. | `08-member-unrestricted-highrisk-pending.png`, `09-member-unrestricted-highrisk-approved.png` |
| 8 | Member starts a second conversation and reopens the first conversation from history. | First conversation returns to Require approval with `You switched conversations. This conversation returned to Require approval.` Transcript remains present and history conversation shows Require approval. | `10-member-conversation-switch-require-approval.png` |
| 9 | Member reactivates Unrestricted on the first conversation and starts another high-risk pending action. Owner unchecks Auto for that member and saves. | Owner first sees `Review Auto mode changes?` (`Loses Auto mode`), then the cascade `Review Unrestricted mode changes?` (`Loses Unrestricted mode`) with mandatory-approval/no-exception warning. After both confirmations, member sees `Auto mode was revoked for this conversation. It returned to Require approval.`, missing Auto and Unrestricted grant explanations, Unrestricted option disabled, pending approval Canceled, and safe mode restored. | `11-owner-auto-revocation-review.png`, `12-owner-auto-revoke-cascade-unrestricted-review.png`, `13-owner-auto-revoked-unrestricted-inactive.png`, `14-member-unrestricted-revoked-safe-mode.png` |
| 10 | Narrow viewport 390x844 on the revoked conversation. | Explanation, mode control, canceled approval and status remain readable. Inner/document/body/panel widths are all 390 with no horizontal overflow. | `15-member-revoked-narrow.png` |
| 11 | Ineligible member with AI access but no Auto/Unrestricted opens Ask AI. | Auto and Unrestricted options are disabled; explanation states Auto is not granted and Require approval stays active. A forced disabled select change is denied with `Unrestricted mode requires both Auto and Unrestricted grants. Require approval stays active.` and the mode remains Require approval. | `16-member-ineligible-require-approval.png`, `17-member-ineligible-denied-unrestricted.png` |
| 12 | Ineligible member switches to Español at 390x844. | Labels show `Requiere aprobación`, `Automático`, `Sin restricciones`; Unrestricted is disabled; accessible mode label is `Modo`, panel name is `Preguntar a IA`, explanation is Spanish, and no horizontal overflow (all widths 390). | `18-member-ineligible-spanish-narrow.png` |

## Keyboard, focus and accessibility observations

- Owner Auto and Unrestricted checkboxes were toggled with keyboard Space; both review dialogs opened with focus inside the dialog and were confirmed with Enter.
- Unrestricted activation warning was cancelled with keyboard Enter on Cancel and confirmed with keyboard Enter on the named confirmation button; focus was inside the dialog.
- Mode select accessible name is `Mode` (`Modo` in Spanish); the active mode explanation and approval outcomes are rendered in visible status regions.
- High-risk approval button was focused and activated with Enter; accessible name included `Approve: Update transaction — Transaction Synthetic description (out 1200 USD on 2026-12-16)`.
- Playwright recorded zero page errors, zero console errors, zero 5xx responses and zero driver errors during the journey.

## Backend and audit verification from the disposable database

- `clients_update_v1` ordinary automatic approval: `mode=unrestricted`, `risk_class=ordinary`, `decision=auto`, `status=completed`, `outcome=succeeded`, `outcome_state=known`.
- `transactions_update_v1` high-risk approval: `mode=unrestricted`, `risk_class=high_risk`, `risk_category=financial`, `decision=approve`, `status=completed`, `outcome=succeeded`.
- Pending high-risk approval canceled by revocation: `mode=unrestricted`, `status=canceled`, `error_code=auto_revoked`; run stopped; conversation mode `require_approval` with `mode_reason=auto_revoked`.
- Conversation switch audit: mode fallback from `unrestricted` to `require_approval` with reason `unrestricted_switched`; second/history conversations remain `require_approval`.
- Activation audit includes `confirmed=true`, `conversationId=1`, `conversationTitle=Start an unrestricted conversation`, and `mode=unrestricted`.
- `workspace_ai.updated` audit events include `autoChanged`, `autoMemberGrants`, `unrestrictedChanged`, `unrestrictedMemberGrants`, `unrestrictedRoleGrants`, and no provider credential.
- Full structured step log and database rows are in `evidence.json` and `drive-result.json`.

## Checks run

- `go test ./internal/workspaceai ./internal/assistant ./internal/uiapi -count=1` — 337 passed.
- `go test ./internal/scaffold -run 'TestGenerated|TestGenerate' -count=1` — 38 passed.
- `go test ./internal/platform/database ./internal/appmodules/ai/... -run 'Test.*Migration|TestMigrate' -count=1` — 90 passed.
- `frontend`: `tsc --noEmit` (excluding pre-existing Storybook module type declarations), `node --test src/lib/ai-settings.test.mjs` — 8 passed, `AssistantPanel.unrestricted.test.mjs` — passed, `AssistantPanel.auto.test.mjs` — passed.

## Gaps and limits

- No real deployed action is unclassified in this build, so unclassified/stale-classification gating is covered by focused Go tests. Destructive mandatory approvals are covered by focused Go tests and unchanged MCP approval tests; the browser drive exercised a real high-risk financial action.
- No real OpenAI/provider call, credential, budget, deployment, recovery or production-readiness claim is made. DCS-496 approval exceptions remain disabled and DCS-504 deployment verification remains open.
- Only 1280x900 desktop and 390x844 narrow viewports were exercised.
