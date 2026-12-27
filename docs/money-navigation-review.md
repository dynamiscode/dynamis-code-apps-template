# Money navigation review

Synthetic Table fixture, integrated application at `c66c97c1`. The follow-up
changes the isolated test's locale mock and adds these review artifacts.

| Action | Observation | Evidence |
| --- | --- | --- |
| Enter Money as owner, 1200 × 766 | Overview shows USD 5,130.00, separate income and expenses, Reports and Excel. | [Overview](evidence/money/money-summary-c66.png) |
| Open Cards | Empty panel offers the full list. Closing it restores focus to Cards. | [Empty](evidence/money/money-empty-c66.png) |
| Open Accounts at 360 × 780 | USD 4,930.00 and USD 200.00 reconcile to the overview balance. | [Accounts](evidence/money/money-account-c66.png) |
| Reverse the date range on mobile | Both dates remain visible. An alert explains the required order below the buttons. | [Range](evidence/money/money-range-c66.png) |
| Scroll a populated transaction history on mobile | The active section remains visible and amounts align with their records. | [Transactions](evidence/money/money-rows-c66.png) |
| Open the overview directly as restricted member | No balances, record action or transaction link. The empty heading needs an access explanation. | [Restricted](evidence/money/money-access-c66.png) |

The checks above cover discovery and reading. They do not certify every
posting, export, permission combination or other workspace screen.

## Recording against an existing balance

Synthetic Table fixture at `754603fb`. Compared the [previous menu](evidence/money/money-before-ma.png)
with the [owner dialog](evidence/money/ma-desktop.png) at 1200 × 766.
Escape returned focus to Record. Searching [cuota](evidence/money/ma-search.png)
found Repay a loan. The [restricted member](evidence/money/ma-access.png)
had no Record button.

At 360 × 780 the [expanded sheet](evidence/money/ma-mobile.png) scrolled to
the last action with keyboard focus. Pay a bill opened [outstanding bills](evidence/money/ma-bills.png)
and Repay a loan opened [debts](evidence/money/ma-debts.png). Collect a
payment selected [receivables](evidence/money/ma-collections.png) on desktop.
These lists were empty, so the review stopped before payment entry.
