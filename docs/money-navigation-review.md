# Money navigation review

Synthetic Table fixture, integrated application at `c66c97c1`. The follow-up
changes the isolated test's locale mock and adds these review artifacts.

| Action | Observation | Evidence |
| --- | --- | --- |
| Enter Money as owner, 1200 × 766 | Overview shows USD 5,130.00, separate income and expenses, Reports and Excel. | [Overview](https://github.com/dynamiscode/dynamis-code-apps-template/blob/c92d82e8dcfc660fe06e5e1fc5585bfb6a3c6902/docs/evidence/money/money-summary-c66.png) |
| Open Cards | Empty panel offers the full list. Closing it restores focus to Cards. | [Empty](https://github.com/dynamiscode/dynamis-code-apps-template/blob/c92d82e8dcfc660fe06e5e1fc5585bfb6a3c6902/docs/evidence/money/money-empty-c66.png) |
| Open Accounts at 360 × 780 | USD 4,930.00 and USD 200.00 reconcile to the overview balance. | [Accounts](https://github.com/dynamiscode/dynamis-code-apps-template/blob/c92d82e8dcfc660fe06e5e1fc5585bfb6a3c6902/docs/evidence/money/money-account-c66.png) |
| Reverse the date range on mobile | Both dates remain visible. An alert explains the required order below the buttons. | [Range](https://github.com/dynamiscode/dynamis-code-apps-template/blob/c92d82e8dcfc660fe06e5e1fc5585bfb6a3c6902/docs/evidence/money/money-range-c66.png) |
| Scroll a populated transaction history on mobile | The active section remains visible and amounts align with their records. | [Transactions](https://github.com/dynamiscode/dynamis-code-apps-template/blob/c92d82e8dcfc660fe06e5e1fc5585bfb6a3c6902/docs/evidence/money/money-rows-c66.png) |
| Open the overview directly as restricted member | No balances, record action or transaction link. The empty heading needs an access explanation. | [Restricted](https://github.com/dynamiscode/dynamis-code-apps-template/blob/c92d82e8dcfc660fe06e5e1fc5585bfb6a3c6902/docs/evidence/money/money-access-c66.png) |

The checks above cover discovery and reading. They do not certify every
posting, export, permission combination or other workspace screen.
