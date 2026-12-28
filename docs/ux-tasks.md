# Workspace UX task graph

PR #810 starts this pass at `131491f0`. Before each batch inspect current routes,
their callers and common controls. Add new findings here. Keep a task open until
its acceptance checks have evidence. Record the commit, role, locale, viewport,
observed outcome and remaining gaps. A layout sweep alone cannot close a task.

## Ready work

| ID | Outcome | Depends on | Observable acceptance |
|---|---|---|---|
| 1 | Retain Catalog drafts | None | Escape and Close protect name, duration, price and currency. Discard and successful save clear the draft. Switching workspaces never transfers values. |
| 2 | Clarify Catalog pricing | None | Show amount and currency together, explain blank pricing once, and keep duration and exact decimals accessible. |
| 3 | Recover empty Clients and Files lists | None | Clear a no-match default, reload page one unfiltered and retain explicit sort and page size. Bare entry still applies the default. |
| 4 | Start the first upload | None | Keyboard and touch open the upload controls from the empty state. Focus the input. Preserve failed-upload recovery and permission gates. |
| 5 | Remove dead and duplicate actions | None | A booking without a valid destination has plain text. A client has one obvious entry per layout. Preserve row selection, contextual commands and return state. |
| 6 | Prevent silent amount changes | None | Switching minor and decimal units preserves exact value or requires explicit re-entry. Exercise zero, two and unknown precision and correction drafts. |
| 7 | Verify uncertain writes | None | A lost response offers a safe verification path. Keep the draft and prevent duplicate submission until the outcome is authoritative. |
| 8 | Recheck shared navigation | None | Exercise Settings, Account, Money, Engagements, case recovery and Search on touch and keyboard. Verify long labels, denial, no matches, retry and filtered return. |
| 9 | Audit remaining routes by outcome | None | Reconcile the [route inventory](design-map.es.md) with live routes. Cover home, notifications, conversations, workspace settings, team, communications, data, integrations, admin, access, invitations, portal and forms. Include direct links and object details. Add one task per finding with reproduction and acceptance. |
| 10 | Establish transaction outcome evidence | None | Trace the write contract through the server and storage. A timeout after commit must never create a duplicate. A different user or workspace cannot inspect another operation. Test a lost response, replay, denial, and a conflicting payload. |
| 11 | Preserve edit and void attempts | None | Prevent pending dismissal or preserve the attempted values, reason and original revision across closing or remounting the detail. Recheck on a revision change. |
| 12 | Resolve interrupted submissions | 10, 11 | Bind the pending operation to actor and workspace before submitting. Verify it after reload or in a second tab. Separate a committed write with a failed refresh from an unconfirmed write. Never retry with a new identifier. |
| 13 | Qualify the release | 1–12 and resulting fixes | Independent reviewers reproduce each changed journey on the final tree. Run focused regressions and the fast gate. Publish evidence and correct the PR record only after all applicable states pass. |

## Findings from the home and access audit

Each item below blocks release qualification (13). All six can start independently.

| ID | Outcome | Depends on | Observable acceptance |
|---|---|---|---|
| 14 | Follow the next booking from Home | None | Pick a booking outside today's range. Show its date and resource and identify it on the schedule. Keep the generic calendar link. Return to Home. Recover safely if access or availability changes. |
| 15 | Read one continuous notification list | None | After loading a second page, name the visible range and provide one continuation. Preserve filter, direct page URLs, previous navigation and retry. Never duplicate rows. |
| 16 | Start a first conversation in place | None | Show an authorized composer action on an empty list. Dismiss back to the trigger. Keep missing search results separate and retain filtered return links. |
| 17 | Resume the original task after MFA expiry | None | Exercise expiry on entry and verification. Preserve safe invitation review paths through login. Reject unsafe destinations and loops. Cancellation stays distinct. |
| 18 | Resume invitation review after verification | None | In the original browser resume the offer. On a new device explain how to reopen it. Never place tokens in a return URL or accept on login. |
| 19 | Separate setup from declining an invitation | None | Keep grants visible. Show only usable setup controls. Confirm decline by workspace name and allow cancellation without losing input. Announce pending actions, prevent conflicts and focus failures in both locales. |

## Team and administration audit

These checks are part of release qualification (13). Start from an authorized
workspace, repeat with limited access and verify that the server still enforces
the permissions independently of the controls.

| ID | Outcome | Depends on | Observable acceptance |
|---|---|---|---|
| 20 | Edit the actual notification preference | None | Start with delivery disabled. Switching types shows each saved setting. A failed save retains the attempted choice without changing the saved summary. |
| 21 | Review the specific role change | None | Identify member, workspace, existing and proposed roles before consent. Block unchanged submissions. Reverting, changing the role again or saving clears consent. |
| 22 | Explain invitation expiry | None | Offer seven days as 10080 minutes. Restore custom values including 1 and 43200. Reject invalid input and omit an intentionally empty lifetime. |
| 23 | Distinguish viewing from managing | None | Identify read-only descendants. Keep them available for inspection and absent from preset application. Check restricted direct entry and a change of access. |
| 24 | Choose a managed target deliberately | None | No Back link to the current overview. Preset application names a valid destination or offers a meaningful target choice with zero, one and several eligible workspaces. |
| 25 | Confirm the person losing access | None | Distinguish two similar names. Name the workspace and effect for removal. In ID-only mode never disclose membership. Editing the ID invalidates prior confirmation. |
| 26 | Find the account before changing allowance | None | Locate a specific visible account among many by name or identifier. Preserve draft limits through filtering, clear no-match results and keep the reviewed account visible. |

## Follow-up from rendered review

27. Explain unavailable invitations. Depends on none. A restricted member
   following a direct link should understand which task is unavailable and
   how to return to a permitted destination. Preserve the generic response
   for invalid or inaccessible workspaces. Verify both languages and widths.
   Include this check in task 13.

## Interrupted transactions

These cases refine tasks 7 and 10–12. Include them in release qualification.

| ID | Outcome | Depends on | Observable acceptance |
|---|---|---|---|
| 28 | Recognize an already committed create | None | Commit an operation receipt with the entry. Retrying an identical request produces one entry and one audit event. Reject different data under the same ID. Require current permissions. Unrelated callers cannot inspect the outcome. |
| 29 | Check a create after interruption | 28 | Store only the scoped pending identifier across tabs. Verify after a lost response, reload and second-tab entry. Keep financial draft data private to the originating tab. Never treat a missing receipt as proof of failure. |
| 30 | Separate confirmation from refresh | None | Failed list refresh after confirmed success offers reload without repeating the mutation. Retain edit and void attempts through pending dismissal. Detect a changed revision before permitting another change. |
| 31 | Prove interrupted write behavior | 28, 29, 30 | Simulate response loss after commit, unavailable network, explicit replay, restricted access and actor or workspace changes. Check the database for duplicate effects. Exercise a correction and a normal entry. |

32. Resolve a request whose originating tab has closed. Depends on 28.
    Absence of a receipt can mean a request is still in flight. An explicit
    decision must atomically prevent a delayed create or report the entry
    already recorded. Never reverse a recorded transaction. Verify both
    arrival orders and an interrupted response to that decision.
33. Offer that decision from recovery. Depends on 29 and 32. Explain that
    a recorded entry stays recorded. Restore normal creation only on a
    definitive response. Verify from another tab without revealing the draft.
    Include both cases in release qualification.

## Qualification

Use the [interaction contract](interaction-design.md) for each journey. Record
discovery, orientation, scope, completion and return separately. Check clarity,
visual hierarchy, grouping, unnecessary steps and form recovery with both locales,
authorized and restricted roles, desktop and narrow touch layouts. Include zoom,
keyboard, invalid inputs, empty data and interruptions. A missing case is pending.
Target at least 9.5/10 on every journey. The integer rubric requires all five
dimensions to pass. Never average away a failure.

## Evidence log

- Initial inspection at `131491f0` identified tasks 1–7 in Catalog, Transactions,
  Clients, Files and Scheduling. These are source findings awaiting qualification.
- Tasks 1–2, `06ae8f7b`. The Catalog browser smoke passed for an English owner
  at 360 and 1280 px. Escape and Close retained the decimal draft. Discard and
  save cleared it. Focus returned. The fixture supplied only USD. Currency
  changes, workspace isolation, restricted access, Spanish and zoom remain open.
- Tasks 3–5, `0a31ac9a`. Nine focused tests passed and TypeScript checked.
  Rendered verification remains open. The client menu stays when AI adds a
  command. Scheduling renders plain text for a missing destination.
- Task 7. A manual ledger check cannot establish whether a specific request
  committed. Keep uncertain writes locked. Task 10 covers authoritative recovery.
- Tasks 3–5, `f09c0880`. Owner browser checks passed at 360 and 1280 px in
  English for explicit searches, clearing, reload, sort, page size and browser
  Back. Review found the separate in-app return link lost the explicit clear.
  No empty file store or existing booking was available in the fixture.
- Task 3 follow-up, `0b119247`. The visible Back link lost `all=1` before
  the fix. The revised browser smoke passed at both widths after sharing
  the destination across all four client entry points.
- Tasks 6–7, `9204c26f`. Chromium at 360 × 800, English owner. Switching
  either way required a new amount. Aborting the response after one POST
  retained the locked create draft and offered a separate ledger tab. The lock
  lasts for the mounted page only. Precision variants and corrections need proof.
  The combined fast check passed on this clean revision.
