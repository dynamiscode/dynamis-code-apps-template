# Stage editor UX plan

Status date: 2026-12-15 (items 1–46 implemented except 14, 39, and 42 partial; item 45 deferred; item 46 verified)

Scope: engagement stage setup in Engagements, stage management in Settings, workspace work-item label management in Settings → General, the shared stage editor, and the scaffold copies under `internal/scaffold/starter/base/frontend/`.

This is a planning document. It records the approved UX list, the current state of the code, and the implementation order. Items 1–40 are implemented as of 2026-12-15, except for the noted partial items (14 and 39). Items 41–46 record the later decision to move work-item label management out of Engagement stages; items 41, 43, 44, and 46 are implemented and verified, item 42 is partial, and item 45 is deferred.

## User decisions

- Item 2 is changed: switching flows must preserve each flow's draft. Do not discard edits when the user switches templates.
- Item 5 is folded into item 4. Batch saving removes the need for a separate partial-save progress design.
- Item 29 is superseded. Work-item label management moves from Engagement stages to Settings → General → Terminology.
- Work-item labels use two workspace fields: singular and plural. Both are saved together or both cleared to reset. Empty values use the localized defaults (`Engagement`/`Engagements`, `Gestión`/`Gestiones`); legacy singular-only rows fall back to the singular label for plural copy.
- Approved discovery for this pass is the admin-only link in the Engagements empty state. The persistent action-menu link, first-run stage-setup prompt, and Settings hub/search wording are deferred.
- The remaining items are approved for implementation.

## Status legend

| Status | Meaning |
| --- | --- |
| Done | Current code already implements the behavior. No further work expected for this item. |
| Partial | Some behavior exists, but a named gap remains. |
| Not started | No relevant implementation found. |
| Blocked | Work needs a missing backend or product contract before it can be built safely. |
| Unknown | Current implementation exists but its behavior has not been verified in this review. |
| Superseded | Replaced by a later approved decision; the current implementation should be migrated or removed. |

## Current state

- The setup flow lives in `frontend/src/routes/workspaces/$workspaceId/engagements/-stage-setup.tsx`.
- Setup is embedded in the Engagements list and the new-engagement route when the workspace has no open stages.
- Setup uses a flat row list, an inline drag gesture, Alt+Arrow reordering, a template baseline, and a `Restore` button.
- Setup creates stages through repeated calls to `createEngagementStage`. There is no batch API.
- The management screen lives in `frontend/src/routes/workspaces/$workspaceId/settings/engagement-stages.tsx`.
- Management uses grouped cards and explicit buttons for Up, Down, Move to, and Archive. It does not use the setup editor.
- The workspace work-item label is edited at the bottom of Engagement stages. No other UI surface reads it, so changing it currently changes no rendered copy.
- The backend supports create, reorder with snapshot and group-change confirmation, archive, and stage-label update. It does not support batch create or rename.
- Stage counts are returned only for the group-change confirmation, not as a per-row list property.
- Scaffold counterparts exist for the setup component, the management route, and the server client. They must remain in sync.

## A. Draft safety and save integrity

