# Interaction rules for every browser journey

Apply these decisions to new and existing workflows, from public links to administration. This is a standalone template standard. It requires no installed skill. A route is an address, not a requirement for a separate screen.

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
| Navigation menu | Expand a group on a narrow screen and tap a destination once. Repeat with keyboard and Escape. | The first tap navigates. Escape closes the open group and restores focus to its trigger. |
| View switcher | Filter a list, open a peer view, interrupt loading and retry. | Retry is keyboard reachable. The requested view and supported filters survive recovery. |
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
For each affected app, [record rendered evidence](ux-review.md) separately.
Exercise the generated output when a starter consumer changes. Compare narrow
and desktop views with long labels, empty sections and populated rows. Check
column changes, comparison, exact amounts, actions and return. Mark untested
paths pending.

## Location and return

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

## Actions in compact lists

For a new list or a change to an existing list, trace one real record at
360px and desktop from discovery through completion and return.

- Put the record link and its actions beside each other. Keep checkboxes,
  menu triggers and other controls outside links. A person should be able
  to open a file, inspect versions or download it without switching layouts.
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
- Test with the response dropped after commit. Close, reopen, lose access,
  restore access and verify the actual record and every related effect once.
  State whether drafts survive route changes, reload and workspace switches.
- Change the draft owner while the editor remains mounted. Replace every
  field before the next owner can see or store it. Start with a fully
  populated draft and switch to empty, partial and unavailable storage.
  Return to the first owner and verify its original values. Test discard
  and save separately.

## Settings with multiple editors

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
| Review | Prioritized queue | Inspect evidence in panel, guide resolution | Compare conflicting documents |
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