- Task 10 research. The shared use-case cache saves after the handler returns.
  It cannot establish the outcome if the process stops after commit. Evaluate
  storing a scoped operation receipt atomically with the entry and audit event.
  Require current authorization on lookup. Prove rollback, concurrency, changed
  payload rejection, write-only access and isolation on SQLite and PostgreSQL.
- Task 14, `5df81807`. English owner in Chromium at 390 × 844 opened the
  next appointment by keyboard with two bookings 48 and 50 hours ahead.
  The selected ID, UTC time, room, Back and unavailable selection passed.
  Verify desktop, touch, a different time zone and a restricted user.
- Tasks 15–16, `4105aaa2`. Two rendered component tests passed with 11
  assertions. Browser pagination retry, focus after dismissing the composer,
  sending the first message and Spanish labels remain open.
- Tasks 17–19, `460885c7`. Five focused tests passed. The verification page
  cannot prove that the active browser handoff belongs to the email link.
  Direct existing users to the original invitation instead of offering a
  potentially unrelated workspace. Check multiple offers in one browser,
  MFA expiry during sign-in, Cancel focus, Escape, retained setup values,
  delayed submission and localized error recovery in a rendered session.
- Tasks 20 and 22, `22823a60`. The combined browser regression passed for
  disabled Security, switching delivery type, failed save recovery, invitation
  expiry and custom draft restoration. Separate POST checks confirmed the
  seven-day default and omission when cleared.
- Tasks 21, 22 and 25, `22823a60`. Spanish Chromium at 360 × 800 and
  1280 × 800 showed the named role transition, removal warning and custom
  minutes. A simulated long role label stayed within the viewport. Restricted
  users saw denial on Members, Roles and Invitations. No destructive action
  was submitted. Keyboard role revert and repeat change passed separately on
  the implementation branch. Verify ID-only removal and native WebMCP.
- Tasks 23 and 24, `c147f919`. Direct target selection passed unit cases for
  zero, one and several workspaces. The denied-target Go test passed. Presets
  now names direct targets and explains an empty target list. Check live
  permission changes and touch navigation in a managed hierarchy.
- Task 26, `22823a60`. The browser regression confirmed account filtering by
  ID and email, no matches, clearing, retained drafts and an identified review.
  Spanish and narrow administrator layouts remain open. The combined
  `make fast-check` passed at clean revision `c147f919`.
- Task 24, `74ad4585`. Target state tests distinguish loading, failure,
  permission denial and sign-out. Failed requests now have a retry action.
  Exercise this against an interrupted managed workspace request in the browser.
- Task 27, `77561569`. The Spanish restricted-member browser regression
  failed before the change and passed at 375 × 812 afterward. The user
  returned to the workspace from the invitation-specific denial. An unknown
  workspace showed no return link. Check the English desktop flow next.
- Task 30, `6f2d8bd6`. The mobile detail test reproduced lost input. Escape,
  reopening, response loss and an external revision change passed after the
  fix. This protects detail remounts inside the same list. Reload, void and
  restricted access need separate checks.
- Task 28, `ea9f767b`. SQLite checks covered replay, conflicting payloads,
  refunds, scope and rollback. PostgreSQL 16 caught a write lock during a
  read-only lookup. After the fix, three runs of the receipt tests and the
  transaction package passed with an isolated PostgreSQL cluster.
- Task 21, `429ae309`. The generated starter previously asked for consent
  before a role change. Minimal and full starter WebMCP smoke passed after
  aligning confirmation behavior. A separate minimal starter typecheck
  reported 15 errors including unrelated navigation and assistant code.
- Task 29, `3bae2f03`. The browser test caught a reset of the amount after
  reload. With the fix, the original tab restored the exact amount, a second
  tab checked status, and an explicit retry reused the original request.
  Database counts verified a single entry. This test covers ordinary creates.
  Correction and permission changes still need evidence.
- Tasks 32 and 33, `cf0a2d6d` and `349f95d6`. Eight focused checks passed
  across SQLite and PostgreSQL 16. In English Chromium at 360 × 800, a second
  tab recovered after the original closed and the cancellation response was
  lost. The server rejected the delayed replay and the database held zero
  entries for that request. Desktop and Spanish still need qualification.

## Reading Money on narrow screens

34. Audit Obligations at 360px and desktop in English and Spanish. Independent
    of transaction recovery. Check totals, supplier bills, cards, loans and
    upcoming amounts with long names and multiple currencies. Record which
    amounts, dates and payment links require sideways scrolling.
35. After 34, use a shared responsive treatment where the audit shows lost
    context. Keep the source, due date, amount and currency together. Preserve
    column choices, totals, keyboard access and direct payment links. Compare
    before and after at both widths. Verify empty and restricted views.
36. After 35, qualify Closing, Comparison, Reports, Payables and account
    detail against the same checks. Keep cross-column comparisons aligned.

## Cross-tab review

37. After 33, resolve the 7/10 review findings. Reload the originating tab
    after another tab verifies or stops its request. Keep the original outcome
    available even if a newer request exists. Never allow an unlocked fallback
    to send two creates. Distinguish unavailable storage from a rejected save.
    After success, offer a way to retry just the list refresh.
38. After 37, repeat the review and check actor changes, workspace switches,
    locked storage and a failed refresh. Verify database counts after retries.
    Require exact request field names. Three mixed-case regressions failed
    before `62064309` and passed afterward.

Independent review of recovery progressed from 7/10 to 8/10 at `5232a1c5`
and 9/10 at `d1aa644b`. The isolated English mobile browser test reproduced
the quota failure before the fix and verified zero writes and a usable form
after reload. Stopping an older request preserved the newer shared ID.
Browsers without Web Locks cannot submit new entries. Actor and workspace
switches and a failed list refresh still need browser evidence for task 38.

## Financial Position

39. Preserve the report date when opening a card from interest and fees.
    Independent of 35. The balance link already forwards `positionAsOf`.
    Open a fee from a historical date and return from the card to that date.
    Check that this path never suggests a payment was allocated to a fee.
40. Reuse the responsive treatment from 35 on Position after 39. Check the
    category sources, recognized expenses and card charges. Keep currency
    unambiguous when optional columns are hidden. Preserve comparisons,
    long names, accessible table names and server column preferences.
41. Audit other report links back to source records, including catalog costs
    in recognized expenses. Verify a return to the same workspace and date
    from direct links. Keep only validated context. Independent of 40.

## Payment queues and verification

42. Carry the live Obligations queue through bill, card and loan details and
    save actions. Depends on 35. Preserve All or the selected kind. Distinguish
    live from historical dates. Use a validated local destination. Verify the
    filtered return even when the paid record disappears. Retain standalone
    detail navigation. Verify sign-in restores the selected queue.
43. Fix the receipt fixture flagged by the secret scan without weakening the
    scanner. Independent. Run the receipt checks and `make secret-check`.

## Template parity

44. After 35 and 40, apply the same table behavior in the generated finance
    starter. Its report routes have separate implementations. Retain the
    starter's feature set, locale, links, totals and permission checks.
    Run the generated-finance journeys at both widths. Verify minimal builds
    do not gain a dependency on the finance module.
45. After 44, check component parity when shared table logic changes.
    Document how to choose between row details and a comparison matrix.
    Include a reproducible narrow-screen fixture and criteria for amount,
    currency, date, source, sorting, hidden columns and return destination.
46. After 35 and 40, hide column controls where there is no table to change.
    Confirm that populated sections still expose saved column preferences.

## Money evidence

- Tasks 34 and 35, `d403ff5d` and `55a564b6`. The synthetic report user at
  360px had 336px for results. In English and Spanish the six tables needed
  353–774px before the change. All fit 336px afterward. At 1440px they
  retained a 1024px comparison layout. The root browser journey covered
  keyboard comparison, selected columns, reordered totals, payment, empty
  and restricted states. The generated journey passed on its older layout.
- Tasks 39 and 40, `55111a9f` and `4854fbcf`. The card statement browser
  journey reproduced a lost report date before the fix and returned to the
  original date afterward. At 375px the fees table needed 548px in English
  and 576px in Spanish. Both fit 351px after the change. The 1366px layout
  retained the wide table. Hiding the currency column preserved USD in the
  amount after reload. Check assistive technology and high zoom separately.
- Task 43, `419f4728`. The synthetic request ID triggered a generic API key
  finding. Naming it for its actual purpose cleared the scan. Three receipt
  tests passed. Two PostgreSQL cases skipped in this run.
- Task 46, `0ee646a6`. In the English 375px owner fixture, Financial
  Position showed seven column selectors for three tables. The revised
  view shows three. Both scoped root browser journeys passed.

## Activity controls

47. The 375px Position capture puts Record alone on a second sticky row
    while the first row contains four destinations. Keep the three frequent
    links together and pair the directory with Record when they cannot all fit.
    Verify long active labels, open menus, focus, Escape and touch at 320,
    375 and desktop widths in English and Spanish. Preserve role filtering
    and the exact current destination. Independent of report data.
48. After 47, check navigation at 200% zoom and in landscape. Opening a
    source anchor must keep its heading below the sticky controls. Compare
    the available content height with menus open and closed. Verify keyboard
    users can leave the menu and reach the first record.

## Payment and navigation evidence