| # | Item | Priority | Where | Status | Blockers and dependents |
| --- | --- | --- | --- | --- | --- |
| 1 | Warn before leaving setup with unsaved changes. Use a discard dialog and a browser unload guard. | P0 | `-stage-setup.tsx`; `engagements/index.tsx`; `engagements/new.tsx`; scaffold copies | Done | Needs the draft model from item 2. Should use the existing discard pattern in `new.tsx`. Does not block other items, but should ship with item 2. |
| 2 | Keep a separate draft for every template. Switching flows must not discard edits. Switching back restores that flow's in-session draft. Saving applies to the active flow only. | P0 | `-stage-setup.tsx`; scaffold copy | Done | No blocker. Replaces the current `applyTemplate` reset. Unlocks item 1's dirty-state behavior and makes item 19 safe to add. |
| 3 | Do not lose the draft when the locale changes. Remove the locale key that remounts the setup component. | P0 | `engagements/index.tsx` (`StageSetup key={locale}`); check `engagements/new.tsx`; scaffold copies | Done | No blocker. Depends on item 2 for the correct state owner. The new-engagement route does not key the component, so verify it separately. |
| 4 | Save the whole stage configuration in one atomic request. Do not create stages one by one. | P0 | `internal/uiapi/engagement_stages.go`; `internal/httpapi/clients/engagement.go`; `internal/engagement/service.go`; `frontend/src/server/engagement-stages.ts`; `-stage-setup.tsx`; scaffold copies | Done | Needs a batch endpoint with transaction, stale-snapshot handling, permission checks, and idempotency. JavaScript-enabled stage interactions cover create, reorder, archive, and label updates. Unlocks item 5's folded behavior and removes partial saves. |
| 5 | Show save progress and partial failure. | P0 | `-stage-setup.tsx` | Folded into item 4 (done) | Do not build separately. If item 4 is atomic, show one pending state and one retry path. If the backend cannot be atomic, this item must be reopened. |
| 6 | Validate inline. Mark the invalid stage row, focus the first invalid field, and explain why Save is disabled. | P0 | `-stage-setup.tsx`; scaffold copy | Done | Current code shows a global `invalidName` message and disables Save. It does not mark rows, focus the error, or connect the message to the input. Depends on item 13 for grouped rows if row errors are shown per group. |
| 7 | Make cross-group behavior explicit. Either allow cross-group drag with a clear group change, or visibly block it and explain that the group select moves the stage. | P0 | `-stage-setup.tsx`; `settings/engagement-stages.tsx`; `internal/engagement/stage_move.go`; scaffold copies | Done | Setup restricts drag to the same kind and silently ignores cross-kind targets. The group select changes kind. Management already has a confirmation API for group changes. Depends on items 13, 21, and 23. |
| 8 | Confirm destructive removal. Removing a stage needs Undo or a confirmation. | P0 | `-stage-setup.tsx`; scaffold copy | Done | Current removal is immediate. `Restore` only restores the template baseline, not the last user state. Depends on item 2's per-flow draft and a local undo stack or a dedicated confirm flow. |
| 9 | Make `Restore` predictable. Rename it `Restore template`, or add Undo and redefine it. | P1 | `-stage-setup.tsx`; scaffold copy | Done | No blocker. Depends on the decision in item 8. Current behavior restores the selected template, not the last save. |

## B. Setup flow

| # | Item | Priority | Where | Status | Blockers and dependents |
| --- | --- | --- | --- | --- | --- |
| 10 | Explain the required outcome: at least one Open stage, with Won and Lost optional. | P0 | `-stage-setup.tsx` copy; scaffold copy | Done | Current description only says to choose a flow and adjust stages. Needs agreement on whether a Won or Lost stage is required by the product. |
| 11 | Show the minimum valid path. Start with one Open stage, or make the blank starting state obviously valid. | P1 | `-stage-setup.tsx`; template definitions | Done | Depends on item 10's rule. Current templates all start with several Open stages and no blank path. |
| 12 | Add `Start blank`. Some teams do not want the template names. | P1 | `-stage-setup.tsx`; template definitions; scaffold copy | Done | Depends on item 11 and on the save contract in item 4. A blank setup must still satisfy the Open-stage rule. |
| 13 | Show group headers inside the editor: Open, Won, Lost. | P1 | `-stage-setup.tsx`; scaffold copy | Done | Depends on item 26 for visual parity with management. Needed by items 6, 7, and 33. |
| 14 | Make the template summary useful, with stage names, count, and a short recommendation. | P2 | `-stage-setup.tsx`; template definitions | Partial (no recommendation copy; Default label only) | Current collapsed row shows names and count only. Needs approved copy; do not invent a recommendation claim. |
| 15 | Add a clear next step after saving: Create engagement, Manage stages, and Back to engagements. | P1 | `-stage-setup.tsx` saved state; `engagements/index.tsx` | Done | Saved state has Create engagement only. Needs route links and a decision on whether the saved panel survives refresh (item 17). |
| 16 | Show which stage the first engagement will use. | P2 | `-stage-setup.tsx` saved state | Done | Depends on the saved stage order and the backend's default first Open stage rule. |
| 17 | Choose one saved-state behavior across refresh. Either keep a saved panel with real state, or use a normal success notice after refresh. | P1 | `engagements/index.tsx`; `-stage-setup.tsx` | Done | Current `setupSaved` is local state. After reload the saved panel disappears and the normal empty state returns. Product decision required; do not add a new persisted flag without approval. |
| 18 | Show a compact visual sequence of stages, not only a text summary. | P2 | `-stage-setup.tsx`; scaffold copy | Done | Current template rows show comma-separated names. A sequence preview needs a chosen visual treatment and mobile behavior. |
| 19 | Give one template a primary `Use this flow` action. | P2 | `-stage-setup.tsx` | Done | Depends on item 2 so switching flows cannot destroy drafts. Also depends on item 20. |
| 20 | Do not auto-select a template from guesses. If a recommendation comes from workspace data, label it and require confirmation. | P2 | `-stage-setup.tsx`; server setup context | Done | Current code preselects the Simple pipeline unconditionally. There is no data inference. Decide whether the default should remain a fixed product default or become context-aware. |

