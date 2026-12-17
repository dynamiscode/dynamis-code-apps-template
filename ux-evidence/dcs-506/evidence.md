# DCS-506 complete synthetic assistant journey evidence

- **Tested revision:** `473c2f3e5ac0df6d9459dfee6d2f227c3abe6879` (`fix(ai): preserve assistant state on links and keep run ids monotonic`) on branch `dcs-506-synthetic-journey`.
- **Integration revision merged into branch:** `0b2139cca7ed09de067e049941702819bd9c10e6` (`dcs-483-ai-assistant` tip; ancestor of the tested revision).
- **Captured:** 2026-12-16 (local disposable run).
- **Stack:** disposable SQLite database, loopback Go server, built TanStack Start SSR frontend (`npm run build`), deterministic local fake worker/provider on `127.0.0.1`, synthetic owner/member/viewer/denied/nonmember/cross-workspace users. Fixture activation (`AI_ACTIVATION_VERIFIED=true`) applied only to the server built with `-tags dcs496fixture`. No real OpenAI/provider, Temporal, PostgreSQL, external network, money or deployment calls were made.
- **Production-state check:** separate production binary built without `dcs496fixture` and with `AI_ACTIVATION_VERIFIED=false` against its own disposable SQLite database (`production-pending.json`, screenshots 74–77).
- **Representative-user statement:** the 10-member representative pilot was **not run**; **no representative-user validation is claimed**. The product-owner waiver is recorded in DCS-499. This ticket is synthetic journey-review evidence and does not replace DCS-504 deployed provider/Temporal/backup verification.

## Defects found and fixed in this branch

1. **Assistant conversation/draft lost on plain same-origin links.** Rendered record/list links (`<a href>`) caused full document navigations, remounting the shell and dropping the open assistant conversation, unsent draft and reference chips. `frontend/src/components/AppShell.tsx` now intercepts eligible same-origin plain links and uses client-side router navigation, preserving shell assistant state; external, download, auth, internal API, hash and stream/download links are skipped. Starter template copy updated. Verified by panel/draft preservation checks (`member-navigation-keeps-panel-and-draft`, `member-unsent-chips-preserved`, `workspace-switch-restores-context`).
2. **SQLite reused deleted maximum assistant run IDs.** Deleting a conversation with the highest run row let SQLite rowid reuse collide with retained budget reservations, usage and audit references. Added durable `ai_run_id_sequence` migration (seeded from existing max run/reservation/ledger IDs), SQLite allocation in `SendMessage`, starter template copies, and regression test `TestDeletedMaxRunIDIsNotReusedByNextRun`. Focused Go tests and scaffold tests pass.

## Journey outcomes (desktop 1280x900 and narrow 390x844)

All 139 fixture browser checks passed with 0 failed and 0 tracked browser/console errors; 6/6 non-fixture production checks passed. Structured actions/outcomes are in `evidence.json` (`steps`, `checks`, `screenshots`).