- Task 42, `76e11ccd`. At 320px the English owner could return from a bill
  to the filtered Pending queue after signing in and after paying. The paid
  bill disappeared. Direct and malformed origins retained the standalone
  destination. Card and loan links returned to All and filtered views.
- Task 44, `2f9123e0`. Four generated finance journeys passed in isolation.
  The minimal Core and Identity build had no table dependency. Integration
  exposed a root-only live queue test running against a historical-only
  starter. Verify both targets together after correcting fixture scope.
- Tasks 47 and 48, `8b4ac896`. The 375px owner view paired Record with the
  directory without increasing the 105px bar. English and Spanish headings
  cleared the sticky bar by 8px at 320, 375, 640 and 667px. Escape restored
  focus and Tab reached the first record. At 667 × 320 the Spanish view left
  170px below the closed bar and 8px below the open, scrollable menu.
  The 640 × 400 DPR 2 check does not establish native 200% zoom behavior.
  Keep native zoom and physical touch verification open.
- At `49ece94c`, all eight Chromium report journeys passed together across
  the main and generated finance apps. Root-only live queue tests now exercise
  the intermediate principal movement and card payment. Shared historical
  checks still run on both apps. Task 45 has a scaffold parity test in
  `775fb877` and a fixture command in the interaction guide.

## Follow-up from payment review

49. After 42, carry the originating date through the loan principal movement
    form. Exercise cancel and save from a historical report and check date,
    workspace and destination. Retain the live queue path.
50. After 42, restore keyboard focus to the originating queue row. If a
    payment removes it, focus a visible heading in the filtered queue.
    Check the actual focus target and its position below the sticky bar.
51. After 47, retain a regression for following a source anchor and tabbing
    to its first record in both languages. Computed padding alone does not
    prove that a user can see the focused record.

## Report discovery

52. After 36, align source discovery in Reports. Spanish identifier cells
    show a named action and disclose the identifier. English links use the
    identifier itself. Let readers in both locales identify the destination
    and copy the exact identifier. Keep the CSV unchanged, preserve report
    scope, pagination and source permissions, and hide Columns on no matches.
53. After 50, distinguish two installments of the same loan. Use the exact
    installment for focus. If it disappears, restore the heading rather than
    selecting a different payment for that loan.

- Task 49, `23dfd4fb`. The main app lost the historical cutoff on the way
  to the movement form. Cancel and save now passed the dated browser check.
  Position, pagination and expired sessions still need separate checks.
- Task 50, `c8304358`. Keyboard return restored the original bill or the
  Pending heading after payment. This requires hydration and session storage.
- Task 51, `b722cf00`. The Spanish Closing heading was obscured with the
  previous navigation. English and Spanish anchor and Tab checks passed
  with the revised bar in the main app.
- Task 53, `e229a2c1`. The focused installment regression failed before
  the fix and passed afterward. Verify a second installment in a browser.

## Remaining report and ledger surfaces

54. Account list and movements. After 35, keep the movement concept, value
    and actions on screen at narrow widths. Preserve movement anchors, links
    to transfers and originals, correction gates and account filter/page on
    return. Verify root and generated finance. Hide columns when no rows.
55. Bills, receivables and expected expenses. After 35, show counterparty,
    due date, currency and balance together. Preserve reminders, receipts,
    supplier access and creation paths. Compare empty, populated and denied
    states in both locales. Check filtered return after creating a record.
56. Closing and Comparison. After 35, keep amounts aligned for comparison.
    Verify source anchors, report date and account on return. Exercise
    long translated labels, large values and keyboard focus. Preserve totals
    and column preferences when switching between narrow and wide screens.
57. Reports. After 35, exercise the Reports slice of 36 and task 52 together.
    Verify empty filters, authorized source links, original CSV values,
    download scope and page two after a round trip. A separate comparison
    matrix or account change does not block this slice.

## Cross-module audit

58. Mobile workspace menu. Independent. At 360px open the sidebar by
    keyboard and cycle Tab and Shift+Tab. Keep focus out of the obscured
    page. Escape and backdrop dismissal return to the trigger. Selecting
    a link closes the menu. Desktop navigation stays available on resize.
    Check the main shell and generated starter with a restricted member.
59. Scheduling draft. Independent. Fill service, date and related record.
    Escape, click outside or cancel. Resume without losing fields or
    explicitly discard. Start a different resource without leaking values.
    Preserve validation and clear saved drafts after success.
60. Group session from a client. Independent. From past bookings on page
    two open a group session, reload and return to the same client, filters
    and page. Direct entry returns to Scheduling. Validate workspace and
    role, and test the generated template.
61. Catalog stock drafts. Independent. A second click on Purchase currently
    mounts a new flow. Preserve edits through repeat activation, switching,
    review and dismissal. Provide an explicit discard action. Keep drafts
    scoped to the item and workspace. Verify sale, purchase and consumption.
62. Inventory confirmation. After 61, lose a response after submission.
    Keep the pending operation identifiable across dismissal. Verify server
    outcome before authorizing another write. Prove the stock quantity and
    financial effect changed only once. Include permission loss and retry.

## Generated app quality

63. Independent. Reproduce the generated finance typecheck with a standalone
    install and generated routes. Separate duplicate dependency errors from
    broken navigation. Fix the root and client destination search contracts
    and unavailable assistant settings targets. Smoke-test actual links in
    minimal and full builds. Never suppress router checks.
64. After 63, qualify generated reminder forms, client actions, Scheduling
    and receipt fields. Check typed values and actual validation failures
    against authorized and denied fixtures. Compare the generated route
    and component contracts with their source templates.

65. After 57, replace raw sort keys in the applied report summary with the
    localized option name. Show the selected account name, authorized scope,
    date boundaries and active order, including after a page change. Retain
    server values and CSV output. Check English and Spanish in each profile.
66. After 57, verify focus on return from a named source action on page two.
    Match the exact source and its occurrence in the report. If the row is
    no longer visible, restore focus to the report summary. Do not apply
    another workspace's saved position.

## Evidence for Reports, workspace navigation and Scheduling

- Tasks 52 and 57, `e72e28bb`, `5b630fd2` and `ca0f0462`. The English
  360px supplier report previously showed dates and supplier while the
  source link sat outside the viewport. The labelled row now shows all
  selected fields. Full comparison remains horizontally scrollable.
  The main, generated Finance and generated Inventory CSV journeys passed.
  The generated finance typecheck reported 21 errors outside Reports.
  Tasks 63 and 64 remain open.
- Task 58, `a8725c78` and `5b630fd2`. Owner and restricted member reached
  every mobile menu link and Close with Tab and Shift+Tab, then returned
  to the trigger on Escape or backdrop click. The generated starter
  member passed a menu subset. Checked 360, 1024 and 1280px.
- Task 59, `b8891ccb`. At 375px the main fixture reproduced a lost time
  after Escape. The owner could resume Room A after saving Room B. Invalid
  submission retained the draft. Discard cleared it. Drafts are page-local.
- Task 60, `bf57ccd7`. A 390px owner opened a group session on page two
  of past client bookings. Reload and roster search retained the client
  list query and booking page. Direct entry still returned to Scheduling.
- Tasks 65 and 66, `2e3bb52f`. The keyboard test reproduced missing focus
  after returning from a bill. All three report profiles passed after the
  fix. A moved or missing source falls back to the heading. Full Spanish
  summary and account coverage still need verification across profiles.
- Tasks 59 and 60, `cf96f5eb`. The main booking journey retained a
  nondefault service, linked engagement and time through Escape and a
  desktop backdrop click. A denied reader and a missing client had no
  client return action. The link check adds one request for client context.
  Test a scoped reader, a foreign workspace ID and generated booking
  dismissal separately.

## Inventory follow-through

67. After 61, separate confirmed stock changes from refresh errors. A
    failed read after enabling or adjusting stock must leave success visible,
    explain that the displayed count may be stale and offer a read-only
    refresh. Verify a failed then successful refresh sends only one write.
68. After 61, check in-flight edits across enable, adjustment, sale,
    consumption, purchase and cost entry. While reviewing or saving, prevent
    a changed field from diverging from the submitted values. Verify rejection
    restores editing without erasing the original item, date or quantity.
69. After 62, exercise permission loss between response loss and verification.
    Keep an unverified change distinct from a rejected change. Recheck the
    same request after restoring access. Inspect stock and related financial
    records for duplicate effects. Cover both main and generated Inventory.

## Form clarity

70. Independent. The 390px Inventory capture shows unbounded text inputs.
    Inventory, report filters and settings use the shared sizing class on
    native controls. Inventory those consumers. Apply the shared control,
    focus and disabled styles to native fields in both apps. Avoid a second
    border around composite controls. Verify empty, filled, invalid, disabled,
    keyboard focus and dark mode in mobile and desktop views.
71. After 61 and 70, group purchase inputs around item, quantity and cost,
    then payment. Offer explicit Pay later or Pay now choices. Keep irrelevant
    fields out of the submitted draft. Preserve values across mode changes,
    show required details, and verify the bill or movement matches the review.
    Keep supplier and category setup reachable from the form.
72. After 71, apply the same clarity checks to sale, correction, cost and
    consumption forms. Preserve optional receipt and evidence fields. Test
    changing payment choice after review, long names and decimal precision.

## Inventory and generated app evidence

