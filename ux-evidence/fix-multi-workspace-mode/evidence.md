# Multi-workspace mode evidence

- **Tested application revision:** `386f80170d` on branch `fix/multi-workspace-mode`.
- **Captured:** 2026-12-24, disposable loopback stack.
- **Stack:** SQLite database, Go server built from the worktree with `MULTI_WORKSPACE_ENABLED=true`, one bootstrapped owner and one workspace, built TanStack Start SSR frontend. Synthetic data only; no production credentials, personal data, or session values.
- **Viewports:** desktop 1280x900; narrow 390x844.
- **Browser:** Playwright Chromium. No external network calls.

## Actions and outcomes

- Signed in as the synthetic owner and opened `/` with a single workspace. In multi-workspace mode `/` rendered the workspace picker, listed `Evidence`, and exposed the workspace-name form with `Create workspace`; it did not redirect to `/workspaces/1`. Desktop screenshot: [desktop-populated.png](https://github.com/dynamiscode/dynamis-code-apps-template/blob/c92d82e8dcfc660fe06e5e1fc5585bfb6a3c6902/ux-evidence/fix-multi-workspace-mode/desktop-populated.png). Narrow screenshot: [narrow-populated.png](https://github.com/dynamiscode/dynamis-code-apps-template/blob/c92d82e8dcfc660fe06e5e1fc5585bfb6a3c6902/ux-evidence/fix-multi-workspace-mode/narrow-populated.png).
- Opened `/workspaces/1` with a single workspace in multi-workspace mode. The workspace menu was available and showed `Evidence` and `All workspaces`. Screenshot: [desktop-menu.png](https://github.com/dynamiscode/dynamis-code-apps-template/blob/c92d82e8dcfc660fe06e5e1fc5585bfb6a3c6902/ux-evidence/fix-multi-workspace-mode/desktop-menu.png).
- Returned to `/`, entered `Second Studio`, and submitted `Create workspace`. The browser navigated to the created workspace `/workspaces/2`. Screenshot: [desktop-success.png](https://github.com/dynamiscode/dynamis-code-apps-template/blob/c92d82e8dcfc660fe06e5e1fc5585bfb6a3c6902/ux-evidence/fix-multi-workspace-mode/desktop-success.png).
- After creating the second workspace, the narrow picker showed both `Evidence` and `Second Studio` with the creation form, with no horizontal overflow.

## Limits

- The error state uses the existing native required workspace-name validation and was not changed by this PR.
- Permission handling for non-owner creators and long-content workspace names were not re-driven; the change only exposes the existing picker and menu under the existing creation gates and labels.