| Area | Exercised actions and observed outcomes | Representative evidence |
| --- | --- | --- |
| Owner AI settings | Empty/disabled state; invalid budget validation and focus; provider/model/pricing/budget configuration; enable AI; save skills; enable approved `clients_delete_v1` exception and add named member grant through keyboard-reviewed confirmation dialogs. | `dcs506-01`–`08` |
| Open/navigate/close/reopen assistant | Desktop non-modal 384px panel; Escape and named Close return focus to Ask AI; reopen and workspace navigation preserve conversation, unsent draft, references and focused validation. | `dcs506-01`, `10`, `11`, `18` |
| Composer references | Multiple record/filtered-list chips added, removed, restored, sent; unavailable/deleted reference blocks send while retaining draft; messages show sent reference chips; worker received resolved references. | `dcs506-13`, `13b`, `14` |
| Conversation history | Seeded pagination page 1/page 2 (limit 5), title search, no-match empty state, rename validation/focus, saved rename, reopen with persisted messages; URL contains only conversation id/return path, not content. | `dcs506-15`–`19` |
| Deletion lifecycle | Inactive delete confirmation and terminal deletion; active conversation cancel-first dialog, `deletion_pending` with hidden content, owner budget reconciliation, retry finalizes; content/tombstone removed and audit preserved. | `dcs506-20`–`22` |
| Streaming/reconnect/stop/errors | Single persisted run streams after reload/reconnect without duplicate runs; stop stops chunks, requests worker cancellation, shows honest no-undo note; provider failure and ambiguous unknown outcome render without secrets. | `dcs506-23`–`27` |
| Approval cards | Pending card shows exact operation, arguments/consequences and state check; approve executes once; reject leaves record unchanged; stale proposal replaced with fresh pending card; unknown outcome card disables approve/reject with do-not-retry warning. | `dcs506-28`–`32` |
| Modes and activation | Require approval, Auto (ordinary action ran; high-risk still required approval and was rejected), Unrestricted activation warning scope limited to individually granted exceptions; per-conversation activation switches reset to Require approval. | `dcs506-33`–`36`, `43` |
| Exceptions and grants | Selected granted exception executed under Unrestricted; non-selected high-risk and ungranted ordinary action required human approval; owner revoked named grant, stale draft preserved with conflict focus, revoked action denied; owner revoked/restored access, pending approval canceled, canceled approval not revived. | `dcs506-37`–`49` |
| Budgets/usage | Actual/estimated/reserved/unknown held charges visible; unknown reconciliation clears held charge; user budget limit blocks send with message while preserving draft and creating no run; owner restores budget. | `dcs506-50`–`53` |
| Tools and skills | Read tool completed with details; untrusted arguments/results labeled; missing record failed safely; disabled owner skill reflected in future worker guidance (3 skills enabled). | `dcs506-54`–`55` |
| Account AI preferences | Saved model/reasoning preference shows confirmation notice; new conversation defaults to saved approved model. | `dcs506-56` |
| Workspace/cross-workspace isolation | Switching workspaces from top bar shows workspace 2 empty panel/list with no workspace 1 content; switching back restores conversation/draft; workspace 2 URL with workspace 1 conversation id exposes nothing. | `dcs506-57`–`59` |
| Denied/viewer/nonmember isolation | Denied member sees access-not-granted assistant and no settings controls; viewer normal chat works, write tool fails `tool_not_allowed`, settings/audit denied, revoked clients permission blocks referenced send and preserves draft; nonmember denied workspace 1 while workspace 2 shows only its own client/empty conversations. | `dcs506-60`–`66` |
| Audit history/redaction/narrow | Owner audit shows AI approval/executed outcomes, Successful/Denied labels and exception-use labels; prompt/draft/private markers, arguments (`expectedVersion`, `displayName`) and secrets absent; desktop table keyboard focus; audit and AI settings at 390px have no document horizontal overflow. | `dcs506-67`–`69` |
| Narrow 390px assistant | Full-screen 390x844 panel; streamed message, no horizontal overflow; named `Close assistant` hides panel and returns focus to Ask AI; approval card fits and rejects; record reference chip with unsent draft fits. | `dcs506-70`–`73` |
| Browser storage/URL privacy | Across owner/member/viewer/denied/narrow contexts, localStorage is empty and sessionStorage holds only TanStack scroll restoration; no prompt, draft, conversation marker, provider key or synthetic password stored. | `evidence.json` `browser-storage-privacy` |
| Production pending-state check | Non-fixture binary with activation off: activation gate Closed; all 6 exception catalog entries `pending_security_review` with `enabled:false` and checkboxes disabled; no action activatable; narrow catalog has no overflow. | `production-pending.json`, `dcs506-74`–`77` |

Additional screenshot `dcs506-40-owner-exception-grant-revoked-desktop.png` records the revoked named grant.

## States exercised

- **Empty:** fresh assistant start, conversations no-match and empty workspace 2 conversations.
- **Loading/streaming:** assistant streaming phases, reconnect progress restoration, reserved-budget slow run.
- **Error:** invalid owner settings, rename validation, provider failure, stale exception draft conflict, failed tool call.
- **Unavailable/revoked:** unavailable/deleted reference, revoked member exception, revoked access, viewer denied settings/audit, viewer revoked `clients:read` reference.
- **Denied:** denied member assistant/settings; viewer write tool; nonmember workspace/clients/conversations isolation.
- **Pending:** approval pending, deletion pending, access-revoked approval canceled, production security-review entries pending and disabled.
- **Unknown:** ambiguous assistant outcome and unknown held budget/reconciliation; unknown approval card with no approve/reject.
- **Success:** normal response, approved/rejected approvals, exception execution, budget restore, tool read, prefs save, workspace switch restore, audit redaction, narrow full-screen usage.
- **Keyboard/focus/names/announcements:** Escape and named close focus return, validation focus, named buttons/controls, status/notice announcements, focusable scrollable audit table, no narrow document overflow. Actual assistive-technology behavior was not tested.

## Unavailable checks and limits

- Representative 10-member pilot: **not run** (DCS-499 waiver); no representative-user validation claim.
- Deployed OpenAI/provider, Temporal server/worker, PostgreSQL, backup/restore and production activation: **deferred to DCS-504**. This stack is disposable local SQLite/loopback with a deterministic fake worker/provider; production activation stayed closed.
- Independent reviewer / real screen-reader/WCAG audit: **not performed**. The journey drive, fixes and evidence were produced by the DCS-506 implementer subagent; Chromium keyboard/focus/accessible-name checks are not an independent review or WCAG certification.

## Verification logs

- `logs/fixture-journey-drive.log`: 139 checks, 0 failed, evidence written for revision `473c2f3e5ac0df6d9459dfee6d2f227c3abe6879`.
- `logs/production-pending-drive.log`: 6/6 production non-fixture checks passed.
- `logs/go-tests.log`: `go test ./internal/assistant ./internal/platform/database ./internal/appmodules/ai/...`.
- `logs/scaffold-tests.log`: `go test ./internal/scaffold/...`.
- `logs/frontend-build.log`: `npx tsc --noEmit` and `npm run build` passed.
- `evidence.json`: full structured steps/checks/screenshots and final DB summary.
- `production-pending.json`: non-fixture production activation/catalog state and checks.