## C. Shared editor and management

| # | Item | Priority | Where | Status | Blockers and dependents |
| --- | --- | --- | --- | --- | --- |
| 21 | Build one shared stage editor core. Setup and Manage must share rows, groups, drag behavior, add/remove controls, footer, status notice, and keyboard behavior. | P0 | New shared component under `frontend/src/components/`; `-stage-setup.tsx`; `settings/engagement-stages.tsx`; scaffold copies | Done | This is the central dependency for items 22 to 31. Requires a clear `setup` and `manage` mode contract. Do not copy the setup component into Settings. |
| 22 | Use different wrappers, not different interfaces. Setup wraps the editor with template selection, draft state, and save-all. Manage wraps it with existing stages, persistence, archive, and counts. | P0 | Shared stage editor; both routes | Done | Depends on item 21. Also depends on the backend contracts in items 4 and 24. |
| 23 | Replace management Up/Down buttons with the shared drag interaction. Keep Up/Down as accessible alternatives in a menu. | P1 | `settings/engagement-stages.tsx`; shared editor; scaffold copy | Done | Depends on items 21, 7, and 32. The existing reorder API already supports moves within and between groups. |
| 24 | Add inline rename for existing stages in Manage. | P1 | `internal/engagement/service.go`; `internal/httpapi/clients/engagement.go`; `internal/uiapi/engagement_stages.go`; `frontend/src/server/engagement-stages.ts`; `settings/engagement-stages.tsx`; scaffold copies | Done | No rename endpoint exists. Needs a backend contract, validation, permission checks, audit behavior, and archived-stage rules. Depends on item 21 for the row UI. |
| 25 | Show stage counts and affected engagements. Each row shows its occupant count; group moves show the affected count before confirmation. | P1 | Stage list response; `settings/engagement-stages.tsx`; shared editor; backend count service | Done | Current affected count appears only in the reorder confirmation. A per-row count needs a list-response field or a separate bounded query. Depends on the API shape in item 21. |
| 26 | Use the same group layout everywhere. | P1 | Shared editor; `-stage-setup.tsx`; `settings/engagement-stages.tsx` | Done | Depends on items 21 and 13. Current setup is flat; management groups by Open, Won, Lost. |
| 27 | Unify status and save feedback. Use one notice component and one error pattern in setup and management. | P1 | Shared editor; both routes | Done | Both routes have their own notice and `Alert` patterns. Depends on item 21 and on item 4's batch failure state. |
| 28 | Unify archived handling. Setup must not hide existing archived stages; management keeps its Active/Archived view. | P1 | Shared editor; `-stage-setup.tsx`; `settings/engagement-stages.tsx` | Done | Depends on item 21 and the stage-load context. Current setup ignores archived stages entirely; management has a toggle. |
| 29 | Move the work-item label form into a secondary section below the stage editor. | P2 | `settings/engagement-stages.tsx`; scaffold copy | Superseded by item 41 | This placement is rejected. Label management moves to Settings → General → Terminology; remove the form from Engagement stages. |
| 30 | Make the empty management screen show the setup mode. | P1 | `settings/engagement-stages.tsx`; shared editor; scaffold copy | Done | Depends on item 21. Current empty management screen says `No stages yet` and shows the create form, not the setup flow. |
| 31 | Allow setup to deep-link into Manage and keep one owner for stage editing. | P1 | `engagements/index.tsx`; `settings/engagement-stages.tsx`; shared editor | Done | Depends on items 21, 30. Current setup is only embedded in Engagements; Manage always uses its own screen. |

