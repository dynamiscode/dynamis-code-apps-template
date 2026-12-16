# DCS-487 browser UX evidence

Tested revision: `ee62389d45ac542ae6e3ac23a9f3421392e2af6d` (integration worktree on `dcs-483-ai-assistant`).
Merged branch revision: `ddae78312d0b52889f832a9fa12a802900c1f821` (`dcs-487-private-conversations`, fast-forwarded).

Environment: disposable synthetic SQLite data; Go backend built from tested revision, built TanStack SSR frontend, and deterministic local fake assistant worker on loopback. AI activation gate was overridden only for this synthetic instance (`AI_ACTIVATION_VERIFIED=true`). No real provider, network, money, credentials, personal data, or session values are present in this evidence.

Special states (unavailable/loading/error) were produced by a local loopback proxy returning synthetic upstream 404, delay, or 500 responses to the real frontend BFF. No application code or page state was modified by scripts.

Automated rendered checks: **67/67 passed**; screenshots/states recorded: **29**.

## States exercised

| Screenshot | Viewport | Role | State | Action | Outcome |
| --- | --- | --- | --- | --- | --- |
| `01-conversations-page2-desktop.png` | 1280x900 | workspace owner (author of seeded rows) | populated / pagination | Opened conversations page 2 with limit 10 | Saw 10 rows and Page 2 of 3; no page overflow |
| `02-search-alpha-desktop.png` | 1280x900 | workspace owner | populated / filtered | Searched title Alpha | Only 2 matching conversations remained and page reset to 1 |
| `03-no-match-desktop.png` | 1280x900 | workspace owner | empty / no-match | Searched a title with no matches | Saw no-match empty state and no rows |
| `04-empty-state-desktop.png` | 1280x900 | workspace admin with no conversations | empty | Opened conversations page as author with zero conversations | Saw "No conversations yet" empty state |
| `05-rename-validation-desktop.png` | 1280x900 | workspace owner | error / validation | Submitted empty title in rename dialog | Inline alert announced 1-80 character validation; dialog stayed open |
| `06-renamed-desktop.png` | 1280x900 | workspace owner | success / renamed | Saved valid renamed title and reloaded | Renamed title persisted; live status announced and focus returned to open link |
| `07-panel-first-draft-desktop.png` | 1280x900 | workspace owner | partial / draft | Opened Archive item 02 from filtered page 2 and typed unsent draft | Desktop side panel opened with preserved list return context and draft |
| `08-drafts-switched-desktop.png` | 1280x900 | workspace owner | partial / multiple drafts | Switched between two conversations and a new conversation using preserved filtered page 2 | Each conversation kept its own unsent draft; none were sent or discarded |
| `09-panel-reopen-desktop.png` | 1280x900 | workspace owner | partial / reopened panel | Closed side panel with keyboard-accessible button and reopened from Ask AI | Same conversation/draft remained after close and reopen; focus returned to toggle |
| `10-active-reopen-desktop.png` | 1280x900 | workspace owner | active / resumed | Reopened conversation with an active run | Existing message and run reconnected without new worker dispatch |
| `11-keyboard-menu-desktop.png` | 1280x900 | workspace owner | keyboard / actions menu | Focused conversation actions trigger and pressed Enter; used arrow keys to move between Rename and Delete | Action menu opened from keyboard with first item focused and arrow-key navigation worked |
| `12-keyboard-validation-focus-desktop.png` | 1280x900 | workspace owner | error / keyboard | Opened rename menu with Enter and submitted empty title with Enter | Focus moved into title input, arrow keys moved menu items, alert received focus |
| `13-delete-inactive-dialog-desktop.png` | 1280x900 | workspace owner | destructive confirmation | Opened Delete dialog for inactive conversation | Dialog named the conversation, explained cancellation behavior and used modal dialog semantics |
| `14-inactive-deleted-desktop.png` | 1280x900 | workspace owner | success / deleted | Confirmed deletion of inactive conversation | Conversation removed immediately with status notice and focus recovered to search |
| `15-delete-active-dialog-desktop.png` | 1280x900 | workspace owner | active / destructive confirmation | Opened Delete dialog for active conversation | Dialog stated active run cancellation must be confirmed before removal |
| `16-deletion-pending-desktop.png` | 1280x900 | workspace owner | pending / deletion_pending | Confirmed deletion while worker cancellation failed | Row stayed visible as Deletion pending with no open action; cancellation requested and status focused |
| `17-retry-deletion-dialog-desktop.png` | 1280x900 | workspace owner | pending / retry | Opened retry dialog after worker cancellation became available | Dialog explained pending reconciliation and offered Retry deletion |
| `18-active-deleted-desktop.png` | 1280x900 | workspace owner | success / reconciled delete | Retried deletion after cancellation confirmed | Conversation removed and audit/status notice confirmed completion |
| `19-long-content-desktop.png` | 1280x900 | workspace owner | long-content | Opened conversation with long repeated message text | Long transcript wrapped without page-level horizontal overflow |
| `20-conversations-narrow.png` | 390x844 | workspace owner | populated / narrow | Opened conversations page at narrow viewport | List reflowed without page overflow; table region scrolls internally ({"client":364,"scroll":364}) |
| `21-conversation-fullscreen-narrow.png` | 390x844 | workspace owner | narrow / full-screen conversation | Opened Stopped conversation in assistant at narrow viewport | Conversation filled the viewport with transcript and composer, no horizontal overflow, draft kept local |
| `22-rename-dialog-narrow.png` | 390x844 | workspace owner | dialog / narrow | Opened rename dialog on narrow viewport | Dialog reflowed within viewport without horizontal overflow |
| `23-owner-no-member-content-desktop.png` | 1280x900 | workspace owner (not author) | permission / no-match | Searched Member private as owner | No rows shown; member private conversation title/content not disclosed |
| `24-owner-conversation-denied-desktop.png` | 1280x900 | workspace owner (not author) | denied / author-only | Attempted to open member conversation id via assistant deep link | Assistant showed unable-to-load error and disclosed no conversation content |
| `25-member-author-view-desktop.png` | 1280x900 | workspace admin author (non-owner) | populated / author | Opened conversations as the author | Author sees their own private conversation only |
| `26-denied-nonmember-desktop.png` | 1280x900 | authenticated instance user with no workspace membership | denied | Navigated directly to workspace conversations URL | Access denied/no workspace state shown; no workspace conversation data rendered |
| `27-unavailable-desktop.png` | 1280x900 | workspace owner | unavailable | Loaded conversations while upstream capability endpoint returned 404 | Unavailable screen explained conversations are unavailable; no crash or stale rows |
| `28-loading-desktop.png` | 1280x900 | workspace owner | loading | Navigated to conversations from the assistant panel while list request was delayed | Pending skeleton with role=status, aria-busy=true and Loading text shown |
| `29-error-desktop.png` | 1280x900 | workspace owner | error / route failure | Loaded conversations while upstream returned 500 | Route error alert explained failure and offered Try again |

## Audit preservation verified in disposable database after delete

- Deleted conversation tombstones: 2 rows with empty title, `deletion_state='deleted'` and `deleted_at` set.
- Conversation content tables (`ai_messages`, `ai_runs`, `ai_run_events`, `ai_action_approvals`) have zero rows for deleted conversations.
- Independent audit events remain: `assistant.run.started` count 4; `assistant.conversation.deleted` outcomes [{'outcome': 'pending', 'n': 1}, {'outcome': 'success', 'n': 2}] (pending cancellation then reconciled success, plus inactive success).
- Rename and delete audit metadata contain only `conversationId`; no conversation title content was written to audit metadata.

## Unresolved

- Feature-wide journey review and release gate DCS-504 remains pending (provider/Temporal deployment, retention, security and representative-user validation outside this ticket).
- This ticket remains private conversation management only; owner no-content and non-author denial states passed as recorded above.

## Checks run

The exact 67 rendered assertions, including keyboard/focus return, draft non-submission and browser-storage absence, overflow checks, author-only denial, unavailable/loading/error recovery, are in `evidence.json` under `checks.items`.
