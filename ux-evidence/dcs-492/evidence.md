# DCS-492 browser UX evidence

Tested branch: `dcs-492-approve-changes` feature commit `c5ef1ffeaaf6baa5cfaf2c63ba2a19c2251ae4b7`
merged with `dcs-483-ai-assistant` tip `08170aff`. The disposable instance
used the real Go UI backend, built TanStack Start SSR frontend, a
deterministic local no-op worker dispatcher only during fixture seeding, and
synthetic data. Approval decisions executed the real clients use case. No real
provider, money, external network call, or real-user activation was used.
`AI_ACTIVATION_VERIFIED=true` was set only in the disposable verification
process; the shipped default gate remains closed.

## Environment and roles

- Backend: `go build ./cmd/server`, SQLite disposable database, synthetic
  encrypted provider credential, no worker URL configured.
- Frontend: `npm run build`, `node .output/server/index.mjs`.
- Owner: `dcs492-owner@example.invalid`, workspace `DCS 492 Approvals`.
- Viewports: 1280×900 desktop and 390×844 narrow.
- Browser: Chromium headless shell via Playwright. Screenshots and captured
  assertions are in `evidence.json`; no credentials or session values were
  recorded. Browser storage contained only router scroll restoration state,
  never conversation or approval content.

## Journeys and states

- Journey: Review and decide assistant-proposed changes
- State: empty | not applicable | The approvals section appears only when a proposal exists; the empty assistant panel is covered by DCS-486.
- State: populated | exercised | Opened a synthetic pending `Update client` card; saw target `Client Synthetic Approve Client (hdsy)`, consequences, state check `Client version 1`, exact arguments and labeled Approve/Reject buttons. | 01-approve-pending-desktop.png
- State: success | exercised | Clicked Approve; card reached `Completed`, focus restored to the card (`LI`, `approval-title-7qms`), and the client record became `Synthetic Approve Client Updated|v2`. | 02-approve-completed-focus-desktop.png
- State: error | exercised | Changed a bound client record externally before approval; stale card became `Replaced — new approval requested`, a fresh pending card showed `expectedVersion: 2`, and only the fresh card completed (`Synthetic Stale Client Updated|v3`). Unknown outcome card showed `Outcome unknown`, no action buttons, and the do-not-retry next step. | 07-stale-replaced-fresh-pending-desktop.png, 08-stale-fresh-approved-desktop.png, 09-unknown-outcome-desktop.png
- State: permission | exercised | Removed `clients:update` while a card was pending; Approve returned denial, card became `Canceled` (`permission_revoked`), target stayed `Synthetic Lost Client|v1`, and restoring the role plus reloading did not revive the card or show buttons. | 11-lost-authority-canceled-desktop.png, 12-lost-restored-no-revival-desktop.png
- State: long-content | exercised | Narrow 390×844 full-screen chat rendered the pending card, exact arguments and buttons with `scrollWidth=390`, panel width `390`, and panel height `844`. | 13-pending-narrow-fullscreen.png

### Additional exercised interactions

- Reconnect: reloaded a pending card; it remained `Waiting for your decision` with the same target and arguments. | 03-reject-pending-desktop.png, 04-reconnect-pending-desktop.png
- Keyboard: tabbed to `Reject: Update client — Client Synthetic Reject Client (62nc)`, pressed Enter, card reached `Rejected`, focus restored to the `LI` card, and the record stayed `Synthetic Reject Client|v1`. | 05-rejected-keyboard-focus-desktop.png
- Unknown retry safety and lost authority are shown above; no unsafe controls remained.

## Checks and findings

- Approval decisions returned `200` with completed/canceled outcomes and did
  not duplicate records on repeat decisions; stale replacement corrected the
  exact `expectedVersion` argument.
- No horizontal overflow at 390px; no private conversation data in local or
  session storage.
- Unresolved: representative-user testing, VoiceOver manual review, and real
  provider/Temporal deployment verification (DCS-504) remain outstanding.
  Screenshots are local worktree evidence artifacts, not PR attachments.
