# AI settings redesign validation

## Scope

Redesigned `Settings → AI assistant` on the `dcs-483-ai-assistant` branch, tested against a disposable SQLite/loopback application with synthetic workspace data and a deterministic fake assistant worker. No real OpenAI, Temporal, PostgreSQL, or external network calls.

- Desktop viewport: 1280x900
- Mobile viewport: 390x844
- Roles exercised: workspace owner (configuration, enable, disable, access, exceptions)
- Browser: Google Chrome via Playwright. Zero page errors, console errors, or HTTP 5xx responses.

## Results

- Overview is the default tab and URL stays clean; all six tabs render: Overview, Connection & models, Access & modes, Budget & usage, Skills, Exceptions.
- Tab state is URL-backed; deep link `?tab=access` reopens Access & modes; tab switches work while configuration is dirty.
- Connection & models: provider is static OpenAI; first-visit key field saves once; saved key renders as Saved + Replace key, Replace key shows the password field and Cancel replace restores the Saved state; Add model dialog saves model, pricing, input limit, and reasoning settings; added model becomes default; model table renders. A saved model with zero input limit or prices shows **Incomplete pricing**, appears in the Overview setup checklist, and keeps Enable/Save-and-enable hidden until completed.
- Budget & usage: workspace/user budgets save; sticky Save changes / Discard changes bar appears while dirty; invalid budget (`abc`) focuses `#ai-workspace-budget`, shows the validation alert, and marks Budget & usage tab with an error badge; usage summary cards and collapsed usage details render; request limits are behind the Advanced request limits disclosure.
- Overview after saving shows setup completion and Enable AI; enabling moves status to Enabled with activation gate open. A separate fresh-stack check confirmed Save and enable saves first and enables only after a successful save.
- Access & modes: role and member rows render in the compact table; search input filters member rows; changing a role grant marks Unsaved changes; Discard changes restores the saved role grant; Save changes persists the grant. Removing a grant requires confirmation, and mode changes preserve existing confirmation dialogs with concise summaries.
- Leaving the page with unsaved configuration opens the Leave with unsaved changes dialog; Stay keeps the draft; blocking applies only to page changes, not tab query changes.
- Skills tab uses a compact skill/guidance/enabled table with the existing Save skills action preserved.
- Exceptions tab shows eligible-action table (empty on production-policy stack), named grants table, Add grant dialog, revoke confirmation, and collapses pending security-review entries behind a count disclosure. The existing exception browser test passes against the updated dialog flow.
- Mobile: access table renders as stacked blocks (`display: block` for table and rows), tab list scrolls horizontally within its container, and document width stays at 390px with no horizontal page overflow.

## Artifacts

- [01-overview-empty.png](https://github.com/dynamiscode/dynamis-code-apps-template/blob/c92d82e8dcfc660fe06e5e1fc5585bfb6a3c6902/ux-evidence/dcs-483-ai-settings-redesign/01-overview-empty.png)
- [02-connection-model.png](https://github.com/dynamiscode/dynamis-code-apps-template/blob/c92d82e8dcfc660fe06e5e1fc5585bfb6a3c6902/ux-evidence/dcs-483-ai-settings-redesign/02-connection-model.png)
- [03-budget-validation.png](https://github.com/dynamiscode/dynamis-code-apps-template/blob/c92d82e8dcfc660fe06e5e1fc5585bfb6a3c6902/ux-evidence/dcs-483-ai-settings-redesign/03-budget-validation.png)
- [04-overview-ready.png](https://github.com/dynamiscode/dynamis-code-apps-template/blob/c92d82e8dcfc660fe06e5e1fc5585bfb6a3c6902/ux-evidence/dcs-483-ai-settings-redesign/04-overview-ready.png)
- [05-access-table.png](https://github.com/dynamiscode/dynamis-code-apps-template/blob/c92d82e8dcfc660fe06e5e1fc5585bfb6a3c6902/ux-evidence/dcs-483-ai-settings-redesign/05-access-table.png)
- [06-skills.png](https://github.com/dynamiscode/dynamis-code-apps-template/blob/c92d82e8dcfc660fe06e5e1fc5585bfb6a3c6902/ux-evidence/dcs-483-ai-settings-redesign/06-skills.png)
- [07-exceptions.png](https://github.com/dynamiscode/dynamis-code-apps-template/blob/c92d82e8dcfc660fe06e5e1fc5585bfb6a3c6902/ux-evidence/dcs-483-ai-settings-redesign/07-exceptions.png)
- [08-access-desktop.png](https://github.com/dynamiscode/dynamis-code-apps-template/blob/c92d82e8dcfc660fe06e5e1fc5585bfb6a3c6902/ux-evidence/dcs-483-ai-settings-redesign/08-access-desktop.png)
- [09-access-mobile.png](https://github.com/dynamiscode/dynamis-code-apps-template/blob/c92d82e8dcfc660fe06e5e1fc5585bfb6a3c6902/ux-evidence/dcs-483-ai-settings-redesign/09-access-mobile.png)

## Limits

- Synthetic stack only; production provider/Temporal/PostgreSQL/backup-restore evidence remains DCS-504.
- Existing DCS-506 full-journey evidence remains for unaffected behavior; this record covers the redesigned settings surfaces and affected controls.
- No independent reviewer or screen-reader/WCAG certification is claimed.