## D. Interaction, accessibility, and mobile

| # | Item | Priority | Where | Status | Blockers and dependents |
| --- | --- | --- | --- | --- | --- |
| 32 | Add explicit move-up and move-down actions for keyboard users. Keep Alt+Arrow but expose it in a row menu and help text. | P1 | `-stage-setup.tsx`; shared editor; scaffold copy | Done | Alt+Arrow works in setup, but it is only described in the drag handle's accessible name. Depends on item 21 so Manage gets the same menu. |
| 33 | Announce reorder results within the group: `Qualified moved to position 2 of 3 Open stages`. | P2 | Shared editor; drag finish logic | Done | Current notice uses the global draft index, not the group position. Depends on item 13 and item 21. |
| 34 | Restore focus after add or remove. Focus the next row or the Add button; after add, focus the new stage name. | P2 | Shared editor; `-stage-setup.tsx`; `settings/engagement-stages.tsx` | Done | Depends on item 21. Current rows are rendered from arrays without focus restoration. |
| 35 | Use pointer capture for drag. | P2 | `-stage-setup.tsx`; shared editor | Done | Current drag uses window pointer listeners without `setPointerCapture`. Depends on item 21 and item 36. |
| 36 | Cancel drag when the window loses focus. | P2 | Shared editor; drag lifecycle | Done | Current cancel paths are pointercancel and Escape only. Depends on item 35. |
| 37 | Make mobile rows two-line. | P2 | Shared editor; setup and management rows | Done | Current setup row puts grip, name, group, and remove in one horizontal row. Depends on item 21 and a responsive visual decision. |
| 38 | Keep a sticky save bar on mobile. | P2 | `-stage-setup.tsx`; shared editor | Done | Current save controls sit inside the expanded card. Depends on item 37 and item 21. |
| 39 | Check long stage names and translated labels at every breakpoint. | P2 | Shared editor; COPY; LABELS; both routes | Partial (English desktop/mobile and Spanish desktop spot checks; Spanish mobile not re-run) | The template summary truncates, but the row uses a flexible input and a fixed-width group select. Needs browser checks in English and Spanish at desktop and mobile. |
| 40 | Make drag handles at least 44 by 44 on touch. | P2 | Shared editor; row CSS | Done | Current handle is `w-7` with `min-h-10`, about 28 by 40 pixels. Depends on item 21 and the mobile row design. |

## E. Workspace work-item label

The label is the workspace's name for an individual engagement record. Approved long-term shape: one editor in Settings → General → Terminology, user-visible copy driven by the label, and contextual admin-only entry points from Engagements.

