# UI validation: assistant panel and shared selects

## Revision and environment

- Tested production UI commit: `42c406bdb0b456d489456ca32316bcbb31848cb3`.
- Final PR head includes this evidence directory only; rendered application code is unchanged.
- Disposable loopback stack at the current frontend build: SQLite database, seeded owner plus two custom-role members, one synthetic client, deterministic fake assistant worker. No real OpenAI, Temporal, PostgreSQL, or external network calls.
- Viewports: desktop 1280x900, mobile 390x844.
- Browser: Google Chrome via Playwright. Zero page errors, console errors, or HTTP 5xx responses.

## Actions and outcomes

- Owner AI settings (`/workspaces/1/settings/ai`): opened shared `Provider` select and chose OpenAI; added model `gpt-approved`; opened shared `Default model` select and chose `gpt-approved`; saved and enabled AI. Screenshot: [01-owner-ai-settings.jpg](https://github.com/dynamiscode/dynamis-code-apps-template/blob/c92d82e8dcfc660fe06e5e1fc5585bfb6a3c6902/ux-evidence/dcs-483-ui-validation/01-owner-ai-settings.jpg).
- Owner exceptions: opened shared member grant select and observed seeded member options; action select was disabled as expected because no catalog action is approved for production exceptions. Screenshot: [02-owner-exceptions-selects.jpg](https://github.com/dynamiscode/dynamis-code-apps-template/blob/c92d82e8dcfc660fe06e5e1fc5585bfb6a3c6902/ux-evidence/dcs-483-ui-validation/02-owner-exceptions-selects.jpg).
- Assistant desktop panel: opened on Clients with member role. Geometry: `position: fixed`, `x=896`, `y=56`, `width=384`, `height=844`, bottom `900`; content wrapper reserved `384px`; transcript had `overflow-y: auto`. Mode select opened and listed Require approval, Auto, Unrestricted. Sent a message and received the fake worker response. Forced body height and scrolled to `scrollY=500`: panel stayed at the same geometry. Screenshot: [04-assistant-panel-desktop.jpg](https://github.com/dynamiscode/dynamis-code-apps-template/blob/c92d82e8dcfc660fe06e5e1fc5585bfb6a3c6902/ux-evidence/dcs-483-ui-validation/04-assistant-panel-desktop.jpg).
- Assistant mobile panel: opened on Clients at 390x844. Geometry: `x=0`, `y=0`, `width=390`, `height=844`. Screenshot: [09-assistant-panel-mobile.jpg](https://github.com/dynamiscode/dynamis-code-apps-template/blob/c92d82e8dcfc660fe06e5e1fc5585bfb6a3c6902/ux-evidence/dcs-483-ui-validation/09-assistant-panel-mobile.jpg).
- Account AI preferences (`/account/ai`): opened shared model select, chose `gpt-approved`, and saved. Screenshot: [05-account-ai-preferences.jpg](https://github.com/dynamiscode/dynamis-code-apps-template/blob/c92d82e8dcfc660fe06e5e1fc5585bfb6a3c6902/ux-evidence/dcs-483-ui-validation/05-account-ai-preferences.jpg).
- Conversations: page-size shared select showed `10`, `20`, `50`, `100` options with `20` selected. Screenshot: [06-conversations-limit.jpg](https://github.com/dynamiscode/dynamis-code-apps-template/blob/c92d82e8dcfc660fe06e5e1fc5585bfb6a3c6902/ux-evidence/dcs-483-ui-validation/06-conversations-limit.jpg).
- Engagement board filter: opened shared kind select and chose `Won`; filter draft updated. Screenshot: [03-engagement-board-filter.jpg](https://github.com/dynamiscode/dynamis-code-apps-template/blob/c92d82e8dcfc660fe06e5e1fc5585bfb6a3c6902/ux-evidence/dcs-483-ui-validation/03-engagement-board-filter.jpg).
- Engagement action queue filter: opened shared due-status select and observed options including `Overdue`; chose `Overdue`. Screenshot: [07-engagement-actions-filter.jpg](https://github.com/dynamiscode/dynamis-code-apps-template/blob/c92d82e8dcfc660fe06e5e1fc5585bfb6a3c6902/ux-evidence/dcs-483-ui-validation/07-engagement-actions-filter.jpg).
- Members filter: added a condition; shared field select listed Email and Role. Screenshot: [08-members-filter.jpg](https://github.com/dynamiscode/dynamis-code-apps-template/blob/c92d82e8dcfc660fe06e5e1fc5585bfb6a3c6902/ux-evidence/dcs-483-ui-validation/08-members-filter.jpg).

Machine-readable transcript: [results.json](results.json).

## Limits

- Focused re-drive of the changed panel, selectors, and AI configuration surfaces; the complete 139-check DCS-506 journey evidence remains in `ux-evidence/dcs-506/` for unaffected behavior.
- Production exception action remains disabled pending security-owner approval; no exception grant was saved with a real action.
- No independent reviewer, real screen reader audit, or deployed provider/Temporal/PostgreSQL verification is claimed here; DCS-504 remains the release gate.
