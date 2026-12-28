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
| 10 | Qualify the release | 1–9 and resulting fixes | Independent reviewers reproduce each changed journey on the final tree. Run focused regressions and the fast gate. Publish evidence and correct the PR record only after all applicable states pass. |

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