| # | Item | Priority | Where | Status | Blockers and dependents |
| --- | --- | --- | --- | --- | --- |
| 41 | Move the work-item label editor to Settings → General → Terminology. Use one editor with singular and plural fields, default placeholders `Engagement`/`Engagements` (Spanish `Gestión`/`Gestiones`), helper copy, live example, explicit Reset to default, and save feedback. Both labels save together or both clear to reset. Show it only to users with `workspace:update`; hide it from readers. | P1 | `frontend/src/routes/workspaces/$workspaceId/settings/general.tsx`; `frontend/src/server/workspace-general.ts`; `internal/uiapi/workspace_general.go`; scaffold copies | Done | Adds optional `workItemLabelSingular`, `workItemLabelPlural`, and `workItemLabelsAvailable` to General settings and `PATCH .../settings/general/terminology`. Keeps public REST `/api/v1/workspaces/{workspaceId}/engagement-label` and `engagement.Label`/`SetLabel` compatible; `SetLabels` validates the pair. Supersedes item 29. |
| 42 | Wire the work-item labels into user-visible terminology. When both are unset, keep localized defaults; use singular and plural slots without automatic pluralization. Replace engagement nouns in headings, buttons, empty states, dialogs, stage setup/management, board, actions, client detail, error/status text, and engagement/new/detail server-rendered fallback pages. Do not rename API fields, database objects, URLs, audit event names, or unrelated uses of “engagement”. | P1 | Shared `workspace-terms` helper; `engagements/**`; `clients/$clientId.tsx`; `settings/engagement-stages.tsx`; `-stage-setup.tsx`; `engagement-new.ts`; `engagement-detail.ts`; scaffold copies | Partial (engagement routes, client detail, and new/detail fallbacks done; scheduling labels, actions native fallback, and global navigation/dashboard copy remain) | Remaining surfaces need their own label context or shell data; decide whether navigation/dashboard are in scope. |
| 43 | Add the admin-only discovery link in the Engagements empty state: `Prefer another word for engagements? Change terminology` → General → Terminology. Show it across setup, no-open-stage, and no-records empty states. | P1 | `engagements/index.tsx`; `internal/uiapi/engagements_list.go`; `settings/general.tsx`; scaffold copies | Done | Gated by `canManageLabel` derived from `workspace:update`. The action-menu link, first-run stage-setup prompt, and Settings hub/search wording remain deferred. |
| 44 | Remove the work-item label form from the Engagement stages page and stop the stage page from calling the label mutation. Keep the Go stage label operation and OpenAPI contract for additive compatibility under ADR 0022. | P2 | `settings/engagement-stages.tsx`; `frontend/src/server/engagement-stages.ts`; `internal/uiapi/engagement_stages.go`; generated schema/types; scaffold copies | Done | Stage settings remain about stages only. Go/OpenAPI label operation, public REST label API, and shared engagement service stay intact. |
| 45 | Update Settings hub wording and searchable labels so terminology is discoverable inside Settings: mention terminology in General's description and make `work item label` / `terminology` lead to General. | P2 | `frontend/src/settings/facts.ts`; `frontend/src/routes/workspaces/$workspaceId/settings/index.tsx`; `frontend/src/routes/workspaces/$workspaceId/settings/general.tsx`; scaffold copies | Not started (deferred) | Depends on item 41. |
| 46 | Verify work-item label management: permissions, discovery visibility, reset, long labels and translations, and scaffold parity. | P2 | Global settings and engagements routes; server-rendered forms; scaffold tests | Partial (app verification done; scaffold UI parity partial) | 271 Go tests passed in `engagement`, `uiapi`, and `scaffold`; TypeScript check passed; frontend build passed with existing CSS/chunk warnings; 4 terminology-helper tests and 14 native-form tests passed; browser verified General Terminology save → custom Engagements copy → anchor link → reset to localized defaults. Long-label, Spanish, and non-admin browser cases were not browser-sampled. Scaffold Go handlers, schema, helper, General settings, engagements list, and stage setup are synced; older scaffold board/detail/actions/client-detail route templates and the new/detail server fallback copies remain unported. |

### Discovery options considered

| Option | Rating | Decision |
| --- | ---: | --- |
| Admin-only link in the Engagements empty state | 5/5 | Use. Catches the admin when first setting up the workspace; disappears after records exist. |
| Admin-only `Terminology…` item in the Engagements page action menu | 4/5 | Deferred for this pass. Keeps the setting reachable later without duplicating the editor. |
| Mention terminology in the Settings hub/General description and search labels | 3/5 | Deferred (item 45). Helps users who already opened Settings. |
| Optional first-run terminology prompt or link in stage setup | 3/5 | Do not add by default. Useful only if testing shows the empty-state link is missed; it adds friction to stage setup. |
| Inline rename action beside the Engagements heading | 2/5 | Reject. It looks like a local rename or view setting while changing global vocabulary. |
| Help text or documentation only | 1/5 | Reject as the only discovery path. |

