# DCS-491 browser UX evidence

Tested branch: `dcs-491-tools-skills` (working tree on base `98e7904c`). The
disposable instance used a real Go UI backend, the built TanStack Start SSR
frontend, a deterministic fake provider/worker seam, and synthetic data. No
real provider, money, or network call was made. The real-user activation gate
stays closed in the shipped product; `AI_ACTIVATION_VERIFIED` was set only in
this disposable verification run.

## Environment and roles

- Backend: `go build ./cmd/server` and `./cmd/bootstrap-admin`; SQLite
  disposable database; encrypted provider credential key set; deterministic
  local fake worker on `127.0.0.1:18991` (no real provider).
- Frontend: `npm run build` and `node .output/server/index.mjs` on
  `127.0.0.1:18990`.
- Owner (`owner@example.com`, workspace `Alpha`) drove AI setup, assistant tool
  activity, owner skills, stale-save recovery, and narrow layouts.
- Restricted member (`member@example.com`, viewer role with `workspace:read`)
  drove the owner-only settings denial. The member sign-in succeeded and Go
  returned `403` for `GET .../settings/ai` and `.../settings/ai/skills`.
- Viewports: 1280×900 desktop and 390×844 narrow (`isMobile`, `hasTouch`).
- Browser: Chromium headless shell via Playwright. Commands/actions were
  recorded by the drive script; summary checks are in `evidence.json`.

## Journeys and states

- Journey: Ask AI and inspect tool activity
- State: empty | exercised | Opened Ask AI on a workspace with no conversation; saw the private empty-start panel | 01-assistant-empty-desktop.png
- State: populated | exercised | Asked for clients with the authorized read tool; saw `List clients` with Pending then Completed and outcome `Found 1 matching client(s) (1 total).` | 02-tool-pending-desktop.png, 03-tool-completed-desktop.png, 12-tool-pending-narrow.png
- State: success | exercised | Opened Details on demand; saw authorized arguments, result data, and the data-not-instructions note | 04-tool-details-desktop.png, 13-tool-details-narrow.png
- State: error | exercised | Requested an unavailable tool and a provider outcome-unknown run; saw Failed and Unknown labels with honest summaries, not completion claims | 05-tool-failed-desktop.png, 06-tool-unknown-desktop.png
- State: permission | exercised | Restricted member opened owner AI settings and received the workspace-unavailable denial, not settings or conversations | 11-ai-settings-denied-desktop.png
- State: long-content | exercised | Asked for a long answer on the narrow viewport; transcript wrapped with no horizontal page overflow (`scrollWidth=390`, `innerWidth=390`) | 14-long-content-narrow.png

- Journey: Owner manages platform-maintained skills
- State: empty | not applicable | Platform-maintained skills are always listed by the owner settings endpoint; there is no empty catalog state in this slice
- State: populated | exercised | Opened AI settings and saw skill names, purposes, Enabled/Disabled state, and future-call explanation | 07-skills-desktop.png
- State: success | exercised | Disabled `Client overview`, clicked Save skills explicitly, and saw `Skill settings saved.` with revision-backed state | 08-skills-saved-desktop.png
- State: error | exercised | With a second owner tab saving the same settings first, the stale tab retained its choices and showed the stale-settings error after `409` `ai-skills-stale` | 10-skills-stale-error-desktop.png
- State: permission | exercised | The restricted member hit `403` and saw the workspace-unavailable denial | 11-ai-settings-denied-desktop.png
- State: long-content | exercised | Narrow settings page wrapped skill names/purposes/future-call text with no horizontal overflow (`scrollWidth=390`, `innerWidth=390`) | 15-skills-narrow.png
- State: success (keyboard) | exercised | Focused the `Workspace data safeguards` checkbox, pressed Space, and confirmed the Save skills button became enabled from the keyboard | 09-skills-keyboard-focus-desktop.png

## Checks and findings

- Owner settings endpoint returned `200`; member settings/skills endpoints
  returned `403`; stale explicit save returned `409`; worker tool begin/execute
  returned `200` and the completed result came from the real clients use case.
- Activity is inline, compact, status-labelled, and auto-scrolled into view.
  Details load only on demand and render arguments/results as preformatted data,
  never as instructions. No credentials or hidden fields appeared.
- No horizontal overflow on narrow assistant, narrow long content, or narrow
  skills screens.
- Unresolved: representative-user testing and VoiceOver manual review were not
  performed; no real provider or deployment guarantee is claimed. Self-hosted
  browser screenshots are local worktree artifacts, not PR attachment links.