- Task 61, `50b1d46e`. Purchase, consumption, correction and sale browser
  checks passed in the main app and generated Inventory. Closing a panel
  keeps the draft while its item remains mounted. Reload recovery is open.
- Tasks 63 and 64, `4d3f561c`, `dc43fdfe` and `6d9725b3`. Standalone
  builds and typechecks passed for Minimal, Full and Finance. Finance had
  21 errors before these fixes. Browser checks covered reminder validation,
  client attestation retry and denial, booking follow-ups and receipts.
  Sending a verification code remains untested.
- Task 70, `b333a0a8`. Chromium showed visible empty and filled fields
  in Inventory at 390px and 1366px in light and dark themes. Verified
  focus and invalid states. Disabled styling was simulated. Report filters
  and generated app visuals still need independent checks. Settings uses
  composed controls. Group sessions use a separate bordered field style.
- Tasks 67 and 68, `16a7e83e`. Main Inventory browser journey reproduced
  missing stale data feedback. After the fix, enabling and adjusting sent
  two writes total despite failed reads and retries. Pending fields stayed
  locked and rejection restored the draft. Denied reads need separate checks.

## Permission changes while Inventory is open

73. After 62 and 67, refresh while a confirmed operation awaits a read
    or another panel has an unresolved write. A denied or missing stock
    response must hide restricted information and actions. Keep a neutral
    result and a safe read retry. Restore only the same actor's unresolved
    operation when access returns. Test permission flags changing without
    the entire view disappearing as well as a null stock view.
74. After 68, drop enable and adjustment responses after commit. Keep
    values and expected revision bound to the original key until verified.
    Distinguish a definitive rejection from a denied verification attempt.
    Verify one stock effect after repeated retries and after dismissal.
75. After 61, dismiss the panel before confirmation arrives. Reopen the
    result from the item and follow its financial links. Starting a fresh
    operation must require acknowledging that result first. Verify a second
    panel cannot clear the first panel's result.

## Review of Inventory and Accounts

- Task 54, `25af7de5` and `78127658`. At 360px the initial responsive
  version exposed internal source codes, repeated the support reference
  and labelled empty actions. The second pass moved balance below the
  title, reused Comparison labels and removed empty mobile labels. Main and
  generated Finance passed account smoke checks at 360px and 1280px with
  the main Go fixture. Check Spanish, denied actions and correction writes
  separately. Movement identifiers still need clearer descriptions.
- Tasks 62 and 69, `50233bf0`. Both apps reproduced a committed purchase
  with a lost response. Reopening and retrying after denial reused the same
  request. Stock, payable and expense changed once. All five Inventory
  browser journeys passed, along with TypeScript, secret and fast checks.
- Independent review of changes through `78127658` and the mobile Accounts
  capture rated usability 8/10, clarity 8/10 and recovery 6/10. Task 75
  covers the highest-risk finding. These are provisional reviewer judgments.
- Task 71, `57898a33`. The main and generated purchase journeys switched
  payment modes after review and verified a $15 bill and a $3.69 debit.
  The mobile capture showed the item, unit cost precision and only the
  applicable payment inputs. Restricted setup links and Spanish remain open.
- Task 75, `bcb3f871`. Delaying a sale response until after Close reproduced
  the missing receipt. Both sale journeys now reopen it via View result.
  Independent review of the patches, captures and test results rated the
  purchase and result changes 8/10 usability, 9/10 clarity and 8/10 recovery.
  The rating applies only while mounted. Check a delayed purchase separately.

## Settings list audit

76. After 35, test Members at 360px with a long email and multiple roles.
    Its actions sit beyond the identity columns and its headers contain sort
    links. Keep the member, access level and permitted actions together.
    Make sorting visible in narrow mode without leaving clipped header links
    in the tab order. Preserve server sorting, paging and column preferences.
    When no members match, hide Columns and give one clear path back.
    Test self, owner, restricted and removable members in both apps.
77. After 76, apply the same pattern to Invitations and Managed workspaces.
    Distinguish pending, expired and revoked invitations without relying on
    color. Preserve copy, resend and revoke gates and keep the exact person
    and workspace visible at confirmation. Test long emails and no rows.
78. After 76, test Audit and Webhook deliveries. Show event, outcome and
    time together. Keep technical identifiers selectable and details reachable
    without panning. Preserve filters, pagination, replay authorization and
    return focus. Exercise denied details and a changed delivery status.
79. After 55 and 56, check narrow tables with long localized numeric values,
    empty cells, zoom and keyboard comparison mode. Verify that moving from
    narrow comparison to desktop does not leave a redundant tab stop. Inspect
    generated capability boundaries before using the table outside Finance.
    Avoid route-specific selectors in shared styles.

## Financial forms and queue evidence

80. After 55, delay a receivable creation response. While saving, try
    editing amount, client and engagement. The key and submitted draft
    must stay together. Lose the response after commit, deny a retry, then
    restore access and verify the same record once. Keep the attempted
    client and amount readable. A denied retry must not unlock editing.
    Localize denied entry and check the return to a filtered list.
81. After 55, test partial receipts and reconciliation failures. Show the
    original amount separately from outstanding. Confirm both currencies,
    exact decimals and the zero balance on a paid record. Never substitute
    the original amount or zero for an unknown remaining balance.
82. After 55, interrupt a supplier bill and a planned expense creation.
    Show identifying details even when the network returns no response.
    Distinguish checking an uncertain result from returning to the original
    filter. Test duplicate warnings and role changes without resubmitting.
83. After 55, replace the generated Receivables client and engagement ID
    inputs with the same name-based picker as the main app in both list
    filters and creation. The Spanish 360px capture requires two raw IDs.
    Finance includes Clients through Transactions. Preserve exact identifiers
    for deep links, people with similar names, permissions and retries.
    Check search, paging, unavailable names, clear, and switching clients
    with a previously selected engagement. Keep filters out of the way
    until requested. Coordinate with 80 on the creation form.
84. After 56, follow every visible Closing source action in both profiles.
    Opening evidence remains available without movements. Empty groups need
    no link. Display a localized source, one recording label and a readable
    time with an explicit zone. Preserve the exact timestamp and export data.
85. After 56, the first amount on the 360px Closing capture begins below
    1,000px. Prioritize the applied account, period and closing balance above
    export and help. For Comparison, pair recognized and cash results per
    currency. Preserve the explanation of each measure and visibility
    restrictions. Show no summary for unresolved or denied data. Keep the
    chosen period easy to change. Check stale unsent filters and verify that
    export still uses the displayed period. Check the first viewport and
    keyboard navigation at 360px and desktop in each app.

## Closing and comparison evidence

- Tasks 56 and 84, `0c1d701d`. Four Chromium journeys passed across the
  main and Finance starter apps, including keyboard source navigation and
  large aligned values across 360px and 1440px. Both closing journeys
  passed again after removing empty source links and clarifying timestamps.
  Spanish coverage was limited to main Closing. Saved column preferences
  need an explicit round trip. The starter has fixed columns.

## Members and queue evidence

- Task 76, `5a863c1d`. The initial 360px layout exposed removal warnings
  and transfer actions on every eligible row. The revised layout keeps
  identity and roles visible. Manage access reveals permitted actions and
  registers their WebMCP tools only while visible. Both Members journeys,
  main TypeScript and the eight-tool smoke passed in the implementation
  worktree. Main captures cover 360px and 1280px. Check Spanish, restricted
  sign-in, saved columns, paging and generated desktop separately.
- Tasks 55 and 81, `6d801ae6`. Both apps displayed $60 outstanding on a
  $100 receivable and then zero after settlement. The API omits uncertain
  balances. Captures cover English and Spanish owner and restricted views
  at 360px and 1280px. Both expected expense journeys passed. A combined
  rerun at `ed7af9b2` still failed measuring a main bill correction control
  after the credit appeared. Keep supplier bill qualification open.
86. After 76, open Manage access by keyboard, change a role and confirm
    the exact subject. Exercise failure with the disclosure open and verify
    the form retains context. Check removal and transfer gates including
    self, restricted member and owner. Ensure another row cannot receive
    the previous person's action after search, sorting or page changes.

## Independent review and regression checks

- Tasks 55 and 81, `366db13a`. The earlier correction check did not
  wait for the deferred form or open the generated disclosure. Both apps
  now open it after hydration and check actual controls. All 12 Finance
  journeys passed together, covering bills, planned expenses, receivables,
  receipts, Closing and Comparison. Design lint flagged two report grids.
- Tasks 80 and 83, `fb7a38cb` and `874cf147`. Both apps retained the
  submitted values during a lost creation response and a denied retry.
  The first review found that clearing a selected client closed the search.
  The regression failed in both apps, then passed with keyboard reselection
  and Back. Mouse reselection timed out once. Test paging, unavailable names
  and Spanish selection separately. Recovery is limited to a mounted form.
- Task 86, `8b88ef9c`. The server rejects owner removal. The admin UI now
  excludes it. After closing Manage access, the browser previously kept
  three tools registered. Tests in both apps verified that closing removes
  the tools and switching rows rejects the previous member's identifier.
  Chromium used a simulated registry. Verify an actual role change,
  rejection and transfer separately.
87. After 83, exercise pointer selection during a slow lookup in each
    profile. Recover from an unavailable client list and missing names
    without losing an entered amount or other filters. Ensure prior search
    results cannot replace the new selection. Check paging and both locales.

## Account and record discovery

