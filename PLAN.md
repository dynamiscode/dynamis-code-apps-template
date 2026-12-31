# UX implementation plan for crowded screens and connected tasks

## Execution record

This record supersedes the baseline observations below. A checked item covers the named case only. Keep the larger work item open until its full exit condition passes.

- [x] L01, L02, C02. Put search before column configuration on Transactions, Clients and Engagements. Shorten the list assistant action and group transaction count and selection. Remove the repeated compact Catalog name. At 320 CSS pixels the first row moved from y=826 to 726 for Transactions, 512 to 460 for Clients and 685 to 609 for Engagements. Catalog data changed during testing, so exclude it from the numeric comparison.
- [x] L05–L07, E01. Share panel placement and scope selection to the current query. Clear stage confirmation when target or selection changes. Exercise selection on Files, Engagements, Catalog, Conversations and Clients at 360 and 1280, with Transactions covered by its own smoke.
- [x] N03, D01. Carry Files list history through Open, Copy and Versions. Test menu and filename entry with a filtered list. Direct visits keep the workspace fallback. Return focus lands on the row action control.
- [x] F04, C01. Expose the 20-condition limit. Show all 25 returned client choices with IDs in engagement creation. The sixth result is selectable. Search still depends on the server result limit.
- [x] M03, M05. Share bilingual receivable identity fallback, expose Money retry and collapse valid report filters while retaining the applied period. Verify invalid dates reopen controls at 320 and 1280.
- [x] N05. Match settings labels without accents and expose a direct terminology result for workspace editors. Navigation smoke passed for owner and member at 360 and 1280.

The authenticated scan checked 62 static destinations at both 320 and 1280 for HTTP status, one heading and document width. Managed workspaces exceeded the initial heading timeout and loaded separately. This scan does not exercise each route's mutations or prove discovery. The selection smoke passed on retry with a 120-second timeout after the default 15-second control wait expired. Keep the normal timeout in source.

### Automated checks

On the dirty worktree at the base commit below, `make fast-check` passed after synchronizing the starter selection test and using the existing Catalog grid utility. `make scaffold-smoke` passed, including signed-out SSR. Its generated copy predates the test-only sync. The mirrored test matched byte for byte and passed separately in the app. Browser measurements precede the final Catalog utility change. The local fixture is stopped.

### Second execution pass

- [x] N04. The backend limits the merged activity stream to five in `internal/engagement/workspace_home.go`. Home silently dropped items four and five. Render the authorized preview as returned. `HomeDashboard.test.mjs` failed on the fourth link before the edit and passed for all five plus denied data afterward.
- [x] L07. The starter saved-view panel stays inside an 800 × 520 viewport in all four corners when repositioned during resize. The same test checks Escape and focus return. It does not cover physical touch or the other two controls.
- [x] N01, Q01. The synthetic owner passed `frontend/accessibility-smoke.mjs` in English and Spanish on the production build. Login, password reset and 13 signed-in surfaces reported zero automated violations. Keyboard, accessibility tree and 320px reflow checks passed. The initial development server timed out.
- [x] G01, M05. A restricted member reached all 63 static paths at 320 and 1280 with one main heading and no document overflow. Access alerts were expected on restricted screens. Reports also emitted an unexpected account lookup error and React error 419. The report loader now skips account loading on denial in both app and starter, and denied reports omit filter controls. The new loader test reproduced the extra call before the fix. All 14 deferred finance tests passed after it.

#### Existing behaviors verified by automated tests

| Work | Evidence and limit |
| --- | --- |
| F05, I02 | Mounted forms isolate drafts when the scope changes or storage fails. Conversation drafts and references stay separate. This does not simulate every browser interruption. |
| F06, M02, M04 | Selection totals separate currencies and skip voids. Transfer and movement tests retain identical requests for unknown outcomes. Receipt recovery requires fresh history. |
| C03 | Stock adjustment tests check expected revision, preview without posting and conflict preservation. Read-only history is included only with permission. |
| B01, B03 | Scheduling tests retain server errors and clear unauthorized sessions. Intake distinguishes stale consent, validation and unavailable results. Withdrawal tests check generic responses without token disclosure. |
| N05, G01 | Settings manifest tests cover feature, role and permission combinations. Finance tabs and reminder visibility have separate permission tests. |
| E02, I01 | Stage drafts reject malformed values. Assistant outcome tests distinguish pending, unknown, denied and canceled states. |
| Q04 | No API contract or backend policy change. Report denial now stops an unnecessary downstream request. |

#### Post-fix verification

The final `GOMAXPROCS=4 make fast-check` run passed, including 444 frontend tests and the parser check for 371 generated frontend files. Two earlier test timeouts cleared on focused retries and the normal final run. The previous scaffold smoke predates the second report change.

Rebuilt and reran owner and restricted-member navigation at 360 and 1280. The member receives one access message without an account selector or page error. Owners can still apply dates at 320 and 1280. Invalid dates expose the controls. The starter loader passed four isolated cases with stubbed transport (denied payments, valid payments, invalid cash closing and valid expenses). This checks the loader independently of the generated browser experience.

Re-enumerated all 158 TypeScript route sources against the ledger. No missing paths. Coverage of a path means it has a recorded scenario. Only the cases explicitly checked above have execution evidence.

### Remaining validation

- [x] Exercise Cancel on Files Copy from a filtered list, verify the list URL, selected rows and focus. Scan the restricted-member layout and verify report denial separately.
- [ ] Exercise mutations with stale data or permissions revoked mid-session. Cover deleted records, direct visits, duplicate names beyond the first server page and browser history after edits.
- [ ] Verify remaining ledger cases with their required fixtures. Include public links, interrupted forms, generated variants, assistive technology, translated content and both themes.
- [ ] Compare discovery and completion with first-time and experienced users before deciding sticky navigation, further density changes or additional controls.

**Start with finding the right record, acting on it and getting back.** Use Transactions, Clients and Catalog as the first comparison. Include Files immediately for return-path regression testing. Keep financial decisions and permissions in the modules that own them.

This backlog started at `a1cc838d`. The branch now incorporates `origin/main` through `a64d557a`. Earlier execution records describe the pre-rebase build. Upstream supplies the Files history and focus handling, including distinct filename and menu targets. Use its route-local return helper. Client links retain the upstream return query when showing a fallback label.

