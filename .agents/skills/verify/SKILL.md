---
name: verify
description: Verify Dynamis Code behavior through the real TanStack frontend and Go backend. Use for browser proof, reproducing a UI failure, or pre-handoff verification.
---

# Verify the app by driving it

1. Identify the user journey, role, expected result, and affected frontend and backend code. Use the focused checks in [the feature map](features/README.md); they do not cover every journey.
2. Start a disposable instance or run the applicable browser gate. `make accessibility-smoke` starts the Go backend and TanStack frontend with an isolated SQLite database, then checks accessibility in English and Spanish. `make webmcp-smoke` checks native WebMCP; `make starter-webmcp-smoke` checks the generated starter. `make browser-regression` runs the SSR browser tests in `internal/ssrtest` for root and generated apps where covered. These gates need Chrome and frontend dependencies.
3. Drive the affected journey in a real browser. Inspect desktop and narrow layouts, keyboard behavior, relevant roles, and failure and recovery states. For meaningful UX changes, follow [UX review](../../../docs/ux-review.md). Do not treat an unrelated passing gate as proof of the journey.
   Browser-drive recipe (vite dev servers, React controlled inputs): clear fields before typing (`fill('')` then `type` once — typing twice appends and yields false invalid-credential errors; assert `value.length` before submit); `goto` may time out on HMR/network-idle — page usually loaded anyway, continue interacting and confirm via `url()`/`text()`; navigate via `evaluate(() => location.href = '...')` when goto stalls; save evidence files with `tab.run(({page}) => page.screenshot({path}))`.
4. Capture the command, revision, viewport, role, actions, resulting state, and relevant server output. Preserve evidence as described in [UX review](../../../docs/ux-review.md#capture-and-retain-evidence). Report unavailable environments or untested behavior as blocked.
5. Stop only processes started for this verification. Keep evidence outside disposable data directories.

For backend-only behavior, run focused package tests and the relevant `verify-*` skill. Historical models in `verification/web` describe the retired Go UI; they are not evidence for TanStack behavior.