88. Independent. At 360px Account sessions puts the current-session marker
    and revoke action at opposite ends of a wide table. Group sign-in method,
    status, creation, expiry and action. Distinguish two sign-ins in one
    minute and the current session in the confirmation. Never expose a
    credential. Expired sessions have no revoke action. With disposable
    sessions test cancellation, keyboard return, failure and ending another
    session in the main and generated apps. Preserve WebMCP targeting.
89. Independent. In compact Files, users must switch to a wide table to
    download, inspect versions, copy or select. Expose a labelled row menu
    and selection beside the filename. Reuse the same actions and permission
    checks in both layouts. Keep the full table for comparison. Verify
    keyboard dismissal, long names, read-only access, selection across
    layout changes and return from versions. Check the starter separately.
90. After 89, extend compact selection to Engagements and Transactions.
    Preserve original detail links, multi-select scope, voided state,
    precision and Board return. Opening a record must never toggle selection.
    Switching layouts must not leave a hidden selection or duplicate controls
    in the tab order. Exercise the starter with its supported actions.
91. After 77 and 78, compare narrow settings table behavior across Members,
    Invitations, Managed workspaces, Audit and Webhook deliveries. Consolidate
    repeated responsive rules where semantics match. Keep interactive headers
    visible and test density, hidden columns and long translated labels.
    Check that Core and Identity build without Finance.

## Report and lookup follow-up

- Task 85, `cb48986e` and `c5f67aba`. The 360px capture now shows the
  balance and period above the filters. Draft edits kept the applied date in
  both account links and the main export filename. Workbook contents remain
  unverified. Both profiles passed Closing and Comparison checks.
- Task 87, `a1fc4aa3` and `c30e39c8`. Both profiles passed Spanish paging,
  pointer selection during delayed results, lookup retries, draft amount
  retention and English status retention. Verify keyboard focus after
  Retry disappears during loading.

## Settings review and follow-up

- Task 77, `33f26632`. At 360px and 1440px the main and starter frontends
  showed long recipient addresses, pending, expired and revoked states,
  scoped confirmation and empty lists. The starter used the main disposable
  backend for these captures. Four browser checks passed for expiry, denial
  and draft recovery. Verify populated managed links and Spanish separately.
- Task 78, `e3ccf909`. The 360px main capture previously clipped actor names.
  Main owner and limited access checks passed at 360px and 1440px, including
  return focus and changed delivery status. Starter login timed out.
92. After 78, qualify Audit and delivery history through a generated fixture.
    Include readable names for the actual membership and invitation event
    codes emitted by Identity. Test English and Spanish, hidden Action,
    unknown codes, denied roles, and keyboard return. Keep codes selectable
    and preserve redaction. Do not contact a real webhook.
93. After 77, open pending invitations with similar emails and revoke one in
    a disposable fixture. Keep the correct recipient and workspace visible
    without repeating destructive prompts on every row. Preserve resend
    access, disable duplicate submissions, restore focus after dismissal
    and show only permitted WebMCP actions. Verify Spanish and restricted
    roles in the main and generated apps using local test mail only.
94. After 54, both transfer journeys on `c30e39c8` timed out waiting
    for the former direct child of Movements to scroll. Reproduce at 320px.
    Verify the corrected movement anchor and history, readable source,
    amount and actions without panning, a keyboard-accessible comparison
    region and no page overflow. Verify restricted access separately.
95. After 89, replace a file selection with another set, open version
    history and return via the named link and browser Back. Preserve
    workspace, visible selection, filters and focus. Do not reselect
    unavailable files or transfer context between workspaces.
96. Independent. A Files header link labelled Files actually opens Export
    files. Inspect every FeatureSettingsLink consumer. Use the destination
    name for a single operation and name the settings area for a directory.
    Match the icon, accessible name and visible text to the actual target in
    both languages. Verify each permitted destination, missing permissions,
    missing features and a foreign workspace in main and supported starters.
97. After 89, the 360px Files capture puts Columns above Search while the
    compact list ignores those column changes. Keep search and upload
    prominent. Group display preferences with the full table. Keep filters,
    saved filters, AI, export and precise selection discoverable. Compare
    empty, filtered, read-only and populated states in both layouts.
98. After 90, the compact transaction selection repeats every selected row
    above the list and Finish selecting silently clears it. Give selection a
    clear purpose. Show page-scoped incoming, outgoing and net amounts per
    currency for active entries. Explain excluded voids and unknown precision.
    Use exact minor units only. Never combine currencies or treat unavailable
    data as zero. Keep the selected items available for comparison without
    pushing the list down one row per selection. Name the action that clears
    selection. Test a large amount, an empty selection, opposite directions,
    a voided entry, mixed currencies, layout changes and page changes.
99. After 98, the 1280px transaction capture shows client names underneath
    the pinned Voided status. The last column is data, not a fixed action.
    Apply pinning only to actual selection and identifier columns. Test with
    selection on and off, user resizing, reordered and hidden columns,
    horizontal scroll and narrow comparison. Verify no text overlaps or
    disappears beneath a transparent pinned cell. Keep sort controls usable.
100. After 95, reproduce the intermittent Back to clients timeout after
     clearing an empty search and reloading. Exercise both default and
     explicit sort and limit, preserve the named return and make the
     regression check wait for the actual interactive state.

## Account and record evidence

- Task 88, `06e4287f`. Both session pages showed creation times to the
  second, a current marker and distinct row numbers. At 360px and 1280px
  Escape returned focus, a simulated network failure allowed retry and
  only the chosen disposable session ended. Spanish, OIDC and ending the
  active session remain open.
- Tasks 89 and 90, `c6d442a2` and `8f4707dc`. Owner checks at 360px and
  1280px covered compact selection, layout changes, detail and Board return.
  Files also covered keyboard dismissal, download and read-only actions.
  Generated Transactions and Files do not have bulk selection. The generated
  Engagements and Transactions check used the main disposable backend.
- Task 92, `5f98f5ac`. Both audit and delivery history journeys passed with
  English and Spanish names, unknown codes, restricted access and keyboard
  return. Only main supports hiding Action. No external deliveries were sent.
- Task 94, `5f0718ee`. Reproduced the old selector timeout. Both transfer
  journeys passed at 320px, including the correction anchor and keyboard
  scrolling in comparison mode. Reran the pair together at `d41e9278`.
- Task 96, `d41e9278`. The English Files header opened Export files at
  360px and 1440px. Component tests checked the six feature headers,
  supported locales and permission boundaries.

## Return paths and selection review

- 88 follow-up, `395fd551`. Session confirmation rechecks expiry and
  moves focus to the alert. Main browser check passed twice. The generated
  app was exercised before this change. Spanish and OIDC remain open.
- 93, `4354e710`. Spanish invitation review names the recipient and
  workspace and supports keyboard cancellation. Minimal starters lacked
  the handoff table used by revoke and resend. Migration 441 restores it.
  Fresh and upgraded SQLite checks preserved data and passed foreign key
  checks. Token columns require approval before merge.
- 95 and 97, `8eca9b14` and `2adca5b2`. Repeated Back, Forward and Back
  restored Files focus and selection. Columns appears only for full tables.
  Generated focus checks used the disposable main backend. Cross-account
  returns and modified clicks remain open.
- 98, `4b66b262`. Page selection groups incoming, outgoing and net totals
  by currency. Voided rows and unknown precision stay out of sums.
  Browser checks at 360px and 1280px confirmed the expected net of −51
  and selection reset. Desktop screenshots exposed issue 99.
- 100, `d5c65e9f`. Reproduced the client return timeout after reload.
  Waiting for hydration passed three repeat runs. With JavaScript disabled,
  the return link preserved both default and explicit sorting and limits
  at 360px and 1280px.
- 91, `fc44ceaa`. Five settings lists share narrow styles. Members retained
  its sortable headings, density and actions in both builds. At 360px the
  Members captures matched and the main managed invitation fit 336px.
  Generated managed invitations still need a dedicated check.
- 99, `8d3e1635`. Pin the identifier and optional selection only.
  Raise minimum column width from 40px to 96px for sort and resize controls.
  Chromium at 360px and 1280px passed keyboard resizing, selection on and
  off, hidden and reordered columns, scrolling and sorting. Touch dragging
  and other browser engines remain open.

## Keyboard and browser review

Both independent reviewers rated the 91, 98–100 diff at 8/10.
The browser check entered selection mode without choosing a record.
The client return test used React internals as a readiness signal.

101. After 99, select actual transactions and check totals. Switch
     narrow layouts with a selection and check page reset. Use the
     keyboard to clear or cancel and continue from Select.
102. After 100, replace private React attachment checks with observable
     readiness. Repeat the full Files and Clients return journey three times.
103. After 101, test keyboard clearing in the remaining RecordSelectionBar
     callers in Files, Engagements, Catalog, Conversations and Clients.
     Restore focus to the available selection control when Clear disappears.
     Preserve bulk operations and avoid moving focus on background refresh.
104. After 91, exercise a managed invitation in a generated app with long
     names and Spanish labels. Check permitted actions and keyboard return
     at 360px and desktop widths.
105. After 94, follow a transfer correction at 320px while the app loads.
     The main route resolved the correct hash but left the row below the
     viewport during a concurrent build. Keep the visible-row assertion.
     Check the generated app and avoid moving users after manual scrolling.

