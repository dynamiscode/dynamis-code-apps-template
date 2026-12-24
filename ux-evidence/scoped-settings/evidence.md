# Scoped settings UX evidence

- Behavior revision: PR head commit containing this evidence directory
- Surface: Workspace → Settings landing, Clients / Transactions / Finance scope hubs, Client follow-ups page, and the Clients feature header settings link
- Harness: generated starter app (`Core,Identity,Agent,Files,Clients,Catalog,Transactions,Finance,GroupSessions,AI`) with local SQLite backend, generated settings manifest, TanStack frontend, and Playwright Chromium
- Roles: bootstrap owner and seeded member (`workspace:read` only)
- Viewport: 1280×900 desktop
- Data: synthetic local-only fixture data; no real credentials or personal data

## Review

Journey: Workspace settings scopes and feature settings links

- Empty: Seeded member with only `workspace:read` opened `/workspaces/1/settings/clients`. The hub rendered the empty state “No client settings are available with your current permissions.” Evidence: `clients-hub-member-denied.png`.
- Populated: Owner opened `/workspaces/1/settings`. The landing showed Clients, Transactions, Finance, and Files feature scopes with their pages. Clients, Transactions, and Finance hubs rendered their tabs; Client follow-ups rendered its form content. Evidence: `settings-landing-owner.png`, `clients-hub-owner.png`, `transactions-hub-owner.png`, `finance-hub-owner.png`, `client-followups-owner.png`.
- Error: Not applicable. Scope hubs and the landing are navigation surfaces; no new validation, request submission, or save error flow was added.
- Success: Owner opened `/workspaces/1/clients`, saw the Clients settings link in the page header, clicked it, and navigated to `/workspaces/1/settings/clients`. Evidence: `clients-feature-link-owner.png`, `clients-hub-via-feature-link.png`.
- Permission: Seeded member signed in and opened `/workspaces/1/settings`. Only permitted admin scopes remained visible (General and API tokens); feature scopes and their links were hidden. Evidence: `settings-landing-member.png`.
- Long-content: Not applicable. This change adds short static scope and page labels only; no long-content input or layout was introduced.

## Checks

- `make scaffold-smoke` — passed after merging `origin/main`.
- Focused post-merge verification: settings manifest check, generator tests, settings/parity tests, generated-parity check/tests, repository reference check, frontend `tsc --noEmit`, and `go test ./internal/uiapi ./internal/scaffold ./internal/appmodules/root/...` — passed.
- Browser drive completed against the generated starter app with the generated settings manifest.

## Gaps

- Follow-up form save and error paths were not re-exercised in this review; the page render and authorization gate were verified.
- Narrow viewport layout was not re-captured; the moved pages retain their existing responsive layouts.
