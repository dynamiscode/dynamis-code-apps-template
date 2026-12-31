# Interaction rules for every browser journey

Apply these decisions to new and existing workflows, from public links to administration. This is a standalone template standard. It requires no installed skill. A route is an address, not a requirement for a separate screen.

[Task principles](#design-for-the-task) · [Pattern choices](#decide-before-building) · [Review](review.md) · [Visual language](visual-language.md#selected-patterns)

## Navigation contract for fixes and new features

Before changing a route, list its user outcome, allowed roles, feature flags,
workspace, entry points, parent, completion and return. Check every consumer of
the shared control. Include deep links, mobile menus, search results, empty
states, notifications and any old address that users may have saved.

| Decision | Rule | Reject the change when |
|---|---|---|
| New domain | Give a recurring, independent area of work one workspace entry. Group by user goal. | A database entity or permission alone creates a sidebar link. |
| Activity | Show frequent peer views directly. Group secondary destinations by purpose under a named control. | Search, hover, an unlabeled icon or prior data is the only way in. |
| Configuration | Put defaults and access rules in Settings. Link to relevant settings from the task. | A user must visit configuration for routine work. |
| Object action | Put the primary verb beside its object. Keep advanced operations reachable on touch. | Multiple controls perform the same action in one toolbar. |
| Orientation | Name the workspace, activity and object where needed. Mark the exact page as current and distinguish a parent location. | A parent claims to be the current page or a closed menu hides the active activity. |
| Scope | State the affected workspace, period, filters, selection and count when they affect the result. Name both workspaces for delegated changes. | Users cannot distinguish this page, selected rows and all matches before a bulk operation. |
| Access | Derive links and search from the same feature and permission facts. Keep server authorization independent. | A restricted user sees private suggestions or loses their only permitted task. |
| Return | Restore validated filters, sort, page, selection, focus and scroll within the same workspace. Provide a named fallback on direct entry. | Back loses work or switching workspaces carries record IDs, selections or drafts across boundaries. |

For each changed journey, start at Home and repeat from a direct link. Exercise
an authorized and restricted role, keyboard and touch, narrow and desktop widths,
both locales, long names, no records, failure, retry and success where applicable.
Check that the next action remains visible with menus closed and reachable with
menus open. Remove redundant instructions before reducing text or hit areas.

Record evidence for discovery, orientation, scope, completion and return.
For each dimension give 0 for observed failure, 1 for partial success and 2
for demonstrated success across applicable cases. Mark missing evidence pending.
Publish a total only when all five dimensions have evidence. An access leak,
lost data or unreachable task blocks acceptance regardless of score. Ask an
independent reviewer to reproduce the weakest case, fix it in the shared owner,
add a regression check and repeat on the final revision.

## Regression cases for shared controls

Choose the row that matches the change. Reproduce the failure at the boundary
where state changes. Assert what the user can see or do after that transition.

| Control | Exercise | Expected result |
|---|---|---|
| Initial scroll | Delay scripts on a long server-rendered page. Scroll to an action, release scripts and retry at the same point. | The action stays in place. Honor explicit fragment links and restore history on subsequent navigation. |
| Navigation menu | Expand a group on a narrow screen and tap a destination once. Repeat with keyboard and Escape. | The first tap navigates. Escape closes the open group and restores focus to its trigger. |
| View switcher | Filter a list, open a peer view, interrupt loading and retry. | Retry is keyboard reachable. The requested view and supported filters survive recovery. |
| Queue link | Expire the session before opening a booking or case from a filtered queue. Sign in and return. | The destination keeps the selected record. The return link restores the same workspace, category, filters and page. Recheck access for the signed-in user. |
| Selection toolbar | Select records, change the filter, then switch workspace. | The count describes the actual targets. No selection survives the workspace change. |
| Record lookup | Enter a draft, interrupt a lookup and retry it. | Other inputs survive. A late result cannot replace a newer choice. |
| Confirmation | Open the dialog at short viewport height and tab to the final action. | The action stays visible and identifies the effect even when the heading scrolls away. |

## Responsive lists and reports

Choose by the decision a reader makes. Apply the same rules to the main app
and generated apps. Inventory affected consumers and starter templates first.

- **Read or act on one record.** At narrow widths stack labelled values under
  the row identity. Keep the primary action and selected fields readable without
  horizontal scrolling. For reports reuse `ResponsiveTable` and `ResponsiveRow`
  where available. Drive both layouts from the same ordered columns, keep the
  row header fixed in the selection and omit column controls for empty sections.
- **Compare across two axes.** Name the comparison that requires alignment.
  Keep semantic row and column headers, units and totals. If comparison is
  secondary, offer the reversible “Compare in table” toggle on narrow screens.
  Confine horizontal scrolling to the matrix and support keyboard and touch.
- **Preserve scope.** Keep the applied period, filters, currency groups and
  selection clear when switching layouts. Distinguish page totals from all
  matches. Follow a source link, then cancel or save and verify return to the
  originating list or report with its validated state and focus restored.
- **Sort where supported.** Show the active field and direction in both layouts.
  Verify ascending and descending order across page boundaries and preserve
  the sort when switching layouts or returning from a record.

From the repository root run `node scripts/table-browser-fixture.mjs` once.
Use the printed origin and synthetic accounts for all checks, then stop with Ctrl-C.
For each affected app, [record rendered evidence](review.md) separately.
Exercise the generated output when a starter consumer changes. Compare narrow
and desktop views with long labels, empty sections and populated rows. Check
column changes, comparison, exact amounts, actions and return. Mark untested
paths pending.

## Location and return

- After sign-in, restore the identifiers the user explicitly selected.
  For example, creating a case from the timeline needs both the client
  and the entry. Omit the entry for a general case. Recheck access and
  the relationship on save. Never replay a write or put draft text in a URL.
- Check unsaved work on in-app navigation as well as document unload.
  Closing a panel keeps the draft. Warn before leaving the owning route,
  keep same-page lookups usable and name what leaving discards. Where a
  lookup would destroy the draft, offer the authorized destination in a
  new tab. Keep a submitted request on its existing recovery path.
- Use the active route and its authorized data for the current record.
  If the name is unavailable, use a localized object type. Never turn a
  URL parameter into visible text. Check direct entry, failed loads and
  a switch between records. Only link to parents the app actually serves.
- Keep the workspace name and active activity visible after the header
  wraps. Check both languages at 320px, 640×320 and desktop. Scroll down
  and reopen each menu after reaching its last item. Verify the first
  choice is visible, Escape returns focus and no sticky control covers
  the focused item. Test actual browser zoom separately from reflow.
- Use one page title. Give each group a distinct purpose. Keep return
  links reachable by keyboard and restore focus to the initiating action.
  Test both the main app and the smallest starter that supports the route.
- When paging one section of a record, retain the other sections' page
  numbers and the validated return path. Test the second page of a record
  opened from the second page of a filtered list.

## Actions in compact lists

- Link the named record to its own detail. If people also need its parent,
  provide a separate link with enough context to distinguish it in a list
  of links. For bookings, show the engagement name alongside the client
  and stage only when the viewer can read that relationship.

For a new list or a change to an existing list, trace one real record at
360px and desktop from discovery through completion and return.

- Put the record link and its actions beside each other. Keep checkboxes,
  menu triggers and other controls outside links. A person should be able
  to open a file, inspect versions or download it without switching layouts.
- Return to the same list history entry after previewing a file or canceling
  a copy. Keep direct links usable without a previous list. Restore only
  visible selections for the same user and workspace. A completed copy
  still returns to the unfiltered list so the new file can be found.
- Derive actions once per record from the same permissions in every layout.
  Keep destructive actions under a named disclosure when they distract from
  reading. Identify the subject and effect again before confirmation. Avoid
  repeating the full warning in every collapsed row.
- Name the available actions beside the record summary, before long
  histories. For example, “Correct or cancel receivable” becomes
  “Correct receivable” after a payment. Check the expanded controls
  against the same permissions and record state as the label.
- Start a confirmation from a record below the fold during review.
  The choice must be visible and keyboard reachable immediately. If
  other controls become unavailable, use the shared dialog. Focus the
  safe action first. Dismiss with Escape and with Cancel in separate
  runs. Both must return focus to the initiating control without
  writing or losing the user's position. After a successful move,
  identify the destination even if filters hide the moved record.
- Test with two similar records. Open the first menu, close it and open the
  second. Check visible focus, the accessible name and the exact target.
  After sorting or filtering, an open action must never move to a different
  record. WebMCP must reject hidden targets, including closed disclosures.
- Preserve the selected identifiers across layout changes. Show scope and
  count beside bulk actions. Test changing page and filtering separately.
  When the set changes, explain what remains selected before a write.
- Confirm a row action only on the documented success response. An empty
  error body does not confirm a write. For an idempotent action such as
  marking a notification as read, refresh before offering a retry. Keep
  the error beside the same record and the action next in keyboard order.
  If the record leaves the filter, explain where to check the outcome
  without offering a retry on a different row.
- If Clear removes the focused toolbar, return focus to Select or the
  first visible enabled row checkbox in that list. Never move focus on a
  background refresh or override a choice the user has already made.
  With the keyboard, select a real row, clear it, check the count and
  select again without tabbing through the page. Repeat in both layouts.
- Check the actual generated route. A shared-looking template may expose
  different actions, columns or data. Keep dependencies within the enabled
  capability set and cover the smallest supported profile.
- Keep wrapping, viewport limits and keyboard access in the shared
  confirmation component. Test it without route styles using a long
  translated name and a short viewport. Tab in both directions. Each
  focused action must be visible without manual scrolling.

## Forms with sensitive fields

Set `method="post"` in the rendered HTML of both the app and starter.
Never send credentials, verification codes or other sensitive fields by GET.
A submit handler cannot prevent native submission before hydration. Preserve
existing native POST actions. If sign-in requires JavaScript, keep its submit
button disabled until the handler is ready.

Interactive sign-in tests wait for the visible, enabled submit button
in the email form. React internals cannot tell a user when to proceed.
Keep the pre-hydration test separate so it can submit before readiness.

Check the rendered form with scripts delayed or blocked, including Enter.
After hydration, verify retry and return to the intended page. Use synthetic
data and keep sensitive values out of URLs, logs and test evidence.

## Forms that change with a choice

Apply these checks to new forms and fixes in both the app and its starter.

- Keep the subject and required decision visible. For a short set of
  mutually exclusive choices, use one labelled radio group. Reveal only
  fields needed by the chosen path. See [Microsoft Fluent radio groups](https://fluent2.microsoft.design/components/web/react/core/radiogroup/usage)
  and [IBM Carbon forms](https://www.carbondesignsystem.com/building-blocks/core/patterns/forms).
- Keep inactive values in the local draft for switching back. Exclude
  them from validation, review and submission. Changing the choice after
  review requires a fresh preview. Check both directions with filled fields.
- Use the shared field components where possible. Apply `NATIVE_FIELD_CLASS`
  to standalone native text inputs and selects that need the standard form
  treatment. `FIELD_CLASS` only sizes controls. Check empty, focused, invalid
  and disabled states in both themes. Avoid double borders on composed fields.
- Lock the reviewed values while saving. After a lost response, keep the
  original request and identifier for verification. A later access denial
  cannot establish whether the earlier write committed. After confirmed
  success, retry a failed read without submitting the change again.
- When a save replaces a collection, review the whole scope before publishing.
  A resource manager can apply a shift to several weekdays and separate a
  single exception. Keep the published week intact until confirmation. If
  it changes, show the read-only draft for comparison. Require an explicit
  replacement decision when the manager cannot see existing hours.
- Test with the response dropped after commit. Close, reopen, lose access,
  restore access and verify the actual record and every related effect once.
  State whether drafts survive route changes, reload and workspace switches.
- Change the draft owner while the editor remains mounted. Replace every
  field before the next owner can see or store it. Start with a fully
  populated draft and switch to empty, partial and unavailable storage.
  Return to the first owner and verify its original values. Test discard
  and save separately.

## Settings with multiple editors

- When one assignment appears on two lists, open the same inspector from
  either list. In Members, use a direct role or Review roles. In Roles, use
  the authorized member count, including zero. Keep the role name linked to
  its shared definition. Distinguish direct holders from inherited permissions.
  Review one person's gains, losses and retained roles before confirmation.
  Preserve the starting list and return focus there. After an uncertain save,
  offer a fresh read before allowing another review.
- Name the fields each save owns. In AI settings, configuration saves
  connection, access, modes and budgets together. Provider and model
  management actions have their own writes. Save skills owns skill choices.
  Confirm and save exceptions owns eligible actions and member grants.
- Keep drafts local to the workspace across section changes and Back.
  Saving or refreshing one editor must preserve every other draft. Guard
  exits and reloads while any editor has changes. Disable discard during
  a pending write. Test Stay and Discard with two edited sections.
- Show error counts on affected sections. Select the first invalid section
  before focusing its visible error or control. Verify keyboard access and
  narrow layouts in both languages.

## Choose by task

| Need | First choice | Escalate when |
|---|---|---|
| Change a single reversible value | Inline edit with save and cancel | Several dependent fields need review |
| Find a secondary action | Named menu on the object | A frequent action should be visible directly |
| Pick an option or read a hint | Anchored popover | Searching or creating an object needs more space |
| Inspect, add or edit one object from a list | Side panel retaining source context | Simultaneous interaction with both sides needs a nonmodal split view |
| Inspect a record before committing a board move | Link the record name to its full detail in a clearly labelled new tab | Keep the chosen stage and scroll position on the board. Recheck permission and stage before committing. |
| Decide whether to proceed with a consequential change | Short modal with named object, impact and specific verb | Inside an overlay replace its content with the decision |
| Work across many objects or enter independently | Dedicated page with a stable return path | A subordinate task can return to the object in place |

Use **guided steps** inside the chosen surface when one answer changes the next decision. Keep the subject, progress and resulting effect visible. Back preserves inputs. A changed answer invalidates obsolete previews. Do not add a wizard for a simple form. Reserve tabs for genuinely parallel views of the same subject. Do not use tabs to launch actions or mirror a route inventory. No target percentages.

## Decisions by family

| Family | Keep as working context | Resolve in context | Separate when needed |
|---|---|---|---|
| Catalog | Searchable items and variants | Add item in panel, edit a price inline | Compare many variants in a table |
| Scheduling | Calendar by resource | Book selected slot in panel, guide conflict resolution | Multi-resource availability |
| Money | Ledger, commitments, balances | Receipts in panels, allocation and transfers guided with impact | Reconciliation and reporting |
| Clients | Directory and client record | Create in panel, edit individual contact fields inline | Long relationship history |
| Engagements | Board or queue | Create in panel, change stage from record | Cross-stage workload planning |
| Review | Prioritized queue | Inspect evidence in a panel and guide resolution. Name the authorized client beside the reason in both queues and through confirmation so repeated reasons do not require a profile lookup. | Compare conflicting documents |
| Files | File list | Preview, history and restore action at file | Full document comparison |
| Conversations | Thread | Rename inline, contextual composer, confirm destructive deletion | Long thread with accessible URL |
| Home and notifications | Prioritized activity | Mark read inline, open source with return | Notification history |
| Workspace | Company settings | Edit one property inline, guide ownership transfer | Workspace recovery |
| Team | Members and roles | Invite in panel, review expanded access before grant | Permission matrix |
| Communications | Templates and delivery history | Preview in panel, review audience before sending | Full template editor |
| Data and audit | Filtered event history | Event details in panel, export filtered results directly | Compare revisions |
| Integrations | Connection status | Guide setup, confirm disconnect with consequences | Provider redirect and callback |
| Administration | Workspace directory | Inspect allocation in panel, review change impact | Cross-workspace grants |
| Account | Personal preferences | Toggle reversible preferences, guide MFA enrollment | Reauthentication |
| Access | Standalone sign-in | Reveal help inline, guide recovery | Reset and verification links |
| Invitations | Standalone recipient link | Guide identity check and acceptance | Expired or mismatched identity recovery |
| Portal and forms | Customer task or booking | Guide intake, review submission | Independent secure entry |

## Shared contract and acceptance

- Reuse components across modules. Inspect existing consumers first. Give shared behavior one owner and compose typed inputs, slots and callbacks for variable fields, permissions, steps, busy states and actions. Keep business rules, authorization and writes in the domain. Avoid route switches inside generic controls. Verify different consumers and failure states before rollout.
- Use Dialog for placement and modal keyboard handling. Use ReviewDetails for variable summaries and ReviewActions for confirm or edit controls. Keep token-bound submissions in ReviewApplyShell. Pass localized verbs from the caller and invalidate outdated review data on edits.

- Keep one active overlay. Use the existing Dialog with surface="panel" for a blocking task panel. A panel describes placement. Only modal surfaces make the background inert, contain focus and restore focus on close. Never trap focus in a nonmodal inspector. Name the surface and provide an explicit accessible exit.
- On small screens, expand the working panel to viewport width and height. Keep the action reachable with the keyboard open. Provide keyboard and touch alternatives to hover, dragging and gestures. Check 360 px, desktop and 200% zoom.
- Retain origin, filters, selection, page, scroll and focus on return. Keep old links usable on refresh and direct entry, with a named fallback if origin is absent. Close and discard are distinct from cancelling a business record. Guard unsaved changes on every exit path.
- Keep permissions and validation authoritative on the server. Preserve history, evidence, precision and advanced actions. Distinguish loading, empty, partial, forbidden, conflict and failure. Retain valid inputs and check uncertain writes before retrying. Never infer zero from unavailable data.
- Before choosing or changing a surface, inventory its outcomes and roles. For each changed workflow record entry, surface choice, alternative, completion, return, highest-risk failure and observed evidence. Test real outcomes and denial paths. Mark missing evidence pending. This table sets defaults, not implementation status.
- On a narrow screen, expand a group and immediately select a destination with one tap. Repeat with long translations. Tab to the final action, dismiss the surface and verify focus returns. Complete a populated journey and check the resulting balance or record and the return filters.

## Decide before building

1. **Frame:** identify user, goal, entry point, context, constraints, success,
   and what happens next. List affected roles, states, and related journeys.
2. **Inspect:** trace existing navigation, components, data, and user paths.
   Existing code is a candidate, not proof of a good pattern. Identify where it
   helps or obstructs the task.
3. **Choose:** for consequential choices, compare at least two viable options
   against the criteria below. Consult the sources when the pattern is missing,
   questionable, unfamiliar, or complex. Record the chosen option, trade-off,
   and evidence in the change plan or PR. Routine controls need no comparison.
4. **Specify:** write observable acceptance criteria for each affected journey,
   including relevant failure and recovery paths. Resolve consequential product
   questions with the product owner rather than inventing policy.
5. **Verify:** follow [browser UX review](review.md). Test assumptions with
   representative users where feasible; AI judgment is not user research.

## Criteria

| Area | Decide and check |
|---|---|
| Journey and navigation | Can users find the task, identify their location, return safely, and reach the next step? Choose navigation around users' tasks, not database structure. |
| Information and hierarchy | What must be visible to decide or act? Group related information, distinguish similar records, and put the primary task before secondary details. |
| Component and interaction | Does the control match the action and amount of content? A link navigates; a button performs an action. Consider direct editing, a separate page, or a dialog by context and interruption cost. |
| Disclosure and density | Is hidden content optional at this point? Keep essential status and actions visible. Avoid forcing users to open multiple sections to compare or complete a sequential task. |
| Forms and recovery | Are inputs clearly labeled, optionality and constraints clear, and values preserved on rejection? Explain errors near fields, offer a summary where appropriate, and provide cancel or recovery. |
| Feedback and state | Can users tell what is saved, pending, failed, or unavailable, and what to do next? Cover applicable empty, loading, success, error, permission, and long-content states. |
| Content and trust | Use familiar terms, specific action labels, and concise explanations. Make consequential actions, privacy implications, and irreversible outcomes clear before action. |
| Accessibility and context | Can people complete the same task with keyboard, assistive technology, zoom, touch, and narrow screens? Preserve focus, meaningful order, and accessible names. |
| Performance and scale | Can people find and act on work with realistic amounts of data? Check long text, repeated records, delay feedback, and list navigation without claiming unmeasured performance. |
| Visual coherence | Use typography, spacing, color, and grouping to make relationships visible. Reuse design tokens and components when suitable; improve a weak pattern rather than copying it blindly. |

## Action roles

Use existing daisyUI buttons and shared components. Prefer one `btn-primary`
action per section; use `btn-outline` for secondary actions and bounded
navigation. Use `btn-error` for destructive actions and retain confirmations.
Navigation remains an anchor, actions remain buttons, and current-page markers
remain intact. Apply boundaries to sidebar, breadcrumb, and inline navigation;
inline links must remain readable and wrap naturally. Supported component demos
may continue showing their documented variants.

## Pattern trade-offs

- **Page, inline edit, or dialog:** use a page when a task needs space, context,
  or a durable URL; inline edit for a small local change; a dialog for a bounded
  interruption. Do not hide a complex workflow in a dialog merely to avoid a
  page. Preserve context and focus on exit.
- **List and detail:** a list helps find and compare records; a detail view
  supplies context and actions for one record. Show distinguishing information
  in the list and provide a direct route to the selected record.
- **Tabs:** consider for clearly labeled related sections when the first is most
  useful and users do not need all sections at once. Avoid for sequential forms
  or content users need to read together. Check keyboard and fallback behavior.
- **Accordion or disclosure:** consider when people need only some related
  sections and evidence supports hiding them. Keep information everyone needs
  visible; test a clearly structured page without disclosure first.
- **Navigation:** use persistent service navigation when users repeatedly move
  between multiple tasks; a linear journey may need a simpler forward and back
  path. Preserve a clear current location.

## Review perspectives

Review the decision from three perspectives: (1) the user's task and journey,
(2) interaction and visual hierarchy, and (3) accessibility and implementation
constraints. Authorized independent reviewers can each own one perspective;
otherwise perform and record three distinct passes. Report any limitation; three
passes by one agent are not independent reviews.

## Decision sources

- [GOV.UK: navigate a service](https://design-system.service.gov.uk/patterns/navigate-a-service/)
- [GOV.UK: tabs](https://design-system.service.gov.uk/components/tabs/) and [accordions](https://design-system.service.gov.uk/components/accordion/)
- [GOV.UK: recover from validation errors](https://design-system.service.gov.uk/patterns/validation/)
- [USWDS: forms](https://designsystem.digital.gov/components/form/)
- [W3C: WCAG 2.2 quick reference](https://www.w3.org/WAI/WCAG22/quickref/)
- [Nielsen Norman Group: usability heuristics](https://www.nngroup.com/articles/ten-usability-heuristics/)

## Design for the task

Apply the [app-wide interaction rules](interaction.md) to each task,
including shared controls, administrative tools and signed-out journeys.

- Identify the user, their goal, starting point, and successful outcome. Use
  realistic content and the existing product vocabulary, not backend fields as
  the information architecture.
- Make the primary task and current context apparent. Put the information
  needed for a decision next to the action; distinguish multiple similar
  records by useful names and context.
- For transaction-heavy work, lead with a scannable list and compact filters;
  keep setup and management distinct from routine recording and review.
- Identify records by meaningful context, not opaque IDs users must copy or
  remember. Put correction actions on the relevant record, preserve financial
  history, and show only actions allowed by the user's role.
- Make each record's descriptive title the detail link; legacy records without
  titles need a localized, navigable fallback.
- Present money as human-readable exact amounts with currency and correct
  precision. Never combine different currencies into one total or use
  floating-point rounding for financial values.
- Use the workspace's enabled currency list and default for new monetary
  records. Offer a labeled, searchable selection without accepting free-form
  codes, including a labeled form path. Keep historical
  amounts and currencies visible even after a currency is disabled.
- Use predictable navigation: show where the user is, offer a clear way back,
  and keep destination labels consistent. Links navigate; buttons act.
  For detail and subpages, use the shared `molecules.BackLink` before the
  heading, preserving the originating list's filters and return context.
- Prefer recognition over memory. Show current values, status, ownership, and
  available next actions. Explain prerequisites where needed.
- Group related information; use progressive disclosure when it reduces work,
  not to hide essential status. Avoid repeating all edit forms for each list
  item. Choose the simplest familiar interaction that supports the task.
- Separate unrelated actions with visible space; adjacent controls without a
  gap should indicate an intentional group.
- On detail pages, keep current work in the main column. Use a narrower
  sidebar for context that helps the task. On narrow screens, stack the
  main content first and offer a link to the supporting section.
- Combine related events into one activity section when they tell one story
  and share access rules. Keep current actions separate. Show event type,
  actor, and time when available. Preserve corrections and older entries.
  Add filters only when volume makes the feed hard to scan.
- Build activity feeds from existing sources of truth. Authorize each event
  and scope reads to the workspace. Order and paginate the combined results
  with a stable tie-breaker. Record new events only when needed; define their
  retention, export, deletion, and sensitive-data rules.
- Default lists to active records. Offer archived records through the list's
  filters instead of separate Active and Archived buttons. Preserve other
  search, filter, and sort settings when the archive filter changes.
- For an empty list, center a descriptive, item-specific empty state with the
  permitted create action. Hide search, columns, and the duplicate toolbar
  create action. Show an archive filter only when archived records exist.
  Keep filtered-no-results states distinct from a genuinely empty list.
- In tables, make a linked value's full cell the link target. Highlight the
  cell and underline the text on hover or keyboard focus. Keep links distinct
  from buttons and do not make selection controls or row menus navigate.
  Reuse the same row-action menu across tables, including catalog. Highlight
  the entire action cell on hover or keyboard focus, and present each menu
  action as a labeled tile.
- Use shared list search, filter chips, sorting, columns, and saved views where
  supported. Keep filter state across navigation and apply it before pagination.
  Selecting a filter field opens its options without a page reload or request.
  Keep the filter menu's open state transient; a reload starts it closed.
  Show applied filters as wrapping pills: bold field and value, muted operator,
  and a borderless remove control. The pill label is not an interactive link.
  Use the shared Columns menu directly in the list toolbar. Update its
  results and preferences in place.
  During column dragging, show an opaque dragged item and an empty insertion
  gap. Keep keyboard reordering available.
  During stage dragging, highlight available groups and the current target,
  and label empty groups as drop targets. Offer a visible Move stage menu on
  touch devices, with keyboard alternatives.
  Do not add bulk selection to immutable history without a bulk action.
- Keep list tables in the shared list layout, without an extra surrounding card.
  Keep responsive row cards where the shared table uses them.
- Put list creation and its adjacent settings menu beside the page title, not
  in the search and filter toolbar. When space is insufficient, keep the
  title and menu on the first row and move creation below.
  Keep a visible gap between adjacent buttons, inputs, and cards. Use the
  same spacing conventions as other list and settings pages.
  Creation dialogs close when users click the backdrop, with a dedicated
  full-page form available as an alternative.
- Detail dialogs retain the originating list context and offer a real close
  link; enhance it with modal keyboard and backdrop behavior when available.
- On detail pages, put secondary record actions in a reusable three-dot menu
  at the top right. Use labeled tile actions and show only actions permitted
  for the current user and record. Keep destructive confirmations.
  Align the menu within the viewport on narrow screens and above nearby content.
  Keep the menu keyboard accessible.
- For short detail properties, align labels in a left column and values in a
  second column on wider screens; stack smaller labels above values on narrow
  screens. Use semantic label/value markup, wrap long values, and give longer
  notes their own full-width section. Show absent values as localized “Not set”
  in muted, readable text; keep the whole empty value area editable for writers.
  Do not distinguish empty values by color alone.
- When creation and review share the same properties, align their labels and
  values alike. Keep quiet creation controls visibly focusable.
- Creation uses one unsaved draft across field editors, searches and pages; reveal
  a closed invalid field before focusing it. Detail edits confirm one field at a time.
- Replace a value in place while editing it; never append a second input below
  the saved value. Put optional creation fields and empty optional detail fields
  in Advanced; keep saved values visible and reopen Advanced for recovery.
- On detail pages, show concise saved values with clearly labeled edit actions.
  For independently saved single values, including text, numbers, and dates,
  use an in-place editor: the value reads as text with a right-aligned pencil
  inside the full-width clickable area. Hover highlights the whole area, and
  keyboard focus remains visible. On activation replace it in the same position
  without shifting surrounding content. Focus the input; select text where
  appropriate. Show accessible check and cancel icons in a floating toolbar
  only while editing. Enter saves when not operating a picker; Escape or cancel
  restores the saved value. Clicking outside closes the editor without saving
  or discarding the typed draft, and must not steal focus. Preserve clearing,
  validation, conflict recovery and accessible form controls.
  Reuse `molecules.EntryField` for creation and persisted entry controls. Empty
  labels act as placeholders and float above populated values. Choice lists open
  in a floating panel; lists over five choices provide live search. Draft fields
  remain local to their form until its submit action.
  Use theme-muted, readable placeholders and a decorative pencil for editable
  entry controls, including text, number, date, select and textarea fields.
  Selected defaults read as values until focused, without a permanent box.
  Align placeholder and floating label text with the entered or selected value.
  Preserve control geometry, clickable labels, visible keyboard focus and native
  select arrows and form operation.
  Keep independently saved finite-choice selectors visible with the current
  value selected. When the user chooses a different value, open a confirmation
  dialog naming the field and proposed value. Confirming saves the selection;
  cancel, Escape, or clicking outside the dialog restores the previous value.
  Show errors and preserve recovery when a save fails.
  Use a dialog for related fields that must be edited together, without
  duplicating the saved summary beside the active form. Keep forms for
  creation, filters, search, and fields submitted together.
- For Markdown notes, show rendered content until the user activates editing.
  Use a shared rich-text editor that displays formatting while editing and
  preserves Markdown features it cannot edit. Keep a Markdown source editing
  mode available. Provide accessible Apply and Cancel controls.
  Enter inserts a newline; Escape or clicking outside cancels without saving.
  Preserve rejected drafts and offer conflict recovery without overwriting
  newer content. Sanitize rendered content and validate links.
  Keep the toolbar visible in Markdown source mode and offer a return to visual
  editing. Disable formatting actions in source mode. If the draft cannot be
  represented without loss, keep its source and explain why visual editing is
  unavailable.
  Enclose the formatting toolbar, editor, and Apply and Cancel controls in one
  visible editing boundary. Do not place controls over the editor border.
- Match the interaction to the data. Keep read-only history distinct from
  editable properties. Do not split an atomic update into independent
  submissions that can overwrite concurrent changes.
- Dialogs and inline editors retain drafts on errors, restore focus when closed,
  and prevent accidental loss of unsaved input. Preserve validation and
  confirmation in the form path.
- When engagement creation expires, keep the draft in the same tab for the
  signed-in actor, workspace and validated entry query. Keep nested client
  input separate from standalone client drafts. Recheck client access, open
  stages and client creation permission after login. Restore for review,
  never submit automatically, and clear on success or explicit discard.
- Use two columns when space permits. Reveal optional fields on demand, and
  reopen them when they contain a draft.
- Prevent mistakes without obstructing routine work. Explain consequential
  actions, provide cancel or recovery where appropriate, and preserve unsaved
  input on validation failure. Give specific errors near fields and a summary
  where needed; confirm success and make progress visible.
- Design empty, loading, success, error, permission, and long-content states
  when applicable. Indicate what users can do next, including when they cannot
  perform an action.
- Use existing components, tokens, and forms; keep behavior consistent
  across desktop, narrow screens, keyboard, and assistive technology. Follow
  [accessibility](accessibility.md) and [web](../contracts/web.md).

## UX sources

- [Nielsen Norman Group: 10 usability heuristics](https://www.nngroup.com/articles/ten-usability-heuristics/)
- [W3C: WCAG 2.2 quick reference](https://www.w3.org/WAI/WCAG22/quickref/)
- [W3C: form notifications](https://www.w3.org/WAI/tutorials/forms/notifications/)
- [GOV.UK: recover from validation errors](https://design-system.service.gov.uk/patterns/validation/)
- [USWDS: forms](https://designsystem.digital.gov/components/form/)

These sources inform judgment; conformance to a checklist alone does not prove
usability. Validate with representative users when possible.