Both reviewers passed 101 and 102 at 9/10 on the follow-up diff.
In `1a083c80` Clear returns focus to Select instead of the document body.
Chrome at 360px and 1280px verified USD 13 incoming, 14 outgoing and −1 net,
two comparison rows, layout persistence, keyboard cancellation and page reset.
In `f3d1e83e` both lists wait for enabled saved views. Three consecutive
Chrome runs passed on a fresh fixture. Other engines remain unverified.

## Inventory and recovery follow-up

105 passed the delayed-response check in `6f5fb11e`. Both transfer
journeys reached the correction at 320px. Main showed the saved ID
and the other account link while waiting for the account rows.

106. After 105, reject the account read after a confirmed transfer.
     Keep the receipt and transfer ID visible. Offer a safe read retry
     and reach the movement without a second write. Test both directions.
107. Part of 72. Sale shows account, method and reference for unpaid sales.
     Make the payment choice explicit. Reveal only applicable controls,
     preserve edits during switches, and omit unused evidence on submission.
     Review both paths, zero value, unavailable accounts and permissions.
108. Part of 72. Changing price currently updates only the price ID.
     Bind amount and currency to the selected option, also after Refresh.
     Distinguish manual pricing from fixed pricing. Never reinterpret an
     override in a new currency. Verify two variants, an unavailable price,
     long labels and a change after returning from review.
109. After 107 and 108, check cancellation, cost and consumption forms
     against the same rules. Show the original sale and receipt impact
     before cancellation. Distinguish a new lot from correcting a lot.
     Check amount precision, supporting evidence and permission changes.

## Selection and stock verification

- 103, `582540c1`. All five lists lost focus before the change. Two
  Chromium runs passed keyboard clearing on each list at 360px and
  1280px. Generated Conversations, bulk submission and background focus
  changes remain open. Four screenshot pairs differed, so visual parity
  remains unverified.
- 74, `73929213`. The mobile stock check dropped two save responses
  after commit. Each retry sent the original request after closing and
  reopening, losing access and regaining access. The resulting movements
  were +5 and −3 exactly once each. This covers the mounted item only.
  The selection, transaction and list recovery checks also passed together.

## Inventory review and remaining choices

The first independent review rated tasks 73, 74, 103, 107 and 108
at 7/10. The unpaid form removed three inapplicable controls. Two
blocking findings require another pass.

110. After 73 and 74, refresh after a lost enable response. If stock now
     exists, retain the original authorized retry until verified. Check
     denial, restoration and the absence of a second opening movement.
111. After 108, put manual or fixed pricing where a long variant cannot
     truncate it. Check the selected option and full name at 390px.
112. After 92, delay styles while opening webhook deliveries. Wait for
     navigation before measuring overflow. Keep the exact overflow test.
113. Part of 109. Consumption correction shows three new-entry controls.
     Show the original consumption and reversal impact instead. Restore
     quantity, category and classification when switching back. Keep
     correction dates and reasons specific to the selected record.
114. Part of 109. The cost form asks for a currency code and displays a
     correction date for new lots. Offer supported currencies, show the
     applicable precision, distinguish corrections, and show allocated
     versus remaining units before review. Preserve evidence and references.
115. After 73 and 107, grant receipt permission through Refresh options
     then revoke it. Remove protected account and payment data from the
     rendered page. Keep independently permitted unpaid entry and
     corrections reachable without losing uncertain requests.
116. After 114, switch between two lots and new entry with an attested
     draft. Require a new attestation after switching. Keep references,
     reasons, evidence and allocations bound to the right lot.
117. After 106, interrupt column preferences and account reads together.
     Keep the confirmed receipt and retry only the reads. Preserve
     sign-in and denied access handling and never show a stale balance.

## Inventory and account evidence

- 73 and 110, `1a182344` and `320de790`. Mocked Chromium checks covered
  absent data, denied permissions, actor changes and tracked stock
  returning before replay. Task 115 covers changes within a sale.
- 107, 108 and 111, `1cd2c1d2` and `79f2318b`. The main and generated
  journeys exercised price changes at 390px. A long option stretched
  the grid to 805px before correction. Manual pricing and currency now
  precede the variable name. Unpaid sales hide three receipt controls.
- 113, `0904914e`. The 390px correction panel shrank from 938px to
  670px and explains how many units return. Both apps reached review.
  Independent review raised the inventory assessment to 8.5/10.
- 112, `427e2b35`. A 1.2s stylesheet delay reproduced the overflow
  assertion in both apps. Both passed with the delay and without it.
- 114, `f9907f2d`. The live 390px cost check retained invoice reference
  when reviewing three units at USD 1.25. The two component browser tests
  and all five integrated inventory journeys passed on this revision.
- 106, `f8679335`. At 320px, failed account reads after both transfer and
  correction kept the ID visible, with one POST each. The generated app
  used native navigation. Independent review rated tasks 106 and 114
  at 7/10 pending the wider outage and lot identity checks above.

## Recovery recheck

- 115, `802ce9b1` and `20a4c173`. Revoking receipt permission previously
  hid unpaid entry and independent corrections. The browser test now covers
  loss after a grant, removal of sensitive details and restoration through
  Refresh stock during review, retry and receipt display. The original
  request was replayed unchanged. Standards review rated this 8.5/10.
- 116, `ce8867fc`. Switching between two lots and new entry now restores
  each draft independently and requires fresh attestation. Both component
  browser tests and all five inventory journeys passed on `20a4c173`.
- 117, `96c3fc80`. The 320px main test interrupted both account and
  column reads, retained the receipt and reached the correction after
  retry with one write. The generated journey passed without injecting
  the outage. Review rated transfer recovery and lot isolation 9/10.

118. After 115, repeat grant and revocation with live permissions and
     real account options. Check Spanish, long names and keyboard focus
     when payment fields disappear. Verify the other actor sees no draft.
119. After 117, check the generated app's native return during an outage,
     then sign out or switch accounts and check receipt isolation.

## Location and discovery

120. After 8, replace raw dynamic breadcrumb segments with accessible
     localized names. Use authorized route data where available and a
     safe object type otherwise. Never render tokens, internal keys or
     inaccessible names. Link only to real parent pages. Check Clients,
     Engagements, Files versions, cases, account and nested Settings,
     including generated profiles with optional modules turned off.
121. After 8, audit the active Money and Engagements navigation during
     scrolling, at 200% zoom and with Spanish labels. Verify keyboard,
     touch and direct entry. Keep the location visible without crowding
     the work area. Check that a menu can always be dismissed and that
     users can reach the first and last activity from the current page.
122. After 121, at 640×320 the English Ask AI icon covers the brand and
     the workspace name disappears. Prioritize workspace identity and
     navigation. Keep the header controls reachable in both languages.
     Test long workspace names with and without AI, 320px, 640px, tablet
     and desktop. Measure the visible area below sticky controls.
123. After 82, give interrupted forms a specific heading naming the
     unconfirmed operation. Keep identifying values in the original tab.
     Verify inline supplier creation recovery with a lost response and
     return to the bill draft without submitting again.
124. After 123, drop the supplier request before it reaches the server.
     If no record appears, let the user check Suppliers in a new tab
     without losing the bill. Confirm one intentional creation only.

## Location and form evidence

- 82 and 123, `d600bcac` and `e8630c0f`. Both profiles kept identifying
  details after dropped responses. At 360px and 1280px, the checks
  covered duplicate warnings, a role downgrade and one submission.
  Refresh suppliers retained the bill draft. The spec reviewer rated
  this 9/10. Standards review identified the missing-record case in 124.
- 104, `8fe22167`. Spanish owner at 360px and 1280px in main and
  generated Core and Identity. Long names wrapped. Invitation links
  reached 44px and keyboard return restored focus. Single-workspace
  mode, restricted users and sending remain unverified.
- 120–122, `d5615e04`, `50a1548e` and `7912d70d`. The active label
  was covered by the wrapped Spanish header. The English brand overlapped
  Ask AI. Screenshots at 640×320 now show workspace and activity. Tests
  simulated long names and AI absence. The client breadcrumb now shows
  the authorized name. Integrated navigation, list return, selection
  clearing and transaction layout checks passed. Navigation review
  rated this 9/10. Actual browser zoom and physical touch remain open.
- On `7912d70d`, scaffold smoke and the four managed invitation, audit
  and delivery tests passed. On `e8630c0f`, TypeScript and four interrupted
  creation and transfer journeys passed.

## Customer journeys

- 124, `430e78de`. Main and generated Finance passed the missing supplier
  check. The browser blocked the request before save, checked zero matches,
  opened Suppliers in a new tab, created the missing record and selected
  it in the original bill with the document and amount intact.
125. After 9, in My bookings distinguish reservations from available
     sessions and visually separate check-in, move and cancellation.
     Replace raw timestamps and status codes with localized readable
     labels. Preserve exact times and time zone. Keep check-in usable
     at 320px. Verify two similar sessions, full capacity, confirmation,
     return, keyboard focus and the existing courtesy journey.
126. After 9, distinguish repeated offering links in public intake by
     offering and variant. Allow changing the selected offering before
     submission without losing contact details or carrying consent to
     another version. Verify both entry modes, unavailable offerings,
     long names, validation and one final submission. Never send a
     fragment token in the URL or include it in screenshots.
