# Workspace email settings UX evidence

- Behavior revision: `690da965c6cdc6746336eb9140fdcc8ffe97c884`
- Surface: Workspace → Settings → Email
- Harness: real TanStack frontend and Go backend from `frontend/ssr-regression-harness.mjs`, Playwright Chromium, isolated SQLite fixture.
- Roles: owner and seeded member.
- Viewports: 1280×900 desktop and 390×844 narrow.
- Data: synthetic fixture values only; no real credentials or personal data.

## Review

Journey: Workspace email settings save and stored-credential feedback

- Empty: Selected Resend with no stored key or webhook URL. The form does not show a stored-key notice or a webhook signing secret field. Evidence: `resend-empty-desktop.png`.
- Populated: Seeded synthetic stored Resend settings with a webhook URL and signing secret. The page shows the stored API-key notice, webhook URL, stored-secret notice, and signing-secret field. Evidence: `resend-stored-desktop.png`. Seeded synthetic stored SMTP credentials show the stored-password notice next to the password field. Evidence: `smtp-stored-desktop.png`.
- Error: Saved an invalid SMTP endpoint. The error alert appears above the form and explains that nothing was saved. Evidence: `email-error-desktop.png`.
- Success: Saved SMTP settings against the local fixture endpoint. The confirmation renders directly below “Check and save”, followed by the stored-state notice on reload. Evidence: `email-saved-desktop.png`.
- Permission: Signed in as the seeded member without workspace email access. The route shows “Workspace not available” without exposing the email form. Evidence: `email-permission-desktop.png`.
- Long-content: Opened the stored Resend settings with a long sender name at 390×844. The stored notice and webhook controls remain readable and the page has no horizontal overflow. Evidence: `resend-stored-narrow.png`.

## Checks

- Browser drive completed against the fixture app at behavior revision `690da965c6cdc6746336eb9140fdcc8ffe97c884`.
- `make frontend-test` — passed.
- `make scaffold-preflight-quick` — passed.
- `make scaffold-frontend-check` — passed (build, `tsc --noEmit`, and scaffold frontend syntax check).

## Gaps

- The Resend provider API is not reachable in the disposable fixture, so the populated Resend state used a seeded synthetic row to exercise the rendered stored-credential, webhook URL, and signing-secret presentation. Save and error flows were exercised against the local SMTP fixture.
