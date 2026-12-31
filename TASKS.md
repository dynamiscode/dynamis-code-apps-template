# Crowded screens and connected workflows

This backlog began on `ux-dense-lists` at `a7fd2e04`. [PLAN.md](PLAN.md) holds the original requirements, completed cases and route ledger. Each source link opens a ledger section. Match the exact filename in the Source column to its required case. A repeated source has several independent workflows.

## How to start

**Pilot status at `2ddb3765` on `ux-workflow-components`.** Tasks **1, 3, 5, 11, 13 and 15** have implementation changes and focused regression tests covering responsive headers, compact transactions, applied client filters, adaptive actions, optional transaction fields and failed reads. Keep these tasks open pending the acceptance checks below. The other 64 tasks remain in the backlog.

Extend the named component first. Extract a new component when the same interaction needs a second caller. Keep financial calculations, permissions and mutations with their domain owners.

The current branch already has `useListPanel`, `usePageSelection` and `receivableClientLabel`. Retain the Files return helper, report disclosure, stage confirmation reset, sixth client choice, Home activity links and terminology search. Reproduce remaining gaps before changing behavior. If an existing implementation passes the specified case, record the evidence and close that case without rewriting it.

- **Priority.** Treat reproduced data loss, disclosure, incorrect amounts or targets, duplicate writes and blocked essential actions as P0. Prioritize continuity and high-risk tasks next. Defer optional polish until the workflow works. Task numbers express dependencies, not priority.
- **Dependencies.** “None” permits an independent start. A dependency names a specific interaction the task reuses. Coordinate edits to shared files. The final inventory can start after the two verification passes. It cannot close while required cases remain unresolved.
- **Scope.** Paths in the ledger are relative to `frontend/src/routes/`. `W/` means `workspaces/$workspaceId/`. The codes beside each task refer to [shared and domain requirements](PLAN.md#shared-code-and-domain-work). Use the ledger's starter column to find generated counterparts. Trace the actual loader, policy and callers before adding a field. Keep generated files tool-owned.
- **Decisions.** Obtain product direction before inventing missing create permissions, new endpoints, a persistent inspector or extra density modes. Compare sticky location, active tab and terminology changes separately. Only those choices depend on feedback.

## Definition of done for each task

1. Inspect the current behavior and callers. Record a synthetic example, intended action, role, return path and expected failure behavior. Use disposable local data and stub all deliveries.
2. Run the case below and its applicable [route scenarios](PLAN.md#route-ledger). Keep existing operations accessible. Recheck with permission removed and data changed while the screen is open. No stale target, unauthorized fields, automatic resubmission or lost draft.
3. Add a focused regression where behavior changes. Repeat on a second consumer and the generated profile where supported. Check the equivalent template or document why the capability is absent. Preserve stable direct URLs, browser history, keyboard focus and native form semantics.
4. Capture before and after evidence for visible changes. Record revision, route, language, role, viewport, command, result and remaining risks. Follow [browser review](docs/design/review.md). Check a task only after all applicable cases pass. Record blocked decisions separately.

## List components and adoption

### 1. Pilot a responsive list toolbar

- **Depends on** None
- **Scope** L01 · [`W/transactions.tsx`](PLAN.md#transactions-and-workspace-recovery)
- [ ] Extend PageHeader and table-classes on Transactions. Keep heading, search, primary action and applied scope visible before secondary tools. At 320px Enter submits only search. Measure first row against the same fixture.

### 2. Reuse the toolbar for directory and catalog

- **Depends on** 1
- **Scope** L01, L08 · [`W/clients/index.tsx`](PLAN.md#workspace-records-collaboration-and-files), [`W/catalog.tsx`](PLAN.md#workspace-records-collaboration-and-files)
- [ ] Clients and Catalog share layout ownership with Transactions. Preserve archive, creation permissions and search. Long Spanish labels wrap without displacing the only create action.

### 3. Make compact transactions identifiable

- **Depends on** None
- **Scope** L02, M02 · [`W/transactions.tsx`](PLAN.md#transactions-and-workspace-recovery)
- [ ] Extend RecordViews and ResponsiveTable. Distinguish equal amounts by date, permitted client, account and status. Keep signed amounts aligned. A void is identifiable without color. No nested interactive controls.
- Account does not apply here. The private UI `TransactionEntry` exposes a payment method and no account. Recording an entry leaves account balances unchanged. Verify accounts in task 30.

### 4. Adapt compact product and file rows

- **Depends on** 3
- **Scope** L02, C02, D01 · [`W/catalog.tsx`](PLAN.md#workspace-records-collaboration-and-files), [`W/files/index.tsx`](PLAN.md#workspace-records-collaboration-and-files)
- [ ] Use the compact layout for variants and revisions. Expose price, unit and availability or version, date and size. Empty optional values do not erase identity. Full-table comparison remains reversible.

### 5. Summarize applied client filters

- **Depends on** None
- **Scope** L04 · [`W/clients/index.tsx`](PLAN.md#workspace-records-collaboration-and-files)
- [ ] Build a removable summary from the active query in FilterPanel. Removing one condition retains the others. Clear and Back restore expected results. At 19, 20 and 21 conditions, never silently drop a rule.

### 6. Carry filter summaries across domains

- **Depends on** 5
- **Scope** L04 · [`W/transactions.tsx`](PLAN.md#transactions-and-workspace-recovery), [`W/files/index.tsx`](PLAN.md#workspace-records-collaboration-and-files), [`W/catalog.tsx`](PLAN.md#workspace-records-collaboration-and-files)
- [ ] Reuse the summary with transaction date bounds, Files size units and Catalog archive state. Verify reload, saved views and removal reset pagination without mutating unrelated scope.

### 7. Keep table comparison recoverable

- **Depends on** None
- **Scope** L03, L05 · [`W/clients/index.tsx`](PLAN.md#workspace-records-collaboration-and-files), [`W/transactions.tsx`](PLAN.md#transactions-and-workspace-recovery)
- [ ] In ColumnSelector and ListViewSwitcher test stale presets, unsupported filters, sorting, pinned columns and late responses. Keep one identity, useful field and action accessible. Deleting the last row cannot strand an empty page.

### 8. Keep list panels reachable

- **Depends on** None
- **Scope** L07, Q01 · [`W/clients/index.tsx`](PLAN.md#workspace-records-collaboration-and-files)
- [ ] Exercise FilterPanel, ColumnSelector and ListViewSwitcher with real styles at four corners, scroll, resize, translated fonts and landscape. Close only the top nested control with Escape. Outside click and keyboard dismissal restore the right focus.

### 9. Clear stale selections on refreshed pages

- **Depends on** None
- **Scope** L06 · [`W/clients/index.tsx`](PLAN.md#workspace-records-collaboration-and-files), [`W/catalog.tsx`](PLAN.md#workspace-records-collaboration-and-files), [`W/conversations.tsx`](PLAN.md#workspace-records-collaboration-and-files)
- [ ] Exercise usePageSelection with live refresh, permission loss, sort and workspace switch. Only eligible page IDs reach actions. Returning to an old query cannot revive cleared IDs. Clear restores keyboard focus.

### 10. Protect bulk operations and totals

- **Depends on** None
- **Scope** L06, E01, M02 · [`W/engagements/index.tsx`](PLAN.md#workspace-records-collaboration-and-files), [`W/transactions.tsx`](PLAN.md#transactions-and-workspace-recovery), [`W/files/index.tsx`](PLAN.md#workspace-records-collaboration-and-files)
- [ ] Remove eligibility after selection. Renew stage confirmation, separate currency subtotals with exact precision, explain excluded voids and reject incomplete totals. Files retains only valid same-list selections on return.

### 11. Adapt row and bulk actions

- **Depends on** None
- **Scope** L08, I01 · [`W/conversations.tsx`](PLAN.md#workspace-records-collaboration-and-files), [`W/files/index.tsx`](PLAN.md#workspace-records-collaboration-and-files)
- [ ] Extend RecordTableActions for changing space. Preserve frequent actions, distinguish destructive ones and label overflow by record. Keyboard and touch reach each command once. Disabled assistant and reference limits leave other actions usable.

### 12. Apply toolbar and action rules to remaining queues

- **Depends on** 1, 11
- **Scope** L01, L08 · [`W/engagements/index.tsx`](PLAN.md#workspace-records-collaboration-and-files), [`W/conversations.tsx`](PLAN.md#workspace-records-collaboration-and-files), [`W/files/index.tsx`](PLAN.md#workspace-records-collaboration-and-files), [`W/settings/members.tsx`](PLAN.md#settings-and-managed-workspaces)
- [ ] Use the proven header for search and secondary controls where supported. Verify the final row menu, page selection, member role labels and disabled commands on narrow screens. Retain board and thread destinations.

## Forms, recovery and related records

### 13. Disclose optional transaction fields safely

- **Depends on** None
- **Scope** F01, F02 · [`W/transactions.tsx`](PLAN.md#transactions-and-workspace-recovery)
- [ ] Give app-form a reusable optional section with a meaningful summary. Keep required decisions visible. Invalid fields expand and receive focus. Toggling never drops values, submits, or posts incompatible hidden choices.

### 14. Reuse disclosure in creation forms

- **Depends on** 13
- **Scope** F01, F02 · [`W/clients/new.tsx`](PLAN.md#workspace-records-collaboration-and-files), [`W/engagements/new.tsx`](PLAN.md#workspace-records-collaboration-and-files)
- [ ] Share the optional section with Clients and Engagements. Test long notes, validation inside collapsed content, Cancel and direct full-page entry. Preserve native submission and avoid nested dialogs.

### 15. Make failed sections recoverable

- **Depends on** None
- **Scope** F07 · [`__root.tsx`](PLAN.md#account-entry-public-links-and-transport), [`W/route.tsx`](PLAN.md#home-review-and-scheduling)
- [ ] Extend DeferredSection and route-boundaries for empty, denied, missing, slow and failed reads. Distinguish no matches from no records. Retry only the failed read. Announce the result once and preserve working siblings.

### 16. Apply recovery to dashboard and Money

- **Depends on** 15
- **Scope** F06, F07 · [`W/finance/-money-list.tsx`](PLAN.md#finance-and-document-flows), [`W/finance/index.tsx`](PLAN.md#finance-and-document-flows), [`W/index.tsx`](PLAN.md#home-review-and-scheduling)
- [ ] Reuse the recovery pattern for partial failure. Preserve valid totals, active period and visible records. Unknown counts never appear as zero. A denied response cannot leak prior data or offer unauthorized retry.

### 17. Restore interrupted work safely

- **Depends on** None
- **Scope** F05, A03 · [`login.tsx`](PLAN.md#account-entry-public-links-and-transport), [`mfa.tsx`](PLAN.md#account-entry-public-links-and-transport), [`workspaces/recoverable.tsx`](PLAN.md#transactions-and-workspace-recovery)
- [ ] Exercise auth-redirects, route-id, use-route-query and form-draft through timeout, refresh, denied storage and signed-out Back. Restore an authorized draft once. Reject expired or foreign destinations. Never auto-submit.

### 18. Recover an interrupted settlement

- **Depends on** None
- **Scope** F06, M04 · [`W/finance/receivables/$receivableId.tsx`](PLAN.md#finance-and-document-flows)
- [ ] Settle one of two similar balances partially. Simulate lost response, conflict and repeat click. Reconcile history before retry. Show exact remaining currency and one settlement. Never invent undo.

### 19. Create missing expense choices in context

- **Depends on** None
- **Scope** F03, M01 · [`W/transactions.tsx`](PLAN.md#transactions-and-workspace-recovery), [`W/settings/transactions/categories.tsx`](PLAN.md#settings-and-managed-workspaces), [`W/settings/transactions/index.tsx`](PLAN.md#settings-and-managed-workspaces), [`W/settings/transactions/payment-methods.tsx`](PLAN.md#settings-and-managed-workspaces)
- [ ] Exercise missing category and payment method separately. Preserve amount and date after cancel, denial or failure. Only the returned authorized choice becomes selected. A shortcut never posts money.

### 20. Find and create the right client

- **Depends on** None
- **Scope** F03, F04 · [`W/clients/-new-client-dialog.tsx`](PLAN.md#workspace-records-collaboration-and-files), [`W/clients/new.tsx`](PLAN.md#workspace-records-collaboration-and-files), [`W/clients/result.tsx`](PLAN.md#workspace-records-collaboration-and-files), [`W/engagements/new.tsx`](PLAN.md#workspace-records-collaboration-and-files)
- [ ] Check same-name results beyond the first server page, paste, keyboard, touch and out-of-order replies. A narrower query reaches the target. Create, cancel and deny separately. Preserve parent fields and avoid two open modals.

## Navigation, Files and discovery

### 21. Orient users across shell and contextual tabs

- **Depends on** None
- **Scope** N01 · [`__root.tsx`](PLAN.md#account-entry-public-links-and-transport), [`account/route.tsx`](PLAN.md#account-entry-public-links-and-transport), [`W/route.tsx`](PLAN.md#home-review-and-scheduling), [`W/settings/route.tsx`](PLAN.md#settings-and-managed-workspaces)
- [ ] Test AppShell, TopbarControls, HubTabs, SectionMenu and account navigation. Active page, workspace and parent stay identifiable through resize, deep link and Back. Focus escapes the mobile menu. Preserve advanced paths.

### 22. Keep discovery and alerts consistent

- **Depends on** None
- **Scope** N02 · [`index.tsx`](PLAN.md#account-entry-public-links-and-transport), [`notifications.tsx`](PLAN.md#account-entry-public-links-and-transport), [`notifications_.events.ts`](PLAN.md#account-entry-public-links-and-transport)
- [ ] Compare command palette, shortcuts, help and navigation for both roles. Shortcuts cannot submit a form. Notification updates preserve focus. Deleted or revoked links recover to a permitted destination without exposing details.

### 23. Finish Files return and revision recovery

- **Depends on** None
- **Scope** N03, D01 · [`W/files/$fileId/copy.tsx`](PLAN.md#workspace-records-collaboration-and-files), [`W/files/$fileId/index.tsx`](PLAN.md#workspace-records-collaboration-and-files), [`W/files/$fileId/versions.tsx`](PLAN.md#workspace-records-collaboration-and-files), [`W/files/-return.ts`](PLAN.md#workspace-records-collaboration-and-files), [`W/files/index.tsx`](PLAN.md#workspace-records-collaboration-and-files)
- [ ] Test same-name revisions, Open, Versions, Copy cancel, edit, browser Forward and direct entry. Restore query, scroll and the initiating link. If removed, focus a neighbor or heading. Modified clicks retain native behavior.

### 24. Recover uploads and downloads

- **Depends on** None
- **Scope** D02 · [`W/files/$fileId/download.ts`](PLAN.md#workspace-records-collaboration-and-files), [`W/files/$fileId/versions_.$versionFileId.download.ts`](PLAN.md#workspace-records-collaboration-and-files), [`W/files/index.tsx`](PLAN.md#workspace-records-collaboration-and-files), [`W/settings/files/export.tsx`](PLAN.md#settings-and-managed-workspaces), [`W/settings/files/export_.$fileId.download.tsx`](PLAN.md#settings-and-managed-workspaces)
- [ ] Check progress, type and size rejection, interrupted upload, duplicate names, expired permission and exact revision download. Keep retry safe and export status visible. Never auto-open untrusted files.

### 25. Keep onboarding and activity actionable

- **Depends on** None
- **Scope** N04, N06 · [`W/index.tsx`](PLAN.md#home-review-and-scheduling), [`W/clients/$clientId.tsx`](PLAN.md#workspace-records-collaboration-and-files)
- [ ] Complete a step elsewhere. Refresh both checklists and hide inaccessible steps. Check urgent items, zero work, offline counts and five exact activity targets. BrandMark preserves workspace identity on narrow Home and login.

### 26. Resolve settings matches directly

- **Depends on** None
- **Scope** N05 · [`W/settings/index.tsx`](PLAN.md#settings-and-managed-workspaces), [`W/settings/clients/index.tsx`](PLAN.md#settings-and-managed-workspaces), [`W/settings/finance/index.tsx`](PLAN.md#settings-and-managed-workspaces), [`W/settings/route.tsx`](PLAN.md#settings-and-managed-workspaces)
- [ ] Check aliases, accent handling, role and feature changes against settings facts and generated manifest. No stale link after workspace switch. Empty results have an exit. Regenerate rather than hand-edit manifests.

## Money and financial documents

### 27. Protect the Money entry path

- **Depends on** None
- **Scope** M01 · [`W/finance/index.tsx`](PLAN.md#finance-and-document-flows), [`W/finance/-money-list.tsx`](PLAN.md#finance-and-document-flows), [`W/finance/obligations.tsx`](PLAN.md#finance-and-document-flows)
- [ ] Compare Record with search and existing-document entry. Verify Overview, Pending, Transactions and setup remain reachable. Seed a fourth pending row and sixth entry. View all reaches the matching scoped list.

### 28. Return to the exact transaction

- **Depends on** None
- **Scope** M02, N03 · [`W/transactions.tsx`](PLAN.md#transactions-and-workspace-recovery)
- [ ] With duplicate amounts, two accounts and a void on page two, inspect, edit and cancel. Preserve query, view, page, focus and scroll. Compare amount signs and totals with fixture values. Handle deletion and direct visits.

### 29. Distinguish balances and evidence

- **Depends on** None
- **Scope** M03 · [`W/finance/-money-list.tsx`](PLAN.md#finance-and-document-flows), [`W/finance/payables/$payableId.tsx`](PLAN.md#finance-and-document-flows), [`W/finance/payables/index.tsx`](PLAN.md#finance-and-document-flows), [`W/finance/receivables/$receivableId.tsx`](PLAN.md#finance-and-document-flows), [`W/finance/receivables/index.tsx`](PLAN.md#finance-and-document-flows)
- [ ] Check missing names, duplicate documents, pending lookup and restricted clients in lists and details. Keep identifiers secondary, preserve permitted evidence links and avoid per-row fetches or leaked labels.

### 30. Review account movements

- **Depends on** None
- **Scope** M04, F03 · [`W/finance/accounts/$accountId.tsx`](PLAN.md#finance-and-document-flows), [`W/finance/accounts/index.tsx`](PLAN.md#finance-and-document-flows), [`W/finance/accounts/new.tsx`](PLAN.md#finance-and-document-flows), [`W/settings/currencies.tsx`](PLAN.md#settings-and-managed-workspaces)
- [ ] Choose or create a permitted account. Verify source, destination, currency precision, fees, local date and resulting balances before submit. Unsupported currencies and stale revisions preserve the draft without posting.

### 31. Review cards and statements

- **Depends on** None
- **Scope** M04 · [`W/finance/cards/$cardId.tsx`](PLAN.md#finance-and-document-flows), [`W/finance/cards/index.tsx`](PLAN.md#finance-and-document-flows), [`W/finance/cards/new.tsx`](PLAN.md#finance-and-document-flows)
- [ ] Distinguish matching cards and periods. Keep payments and corrections traceable. A denied statement or incomplete history cannot imply an exact balance or allow duplicate payment.

### 32. Preserve debt movement intent

- **Depends on** None
- **Scope** M04 · [`W/finance/debts/$debtId.tsx`](PLAN.md#finance-and-document-flows), [`W/finance/debts/-principal.tsx`](PLAN.md#finance-and-document-flows), [`W/finance/debts/index.tsx`](PLAN.md#finance-and-document-flows), [`W/finance/debts/movement.tsx`](PLAN.md#finance-and-document-flows), [`W/finance/debts/new.tsx`](PLAN.md#finance-and-document-flows)
- [ ] Verify principal, installment, repayment direction, account and effective date. A stale schedule preserves corrections. Returning from review or retrying an unknown result cannot duplicate a movement.

### 33. Recover expense and invoice creation

- **Depends on** None
- **Scope** M04, F03 · [`W/finance/expected-expenses/$expenseId.tsx`](PLAN.md#finance-and-document-flows), [`W/finance/expected-expenses/index.tsx`](PLAN.md#finance-and-document-flows), [`W/finance/expected-expenses/new.tsx`](PLAN.md#finance-and-document-flows), [`W/finance/payables/new.tsx`](PLAN.md#finance-and-document-flows)
- [ ] Keep recurrence, dates, supplier, currency and amounts across review and related creation. Cancel, create-only permission and validation failures preserve the invoice. Never create an unintended duplicate.

### 34. Select suppliers without ambiguity

- **Depends on** None
- **Scope** M03, F04 · [`W/finance/suppliers/$supplierId.tsx`](PLAN.md#finance-and-document-flows), [`W/finance/suppliers/index.tsx`](PLAN.md#finance-and-document-flows), [`W/finance/suppliers/new.tsx`](PLAN.md#finance-and-document-flows)
- [ ] Distinguish duplicate supplier names and archived records. Search and direct entry obey read and create permissions independently. A failed save retains draft and supplier-list context.

### 35. Preserve closing, ledger and export scope

- **Depends on** None
- **Scope** M05, M07 · [`W/finance/-internal-link.tsx`](PLAN.md#finance-and-document-flows), [`W/finance/-report-labels.ts`](PLAN.md#finance-and-document-flows), [`W/finance/closing.tsx`](PLAN.md#finance-and-document-flows), [`W/finance/reports.tsx`](PLAN.md#finance-and-document-flows), [`W/finance/reports_.download.tsx`](PLAN.md#finance-and-document-flows)
- [ ] From a monthly closing open the ledger, expand filters, change dates and return. Preserve original account and period. Check invalid range, denied account lookup, translated headings, CSV scope and the applicable 10,000-row boundary.

### 36. Verify comparison and obligation returns

- **Depends on** None
- **Scope** M05, M07 · [`W/finance/comparison.tsx`](PLAN.md#finance-and-document-flows), [`W/finance/obligations.tsx`](PLAN.md#finance-and-document-flows), [`W/finance/position.tsx`](PLAN.md#finance-and-document-flows)
- [ ] Exercise each finance return helper with missing period, foreign workspace, malformed target and history navigation. Compare charts, accessible tables and workbook values for mixed currencies and cutoff dates. Fall back safely.

### 37. Make reminders traceable

- **Depends on** None
- **Scope** M06, G03 · [`W/finance/receivables/$receivableId.tsx`](PLAN.md#finance-and-document-flows), [`W/finance/receivables/index.tsx`](PLAN.md#finance-and-document-flows), [`W/settings/receivable-reminders.tsx`](PLAN.md#settings-and-managed-workspaces)
- [ ] Test the receivable reminder form and adapter with disabled delivery, stale recipient, partial settlement and suppressed, pending, accepted, delivered, failed and unknown states using a stub. Keep the correct document, amount and cadence. Acceptance does not imply delivery. An uncertain delivery cannot trigger a blind resend.

### 38. Issue a receivable without recording payment

- **Depends on** None
- **Scope** F03, F04, M03 · [`W/finance/receivables/new.tsx`](PLAN.md#finance-and-document-flows)
- [ ] Select a client and matching engagement. Change clients and verify the prior engagement cannot be submitted. Preserve dates and amount after validation. Creation leaves the authorized balance outstanding without a receipt.

### 39. Reconcile settlement evidence

- **Depends on** None
- **Scope** M04 · [`W/finance/settlements/$settlementId.tsx`](PLAN.md#finance-and-document-flows)
- [ ] Compare gross, fees, refunds and net against synthetic events in each currency. Flag unmatched items. Missing evidence must not be interpreted as a zero balance or a successful reconciliation.

## Clients, inventory and engagement work

### 40. Keep client work connected

- **Depends on** None
- **Scope** C01, N03 · [`W/clients/$clientId.tsx`](PLAN.md#workspace-records-collaboration-and-files), [`W/clients/$clientId_.messages.new.tsx`](PLAN.md#workspace-records-collaboration-and-files), [`W/clients/index.tsx`](PLAN.md#workspace-records-collaboration-and-files), [`W/clients/route.tsx`](PLAN.md#workspace-records-collaboration-and-files), [`W/clients_.events.ts`](PLAN.md#workspace-records-collaboration-and-files)
- [ ] Distinguish same-name contacts. Open notes, message history, bookings and finance with restricted roles. Preserve directory context through updates. Deleted clients return safely. A stream failure cannot expose stale private details.

### 41. Explain inherited follow-up schedules

- **Depends on** None
- **Scope** C04 · [`W/clients/$clientId_.communication-preferences.tsx`](PLAN.md#workspace-records-collaboration-and-files), [`W/clients/$clientId_.follow-ups.tsx`](PLAN.md#workspace-records-collaboration-and-files), [`W/settings/client-followups.tsx`](PLAN.md#settings-and-managed-workspaces)
- [ ] Compare workspace defaults, client overrides and the next scheduled action. Reset an override and change consent. A conflict keeps edits, and an opted-out client never appears scheduled incorrectly.

### 42. Recover catalog searches and edits

- **Depends on** None
- **Scope** C02 · [`W/catalog.tsx`](PLAN.md#workspace-records-collaboration-and-files)
- [ ] Compare archived variants with long translated names at 1126×861 and on mobile. Check availability, price, unit, add and edit. Back, Forward, cancel and direct links preserve the correct query and authorized actions.

### 43. Make stock changes reviewable

- **Depends on** None
- **Scope** C03, F03 · [`W/catalog.tsx`](PLAN.md#workspace-records-collaboration-and-files)
- [ ] Use CatalogStock and CatalogStockFlows for lots, adjustments, product choice and corrections. Show resulting quantity and units. Test stale revision, ambiguous save and read-only history without duplicate or unauthorized changes.

### 44. Keep queue context across views

- **Depends on** None
- **Scope** E01, N03 · [`W/engagements/$engagementId.tsx`](PLAN.md#workspace-records-collaboration-and-files), [`W/engagements/actions.tsx`](PLAN.md#workspace-records-collaboration-and-files), [`W/engagements/actions_.recovery-style.tsx`](PLAN.md#workspace-records-collaboration-and-files), [`W/engagements/board.tsx`](PLAN.md#workspace-records-collaboration-and-files), [`W/engagements/index.tsx`](PLAN.md#workspace-records-collaboration-and-files), [`W/engagements/route.tsx`](PLAN.md#workspace-records-collaboration-and-files)
- [ ] Switch list, board and action queue, inspect a detail and page activity. Preserve compatible filters and explain unsupported ones. Recover missing records, changed access and sign-in without losing the return target.

### 45. Finish stage editing and terminology

- **Depends on** None
- **Scope** E02 · [`W/engagements/-stage-setup-draft.ts`](PLAN.md#workspace-records-collaboration-and-files), [`W/engagements/-stage-setup.tsx`](PLAN.md#workspace-records-collaboration-and-files), [`W/settings/engagement-stages.tsx`](PLAN.md#settings-and-managed-workspaces), [`W/settings/general.tsx`](PLAN.md#settings-and-managed-workspaces)
- [ ] Recheck stage plan items 14, 39, 42, 45 and 46. Keep IDs, locked stages, singular and plural labels, reorder focus and discard behavior. Verify restricted edits and a stale save never overwrite authored text.

### 46. Protect engagement notes and drafts

- **Depends on** None
- **Scope** E03, F05 · [`W/engagements/$engagementId.tsx`](PLAN.md#workspace-records-collaboration-and-files), [`W/engagements/-engagement-draft.ts`](PLAN.md#workspace-records-collaboration-and-files), [`W/engagements/new.tsx`](PLAN.md#workspace-records-collaboration-and-files)
- [ ] Exercise rich text, interrupted save, workspace switch, refresh and concurrent edits. Keep authored content on rejection. Clear only the confirmed draft. A new actor never sees it.

### 47. Resolve the intended review case

- **Depends on** None
- **Scope** E03 · [`W/review-cases/$caseId.tsx`](PLAN.md#home-review-and-scheduling), [`W/review-cases/$caseId_.resolve.tsx`](PLAN.md#home-review-and-scheduling), [`W/review-cases/index.tsx`](PLAN.md#home-review-and-scheduling), [`W/review-cases/new.tsx`](PLAN.md#home-review-and-scheduling), [`W/review-cases/route.tsx`](PLAN.md#home-review-and-scheduling)
- [ ] Inspect similar cases and evidence, change the source before Apply and verify stale resolution requires review again. Preserve notes and the originating queue. Restricted users cannot resolve.

## Scheduling, public links and accounts

### 48. Recover a contested booking

- **Depends on** None
- **Scope** B01, F03 · [`W/scheduling.tsx`](PLAN.md#home-review-and-scheduling), [`my-bookings.tsx`](PLAN.md#account-entry-public-links-and-transport)
- [ ] Keep timezone, day and resource near slots. Test daylight changes, missing resource setup, competing claims, reschedule and cancellation. Show chronological mobile alternatives and retain valid choices after conflict.

### 49. Make attendance reliable

- **Depends on** None
- **Scope** B02 · [`W/scheduling.tsx`](PLAN.md#home-review-and-scheduling), [`customer-grants.tsx`](PLAN.md#account-entry-public-links-and-transport), [`my-bookings.tsx`](PLAN.md#account-entry-public-links-and-transport)
- [ ] Exercise GroupSessionViews, GroupAttendance, CheckInScanner, courtesy and customer grants. Verify repeated scans, invalid codes, capacity, entitlement, revocation, camera denial, expired access and manual fallback cannot count twice or expose another attendee.

### 50. Recover public intake

- **Depends on** None
- **Scope** B03 · [`intake-client/$workspaceShortId/$clientId.tsx`](PLAN.md#account-entry-public-links-and-transport), [`intake/$token.tsx`](PLAN.md#account-entry-public-links-and-transport), [`intake_.tsx`](PLAN.md#account-entry-public-links-and-transport), [`W/settings/intake.tsx`](PLAN.md#settings-and-managed-workspaces)
- [ ] Test anonymous intake, missing fields, stale consent, invalid and consumed links without workspace chrome. Open the resulting notification after sign-in. Resolve numeric-looking short IDs correctly and deny foreign workspaces.

### 51. Verify public communication choices

- **Depends on** None
- **Scope** B03, A01 · [`unsubscribe/$token.tsx`](PLAN.md#account-entry-public-links-and-transport), [`unsubscribe_.tsx`](PLAN.md#account-entry-public-links-and-transport), [`verify-client-email/$workspaceId.tsx`](PLAN.md#account-entry-public-links-and-transport), [`account/verify-email/$token.tsx`](PLAN.md#account-entry-public-links-and-transport)
- [ ] Exercise verification and withdrawal with expired, already processed and wrong-user links. Show safe next steps without token echo, real delivery or unintended preference changes.

### 52. Keep authentication recoverable

- **Depends on** None
- **Scope** A01, A03 · [`auth/oidc/$providerId/callback.tsx`](PLAN.md#account-entry-public-links-and-transport), [`auth/oidc/$providerId/index.tsx`](PLAN.md#account-entry-public-links-and-transport), [`login.tsx`](PLAN.md#account-entry-public-links-and-transport), [`mfa.tsx`](PLAN.md#account-entry-public-links-and-transport), [`oauth/authorize.tsx`](PLAN.md#account-entry-public-links-and-transport), [`password-reset.tsx`](PLAN.md#account-entry-public-links-and-transport), [`password-reset/$token.tsx`](PLAN.md#account-entry-public-links-and-transport), [`setup.tsx`](PLAN.md#account-entry-public-links-and-transport)
- [ ] Test setup, provider callback, OAuth denial, MFA, password reveal and reset with invalid, expired and duplicate attempts. Keep labels and keyboard order. An invalid continuation cannot redirect outside the allowed destination.

### 53. Preserve invitation intent

- **Depends on** None
- **Scope** A01 · [`invitations/$token.tsx`](PLAN.md#account-entry-public-links-and-transport), [`invitations/$token/verify.tsx`](PLAN.md#account-entry-public-links-and-transport), [`invitations/continue.tsx`](PLAN.md#account-entry-public-links-and-transport), [`managed-invitations/$token.tsx`](PLAN.md#account-entry-public-links-and-transport), [`managed-invitations/continue.tsx`](PLAN.md#account-entry-public-links-and-transport), [`managed-invitations/verify/$token.tsx`](PLAN.md#account-entry-public-links-and-transport), [`W/settings/invitations.tsx`](PLAN.md#settings-and-managed-workspaces)
- [ ] Verify standard and managed invites across hydration, account mismatch, authentication, expiry and repeat acceptance. Keep the correct workspace and role visible. No secret appears in status text or evidence.

### 54. Report partial account updates accurately

- **Depends on** None
- **Scope** A02 · [`account/index.tsx`](PLAN.md#account-entry-public-links-and-transport), [`account/language.tsx`](PLAN.md#account-entry-public-links-and-transport), [`account/route.tsx`](PLAN.md#account-entry-public-links-and-transport), [`account/security.tsx`](PLAN.md#account-entry-public-links-and-transport), [`account/sessions.tsx`](PLAN.md#account-entry-public-links-and-transport)
- [ ] Change language, appearance and security settings with one rejected field. Identify saved and unsaved values. Verify session revocation, reload and topbar consistency. Do not claim full success or discard remaining edits.

## Workspace administration and assistant

### 55. Isolate workspace settings saves

- **Depends on** None
- **Scope** G01 · [`W/settings/client-fields.tsx`](PLAN.md#settings-and-managed-workspaces), [`W/settings/clients/index.tsx`](PLAN.md#settings-and-managed-workspaces), [`W/settings/general.tsx`](PLAN.md#settings-and-managed-workspaces)
- [ ] Exercise client fields and general settings independently with long translated values. Switching workspace or losing permission invalidates stale requests. A failed section preserves edits without resetting successful siblings.

### 56. Keep the managed target explicit

- **Depends on** None
- **Scope** G01, G02 · [`admin/workspace-allowances.tsx`](PLAN.md#account-entry-public-links-and-transport), [`W/settings/managed-workspaces/$targetId/connections.tsx`](PLAN.md#settings-and-managed-workspaces), [`W/settings/managed-workspaces/$targetId/features.tsx`](PLAN.md#settings-and-managed-workspaces), [`W/settings/managed-workspaces/$targetId/grants.tsx`](PLAN.md#settings-and-managed-workspaces), [`W/settings/managed-workspaces/$targetId/limits.tsx`](PLAN.md#settings-and-managed-workspaces), [`W/settings/managed-workspaces/-targets.ts`](PLAN.md#settings-and-managed-workspaces), [`W/settings/managed-workspaces/index.tsx`](PLAN.md#settings-and-managed-workspaces), [`W/settings/managed-workspaces/route.tsx`](PLAN.md#settings-and-managed-workspaces)
- [ ] Choose two similar workspaces and switch during load. Verify grants, features, connections, limits and allowances name the actual target. Denied or late results cannot enable changes for the previous target.

### 57. Review provisioning and preset scope

- **Depends on** None
- **Scope** G01, G02 · [`W/settings/managed-workspaces/presets/-target-state.ts`](PLAN.md#settings-and-managed-workspaces), [`W/settings/managed-workspaces/presets/apply/$targetId.tsx`](PLAN.md#settings-and-managed-workspaces), [`W/settings/managed-workspaces/presets/index.tsx`](PLAN.md#settings-and-managed-workspaces), [`W/settings/managed-workspaces/presets/invitations/new.tsx`](PLAN.md#settings-and-managed-workspaces), [`W/settings/managed-workspaces/presets/route.tsx`](PLAN.md#settings-and-managed-workspaces), [`W/settings/provisioning.tsx`](PLAN.md#settings-and-managed-workspaces)
- [ ] Preview affected target and differences before applying or inviting. An unavailable target, changed limits or partial failure leaves a safe recovery path. Replay cannot issue duplicate invitations.

### 58. Prevent unintended access changes

- **Depends on** None
- **Scope** G02 · [`W/settings/members.tsx`](PLAN.md#settings-and-managed-workspaces), [`W/settings/ownership.tsx`](PLAN.md#settings-and-managed-workspaces), [`W/settings/roles.tsx`](PLAN.md#settings-and-managed-workspaces), [`W/settings/roles/$roleId.tsx`](PLAN.md#settings-and-managed-workspaces)
- [ ] Edit a long permission group at zoom, jump to errors and retry a conflicting save. Distinguish member role edits and ownership transfer. Require the correct target and fresh confirmation after changes.

### 59. Separate destructive actions and recovery

- **Depends on** None
- **Scope** G02 · [`W/settings/deletion.tsx`](PLAN.md#settings-and-managed-workspaces), [`W/settings/member-tokens.tsx`](PLAN.md#settings-and-managed-workspaces), [`W/settings/tokens.tsx`](PLAN.md#settings-and-managed-workspaces), [`workspaces/recoverable.tsx`](PLAN.md#transactions-and-workspace-recovery)
- [ ] Check token issuance, revocation, deletion and workspace recovery with synthetic data. Confirm scope and consequence, guard repeated clicks and show expiry. Never redisplay secret material or promise unavailable recovery.

### 60. Track export jobs through download

- **Depends on** None
- **Scope** G03, D02 · [`W/settings/export.tsx`](PLAN.md#settings-and-managed-workspaces), [`W/settings/export_.download.tsx`](PLAN.md#settings-and-managed-workspaces), [`W/settings/files/export.tsx`](PLAN.md#settings-and-managed-workspaces), [`W/settings/files/export_.$fileId.download.tsx`](PLAN.md#settings-and-managed-workspaces)
- [ ] Exercise queued, active, ready, failed, expired and uncertain exports. Preserve scope after refresh. Recheck authorization on download and prevent duplicate requests while outcome is unknown.

### 61. Explain delivery readiness

- **Depends on** None
- **Scope** G03 · [`W/settings/authorities/intake-email.tsx`](PLAN.md#settings-and-managed-workspaces), [`W/settings/authorities/reminders.tsx`](PLAN.md#settings-and-managed-workspaces), [`W/settings/email.tsx`](PLAN.md#settings-and-managed-workspaces), [`W/settings/reply-sources.tsx`](PLAN.md#settings-and-managed-workspaces)
- [ ] Check intake and reminder authority, email configuration and reply sources with disconnected and pending providers. Show the affected channel, safe retry and what remains unsent. Suppress external delivery.

### 62. Read audit and webhook outcomes

- **Depends on** None
- **Scope** G04, G03 · [`W/settings/audit.tsx`](PLAN.md#settings-and-managed-workspaces), [`W/settings/webhooks/$webhookId/deliveries.tsx`](PLAN.md#settings-and-managed-workspaces), [`W/settings/webhooks/index.tsx`](PLAN.md#settings-and-managed-workspaces), [`W/settings/webhooks/route.tsx`](PLAN.md#settings-and-managed-workspaces), [`webhooks/resend/$endpointToken.ts`](PLAN.md#account-entry-public-links-and-transport), [`webhooks/stripe/$endpointToken.ts`](PLAN.md#account-entry-public-links-and-transport), [`W/settings/stripe.tsx`](PLAN.md#settings-and-managed-workspaces)
- [ ] Use EventCell with long IDs, multiline events and redacted failures. Verify chronological status and attempt details with keyboard scrolling. Test synthetic provider callbacks and denied replay. Keep transport endpoints out of navigation.

### 63. Recover assistant conversations

- **Depends on** None
- **Scope** I01 · [`W/assistant_.stream.ts`](PLAN.md#workspace-records-collaboration-and-files), [`W/conversations.tsx`](PLAN.md#workspace-records-collaboration-and-files)
- [ ] Open from selected records and restore filtered history when closing. Check unavailable launcher, reference limits, interrupted streams, long Markdown and nested scrolling. Return focus to source. Distinguish suggestions from completed actions.

### 64. Preserve assistant settings and approvals

- **Depends on** None
- **Scope** I02 · [`account/ai.tsx`](PLAN.md#account-entry-public-links-and-transport), [`W/settings/ai.tsx`](PLAN.md#settings-and-managed-workspaces)
- [ ] Change draft scope and disconnect a provider during model search. Ignore late results, keep unsaved edits isolated and handle expired approval or revoked access. Confirm privacy controls and WebMCP remain permission gated.

## Verification and decisions

### 65. Close shared-control coverage gaps

- **Depends on** None
- **Scope** Q01 · [`dev-gallery.tsx`](PLAN.md#account-entry-public-links-and-transport)
- [ ] Compare UI controls, stories and development gallery. Add missing examples for localized input, numeric precision, keyboard tabs, menus, dialog focus and async states. Verify each fix with two real consumers and no duplicate accessible controls.

### 66. Measure readiness under load

- **Depends on** None
- **Scope** Q02 · [`W/index.tsx`](PLAN.md#home-review-and-scheduling), [`W/transactions.tsx`](PLAN.md#transactions-and-workspace-recovery)
- [ ] Compare skeleton, first usable row, hydration and route changes on cold and warm loads. Record layout shift, input delay and time to action. No duplicate submit or focus loss under delayed data. Retest measured regressions.

### 67. Test density and location decisions

- **Depends on** None
- **Scope** L09, N01, N02 · [`W/route.tsx`](PLAN.md#home-review-and-scheduling), [`W/transactions.tsx`](PLAN.md#transactions-and-workspace-recovery)
- [ ] Compare existing appearance preferences, sticky location and active tabs separately with first-time and experienced users. Keep all operations discoverable. Record task times, first actions and missed actions. Leave unproven P3 controls out.

### 68. Reconcile starter behavior and boundaries

- **Depends on** None
- **Scope** Q03, Q04 · [`__root.tsx`](PLAN.md#account-entry-public-links-and-transport)
- [ ] Generate included and omitted capability profiles. Compare app and generated behavior for the six lists, reports, identity, settings and activity where available. Check denied and empty payloads through policy, loader and fixture. Document intentional omissions.

### 69. Repeat the pilot acceptance matrix

- **Depends on** None
- **Scope** Q01, Q02 · [`W/transactions.tsx`](PLAN.md#transactions-and-workspace-recovery), [`W/clients/index.tsx`](PLAN.md#workspace-records-collaboration-and-files), [`W/catalog.tsx`](PLAN.md#workspace-records-collaboration-and-files)
- [ ] Run the twelve pilot scenarios in PLAN.md with the changed surfaces. Record role, language, viewport, assistive input, expected and actual results. Retest fixes on a second consumer. Keep failed or unavailable scenarios open.

### 70. Reconcile the final inventory

- **Depends on** 68, 69
- **Scope** Q03 · [`__root.tsx`](PLAN.md#account-entry-public-links-and-transport)
- [ ] Repeat the route and shared-control search, including new files, wrappers, templates and CSS-only variants. Resolve or assign each new case. Close only after a second pass adds nothing and the evidence and check records agree.

## Verification protocol

Use [the twelve pilot journeys](PLAN.md#pilot-tasks-and-acceptance) for task 69. Cover expense identification and return, cross-currency comparison, missing setup, partial settlement, client identity, product variants, file revisions, stage eligibility, booking conflicts, role edits, alert recovery and interrupted work. Keep the same synthetic data across comparisons.

- **Layout and input.** Check 1440×900, 1126×861 Catalog, 800×520, 360px and 320px. Test both sides of relevant breakpoints, landscape, the virtual keyboard, zoom at 200% and reflow at 400%. Include keyboard-only, touch, screen reader, motion preferences, both themes, English and Spanish. Repeat in a narrow container with the assistant open.
- **Failure matrix.** Sample empty, one, many, last-page deletion, duplicate labels and long content. Include invalid input, loading, stale responses, offline recovery, 403, 404, conflict, throttling and unknown writes where supported. Test owner, restricted, read-only, create-only, signed-out and revoked access as applicable. Check workspace and actor isolation.
- **Discovery.** Compare novices and experienced users on desktop and mobile. Record raw attempts, first actions, completions without help, time and wrong turns. The proposed 95% completion and 85% first-action rates are evaluation targets. Automated results cannot establish them.
- **Checks.** Select [focused tests](PLAN.md#existing-checks-to-extend) first. For list work, run the relevant `frontend/{list-recovery,selection-clear,transactions-table,navigation,catalog}-smoke.mjs` scripts against the local fixture. Run `make fast-check` for code changes. For starter changes run `node scripts/check-scaffold-frontend-syntax.mjs` and `make scaffold-smoke`. Exercise optional profiles separately when the default smoke omits them.
- **Closure.** Reconcile the 160 source entries, 149 router imports and 11 helpers against the current tree. Count new and removed routes, inspect settings registrations, shared utilities, stories and generated profiles. For each affected case record implemented, verified existing, needs fix, blocked or excluded with reason. Repeat the search by symbol and by behavior until no new actionable cases appear. Keep human validation open until actual observations exist.