127. After 125, from a signed-in account with no staff workspaces find
     My bookings and enter a customer invitation code without knowing a
     URL. Customer access currently offers only Home after acceptance.
     Provide a direct return to bookings and distinguish staff workspaces
     from customer access. Keep customer-only links out of builds without
     the corresponding routes. Preserve automatic staff redirects.
128. After 127, exercise invalid invitation, review, cancel and acceptance.
     Move focus deliberately. Never persist or echo an invitation code in
     the URL. Verify a customer can find their booking and cannot enter
     staff pages. Check English and Spanish and a grants-only starter.
129. After 125, Back from a move review should reopen the original
     destination list with the choice retained. Do not offer confirmation
     for a full or stale session. Preserve the original request identity
     on an uncertain response. Check a second reservation separately.
130. After 126, change consent on the server after a visitor has entered
     details. Verify a visible explanation, revised statement, unchecked
     consent and retained contact draft. Count the final stored records
     and verify the accepted version in both profiles.
131. After 126, drop a response after the server stored a public inquiry.
     Do not let a visitor change offerings or remove the request key
     while the outcome is uncertain. Retry only the same recognized
     request. Explain what to do for an unkeyed general inquiry. Verify
     a single client after a lost response and a real consent change.
132. After 129, return from complimentary reservation review. Keep the
     choice only for the eligible session. A missing original must link
     back to a visible heading. Recheck availability on uncertain retries.
133. After 13, keep separate ports for the frontend and backend while
     browser fixtures start. Verify the intended purchase debit from the
     confirmation when the same action also appears in history. Run the
     new customer and interrupted expense tests in their CI shards.
134. After 132, drop a real browser response after a reservation change.
     Verify the current reservation and recover without an unhandled error
     or duplicate write. Contrast this with a request lost before commit.

## Customer journey evidence

- 125, 129 and 132, `acc3f619`, `86a2f70a`, `f482d755` and `30abf27d`.
  A 320px check covered check-in, two similar sessions, a full session
  and keyboard move review. Back restores the selected eligible target
  or complimentary option and returns focus to a visible destination.
  Main and generated courtesy tests passed. The first retry test simulated
  an unknown result through the URL. Task 134 covers transport failure.
- 127 and 128, `a611e77f`. At 360px English and 1280px Spanish, a customer
  without staff membership entered an invitation, recovered from an invalid
  code, cancelled review and accepted it. The grants-only profile omitted
  My bookings. A staff route returned a denial page there and 404 in main.
  The integrated Spanish test initially looked for the English status.
  Both discovery and courtesy passed on `30abf27d` after correction.
- 126, 130 and 131, `b2e4133a`, `16a52ee0` and `fcd8063f`. In both
  profiles, changing an offering retained contact details. A consent
  revision required fresh approval. Replaying a lost confirmation produced
  one client and one offering request. General inquiries did not offer
  resubmission. Recovery lasts only while mounted. TypeScript and all
  three public intake and ingress cases passed on `fcd8063f`.
- 133, `7eaa6c80` and `b47cf0cc`. The previous CI run matched two debit
  links and Vite lost a port before startup. Both inventory checks now
  follow the confirmation to the 3.69 debit. The two receivable checks
  and port reservation test also passed. The port is released just
  before Vite binds, so another process can still race that handoff.
- Independent review moved from 8/10 to 9/10 after the corrections.
  Verify physical touch, customer check-in scanning and interrupted access
  acceptance before closing the customer journeys.
- 134, `ab5b3194`. Dropping the browser response after a committed
  reservation previously left the customer without an alert. The main
  and generated journeys verified one reservation, no repeat confirmation
  after the write and original-key replay after a pre-write interruption.
  The independent reviewer cleared the simulated-retry concern.

## Invitation recovery and safe verification

135. After 134, interrupt customer acceptance after the server writes.
     Explain uncertain access in both languages and offer My bookings.
     Keep unrelated access separate. Test both app profiles.
136. Isolate pre-push verification from inherited Git settings.
     Exercise disposable repositories and verify the parent stays intact.
137. After 135, make My bookings recoverable when the read fails.
     Keep the requested workspace on retry and provide a way Home.
     Neither action may submit a reservation change.

### Verification evidence

- 136, `40b51ead`. A hook test reproduced a change to its parent
  repository configuration. All 18 hook and workflow tests passed after
  isolation. A dry run from a disposable linked worktree kept both parent
  configuration and index byte-identical. The draft branch dry run passed.
- 135, `5350651c`. After a committed acceptance lost its response, the
  customer saw a focused explanation in English at 360px and Spanish at
  1280px. Main and generated browser journeys passed. A starter without
  bookings offered Home and staff help.
- 137, `83fbe0c4`. Both locales rendered a read-only retry and Home.
  Login kept the workspace only. Independent source review scored 135
  and 137 at 10/10. Browser outage and zoom checks remain open.

## Settings discovery

138. No dependencies. Make all seven AI settings destinations discoverable
     on narrow screens. Keep direct links, keyboard access, validation
     counts and drafts. Verify the last section in both languages, including
     a direct entry and return. Apply the same behavior to generated apps.
     Trigger validation from another section. The focused control must
     be visible and actionable in the selected section.
139. No dependencies. Protect independent AI settings drafts. Save one
     section while another has edits. Exercise Back, Stay, Discard,
     reload, pending requests and provider changes. Keep unsaved changes
     local to their workspace and never submit another section implicitly.
140. After 138 and 139, review both changes together. Record which forms
     own each save and test navigation with mixed edits. Add rules for
     future multi-section settings changes to the interaction contract.

The initial source audit at `83fbe0c4` estimated 5/10 for editing a
grant and returning. The last tab could be offscreen, validation targeted
the old Connection section and the leave guard ignored child editors.
This estimate is provisional until browser verification.

141. After 138, reduce the space before section navigation. At 360px
     the Spanish heading and status use about 440px before the first tab.
     Keep access, blockers and the difference between saved and active
     settings visible. Make technical details reachable by keyboard.
     Compare both languages and include the result in review 140.
142. After 140 and 141, explain approval risk in the selected language.
     Keep unknown classifications identifiable and retain action IDs for
     inspection. Check both application profiles and keep the server's
     description of the operation intact.

### AI settings evidence

- 138 and 141, `92d8cbc8` and `3625eaf6`. At 360px in English and
  Spanish the first tab starts within 250px. Exceptions previously sat
  outside the visible row. All seven destinations now wrap. The browser
  exercised direct entry, keyboard navigation, validation and disclosure.
- 139 and 140, `f5e503ff` and `eeea2574`. The browser used the real router
  with mocked server and query responses. Stay preserved mixed edits.
  During a pending save, discard was unavailable. After refresh, Back,
  Discard and re-entry, the draft no longer appeared. Live server errors,
  restricted roles and physical touch remain unverified.
- 142, `b5e26292`. The narrow English and Spanish fixtures displayed
  translated classifications. Action identifiers moved into Details.
  The service still supplies the action title. The Spanish example
  contained an English title. Independent source review estimated 8/10
  because several controls shared the same accessible name.

143. After 140, exercise a failed settings refresh with two drafts.
     Preserve edits on a temporary outage, prevent stale saves and remove
     restricted content when authorization changes. From Budget, trigger
     an access-only validation error and verify focus in Access.
144. After 142, identify each exception by action and visible state in
     the accessible name. Announce risk even with the risk column hidden.
     Check English and Spanish in the main and generated routes.

At `cde3fce3` both reviewers cleared their findings on 143 and 144.
The action exposes its name, state and risk directly. Browser harnesses
exercised failed refresh and access denial. Physical screen readers and
an explicit hidden-column run remain pending.

## Engagements and stages

145. No dependencies. Reach archived stages even when no active stages
     remain. Keep setup accessible. Focus the move confirmation, name
     what changes and return to its trigger on cancellation.
146. No dependencies. Preserve an unsaved engagement when closing its
     panel. Try Cancel, Escape, outside click, Close, route changes and
     nested client creation. Keep editing preserves the draft. Successful
     creation keeps the filtered list. Check a write-only creator's exit.
147. After 145 and 146, edit two stage flows. Switching flows must
     preserve both drafts. Make discard match its stated scope. Restore
     the originating page after sign-in and expose only useful onward
     actions from Settings, the list and the creation page.
148. After 147, interrupt stage configuration before and after a write.
     Check server state before retry. Distinguish stale stages from a
     successful matching configuration and preserve unsaved input.
149. After 145–148, review the app and starter with long stage names,
     narrow layouts, keyboard and both languages. Exercise denial,
     alternate entries, missing stages, stale data and return paths.

### Engagement evidence

- 145, `f683311f`. English desktop and Spanish mobile owners could
  reach archived stages with no active stages. The move dialog received
  focus. Escape returned to the stage row. History preserved setup edits.
- 146, `b99e4445` and `e61b31a9`. Cancel previously dropped a draft.
  Browser Back also left a discarded starter panel open. Both profiles
  passed dismissal, Keep editing, discard and saving into a filtered
  list. The main app used a nested dialog and the starter an inline form.
- 147–148, `e5b1f8ea` and `dd43cf71`. Two flows retained separate drafts.
  The root browser lost a request before the write, then lost a response
  after commit. The client verified the saved sequence. A second owner
  tab retained a conflicting draft and stopped offering a blind retry.
- 149, `3d744813`. A long Spanish stage name in the live region widened
  a 360px viewport to 399px. The shared editor now wraps the name.
  Open checks include write-only access, expired sign-in and a failed
  verification read. The smoke test at `e61b31a9` predates the wrap fix.

