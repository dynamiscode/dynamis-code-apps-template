# Browser review for PR 810

Tested clean revision `7ac00fb04374e06d48ed59de43e89e7ab7f7442c` on 2026-12-28.
The only code change since `1156b669` parses the local test proxy URL once
and checks the client search parameter separately from the detail path.

## Method and limits

Used the real app and disposable SQLite fixtures in Chromium. Reviewed
rendered screens, keyboard behavior and browser assertions. Owners and
restricted members visited 25 destinations at 320 and 1280 CSS pixels.
All 100 recorded document widths matched their viewport. That measurement
does not rule out clipped controls inside individual components.

The table fixture passed the navigation, accounts, list-recovery,
selection-clear, transactions-table and catalog smoke scripts in
`frontend/`. Use `node scripts/table-browser-fixture.mjs` and pass
the printed origin and workspace ID to each script. Additional drives
used the palette, interrupted route requests and changed the disposable
owner's locale. Reviewers inspected narrow and desktop renders. Spanish
zoom used CSS zoom, not a physical device or browser zoom control.

The groups below sample the six states across each end-to-end journey.
They do not claim every role, provider, mutation or state on every page.
The AI surface was disabled in this fixture. No live model, payment
provider or external mail delivery was exercised. The narrow conversation
table shows only part of the status column before scrolling. The short
confirmation scrolls to keep the focused action visible, so earlier text
may be above the viewport. Physical touch and screen readers remain untested.

## 1. Navigate the workspace, find a setting and resume a filtered list

- **empty** — An unmatched command search showed no destinations. Escape cleared the query.
- **populated** — Opened the desktop board with 13 records per stage and the mobile menu with Home focused.
- **error** — Interrupted Board to List requests. Try again received focus and Enter restored 26 records after reconnecting.
- **success** — Returned to List with q=fixture preserved. Chose Currencies from the palette and saw USD with two decimals.
- **permission** — A member opening Engagements directly saw an access message and no activity links.
- **long-content** — Opened Situación financiera at 320px. Tab outlined Por cobrar and Escape restored focus. At 640px with 125% CSS zoom the summary and Registrar fit.

## 2. Select workspace records, inspect files and recover list context

- **empty** — Cleared a no-match search for Clients and Files. Reload retained the cleared view.
- **populated** — Selected rows in Files, Engagements, Catalog, Conversations and Clients with Space.
- **error** — An interrupted engagement list request retained the shell and offered Try again. Retry opened the list.
- **success** — Cleared selection with Enter and verified checkbox focus. Back and Forward restored the file action trigger.
- **permission** — The member saw 13 accessible clients. File upload was absent for this role.
- **long-content** — At 320px the two file names, dates and byte counts remained on separate rows. At 360px Full table and the file return path remained reachable.

## 3. Create an engagement, recover a client draft and move work between stages

- **empty** — Opened a standalone creation form after editing in the panel. The standalone name field stayed empty.
- **populated** — Opened a scrolled card and reviewed the engagement name together with the destination.
- **error** — Expired the session during client creation and recovered both drafts without replay. A stale move produced a conflict.
- **success** — Created a single engagement with the existing recovered client. Dismissing a move returned focus to its card.
- **permission** — The restricted creator could enter creation without a client creation shortcut or unauthorized parent link.
- **long-content** — Long unbroken names wrapped in Spanish. Tab and Shift+Tab kept the focused action visible at 240 by 180 in board and archive dialogs.

## 4. Follow a booking from Home or the action queue and return

- **empty** — The mixed queue showed no matching due actions while leaving the booking available.
- **populated** — Opened the schedule with two appointments and checked the selected room and time.
- **error** — Requested an unavailable appointment. The schedule did not highlight an unrelated booking.
- **success** — Selected Bookings by keyboard, opened the appointment and returned to the filtered queue.
- **permission** — The member entering Scheduling saw Workspace not available instead of resource creation.
- **long-content** — At phone width the due-action explanation wrapped above the separate review and appointment sections. The filtered return preserved the category.

## 5. Request a public offering and use customer access to find bookings

- **empty** — Opened My bookings without linked workspaces. The separate empty workspace offered Enter invitation code.
- **populated** — Compared the assessment-only program with the USD 125.00 consultation and chose the consultation.
- **error** — Dropped the response after intake submission. The draft remained visible with Retry same request. Invitation acceptance also handled a lost response.
- **success** — Recovered delivery without duplicating the client. The invited customer found the confirmed class.
- **permission** — Customer access did not expose staff client records. The direct staff API request returned 404.
- **long-content** — The unbroken program name wrapped across several lines without displacing the consultation or the contact link.

## 6. Create a catalog item, record a sale and review stock corrections

