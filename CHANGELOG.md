# Changelog

## Unreleased

## 0.4.0 - 2026-12-31

### Features

- publish a reviewed week of shifts in one save (#890) (beea5e3)
- review and change role assignments from Members and Roles (#886) (3681b16)

### Fixes

- route managed invitations through workspace email settings (#895) (657866f)

## 0.3.3 - 2026-12-30

Supersedes unpublished v0.3.2.

### Features

- preserve list context and simplify crowded workspace screens (#888) (1eb5f0b)
- validate transformation evidence for new Hunt PRs (#882) (5f1d53f)
- inspect a board card without losing a pending move (#870) (bc09d86)
- improve workspace navigation, task discovery and scoped return paths (#810) (58cb655)
- separate existing payments from new transactions in Money (#807) (1113ef5)
- simplify money navigation and contextual workflows (#806) (89c1bdd)
- make settings capability-owned and scoped (#802) (d34edbd)

### Fixes

- name the security link and shorten Help updates (#887) (2839725)
- make the next engagement action accurate and clickable (#889) (0dde4f8)
- refresh transfer destinations without losing the draft (#880) (a64d557)
- keep the retry form open while checking a receivable (#861) (9e4d957)
- apply measured PostgreSQL package weights (#884) (955a9b6)
- run required security checks for merge groups (#883) (c8b7762)
- let editors choose authorized agreement files by name (#873) (a142577)
- identify supplier bills by document number (#862) (003a74f)
- keep the action queue through sign-in and resolution (#871) (c0525a7)
- return to filtered history when closing a thread (#876) (4abe9c1)
- return to the original cash closing from a ledger report (#881) (8359cd8)
- retain invitation submissions during email checks (#879) (7cfde5a)
- keep the first payment method submission during validation (#878) (bc09c16)
- save expense categories on the first submit during validation (#877) (577cd39)
- check expense categories before bill conversion (#875) (5995e69)
- preserve reading position while the app loads (#874) (f2a0179)
- retain the filtered queue when paging activity (#872) (6d1c0dc)
- return to the filtered action queue after sign-in (#869) (2ad4c80)
- open the named engagement or its client from a booking (#868) (0344c31)
- keep the selected timeline entry through sign-in (#867) (487657d)
- preserve reservation reviews during client and session lookups (#866) (4b2d27c)
- identify clients in queues and resolution confirmation (#865) (64d9e3e)
- keep filtered selections and restore generated version history (#864) (4378a57)
- return to repayment with the saved movement selected (#863) (c7c95d3)
- prevent partial attachments from selected records (#860) (aa25fd6)
- show the client name and preserve search through receivable reminders (#859) (8bd7000)
- preserve directory search when leaving Compose (#858) (793b93e)
- preserve directory filters through email history and preferences (#857) (1eeb7f2)
- open the submitted client from email after sign-in (#856) (9002021)
- keep unread actions stable while the inbox loads (#855) (bef58d8)
- open intake clients and restore the unread inbox on return (#854) (d8ca8ce)
- preserve the bill draft when comparing possible duplicates (#853) (7b15219)
- keep unsaved entries during client lookups (#852) (0683ee5)
- preserve partially saved preferences and report locale errors (#841) (4a08363)
- keep failed read actions on the right notification (#851) (869bc63)
- guard pagination, invitation iteration and unknown ID types (#832) (395dae2)
- recover failed settings actions and render user content literally (#839) (8eb7422)
- preserve Gemini call IDs and guard email outcome events (#828) (a1cc838)
- preserve retention cutoff and replay timestamps (#829) (c69f3a9)
- package the frontend settings generator and run starter tests (#830) (fab4cf4)
- bound payments report reads after authorization (#831) (39f93f0)
- align reminder recovery and repayment confirmation (#833) (0677807)
- preserve run state across stale dispatch and health failures (#834) (ae612a1)
- enforce historical lot capacity and return purchase account (#835) (c86d4b3)
- match mounted routes and decode SCIM strings (#836) (bfa4fed)
- validate formatting of staged Go blobs (#827) (138c308)
- keep identity reads, revision state and audit targets consistent (#837) (29b628c)
- protect generated deployments and expire stale worker delegations (#838) (6df856f)
- preserve file stream socket deadlines through middleware (#840) (8b43e61)
- simplify workspace screens and recover missing records (#816) (dbe5329)
- run CodeQL on every pull request (#805) (e3b632b)
- add server-backed column selectors and sticky layout (#804) (c16a6d8)
- stop dependabot bumps from failing UX and policy gates (#803) (b23b0d5)
- keep multi-workspace mode usable with one workspace (#796) (6b7b67a)
- clarify workspace email settings state (#795) (965a33c)
- speed login and stream workspace home loading (#794) (6202a70)
- generate memory limiter secret when unset (#791) (c85cf52)
- reject out-of-order template migrations (#790) (6b4d194)

## 0.3.2 - 2026-12-30

Supersedes unpublished v0.3.1.

### Features

- preserve list context and simplify crowded workspace screens (#888) (1eb5f0b)
- validate transformation evidence for new Hunt PRs (#882) (5f1d53f)
- inspect a board card without losing a pending move (#870) (bc09d86)
- improve workspace navigation, task discovery and scoped return paths (#810) (58cb655)
- separate existing payments from new transactions in Money (#807) (1113ef5)
- simplify money navigation and contextual workflows (#806) (89c1bdd)
- make settings capability-owned and scoped (#802) (d34edbd)

### Fixes

- name the security link and shorten Help updates (#887) (2839725)
- make the next engagement action accurate and clickable (#889) (0dde4f8)
- refresh transfer destinations without losing the draft (#880) (a64d557)
- keep the retry form open while checking a receivable (#861) (9e4d957)
- apply measured PostgreSQL package weights (#884) (955a9b6)
- run required security checks for merge groups (#883) (c8b7762)
- let editors choose authorized agreement files by name (#873) (a142577)
- identify supplier bills by document number (#862) (003a74f)
- keep the action queue through sign-in and resolution (#871) (c0525a7)
- return to filtered history when closing a thread (#876) (4abe9c1)
- return to the original cash closing from a ledger report (#881) (8359cd8)
- retain invitation submissions during email checks (#879) (7cfde5a)
- keep the first payment method submission during validation (#878) (bc09c16)
- save expense categories on the first submit during validation (#877) (577cd39)
- check expense categories before bill conversion (#875) (5995e69)
- preserve reading position while the app loads (#874) (f2a0179)
- retain the filtered queue when paging activity (#872) (6d1c0dc)
- return to the filtered action queue after sign-in (#869) (2ad4c80)
- open the named engagement or its client from a booking (#868) (0344c31)
- keep the selected timeline entry through sign-in (#867) (487657d)
- preserve reservation reviews during client and session lookups (#866) (4b2d27c)
- identify clients in queues and resolution confirmation (#865) (64d9e3e)
- keep filtered selections and restore generated version history (#864) (4378a57)
- return to repayment with the saved movement selected (#863) (c7c95d3)
- prevent partial attachments from selected records (#860) (aa25fd6)
- show the client name and preserve search through receivable reminders (#859) (8bd7000)
- preserve directory search when leaving Compose (#858) (793b93e)
- preserve directory filters through email history and preferences (#857) (1eeb7f2)
- open the submitted client from email after sign-in (#856) (9002021)
- keep unread actions stable while the inbox loads (#855) (bef58d8)
- open intake clients and restore the unread inbox on return (#854) (d8ca8ce)
- preserve the bill draft when comparing possible duplicates (#853) (7b15219)
- keep unsaved entries during client lookups (#852) (0683ee5)
- preserve partially saved preferences and report locale errors (#841) (4a08363)
- keep failed read actions on the right notification (#851) (869bc63)
- guard pagination, invitation iteration and unknown ID types (#832) (395dae2)
- recover failed settings actions and render user content literally (#839) (8eb7422)
- preserve Gemini call IDs and guard email outcome events (#828) (a1cc838)
- preserve retention cutoff and replay timestamps (#829) (c69f3a9)
- package the frontend settings generator and run starter tests (#830) (fab4cf4)
- bound payments report reads after authorization (#831) (39f93f0)
- align reminder recovery and repayment confirmation (#833) (0677807)
- preserve run state across stale dispatch and health failures (#834) (ae612a1)
- enforce historical lot capacity and return purchase account (#835) (c86d4b3)
- match mounted routes and decode SCIM strings (#836) (bfa4fed)
- validate formatting of staged Go blobs (#827) (138c308)
- keep identity reads, revision state and audit targets consistent (#837) (29b628c)
- protect generated deployments and expire stale worker delegations (#838) (6df856f)
- preserve file stream socket deadlines through middleware (#840) (8b43e61)
- simplify workspace screens and recover missing records (#816) (dbe5329)
- run CodeQL on every pull request (#805) (e3b632b)
- add server-backed column selectors and sticky layout (#804) (c16a6d8)
- stop dependabot bumps from failing UX and policy gates (#803) (b23b0d5)
- keep multi-workspace mode usable with one workspace (#796) (6b7b67a)
- clarify workspace email settings state (#795) (965a33c)
- speed login and stream workspace home loading (#794) (6202a70)
- generate memory limiter secret when unset (#791) (c85cf52)
- reject out-of-order template migrations (#790) (6b4d194)

## 0.3.1 - 2026-12-30

Supersedes unpublished v0.3.0.

### Features

- validate transformation evidence for new Hunt PRs (#882) (5f1d53f)
- inspect a board card without losing a pending move (#870) (bc09d86)
- improve workspace navigation, task discovery and scoped return paths (#810) (58cb655)
- separate existing payments from new transactions in Money (#807) (1113ef5)
- simplify money navigation and contextual workflows (#806) (89c1bdd)
- make settings capability-owned and scoped (#802) (d34edbd)

### Fixes

- let editors choose authorized agreement files by name (#873) (a142577)
- identify supplier bills by document number (#862) (003a74f)
- keep the action queue through sign-in and resolution (#871) (c0525a7)
- return to filtered history when closing a thread (#876) (4abe9c1)
- return to the original cash closing from a ledger report (#881) (8359cd8)
- retain invitation submissions during email checks (#879) (7cfde5a)
- keep the first payment method submission during validation (#878) (bc09c16)
- save expense categories on the first submit during validation (#877) (577cd39)
- check expense categories before bill conversion (#875) (5995e69)
- preserve reading position while the app loads (#874) (f2a0179)
- retain the filtered queue when paging activity (#872) (6d1c0dc)
- return to the filtered action queue after sign-in (#869) (2ad4c80)
- open the named engagement or its client from a booking (#868) (0344c31)
- keep the selected timeline entry through sign-in (#867) (487657d)
- preserve reservation reviews during client and session lookups (#866) (4b2d27c)
- identify clients in queues and resolution confirmation (#865) (64d9e3e)
- keep filtered selections and restore generated version history (#864) (4378a57)
- return to repayment with the saved movement selected (#863) (c7c95d3)
- prevent partial attachments from selected records (#860) (aa25fd6)
- show the client name and preserve search through receivable reminders (#859) (8bd7000)
- preserve directory search when leaving Compose (#858) (793b93e)
- preserve directory filters through email history and preferences (#857) (1eeb7f2)
- open the submitted client from email after sign-in (#856) (9002021)
- keep unread actions stable while the inbox loads (#855) (bef58d8)
- open intake clients and restore the unread inbox on return (#854) (d8ca8ce)
- preserve the bill draft when comparing possible duplicates (#853) (7b15219)
- keep unsaved entries during client lookups (#852) (0683ee5)
- preserve partially saved preferences and report locale errors (#841) (4a08363)
- keep failed read actions on the right notification (#851) (869bc63)
- guard pagination, invitation iteration and unknown ID types (#832) (395dae2)
- recover failed settings actions and render user content literally (#839) (8eb7422)
- preserve Gemini call IDs and guard email outcome events (#828) (a1cc838)
- preserve retention cutoff and replay timestamps (#829) (c69f3a9)
- package the frontend settings generator and run starter tests (#830) (fab4cf4)
- bound payments report reads after authorization (#831) (39f93f0)
- align reminder recovery and repayment confirmation (#833) (0677807)
- preserve run state across stale dispatch and health failures (#834) (ae612a1)
- enforce historical lot capacity and return purchase account (#835) (c86d4b3)
- match mounted routes and decode SCIM strings (#836) (bfa4fed)
- validate formatting of staged Go blobs (#827) (138c308)
- keep identity reads, revision state and audit targets consistent (#837) (29b628c)
- protect generated deployments and expire stale worker delegations (#838) (6df856f)
- preserve file stream socket deadlines through middleware (#840) (8b43e61)
- simplify workspace screens and recover missing records (#816) (dbe5329)
- run CodeQL on every pull request (#805) (e3b632b)
- add server-backed column selectors and sticky layout (#804) (c16a6d8)
- stop dependabot bumps from failing UX and policy gates (#803) (b23b0d5)
- keep multi-workspace mode usable with one workspace (#796) (6b7b67a)
- clarify workspace email settings state (#795) (965a33c)
- speed login and stream workspace home loading (#794) (6202a70)
- generate memory limiter secret when unset (#791) (c85cf52)
- reject out-of-order template migrations (#790) (6b4d194)

## 0.3.0 - 2026-12-27

### Features

- simplify money navigation and contextual workflows (#806) (89c1bdd)
- make settings capability-owned and scoped (#802) (d34edbd)

### Fixes

- run CodeQL on every pull request (#805) (e3b632b)
- add server-backed column selectors and sticky layout (#804) (c16a6d8)
- stop dependabot bumps from failing UX and policy gates (#803) (b23b0d5)
- keep multi-workspace mode usable with one workspace (#796) (6b7b67a)
- clarify workspace email settings state (#795) (965a33c)
- speed login and stream workspace home loading (#794) (6202a70)
- generate memory limiter secret when unset (#791) (c85cf52)
- reject out-of-order template migrations (#790) (6b4d194)

## 0.2.1 - 2026-12-23

Supersedes unpublished v0.2.0.

### Features

- support provider-neutral S3 configuration (#780) (a85ffae)

### Fixes

- run CI path filter test with bash (#788) (c77055d)
- classify VERSION as release metadata (#787) (04ff3d7)
- persist retirement marker before deleting runs (#785) (2288034)
- clear open security scan alerts (#784) (341e7c1)
- auto-retire failed unpublished releases (#783) (53e65a1)
- stabilize browser regression after client navigation (#781) (8c8912d)
- use read-only feature checks for booking and client reads (#778) (f7363a6)
- use read-only feature check for offering reads (#777) (24d282c)
- unblock navigation loading and stream deferred SSR (#775) (4460e26)
- pass public limit secret to smoke frontend (#772) (45ff602)
- keep read paths off the feature admission lock (#774) (7e899ad)
- generate app identity and release gate (#773) (0b3f5f8)
- update PR trigger assertion for edited events (#771) (152643d)
- avoid emulation in frontend image builds (#767) (45d7f5a)

## 0.2.0 - 2026-12-23

Supersedes unpublished v0.1.2.

### Features

- support provider-neutral S3 configuration (#780) (a85ffae)

### Fixes

- classify VERSION as release metadata (#787) (04ff3d7)
- persist retirement marker before deleting runs (#785) (2288034)
- clear open security scan alerts (#784) (341e7c1)
- auto-retire failed unpublished releases (#783) (53e65a1)
- stabilize browser regression after client navigation (#781) (8c8912d)
- use read-only feature checks for booking and client reads (#778) (f7363a6)
- use read-only feature check for offering reads (#777) (24d282c)
- unblock navigation loading and stream deferred SSR (#775) (4460e26)
- pass public limit secret to smoke frontend (#772) (45ff602)
- keep read paths off the feature admission lock (#774) (7e899ad)
- generate app identity and release gate (#773) (0b3f5f8)
- update PR trigger assertion for edited events (#771) (152643d)
- avoid emulation in frontend image builds (#767) (45d7f5a)

## 0.1.2 - 2026-12-22

### Fixes

- update PR trigger assertion for edited events (#771) (152643d)
- avoid emulation in frontend image builds (#767) (45d7f5a)

## 0.1.1 - 2026-12-19

Supersedes unpublished v0.1.0.

### Features

- opt in to assistant worker publishing (#761) (2d8eaff)
- add opt-in assistant worker images (#760) (fc5610d)
- publish from approved release PRs (#756) (032549a)
- workspace assistant and durable conversations (DCS-483) (#741) (ae6fc41)
- unify creation flows, filters, stage editor, terminology, and client picker (#736) (8e10aba)
- move frontend Dockerfile into frontend/ (e6b4ee7)
- add frontend Dockerfile for Railway template (bc68ccd)
- redesign engagement workflow (#650) (0824a31)
- add local browser preview (#648) (45c9f72)
- add workspace scheduling (#640) (b455dfd)
- improve catalog workflows and currency settings (#636) (14a5d42)
- add public intake for new clients (#635) (2d3f778)
- improve timeline entry flow (#616) (fa7d7f6)
- shared list screens with numbered pages and bulk client actions (#533) (6e5821a)
- migrate MFA and email verification (#481) (4081267)
- migrate webhook delivery history (#470) (dfcf6f4)
- migrate import and export journeys (#479) (1c2ff7f)
- migrate API token and SCIM settings (#480) (f8f0f5a)
- migrate Files route UI (#471) (99f08c9)
- redesign Items list and editing (#474) (5aad441)
- modernize sharing and MCP consent (#385) (#398) (42ce992)
- modernize authentication journeys (#384) (#397) (8af243b)
- modernize notifications (#383) (#396) (41bef03)
- refresh account security UI (#382) (#395) (eb75f62)
- modernize workspace settings (#380) (#393) (585c905)
- clarify membership and invitation UX (#379) (#392) (2aa35f0)
- report upload progress and localize feedback (#378) (#391) (578ac74)
- modernize client records (#377) (#390) (96aa7d6)
- modernize Items journey (#376) (#388) (4b51bcb)
- modernize workspace home shell (#375) (#387) (5ba67fd)
- add reusable workspace list tables (#363) (#371) (7c33a38)
- appctl commands for clients and fields (#310) (#329) (5368dd3)
- no-JavaScript and accessibility fixes for client forms (#311) (#328) (f6202cf)
- MCP tools for clients and fields (#309) (#327) (d278a8e)
- include clients in workspace export (#306) (#326) (f81780c)
- emit client webhook events (#307) (#324) (adc32fc)
- archive, unarchive, and delete clients (#303) (#322) (744a7c7)
- filter and sort across all types (#301) (#321) (61e50ce)
- permanent field deletion (#302) (#320) (e662c08)
- single-choice fields and options (#300) (#318) (225177f)
- number, date, and yes/no fields (#299) (#317) (70a262c)
- refresh client lists over SSE (#308) (#316) (8b3186c)
- set and clear text values (#298) (#315) (df82eb7)
- define text custom fields (#297) (#314) (5ea753e)
- create and edit clients (#296) (#313) (711a06e)
- compose the Clients profile (#295) (#312) (59af3b8)
- form UX patterns with formal checks and a browser smoke (#290) (d208390)
- add setup-generated-app skill and link .claude/skills (#289) (65f49d7)
- browser uploads in one request on the multipart route (#271) (#282) (af47b58)
- stream S3 REST uploads through the app (#270) (#280) (d3f3a9d)
- model state machines and map user flows (#285) (9b469b1)
- short user IDs on SCIM, MCP, and audit surfaces (#250) (#278) (39f053f)
- short IDs for users and their references (#249) (#277) (ab8cbd7)
- short IDs for sessions and audit events (#248) (#256) (c7663db)
- short IDs for MFA challenges, recovery codes, and passkeys (#253) (cd920cb)
- short IDs for notifications and account tokens (#245) (#254) (223a31b)
- expose item events by short ID with integer keys (#252) (7f3dbfd)
- Postmark workspace provider (#205) (#236) (aef54d7)
- expose files by short ID with integer keys (#215) (b190ef6)
- short IDs for sharing, SCIM tokens, and MCP OAuth records (#216) (26535c8)
- reject AI attribution trailers in commit messages (#233) (1fa2763)
- expose webhooks, deliveries, and events by short ID with integer keys (#217) (020e0ea)
- expose items by short ID with integer keys (#214) (475eebb)
- expose workspaces by short ID with integer keys (#212) (3e2052b)
- Resend provider for workspace email (#204) (#218) (6c52781)
- per-workspace SMTP settings (#203) (#211) (9d7f2a3)
- seal webhook secrets with general encryption key (#202) (#209) (369117d)
- hide workspace list navigation in single mode (#208) (f04e122)
- hide workspace creation in single mode (#206) (742ad8c)
- land single-mode users in their oldest workspace (#200) (ece52e9)
- add short-ID codec with type registry and seeded alphabet (#199) (8fa6ca4)
- add MULTI_WORKSPACE_ENABLED workspace mode setting (#198) (08f9308)
- send email through Cloudflare Email Sending (#180) (076519a)
- add light, dark, and system theme (#129) (f49ca2f)
- confirm item update and delete via MRTR input requests (#120) (fd5f296)
- add OAuth client registration, metadata, and consent page (#118) (f007963)
- add built-in OAuth token and revocation endpoints (#116) (386c609)
- add optional OAuth protected-resource metadata (#99) (cd89898)
- audit all dispatched methods in receiving middleware (#84) (319eefe)
- expose workspace items as read-only resources (#87) (35fe9d4)
- add read-only workspace item prompts (#88) (5eddf99)
- formalize file storage and public sharing state transitions (#94) (ffb2ba3)
- add cacheable hints to tools/list (#86) (e089f28)
- convert workspace invitation lifecycle into explicit state machine (#90) (a2d120a)
- improve MFA resilience and formalize challenge state handling (#93) (c5a7a54)
- solve implicit state machine in job queue and webhook delivery (#91) (32c4344)
- derive items tool schemas with typed SDK handlers (#89) (e61b493)
- add workspace-scoped completion for item status and IDs (#85) (b0c28a7)
- complete template handoff (9f8a2de)
- add template delivery pipeline (24a56c0)
- complete data lifecycle (429de80)
- add telemetry and workspace exports (75a9d96)
- add MCP and remote CLI (9bd53f0)
- add accessible realtime items (6fa774b)
- add REST foundation (2f1c895)
- add tenancy and auth (f9496fc)
- add phase one foundation (cd94b5b)

### Fixes

- recover from retired unpublished versions (#765) (39bbf17)
- repair native container smoke failures (#763) (6142444)
- make UX review gate feedback actionable (#754) (1ae0aeb)
- harden retro guardrails and browser test harness (#752) (1b9340b)
- add local CI-shaped gate and handler migration standard (#748) (54c5d8d)
- load saved views on PostgreSQL (#734) (b0f8252)
- keep CodeQL updates in their own group (#682) (b78fd4c)
- require revisions for entry updates (#673) (c65aee0)
- secure browser cookies and improve security reporting (#664) (4ccfa21)
- default cookies to secure transport (#672) (951cf6b)
- repair main CI PostgreSQL tests (#660) (156d9fc)
- include scheduling in postgres test target (#643) (4da7c80)
- retain generated scheduling booking tests (#646) (f0264de)
- report blocked screenshot resources (#638) (cc5d2a1)
- wait for accessibility alert focus (#637) (394a64f)
- raise default rate limits to 300 ordinary / 30 auth per minute (#546) (55e5771)
- disable tag-triggered publication (#455) (185cfc8)
- final review fixes for the Clients profile (#294) (#330) (6e1b5d7)
- expose MFA cookie flags to CodeQL (#319) (d1dce40)
- allow presigned storage uploads in CSP connect-src (#268) (63a9321)
- remove VOLUME instruction rejected by Railway (#267) (e7004a0)
- fail setup-hooks loudly when hooks path cannot be set (#231) (a32eea9)
- set hooks path in git worktrees (#151) (b8ce489)
- move Go toolchain to 1.27.4 for GO-2026-6859 (#154) (0614848)
- resolve timeoutMiddleware race condition on context cancellation (#113) (0c03bdf)
- pin scorecard upload-sarif to upstream codeql-action v3.39.3 (#80) (d609308)
- enforce workflow action pins (d3315da)

## 0.1.0 - 2026-12-19

- Added configurable workspace roles with inherited and record-conditional
  permissions, scoped credentials, delegated token management, and SCIM
  provisioning through workspace roles. Audit history uses `audit:read`.
  The authorization credential schema supports fresh installations only; no
  existing-data migration is included.

- Migrated client details and custom-field management to templ with shared
  forms, alerts, confirmations, and workspace navigation.
- Migrated account profile, preferences, and language settings to generated templ
  views while preserving CSRF, reauthentication, owner-transfer, and ordinary-form safeguards.

- Refined shared navigation, narrow-page panels, and item record grouping for
  clearer task layout across desktop and narrow screens.

- Added "Deploy on Railway" buttons to the README and a Railway one-click
  deploy section to `docs/deployment.md`, linking the minimal (SQLite, one
  volume) and full (PostgreSQL and bucket) Railway templates.

- Removed the `VOLUME ["/data"]` instruction from the container image. Railway
  rejects it and requires its own volumes; Compose still mounts `app-data` at
  `/data` explicitly, so the Compose deployment is unchanged.
- Replaced the MCP update and delete `Mcp-Human-Approval` header with stateless
  multi round-trip `input_required` confirmation bound to the prompted arguments
  through `requestState`. The header is removed; no released clients depend on it.
- Refactored the Post-Redirect-Get Settings import confirmation from an
  in-memory flash map to a stateless `?imported=` URL query parameter redirect,
  supporting multi-instance deployments behind a load balancer without
  shared server memory.
- Fixed race condition in HTTP `timeoutMiddleware` where context cancellation
  or timeout could race with the result channel and flush an unwritten
  buffered response as `200 OK` instead of `504 Gateway Timeout` (`request-timeout`).
- Moved MCP audit, request ID, timing, and panic recovery into an SDK receiving
  middleware, so every dispatched method (including `tools/list` and
  `prompts/list`) writes one redacted audit record. Tool audit fields are
  unchanged; unregistered tool calls and recovered panics are now audited
  without recording client-supplied names or panic values. Unknown method names
  are still rejected by the SDK before middleware and write no audit record.
- Added a read-only, workspace-scoped MCP resource template
  `dynamis://workspaces/{workspaceId}/items/{itemId}` on the Agent profile
  endpoint, requiring `resources:read`, reusing the item read use case, and
  returning safe not-found and access-denied errors with no subscriptions.
- Added two read-only Agent MCP prompts, `items_summarize_v1` and
  `items_triage_v1`, served through the stateless `prompts/list` and
  `prompts/get` endpoint with `resources:read`, strict argument validation,
  workspace-scoped item reads, data-fenced item titles, and `mcp.prompt.called`
  audit records; no mutating use case, REST route, or dependency was added.
- Added SDK cacheable list hints to the Agent MCP `tools/list` result
  (`ttlMs: 300000`, `cacheScope: "public"`) through `SetCacheable`, scoped to
  that method; tool behavior, scopes, and the stateless no-session contract are
  unchanged.
- Converted client-side presigned file upload logic in `internal/web/assets/app.js`
  into an explicit `PresignedUploader` state machine with `IDLE`, `INITIATING`,
  `UPLOADING`, `COMPLETING`, `SUCCESS`, and `ERROR` phases, in-flight submit
  button locking, non-reloading error transitions, and polite live-region status
  feedback.
- Migrated the five `items_*_v1` MCP tools to the SDK's typed `mcp.AddTool`,
  deriving schemas from Go contract types. Tool names, descriptions,
  annotations, and published schemas are unchanged and pinned by a contract
  test; the SDK now enforces the published constraints, so inputs such as
  `limit: 0`, empty `search`, `status`, or `sort`, `status: null`, and cursors
  over 512 characters are rejected instead of accepted or defaulted.
- Added MCP completion: `completion/complete` for the new read-only
  `item_review_v1` prompt, completing `status` from the fixed item statuses and
  `itemId` from one bounded page of the caller's authorized workspace, with
  empty results for unauthorized or malformed workspaces and no new write
  surface.
- Added the first part of the built-in MCP OAuth authorization server behind
  `MCP_OAUTH_ENABLED`: PKCE authorization codes, rotating refresh tokens, opaque
  15-minute access tokens checked against the live session and membership,
  `POST /oauth/token` and `POST /oauth/revoke`, OAuth-format errors, and
  `error="invalid_token"` on rejected bearer tokens; migration `000016`.
- Added dynamic client registration (`POST /oauth/register`), RFC 8414
  authorization-server metadata, and a localized browser consent page at
  `GET`/`POST /oauth/authorize` for the built-in MCP authorization server.
- Added optional RFC 9728 protected-resource metadata for `/mcp`, enabled only
  by `MCP_OAUTH_AUTHORIZATION_SERVER` with `APP_PUBLIC_URL` as an origin, plus
  `WWW-Authenticate` `resource_metadata` hints on `401` and insufficient-scope
  `403` responses; bearer API tokens remain the only accepted MCP credentials.
- Upgraded vendored HTMX from 2.0.4 to 4.0.1, renamed the `htmx:afterSwap`
  listener to `htmx:after:swap`, and kept 2.x non-swap behavior for
  `204`, `304`, `4xx`, and `5xx` responses.
- Fixed browser form action buttons sitting directly against their preceding
  controls.
- Added an authorized Settings import form for bounded JSON exports and strict
  UTF-8 CSV, with session CSRF, explicit bulk-mutation confirmation, atomic
  synchronous results, localized safe feedback, and ordinary-form fallback;
  import remains outside WebMCP, MCP, and the remote CLI.
- Added a read-only, workspace-scoped Settings audit history, limited to the
  latest 100 redacted events with no REST, MCP, or WebMCP surface. Access
  requires `audit:read`.
- Added the browser Settings → Provisioning page for SCIM endpoint
  instructions and credential creation, rotation, and revocation, with
  one-time secret rendering, CSRF protection, no-store responses, localization,
  workspace isolation, and WebMCP exclusion; SCIM Users and Groups remain
  REST/IdP-only.
- Added optional MFA with WebAuthn/passkeys as the primary strong factor, TOTP
  fallback, one-time hashed recovery codes, encrypted TOTP storage, revocable
  passkeys, replay-protected challenges, MFA session levels, admin policy
  enforcement, browser/REST flows, audit redaction, and migration 000015.
- Fixed MFA policy enforcement for workspace creation, challenge retention,
  WebAuthn RP configuration validation, and the documented MFA login response.
- Fixed MFA owner-policy enforcement for new workspaces, challenge expiry
  races, and browser return paths after MFA login.
- Fixed optional enrolled-user MFA login, password-change MFA reauthentication,
  expired-session fresh-auth checks, and challenge failure auditing.
- Fixed MFA-required browser redirects and admin API-token policy enforcement.
- Corrected direct AWS SDK dependency metadata and added AWS/Smithy license notices.
- Fixed failed S3 presigns leaving pending file reservations counted against workspace quota.
- Fixed failed external file objects retaining workspace quota until reconciliation
  and browser file misses returning 404 instead of 500.
- Added optional Files profile with workspace-scoped private local/S3-compatible
  object storage, metadata migration, presigned upload/download URLs, bounded
  MIME/signature validation, quotas, browser fallback, and REST/OpenAPI flow.
- Documented file backup, owner deletion, reconciliation, scanning, and
  background-job boundaries; no second worker or public sharing was added.

- Preserved forward upgrades for databases created from pre-merge Files and
  SCIM branches after migration numbering was reconciled.

- Added REST-only SCIM 2.0 workspace provisioning for Users and role-mapped
  Groups, with one-time hashed dedicated credentials, bounded filtering and
  pagination, conditional PATCH/DELETE, safe errors, audit events, owner
  protection, passwordless verified-OIDC enrollment, workspace-scoped
  session/token revocation on deactivation, and read-only account profile
  fields, including order-independent primary email handling, filtered
  group-member removals, membership-aware group ETags, and retry-safe creates
  when `externalId` is omitted.
- Added the first durable background-jobs slice: a workspace-scoped,
  database-backed queue with lease recovery, at-least-once webhook delivery,
  bounded retries, redacted status/metrics, and one worker loop per process.
- Added bounded public Item sharing with hashed opaque bearer tokens, seven-day
  default and 30-day maximum expiry, explicit write authorization, cascading
  invalidation, redacted public projections, access audits, rate limiting,
 safe browser headers, and ordinary-form CSRF-protected management. Files,
 REST, CLI, MCP, and WebMCP sharing remain out of scope.

- Added profile composition to application generation: Identity is required
  for Core, and selecting Agent includes its MCP and REST-only CLI surfaces;
  omitting Agent removes their implementation packages while preserving
  buildable Core/Identity applications.
- Added reusable repository hygiene files and safe support/triage guidance;
  generated applications rewrite repository and security links without
  retaining template maintainer details.
- Selected MIT as the project license, added SPDX and copyright metadata, and
  made generated applications carry MIT terms with application-owned copyright
  attribution and dependency notices.
- Made application generation require repository, security-reporting,
  maintainer, and profile metadata; generated applications no longer inherit
  template-owned repository links, ownership, or app-facing branding while
  `template.lock` preserves selected-profile and release provenance.
- Fixed account deletion for users who created items: items are retained and
  their creator reference becomes nullable instead of blocking user removal.
- Standardized item collection search, bounded query validation, query-bound
  cursors, and discoverable REST/OpenAPI conventions across REST, CLI, and MCP.
- Added bounded workspace item import from the versioned JSON export or strict
  `title,status` CSV, with authorization, transactional rollback, limits,
  audit outcomes, and deterministic `cmd/demo` seed support.
- Added Git-reviewed English and Spanish browser catalogs with account
  preference, explicit cookie, browser negotiation, workspace fallback,
  localized invitation emails, and language settings.
- Added migration 000006 and additive workspace export locale data; REST, CLI,
  MCP, WebMCP names, and machine-readable error contracts remain stable.
- Added account profile preferences, email verification, password reset/change,
  owner-safe account deletion, in-app notifications, recipient-scoped SSE, and
  notification retention. SMTP delivery remains synchronous and optional;
  retryable email delivery remains deferred.
- Fixed notification SSE initial/resync cursors, redacted notification events,
  and password-reset email locale resolution.
- Added OSS repository governance, dependency attribution, conduct, ownership,
  issue, and pull-request standards; project license selection remains pending.
- Added migration 000007 and workspace-scoped, encrypted-secret webhooks for
  item events, signed at-least-once delivery, bounded retries, and redacted
  delivery history.
- Added the workspace Settings webhooks browser surface for registration,
  one-time secret display and rotation, deletion, and redacted delivery history
  with localized accessible form fallback.
- Fixed webhook creation and rotation preserving one-time secret display when
  post-commit browser readback fails.
- Fixed browser webhook errors hiding missing `WEBHOOK_ENCRYPTION_KEY` and the
  workspace webhook limit; the settings page now shows missing-key status and
  disables create/rotate controls, while server startup reports the configuration gap.
- Webhook form failures now keep the user on the settings page with an inline
  error instead of a generic request-failed page.
- Added reproducible setup, module verification, secret scanning, pinned
  workflow checks, and version-pinned vulnerability scanning to local and CI
  gates.
- Added pinned CodeQL analysis for Go and JavaScript/TypeScript plus bounded
  fuzz smoke coverage for import and URL validators.
- Added REST consumer onboarding examples for bearer auth, pagination,
  idempotency, conditional writes, and stable Problem Details errors, plus a
  v1 item-surface compatibility test.

- Local loopback browser setup without a token, with protected remote setup and
  environment bootstrap precedence.
- Browser workspace creation, member and ownership management, invitation
  acceptance, scoped token management, session management, OIDC login/linking,
  and workspace export.
- Added an authenticated workspace home at `/workspaces/{workspaceId}` with
  direct Items and Settings destinations; workspace navigation now preserves
  that home context and exposes Home above Items in the sidebar.
- Bearer-authenticated REST management endpoints for workspace identity
  resources, with one-time token secrets and optional STARTTLS SMTP invitation
  delivery.
- Optional progressive WebMCP browser tools for non-secret workspace, item,
  membership, revocation, session, and export preparation, with ordinary HTML
  fallback and conditional Selenium smoke coverage.
- Improved browser navigation spacing and current-page state, responsive
  controls, realtime connection feedback, and permanent-delete confirmation.
- Replaced the flat workspace link row with a responsive top-bar and sidebar
  shell, native workspace switcher, and account menu.
- Grouped members and invitations under Settings, kept Items and Settings at
  first level, and moved JSON export behind an export screen.
- Removed duplicate feature links from the top bar; the context-aware sidebar
  keeps Items at the top and anchors Settings at the bottom with its expanded
  member, token, and export links.
- Nested workspace management under the Settings route; Settings pages now show
  only their sub-navigation and provide a Back to home link to the current
  workspace.
- Updated the MCP Go SDK to v1.8.0, which adds no protocol revision; the
  supported MCP protocol stays 2026-07-28.

### Added

- Deployment-friendly first-owner bootstrap through environment variables,
  protected browser setup, and the existing CLI fallback.
- Portable SQLite/PostgreSQL foundation and explicit application composition.
- Local authentication, optional OIDC, workspace roles, secure sessions,
  invitations, scoped API tokens, and audit events.
- Bounded HTTP server, health contracts, OpenAPI 3.1 REST API, Problem Details,
  cursor pagination, conditional item updates, idempotency, and rate limits.
- Accessible server-rendered item flows, progressive HTMX fragments, permanent
  deletion, and authenticated database-backed SSE change delivery.
- Authenticated stateless MCP item tools with bounded contracts, approval and
  audit controls, plus the REST-only `appctl` client.
- OpenTelemetry traces and metrics, resource quotas, bounded workspace export,
  retention maintenance, interruption-safe migrations, and verified SQLite
  and PostgreSQL backup/restore paths.
- Pinned non-root container images, SQLite and PostgreSQL Compose profiles,
  automated delivery/security gates, semantic release artifacts, and
  non-overwriting application generation with `template.lock` provenance.
- Permanent maintenance, deployment, release, security, contribution, and
  agent-context documentation.

### Features

- opt in to assistant worker publishing (#761) (2d8eaff)
- add opt-in assistant worker images (#760) (fc5610d)
- publish from approved release PRs (#756) (032549a)
- workspace assistant and durable conversations (DCS-483) (#741) (ae6fc41)
- unify creation flows, filters, stage editor, terminology, and client picker (#736) (8e10aba)
- move frontend Dockerfile into frontend/ (e6b4ee7)
- add frontend Dockerfile for Railway template (bc68ccd)
- redesign engagement workflow (#650) (0824a31)
- add local browser preview (#648) (45c9f72)
- add workspace scheduling (#640) (b455dfd)
- improve catalog workflows and currency settings (#636) (14a5d42)
- add public intake for new clients (#635) (2d3f778)
- improve timeline entry flow (#616) (fa7d7f6)
- shared list screens with numbered pages and bulk client actions (#533) (6e5821a)
- migrate MFA and email verification (#481) (4081267)
- migrate webhook delivery history (#470) (dfcf6f4)
- migrate import and export journeys (#479) (1c2ff7f)
- migrate API token and SCIM settings (#480) (f8f0f5a)
- migrate Files route UI (#471) (99f08c9)
- redesign Items list and editing (#474) (5aad441)
- modernize sharing and MCP consent (#385) (#398) (42ce992)
- modernize authentication journeys (#384) (#397) (8af243b)
- modernize notifications (#383) (#396) (41bef03)
- refresh account security UI (#382) (#395) (eb75f62)
- modernize workspace settings (#380) (#393) (585c905)
- clarify membership and invitation UX (#379) (#392) (2aa35f0)
- report upload progress and localize feedback (#378) (#391) (578ac74)
- modernize client records (#377) (#390) (96aa7d6)
- modernize Items journey (#376) (#388) (4b51bcb)
- modernize workspace home shell (#375) (#387) (5ba67fd)
- add reusable workspace list tables (#363) (#371) (7c33a38)
- appctl commands for clients and fields (#310) (#329) (5368dd3)
- no-JavaScript and accessibility fixes for client forms (#311) (#328) (f6202cf)
- MCP tools for clients and fields (#309) (#327) (d278a8e)
- include clients in workspace export (#306) (#326) (f81780c)
- emit client webhook events (#307) (#324) (adc32fc)
- archive, unarchive, and delete clients (#303) (#322) (744a7c7)
- filter and sort across all types (#301) (#321) (61e50ce)
- permanent field deletion (#302) (#320) (e662c08)
- single-choice fields and options (#300) (#318) (225177f)
- number, date, and yes/no fields (#299) (#317) (70a262c)
- refresh client lists over SSE (#308) (#316) (8b3186c)
- set and clear text values (#298) (#315) (df82eb7)
- define text custom fields (#297) (#314) (5ea753e)
- create and edit clients (#296) (#313) (711a06e)
- compose the Clients profile (#295) (#312) (59af3b8)
- form UX patterns with formal checks and a browser smoke (#290) (d208390)
- add setup-generated-app skill and link .claude/skills (#289) (65f49d7)
- browser uploads in one request on the multipart route (#271) (#282) (af47b58)
- stream S3 REST uploads through the app (#270) (#280) (d3f3a9d)
- model state machines and map user flows (#285) (9b469b1)
- short user IDs on SCIM, MCP, and audit surfaces (#250) (#278) (39f053f)
- short IDs for users and their references (#249) (#277) (ab8cbd7)
- short IDs for sessions and audit events (#248) (#256) (c7663db)
- short IDs for MFA challenges, recovery codes, and passkeys (#253) (cd920cb)
- short IDs for notifications and account tokens (#245) (#254) (223a31b)
- expose item events by short ID with integer keys (#252) (7f3dbfd)
- Postmark workspace provider (#205) (#236) (aef54d7)
- expose files by short ID with integer keys (#215) (b190ef6)
- short IDs for sharing, SCIM tokens, and MCP OAuth records (#216) (26535c8)
- reject AI attribution trailers in commit messages (#233) (1fa2763)
- expose webhooks, deliveries, and events by short ID with integer keys (#217) (020e0ea)
- expose items by short ID with integer keys (#214) (475eebb)
- expose workspaces by short ID with integer keys (#212) (3e2052b)
- Resend provider for workspace email (#204) (#218) (6c52781)
- per-workspace SMTP settings (#203) (#211) (9d7f2a3)
- seal webhook secrets with general encryption key (#202) (#209) (369117d)
- hide workspace list navigation in single mode (#208) (f04e122)
- hide workspace creation in single mode (#206) (742ad8c)
- land single-mode users in their oldest workspace (#200) (ece52e9)
- add short-ID codec with type registry and seeded alphabet (#199) (8fa6ca4)
- add MULTI_WORKSPACE_ENABLED workspace mode setting (#198) (08f9308)
- send email through Cloudflare Email Sending (#180) (076519a)
- add light, dark, and system theme (#129) (f49ca2f)
- confirm item update and delete via MRTR input requests (#120) (fd5f296)
- add OAuth client registration, metadata, and consent page (#118) (f007963)
- add built-in OAuth token and revocation endpoints (#116) (386c609)
- add optional OAuth protected-resource metadata (#99) (cd89898)
- audit all dispatched methods in receiving middleware (#84) (319eefe)
- expose workspace items as read-only resources (#87) (35fe9d4)
- add read-only workspace item prompts (#88) (5eddf99)
- formalize file storage and public sharing state transitions (#94) (ffb2ba3)
- add cacheable hints to tools/list (#86) (e089f28)
- convert workspace invitation lifecycle into explicit state machine (#90) (a2d120a)
- improve MFA resilience and formalize challenge state handling (#93) (c5a7a54)
- solve implicit state machine in job queue and webhook delivery (#91) (32c4344)
- derive items tool schemas with typed SDK handlers (#89) (e61b493)
- add workspace-scoped completion for item status and IDs (#85) (b0c28a7)
- complete template handoff (9f8a2de)
- add template delivery pipeline (24a56c0)
- complete data lifecycle (429de80)
- add telemetry and workspace exports (75a9d96)
- add MCP and remote CLI (9bd53f0)
- add accessible realtime items (6fa774b)
- add REST foundation (2f1c895)
- add tenancy and auth (f9496fc)
- add phase one foundation (cd94b5b)

### Fixes

- make UX review gate feedback actionable (#754) (1ae0aeb)
- harden retro guardrails and browser test harness (#752) (1b9340b)
- add local CI-shaped gate and handler migration standard (#748) (54c5d8d)
- load saved views on PostgreSQL (#734) (b0f8252)
- keep CodeQL updates in their own group (#682) (b78fd4c)
- require revisions for entry updates (#673) (c65aee0)
- secure browser cookies and improve security reporting (#664) (4ccfa21)
- default cookies to secure transport (#672) (951cf6b)
- repair main CI PostgreSQL tests (#660) (156d9fc)
- include scheduling in postgres test target (#643) (4da7c80)
- retain generated scheduling booking tests (#646) (f0264de)
- report blocked screenshot resources (#638) (cc5d2a1)
- wait for accessibility alert focus (#637) (394a64f)
- raise default rate limits to 300 ordinary / 30 auth per minute (#546) (55e5771)
- disable tag-triggered publication (#455) (185cfc8)
- final review fixes for the Clients profile (#294) (#330) (6e1b5d7)
- expose MFA cookie flags to CodeQL (#319) (d1dce40)
- allow presigned storage uploads in CSP connect-src (#268) (63a9321)
- remove VOLUME instruction rejected by Railway (#267) (e7004a0)
- fail setup-hooks loudly when hooks path cannot be set (#231) (a32eea9)
- set hooks path in git worktrees (#151) (b8ce489)
- move Go toolchain to 1.27.4 for GO-2026-6859 (#154) (0614848)
- resolve timeoutMiddleware race condition on context cancellation (#113) (0c03bdf)
- pin scorecard upload-sarif to upstream codeql-action v3.39.3 (#80) (d609308)
- enforce workflow action pins (d3315da)
