---
name: verify
description: Verify Dynamis Code behavior through focused checks or the real TanStack frontend and Go backend. Use for quick verification, reproducing a UI failure, or deep browser evidence for UX-path PRs, releases or requested reviews.
---

# Verify behavior

## Quick verification (default)

1. Identify the user journey, role, expected result, and affected frontend and backend code. Use the focused checks in [the feature map](features/README.md); they do not cover every journey.
2. Run `make fast-check`, `make change-check`, or the package-focused tests the change needs. For backend-only behavior, run focused package tests and the relevant `verify-*` skill. Quick verification does not install Playwright, start disposable servers, or produce rendered UX evidence; the [UX review](../../../docs/design/review.md) gate determines when rendered evidence is required.
3. Report commands, revisions, results, and any blocked or unrun checks. Do not claim a rendered journey or deep UX review passed.

## Deep browser evidence (UX-path PRs, releases or requested reviews)

1. Complete the quick scope step and choose the affected journey and roles from [the feature map](features/README.md).
2. Start a disposable instance or run the applicable browser gate. `make accessibility-smoke` starts the Go backend and TanStack frontend with an isolated SQLite database, then checks accessibility in English and Spanish. `make webmcp-smoke` checks native WebMCP; `make starter-webmcp-smoke` checks the generated starter. `make browser-regression` runs the SSR browser tests in `internal/ssrtest` for root and generated apps where covered. These gates need Chrome and frontend dependencies.
3. Drive the affected journey in a real browser. Inspect desktop and narrow layouts, keyboard behavior, relevant roles, and failure and recovery states. For meaningful UX changes, follow [UX review](../../../docs/design/review.md). Do not treat an unrelated passing gate as proof of the journey.
   Browser-drive recipe (vite dev servers, React controlled inputs): clear fields before typing (`fill('')` then `type` once — typing twice appends and yields false invalid-credential errors; assert `value.length` before submit); `goto` may time out on HMR/network-idle — page usually loaded anyway, continue interacting and confirm via `url()`/`text()`; navigate via `evaluate(() => location.href = '...')` when goto stalls; save evidence files with `tab.run(({page}) => page.screenshot({path}))`.
4. Capture the command, revision, viewport, role, actions, resulting state, and relevant server output. Preserve evidence as described in [UX review](../../../docs/design/review.md#capture-and-retain-evidence). Report unavailable environments or untested behavior as blocked for the deep gate.
5. Stop only processes started for this verification. Keep evidence outside disposable data directories.

Historical models in `verification/web` describe the retired Go UI; they are not evidence for TanStack behavior.