- **empty** — Reopened Add item after discard and after creation. Name, price and duration were empty.
- **populated** — Closed and reopened a draft with a 45-minute duration and 123.40 price. Both values remained.
- **error** — After a lost adjustment response and denied retry the original request stayed locked and visible.
- **success** — Recorded the sale, reopened its result, and checked the compensating reversal and return to ten units.
- **permission** — Read-only users saw no stock adjustment, sale or cancellation commands.
- **long-content** — Selected the long manual EUR variant. The narrow sale panel stayed within the viewport.

## 7. Compare transactions, inspect account movements and recover an interrupted write

- **empty** — Returned to archived accounts page two. No archived accounts appeared and the Columns control was absent.
- **populated** — Reviewed USD 91.00 incoming and USD 360.00 outgoing across 27 entries. Selected two rows for comparison.
- **error** — Interrupted a correction. The reason and description stayed locked with a ledger link. Reopening did not repeat the write.
- **success** — Followed the transfer to the other movement. Clearing selection restored keyboard entry to selection mode.
- **permission** — The restricted member saw an account permission message without balances or Record.
- **long-content** — In the wide table at 360px, scrolled to the last column and checked header alignment and selection across compact and full modes.

## 8. Review receivables, recover client lookup and correct a balance

- **empty** — Changing the client cleared the engagement selection. A new receivable showed no recorded receipts.
- **populated** — Compared the original amount with the proposed correction, currency, issue date, due date and reason.
- **error** — Denied client lookup and retried after restoring access. Spanish paging and English search both recovered without losing filters.
- **success** — Selected a client after retry with status still open and inspected the corrected balance and revision history.
- **permission** — The restricted role could not view receivables. A reader did not receive edit controls.
- **long-content** — Reviewed 90071992547409.93 in the narrow correction form. The value stayed exact and the confirmation action remained reachable.

## 9. Review obligations, supplier bills, forecasts and period reports

- **empty** — A period without recognized results displayed an empty comparison with period and currency filters.
- **populated** — Opened Financial position and compared the bank balance of USD 4,930.00 with cash of USD 200.00. Reviewed the supplier, card and lender in obligations.
- **error** — Submitted an inverted date range. Closing displayed validation and retained the account selection.
- **success** — Followed Pending into a supplier bill and returned with context. Closing retained account, month and end date.
- **permission** — The restricted role could not see supplier bills or account balances. Denied closing did not disclose the cash record.
- **long-content** — Checked the 9876543215230.00 USD closing value and aligned amounts. English and Spanish source headings cleared sticky navigation.

## 10. Sign in and manage notification delivery, team invitations and settings

- **empty** — Notifications displayed zero unread updates and a preferences action. AI settings described the unconfigured workspace.
- **populated** — Opened Members with two users, inspected the invitation form and found all seven AI destinations at 320px.
- **error** — Invalid custom invitation duration produced inline feedback. Correcting it removed the error.
- **success** — Verified sign-in and saved delivery state. The invitation default was Member for seven days.
- **permission** — Restricted visits to Members, Invitations and AI settings withheld the editing controls.
- **long-content** — The role guidance wrapped above the role checkbox. The seven AI destinations wrapped into multiple rows without page overflow.

## Passing browser cases

Two receivable tests passed in the first run. Thirty more tests passed
serially with zero failures and zero skips. These are the case names
from the Node test output. Use the names as filters in
`frontend/ssr-regression.test.mjs`, `frontend/ssr-regression-clients.test.mjs`
and `frontend/ssr-regression-finance.test.mjs`. Run the receivable tests
separately with the pattern `^SSR receivable journey `.

- SSR receivable journey root
- SSR receivable journey generated-finance
- engagement draft survives session expiry without replaying creation
- engagement draft works without client creation or engagement read access
- engagement draft returns to its filtered list panel once after login
- engagement draft survives panel dismissal until discarded
- SSR customer invitation and booking discovery
- SSR inventory native journey
- SSR inventory sale receipt journey
- SSR inventory purchase consumption and correction journey
- Home opens the selected booking on the schedule
- action queue shows mixed work and returns from a booking with keyboard navigation
- SSR public offering intake journey
- SSR position recognizable sources root
- SSR finance transfer journey root
- SSR expected expense journey root
- SSR payables journey root
- SSR transaction detail keeps drafts and locks interrupted writes
- SSR transaction amount format and lost response
- cash closing preserves account and period root
- SSR obligations cutoff report drill-through and states root
- SSR finance and inventory reports CSV parity root
- SSR comparison recognized results, cash flow and return states root
- SSR stage setup restores only the signed-in actor’s drafts after expiry
- SSR stage setup preserves independent drafts and opens creation in place
- SSR short stage archive alert returns to its trigger (root)
- SSR board moves from a scrolled card (root)
- SSR short stage archive alert returns to its trigger (generated-full)
- SSR board moves from a scrolled card (generated-full)
- SSR settings delivery and invitation expiry
- SSR invitation denial preserves workspace access
- SSR sign-in root