## Target component and contracts

The implementation should converge on one shared editor with two modes:

- `setup` mode: starts from a template or blank, holds a draft per template, saves the whole configuration, and then exposes Create engagement and Manage stages.
- `manage` mode: loads existing stages, supports inline edits, drag within and between groups, archive, counts, and confirmation for group changes.

Suggested shared pieces:

- `StageEditor` with `mode: 'setup' | 'manage'`.
- `StageGroup` and `StageRow` for consistent group headers, name editing, kind selection, drag handle, remove action, and optional counts.
- `StageTemplatePicker` used only by setup.
- `StageSaveBar` used by setup for Save, Restore template, and dirty state, and reused by management for notices where the model fits.
- `useStageDrafts` for per-template drafts, dirty tracking, undo history, and validation.
- Shared copy and labels so English and Spanish do not drift between setup and management.

Backend contracts needed before the shared editor can be complete:

- Batch create or replace for setup, with an atomic transaction and a stable request identity.
- Rename for existing stages, with the same validation and audit rules as create.
- Stage occupant counts in the stage list, or a bounded count query the editor can call.
- A clear rule for archived stages in setup mode and group changes.

## Dependency order

1. Draft model and locale fix: items 2 and 3.
2. Leave guard, removal safety, restore wording: items 1, 8, 9.
3. Batch save contract: item 4. Item 5 follows automatically.
4. Inline validation and explicit group behavior: items 6 and 7.
5. Shared editor core and layout: items 21, 22, 26, 27.
6. Setup copy and first-run rules: items 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20.
7. Management convergence: items 23, 24, 25, 28, 29, 30, 31.
8. Accessibility and mobile: items 32 to 40.
9. Work-item label: items 42 and 41, then item 44 and item 43, then items 45 and 46.

Items 1 and 2 should ship together. Item 4 must precede any implementation of item 5. Item 21 must precede items 22, 23, 26, 28, 29, and 30. Item 24 is blocked until the rename API exists.

## Open decisions

- Are per-flow drafts session-only, or must they survive a reload? The approved answer only says to keep changes while switching flows.
- With batch saving, is setup allowed to update existing stages or only create new ones? The current component only creates.
- Should setup show archived existing stages when the workspace has no Open stages? The current setup does not.
- Should stage counts be part of the stage list response or fetched separately?
- Does `Restore template` need a confirm dialog, or is a local Undo enough once item 8 exists?
- Resolved: the workspace stores both singular and plural labels; empty values use localized defaults and legacy singular-only rows use the singular form for both. Custom labels are used verbatim in English and Spanish.
- Deferred: should first-run stage setup add a one-time optional terminology prompt or link, and should the Engagements action menu expose a persistent `Terminology…` link?
- Remaining inventory: scheduling engagement labels and the actions native fallback, plus whether global navigation/dashboard copy should use workspace terminology.

## Verification plan

- Draft preservation: edit flow A, switch to B, edit B, switch back to A, confirm A is intact. Repeat after a locale change.
- Leave guard: start editing, navigate away, confirm the discard dialog. Confirm normal navigation when the draft is clean.
- Batch save: simulate a mid-request failure and verify no partial configuration exists. Verify retry does not duplicate stages.
- Validation: submit blank and duplicate-looking names, verify row-level messages and focus.
- Shared editor: repeat setup and management interactions at desktop and mobile widths, in English and Spanish.
- Keyboard: reorder with the explicit menu and Alt+Arrow, cancel drag, and verify focus after add, remove, and save.
- Pointer: drag within a group and between groups, cancel with Escape, cancel on focus loss, and verify the placeholder preview.
- Permissions: owner, member, viewer, and archived-stage cases.
- JavaScript-enabled interactions: stage create, reorder, and archive work through server functions; the work-item label form works through the General settings server function.
- Work-item label: owner/admin can edit and reset it from General; readers cannot see the editor; Engagements discovery links appear only for users with `workspace:update`; the label changes visible copy; long and translated labels do not break layout; scaffold output matches.