- [Evidence and priorities](#evidence-and-priorities)
- [Implementation sequence](#implementation-sequence)
- [Shared code and domain work](#shared-code-and-domain-work)
- [Every route source and starter counterpart](#route-ledger)
- [Verification and closure](#verification-and-closure)

## Evidence and priorities

Use [interaction rules](docs/design/interaction.md), [visual language](docs/design/visual-language.md), [accessibility](docs/design/accessibility.md), [review](docs/design/review.md) and [development standards](docs/development/standards.md). Keep approved choices in the visual language document. Keep untested alternatives here. The [old map](docs/design/design-map.es.md) and [QA report](docs/design/design-qa.es.md) describe another revision. Its 82 of 120 entries reviewed include basic load and width checks. Neither number is the present count of screens.

### What changes priority

| Priority | Decision rule | First work |
| --- | --- | --- |
| P0 | Reproduced loss, disclosure, wrong target or amount, duplicate write or unreachable essential operation | Stop rollout, isolate regression and fix the shared cause. No new P0 is asserted by this source audit. |
| P1 | Frequent decision, risky operation or broken continuity affecting a core journey | Identity, list hierarchy, filters, navigation, recovery, selection, forms and accessible actions |
| P2 | Useful refinement, configuration or optimization after basic task success | Preview, history, saved views, reporting polish, loading measurements and shared extraction |
| P3 | Needs evidence before adding complexity | Extra density modes, customizable dashboards, resizable panels, configurable layouts, more shortcut systems, drag customization and new chart types |

Severity overrides order. A blocked keyboard action in a P2 route becomes P0 if the task has no accessible alternative. A convenience request does not displace a failed return path.

### Evidence register

| ID | Evidence in this tree | Action and decisive test |
| --- | --- | --- |
| 01 | Previous isolated test put a long filter panel bottom at 632px in an 800×520 window. Worktree fix measured 508px. | Keep the shared fix. Test live filters, saved views and column menus against actual sticky parents, scroll and zoom. |
| 02 | `components/use-list-panel.ts` queries the first descendant with a marker class on open, resize and captured scroll. Fixed panels clear inline geometry. | Check deferred mounting, nested panels, content growth, trigger moving during async updates, scroll clipping and mobile keyboard. Add a specific ref or observer only for a reproduced miss. Avoid position changes while the user scrolls inside. |
| 03 | `RecordViews.tsx` switches at md. `responsive-table.css` uses a 44rem container. The visual guide also describes a 38rem viewport. | Test the same content with sidebar and inspector open. Decide by available space and task, record exceptions and reconcile the documentation. Do not change every breakpoint blindly. |
| 04 | `use-page-selection.ts` serializes the caller query. Transactions excludes details and client lookup state. Engagements uses a true-only selection type and additionally prunes ineligible rows. | Test equivalent queries, filter changes, detail open and close, page size, sort and workspace switch. Keep eligibility separate. Review the older paging comment in Engagements against the actual behavior. |
| 05 | Files stores a history origin for Versions. Ordinary Open and compact links have a bare detail path. The detail Back link supplies workspace params only. `list-recovery-smoke.mjs` tests Versions. | Reproduce ordinary Open and Copy from a filtered second page. Extend the existing safe origin mechanism if context is lost. Test explicit Back, browser history and direct entry independently. |
| 06 | `finance/receivables/index.tsx` and `finance/-money-list.tsx` fall back to a client ID. `ReceivableClient.tsx` already distinguishes missing name and pending lookup. | Use a localized unavailable-name label plus allowed distinguishing reference. Verify duplicate names, withheld data and slow resolution. Do not fetch unauthorized metadata. |
| 07 | Catalog initializes local term from search, builds detail URLs and separately handles archive and sorting. | Compare typing, opening, canceling, Back, Forward, direct entry and saved sort. Fix only divergent state and preserve price edits. |
| 08 | Clients slices serialized filter conditions to 20. Engagement creation deduplicates and slices client options to five. | Test 19/20/21 conditions and six same-prefix clients. Check upstream bounds and current feedback first. Explain limits before losing a choice. Offer refinement or paging where supported. |
| 09 | Transactions compact rows show description, date, method and void state. Selected comparison also includes client and ID. Files compact rows show date, MIME and bytes. | Test same-description transactions and same-name revisions. Check permitted account and version fields in responses before promising them. Use the minimum distinguishing context. |
| 10 | Finance overview slices pending items to three and entries to five. HomeDashboard slices activity to three. | Seed one beyond each preview. Verify a visible path to all results for the same scope or clearly label the subset. |
| 11 | `router.tsx` enables scroll restoration and sets pending timings of 250/300ms. Local list containers and panels have separate scroll positions. | Test nested scroll and delayed content before adding another global mechanism. Preserve focused content when lists repopulate. |
| 12 | `form-draft.ts` uses session storage. Engagements has separate draft helpers. Client, transaction, AI and invitation routes have different interruption handling. | Inventory permitted fields and existing expiry behavior before sharing code. Exercise blocked storage, reload, changed role and workspace. Never persist authentication codes or unapproved sensitive values. |
| 13 | General has terminology editing. The [stage editor plan](docs/design/stage-editor-ux-plan.md) records open items 14, 39, 42, 45 and 46. | Recheck settings search, custom singular and plural, scheduling, dashboard, navigation, starter fallbacks and Spanish mobile. Do not invent a recommended template label. |
| 14 | Current selection browser smoke covers five named lists. Transactions has its own selection mode and totals. | Extend the two suites together. Include selected count, actions, labels and focus after reset, removal and changing eligibility. |
| 15 | `W/settings/ai.tsx`, Transactions and Catalog mix several independent workflows. File length alone is weak evidence. | Split only independently testable responsibilities. Start with existing duplicated state and repeatable UI, leave data and mutations with domain owners. |
| 16 | Previous fixture startup timed out at login. Earlier scaffold smoke began before the final shared panel refactor. | Establish a fresh final-tree fixture, rerun generated-app checks and record the exact inputs. Isolated browser checks do not establish full task completion. |

### Work already in the worktree

- [x] Share short-viewport panel placement between FilterPanel, ColumnSelector and ListViewSwitcher. Include starter counterparts.
- [x] Share list-query selection reset across Transactions, Clients, Files, Catalog, Conversations and Engagements. Include starter Conversations.
- [x] Add page-switch and bottom-edge saved-view regression cases. Document current behavior.
- [ ] Verify the six live list journeys, including disabled roles. Confirm detail, history and selection behavior under actual data refresh.
- [ ] Compare the current starter copies with generated output. Do not assume templates use all the same features as the app.

The checks above describe source changes already present. They do not mark the broader redesign complete.

## Implementation sequence

Each batch must leave a usable task. Test both a frequent case and a difficult case before applying a pattern to another family.

| Batch | Deliverable | Exit condition |
| --- | --- | --- |
| 0 | Reproducible baseline | Record branch, dirty files, roles, template profile, seeded data and before captures. Reproduce each reported failure or downgrade to a hypothesis. |
| 1 | Pilot list hierarchy | Compare one isolated change at a time on Transactions, Clients and Catalog with identical data. Keep signed amounts aligned and the first useful record visible. |
| 2 | Toolbar, filters, columns and selection | Apply to Files, Engagements, Conversations, Members and remaining direct consumers. The user can identify the active scope, clear it and reach the last action. |
| 3 | Detail and return | Cover named Back, browser history, direct links, canceled editors, deleted rows and session interruption. Start with Files, Clients and Receivables. |
| 4 | Form disclosure and related creation | Complete an expense with a missing category, an invoice with a missing supplier and an engagement with a new client. Cancel and retry without losing the original draft. |
| 5 | Domain-specific cases | Execute the route ledger in risk order. Keep totals and periods in reports, owners in queues, conflicts in calendars and consequences in administration. |
| 6 | Consolidation | Extract only proven repeated behavior, update generated profiles and remove superseded duplicate paths after migrating callers. |
| 7 | Release evidence | Repeat critical tasks with nontechnical users, rerun affected tests, reconcile all open decisions and verify that no previous operation disappeared. |

Accessibility, recovery, translations, permissions, performance and responsive layout are acceptance criteria in every batch. Do not defer them to batch 7.

### Goals and measurements

| Goal | Observable evidence |
| --- | --- |
| Reduce visual clutter | Record first-row position and how many useful records fit at the same viewport. Count repeated headings and persistent controls. |
| Improve discoverability | Record first click, wrong turns and whether the user finds both primary and occasional actions without prompting. |
| Handle large datasets | Search, sort and page beyond the first page. Compare totals with a known fixture. |
| Modularize | Identify one owner for each shared interaction and show two contrasting consumers with passing tests. |
| Improve productivity | Compare task times and unnecessary steps with the baseline on identical data. |
| Scale across modules | Repeat the same search, inspect and return task in another module with no additional instruction. |
| Reduce cognitive load | Record unnecessary decisions, ambiguous labels and fields users must interpret before starting. |
| Preserve context | Compare query, view, page, scroll, focus, selected scope and draft before and after interruption. |
| Prevent mistakes | Verify target, consequence and quantity at confirmation and resulting state after submit. |
| Support recovery | Simulate denied, stale, unavailable and unknown outcomes. Verify a safe next step without blind resubmission. |
| Improve hierarchy | Ask users to identify the right record among duplicates and explain the value or status that matters. |
| Improve accessibility | Complete the same journey with keyboard, touch, zoom, assistive technology and both themes. |
| Improve perceived performance | Measure first useful content, input readiness, layout shifts and time to action on cold and warm paths. |
| Support different experience levels | Compare a first-time user's discovery path with an experienced user's direct link or shortcut. |
| Improve task continuity | Finish a task spanning two modules with the correct related record and no repeated input. |

Proposed evaluation targets from the design discussion are at least 95% unassisted completion and 85% correct first actions. Report raw counts and participant profile alongside percentages. Treat small samples as directional. Require complete capability retention, keyboard access for critical tasks, no unexpected draft loss or duplicate submissions and no page overflow at 320 CSS pixels. Confine intentional matrix scrolling to a named region. Compare record count and time to baseline without reducing legibility or touch targets.

## Shared code and domain work

All implementation paths below are relative to `frontend/src/` unless otherwise stated. Each work item includes a decision, where to implement it and what must remain true. Route entries later in this plan specify individual cases. Letter codes identify the primary workstream. The trailing digit gives priority. Apply shared requirements even when another stream owns the route.

### L · Lists, comparison and record actions

- [ ] **L01 Header and toolbar.** Inventory `components/PageHeader.tsx`, `lib/table-classes.ts`, `styles.css` and the inline headers in the three pilots. Put title and primary action first, followed by search and filters. Group optional views, columns and export by use. Reuse the heading and existing classes. Extract a toolbar slot layout only if the same order works on two routes. Preserve semantic heading levels, form ownership and native form submission.
- [ ] **L02 Compact identity.** Compare `RecordViews.tsx`, `ResponsiveTable.tsx`, `responsive-table.css`, inline Clients and Catalog rendering, and `FinanceReportTable.tsx`. Build each compact representation from the same ordered, authorized data as its table. Handle missing context without an empty line. Keep open, checkbox and menu as independent hit targets. Make the selected row and void status perceivable without color.
- [ ] **L03 Comparison.** Keep reversible full-table access when columns matter. Reuse `lib/sort-header.tsx`, `lib/server-table.ts`, `lib/table-helpers.ts` and `lib/pagination-footer.tsx`. Preserve sort label and direction, row headers and units. Exercise first, middle, final and now-empty pages. Reset page on query changes and recover invalid pages after deletion.
- [ ] **L04 Applied filters.** Trace `FilterConditionEditor`, `FilterCondition`, `FilterActions`, `FilterPanel`, `lib/search-hidden-inputs.tsx` and each route's query schema. Keep editable filters separate from applied state. Show readable names and values, count and accessible remove controls. Cancel restores the previous state. Clear search and clear filters must have predictable scopes. Reuse chips already present in Clients, Engagements and Transactions. Verify Files size units, date ranges, role labels and archive state.
- [ ] **L05 Views and columns.** Test `ColumnSelector.tsx`, `ListViewSwitcher.tsx`, `server/list-views.ts` and their consumers with fixed columns, stale saved keys, a renamed view, denied sharing, failed save and slow retry. Preserve search and sorting according to the list contract. Verify the selection cannot hide the identifying column, the last useful column or the only route to an action.
- [ ] **L06 Selection.** Review `lib/use-page-selection.ts`, `components/RecordTableActions.tsx` and `lib/record-actions.tsx`. Show the scope at selection time. Use only eligible rows from the displayed query, update counts after refresh, clear stale confirmation on target change and return focus on Clear. Retain the explicit Files history exception. Do not equate page selection with all matching records.
- [ ] **L07 Panel placement.** Exercise all three controls with the trigger at each corner, in a scrolled container, alongside a sticky toolbar, after font or locale change, on a short phone in landscape and when resizing across mobile. Verify pointer dismissal, Escape, menu ownership and focus in a nested combobox. Keep mobile sheets as designed. If clipping persists, investigate the containing block before introducing a portal.
- [ ] **L08 Actions.** Keep frequent commands visible. Put infrequent commands in `RecordActionsMenu` with record-specific labels. Use `RecordSelectionBar` only while needed. Keep destructive commands identifiable and separate. Leave disabled explanations visible to keyboard and touch users. Test one-row and many-row operations with the assistant disabled.
- [ ] **L09 Density.** Honor existing appearance preferences through `AppearanceSettings.tsx` and table classes. Measure usable height including shell and banners. Test long Spanish labels, mixed currencies, long unbroken filenames, RTL-like mixed content and missing values. Avoid card nesting and repeated toolbars. Consider expandable rows only where inspecting secondary information should preserve cross-row comparison.

### N · Navigation, orientation and context

- [ ] **N01 Shell.** Trace `AppShell.tsx`, `TopbarControls.tsx`, `HubTabs.tsx`, `SectionMenu.tsx`, `AccountNav.tsx`, `SettingsNav.tsx` and `MoneyNavigation.tsx`. Keep one primary sidebar with related contextual views. Verify active location, long titles, breadcrumb return, keyboard order and mobile first tap. Compare sticky location and active-tab options separately before changing them.
- [ ] **N02 Discovery.** Compare menu, `CommandPalette.tsx`, `ShortcutsHelp.tsx`, `HelpMenu.tsx`, route search and direct links for the same role and feature flags. Check custom work-item names, accents, aliases and unavailable results. Keep supported advanced operations reachable. Shortcut activation must not unexpectedly submit a form.
- [ ] **N03 Return contract.** Trace `router.tsx`, `lib/action-queue-return.ts`, the finance return components and Files history state. Preserve only allowed same-workspace routes and supported query fields. Test stale or missing source, modified URL, browser Back and Forward, explicit close, tab opened from a link and reload. Restore focus to the invoking control, a neighboring record or the list heading when removed.
- [ ] **N04 Home.** Review `components/dashboard/HomeDashboard.tsx`, onboarding checklists, `AppShellSkeleton.tsx` and Notifications. Rank urgent items before optional summaries. Distinguish stale counts, partial failure and zero work. Each preview needs an exact record or scoped destination. Verify read-state updates do not reorder a focused item unexpectedly.
- [ ] **N05 Settings information architecture.** Resolve destinations from `settings/facts.ts`, `core-scopes.ts`, `hrefs.ts`, `SettingsTabs.tsx`, `SettingsScopeHub.tsx`, `FeatureSettingsLink.tsx` and `SettingsLink.tsx`. Update the source manifest and regenerate through repository tooling. Do not edit `settings-manifest.gen.ts` or `routeTree.gen.ts` by hand.

### F · Create, edit, inspect and recover

- [ ] **F01 Choose the surface by task.** Inline for small local changes, disclosure for optional detail, menu for occasional commands, panel for one record, dialog for a short focused action, steps for dependent decisions and a page for sustained editing. Compare `ui/dialog.tsx`, `ui/drawer.tsx`, `ui/panel.tsx` and existing panel consumers before proposing a new inspector. Keep a full-page direct entry and a clear exit.
- [ ] **F02 Required fields.** Trace `lib/app-form.tsx`, `ui/label.tsx`, date, time, numeric, password, file and selection inputs. Keep required fields and validation visible. When a choice changes required fields, preserve valid input, invalidate stale dependent values and avoid submitting hidden contradictory fields. Expand the section containing the first error and focus it.
- [ ] **F03 Related creation.** Inventory allowed read, create and select operations independently for client, supplier, account, category, payment method, product and resource. Reuse existing inline creation where safe. A missing capability needs a product decision before adding endpoints. Preserve the parent draft, cancel without mutation and select exactly the returned authorized ID on success. Avoid opening a second modal over a modal.
- [ ] **F04 Record lookup.** Compare `ReceivableClient.tsx`, `TransactionOption.tsx`, `ui/autocomplete.tsx`, `ui/combobox.tsx` and the engagement client search. Include a human-readable distinguishing value, loading, no matches, more results, denied and retry. Resolve late responses against the active workspace and query. Enter must not submit the wrong form. Check paste, keyboard, touch and a recently created option.
- [ ] **F05 Draft lifecycle.** Review `lib/form-draft.ts`, `lib/assistant-drafts.ts`, `invitation-prehydration.ts`, `confirmed-action.ts` and module draft helpers. Specify field allowlist, actor, workspace, object, operation, expiration and explicit discard. Restore once, never replay a write, and clear on confirmed success. Test close, Escape, navigation, refresh, storage denial, login expiry and returning as another user.
- [ ] **F06 Outcome model.** Distinguish invalid input, permission change, conflict, known rejection, confirmed success and unknown result. Keep the operation's existing request identity. Refresh the authoritative state before retrying uncertain operations. Use `lib/focus-alert.tsx`, `lib/use-error-notice.ts`, `UndoToast.tsx` and `ui/alert-dialog.tsx` as appropriate. Offer undo only when the underlying operation is reversible.
- [ ] **F07 States.** Audit `DeferredSection.tsx`, `lib/route-boundaries.tsx`, `lib/state-page.tsx`, `lib/status-screen.tsx`, `lib/empty-state.tsx` and the pending skeleton. Differentiate first use, no matches, partial data, offline, restricted, missing and failed. Keep existing data available during nonblocking refresh. Retry the failed section only when independent. State what happened and give one safe next action.

### M · Money and reports

- [ ] **M01 Entry.** Preserve Overview, Pending and Transactions. Compare the Record chooser with search using the same permitted destinations. Separate new money from settling an existing document. No shortcut posts a payment. Keep setup and planning reachable.
- [ ] **M02 Rows and totals.** Trace `lib/transaction-flow.ts`, `server/workspace-transactions.ts`, `server/finance-movements.ts` and the Transactions route. Retain prominent concept, secondary date and account where available, alternating rows and aligned signed amounts. Verify separate income and expense subtotals, net per currency, void exclusions and unavailable precision. Never sum unlike currencies or infer exact amounts from display strings.
- [ ] **M03 Identity.** Review `server/finance-receivables.ts`, `finance-payables.ts`, `FinanceEvidence.tsx`, `FinanceExpenseSource.tsx` and `finance-provider-collections.tsx`. Show the document, party, issued and due dates, paid amount and remaining amount where relevant. If a label is genuinely absent, trace the authorized loader and contract before adding data. Avoid a request per row.
- [ ] **M04 Actions.** Check amount, currency, source, destination, fees, effective date and resulting balance before confirmation. Cover partial payments, transfers, reversals, merged or removed accounts, credit documents, installments, insufficient available data and dates across local day boundaries. Retain existing domain validation and recovery.
- [ ] **M05 Reporting.** Exercise `FinanceReportTable.tsx`, `charts.tsx`, `MoneyExport.tsx`, `server/finance-reports.ts`, `finance-{closing,comparison,obligations,report}-return.tsx`. Label period, currency, scope and missing data. Provide accessible equivalents for plots. Validate subtotals, export scope, configured limits and return to the same section. Test the existing 10,000-row contract only where it applies.

### C · Clients, Catalog and inventory

- [ ] **C01 Client profile.** Prioritize name, permitted contact, next action and recent activity. Group `ClientFollowUps`, `ClientReceivableReminders`, `ClientAttendanceHistory`, onboarding and communication preferences by task. Separate absent data from unavailable sections. Verify deep links to notes, messages, bookings and finance for different roles.
- [ ] **C02 Catalog.** Keep search, availability, price, unit and correct add action discoverable. Test duplicate variants, missing images, archived items and long service names. Compare a gallery only for visual selection. Preserve table comparison and scanner entry when supported.
- [ ] **C03 Inventory.** Check `CatalogStock.tsx`, `CatalogStockFlows.tsx` and `server/catalog.ts` for lot identity, unit, location, quantity, preview and outcome. Reconcile a stale inventory count before repeating an operation. Verify unavailable stock features do not block ordinary catalog use.

### D · Files and evidence

- [ ] **D01** Trace `server/files.ts`, `files-export.ts`, detail, copy, download, versions and evidence entry points. Distinguish similar filenames by version, author and date when available. Keep size and MIME accessible. Indicate the exact revision downloaded. Preserve list context without including arbitrary destinations.
- [ ] **D02** Check upload progress, size and type rejection, interrupted transfers, duplicate names and inaccessible history. Offer contextual preview only for supported safe formats. Preserve direct download and permission checks. Never auto-open untrusted content.

### E · Engagements, stages and review

- [ ] **E01** Compare `server/engagements.ts`, `engagement-board.ts`, `engagement-actions.ts` and `review-cases.ts`. Preserve supported filters across compatible views and explain filters that cannot transfer. Show owner, urgency, exact due date and meaningful stage. Confirm only currently eligible targets. Keyboard users need the same stage movement and recovery.
- [ ] **E02** Use `components/stage-editor.tsx`, `stage-editor-model.ts`, `stage-editor-copy.ts` and `lib/workspace-terms.ts`. Recheck outstanding stage-plan items against current code. Keep stable IDs, permission boundaries, singular and plural forms, locked stages, reorder focus and discard behavior. Preserve user-authored content in notes and stale review resolution.
- [ ] **E03** Exercise `TaskReview.tsx`, `review-apply-shell.tsx`, `engagement-notes.tsx`, `rich-notes-editor.tsx` and `notes-source.ts`. Identify proposed changes, author, affected object and decision before applying. Preserve edits and linked source on conflict, decline, retry and return.

### B · Bookings, public forms and attendance

- [ ] **B01** Follow `server/scheduling.ts`, `scheduling-mutations.ts`, `client-bookings.ts`, `customer-bookings.ts` and `group-scheduling.ts`. Show timezone and resource adjacent to availability. Check daylight changes, occupied slots, simultaneous booking, reschedule, cancellation, and a chronological mobile agenda. Preserve selected day and resource.
- [ ] **B02** Trace `GroupSessionViews`, `GroupAttendance`, `CheckInScanner`, `CourtesyStatus` and `CustomerGrantSection`. Test denied camera access, manual alternative, duplicate scan, capacity, entitlement and revocation. Keep one person's information out of another's confirmation.
- [ ] **B03** Exercise `PublicIntake`, `PromotionalWithdrawalForm` and verification forms. Keep public journeys independent of an authenticated workspace shell. Verify expired, withdrawn, already processed and wrong-user links. Use synthetic links and suppress outbound delivery.

### A · Account, authentication and invitations

- [ ] **A01** Trace `password-fields.tsx`, `verify-token-form.tsx`, `continue-page.tsx`, `InviteSharePanel.tsx`, `lib/invitation-errors.ts` and account routes. Check accessible labels, autofill, password manager interaction, one-time codes, alternate methods, neutral errors and completion after interruption. Keep sensitive values out of history, analytics and evidence.
- [ ] **A02** For account, topbar and appearance preferences, test one failed field among successful saves. Reconcile server values, show a scoped retry and retain unsaved changes. Verify language and theme across full navigation. Inspect any overlapping open fixes before duplicating work.

### G · Governance and settings

- [ ] **G01** Test `server/workspace-settings.ts`, `managed-workspaces.ts`, `transaction-settings.ts` and each editor in the ledger. Multiple editors need independent save, busy, failure and success boundaries. Preserve section focus and other edits. Check direct URLs and search when settings are unavailable.
- [ ] **G02** Separate role changes, ownership transfer, target limits, access grants, key issuance, data export and deletion. Show the affected workspace or person and the actual consequence. Invalidate confirmation after target or effect changes. Never expose a secret again to simplify recovery.
- [ ] **G03** Verify asynchronous work with synthetic queued, in-progress, delivered, failed and indeterminate outcomes. Check audit and delivery detail, long identifiers, retry and redaction. Cross-check [historical admin measurements](docs/design/history/ui-measurement-admin.md) against live behavior.

### I · Assistant, automation and conversations

- [ ] **I01** Trace `AssistantPanel.tsx`, `AskAIButton.tsx`, `MarkdownContent.tsx`, `AIProviderModels.tsx`, `server/ai-settings.ts` and `webmcp.ts`. Verify selected references, unavailable capabilities, interrupted streaming, long responses, nested scrolling, approvals and return to the source. Keep an explicit distinction between a suggestion and a completed operation.
- [ ] **I02** Test draft scope, provider disconnect, model filtering, unsaved edits, approval expiry, active conversation deletion and repeated connection loss. Do not persist private prompts outside the existing contract. Never make chat the only way to perform a supported task.

### Q · Shared controls, performance and generated applications

- [ ] **Q01** Audit `components/ui/` and existing `stories/` by behavior. Inputs, dates and numeric controls need localized labels and validation. Tabs and menus need keyboard and pointer parity. Dialogs and drawers need focus return. Alerts and progress need appropriate announcements. Tooltips cannot be the sole instructions. Check disabled, loading, long text, reduced motion, high zoom and dark mode.
- [ ] **Q02** Compare the skeleton and populated geometry at first paint, hydration, route transition and background refresh. Use the [historical measurement notes](docs/design/history/ui-measurement.md) as a starting point. Measure before changing polling, preload, virtualization, query cache or pending delays. Avoid moving focus on live notifications and client events.
- [ ] **Q03** Check generator inputs under `internal/scaffold/starter/base/` and `internal/scaffold/starter/capabilities/`, including imports, conditional references, assets and tests. Verify enabled and absent modules separately. Keep automatic copies separate from handwritten overrides. Avoid adding a disabled feature to a minimal build.
- [ ] **Q04** When a change crosses the data boundary, trace route loader, query key, server adapter, private UI contract, Go handler, policy, DTO and fixture. Confirm response fields are permitted. Cover empty and restricted responses before changing a contract. Follow [architecture](docs/architecture/architecture.md). Avoid backend changes for presentation-only work.

### Additional shared consumers found during the second pass

- [ ] **N06** Compare `OnboardingChecklist` on Home with `ClientOnboardingChecklist` on a profile. Verify progress after completing a step elsewhere, hidden steps under reduced permissions, and a usable destination when a step becomes unavailable. Check `BrandMark` in the shell and login at narrow widths for redundant labels and loss of workspace identity.
- [ ] **C04** Follow `ClientFollowUpSettings` from Settings through the client override and next scheduled task. Compare local date labels in `client-date.ts` with the resulting due date. Distinguish an explicit override from inheriting the workspace default.
- [ ] **G04** Audit `EventCell` in both audit history and webhook deliveries. Use a long synthetic identifier and multiline content. Keep values readable, preserve redaction and prevent nested horizontal scrolling from trapping keyboard users.
- [ ] **M06** Verify `finance-receivable-reminder.tsx` and `server/receivable-reminders.ts` preserve the distinction between suppressed, pending, accepted, delivered, failed and unknown outcomes. An accepted message is not proof of delivery. Reconcile unknown status before offering another send. Test with a stub only.
- [ ] **M07** Exercise each return component individually, including `finance-obligations-return.tsx`, `finance-closing-return.tsx`, `finance-report-return.tsx` and `finance-comparison-return.tsx`. Verify malformed destinations, a different workspace, a missing period and history navigation. Compare `lib/money-workbook.ts` output with the visible scope using `lib/money-workbook.test.mjs`.
- [ ] **A03** Trace `lib/auth-redirects.ts`, `lib/route-id.ts` and `lib/use-route-query.ts` before changing authentication returns. Test a slow loader, a signed-out refresh and an expired continuation. Preserve the allowed destination without flashing another user's content.

### How to split the first implementation changes

1. **Reproduce Files return loss.** Extend the existing browser test with ordinary detail and Copy from the same filtered list used for Versions. Capture explicit Back and browser Back separately. If they diverge, fix origin handling at the list and the affected child route. Reuse the current actor and workspace checks. Verify all three entry paths before moving on.
2. **Make receivable identity consistent.** Start with two anonymous-name records and two matching names. Test both list renderers and the picker in English and Spanish. Prefer one small display helper when the same allowed fields exist. Change the adapter only if the response lacks necessary permitted information.
3. **Close selection gaps.** Test query and role changes with a pending bulk confirmation. Inspect the current selection and proposed targets together. Reset confirmation if the effective target set changes. Preserve the existing select-all-page limit and check that disabled rows stay excluded.
4. **Compare the three pilot headers.** Capture initial, filtered, selected and empty states on the same fixture. Try the existing header and toolbar classes before extracting a new component. Keep separate action slots for creation, current query actions and record actions. Verify each action remains reachable after wrapping.
5. **Expand by matching behavior.** Use the P and S signals below to visit remaining consumers. Use the L signal to check both presentation modes. Repeat for forms, disclosure, errors and deferred sections. If the existing behavior passes, record the evidence and leave it intact.

## Route ledger

The ledger includes 160 TypeScript sources beneath `frontend/src/routes/`. The generated tree imports 149, including endpoints and layout routes. The other eleven are colocated helpers.

**Path key.** `W/` expands to `workspaces/$workspaceId/`. Preserve TanStack filenames exactly, including underscores. Use router-generated URLs for navigation. Files with a leading hyphen support other routes.

**Starter key.** Under `internal/scaffold/starter/`, base means the same path beneath `base/frontend/src/routes/`, tmpl adds `.tmpl` there. A capability name points to `capabilities/<name>/app/frontend/src/routes/`. A trailing star adds `.tmpl`. There are 91 base matches and 58 capability matches. The remaining nine have no direct counterpart in these folders. Inspect generator composition, tests such as `internal/scaffold/courtesy_profile_test.go` and actual output before assuming a feature is absent or should be added.

**Source signals.** L list or table, P one of the three panel controls, S shared selection, F form, D dialog or drawer, R draft or return reference, A deferred rendering, E error or empty state, X disclosure. Signals come from direct source references only. A dash means no signal in that scan. Follow child components for actual behavior. P appears in 25 files including the gallery. S appears in six. Combine these shared workstreams with the route's primary assignment.


### Account, entry, public links and transport

| Source | Starter | Signals | Work | Required case |
| --- | --- | --- | --- | --- |
| `__root.tsx` | tmpl | AE | N1 | Route errors, signed-out redirects and locale changes retain a useful destination. Verify focus after deferred navigation. |
| `account/ai.tsx` | tmpl | FRE | A2 | Separate personal AI preferences from workspace policy. Test unavailable provider and partial save. |
| `account/index.tsx` | tmpl | FRE | A2 | Exercise profile and appearance changes separately. Reconcile partial success before showing Saved. |
| `account/language.tsx` | tmpl | FRE | A2 | Keep the selected language on save failure. Confirm translated navigation and current location after success. |
| `account/route.tsx` | tmpl | R | N1 | Retain account section, return to workspace and focus across direct entry. |
| `account/security.tsx` | tmpl | FRE | A1 | Separate passkey, password and MFA tasks. Preserve safe inputs on failure and label the affected credential. |
| `account/sessions.tsx` | tmpl | LDRE | A1 | Distinguish this device before revocation. Test long device names, revoked sessions and last-page removal. |
| `account/verify-email/$token.tsx` | tmpl | FE | A1 | Expired, consumed and valid links need distinct next steps. Keep tokens out of visible crumbs. |
| `admin/workspace-allowances.tsx` | tmpl | FRE | G2 | Show workspace identity, units, current use and requested allowance before saving. |
| `auth/oidc/$providerId/callback.tsx` | tmpl | R | A1 | Verify canceled provider flow and failed callback return to usable sign-in without replay. |
| `auth/oidc/$providerId/index.tsx` | tmpl | R | A1 | Preserve a validated destination through provider handoff. Check unavailable provider entry. |
| `customer-grants.tsx` | customer-grants\* | FE | B1 | Show grant subject, workspace and effect of revocation. Check expired access. |
| `dev-gallery.tsx` | — | PDREX | Q2 | Add long labels, identical names, narrow container and short-height panel examples to the gallery. |
| `index.tsx` | tmpl | FRE | N1 | Distinguish similar workspaces and recoverable items. Check truncated names and pending invitations. |
| `intake-client/$workspaceShortId/$clientId.tsx` | clients | R | B1 | Preserve the intake notification destination across sign-in. Match numeric-looking short IDs only against workspace short IDs. Test missing access and malformed client IDs. |
| `intake/$token.tsx` | tmpl | — | B1 | Test public intake with missing required data, stale link, failed submission and successful return. |
| `intake_.tsx` | tmpl | — | B1 | Inspect parent route behavior for invalid intake links. Preserve public context. |
| `invitations/$token.tsx` | tmpl | RE | A1 | Identify inviting workspace and role. Separate expired, already joined and wrong-account states. |
| `invitations/$token/verify.tsx` | tmpl | — | A1 | Verify resend cooldown, failed verification and return to the intended invitation. |
| `invitations/continue.tsx` | tmpl | FRE | A1 | Preserve continuation after login. Reopening a completed invitation must be safe. |
| `login.tsx` | tmpl | FRE | A1 | Test password and provider entry, expired session and return to an authorized draft. |
| `managed-invitations/$token.tsx` | tmpl | E | A1 | Distinguish managing and target workspace before accepting delegated access. |
| `managed-invitations/continue.tsx` | tmpl | FDRE | A1 | Keep target identity through account changes and prevent unintended acceptance on return. |
| `managed-invitations/verify/$token.tsx` | tmpl | R | A1 | Confirm verified identity and target after expired or replaced links. |
| `mfa.tsx` | tmpl | FRE | A1 | Exercise code entry, recovery path, paste, failed challenge and focus restoration. |
| `my-bookings.tsx` | — | FREX | B1 | Separate upcoming from past bookings. Show local date, resource and cancellation effect. |
| `notifications.tsx` | tmpl | RE | N1 | Group by time and state. Check keyboard opening, exact source and unavailable target. |
| `notifications_.events.ts` | base | — | N1 | Transport only. Test reconnect, duplicate events and retention of focused notification. |
| `oauth/authorize.tsx` | tmpl | FRE | A1 | Keep requesting app, workspace and requested permissions visible through approval and cancellation. |
| `password-reset.tsx` | tmpl | FE | A1 | Retain privacy-preserving reset response and provide a clear sign-in return. |
| `password-reset/$token.tsx` | tmpl | FE | A1 | Exercise expired link, invalid password, confirmation and recovery without persisting secrets. |
| `setup.tsx` | tmpl | FE | A1 | Verify first workspace creation, retry after uncertainty and disabled setup on configured systems. |
| `unsubscribe/$token.tsx` | clients\* | — | B1 | Confirm subscription scope and already-unsubscribed state. Avoid revealing unrelated recipients. |
| `unsubscribe_.tsx` | clients\* | — | B1 | Check wrapper redirects and missing token fallback without introducing a new screen. |
| `verify-client-email/$workspaceId.tsx` | clients\* | FE | B1 | Explain failed client verification and safe return to the matching workspace. |
| `webhooks/resend/$endpointToken.ts` | base | — | Q2 | Transport only. Exercise synthetic duplicate delivery and inspect resulting email state in Settings. |
| `webhooks/stripe/$endpointToken.ts` | finance | — | Q2 | Transport only. Verify delayed synthetic payment status in reconciliation, never replay a real event. |

### Workspace records, collaboration and files

| Source | Starter | Signals | Work | Required case |
| --- | --- | --- | --- | --- |
| `W/assistant_.stream.ts` | base | — | I1 | Transport only. Reconnect during a draft or approval and avoid duplicate messages and actions. |
| `W/catalog.tsx` | tmpl | LPSFDREX | C1 | Preserve term, archive state, sort and price edits through detail, browser history and stock tasks. |
| `W/clients/$clientId.tsx` | tmpl | FRAEX | C1 | Prioritize identity, next follow-up and recent activity. Retry failed sections independently. |
| `W/clients/$clientId_.communication-preferences.tsx` | tmpl | FDRE | C1 | Distinguish contact choice, consent and effective delivery state. Confirm only changed preferences. |
| `W/clients/$clientId_.follow-ups.tsx` | group-sessions | FRE | C1 | Show overdue items, owner and precise due date. Return to the same client and filter. |
| `W/clients/$clientId_.messages.new.tsx` | tmpl | FRE | C1 | Keep recipient and channel visible while composing. Verify consent change and uncertain send outcome. |
| `W/clients/-new-client-dialog.tsx` | — | FDREX | F1 | Align dialog and full-page validation. Restore parent draft, focus and newly created client on success. |
| `W/clients/index.tsx` | tmpl | LPSFRE | L1 | Verify 20-filter boundary, archive chips, long names, table and compact action parity. |
| `W/clients/new.tsx` | tmpl | FREX | F1 | Share supported create fields and errors with dialog. Test create-only access and route interruption. |
| `W/clients/result.tsx` | tmpl | R | C1 | Provide permitted next action after creation, including when detail cannot be read. |
| `W/clients/route.tsx` | tmpl | — | N1 | Check child outlet, title and selected navigation after detail or creation. |
| `W/clients_.events.ts` | clients | — | C2 | Transport only. Refresh changed records without stealing focus or overwriting local edits. |
| `W/conversations.tsx` | base | LPSFDRE | I1 | Retain search and paging through rename. Handle active run, deletion and last result removal. |
| `W/engagements/$engagementId.tsx` | tmpl | FREX | E1 | Keep client, stage, owner and next action visible. Preserve originating board or queue. |
| `W/engagements/-engagement-draft.ts` | base | R | F1 | Review draft version, actor and workspace isolation. Restore once, discard explicitly. |
| `W/engagements/-stage-setup-draft.ts` | base | R | F1 | Verify setup draft belongs to active workflow and clears only on completion or discard. |
| `W/engagements/-stage-setup.tsx` | base | RE | E1 | Preserve stage edits during reorder and interruption. Test stage deletion with dependent records. |
| `W/engagements/actions.tsx` | tmpl | PFRE | E1 | Prioritize urgent actions. Preserve owner, filter, page and focused row after completing a task. |
| `W/engagements/actions_.recovery-style.tsx` | tmpl | — | E2 | Check recovery styling in dark mode, zoom and keyboard focus. Keep this helper out of navigation. |
| `W/engagements/board.tsx` | tmpl | PFDRE | E1 | Provide keyboard stage move and conflict recovery. Preserve filters, column position and focus. |
| `W/engagements/index.tsx` | tmpl | LPSFDRE | E1 | Invalidate confirmation when eligible IDs change. Compare list selection with actual move payload. |
| `W/engagements/new.tsx` | tmpl | FREX | E1 | Test sixth client and duplicate names beyond five suggestions. Keep inline-created client selected. |
| `W/engagements/route.tsx` | tmpl | — | N1 | Verify list, board, queue and direct entry agree on navigation and return. |
| `W/files/$fileId/copy.tsx` | tmpl | FRE | D1 | Show exact source and destination. Check conflict, cancel and return to filtered Files. |
| `W/files/$fileId/download.ts` | tmpl | — | D1 | Download only. Verify missing, denied and interrupted download handling at trigger. |
| `W/files/$fileId/index.tsx` | base | R | D1 | Preserve originating Files query in named Back action. Distinguish current version from history. |
| `W/files/$fileId/versions.tsx` | tmpl | FRE | D1 | Keep existing history restoration. Verify returning after add, clear and permission change. |
| `W/files/$fileId/versions_.$versionFileId.download.ts` | tmpl | — | D1 | Download only. Ensure selected revision, file name and denied state agree with the trigger. |
| `W/files/-return.ts` | base | R | D1 | Return through history only for matching Files origins. Preserve normal navigation for direct visits and modified clicks. |
| `W/files/index.tsx` | tmpl | LPSFREX | D1 | Row, Open and Copy return covered. Verify version and metadata distinguish same-name files. |

### Finance and document flows

| Source | Starter | Signals | Work | Required case |
| --- | --- | --- | --- | --- |
| `W/finance/-internal-link.tsx` | — | — | M2 | Check internal link fallback, modifier-click and supported search parameters. |
| `W/finance/-money-list.tsx` | — | DE | M1 | Replace bare client ID fallback with permitted identity and useful secondary reference. |
| `W/finance/-report-labels.ts` | finance | — | M2 | Verify localized report labels for long names, currencies and missing values. |
| `W/finance/accounts/$accountId.tsx` | finance | LPFDREX | M1 | Keep account identity and period visible across movement detail and return. |
| `W/finance/accounts/index.tsx` | finance | LPRE | M1 | Verify currency groups, inactive accounts, column scope and empty account creation. |
| `W/finance/accounts/new.tsx` | finance | FRE | F1 | Preserve originating transaction and return selected account if creation is permitted. |
| `W/finance/cards/$cardId.tsx` | finance | FREX | M1 | Distinguish statement balance, payment, limit and dates. Verify return from linked bills. |
| `W/finance/cards/index.tsx` | finance | R | M1 | Compare masked card identity, due dates and outstanding amounts in stacked and table views. |
| `W/finance/cards/new.tsx` | finance | FRE | F1 | Present required billing dates and account first. Validate conflicting cycles without losing fields. |
| `W/finance/closing.tsx` | finance | PFREX | M1 | Explain period, remaining checks and irreversible effects. Refresh after interrupted close before retry. |
| `W/finance/comparison.tsx` | finance | PFREX | M2 | Keep period headings, baselines, currency and units aligned. Test missing comparison data. |
| `W/finance/debts/$debtId.tsx` | finance | FREX | M1 | Show direction, principal, interest and remaining amount before posting movement. |
| `W/finance/debts/-principal.tsx` | — | FRE | M1 | Shared principal logic. Verify exact precision and labels in both debt directions. |
| `W/finance/debts/index.tsx` | finance | R | M1 | Distinguish owed by us from owed to us. Preserve sort when inspecting equal balances. |
| `W/finance/debts/movement.tsx` | finance | R | M1 | Show balance effect and source before submission. Test stale amount and ambiguous outcome. |
| `W/finance/debts/new.tsx` | finance | FRE | F1 | Make lender, borrower and currency explicit. Keep entered terms on validation failure. |
| `W/finance/expected-expenses/$expenseId.tsx` | finance | FRE | M1 | Distinguish planned from recorded expense. Check rescheduling and return after conversion. |
| `W/finance/expected-expenses/index.tsx` | finance | LPRA | M1 | Separate overdue, future and completed items. Retry failed options without losing the list. |
| `W/finance/expected-expenses/new.tsx` | finance | FRAE | F1 | Keep draft when dependencies fail. Return to plan with due date and account intact. |
| `W/finance/index.tsx` | finance | LFEX | M1 | Validate balance versus flow, top-three pending, latest five and links to complete lists. |
| `W/finance/obligations.tsx` | finance | LPFREX | M1 | Prioritize overdue obligations across five tables. Keep dates, currencies and section return targets. |
| `W/finance/payables/$payableId.tsx` | finance | FRAEX | M1 | Show total, paid and remaining before payment. Reconcile partial payment, evidence and retry. |
| `W/finance/payables/index.tsx` | finance | LPR | M1 | Distinguish identical supplier invoices by reference, date, currency and outstanding amount. |
| `W/finance/payables/new.tsx` | finance | FRAE | F1 | Test inline supplier creation, cancellation and failed options while retaining invoice inputs. |
| `W/finance/position.tsx` | finance | LPFRE | M2 | Preserve cross-axis comparison, group semantics and source links across account and card sections. |
| `W/finance/receivables/$receivableId.tsx` | finance | FRAEX | M1 | Label customer and document before recording receipt. Handle partial, stale and settled states. |
| `W/finance/receivables/index.tsx` | finance | LPFREX | M1 | Align customer fallback with pending list. Verify age, status, client and as-of filters. |
| `W/finance/receivables/new.tsx` | finance | FRE | F1 | Distinguish creating a receivable from receiving money. Keep client and engagement consistent. |
| `W/finance/reports.tsx` | finance\* | LPFRAEX | M1 | Denied access and date disclosure covered. Check comparison, columns, sorting and export scope on drill-down and return. |
| `W/finance/reports_.download.tsx` | finance\* | — | M1 | Download only. Verify export filters, permission, supported limits and failure at the initiating screen. |
| `W/finance/settlements/$settlementId.tsx` | finance | RE | M1 | Compare gross, fees, refunds and net against synthetic source events. Identify unmatched items. |
| `W/finance/suppliers/$supplierId.tsx` | finance | FREX | M2 | Separate contact information from unpaid documents. Preserve supplier list context. |
| `W/finance/suppliers/index.tsx` | finance | R | M2 | Disambiguate duplicate names and archived records. Keep related creation discoverable. |
| `W/finance/suppliers/new.tsx` | finance | FRE | F1 | Reuse supplier validation and return selection to originating invoice when applicable. |

### Home, review and scheduling

| Source | Starter | Signals | Work | Required case |
| --- | --- | --- | --- | --- |
| `W/index.tsx` | tmpl | RA | N1 | All five activity links covered. Verify dashboard priorities and independent retry. |
| `W/review-cases/$caseId.tsx` | clients | RE | E1 | Show reason, age, source and next permitted step. Retain originating review queue. |
| `W/review-cases/$caseId_.resolve.tsx` | clients | FDRE | E1 | Preserve note on known failure. Check request key and refreshed resolution before retry. |
| `W/review-cases/index.tsx` | clients | FDRAE | E1 | Seed populated, assigned, resolved and no-match queues. Verify status, client and assignee return. |
| `W/review-cases/new.tsx` | clients | FRE | F1 | Preserve source entity and evidence. Prevent accidental duplicate cases after uncertain response. |
| `W/review-cases/route.tsx` | clients | — | N1 | Verify review detail and resolution remain reachable by direct link with correct role. |
| `W/route.tsx` | tmpl | R | N1 | Check workspace switch, missing record, denied module and global navigation state. |
| `W/scheduling.tsx` | tmpl | FDREX | B1 | Check local time, conflict, resource, group capacity, agenda fallback and booking return. |

### Settings and managed workspaces

| Source | Starter | Signals | Work | Required case |
| --- | --- | --- | --- | --- |
| `W/settings/ai.tsx` | ai | LPFDREX | I1 | Separate provider, model, policy, skill and usage editors. Scope errors and dirty state per editor. |
| `W/settings/audit.tsx` | tmpl | LP | G1 | Retain audit filters and sort. Inspect long event details with safe redaction and keyboard return. |
| `W/settings/authorities/intake-email.tsx` | tmpl | FRE | G1 | Explain eligibility and missing prerequisites before enabling intake email. |
| `W/settings/authorities/reminders.tsx` | tmpl | FRE | G1 | Verify authority and effective reminder state without triggering external delivery. |
| `W/settings/client-fields.tsx` | clients | FDRE | G2 | Preview required fields and affected records before metadata changes. Keep field order stable. |
| `W/settings/client-followups.tsx` | group-sessions | — | G2 | Show defaults and overrides alongside effective owner and due rule. |
| `W/settings/clients/index.tsx` | clients | — | N2 | Group client settings by task. Link to exact fields, follow-ups and templates when permitted. |
| `W/settings/currencies.tsx` | tmpl | FE | M1 | Verify precision and impact of default currency. Separate display choices from historical data. |
| `W/settings/deletion.tsx` | tmpl | FRE | G1 | Confirm workspace identity, impact, cancel and recovery. Never test destructive production actions. |
| `W/settings/email.tsx` | tmpl | FRE | G1 | Separate configuration, verification and delivery status. Protect secret values on error. |
| `W/settings/engagement-stages.tsx` | clients | FDR | E1 | Validate stage order, fallback, dependency warnings and return to originating engagement. |
| `W/settings/export.tsx` | tmpl | E | G1 | Explain export scope and availability. Support retry without duplicate generation. |
| `W/settings/export_.download.tsx` | tmpl | — | G1 | Download only. Verify expired or unauthorized response and return to export status. |
| `W/settings/files/export.tsx` | files | E | D2 | Clarify selected file scope, progress, size limit and missing items in export. |
| `W/settings/files/export_.$fileId.download.tsx` | files | — | D2 | Download only. Confirm exact artifact and denied or missing recovery. |
| `W/settings/finance/index.tsx` | finance | — | N2 | Connect finance setup to its originating task. Distinguish defaults from record creation. |
| `W/settings/general.tsx` | tmpl | FRE | G1 | Separate independent save areas. Verify partial success and unsaved changes on navigation. |
| `W/settings/index.tsx` | tmpl | — | N1 | Check unaccented search, task labels, direct section links and permission-filtered results. |
| `W/settings/intake.tsx` | clients | FRE | B2 | Distinguish preview, publication and required fields. Verify unavailable public link. |
| `W/settings/invitations.tsx` | tmpl | LPFRE | G1 | Show invited address, role and pending invitation before resending or revoking. |
| `W/settings/managed-workspaces/$targetId/connections.tsx` | tmpl | FE | G1 | Keep target workspace visible through connect, disconnect and stale state. |
| `W/settings/managed-workspaces/$targetId/features.tsx` | tmpl | FE | G1 | Show inherited, enabled and unavailable features with impact of a change. |
| `W/settings/managed-workspaces/$targetId/grants.tsx` | tmpl | FRE | G1 | Confirm granting actor, target, permission scope and expiry. |
| `W/settings/managed-workspaces/$targetId/limits.tsx` | tmpl | FRE | G1 | Display unit, existing consumption and proposed limit before applying changes. |
| `W/settings/managed-workspaces/-targets.ts` | — | — | G1 | Validate allowed targets and denied fallback. Never retain another workspace selection. |
| `W/settings/managed-workspaces/index.tsx` | tmpl | LPE | G1 | Make managing and managed workspaces distinguishable across sorting and detail. |
| `W/settings/managed-workspaces/presets/-target-state.ts` | — | — | G1 | Invalidate preset preview when target changes or eligibility expires. |
| `W/settings/managed-workspaces/presets/apply/$targetId.tsx` | tmpl | FREX | G1 | Show diff for one target. Retain safe choices on conflict and refresh before reapplying. |
| `W/settings/managed-workspaces/presets/index.tsx` | tmpl | E | G2 | Distinguish preset identity, affected settings and next action. |
| `W/settings/managed-workspaces/presets/invitations/new.tsx` | tmpl | FREX | G1 | Verify target, preset and invitee together. Prevent replay after ambiguous submission. |
| `W/settings/managed-workspaces/presets/route.tsx` | tmpl | — | N2 | Preserve preset navigation context, including deep links and access changes. |
| `W/settings/managed-workspaces/route.tsx` | — | — | N1 | Preserve managing workspace in title and navigation when switching target. |
| `W/settings/member-tokens.tsx` | tmpl | FRE | G1 | Show member and token scope. Verify one-time display, dismissal and revocation states. |
| `W/settings/members.tsx` | tmpl | LPFREX | G1 | Preserve filters, sorting and actions at narrow width. Test role changes on last page. |
| `W/settings/ownership.tsx` | tmpl | FRE | G1 | Keep current and new owner distinct. Verify cancellation, reauthentication and stale eligibility. |
| `W/settings/provisioning.tsx` | tmpl | FRE | G1 | Show target, step status, partial failures and safe recovery after interrupted provisioning. |
| `W/settings/receivable-reminders.tsx` | finance | FDE | M2 | Verify reminder cutoff and next local execution. Use synthetic data with delivery disabled. |
| `W/settings/reply-sources.tsx` | clients | FRE | G2 | Explain source identity, routing and unverified or disabled status. |
| `W/settings/roles.tsx` | tmpl | — | G1 | Compare roles by scope and membership. Keep copy and edit distinguishable. |
| `W/settings/roles/$roleId.tsx` | tmpl | FRE | G1 | Track changed permissions by group. Preserve jump focus and edits on conflict. |
| `W/settings/route.tsx` | tmpl | — | N1 | Verify settings navigation, search, role changes and return from nested editors. |
| `W/settings/stripe.tsx` | finance | FRE | M1 | Distinguish connection, sync, exception and settlement status. Use stubbed provider data. |
| `W/settings/tokens.tsx` | tmpl | FRE | G1 | Exercise expiry near midnight, one-time copy, scope and revoke without persisting token values. |
| `W/settings/transactions/categories.tsx` | transactions | FREX | F1 | Return created category to matching income or expense draft. Preserve parent fields. |
| `W/settings/transactions/index.tsx` | transactions | E | N2 | Expose transaction configuration by task with return to the original record flow. |
| `W/settings/transactions/payment-methods.tsx` | transactions | FRE | F1 | Return new payment method to draft. Preserve selected account, amount and transaction direction. |
| `W/settings/webhooks/$webhookId/deliveries.tsx` | tmpl | LP | G1 | Distinguish pending, delivered and failed attempts. Reconcile asynchronous updates after retry. |
| `W/settings/webhooks/index.tsx` | tmpl | FRE | G1 | Keep destination, events and enabled state visible. Confirm rotation or removal without exposing secrets. |
| `W/settings/webhooks/route.tsx` | tmpl | — | N2 | Verify parent and deliveries navigation, denied state and exact webhook return. |

### Transactions and workspace recovery

| Source | Starter | Signals | Work | Required case |
| --- | --- | --- | --- | --- |
| `W/transactions.tsx` | tmpl | LPSFDREX | M1 | Test signed compact rows, mixed currencies, voided items, selection totals, filters, detail and drafts. |
| `workspaces/recoverable.tsx` | tmpl | RE | G1 | Identify recoverable workspace, expiry and next action. Verify missing and expired state. |

## Verification and closure

### Pilot tasks and acceptance

Use isolated synthetic fixtures. Do not depend on real customer information. Follow [browser review](docs/design/review.md) and the [fixture workflow](docs/development/development.md#change-workflow). For every task, record entry, role, visible actions, completion signal and return path. Independently verify capability parity with the pre-change screen.

| Task | Deliberate stress case | Passing evidence |
| --- | --- | --- |
| Find an expense and return | Identical amounts, different accounts, voided sibling on page two | Correct signed record opens. Same filters, sort, page and focus on return. |
| Select and compare entries | Two currencies, different precision and one voided row | Exact subtotals per currency, exclusions explained and no stale selection on a different query. |
| Record an expense | Missing category and missing payment method | Complete each separately. Preserve parent amount and date on success, denial and cancel. |
| Settle a balance | Two similar documents, partial payment and lost response | Correct remaining amount and no duplicate settlement. |
| Inspect a client | Same name, different contacts and restricted follow-up data | Correct profile, no unauthorized information and useful next action. |
| Find a product | Similar variants, archived product and long translated names | Compare price and availability, return to the same search and preserve allowed edits. |
| Inspect a file | Same filename, two revisions, removed selection | Open, Versions and Copy return correctly. Download selects the intended revision. |
| Move work | One selected row loses eligibility mid-task | Updated targets and renewed confirmation. Queue and board keep compatible context. |
| Book a slot | Resource becomes unavailable during confirmation | Conflict explained with alternatives and retained local date. |
| Edit a role | Long permission group, zoom, save conflict | Jump and keyboard focus work. Changes remain reviewable. No unintended grant. |
| Investigate an alert | Expired access or missing linked object | Recover to a meaningful list with the denied object hidden. |
| Resume after interruption | Login required, history restore, second workspace | Authorized draft restored once, no cross-user information and no automatic submit. |

### Cross-cutting test matrix

- **Layout.** Capture desktop 1440×900, historical Catalog 1126×861, short 800×520, 360px and 320px widths. Test immediately above and below actual breakpoints, narrow containers on wide screens, zoom at 200% and reflow at 400%. Check sticky shell, mobile keyboard, touch gestures and landscape. Repeat with an open assistant or inspector.
- **Input.** Mouse, keyboard only, touch and screen reader. Tab forward and backward, use Enter, Space and Escape, navigate with browser history and check visible focus after dismissal. Verify names, roles, error relationships, live announcements and no duplicate hidden controls. Respect motion and theme choices.
- **Data.** Zero, one, multiple pages, final page deletion, repeated values, missing labels, long untranslated values, 20+ conditions, delayed and stale results, empty required catalogs, mixed precision and overlapping times. Use a known expected result for totals.
- **Roles.** Owner, limited member, read-only, create-only, denied, public link, expired session, changed membership and workspace switch where applicable. Test feature absent and enabled. Verify both UI discoverability and actual authorization.
- **Failure.** Slow initial request, independent section failure, interrupted submit, 403, missing object, validation, conflict, rate limiting, server failure, offline and reconnect. Verify the existing API's actual response vocabulary. Do not treat an ambiguous write as a known rejection.
- **Language.** English and Spanish, long workspace terms, accented search, long identifiers, local dates, timezones, currency formatting and dark mode. Ensure translations describe the task rather than technical state.

### Existing checks to extend

Run from the repository root with dependencies installed in the worktree. Respect the fixture lock. Reuse results only for unchanged inputs. Plain browser scripts need their own documented arguments and fixture setup.

| Scope | Start with | Add coverage |
| --- | --- | --- |
| List placement and selection | `node --test frontend/src/components/RecordTableActions.test.mjs frontend/src/components/ListViewSwitcher.starter.test.mjs` | Actual CSS, resize, scroll, unsupported saved filters, late open, sort and workspace reset |
| Record rendering | `frontend/src/components/RecordViews.test.mjs`, `ColumnSelector.test.mjs`, `ui/dialog.test.mjs` | Ordered columns, long labels, missing data, final action reachability and no nested interactive controls |
| Live lists | `frontend/list-recovery-smoke.mjs`, `frontend/selection-clear-smoke.mjs`, `frontend/transactions-table-smoke.mjs`, `frontend/catalog-smoke.mjs` | Ordinary Open and Copy return, compact/table switch, selected IDs versus actual operation |
| Shell and access | `frontend/navigation-smoke.mjs`, `frontend/accessibility-smoke.mjs`, `frontend/src/design-lint.test.mjs`, `frontend/src/sensitive-forms.test.mjs` | Long aliases, first tap, keyboard, transient errors, links and permission changes |
| Money | `frontend/ssr-regression-finance.test.mjs`, `frontend/src/lib/transaction-flow.test.mjs`, `frontend/ssr-reconciliation-safety.test.mjs` | Lost result, duplicate documents, exact amounts, scope and report return |
| Clients, stock and booking | `frontend/ssr-regression-clients.test.mjs`, `frontend/src/components/CatalogStock.test.mjs`, `frontend/src/server/scheduling-mutations.test.mjs` | Interrupted drafts, sixth result, ambiguous stock and late conflicts |
| Settings and platform | `frontend/ssr-regression-platform.test.mjs`, `frontend/src/settings/settings-parity.test.mjs`, `frontend/src/settings/settings.test.mjs` | Search aliases, role-specific actions, independent saves and long translated values |
| Assistant | `frontend/src/components/AssistantPanel.privacy.test.mjs`, `frontend/src/components/AIProviderModels.privacy.test.mjs`, `frontend/src/lib/assistant-drafts.test.mjs` | Scope change, delayed model list, interruption and permission loss |
| Generator | `node scripts/check-scaffold-frontend-syntax.mjs`, `make scaffold-smoke` | Verify the final changed templates, not just the main app. Smoke both included and omitted capabilities. |

1. Record the baseline with `git rev-parse HEAD` and `git status --short --branch`. Check `node scripts/table-browser-fixture.mjs --status` before starting a fixture. Use `node scripts/table-browser-fixture.mjs` or its Money profile separately. Use only the printed local origin and synthetic IDs. A timeout or skipped authenticated session is an open verification gap.
2. Run the smallest affected regression first. For code edits run the repository's `make fast-check` on the final tree. Serialize dependency writers. Repeat affected checks when inputs change. Follow the repository's PR and release gates only when preparing those deliveries.
3. Record evidence per task with revision, modified files, route, role, fixture, locale, viewport, steps, expected and actual result, screenshots, test command, outcome and unresolved risk. Remove personal data and tokens. Separate automated checks from observed task completion and user testing.

### Completion loop

- [ ] Re-enumerate tracked and new route files, TanStack imports, shared controls, styles, shell, settings registry, stories, browser checks and generator profiles. Include optional capabilities and non-route entry points.
- [ ] For every changed behavior, search by symbol, underlying mechanism and user-visible intent. Review wrappers, direct HTML, CSS-only variants, inline query builders, modal and full-page twins. A clean symbol search alone does not prove coverage.
- [ ] Compare all affected workflows with the ledger. Add a row for any new route. Mark each candidate **implemented**, **verified existing**, **needs fix**, **blocked** or **excluded with reason**. Attach a test or explicit follow-up for every confirmed gap.
- [ ] Re-run the focused journey on a second consumer and the generated application when supported. Record failed assumptions and rerun the relevant checks after fixes.
- [ ] Stop a pass when the inventories reconcile and another search adds no actionable cases. Reopen after a new route, template, permission, interaction regression or user-test finding. Never close a case solely because its component exists.

The planning inventory closes at source coverage. Product completion requires the behavior evidence above. Pending user validation includes the exact sticky location treatment, density and action placement choices, custom terminology outside work-item views, and the value of new P3 controls.
