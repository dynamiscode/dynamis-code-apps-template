# DCS-498 rendered browser evidence

- **Ticket**: DCS-498 — Enforce conversation retention and recovery
- **Branch**: `dcs-483-ai-assistant` (integration)
- **Tested revision**: `4cbe5d57293fc66764e45aa98659b529d193ec6e` (merge of DCS-498 onto DCS-494/DCS-497 integration)
- **Tested at**: 2026-12-16 (UTC)
- **Environment**: disposable SQLite database with synthetic owner, conversations, messages, active/expired/pending rows and an independent audit event; merged TanStack Start SSR frontend and Go backend behind a local test proxy; deterministic fake worker on `127.0.0.1` using the real cancel protocol. No real provider, network, money, Temporal service or deployment calls were made. `AI_ACTIVATION_VERIFIED=true` was set for this disposable run only; real-user activation remains closed until DCS-504.

## Journeys and outcomes

| Step | Action | Observed outcome | Evidence |
| --- | --- | --- | --- |
| 1 | Owner opens Conversations on desktop. | History explains fixed 90-day inactivity retention and that a pending approval alone does not reset the clock. The seeded deletion-pending row hides its original title/content, while active run and pending states render truthfully. | `01-conversations-desktop.png` |
| 2 | Keyboard opens a conversation actions menu, Escape returns focus, then Delete opens the confirmation. | Inactive confirmation explains immediate loss, 90-day rule, pending approvals, active-database removal wait and that backups/provider logs/legal holds are not erased immediately. Focus enters the dialog; Escape restores the row's useful control. | `02-delete-confirm-inactive-desktop.png` |
| 3 | Active conversation delete with worker cancellation unavailable. | Confirmation explains cancellation first and Deletion pending. Confirming leaves the conversation `deletion_pending` with a pending tombstone and stopped run requiring confirmation; content remains only for reconciliation and the list hides the original title. Pending notice is announced and focused. | `03-delete-confirm-active-desktop.png`, `04-active-deletion-pending-desktop.png` |
| 4 | Pending conversation retry after worker recovers. | Retry dialog says the conversation remains inaccessible and pending reconciliation. Retrying finalizes deletion using the same identity: messages/runs removed, tombstone `deleted`, success announced and focus restored to a useful control. | `05-retry-pending-dialog-desktop.png`, `06-active-deleted-success-desktop.png` |
| 5 | Inactive conversation delete. | Conversation content is removed, title cleared, tombstone `deleted`, success announced and focus restored. | `07-inactive-deleted-desktop.png` |
| 6 | Narrow viewport 390x844. | History and delete dialog avoid page-level horizontal overflow, dialog stays inside the viewport and retention copy remains readable. | `08-conversations-narrow.png`, `09-delete-confirm-narrow.png` |
| 7 | Delete request fails with backend error. | Dialog stays open, shows safe actionable error, focuses the alert and keeps the conversation active. | `10-delete-error-desktop.png` |
| 8 | History load unavailable (503) and error (500). | Unavailable and error boundary states render without disclosing conversation titles or content. | `11-conversations-unavailable-desktop.png`, `12-conversations-error-desktop.png` |
| 9 | Browser storage inspection. | `localStorage` is empty and `sessionStorage` contains only TanStack scroll restoration state; no conversation content, private marker, password or session secret is present. | `evidence-checks.json` |
| 10 | Independent audit after deletion. | Seeded AI action audit and conversation-deletion `pending`/`success` audit outcomes remain; Audit history renders the preserved AI action, approval decision, mode, target and deletion outcomes without prompt/completion/argument markers. | `13-audit-after-deletion-desktop.png`, `db-verification.json` |

All 27 browser checks passed; page errors were zero. Console errors were limited to the intentionally injected 500 history/delete responses. Full structured checks, worker cancellation requests and database facts are in `evidence-checks.json` and `db-verification.json`.

## Gaps and limits

- PostgreSQL tests skipped because `POSTGRES_TEST_URL` is unset; SQLite ran locally and PostgreSQL seams remain covered by existing tests.
- No real OpenAI/provider, Temporal deployment, encrypted-backup or production restore evidence is claimed. DCS-504 retains that deployment gate and AI remains disabled for real users until accepted.
- Only 1280x900 desktop and 390x844 narrow viewports were exercised.