150. After 149, announce stage moves only when the stated change has
     occurred. Check keyboard and pointer paths. Canceling a proposed
     group change must leave no success message. Preserve immediate
     feedback for local setup edits and announce saved changes in Settings.
151. After 149, fix the generated compact navigation. At 360px the
     Spanish Settings link clipped and the breadcrumb showed “Detalles”
     for the stage page. Name the active destination, keep every permitted
     link reachable by touch and keyboard and check a minimal starter.

At `3d744813` the two stage journeys passed in the root and full starter
browser fixtures. Both displayed the long Spanish stage name within the
move confirmation and history dialog. The screenshots exposed 150–151.

152. After 146, distinguish closing just the client form from leaving
     both drafts. Name exactly what Discard removes and guard pending
     client saves. Test Back, Keep editing and local cancellation.
153. After 150, return focus to the initiating menu button or handle on
     cancellation. Use the row only as fallback. Check the saved-stage
     summary with a long first name at 360px and interrupt verification.

At `80533498` the starter showed the full Spanish destination and the
stage confirmation stopped announcing a canceled move as saved. Review
estimated 8/10. Remaining issues included ambiguous discard scope and
focus returning to the name field instead of the initiating control.

At `e37ebf8f` six root and generated checks passed in sequence. Review
cleared 152–153 and scored the focused engagement work 9/10 provisionally.

## Restricted creation and expired sessions

154. After 153, isolate stage drafts by account and workspace. Never
     restore an unowned legacy snapshot. Sign back in from stage setup
     and verify the same account can continue while a different account
     using the same tab cannot see or overwrite those changes.
155. After 152, withhold New client without client creation permission.
     Explain how to proceed with no available client. Test a user who
     can create engagements but cannot list them. Both cancellation and
     success must lead to a permitted destination.
156. After 155, preserve the engagement form across reauthentication.
     Keep the approved entry context and restore only the same actor's
     authorized fields. Recheck the chosen client and stage. Clear on
     success or explicit discard. Test both the starter and main app.
157. After 154–156, independently check account changes, permission loss,
     expired login, successful return, and absence of restored drafts
     after completion. Record limitations in the review.
158. After 155, use the same authorization facts for parent breadcrumbs
     and sidebar destinations in both shells. A write-only creator must
     see their location without a link to the denied list. A reader must
     still be able to open that list. Include both cases in review 157.

Before 155, the mobile fixture showed New client to a member without
client creation access. Removing it exposed a second issue. At 375px
the page returned to the workspace but the parent breadcrumb still
linked to the restricted engagement list.

159. No dependencies. Protect sign-in before the app becomes interactive.
     A synthetic sign-in submitted through the browser default while
     scripts were loading. Keep credentials out of URLs with scripts
     delayed or unavailable. Verify ordinary sign-in and return in
     both profiles. Never record secrets in evidence.
160. After 159, audit the same behavior in setup, reset, account
     security, MFA and workspace administration. Explicitly handle
     native submission and test the forms that contain sensitive fields.
161. After 156, finish or discard a nested client after signing in.
     Reload before saving the engagement. Never resurrect a completed
     client form. Prevent oversized entries sharing a bare draft key.
162. After 161, sign back in from a filtered list panel. Restore the
     same authorized panel and list filters. Keep list search separate
     from client search. Never reopen the panel for another account.
163. After 162, block session storage and expire the session before
     the creation panel loads. Provide a direct sign-in path back to
     the filtered list. Only promise panel recovery when available.
164. After 163, complete sign-in with a failed panel marker write.
     Check filters, manual reopening and both previously saved drafts.
     Both reviewers rated 163 at 9/10 pending this browser evidence.

### Sign-in evidence

At `29aac8c2`, six primary and four generated follow-up browser checks
passed. Both profiles exercised account changes during stage setup,
restricted creation, signing back in without replay and list dismissal.
Delayed-script sign-in tests also covered both profiles. The remaining
sensitive form checks inspected source. Review estimated 8/10 due to
stale child snapshots and entry collisions.

At `4859a54f`, both reviewers cleared those findings after 161–162.
The spec reviewer estimated 9/10 and identified the retry loop in 163.
Generated browser checks covered nested creation and filtered return.
These estimates cover the reviewed flow only.

At `4ea51080`, both profiles passed the full manual recovery test.
Both reviewers rated tasks 163–164 at 10/10 for that path.

## Moving work on a long board

165. After 164, select a destination from a card below the fold.
     Show the record and destination together. Focus Cancel. Escape
     and Cancel must return to the same card without changing data
     or losing filters. Only explicit confirmation moves the record.
     Preserve stale and restricted states in both profiles.
166. After 165, drive the move with keyboard on desktop and narrow
     screens. Check long names, visible focus, dismissal, successful
     placement and recovery from failure. Inspect rendered evidence.
167. After 9, expose receivable correction beside the summary. Name
     cancellation only when allowed. Keep restricted actions absent.
     Preserve history, exact amounts, review and failure recovery.
168. After 167, check keyboard entry and narrow layout in both
     languages. Verify payment and permission gates and exact review
     of 90071992547409.93. Compare the generated experience.

## Keyboard sign-in

169. After 159, reproduce the accessibility smoke failure at the
     login Tab sequence. Verify readiness before the interactive
     keyboard journey. Keep every focus assertion and delayed-script
     protection. Verify the full accessibility smoke command.

## Receivable reading order

170. After 167, make the 320px summary, receipt entry and correction
     review scannable. Prioritize the balance and receipt task over
     reminder setup and audit history. Group related fields. Keep
     unavailable data distinct from zero and preserve gated actions.
171. After 170, render revision history as readable entries with exact
     currency values and labeled dates. Keep the original audit data
     available. Never infer a historical currency scale. Verify both
     profiles, long values, keyboard visibility and narrow reflow.
172. After 168, review paid and partially paid records in Spanish.
     Use the same translated status throughout. Omit cancellation
     from the uncertain-result summary when unavailable.
173. After 171, replace repeated Details in finance breadcrumbs with
     localized module and record names. Keep identifiers private and
     parent permissions intact in the starter and main application.

### Follow-up evidence

At `c897d6f3`, the integrated accessibility smoke passed the keyboard,
320px reflow and accessibility tree checks. Both board profiles passed
the below-fold move, dismissal, stale response and success checks.
Six receivable journeys passed across the two profiles. Both reviewers
rated board and balance/history 10/10 for these paths. Correction review
scored 8/10 and 9/10 before task 172. A generated screenshot exposed
the repeated breadcrumb label in 173.

Both reviewers subsequently cleared 172 and 173. The generated
320px review showed Money, Receivables and Receivable. The main and
generated paid retry checks passed. Partial payment retry still needs
its own browser check.

## Preventing recurring failures

The review of `origin/main..78cfafae` covered the subjects and file
lists of 271 commits. There were 135 fixes, 92 documentation changes,
23 test commits, 19 features, one refactor and one merge. File lists
overlap. 104 touched the starter and 96 touched both the starter and
`frontend/src`. These counts direct inspection. They do not measure
defects or prove that the two implementations should always match.

174. After 166, move wrapping, short-screen scrolling and action sizing
     into the confirmation components. Reproduce with a second caller
     without custom styles. Verify focus, safe dismissal and access to
     both buttons in a short viewport across profiles.
175. After 173, check deliberately identical UX sources in the existing
     parity gate. Prove a missing or changed copy fails before browser
     testing. Keep SDK-specific and templated differences explicit.
176. After 169, give browser drivers a shared observable sign-in
     readiness check. Exercise keyboard and standard sign-in without
     reading private React properties. Preserve the separate test for
     typing while scripts are delayed.
177. After 164, switch account, workspace or parent on a mounted form.
     Verify a missing draft cannot inherit the previous scope's values.
     Preserve drafts for the original scope. Test missing storage,
     re-entry, submit and discard without moving secrets into storage.
178. After 160, discover sensitive fields in new forms across app,
     base and capability overlays. Check native POST without a manual
     path registration. Preserve the explicit checks for forms whose
     sensitive fields are supplied by children.

### Causes and earlier checks

| Evidence | Why the earlier fix missed it | Check before adding another route |
| --- | --- | --- |
| Board fixes `c897d6f3`, `78cfafae` | The caller owned height and button wrapping. A different confirmation did not inherit either. | Exercise the shared defaults with long translations, Tab and a 240×180 viewport. |
| Navigation changes `bac4a3aa`, `2d036786`, starter repair `80533498` | The parity gate did not compare those navigation sources. | Run the mirror check for missing and changed copies, then test generated behavior where sources differ. |
| Login `9cb703c4`, keyboard check `ddb779c5` | Driver readiness depended on React metadata or DOM presence. Neither guarantees the submit button is usable. | Wait for the enabled submit within the sign-in form. Check unrelated buttons cannot satisfy readiness. |
| Draft recovery `29aac8c2`, `15f4fbd6`, mounted-form regression `38e4d64a` | Separate storage keys did not clear in-memory fields when an editor stayed mounted. | Switch keys in the same form instance and verify the next key never receives old values. |
| Native form changes `368a37da`, `c3085999` | A list of known paths needed a follow-up for overlays. | Exercise a new sensitive form without listing its path and verify search forms remain usable. |
