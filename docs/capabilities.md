# Capability and Conformance Ledger

Items, Item sharing, and Items-only import were retired by migration 000030.
Earlier dated evidence and accepted decisions below are historical; references to
those surfaces do not establish current support. Current profile and standard
group rows describe the supported application.

This ledger records implemented conformance evidence and deferred triggers.

Historical [journey reviews](https://github.com/dynamiscode/dynamis-code-apps-template/tree/a14bac99a24b89982cee64b15e41371b9d0145af/ux-evidence)
and [screenshots](https://github.com/dynamiscode/dynamis-code-apps-template/tree/c92d82e8dcfc660fe06e5e1fc5585bfb6a3c6902/ux-evidence)
document partial coverage. AI fixture runs leave deployed provider, worker,
restore, VoiceOver and representative-user checks open. The action reviews
did not cover all roles, locales, mobile keyboard paths, toast dismissal,
draft discard or retry. The [Money review](https://github.com/dynamiscode/dynamis-code-apps-template/blob/a14bac99a24b89982cee64b15e41371b9d0145af/docs/money-navigation-review.md)
flagged a missing access explanation for restricted members. Recheck these
gaps against the current UI before claiming coverage.

> **Amendment (2026-12-20):** [ADR 0036](decisions/0036-javascript-first-interactions.md)
> removes mandatory no-JavaScript behavior. Dated references below to
> no-JavaScript browser parity, fallback forms, or reviews are historical evidence
> or superseded requirements, not current obligations.

## Reviewed outbound client messages (DCS-441, 2026-12-20)

The optional Clients capability lets authorized staff compose one plain-text
email for one client, review the recipient, channel, purpose, current
permission, authorization and exact message, cancel back to the preserved
draft, and confirm explicitly. Confirmation serializes authority, current
verified contact and promotional consent or approved operational lawful basis
through the DCS-517 dispatch boundary with a stable idempotency key and the
approved 24-hour retry window; withdrawn, changed-address, unverified or
revoked-authority pending sends suppress without a provider call. The client detail history shows queued, provider-accepted,
failed, unknown, suppressed, canceled and reconciliation outcomes without
claiming delivery without provider evidence, and never shows request keys,
idempotency keys, hashes or tokens. Promotional messages include the
DCS-500/DCS-517 fragment withdrawal link. Ambiguous older outcomes require an
explicit audited staff reconciliation recorded as not sent before a new
message is allowed. Authorized bounded workspace export includes
`outboundMessages` without internal keys or secrets. The JavaScript-first
compose, review, confirmation, blocked-draft and history journeys are covered
by the browser regression suite with synthetic data and a fake provider; no
real provider, legal review, pilot or representative-user validation is
claimed. Evidence: [`outbound_messages.go`](../internal/clients/outbound_messages.go),
[`outbound_messages_test.go`](../internal/clients/outbound_messages_test.go),
[`outbound_messages_test.go`](../internal/uiapi/outbound_messages_test.go),
 migration `template_20200101000435_61100000-0000-4000-8000-000000000441_client_outbound_messages.sql`,
and `frontend/ssr-regression-clients.test.mjs`.

## Consent-aware complimentary session follow-up (DCS-436, 2026-12-21)

The optional Clients and GroupSessions capabilities let workspace owners and
administrators configure one approved plain-text follow-up template (subject up
to 200 characters, body up to 2,000 characters) with revision checks. Any
eligible complimentary attended session with a verified current address and
affirmative promotional permission can receive one follow-up scheduled 24 hours
after attendance is recorded; scheduling requires explicit staff confirmation
and the current `client_followups`, `communication_preferences` and client
permissions. One event, purpose, recipient and channel maps to one persistent
request and one dispatch job, so duplicate submission, provider retry, restart
and replay return the existing request without another active send. Changing
the approved template or disabling follow-ups suppresses pending work.

Booking cancellation or change, attendance correction, client archive,
promotional withdrawal, address change, unverified contact, lost authority and
staff cancellation suppress pending work before provider initiation; re-grant
and restored attendance do not revive canceled or suppressed work. The
DCS-517 dispatch boundary rechecks current authority, verified address,
purpose consent, source event version and template revision inside the
serialized attempt, uses workspace Resend only with a stable idempotency key
and bounded 24-hour retry window, and appends the DCS-500/DCS-517 fragment
withdrawal link to promotional bodies. The client page and review flow show
pending, provider accepted, delivered-to-mail-server, failed, unknown,
suppressed, canceled and reconciliation states with reasons and booking links,
without claiming provider acceptance proves delivery. Authorized staff also
review, explicitly confirm and cancel the follow-up from its related group
session reservation and from the client booking context, which shows the
current state and suppression or cancellation reason beside the booking; the
client bookings response includes group-session bookings holding a reservation
for the client. The JavaScript-first flow covers selection, context review and
confirmation from session and booking views, draft retention, keyboard focus,
narrow layout, read-only access, denied access and cancellation.
Authorized bounded workspace export includes `followUps` and
`followUpSettings` without request keys, idempotency keys, tokens, hashes or
credentials. Evidence: SQLite and PostgreSQL lifecycle, settings, suppression,
retry/reconciliation and concurrency tests in
[`internal/scheduling/follow_up_test.go`](../internal/scheduling/follow_up_test.go),
rest and authorization tests in
[`internal/uiapi/follow_ups_test.go`](../internal/uiapi/follow_ups_test.go),
client booking context, session inclusion and follow-up service tests in
[`internal/scheduling/catalog/clients/client_bookings_test.go`](../internal/scheduling/catalog/clients/client_bookings_test.go),
bounded export tests in
[`internal/clients/follow_ups_export_test.go`](../internal/clients/follow_ups_export_test.go),
migration `template_20200101000436_61100000-0000-4000-8000-000000000436_client_follow_ups.sql`,
and the JavaScript-enabled browser journey in
`frontend/ssr-regression-clients.test.mjs`. No real email, legal review, pilot
or representative-user validation is claimed.

## Published catalog offerings in public intake (DCS-437, 2026-12-20)

Authorized workspace owners can publish selected active catalog price options
(including configured fixed prices, manual prices, variants and eligibility)
on the public intake flow. New intake links place the opaque token in the URL
fragment and use the JavaScript-first `/intake` route; copied legacy
`/intake/$token` links remain capability-redacted and accepted. Visitors see
the exact configured fixed price, `Price on request` or `Price unavailable`
and the terms, then explicitly select one offering for the intake form; the
selection stays visible when validation fails, and the request is not a
purchase. Invalid input, unavailable or unpublished offerings, disabled links
and missing catalog/stage configuration preserve the draft and create nothing.
A valid submission stores an informational timestamped offering and price
snapshot and reviewed consent version, creates one client and first-stage
engagement through the existing intake service with the existing honeypot,
possible-duplicate flag and no automatic merge, and shows one generic
confirmation without workspace, client or submitted data. Offerings with
historical requests cannot be deleted, and authorized workspace export includes
published offerings and offering request snapshots only when their catalog,
price, currency, engagement and client access is verified. Evidence: SQLite
and PostgreSQL service/REST tests in `internal/intake` and `internal/httpapi`,
frontend server/handler tests, and JavaScript-enabled browser regression for
fragment/legacy links, fixed and manual prices, keyboard selection, narrow
layout, validation, unavailable offerings, duplicate flag, owner
publish/unpublish/disable controls and denied member access.

## Verified consent-aware email dispatch (DCS-517, 2026-12-20)

The optional Clients capability provides one server-side email dispatch boundary
for client operational and promotional mail through the workspace's explicit
Resend configuration only; SMTP, Postmark, and the instance sender are never
fallbacks. Every attempt rechecks workspace feature availability, current
recipient authority, the exact current verified address, promotional permission
and grant version where applicable, the approved operational template/lawful
basis for operational mail, and source/template eligibility inside a serializable
transaction that locks the client row. Operational mail does not require a
per-client permission grant; a recorded operational withdrawal still suppresses.
Promotional withdrawal and address changes that commit first suppress pending
queued work and prevent new sends; an already admitted in-flight or
provider-accepted request is reported honestly and cannot be recalled. Re-grant
does not revive canceled rows. Promotional bodies include a deterministic,
version-bound fragment withdrawal link whose raw token is never stored, and the
existing withdrawal service consumes it through the DCS-500 endpoint.

Dispatches keep stable idempotency keys, retry failed or ambiguous attempts only
while still eligible and within 24 hours of the local first attempt, expose
queued, dispatching, accepted, delivered, failed, unknown, suppressed, canceled
and reconciliation states, and require reconciliation rather than a new send
when the window expires or content changes. Workspace Resend responses report
provider acceptance separately from delivery. A per-workspace Resend webhook
signing secret, stored sealed with `ENCRYPTION_KEY` and configured in the
existing email settings page, protects `POST /webhooks/resend/{endpointToken}`
through the frontend public ingress and Go route. The route preserves the raw
body and `Svix-*` headers, verifies the Svix signature and five-minute
timestamp tolerance, rejects oversized bodies, deduplicates provider event ids
per workspace, and maps `email.sent`, `email.delivered`, `email.bounced`, and
`email.failed` to accepted, delivered, failed, and unknown dispatch evidence
without changing terminal states incorrectly or storing message content. The
endpoint token is redacted from Go logs and error output. Booking reminders use the boundary and
remain at-least-once; tests use deterministic provider doubles and never send
real email. Authorized bounded workspace export includes dispatch status records
without idempotency keys, request hashes, tokens, credentials, or message bodies.
The JavaScript-first client communication preference page shows the bounded
dispatch history and statuses. Evidence: dispatch, outcome, race, replay,
authorization, export, and delivery-evidence tests in
[`internal/clients/email_dispatch_test.go`](../internal/clients/email_dispatch_test.go),
[`internal/workspaceemail/resend_webhook_test.go`](../internal/workspaceemail/resend_webhook_test.go),
[`internal/clients/resend_webhook_test.go`](../internal/clients/resend_webhook_test.go),
[`internal/httpapi/core/resend_webhook_test.go`](../internal/httpapi/core/resend_webhook_test.go),
the frontend public-ingress and webhook-forwarder tests, and
reminder integration in [`internal/scheduling/reminder_test.go`](../internal/scheduling/reminder_test.go),
and the JavaScript-enabled browser journey in
`frontend/ssr-regression-clients.test.mjs`. Production provider-account evidence,
legal review, and representative-user validation remain enablement gates.

## Reviewed group session moves and reminder replacement (DCS-518, 2026-12-20)

Authorized staff review a proposed time or resource change from the existing
session detail. The proposal resolves local times with the workspace IANA zone,
rejects nonexistent times and requires an explicit offset for repeated local
times. Confirmation rechecks workspace hours, resource overlap, catalog
duration, capacity and the saved session version in a serializable transaction,
and fails closed when any reservation has recorded attendance. Active
reservations keep their identity and booking link; successful moves preserve
source and audit history in bounded export. Failed, stale, conflicting or
partially failed moves leave the session, reservations and pending reminders
unchanged and preserve the draft in the JavaScript-first session detail.

Successful moves update every confirmed reservation's pending
`group-reservation-reminder` job in the same transaction, replacing the old
start time and invalidating stale worker leases. Reservation creation, move and
cancellation keep reminders aligned; attendance cancels pending reminders.
Delivery uses the DCS-517 verified consent-aware dispatch boundary with a stable
idempotency key, source checks for the current session start and reservation
status, and the recorded reminder authority. Withdrawal, address change and
unknown provider outcomes suppress or reconcile without duplicate sends, and
no separate automatic change notice is sent; staff are instructed to notify
affected clients through an approved channel. Evidence: SQLite and targeted
PostgreSQL move, preview, conflict, attendance, concurrency, rollback and
reminder replacement tests in
[`internal/scheduling/catalog/group_session_move_test.go`](../internal/scheduling/catalog/group_session_move_test.go)
and [`internal/scheduling/group_reminder_test.go`](../internal/scheduling/group_reminder_test.go),
UI route DST/authorization tests in
[`internal/uiapi/group_session_move_test.go`](../internal/uiapi/group_session_move_test.go),
and the JavaScript-enabled browser journey in
`frontend/ssr-regression-clients.test.mjs`. Representative-user research and
feature-wide review remain outstanding.


## Promotional withdrawal and public ingress (DCS-500, 2026-12-20)

The optional Clients capability provides single-use promotional withdrawal
capability links under [ADRs 0033, 0035 and 0036](decisions/0035-self-hosted-public-ingress-and-capability-links.md).
New links carry the opaque token in the `/unsubscribe` URL fragment; the
JavaScript page reads it without sending it to the server and submits it only
on explicit POST. Tokens are stored as SHA-256 hashes, bound to the current
address, purpose and grant version, invalidated by address or grant changes,
and consumed once. Success, repeat, invalid, stale and changed-address attempts
return one generic outcome. Withdrawal history records source and time in the
existing immutable preference events and authorized export includes it without
tokens or hashes. DCS-517 still owns real dispatch integration and
dispatch/withdrawal ordering; this evidence does not claim delivery.

The frontend public ingress proxies intended Go public and machine routes over
private networking, preserves method/body/signatures/Origin, strips untrusted
forwarding headers and browser/webhook credentials, and derives source identity
from the peer connection. Keyed HMAC buckets enforce per-source, per-target and
global ceilings with bounded memory or PostgreSQL-backed limits through the
private Go store; storage failures fail closed and throttling is generic with no
raw source, token or query logging. Legacy `/intake/$token` pages receive
no-referrer headers and keyed limits.

Verified with focused SQLite and PostgreSQL service/REST tests (including
replay, concurrent withdrawal/regrant, export leakage, REST generic outcomes
and shared limiter concurrency), frontend unit/proxy/limit/handler tests,
JavaScript-enabled browser regression for fragment confirmation, keyboard
focus, repeat, stale and changed-address generic outcomes, migration and
contract generation checks, and scaffold frontend/Go generation checks.

## Approved future finance and inventory (DCS-427, DCS-502)

[ADR 0034](decisions/0034-finance-inventory-boundaries.md) records the approved
optional finance and inventory model, dependencies, privacy and provider
boundaries. This is a future implementation contract, not conformance evidence
or a claim that the capabilities exist. The owner superseded the earlier
three-of-six and third-real-case scope gates for the named DCS-427 capabilities;
a representative-user pilot remains required before sensitive production use.
Other prior decisions remain applicable except where explicitly superseded.

## Overdue receivable reminders (DCS-478, 2026-12-21)

The optional finance capability lets authorized workspace owners and administrators approve one plain-text operational email template and a deployment lawful basis before any automatic overdue reminder is scheduled. Eligible receivables with a due date schedule at most one reminder for 09:00 workspace-local time on the next local day; nonexistent local times use the first valid later time, ambiguous times use the earlier occurrence, and undated receivables schedule none. Changing the expected collection date alone has no effect. Before dispatch the finance handler atomically rechecks the receivable, current authorized outstanding balance, approved settings and lawful basis, current approving actor authority, recipient verification, recorded operational withdrawal, provider configuration, and overdue state through the DCS-517 client email dispatch boundary with a stable request key and bounded idempotent retry. Payment, cancellation, withdrawal, disabled settings, revoked authority, or other disqualifying changes suppress obsolete work; suppressed, canceled, or completed work is never revived. Ambiguous outcomes outside the provider window require explicit owner/admin reconciliation recorded as not sent. Authorized receivable and client views show pending, suppressed, accepted, delivered, failed, or unknown with safe reasons, and exports include reminder history and settings without queue, idempotency, token, or provider secrets. The JavaScript-first settings, receivable, and client status journeys cover keyboard, error, narrow, read-only, and denied states with synthetic data and a fake provider; no real send, provider-account evidence, legal review, production pilot, or representative-user validation is claimed. Evidence: [reminder service and SQLite/PostgreSQL tests](../internal/finance/receivable_reminders_test.go), [REST authorization and reconciliation tests](../internal/uiapi/receivable_reminders_test.go), migration `template_20200101000437_61100000-0000-4000-8000-000000000478_receivable_reminders.sql`, and `frontend/ssr-regression-finance.test.mjs`.

## Finance and inventory reports (DCS-467)

Authorized finance and inventory readers can view and export payments,
supported and unsupported expenses, upcoming obligations, supplier bills,
ledger movements, cash closing, and current inventory through the private UI
report routes. Exports include authorized rows matching active filters and
ordering across pages, enforce the 10,000-row and 10 MiB limits without partial
files, retain exact numeric and date fields, and escape formula-leading text
with an apostrophe as documented in [private UI API](private-ui-api.md).
Current inventory reports current units, unit cost, price, and total cost
rather than date-filtered history. Report permissions match their source
records: payables readers can view and export supplier bills without account
read, while account, inventory, and other reports keep their source read
permissions; services omit rows whose related records are inaccessible.
Evidence: [reporting CSV tests](../internal/reporting/reporting_test.go),
[finance report service tests](../internal/finance/report_test.go),
[inventory report service tests](../internal/inventory/report_test.go),
[private UI REST and CSV tests](../internal/uiapi/finance_reports_test.go),
and the no-JavaScript browser parity test in
`frontend/ssr-regression-finance.test.mjs`. SQLite and PostgreSQL service tests
share the same report cases and skip PostgreSQL when its test database is
unavailable. Representative-user validation and production enablement remain
outside this evidence.

## Transactions filters and client history (#633)

Transactions readers can filter entries by client, payment method, expense category,
direction, and inclusive occurred-on dates through web, REST, MCP, and the
remote CLI. Filters and client history use workspace-scoped shared transactions
authorization; viewers see no transactions panel. Historical disabled methods and
archived categories remain filterable. Coverage: [service](../internal/transactions/service_test.go),
[REST](../internal/httpapi/transactions_test.go), [MCP](../internal/mcpserver/transactions_test.go),
[CLI](../internal/appctl/transactions_test.go), [web](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/transactions_history_test.go),
and [browser journey](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/browsertest/transactions_history_test.go).
An independent [rendered review](https://gist.github.com/davidlondono/f2d34984b1a6d5ce10bdd5b267cdf191)
covered member, admin, viewer, and no-JavaScript flows at revision `7599a107`.
Its findings were addressed and [retested](https://gist.github.com/davidlondono/69fa859243197023093559c336a04062)
at revision `3f071e7429`. The later integrated review is recorded below.

The Transactions UX redesign was reviewed on the working tree based on
`9d40be3035`. A disposable workspace was used to inspect the owner journey at
1522×882 and 390×844, including recording a USD 125.00 cash entry and reviewing
payment-method status. A no-JavaScript invalid-amount submission retained its
draft and associated the error with the amount field. [Synthetic screenshots
and review notes](https://gist.github.com/davidlondono/5d2847e0db7b5736ad12c826d5235c35)
are retained for review. Focused Transactions browser tests, monetary and web tests,
and the UX evidence-validator tests passed. Screen-reader and contrast review
remain unverified; the evidence gate cannot judge screenshot quality.

## Transactions period totals (#632)

Owners and admins with read scope can view workspace-local month presets or
inclusive custom periods through web, REST, MCP, and the REST-only CLI.
Totals use exact decimal-string minor units, grouped by currency, method, and
expense category. Voids are excluded; refunds count as money out. Historical
categories retain their IDs and archived state. MCP output is paginated.
Evidence: [SQLite and PostgreSQL totals tests](../internal/transactions/totals_test.go),
[REST](../internal/httpapi/transactions_test.go), [MCP](../internal/mcpserver/transactions_test.go),
[CLI](../internal/appctl/transactions_test.go), and [web](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/transactions_totals_test.go).
Independent [rendered review](https://gist.github.com/davidlondono/e74ab45cfbcb70d03ef287bdd73a2edb)
and [retest](https://gist.github.com/davidlondono/9d7427e8b7469fba274faa4ba5ced163)
covered the period flow. Screen-reader and contrast review remain unverified.

## Transactions expense categories (#629)

Workspace owners and admins create, rename and archive categories; no default
categories are seeded. Staff may select an active category for money out only.
History displays the current category name after rename and archive. Category
mutations are audited. [Migration 000061](../internal/platform/database/migrations/template_20200101000101_538c01e6-16bf-47e2-8269-5ac94a72731c_transactions_categories.sql)
stores category records and entry links. Evidence: [service](../internal/transactions/service_test.go),
[PostgreSQL concurrency](../internal/transactions/postgres_test.go),
[REST](../internal/httpapi/transactions_test.go), [MCP](../internal/mcpserver/transactions_test.go),
[CLI](../internal/appctl/transactions_test.go), and
[browser journey](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/browsertest/transactions_test.go) tests. Independent
[rendered review](https://gist.github.com/davidlondono/78c346bd05478ec765bbe37f04ac95a5)
covered owner, admin, member and no-JavaScript flows; findings were fixed and
[retested](https://gist.github.com/davidlondono/eec0cf795a31500636d0fd2fb584c2fa)
at revision `e59fd05598`. Contrast was not independently verified.

## Transactions payment methods (#631)

Owners and admins can add, rename, disable, and re-enable workspace payment
methods through web, REST, MCP, and the remote CLI. Members can select enabled
methods; viewers have no transactions access. Method keys remain stable across renames.
Disabled methods remain on historical entries, and a workspace cannot disable
its final enabled method. The shared service serializes method writes per
workspace and records audit events. Migration
[000060](../internal/platform/database/migrations/template_20200101000100_12ee5478-28c4-4795-826c-e2df6db345c8_transactions_method_names.sql)
adds display names. Evidence is in the transactions, REST, MCP, CLI, and web tests.

## Scheduling resources (#579)

Booking engagement links (#598) use [migration 000049](../internal/platform/database/migrations/template_20200101000049_81721c80-1b3b-4ad3-82cf-48e987085853_scheduling_engagement.sql). Writers may set or clear a same-workspace engagement on creation or later; readers see links and engagement bookings. Evidence: [service](../internal/scheduling/service_test.go), [REST](../internal/httpapi/scheduling_test.go), and [web](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/scheduling_test.go). MCP, CLI, and WebMCP remain deferred until scheduling agent workflows are defined.

Owners and admins can create and edit workspace resources and set the IANA time
zone; members and viewers can list resources. A resource may link to a current
workspace member. [Migration 000046](../internal/platform/database/migrations/template_20200101000046_825e65d9-6939-43f5-b011-70a04d365885_scheduling_resources.sql)
defaults existing workspaces to UTC. Evidence: [service](../internal/scheduling/service_test.go),
[REST](../internal/httpapi/scheduling_test.go), and [web](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/scheduling_test.go).
The workspace export does not include these fields. MCP, CLI and WebMCP are
deferred until scheduling agent workflows are defined; realtime is unnecessary
for these ordinary configuration forms.

Owners and admins can replace weekly working hours per resource; readers can see
them in the workspace time zone. Ranges use weekday 0 for Sunday through 6 for
Saturday, and non-overlapping local 24-hour times. An empty list means no hours.
[Migration 000047](../internal/platform/database/migrations/template_20200101000047_f0aa8d03-3401-4879-8a79-b300fee0ead8_scheduling_working_hours.sql)
stores the ranges. Evidence: [service](../internal/scheduling/service_test.go),
[REST](../internal/httpapi/scheduling_test.go), and [web](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/scheduling_test.go).
The workspace export does not include these ranges; MCP, CLI and WebMCP remain
deferred until scheduling agent workflows are defined. Realtime is unnecessary
for this configuration form.

Browser review used a disposable SQLite workspace with owner and viewer roles.
At 390×844 the owner saw stacked time controls, received a focused overlap
error with the draft retained, corrected the range and saved it; the viewer saw
the Monday ranges without mutation controls. Desktop review covered saving and
overlap recovery. Review was conducted against the #582 working tree before
commit; journey, interaction, and accessibility passes were not independent.

## Scheduling bookings (#588)

With Catalog enabled, resource writers can book an active catalog entry for its
duration within working hours; resource readers can view the schedule. The
service rejects missing durations, overlaps, and out-of-hours bookings with
distinct errors. [Migration 000048](../internal/platform/database/migrations/template_20200101000048_f5a88447-4fb1-44b4-8382-1b0387e42a0c_scheduling_bookings.sql)
stores UTC instants and booked status. A booked entry cannot be deleted; it can
be archived. Evidence: [service and permissions](../internal/scheduling/service_test.go),
[PostgreSQL concurrency](../internal/scheduling/postgres_test.go),
[REST](../internal/httpapi/scheduling_test.go), and [web](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/scheduling_test.go).
Workspace export excludes bookings.
MCP, CLI, and WebMCP are deferred until scheduling agent workflows are defined;
realtime is unnecessary for this ordinary form.

Upcoming booked appointments with an engagement client email request a queued
email reminder 24 hours before the start; bookings made inside that window are
queued immediately. No engagement or client email means no reminder. Moves and
client email changes replace the pending request, while done, cancelled, and no-show outcomes cancel
it. Startup reconciles eligible upcoming bookings, including those created
before reminders were available, without requeueing an unchanged completed
request. Delivery rechecks the current booking, client email, and queue lease. Email
uses the workspace sender and the queue's retry policy. Queue delivery is
at-least-once: a crash after a provider accepts mail but before commit can send
a duplicate. Delivery holds database write locks through the provider call to
order it against moves and cancellations; on SQLite this can delay other
writes for the provider timeout. Evidence: [reminder service](../internal/scheduling/reminder_test.go).
MCP, CLI, and WebMCP have no separate reminder mutation surface.

Resource writers can record a booked booking as done, cancelled, or no-show.
Outcomes are terminal; cancelled and no-show bookings release the slot while
done bookings keep it. Readers see outcomes without mutation controls. Evidence:
[service and permissions](../internal/scheduling/service_test.go),
[REST](../internal/httpapi/scheduling_test.go), and [web](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/scheduling_test.go).
MCP, CLI, and WebMCP remain deferred until scheduling agent workflows are defined.

Resource writers can move bookings in place while preserving their duration,
resource, and catalog entry. The service applies working hours and overlap
rules and records each successful move in
[migration 000050](../internal/platform/database/migrations/template_20200101000050_a14703fe-ec4a-4072-b164-e150e0b76382_scheduling_booking_moves.sql).
Readers can view the history; cancelled and no-show bookings cannot be moved.
Evidence: [service and permissions](../internal/scheduling/service_test.go),
[REST](../internal/httpapi/scheduling_test.go), and [web](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/scheduling_test.go).
MCP, CLI, and WebMCP remain deferred until scheduling agent workflows are defined;
realtime is unnecessary for this ordinary form. Workspace export excludes bookings
and their move history.

## Engagement stages (#581, #584, #592)

Owners and admins can append, reorder, and archive workspace stages through REST
and web; readers see their order and archive state, and new workspaces start empty.
The shared service enforces workspace access and audits each action. Evidence: [service](../internal/engagement/service_test.go),
[REST](../internal/httpapi/engagement_test.go), and [web](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/engagement_test.go)
tests. Writers can create engagements for one workspace client in an open,
unarchived stage; readers can view them. Creation is audited, and archiving an
in-use stage preserves its engagements. Writers can move engagements and readers
can see permanent stage history; each move also produces a retention-bounded audit
event. The same tests cover these behaviors and retention.
The shared engagement list service provides workspace-scoped search by engagement
or client name, stage and assignee filters, and bounded numbered pages ordered by
descending ID, including archived stages. [Service tests](../internal/engagement/list_test.go)
cover authorization, isolation, filters, and pagination. The web list and board
use the shared service; no REST list route is exposed.
Workspace export includes archived stages in all profiles and engagement records
when Clients is enabled. [SQLite and PostgreSQL export tests](../internal/clients/engagement_export_test.go)
cover scoped records, action and stage history, actor IDs, and limits.
Owners and admins can set or reset the workspace work item singular and plural labels from Settings → General → Terminology. Both labels are saved together or both cleared to reset, and admins with workspace update permission see an empty-state link from Engagements when the list is empty. The shared service audits changes; [migration 000037](../internal/platform/database/migrations/template_20200101000037_48a29868-f7b0-4839-a1a9-2a8138938cde_engagement_label.sql) stores the labels per workspace and [migration 000146](../internal/platform/database/migrations/template_20200101000146_946165cc-d001-4a6e-a349-48f707266656_engagement_label_plural.sql) adds the plural label. Evidence: [service](../internal/engagement/label_test.go),
[REST](../internal/httpapi/engagement_test.go), and general settings/stage tests cover reads, writes, permissions, and reset. The labels are deleted with the workspace and are not included in export.
Next actions have text, an optional date, and an optional workspace-member owner.
Writers can change, complete, reschedule, and reopen actions; readers can view
active actions and the action queue. Dates use UTC for queue boundaries. Active
actions and action history are included in workspace export. Migration
[000053](../internal/platform/database/migrations/template_20200101000053_16bfff8b-cbc3-45f2-9358-80d6b911f700_engagement_action_completion.sql)
stores history outcomes; [000054](../internal/platform/database/migrations/template_20200101000054_c5ba5563-63bc-4c83-9c8e-3da1d44947af_engagement_action_version.sql)
retains a monotonic active-action version across replacement, clearing, and owner
removal. Completion, rescheduling, and reopening check the observed version;
ordinary action edits do not yet enforce it. See [queue tests](../internal/engagement/action_queue_test.go).
Quote status, optional amount and sent date are stored on the engagement by
[migration 000035](../internal/platform/database/migrations/template_20200101000035_10daec56-aa37-4132-a841-37688e3e644f_engagement_quote.sql).
The linked service, REST and web tests cover writes and read-only access. Quote
data follows engagement retention and is included in workspace export.
Writers can assign or clear a workspace member on an engagement; readers can see
the assignment. [Migration 000036](../internal/platform/database/migrations/template_20200101000036_97292086-17a6-4a55-8a8b-e320225c0c0f_engagement_assignee.sql)
stores the reference. The service, REST, and web tests above cover assignment.
Writers can record a signed agreement and optionally reference a workspace file;
readers see its short ID. [Migration 000039](../internal/platform/database/migrations/template_20200101000039_941c1dd0-eae6-46ba-9450-83350a8f69d6_engagement_agreement.sql)
stores the internal file key, and the [service test](../internal/engagement/agreement_test.go)
and REST and web tests above cover the behavior. Agreement data follows engagement retention.

## Client timeline REST (#575)

Clients-profile REST exposes append-only timeline list and add through the shared
clients service. `TestClientTimelineREST` covers ordered entries, corrections,
validation, missing and foreign clients, and read-only token access.

## Client timeline web slice (#576)

The client service owns append-only entries, client read/write authorization,
audit, and workspace scope. The browser renders a CSRF-protected ordinary form
and localized timeline; web route tests cover rendering, validation, correction,
and permissions. WebMCP is omitted for Clients v1 under ADR 0013. Realtime is
not needed for ordinary form submissions; persistence and deletion use the
existing client timeline service. Entries have no editable lifecycle or
asynchronous state.

## Catalog authorization and isolation (#597)

- Currency configuration is workspace-scoped and shared across Catalog and Transactions. New workspaces default to USD with two decimal places; legacy currency precision is retained. New transactions require an enabled canonical currency and compatible precision. Edits retain an unchanged legacy currency; changing currency requires an enabled canonical destination and exact conversion without overflow. A currency used in catalog prices cannot be removed.
- [Service](../internal/catalog/authorization_test.go), [REST](../internal/httpapi/catalog_authorization_test.go), and [web](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/catalog_authorization_test.go) checks cover owner, admin, member, and viewer read and write operations. [REST](../internal/httpapi/catalog_isolation_test.go) and [web](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/catalog_isolation_test.go) isolation checks use an owner of both workspaces and foreign entry and price IDs. Fixed decimal strings retain their exact value.
- Catalog entry name and duration edits use a shared monotonic revision across browser and REST. The [service](../internal/catalog/prices_test.go), [REST](../internal/httpapi/catalog_test.go), and [web](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/catalog_test.go) regression tests cover conflicts; verification is required before release.
- Verification: focused Catalog tests, Catalog profile include/omit generation, `make ci-local`, and `make verify` passed on SQLite. An initial `make ci-local` failed because new tests were not pruned from generated apps and OpenAPI generation was stale; both were corrected before the passing run.
- Limits: the in-use callback is exercised in tests but production sale linkage is deferred. Existing entries created before the price requirement can have no price rows; new entries require at least one price. Catalog MCP/CLI and sale/payment behavior are not implemented.

## Route and navigation journey verification (#431, 2026-11-18)

Scope: route families represented by the six migration commits on this branch:
workspace/home and Items (#402), clients and custom fields (#403), members and
invitations (#405), workspace settings (#406), account/security (#407), and
public/share/error routes (#409). Browser runs:
`sh scripts/playwright-smoke.sh ui.spec.mjs clients-list.spec.mjs files.spec.mjs members.spec.mjs settings.spec.mjs notifications.spec.mjs`
and `sh scripts/playwright-smoke.sh account.spec.mjs`.

- Passed: 113 browser tests; 2 notification tests skipped by their own fixture/condition. Home, Items, Clients, and Files rendered in the shared authenticated shell. Screenshots covered desktop/mobile and light/dark for Home, Items, Clients, and Files.
- Passed: direct navigation for tested route pages; Items query back/forward history; Files navigation from the workspace sidebar; active route-specific workspace navigation checked in route journeys; a viewer could download Files but had no upload controls; OIDC denied unrelated workspace access; settings permission tests kept restricted content read-only/hidden.
- Passed: keyboard skip-link focus and page controls in tested journeys; no-JavaScript workspace creation, Items forms, Clients forms, Files upload/filtering, member filtering, invitation acceptance, settings forms, and Spanish notification fallback.
- Limits: browser history was explicitly asserted for Items query state, not every route family. The navigation journeys do not exhaustively direct-link every route listed in the migration tickets or every permission/state combination. Notification read/replay tests were skipped by spec conditions. No manual assistive-technology or hardware mobile walkthrough was performed; automated browser evidence is not full WCAG certification.
- Verification: `make lint`, `make test`, and `make templ-check` passed. No route behavior change was made; the route inventory's existing major-state descriptions remain accurate. Browser details and gaps are reflected in [web behavior docs](web.md#browser-journey-coverage-reconciliation).

## Browser journey reconciliation (#454, 2026-11-17)

[Browser journey coverage reconciliation](web.md#browser-journey-coverage-reconciliation)
maps the route inventory's named route families and major states to Playwright
journeys, route tests, screenshot baselines, and explicit gaps. Representative
baselines cover workspace selection/home, Items, Clients, Members, Files,
notifications, and selected settings in desktop/mobile light/dark variants.
They do not capture every state or route.

Automated axe, keyboard/focus, accessible-name, reduced-motion, and 320px
reflow checks cover only their enumerated journeys. They do not establish full
WCAG conformance or replace assistive-technology and manual zoom checks. See
the [accessibility evidence](accessibility.md) for existing audit limits.

Dated evidence sections are append-only. New verification is recorded as a new
dated section; past dated sections are never rewritten, because each is a record
of what was verified on its date.

The [UI measurement method and asset inventory](ui-measurement.md) records the
baseline environment, screen inventory, home observation and remaining screen
measurements for issue #439. [Administration evidence](ui-measurement-admin.md)
records settings and data-management observations; [identity evidence](ui-measurement-identity.md)
records account, authentication and public-screen observations. These establish
no performance budgets and do not claim screen measurements are complete.
The [workspace journey evidence](ui-measurement-workspace.md) records request,
transfer, timing, mutation, loading and failure observations for issue #447,
with unavailable metrics and states marked explicitly.
The [reconciliation and budget recommendation](ui-measurement-reconciliation-450.md)
summarizes measured results, limitations, unverified surfaces, and budget
decisions; it does not claim implementation of proposed fixes.

The [administration measurement evidence](ui-measurement-admin.md) records the
bounded screen and state measurements for issue #448. Metrics the harness cannot
isolate remain explicitly unavailable; no budgets or performance fixes are claimed.

The [account, authentication, and public measurement evidence](ui-measurement-identity.md)
is partial for issue #449; invalid-login and password-recovery feedback and
notification SSE connection are measured. MFA, MCP consent, valid public
shares, and remaining interaction states remain unmeasured.

## Setup and authentication templ migration (#401)

Setup, sign-in, MFA, email verification, and password-reset routes render through
generated `auth.templ` views from the shared dispatcher. The route tests cover
English/Spanish setup validation, login form and recovery link, MFA TOTP and
recovery-code fallback plus localized retry, reset and verification available /
unavailable states, and ordinary form behavior. Removed embedded
`templates/auth.html`, `templates/login.html`, and `templates/setup.html`; no
route in this family calls the legacy renderer. CSRF cookies/validation, setup
availability and token checks, safe redirects, generic reset responses, and
safe failure behavior remain in existing handlers.

Verified with `make templ-check` (zero generated drift), focused
`internal/web` setup/login/MFA journey tests, and the targeted Playwright command
covering `ui.spec.mjs`, `password-reset.spec.mjs`, and
`email-verification.spec.mjs` (72 passed, 0 failed). Browser coverage includes
English/Spanish, desktop/mobile, setup validation/completion/unavailability,
login failure/accessibility, reset states, verification failure, and configured
OIDC sign-in. At this verification point, the shared dispatcher and navigation bridge
remain; workspace selection/error, members, and webhooks had legacy callers at
the #401 baseline. Later migrations are recorded below.

## Issue #408 umbrella reconciliation (2026-11-18)

The branch's nine route-family and verification commits reconcile the #408
acceptance criteria against three evidence layers:

- Route journeys (#431): browser navigation, representative states, forms,
  permissions, keyboard paths, and responsive/theme screenshots; documented
  coverage limits remain in [web journey evidence](web.md#browser-journey-coverage-reconciliation).
- Rendering and generated app (#432): `templ-check`, CSS drift, generated-app
  tests, and renderer/caller tracing; see [rendering evidence](#rendering-assets-and-generated-app-verification-432).
- Browser/accessibility journeys (#433): Playwright and automated accessibility
  smoke results, with skipped tests and scope limits recorded in
  [browser verification](#browser-verification-for-templ-route-migration-433-2026-11-18).

Production `h.render` call sites dispatch through `Handler.render`'s switch:
[`TestRenderCallSitesUseTemplSwitchCases`](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/handler_test.go)
checks each literal call name against that method's switch cases; non-literal
call names fail the check. This verifies call-site names against dispatch cases,
not renderer output. Unknown names can still reach the `html/template`
fallback. The check does not prove that every route inventory row is exercised
or cover routes that render components directly. Legacy HTML files remain
embedded for compatibility checks and the shared navigation bridge. The dated
#432 evidence below records the earlier migration boundary at that verification
point. This does not establish manual assistive-technology conformance.

## Rendering, assets, and generated-app verification (#432)

Verified on the `sc/verify-432` stack against the six route-family commits in
`origin/main..HEAD`. `make templ-check` passed with zero generated-file updates;
`make css-check` rebuilt `components.css` from pinned Tailwind CSS 4.3.5 and
daisyUI 5.8.1 and matched the committed asset byte-for-byte. The legacy
At the #432 baseline, `html/template` fallback callers included auth/setup,
selection/error, members, and webhooks. Issue #401 removed the auth/setup callers
and their three legacy templates. The remaining fallback is live for
selection/error, members, and webhooks; `templates/list-view.html` is not
included in embedded `templates/*.html` and has no runtime caller. The navigation
bridge remains used by legacy templates and is not removable yet. The
[route inventory](web.md#rendering-migration-inventory) identifies this updated
boundary.

Measured checked-in browser asset sizes (`wc -c`, bytes): app.css 26,089;
alpine-components.js 70,677; clients.css 3,905; components.css 194,843;
htmx.min.js 37,448; tokens.css 3,048; vendored
@alpinejs/csp runtime (js/alpine.min.js) 45,328. Total assets directory,
including test files and license: 421,866 bytes (import.css was deleted; its
rules were dead, never linked). No asset-size budget exists,
so these are measurements, not a budget-conformance claim.

`make template-smoke` passed: template-init generated Core+Identity+Agent app,
all generated Go tests passed including generated `internal/web`, and Core+
Identity profile docs links passed. Startup was not separately launched; the
smoke proves generated compilation/tests, not a live process readiness check.
`make lint` and `make test` passed (43 JS tests; all Go packages including
`cmd/template-init`). Playwright `components` passed 4/4 and `ui` passed 52/52,
including desktop/mobile, light/dark, English/Spanish, axe checks on enumerated
pages, OIDC, setup, login, representative workspace/Items flows, and ordinary
form fallbacks. Initial `components` invocation was blocked by occupied default
port; rerun passed using `PLAYWRIGHT_PORT=58941`.

Limits: no full browser sweep of every inventory row, manual assistive-technology
walkthrough, asset budget, or generated-app live startup/readiness check was
performed for #432. Do not infer those outcomes from these checks.

## Workspace route templ migration (#400)

Workspace selection (`/`), workspace creation and its validation rerender,
workspace home, switching, and shared navigation render through
`workspace.templ`/`navigation.templ` and generated Go views. Existing handler
coverage asserts the CSRF-protected creation form, single-workspace redirect and
creation prohibition, validation feedback, workspace home's Items link, and
native switcher. `docs/web.md` records the route inventory. The shared
`html/template` dispatcher and navigation bridge remained at the #400 baseline;
its contemporaneous statement about auth/setup, members, and webhooks is
historical, not current-state evidence.

Checks for this issue are recorded with the change: `make templ-check`,
`make lint`, `make test`, and workspace selection/home Playwright coverage.

## Browser verification for templ route migration (#433, 2026-11-18)

Ran `sh scripts/playwright-smoke.sh` against disposable SQLite fixtures: 146
passed, 0 failed, 2 skipped, across 148 collected Chrome tests. Coverage includes
English/Spanish and light/dark variants where each spec defines them, desktop
and mobile viewports, representative screenshot baselines, keyboard/focus,
reduced motion, no-JavaScript journeys, and simulated request failures. Existing
baselines matched; no screenshots were refreshed. Two notification tests were
skipped by their own conditions (no notification fixture/reconnect setup in this
run), so notification mark-read fallback and lifetime reconnect remain unverified
in this execution.

Ran `sh scripts/accessibility-smoke.sh`: both English and Spanish scans reported
zero axe violations across the runner's enumerated routes/states; its manual
contract checks for keyboard, focus, 320 CSS-pixel reflow, reduced motion, and
the accessibility tree passed. This is automated evidence only: it does not
prove WCAG conformance, cover every route/state/locale/theme combination, or
replace assistive-technology testing and 200% zoom review. The route-level
coverage map and baseline inventory are in [browser journey coverage
reconciliation](web.md#browser-journey-coverage-reconciliation).

## Profile status

| Profile | Status | Evidence |
|---|---|---|
| Core | conforming | [Foundation through delivery evidence](#phase-07-evidence) |
| Identity | conforming | [Phase 02 evidence](#phase-02-evidence) |
| Agent | conforming | [Phase 05 evidence](#phase-05-evidence) |
| Files | conforming | [Files evidence](#files-evidence) |
| Catalog | partial | Create, edit, list, archive, unarchive, and delete unused entries, and add, edit, and remove fixed and manual prices via [service](../internal/catalog/service_test.go), [PostgreSQL](../internal/catalog/postgres_test.go), [REST](../internal/httpapi/catalog_test.go), and [web](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/catalog_test.go); include/omit generation covered by `cmd/template-init/catalog_profiles_test.go`. Sale usage linkage and agent surfaces remain future work. |
| Transactions | partial | Workspace entries, owner/admin revision-checked edits with atomic per-field audit, voids, linked replacements and capped refunds use the [shared service](../internal/transactions/service.go), with [REST](https://github.com/dynamiscode/dynamis-code-apps-template/blob/5790075141e013e56b57f859e724c8d7e888d3e0/internal/httpapi/transactions.go), [web](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/transactions.go), [MCP](../internal/mcpserver/transactions.go), and [CLI](../internal/appctl/transactions.go) adapters. Edits preserve creation metadata and refund links and enforce refund integrity. [Migration 000059](../internal/platform/database/migrations/template_20200101000059_21224dd5-dacc-4e4d-96c4-099132ae2f75_transactions_corrections.sql) adds correction history. [Scaffold tests](../internal/scaffold/generate_test.go) cover selected capability assets and omission. Browser accessibility review and PostgreSQL compatibility verification remain pending. |
| Clients | partial | Create and edit clients over REST and web: [service tests](../internal/clients/service_test.go), [PostgreSQL lifecycle](../internal/clients/postgres_test.go), [REST tests](../internal/httpapi/clients_test.go), [web tests](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/clients_test.go), template-init generation tests (`cmd/template-init`). Client list, detail, and custom-field management pages use templ and shared form components; detail and field lifecycle route checks are in [client web tests](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/clients_test.go), [field tests](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/client_fields_test.go), [option tests](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/client_options_test.go), and [field-delete tests](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/client_field_delete_test.go). The list uses `clients.templ`, loads local HTMX and the shared `alpine-components.js`, and refreshes its list fragment from the `client.changed` and `resync` SSE events under `ResourcesRead`; it defers replacement while forms are focused, dirty, or submitting: [#415 evidence](https://github.com/dynamiscode/dynamis-code-apps-template/blob/a14bac99a24b89982cee64b15e41371b9d0145af/docs/clients-list-evidence-415.md), [browser coverage](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/browsertest/clients_list_test.go), [listener tests](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/assets/realtime-lists.test.mjs). Define, archive, and restore text, number, date, and yes/no custom fields over REST and web: [field service tests](../internal/clients/fields_test.go), [REST tests](../internal/httpapi/client_fields_test.go), [slot-index tests](../internal/platform/database/client_slot_indexes_test.go). Set and clear text, number, date, and yes/no values with the field type lock: [value service tests](../internal/clients/values_test.go), [typed value tests](../internal/clients/typed_values_test.go), [PostgreSQL values](../internal/clients/postgres_test.go), [REST tests](../internal/httpapi/client_values_test.go), [web tests](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/client_values_test.go). Client changes have a workspace SSE feed and list fragment: [change feed tests](../internal/clients/events_test.go), [PostgreSQL feed check](../internal/clients/postgres_test.go), [stream and fragment tests](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/clients_events_test.go), [listener unit tests](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/assets/realtime-lists.test.mjs). Single-choice fields with up to 100 options per field over REST and web, with option deletion clearing values: [option service tests](../internal/clients/options_test.go), [option ID tests](../internal/clients/option_id_test.go), [PostgreSQL options](../internal/clients/postgres_test.go), [REST tests](../internal/httpapi/client_options_test.go). Permanent deletion of an archived custom field over REST and web, clearing its values and choice options in one transaction: [field delete service tests](../internal/clients/field_delete_test.go), [REST tests](../internal/httpapi/client_field_delete_test.go), [PostgreSQL lifecycle](../internal/clients/postgres_test.go). Client archive, unarchive, and permanent client delete over REST and web, with the archived list selector: [lifecycle service tests](../internal/clients/lifecycle_test.go), [PostgreSQL archive and delete](../internal/clients/postgres_test.go), [REST tests](../internal/httpapi/client_lifecycle_test.go), [web tests](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/client_lifecycle_test.go). Client webhook events `client.created`, `client.updated`, `client.archived`, and `client.deleted` through the existing outbox, written in the change's transaction, with custom value set and clear emitting `client.updated`: [SQLite and PostgreSQL outbox tests](../internal/clients/webhook_events_test.go), [subscription test](../internal/webhooks/client_events_test.go). Client export, MCP, and `appctl` for archive and delete not implemented |
| Client timeline service | partial | Append-only manual entries, same-client corrections, read/write authorization, audit and client change events: [SQLite and PostgreSQL service tests](../internal/clients/timeline_test.go). Timeline entries are exposed through web, REST, and MCP; workspace export remains separate. |
| Clients shared list view | partial | Per-user columns and custom Client values, responsive table/card markup, sort/filter/pagination URL state, explicit-empty and typed timestamp filters, filter chips, reset actions, and viewer isolation: [web behavior tests](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/clients_test.go), [typed query tests](../internal/clients/query_test.go), [REST compatibility tests](../internal/httpapi/clients_test.go), [preference service tests](../internal/listprefs/service_test.go), and generated-profile checks (`cmd/template-init`). Required 1,000/10,000-row latency benchmarks and VoiceOver walkthrough remain pending. |
| Members shared list view | partial | Per-user email/role/created visibility, responsive shared table/card layout, email and role filters, stable sorting, full results by default, opt-in numbered paging in web and REST, separate CSRF-protected role/removal/ownership interactions, explicit confirmation controls, and user-controlled WebMCP actions: [web behavior tests](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/members_list_test.go), [mutation tests](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/members_role_test.go), [member browser coverage](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/browsertest/members_test.go), [REST behavior tests](../internal/httpapi/handler_test.go), and [preference service tests](../internal/listprefs/service_test.go). Member browser suite includes responsive/theme snapshots, no-JavaScript empty/filter states, an axe scan, action and permission states, and Spanish; it is not exhaustive accessibility coverage of every member state/locale/theme. The general accessibility-smoke route list does not itself establish member-page coverage. Required 1,000/10,000-row latency benchmarks and manual VoiceOver walkthrough remain pending. |
| Files shared list view | partial | Saved columns, typed filters, stable sorting, numbered pages, and shared responsive table/card rendering: [Files web tests](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/files_test.go), service tests and generated-profile checks. Required 1,000/10,000-row latency benchmarks and VoiceOver walkthrough remain pending. |
| Production | not applicable | No deployment serves real users or durable data |

`Production` becomes applicable only when a deployment serves real users or
durable production data and records its deployment-specific evidence.

## Required standard groups

| Standard group | Lifecycle | Phase | Status | Evidence target |
|---|---|---:|---|---|
| Purpose, modular-monolith boundaries, scaling path | bootstrap, recurring | 01 | conforming | [Architecture](architecture.md), [composition test](https://github.com/dynamiscode/dynamis-code-apps-template/blob/ed91dac54efbc4ead29909aabcf76c26bb4a74cf/internal/bootstrap/app_test.go) |
| Optional WebMCP browser enhancement | triggered, recurring | 04, 07 | conforming | [WebMCP contract](web.md#webmcp-progressive-enhancement), [browser test](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/handler_test.go), [smoke](../scripts/webmcp-smoke.sh) |
| Browser baseline surfaces | bootstrap, recurring | 02, 04, 06 | conforming | [Web routes and controls](web.md), [route handler tests](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/handler_test.go), [members and invitation browser journeys](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/browsertest/members_test.go), [workspace administration and data journeys](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/browsertest/admin_test.go) |
| English/Spanish browser and invitation localization | bootstrap, recurring | 02, 04, 06 | conforming | [Localization contract](web.md#localization), [catalog tests](../internal/i18n/i18n_test.go), [identity tests](../internal/identity/locale_test.go), [web tests](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/handler_test.go) |
| Light, dark, and system appearance | bootstrap, recurring | 02, 04, 06 | conforming | [Theme contract](web.md#theme), [theme tests](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/theme_test.go), [web tests](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/handler_test.go) |
| REST and optional Agent MCP/remote CLI interfaces | bootstrap, recurring | 03-05, 09 | conforming | REST: [OpenAPI](../api/openapi.json), [HTTP contracts](../internal/httpapi/handler_test.go), [SCIM contracts](../internal/httpapi/scim_test.go); [MCP tests](../internal/mcpserver/server_test.go); [CLI tests](../internal/appctl/run_test.go) |
| Local authentication, OIDC, MFA, and passkey service | bootstrap, recurring | 02 | conforming | [Authentication](authentication.md), [first-run browser setup tests](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/handler_test.go), [MFA service](../internal/identity/mfa.go), [OIDC tests](../internal/identity/oidc_test.go), [configuration tests](../internal/platform/config/config_test.go) |
| Optional MCP OAuth protected-resource metadata | bootstrap, recurring | 05 | conforming, off by default; trigger accepted in [decision 0007](decisions/0007-mcp-oauth-protected-resource-metadata.md) | [MCP discovery](mcp.md#protected-resource-discovery), `internal/mcpserver/oauth_test.go`, `internal/bootstrap/agent_smoke_test.go` (Agent profile only), [configuration tests](../internal/platform/config/config_test.go) |
| Built-in MCP OAuth authorization server | bootstrap, recurring | 05 | implemented behind `MCP_OAUTH_ENABLED`; expired-record pruning and accessibility-smoke evidence pending | [decision 0008](decisions/0008-built-in-mcp-authorization-server.md), [MCP OAuth](mcp.md#built-in-authorization-server), `internal/identity/mcp_oauth_test.go`, `internal/mcpserver/oauth_token_test.go`, [configuration tests](../internal/platform/config/config_test.go) |
| Permissions, roles, workspaces, invitations, sessions, tokens, SCIM provisioning, account lifecycle, preferences, and notifications service | bootstrap, recurring | 02, 09 | conforming | [Authorization and lifecycle tests](../internal/identity/service_test.go), [SCIM lifecycle tests](../internal/identity/scim_test.go), [account and notification tests](../internal/identity/account_notification_test.go), [PostgreSQL identity test](../internal/identity/postgres_test.go) |
| SQLite, PostgreSQL, migrations, and rolling compatibility | bootstrap, recurring | 01, 06 | conforming | [Database tests](../internal/platform/database/migrate_test.go), [PostgreSQL tests](../internal/platform/database/postgres_test.go), [upgrade procedure](operations.md#upgrades-and-alerts) |
| Data governance and workspace export | bootstrap, operational | 06, 07 | partial | [Data lifecycle](data-lifecycle.md), [export tests](../internal/portability/service_test.go), [account tests](../internal/identity/account_notification_test.go) |
| Per-user workspace list-column visibility preferences | triggered, recurring | 04 | partial | [Preference service tests](../internal/listprefs/service_test.go), [migration](../internal/platform/database/migrations/template_20200101000026_3bd20fbd-ca6b-4114-9ff1-59801326fae6_list_column_preferences.sql); list-specific defaults and UI integration are delivered with each list migration. |
| Configuration and secrets | bootstrap, recurring | 01 | conforming | [Configuration](configuration.md), [validation tests](../internal/platform/config/config_test.go), safe `.env.example` |
| HTTP limits, request IDs, timeouts, headers, and abuse controls | bootstrap, recurring | 03 | conforming | [HTTP component tests](../internal/httpapi/handler_test.go), [configuration](configuration.md) |
| Traces, metrics, logs, health, shutdown, and operational targets | bootstrap, operational | 06 | conforming | [Telemetry tests](../internal/platform/telemetry/telemetry_test.go), [operations and measurements](operations.md) |
| RFC 9457, collections and conditional writes | bootstrap, recurring | 03 | conforming | [API contract](api.md), [OpenAPI](../api/openapi.json), [HTTP contracts](../internal/httpapi/handler_test.go) |
| Contract lifecycle and deprecation | recurring | 03 | conforming | [Compatibility policy](api.md#compatibility), [generation drift test](../api/contract_test.go) |
| Long-running operations | bootstrap, triggered | 06 | not applicable | Current work is request-bounded; [trigger and rationale](data-lifecycle.md#portability) |
| Realtime delivery | bootstrap, recurring | 04 | conforming | [SSE contract](web.md#realtime-contract), [scope/reconnect/heartbeat/limit tests](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/handler_test.go) |
| Quotas and resource limits | bootstrap, operational | 06 | conforming | [Limit tests](../internal/httpapi/handler_test.go), [session tests](../internal/identity/service_test.go), [resource limits](operations.md#health-telemetry-and-limits) |
| Audit events | bootstrap, recurring | 02, 04, 06 | conforming | [Identity audit tests](../internal/identity/audit_test.go), [browser audit tests](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/handler_test.go), [retention tests](../internal/platform/maintenance/maintenance_test.go), [access/deletion rules](data-lifecycle.md), [decision](decisions/0006-workspace-audit-history.md) |
| Workspace webhooks | triggered, recurring | 08-09 | conforming | [Decision](decisions/0004-webhooks.md), [REST contract](api.md#webhooks), [browser contract](web.md), [service tests](../internal/webhooks/service_test.go), [handler lifecycle and delivery-redaction tests](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/webhooks_test.go), [no-key browser guard](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/browsertest/admin_test.go), [operations](operations.md#webhook-delivery) |
| Background jobs | triggered, recurring | 09 | conforming | [Decision](decisions/0005-background-jobs.md), [queue tests](../internal/jobs/queue_test.go), [migration](../internal/platform/database/migrations/template_20200101000010_bda2894a-9683-4334-8589-98c081b54c59_background_jobs.sql), [operations](operations.md#health-telemetry-and-limits) |
| Backup, restore, upgrades, RPO, and RTO | operational | 06 | conforming | [SQLite/PostgreSQL restore tests](../internal/platform/backup/backup_test.go), [operator procedures](operations.md#backup-and-restore) |
| WCAG 2.2 AA accessibility | bootstrap, recurring | 04, 07 | conforming | [Automated runner](../frontend/accessibility-smoke.mjs), [accessibility checks](accessibility.md), including workspace admin and data routes |
| Containers and deployment | bootstrap, operational | 07 | conforming | Pinned [image](../Dockerfile), [SQLite Compose](../compose.yaml), [PostgreSQL overlay](../compose.postgres.yaml), [smoke](../scripts/docker-smoke.sh), and [deployment contract](deployment.md) |
| CI, source security, container SBOM | operational | 07 | conforming | Pull requests select automatic verification tiers by changed path and always run at least one CodeQL language; newer `main` pushes cancel superseded runs, while the merge queue, scheduled and manual runs, and releases retain full verification. [CI](../.github/workflows/ci.yml), [source security workflow](../.github/workflows/source-security.yml), [dependency monitoring](../.github/dependabot.yml), [Scorecard](../.github/workflows/scorecard.yml) |
| MIT licensing, SPDX metadata, dependency attribution, and generated-repository governance | bootstrap, recurring | 07 | conforming | [Governance](governance.md), [SUPPORT](../SUPPORT.md), [LICENSE](../LICENSE), and [handoff test](../internal/conformance/handoff_test.go) |
| Documentation, context handoff, and sources of truth | bootstrap, recurring | 07 | conforming | [Router](README.md), [agent contract](../AGENTS.md), [handoff test](../internal/conformance/handoff_test.go), and permanent [skills](../.agents/skills/) |
| Testing strategy and complete template acceptance | recurring, operational | 01-09 | conforming | [Verification targets](../Makefile), [live surface smoke](https://github.com/dynamiscode/dynamis-code-apps-template/blob/ed91dac54efbc4ead29909aabcf76c26bb4a74cf/internal/bootstrap/agent_smoke_test.go), [queue tests](../internal/jobs/queue_test.go), [accessibility smoke](../scripts/accessibility-smoke.sh), and [container smoke](../scripts/docker-smoke.sh) |

A group becomes `conforming` only when every applicable requirement in its
linked standard subsection passes and evidence is linked here. Use
`exception` only with an approved record under `docs/decisions/exceptions/`.

## Deferred capabilities

These capabilities and their triggers are tracked below. An accepted architecture
does not by itself establish implementation.

| Capability | State | Trigger |
|---|---|---|
| Versioned release publication | deferred | Re-enable only after #355 controls and #357 merge-authorized publication evidence are complete and reviewed |
| Webhooks | conforming | External consumers required delivery; accepted in [decision 0004](decisions/0004-webhooks.md) |
| Background jobs | conforming | Bounded webhook delivery requires durable retry and lease ownership; see [phase 09 evidence](#phase-09-evidence) |
| Shared event broker | deferred | Cross-replica delivery cannot use the database safely |
| Object storage | conforming | Files profile accepted; [Files evidence](#files-evidence); [S3 conformance evidence](#object-storage-s3-conformance-evidence) |
| SCIM | conforming | Enterprise provisioning accepted and implemented in Phase 09 |
| MFA and passkeys | conforming | MFA and passkey identity flows accepted and implemented in Phase 02 |
| Feature flags | deferred | Staged rollout, kill switches, or targeting is required |
| AsyncAPI | deferred | A public asynchronous contract exists |
| A2A | deferred | The product hosts an independent communicating agent |
| GraphQL | deferred | Measured client-query needs exceed REST |
| gRPC | deferred | Typed streaming or throughput justifies another contract |
| Redis or cache | deferred | Measured latency or coordination cannot be solved by the app or database |
| Kubernetes | deferred | Deployment scale or organization policy requires orchestration |
| Billing | deferred | The product sells metered or subscription access |
| Search engine | deferred | Database search fails measured relevance or scale needs |
| Internal AI | partial | Owner workspace AI settings (DCS-485), durable private assistant conversations (DCS-486), private conversation management with author-only search/pagination, rename, deletion with cancellation reconciliation and deletion-pending status (DCS-487), and owner-only role/individual AI access grants with model allowlists, reasoning choices, member defaults, per-conversation overrides, explicit reselection, and revocation cancellation of active runs and pending approvals (DCS-488), and labeled removable record/list reference chips with shared route filter validation, server-side current-authorization re-resolution, safe unavailable states and worker context wiring (DCS-490), and monthly workspace and per-member USD caps with 00:00 UTC first-of-month reset, owner-lowerable request/output/input bounds, fail-closed model pricing, serializable worst-case reservations against both caps, authoritative usage reconciliation, held unknown/overage charges, owner usage and member own-allowance display (DCS-489) are implemented behind the optional AI capability, which requires Identity and omits AI routes, workspaceai/assistant packages, worker command, configuration and Temporal dependencies when unselected. App DB stores author-private conversations, messages, runs, persisted events, durable start intents/run IDs, hash-only session/actor/workspace/run-scoped delegations (15-minute cap and never beyond session), idempotent operation records, unknown/held outcome fields, and deletion tombstones; list rows expose latest run status and deletion state, and deleting an active conversation stops new work, requests cancellation, waits for the worker result before removing primary content, keeps deletion pending when reconciliation is required, and preserves independent audit events. Send records state before dispatch; duplicate start/reconnect reuse the same run; stop prevents new work without claiming undo; ambiguous dispatch/provider outcomes stay outcome_unknown with reserved budget held. A separately deployed `cmd/assistant-worker` uses pinned Temporal Go SDK v1.53.0 (workflow history only opaque IDs/codes) and a OpenAI Responses foreground streaming adapter with `store:false` and validated complete tool calls; tests use Temporal testsuite and a deterministic fake provider. The BFF proxies authenticated SSE without buffering. Real-user activation remains closed until DCS-504 verifies provider, Temporal persistence/recovery, retention and deployment guarantees; [ADR 0029](decisions/0029-ai-integration-amendment-proposed.md) remains the architecture decision and mandatory approvals are unchanged. Authorized read tools (DCS-491) use a shared catalog independent of the optional MCP profile, filtered by live role, membership, workspace capability and owner AI policy, rechecked on every execution, and invoked only through named workspace-scoped Go use cases; activity persists pending/completed/failed/unknown states with on-demand redacted details and audit. Platform-maintained skills are owner-enabled guidance only and cannot grant authority or override system policy. Evidence: [service/auth/isolation/operation tests](../internal/assistant/service_test.go), [conversation management tests](../internal/assistant/conversation_management_test.go), [tool tests](../internal/assistant/tools_test.go), [provider tests](../internal/assistant/provider/provider_test.go), [Temporal workflow tests](../internal/assistant/worker/workflow_test.go) and [tool workflow tests](../internal/assistant/worker/tools_test.go), [private UI/worker/stream tests](../internal/uiapi/assistant_test.go), [workspace AI settings and skill tests](../internal/workspaceai/service_test.go), and [client](../internal/clients/assistant_usecases_test.go)/[transaction](../internal/transactions/assistant_usecases_test.go) tool provider tests. DCS-488 focused tests: [workspaceai](../internal/workspaceai/access_policy_test.go), [assistant](../internal/assistant/access_policy_test.go), [private UI](../internal/uiapi/ai_settings_test.go), [frontend helper](../frontend/src/lib/ai-settings.test.mjs); DCS-487 frontend tests: [draft helper](../frontend/src/lib/assistant-drafts.test.mjs), [BFF conversation management](../frontend/src/server/assistant-conversations.test.mjs); AI stays disabled for real users until the release verification gate is accepted. Require-approval proposals (DCS-492) persist exact action arguments, target summary, consequences and record preconditions in `ai_approvals`; supported write tools (`clients_update`, `transactions_update`) are exposed only when currently authorized and never execute from the worker. Decision and dispatch recheck the live session, membership, role, permission, AI enablement, mode, run state and record state; changed state supersedes the stale card with a fresh pending proposal, lost access/disable/membership removal cancels pending approvals without revival, duplicate decisions and retries execute once, and ambiguous outcomes remain unknown without retry. Approvals audit proposal/decision/cancel/outcome atomically with local mutations and omit sensitive arguments and prompts; owner-granted Auto mode (DCS-493) adds separate role/individual Auto grants with affected-user confirmation and audit, conversation mode binding with safe Require approval fallback on revocation or demotion, versioned server-side action classification where only ordinary writable tools run automatically while high-risk and unclassified actions still require exact approval, and automatic dispatch that rechecks live session, membership, role, AI access, Auto grant, permission, arguments and record state, uses idempotent operation IDs, records automatic/approved/denied/failed/unknown audit outcomes and never blindly retries unknown outcomes while existing MCP approvals remain unchanged. Owner-granted Unrestricted mode (DCS-494) requires both Auto and Unrestricted grants with affected-member review, confirmation and audit; explicit per-conversation activation with a warning naming the conversation and consequences; return to Require approval on conversation switch, revocation, loss of Auto, demotion, membership removal or AI disable without reviving canceled work or approvals; and no automatic Unrestricted execution without a security-approved, workspace-enabled, named-member-granted catalog entry; every other action, including ordinary, high-risk, unclassified and non-delegable controls, requires exact human approval. The DCS-496 modification-action catalog, two-level workspace enablement and named-member grants, dispatch rechecks and audit are implemented with real-user activation closed by default until the security owner records per-action acceptance and the DCS-504 deployment gate passes. Evidence: [unrestricted grants tests](../internal/workspaceai/unrestricted_mode_test.go), [unrestricted mode tests](../internal/assistant/unrestricted_mode_test.go), [unrestricted panel test](../frontend/src/components/AssistantPanel.unrestricted.test.mjs), and [approval lifecycle tests](../internal/assistant/approvals_test.go), [PostgreSQL seam test](../internal/assistant/approvals_postgres_test.go), [worker pause test](../internal/assistant/worker/tools_test.go), and [private UI approval tests](../internal/uiapi/assistant_test.go). AI action audit (DCS-497) extends the existing permission-gated workspace audit history with sanitized assistant action, approval decision, mode, exception-use and outcome data (denied, pending, successful, failed, unknown) while keeping the 100-event cap, `audit:read`, workspace isolation, 365-day retention and conversation-deletion survival; prompt/completion content and sensitive arguments are never projected. Evidence: [audit projection tests](../internal/identity/audit_test.go), [assistant audit metadata tests](../internal/assistant/audit_history_test.go), [private UI audit tests](../internal/uiapi/audit_history_test.go), [frontend helpers](../frontend/src/lib/audit-history.test.mjs), and rendered-browser evidence in [DCS-497](https://github.com/dynamiscode/dynamis-code-apps-template/blob/a14bac99a24b89982cee64b15e41371b9d0145af/ux-evidence/dcs-497/evidence.md). DCS-498 retention and recovery: fixed 90-day inactivity expiry measured from user/assistant activity (pending approval alone does not reset it), durable workspace+conversation tombstones and stable deletion identities, membership-removal and workspace-deletion lifecycle hooks, deletion-pending reconciliation that keeps private content hidden and preserves unknown/held billable state until known terminal outcomes, restore-time tombstone replay with a hash-only proof and AI disabled unresolved-recovery state, separated 365-day audit retention, workspace-export exclusions, and operator `cmd/assistant-maintenance` commands are implemented and tested with SQLite plus PostgreSQL session/approval seams; [retention/restore tests](../internal/assistant/retention_test.go), [membership/workspace hooks](../internal/identity/lifecycle_hooks_test.go), [PostgreSQL retention test](../internal/assistant/retention_postgres_test.go), [portability exclusion tests](../internal/portability/service_test.go), and [frontend retention copy tests](../frontend/src/lib/assistant-retention.test.mjs). DCS-505 adds the operator-run `cmd/assistant-verify` harness, [AI deployment verification runbook](ai-deployment-verification.md), and deterministic [harness tests](../internal/assistant/verify/verify_test.go) for non-secret versions/topology/config, activation-gate closure, AI-disabled usability, provider review checklist, backup/restore/retention/recovery, security and budget checklist items, explicit provider smoke opt-in, and report redaction; the harness never accepts release evidence or opens the gate. Real-user AI activation and actual encrypted backup/restore, provider retention and Temporal deployment verification remain the DCS-504 release gate. |
| Workspace domains and routing | deferred | Users require workspace-specific domains or URLs |
| Public sharing or guest access | deferred | Files, general public APIs, guest collaboration, or other resource types require a separate accepted contract. Narrow promotional withdrawal is implemented (DCS-500); customer paths remain recorded in [decision 0033](decisions/0033-customer-public-access.md). |
| Public intake | partial | Hashed link management with encrypted token retrieval for workspace administrators (migration 000055); legacy hash-only links remain usable but require rotation for retrieval. Public web and REST submission create a client, first-stage engagement, staff notifications, and a queued email atomically; possible duplicates are flagged: [service tests](../internal/intake/submission_test.go), [web tests](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/intake_test.go), [REST tests](../internal/httpapi/intake_test.go). |
| Showcase items (`CompanySite` profile) | deferred | Accepted showcase decision; see [decision 0014](decisions/0014-showcase-items.md) (proposed) |
| Fine-grained permissions | deferred | Baseline roles cannot express a measured requirement |
| External-issuer OAuth access tokens for MCP | deferred | An accepted requirement needs `/mcp` to accept access tokens from an external authorization server; see [decision 0007](decisions/0007-mcp-oauth-protected-resource-metadata.md) |
| Email providers | deferred | A workspace needs an HTTP email provider beyond Resend and Postmark. Per-workspace SMTP (issue 203), Resend (issue 204), and Postmark (issue 205) are implemented; each further HTTP provider needs its own contract and evidence. Architecture is accepted in [decision 0009](decisions/0009-workspace-email-settings.md). |
| Encryption key rotation command | deferred | Stored provider credentials must be re-encrypted under a new key after a compromise or policy change. Design is accepted in [decision 0009](decisions/0009-workspace-email-settings.md); no rotation command exists yet. |
| TanStack Router pathless layouts (`_layout`) | deferred | No current route needs a pathless layout (route-tree audit: 0 consumers). Revisit when a named pair of sibling routes shares one layout component that must not add a URL segment, where existing path-segment layout routes cannot express it without changing public URLs (ROUTER-04; conversion is UNBLOCK-D5) |
| TanStack Router optional path params | deferred | No current route has an omittable path segment (0 consumers). Revisit when a named segment must be optional in a shareable, bookmarkable URL — both URL forms specified, with direct-load and no-JS behavior defined — rather than separate routes or a search param (ROUTER-04) |
| TanStack Router splat / catch-all routes (`$_`, `$$`) | deferred | No current route uses a splat or catch-all (0 consumers; 404 handled by the root `notFoundComponent`). Revisit when a named section requires a section-level 404 distinct from the root boundary that per-route `notFoundComponent`/`notFound()` cannot express (ROUTER-04) |
| TanStack Store cross-route client state (`@tanstack/store` / `@tanstack/react-store`) | deferred — rejected-until-trigger | No shared client state exists today: 2026-12-11 census NO-GO — 0 `createContext`/`useContext` hits and 0 cross-route consumers in `frontend/src`; all state is component-local `useState` (form/UI fields, ~486 hits across 65 files) beyond the SSR loader shell + URL search (STORE-08). Revisit only when the UNBLOCK-R301 threshold is met: a named state with ≥2 non-co-mounted consumers plus measured prop-drilling, remount, or refetch pain (UNBLOCK-R306); SSR singleton-leak-safe per-request instantiation must be proven before adoption (STORE-06) |
| TanStack Store direct dependency policy (`@tanstack/store` / `@tanstack/react-store`) | deferred — transitive-only until consumer | `@tanstack/store@0.11.3` and `@tanstack/react-store@0.11.4` are present only transitively (via Pacer); no direct dependency and no `createStore` consumer in `frontend/src`. Revisit only when a named Store consumer lands (the UNBLOCK-R301 threshold and leak-safe per-request instantiation per STORE-06); in that same change add both as exact-pinned direct dependencies — never import transitively hoisted copies (UNBLOCK-C1) |
| TanStack Pacer store-backed hooks (`useDebouncedValue`, `useAsyncDebouncer`, and peers) | allowed — hooks only, no module-scope stores | The transitive `@tanstack/store@0.11.3` plus installed `@tanstack/react-pacer` make Pacer store-backed framework hooks available without a direct Store dependency; working instance: `useAsyncDebouncer` for picker search in `frontend/src/routes/workspaces/$workspaceId/engagements/new.tsx`. Allowed: Pacer-internal store-backed hooks. Not allowed: app-level module-scope singleton `createStore` — under SSR-always it is shared across requests and leaks per-user state (STORE-06); any future app store must be per-request instantiated and proven leak-safe first (UNBLOCK-C7) |
| Private UI API list facets (`facets`, exclude-self-filter counts) | implemented | [ADR 0022](decisions/0022-additive-private-ui-api-evolution.md) accepted 2026-12-11; additive `facets` (`{value,count}` per dimension, exclude-self-filter) landed on the engagements/transactions/clients list responses with OpenAPI, contract prose, and generated types in the same change set (UNBLOCK-A8/A19) |
| Private UI API transactions summary (`summary[{currency,direction,count,amountMinor}]`) | implemented | [ADR 0022](decisions/0022-additive-private-ui-api-evolution.md) accepted 2026-12-11; additive `summary` over the full filtered set landed on the transactions list response with existing void semantics preserved and OpenAPI, contract prose, and generated types in the same change set (UNBLOCK-A9/A19) |
| Private UI API per-resource peek operations (`POST .../check`) | implemented | [ADR 0022](decisions/0022-additive-private-ui-api-evolution.md) accepted 2026-12-11; three read-only session + CSRF peeks landed (`settings/invitations/check`, `settings/transactions/categories/check`, `settings/transactions/payment-methods/check`; no writes, audit, or secrets) with OpenAPI, contract prose, and generated types in the same change set (UNBLOCK-A14/A15/A19) |
| Private UI API client-fields batch create (`POST .../client-fields/batch`) | implemented | [ADR 0022](decisions/0022-additive-private-ui-api-evolution.md) accepted 2026-12-11; atomic one-transaction batch create (field plus options, blind-success concealment preserved, existing endpoints untouched) landed with OpenAPI, contract prose, and generated types in the same change set (UNBLOCK-A17/A19) |
| TanStack DB (`@tanstack/db` / `@tanstack/react-db`) | deferred — rejected-after-spike | 2026-12-11 A3 spike NO-GO: 1/5 GO criteria met — hydration 1.36x plus refetch, retention growth, and rc API churn (DB-01/DB-06). Revisit only when upstream reaches stable v1, Go predicate/count endpoints land (A8-class; gated by [ADR 0022](decisions/0022-additive-private-ui-api-evolution.md)), and a re-spike passes; until then no direct dependency and no collections in `frontend/src` |
| TanStack DB offline persistence + queued mutations — browser SQLite store (DB-10 / UNBLOCK-R312) | deferred — rejected-pending-trigger | No browser SQLite persistence of Go rows and no offline mutation queue today: duplicating the Go source of truth in browser storage risks stale cross-workspace rows, and an offline queue conflicts with the native `FormData` no-JS submit invariant and session/CSRF flow (DB-10). Trigger (all required, UNBLOCK-R312): (a) a named offline consumer with measured offline-submit demand, (b) an accepted purge/isolation policy — purge on sign-out/account switch, cross-workspace storage isolation, quota and retention bounds (UNBLOCK-B1/B4 class), and (c) the UNBLOCK-R310/R309 chain GO. If the trigger ever fires, only the queued-mutation form is in scope: mutations queue client-side for later replay against Go authority; Go SQLite/Postgres stays the sole source of truth and no synced row copy is retained in the browser |
| TanStack DB local collections — IndexedDB / LocalStorage / LocalOnly (DB-08 / UNBLOCK-A6) | deferred — rejected-pending-trigger | 2026-12-11: no named consumer for DB local collections — form drafts use hand-rolled `sessionStorage`, list preferences persist via Go list-views, and `LocalOnly` in-memory collections overlap TanStack Store (DB-08). Trigger: a named consumer with measured need that existing `sessionStorage`, Go list-views, or Store cannot satisfy; until then no local DB collections in `frontend/src` |
| TanStack Frame (MISC-01 / UNBLOCK-R401) | deferred — trigger not met 2026-12-11; recommend back-to-rejected | Dated watch 2026-12-11 of https://tanstack.com/libraries : Frame is NOT listed among the 20 libraries (Start, Router, Redact, Query, DB RC, AI fresh, Store alpha, Table fresh, Charts, Form, Markdown, Highlight, Virtual, Pacer beta, Hotkeys beta, Intent alpha, Oracles alpha, Devtools alpha, Config, CLI alpha). No `tanstack.com/frame` consumer exists in this repo. Trigger fires only if Frame appears on that list AND a named consumer route is identified; re-fetch and record a dated verdict before any spike (UNBLOCK-R402) |
| TanStack CLI (MISC-06 / UNBLOCK-R413) | deferred — trigger not met 2026-12-11; recommend back-to-rejected | Dated watch 2026-12-11 of https://tanstack.com/libraries : CLI is still labelled "CLI alpha" — the alpha tag has NOT dropped. Second conjunct also fails: no second app exists to scaffold (current app already scaffolded, 91 routes). Trigger fires only when (a) the libraries list drops the alpha tag AND (b) a named second application to scaffold is recorded; both are required before any CLI spike (UNBLOCK-R414) |
| TanStack Builder (MISC-14 / UNBLOCK-R417) | deferred — trigger not met 2026-12-11; recommend back-to-rejected | Dated watch 2026-12-11 of https://tanstack.com/libraries : Builder is NOT among the 20 libraries; it appears only as a Tools footer link (https://tanstack.com/builder), not a shipped library package. No consumer surface is named in this repo: no docs-example/playground surface requiring shareable runnable TSX with zero server/secrets code has been specced (UNBLOCK-R417 requires that named surface plus an explicit browser-only/no-secrets confirmation). Trigger fires only when such a surface is named; until then no Builder spike (UNBLOCK-R418) |
| TanStack Virtual window scrolling (`useWindowVirtualizer`, VIRTUAL-10 / UNBLOCK-R208) | permanently closed — rejected-by-fact | Closed 2026-12-11 (UNBLOCK-R208): every long list is a page-at-a-time SSR list (≤100 rows; clients/files/members/transactions/engagements paginated, notifications 20/page, audit cap 100) inside the app shell; window virtualizing would break native find/print and the no-JS invariant. Revisit ONLY via UNBLOCK-R209 when a product spec names a genuinely window-scrolled, unbounded (>100-row) surface with find/print/no-JS behavior defined — absent that named surface this row stays closed |
| TanStack Virtual grid / lanes (VIRTUAL-11 / UNBLOCK-R208) | permanently closed — rejected-by-fact | Closed 2026-12-11 (UNBLOCK-R208): the only grid-like surface is the engagement board (≤25 cards per column, horizontal flex); no 2-D data grid exists and masonry lanes have no consumer. Revisit ONLY via UNBLOCK-R209 when a product spec names a 2-D grid surface whose cell count makes plain SSR rendering untenable |
| TanStack Virtual horizontal scrolling (VIRTUAL-12 / UNBLOCK-R208) | permanently closed — rejected-by-fact | Closed 2026-12-11 (UNBLOCK-R208): horizontal containers hold ≤25 board columns/cards or ≤100 table rows (`overflow-x-auto` wrappers); nothing horizontal exceeds the paginated caps. Revisit ONLY via UNBLOCK-R209 when a product spec names a horizontal surface with >100 items requiring virtualized rendering |
| TanStack Virtual chat/log anchoring (VIRTUAL-15 / UNBLOCK-R208) | permanently closed — rejected-by-fact | Closed 2026-12-11 (UNBLOCK-R208): no chat/log stream UI exists; nearest feeds (notifications, clients SSE) reload the current capped page (20/100 rows) and never append an end-anchored stream. Revisit ONLY via UNBLOCK-R209 when a product spec names an end-anchored append stream (chat/log) surface; SSE page reloads do not qualify |
| SPA mode / SSR-invariant repeal (START-22 / UNBLOCK-R6) | deferred — exception drafted, unsigned | Draft exception [2026-12-11-spa-mode-ssr-invariant.md](decisions/exceptions/2026-12-11-spa-mode-ssr-invariant.md) is PROPOSED and unsigned; it authorizes nothing. Signing requires the R6 evidence bar (measured SSR cost saved + auth-gated first-hit behavior proven on one public-route spike) and security-owner approval; a permanent repeal then belongs in an ADR amendment to [0021](decisions/0021-tanstack-start-frontend.md), not in the exception |
| Mutation-only submit / no-JS-invariant repeal (QUERY-22 / UNBLOCK-R7) | accepted — migration in progress | [ADR 0036](decisions/0036-javascript-first-interactions.md) accepted 2026-12-20 removes mandatory no-JavaScript behavior and directs immediate JavaScript-first migration across root and starter/capability templates. The unsigned no-JS exception draft is obsolete; no separate exception is needed. Remove native fallback actions/handlers and replace no-JS tests with JavaScript-enabled coverage while keeping SSR and server security boundaries. |
| List page-cap raise to >500 rows (VIRTUAL-03..08 / UNBLOCK-R202) | deferred — no cap raise, 2026-12-11 | Per-surface evidence from UNBLOCK-R201: every bounded surface cannot reach 500 rows today — audit history cap 100, notifications 20/page (100 max), clients/files/members/transactions/engagements paginated at ≤100 rows/page, engagement board ≤25 cards per column, webhook deliveries cap 100, home activity 5 — so no cap raise is justified for them now. `catalog`, `invitations`, and `managed-workspaces` are unbounded loaders whose production row counts are unknown; production telemetry (UNBLOCK-R210) is needed before any per-surface cap-change ADR. Trigger: telemetry records a per-surface production count above 500 (with Gate G measurement under UNBLOCK-R201), then an accepted per-surface ADR raises the limit or adds an additive cursor/stream endpoint under [ADR 0022](decisions/0022-additive-private-ui-api-evolution.md) (proposed) while preserving URL pagination for no-JS; the unbounded surfaces are exempt from a Go change |
| TanStack Pacer Lite (`@tanstack/pacer-lite`, PACER-08 / UNBLOCK-R315) | permanently closed — rejected-by-fact | Closed 2026-12-11 (UNBLOCK-R315): this app is not a published npm library (`frontend/package.json` sets `"private": true`), and Pacer Lite targets library authors; the installed full Pacer debouncer already covers the consumer. Revisit ONLY if this repository becomes a published library, or upstream ships a Lite-only feature a named consumer here requires |
| TanStack AI (MISC-02, MISC-03, MISC-04 / UNBLOCK-R403) | deferred — not adopted | As of 2026-12-11 no named product feature required TanStack AI: 0 `@tanstack/ai*` dependencies or AI routes, and no requirement naming a route, data classes sent to a provider, retention, workspace authorization, cost/rate cap, and success metric had been recorded (UNBLOCK-R403). Approval of the scoped DCS-483 feature in [ADR 0029](decisions/0029-ai-integration-amendment-proposed.md) does not adopt TanStack AI; MISC-02, MISC-03, and MISC-04 remain deferred. |
| Publishable package / TanStack Config + Intent maintainer mode (MISC-05, MISC-07 / UNBLOCK-R410) | deferred — publish decision not made, 2026-12-11 | As of 2026-12-11 no package is named: this is a private single app (`"private": true`, npm `package-lock.json`), so no publishable-package decision exists (UNBLOCK-R410 requires an ADR naming ≥1 package, its consumers, and a versioning policy). Until such an ADR is recorded, TanStack Config adoption stays blocked and Intent maintainer mode stays blocked; Intent consumer adoption still requires a named skill-shipping dependency (UNBLOCK-R415) |

When a trigger is accepted, record the requirement and architecture decision,
then update implementation, contracts, tests, operations, and this ledger
together.

## Phase 01 evidence

Verified 2026-08-25 with Go 1.27.0 and PostgreSQL 14.24:

- `go test ./...`
- `go vet ./...`
- `go test -race ./...`
- full race suite with `POSTGRES_TEST_URL` against an isolated PostgreSQL
  database
- built server startup, SQLite file creation/migration, and SIGTERM shutdown

## Phase 02 evidence

Verified 2026-08-25 with Go 1.27.0 and PostgreSQL 14.24:

- atomic first-owner environment, local loopback browser-setup, protected remote browser-setup, and CLI smoke with no default credentials
- complete owner/admin/member/viewer, missing-membership, wrong-workspace,
  token-scope, role-change, credential-revocation, and final-owner matrix
- MFA enrollment, optional-user login, policy enforcement, challenge expiry,
  recovery, replay, and redacted audit coverage
- invitation expiry, duplicate prevention, resend rotation, acceptance,
  single-use, revocation, existing-account, and safe-error checks
- OIDC discovery plus state, browser session, S256 PKCE, nonce, provider,
  redirect, code, issuer, audience, signature, expiry, verified-email, replay,
  SSRF, and explicit-linking checks
- plaintext-secret absence and full session, invitation, token, audit, and OIDC
  transaction lifecycle on SQLite and isolated PostgreSQL
- `go test ./...`
- `go vet ./...`
- `go test -race ./...` with `POSTGRES_TEST_URL`
- browser login, workspace creation, member/invitation/token/session controls,
  OIDC linking entry point, and export route use the shared services

## Phase 03 evidence

Verified 2026-08-25 with Go 1.27.0 and PostgreSQL 14.24:

- HTTP component and contract tests cover request correlation, security
  headers, time/body limits, health semantics, safe failures, workspace
  authorization, abuse controls, pagination, conditional writes, and
  idempotency
- item lifecycle and migrations pass on SQLite and isolated PostgreSQL
- `go generate ./api` followed by a clean generated contract diff
- bearer identity endpoints cover members, ownership, invitations, tokens, and
  sessions; workspace list/create remain intentionally browser-only
- `go test ./...`
- `go vet ./...`
- `go test -race ./...` on SQLite and with `POSTGRES_TEST_URL`
- built server listener, live/ready requests, and SIGTERM graceful shutdown

## Phase 04 evidence

Verified 2026-08-25 with Go 1.27.0, PostgreSQL 14.24, HTMX 2.0.4,
axe-core 4.10.2, Chrome, and VoiceOver:

- item create, stable list, get, conditional update, permanent delete,
  workspace isolation, audit, redacted change events, and event retention on
  SQLite and isolated PostgreSQL
- full-page and HTMX fragment behavior, ordinary form fallback, session-bound
  CSRF, authorization, escaped output, validation, and safe errors
- browser surfaces cover workspace creation in multi mode, baseline identity management,
  invitation registration/acceptance, one-time token display, sessions,
  security linking, and export download
- SSE scope, initial/expired resync, valid reconnect replay, stable versioned
  payloads, heartbeat, lifetime, concurrency rejection, and redaction under
  the race detector
- zero axe violations on sign-in, workspace, items, and item-validation flows;
  keyboard, focus, 320 CSS-pixel reflow, reduced motion, accessibility-tree,
  and VoiceOver checks passed
- workspace home provides Items and Settings destinations; feature navigation keeps
  Home above Items in the workspace sidebar and anchors Settings
  at the bottom; nested Settings routes show only their members/invitations,
  API-token, and export sub-items; Items provides a Back to Workspaces link to
  the workspace selector and Settings provides a Back to home link to the current
  workspace home; current-page state and
  responsive keyboard/touch targets remain covered; destructive item actions have
  explicit confirmation and realtime status feedback
- optional WebMCP page markers, explicit tool schemas, secret/hidden-field
  exclusion, safe preparation, focus, and non-submission checks are covered by
  the browser contract test and conditional Selenium smoke
- `go test ./...`
- `go vet ./...`
- `go test -race ./...` on SQLite and with `POSTGRES_TEST_URL`
- reproducible `go generate ./api`

## Phase 05 evidence

Verified 2026-08-25 with Go 1.27.0 and PostgreSQL 14.24:

- current stateless MCP discovery and bounded legacy initialization;
  authentication, read/write scopes, revoked tokens, exact Origins, no session
  IDs, stable schemas and annotations, approval signals, bounds, safe errors,
  wrong-workspace denial, and redacted tool audits
- REST-only CLI create/list/get/update/delete integration with JSON stream
  separation, exit statuses, bounded timeouts/responses, redirect rejection,
  and credential-safe errors
- live token creation, REST, CLI, MCP negotiation, and MCP tool call through
  one shared item use case
- production-source scans show no direct database or arbitrary shell path in
  MCP; the CLI dependency graph contains neither application services nor
  database packages
- `go test ./...`
- `go vet ./...`
- `go test -race ./...` on SQLite and with `POSTGRES_TEST_URL`
## Phase 06 evidence

Verified 2026-08-25 with Go 1.27.0, SQLite, PostgreSQL 14.24, and native
`pg_dump`/`pg_restore`:

- W3C-correlated server/client traces, metrics, structured logs, telemetry
  redaction, readiness, shutdown, request/session/stream/storage/export limits
- authorized versioned workspace export, wrong-workspace denial, explicit
  exclusions, audit outcomes, permanent item deletion, and documented import
  and identity-lifecycle boundaries
- browser export download is exposed while backup, restore, maintenance,
  import, audit administration, and deletion remain outside browser scope;
  owners/admins have a separate redacted read-only audit history page
- transaction-safe retention, interrupted migration rollback, checksummed
  SQLite snapshot and PostgreSQL dump, isolated known-record restore, and
  stale/corrupt evidence rejection
- measured SQLite server footprint and load with documented alert thresholds
- `go test ./...`, `go vet ./...`, `go test -race ./...`, reproducible
  `go generate ./api`, and a full race suite on isolated PostgreSQL

## Phase 07 evidence

Verified 2026-08-25 with Go 1.27.0, Docker Desktop, PostgreSQL 14.24,
Trivy 0.74.0, govulncheck 1.7.0, actionlint 1.7.12, Chrome, and Node 24:

- pinned minimal image built as UID/GID 65532 with executable health check,
  OCI metadata, 32.5 MB local runtime size, and persistent SQLite storage
- 2026-08-27 change verification passed bounded JSON/CSV item import,
  authorization, rollback, limits, audit outcomes, deterministic demo seeding,
  full Go tests, vet, race tests, command builds, and generated-app smoke;
  isolated PostgreSQL verification was unavailable in this environment
- clean Compose smoke proved health, environment first-owner bootstrap, browser login,
  useful item creation, restart, and persistent recovery; PostgreSQL overlay
  separately migrated, bootstrapped, restarted, and became ready
- full race suite passed on SQLite and isolated PostgreSQL, including
  interruption-safe migrations and known-record backup/restore
- live test proved browser login, authenticated REST, REST-only CLI, MCP
  initialization/tool call, and SSE notification through shared use cases
- generation replaced module, display, image, package, telemetry, API,
  configuration, documentation, repository, security, ownership, and branding
  identifiers; composed Core and required Identity, physically omitted the
  optional Agent implementation when unselected, and retained the Agent MCP
  and REST-only CLI surfaces when selected; copied MIT licensing and
  dependency attribution with application-owned copyright metadata; recorded
  selected profiles and required lock provenance; refused overwrite; and
  passed generated application suites
- source and runtime image scans found zero critical vulnerabilities;
  govulncheck found zero reachable vulnerabilities; CodeQL analyzes Go and
  JavaScript/TypeScript source; bounded fuzz smoke covers import and URL
  validators; SPDX image SBOM generated
- workflow YAML, pinned action commits, shell syntax, four-platform release
  builds, and SHA-256 checksum verification passed; the release workflow owns
  keyless signatures, provenance attestations, SBOM publication, and immutable
  remote artifacts
- automated accessibility smoke reported zero violations across login,
  workspace, items, and validation; dated manual evidence remains in
  [accessibility](accessibility.md)
- `make webmcp-smoke` passed ordinary fallback checks; native WebMCP assertions
  remain conditional on browser support and never fail solely because the API
  is absent
- documentation links, skill frontmatter/permanent routing, generated drift,
  semantic version, and temporary-source absence are enforced by the handoff
  test

## Phase 08 evidence

Webhook registration, dedicated workspace authorization, encrypted one-time
secrets, same-transaction item outbox rows, HMAC delivery headers, SSRF-safe
endpoint dialing, bounded retry/failure status, redacted delivery history,
retention pruning, REST/OpenAPI behavior, and the CSRF-protected browser
management surface pass the focused webhook, item, browser, HTTP, configuration,
maintenance, and migration tests. PostgreSQL execution and Docker smoke remain
part of the final verification checks.

## Workspace email evidence

Workspace SMTP settings seal the password under `ENCRYPTION_KEY` and record
`secret_key_version` (migration 000018). Admin-only management, a failed login
test blocking save, blank-password retention, invitation routing to the
workspace sender with instance fallback, and env-only account email are covered
by `TestWorkspaceEmailSettingsAreAdminOnlyAndLoginTested` in `internal/web`, the
`internal/workspaceemail` service tests, and the display-name test in
`internal/platform/mail`. Not covered by automated tests: a delivered message
through a live STARTTLS server. Verify that manually against a real provider
before release.

## Workspace Resend evidence

Workspace email can use Resend (`provider = resend`, migration 000019). The
save path runs a read-only `GET /domains` check with the submitted key and stores
nothing if it fails. Sending uses `POST /emails` over HTTPS with the sealed key.
Evidence: `internal/platform/mail` tests against a fake HTTP server (bearer
auth, payload shape, rejected key, no response body echoed), the
`internal/workspaceemail` tests (bad key blocks save, sealed key, blank-key reuse,
invitation delivered through Resend), and `TestResendSettingsRequireAPIKeyCheckBeforeSaving`
in `internal/web`. Not covered by automated tests: a real Resend account. Verify
a sent invitation against Resend before release.

## Workspace Postmark evidence

Workspace email can use Postmark (`provider = postmark`, migrations 000019 and
000021). The save path runs a read-only `GET /server` check with the submitted
Server API token and a read-only `GET /domains` check with the Account API token,
and stores nothing if either fails. Sending uses `POST /email` over HTTPS with the
sealed Server API token. The Account API token is sealed in its own column with
its own key version. Evidence: `internal/platform/mail` tests against a fake HTTP
server (server token header, payload shape, rejected token, no response body
echoed, read-only checks), the `internal/workspaceemail` tests (bad server or
account token blocks save, sealed tokens, blank-token reuse, invitation delivered
through Postmark), and `TestPostmarkSettingsRequireTokenChecksBeforeSaving` in
`internal/web`. Not covered by automated tests: a real Postmark account. Verify a
sent invitation against Postmark before release.

Surfaces omitted: REST/OpenAPI (sender settings are browser-only; no API client
needs them yet), CLI/MCP (no automation needs to change sender settings), and
realtime (no client needs change delivery for sender settings). The browser
surface is the workspace email settings form, with CSRF and ordinary form
submission.

## General encryption key evidence

Webhook secrets seal with `ENCRYPTION_KEY` and record `secret_key_version`
(migration 000017). `WEBHOOK_ENCRYPTION_KEY` is key version 1 and still opens
rows sealed before `ENCRYPTION_KEY` was set. Evidence: the legacy-ciphertext
vector test in `internal/platform/secretbox`, the key-selection matrix in
`internal/platform/config`, `TestLegacyWebhookSecretsDeliverAfterGeneralKeyIsAdded`
in `internal/webhooks`, and `TestPostgresMigrations` in `internal/platform/database`,
which applies every embedded migration including 000017. A manual startup with
no key set logged the warning and reached the listener (the smoke was not
committed as a test). Key rotation remains deferred.

## Phase 09 evidence

SCIM 2.0 Users and role Groups are REST-only and workspace-scoped. The browser
Settings → Provisioning page manages only the dedicated workspace credential;
it does not expose a browser SCIM directory or WebMCP credential tool. SQLite
tests cover dedicated-token separation, one-time secret storage, stable
external IDs, normalized email identity, passwordless verified-OIDC enrollment,
idempotent create, exact filtering, pagination, PATCH/DELETE ETags, group role
mapping, workspace-scoped deactivation revocation, safe errors, audit redaction,
and final-owner protection. PostgreSQL identity
and migration checks cover migrations 000013-000014 and the
provisioning/deactivation path when `POSTGRES_TEST_URL` is configured. Browser
tests cover owner/admin authorization, workspace isolation, CSRF, endpoint
rendering, one-time secret response behavior, revocation, no-store headers,
localization, and WebMCP exclusion.

## Workspace audit history evidence

Verified 2026-08-29 with SQLite:

- owners and admins can read only their workspace's latest 100 audit events
  through the shared identity use case and Settings page; members, viewers,
  missing memberships, and cross-workspace requests are denied
- the browser projection omits metadata, workspace and target IDs, request IDs,
  and source addresses; no credentials, invitation values, signed URLs, or
  WebMCP controls are rendered
- fixed ordering, localization parity, semantic table markup, `no-store`
  caching, ordinary navigation, and focused identity/browser regression tests
  pass; REST, CLI, MCP, pagination, and filtering remain intentionally omitted

Bounded Item sharing passes hashed-token storage, default and maximum expiry,
explicit write authorization, safe title/status-only public projection,
revocation, item-deletion invalidation, access outcome audits, browser CSRF,
public response headers, and public-token path redaction tests. REST, CLI, MCP,
WebMCP, file sharing, public writes through Item sharing, search, listing, and
indexing were intentionally omitted by the accepted
[decision](decisions/0005-public-sharing.md). The separate public intake write
path is accepted by [decision 0016](decisions/0016-public-intake.md). Promotional withdrawal is implemented by DCS-500 as recorded above; planned
offering disclosure and customer grants remain recorded separately in
[decision 0033](decisions/0033-customer-public-access.md). Owners
and admins can manage its hashed link and consent text. The public form and
REST submission validate consent and contact details, create a client and
engagement together, and refuse links with no open stage. Matching email or
phone flags the new client for staff review; staff notifications remain pending.

Verified 2026-08-28 with SQLite and Docker smoke. The database-backed worker
queue persists workspace-scoped webhook jobs in the same transaction as item
outbox rows, deduplicates enqueue keys, claims with lease tokens, reclaims
expired leases, records bounded attempt/status/timestamps, retries up to five
times, and stores only redacted failure categories. Focused queue, webhook,
maintenance, migration, telemetry, and isolated changed-package race tests
pass. PostgreSQL tests were skipped because `POSTGRES_TEST_URL` was unset;
the final full `make verify` race phase was resource-contended by concurrent
test processes and failed only in the existing live bootstrap smoke timeout.

## Account deletion fix evidence

Verified 2026-08-28 with Go 1.27.0 and PostgreSQL 14.24:

- Account deletion retains creator-owned items, clears their nullable creator
  reference, and passes the focused SQLite regression.
- SQLite and isolated PostgreSQL migration, identity, item, and portability
  compatibility tests pass.
- `go test ./...`, `go vet ./...`, `go test -race ./...`, `make verify`, and
  `make docker-smoke` pass.

## Settings import evidence

Verified 2026-08-29 with focused Go tests on SQLite:

- owners and admins reach the server-rendered Settings import form; viewers
  are denied by shared workspace authorization
- one bounded `.json` export or strict UTF-8 `title,status` CSV upload requires
  session CSRF and explicit bulk-mutation confirmation; invalid format,
  content, size, quota, rollback, stateless query-param success, Spanish localization,
  safe output, ordinary-form fallback, and multi-instance stateless redirects
  are covered by browser handler tests
- import remains synchronous and atomic through the existing portability use
  case; REST/OpenAPI, MCP, remote CLI, and WebMCP contracts remain unchanged
- focused web, portability, localization, and template-generation tests pass;
  full-suite listener-dependent tests require execution outside the restricted
  sandbox

## Workspace short ID evidence

Verified 2026-11-11 with Go 1.27.4. Issue #189 moves workspace keys to integers
and exposes only the ADR 0009 short ID. Implemented and verified as recorded above; the
exception is [2026-11-11-workspace-short-id-migration-rewrite](decisions/exceptions/2026-11-11-workspace-short-id-migration-rewrite.md).

## Sharing, SCIM, and MCP OAuth short ID evidence

Issue #194 moves public link, SCIM token, OAuth client, and OAuth grant keys to
integers and exposes only the ADR 0009 short ID, using the type codes
`public_link`, `scim_token`, `oauth_client`, and `oauth_grant`. Public-share
tokens, SCIM secrets, OAuth codes, access and refresh tokens, and OAuth client
IDs stay random and are not encoded. A malformed or foreign-type public link ID
returns the same not-found as a missing link. The exception is
[2026-11-11-sharing-scim-oauth-short-id-migration-rewrite](decisions/exceptions/2026-11-11-sharing-scim-oauth-short-id-migration-rewrite.md).
Verified 2026-11-11 with Go 1.27.4 and PostgreSQL 14.24: focused tests for the codec, sharing
revoke, SCIM token audit targets, and OAuth grant and client audit targets pass; `make test`
passes on SQLite; `go test -p 1 -count=1 ./...` passes on a fresh PostgreSQL 14.24 container;
`make lint` and `go generate ./api` show no drift.


## Notification short ID evidence

Issue #245 moves notification keys to integers and exposes only the ADR 0009 short
ID in web JSON, SSE events, and the `after` cursor, using the type code
`notification`. A malformed notification cursor resyncs, and a malformed mark-read ID
returns the same denial as an unknown one. Email verification and password reset rows
keep text keys. The exception is
[2026-11-12-notification-account-token-short-id-migration-rewrite](decisions/exceptions/2026-11-12-notification-account-token-short-id-migration-rewrite.md).
Verified 2026-11-12 with Go 1.27.4: focused tests for the type-code registry and notification
cursor and mark-read rejection pass on SQLite and PostgreSQL 14.24; `make test` and `make lint`
pass on SQLite; `go test -p 1 -count=1 ./internal/identity/... ./internal/files/...` passes on a
fresh PostgreSQL 14.24 container; `go generate ./api` shows no drift.

## Authentication journey evidence

Issues #419 and #420 use the shared generated-app auth layout for setup,
sign-in, password reset, MFA, and email verification. Required account and
workspace details remain first; the workspace language preference is optional.
Authentication mutations retain ordinary CSRF-protected forms and reset
requests retain generic responses. MFA keeps passkey enhancement plus TOTP and
single-use recovery form fallbacks. `auth_journeys_test.go` checks setup,
localized MFA retry and fallback states; `handler_test.go` checks safe passkey
JSON and verification success without token reflection or caching. Verified
2026-11-17: the focused web tests passed 8 tests, `make templ-check` passed, and
the isolated Playwright run passed all 12 email verification and 8 password
reset cases.

Issue #444 migrates `/security` factor and linked-identity rendering to
`security.templ` and the shared DaisyUI/account components. Route tests cover
CSRF-protected factor forms, inaccessible enrollment secrets on the idle page,
focused reauthentication failure feedback, and the ordinary provider-link form.

## Workspace settings template migration evidence (#406)

Route-family verification confirms general/email settings, API tokens, webhooks,
SCIM provisioning, and audit history render with templ. `internal/web/handler.go`
retains a default `html/template` compatibility branch, but no current browser
route name falls through to it; the #406 routes above dispatch to generated
templ components. The route inventory is recorded in [web behavior
documentation](web.md#rendering-migration-inventory).

- Passed: `make lint`.
- Passed: settings Playwright coverage, 145 passed and 2 skipped; the runner also included unrelated route families. One unrelated account theme snapshot failed (`data-theme`: expected `light`, received `system`).
- Blocked: `make test` timed out after 600 seconds while running `go test ./...`; browser unit tests passed (43/43).
- Not run: commit/push pending successful required checks.

## Account security form evidence

Issue #443 moves `/account` to `account.templ` and generated `account_templ.go`.
Browser route tests cover password mismatch, invalid current password, successful
password change with session revocation, required deletion confirmation,
owner-transfer refusal, and successful deletion. Password fields remain outside
draft persistence. Email verification request and delivery outcomes retain
ordinary CSRF-protected forms. Verified 2026-11-17 with `make test`,
`make templ-check`, and `make fmt-check`.

## Item short ID evidence

Verified 2026-11-11 with Go 1.27.4. Issue #190 moves item keys to integers
(`items.ItemID`, item type code) and exposes only the item short ID on web, REST,
MCP, CLI, webhooks, exports, and audit metadata. Malformed, unknown, foreign, and
workspace short IDs on item routes return the same not-found. `go test -count=1 ./...`
passed on SQLite, with `make lint` and `make test-unit` passing. A fresh PostgreSQL
14.24 container passed `go test -p 1` for the items, sharing, database,
maintenance, identity, portability, and files packages. The migration rewrite is
covered by the workspace exception record, whose item-key scope the user approved
for #190.
## Item event short ID evidence

Issue #244 moves `item_events` keys to integers under the `item_event` type
code. Change-feed cursors and the `item.changed` event `id` are short IDs.
A malformed cursor, including one stored before this change, returns
`ErrInvalidChangeID` from the service and `resync` on the stream. Retention is
unchanged. The exception is
[2026-11-12-item-event-short-id-migration-rewrite](decisions/exceptions/2026-11-12-item-event-short-id-migration-rewrite.md),
pending owner approval.

Evidence: service cursor and JSON tests in `internal/items`, the SSE malformed
cursor test in `internal/web`, the never-reused key test in
`internal/platform/database`, and the maintenance retention test in
`internal/platform/maintenance`.

## Member, invitation, and API token short ID evidence

Verified 2026-11-11. Issue #193 gives members, invitations, and API tokens integer
keys and exposes only their ADR 0009 short IDs. Token secrets remain random values and
are never encoded. Malformed, unknown, and foreign IDs return the same `not-found`
problem, covered by `TestIdentityRecordPathsAreShortIDOnlyAndUniform` on SQLite.
Checks run: `make test` (all packages, SQLite) and `make lint` passed; `go generate
./api` produced no drift; `make test-postgres` passed for `internal/identity` and
`internal/files` against PostgreSQL 14.24. `internal/httpapi` and the PostgreSQL
retention test were not run on PostgreSQL. The migration rewrite is covered by the
[recorded exception](decisions/exceptions/2026-11-11-workspace-short-id-migration-rewrite.md).

## File short ID evidence

Verified 2026-11-11 with Go 1.27.4. Issue #191 moves file keys to integers and
exposes only the ADR 0009 short ID under the `file` type code. Forward migration
000020 rebuilds `files`, preserving rows and object keys.

- Passed: `make verify` (lint, test, race, deps, workflow, generate drift, build,
  template smoke); `make secret-check`; `make vuln-check` (no affecting
  vulnerabilities); `make test-postgres` (identity and files packages on
  PostgreSQL 14.24); `make docker-smoke`. The smoke script's readiness loop
  absorbed one transient connection reset while the container started.
- `internal/bootstrap` `TestAgentSurfacesLiveSmoke` hit a 5-second login client
  timeout under full parallel `-race` load on 2026-11-11 and again on 2026-11-12.
  It passes alone under `-race` and in a rerun of `make race`; the test is not
  changed by this issue.
- Covered: codec and JSON round trips, REST probes for integer, malformed,
  hex, unknown, and other-workspace file IDs returning identical not-found
  bodies, a SQLite migration test for row preservation and no key reuse, and
  the presign-release test that fails if keys are reused.
- Gap: web file routes have no short-ID probe test of their own; REST probes
  cover the shared service path.

## Webhook and job short ID evidence

Issue #192 moves webhook, webhook delivery, webhook event, and background job
keys to integers. Webhook and delivery IDs, and the event ID in `eventId` and
`Webhook-Id`, are short IDs with their own type codes. Job keys stay internal:
no job route or response exists, so `id.TypeJob` is registered for a future
surface and nothing exposes it. The exception is
[2026-11-11-webhook-job-short-id-migration-rewrite](decisions/exceptions/2026-11-11-webhook-job-short-id-migration-rewrite.md),
accepted by the repository owner on 2026-11-12.

Surface coverage: REST and web routes accept only short IDs; malformed, integer,
or unknown IDs return the same not-found as a missing webhook. There is no
webhook MCP or CLI surface, so none is changed. Retention prunes
`webhook_events` once no delivery references them.

Known limitation, accepted with ADR 0009: the codec does not reject a short ID
issued under another type code. About 3% of webhook short IDs also decode under
the delivery alphabet. Routes rely on the typed parser and the not-found rule.
Revisit the codec if a route ever accepts more than one type.

Verification, run 2026-11-11 with Go 1.27.4 on SQLite: `make lint` passed;
`make test` passed (exit 0); `go test -race` on the job, webhook, and item
packages passed; `make generate-check` produced no drift. PostgreSQL: the full
`go test -p 1 ./...` suite was run against a fresh pinned PostgreSQL 14.24
container; its result is recorded in the change's pull request description.

## MFA passkey short ID evidence

Issue #246 gives `mfa_passkeys` an integer key under the `mfa_passkey` type code.
Passkey IDs in list and removal responses are short IDs; `mfa_passkeys.credential_id`
stays text. MFA challenges and recovery codes keep their text keys and are bearer
secrets matched by hash only. Migration 000015 is rewritten in place under the
[recorded exception](decisions/exceptions/2026-11-12-mfa-short-id-migration-rewrite.md).

- Covered: `TestPasskeyRemovalDecodesIDsStrictly` (SQLite) shows that a malformed
  passkey ID gets the same error as a missing passkey. `TestSQLiteMFATablesUseIntegerPrimaryKeys`
  and `TestPostgresMFATablesUseIntegerPrimaryKeys` check the `mfa_passkeys` key type
  and that `credential_id` stays text.
- Checks run 2026-11-12 with Go 1.27.4: `make test` and `make lint` passed on SQLite;
  `go generate ./api` produced no drift; the focused packages (`internal/identity`,
  `internal/files`, `internal/platform/database`, `internal/platform/maintenance`,
  `internal/platform/id`, `internal/web`) passed against a fresh PostgreSQL 14.24 container.
- Not covered: a real WebAuthn enrollment and passkey list, since the test harness
  has no WebAuthn ceremony; the passkey REST routes have no short-ID probe test of
  their own beyond the service-level check.
- Known limitation: none new for passkeys. PostgreSQL identities never reuse keys.

## Audit event short ID evidence

Issue #248 gives `audit_events` an integer key under the `audit_event` type code.
Audit event IDs in workspace exports are short IDs. Sessions keep their text key
until the owner decides whether session IDs are element identifiers. The exception is
[2026-11-12-audit-event-short-id-migration-rewrite](decisions/exceptions/2026-11-12-audit-event-short-id-migration-rewrite.md).
Evidence: `TestSQLiteAuditTablesUseIntegerPrimaryKeys`, `TestSQLiteAuditKeysAreNeverReused`,
`TestPostgresAuditTablesUseIntegerPrimaryKeys`, and the portability and maintenance tests.
Checks run 2026-11-12 with Go 1.27.4: `make test` and `make lint` passed on SQLite;
`go generate ./api` produced no drift; the focused packages (`internal/identity`,
`internal/files`, `internal/platform/database`, `internal/platform/maintenance`,
`internal/platform/id`, `internal/web`, `internal/portability`) passed against a fresh
PostgreSQL 14.24 container.

## users short ID evidence

Ticket #249 gives `users` an integer key under the `user` type code. Every
column that references `users(id)` (21 columns) is `BIGINT`, and user IDs in
REST, MCP, web, audit, and portability output are short IDs. `external_identities.id`,
`sessions.id`, `oidc_transactions.state_hash`, and the MFA challenge and recovery-code keys
keep text keys. Migrations 000002, 000003, 000005, 000007, 000012, 000013, 000014, 000015,
000016, and 000020 are rewritten in place under the
[recorded exception](decisions/exceptions/2026-11-13-users-short-id-migration-rewrite.md),
which is `accepted`.

- Covered: `TestSQLiteUserKeysUseIntegerReferences` and
  `TestPostgresUserKeysUseIntegerReferences` check `users.id` and the 21 referencing
  columns are integer typed, and that `external_identities.id`, `sessions.id`,
  `oidc_transactions.state_hash`, `mfa_challenges.session_id`, and
  `oauth_grants.session_id` stay text. A missing table fails the test unless it is
  the Files profile table that generated apps without that profile remove, and no
  embedded migration creates it. `TestUserIDJSONEmitsShortIDNotIntegerKey`
  and `TestParseUserIDRejectsMalformedAndZero` check that the typed key emits and
  accepts only short IDs. Login, OIDC, invitation, token, and SCIM flows run on
  their existing identity tests with the new IDs.
- Known limitation: the SCIM backfill in migrations 000012 and 000013 casts the user
  key to text for `scim_users.external_id`. It runs only over existing `workspace_members`,
  which is empty on a fresh database, so it has no effect on the reset path.
- Superseded: audit actor, audit target, idempotency principal, and job dedup
  columns are typed integer keys as recorded in
  [audit and idempotency short ID evidence](#audit-and-idempotency-short-id-evidence).
- Ticket #250 contract surfaces are covered in
  [SCIM and MCP user ID evidence](#scim-and-mcp-user-id-evidence). Field names are unchanged.

## SCIM and MCP user ID evidence

Ticket #250 makes the SCIM resource `id` and group `members.value` the user short
ID. The IdP `externalId` keeps its value and its filter; when omitted it defaults to
the short ID, as #249 set it, so an IdP that never sends `externalId` sees the same
value in `externalId` and `id`. Covered by `TestSCIMResourceIDsAreShortUserIDs`
(lookup and group add by short ID only, not-found for external, malformed, zero,
and unmapped IDs, `scim.user.created` audit target) and `TestSCIMRESTContract`
(HTTP path, Location, and external-ID not-found). The MCP `createdByUserId` schema
declares the short-ID pattern, recorded in `internal/mcpserver/testdata/tools-v1.json`.
The idempotency principal pin (`TestIdempotencyPrincipalUsesShortUserID`) is superseded by
`TestIdempotencyPrincipalIsTypedKey` in the audit and idempotency evidence.
OpenAPI describes the SCIM path parameter and member value; `go generate ./api`
shows no drift. Breaking changes for SCIM IdPs and MCP clients are in the PR body.

## audit and idempotency short ID evidence

Ticket #195 removes the last text entity IDs from audit and idempotency storage.
`audit_events.actor_user_id` is a `BIGINT` user key. `audit_events.target_id` is
replaced by `target_type` (the registry type code) and `target_key BIGINT`.
`idempotency_records.principal_id` is replaced by `principal_kind` and
`principal_key BIGINT`. `background_jobs.deduplication_key` is `BIGINT`, the webhook
delivery key. Migrations 000002, 000003, 000010, and 000013 are rewritten in place under
the [recorded exception](decisions/exceptions/2026-11-13-audit-idempotency-job-key-rewrite.md),
which is `accepted`.

- Covered: `TestSQLiteShortIDKeyColumns` and `TestPostgresShortIDKeyColumns` check
  the typed columns and that `audit_events.target_id` and `idempotency_records.principal_id`
  no longer exist. `TestAuditTargetStoresTypedKeyOrNull` checks that a keyed target
  stores type and key and a key-less target stores `NULL`.
  `TestListAuditHistoryRejectsUnparseableActorRow` checks that a non-positive stored
  actor key is rejected. `TestIdempotencyPrincipalIsTypedKey` checks that a session
  and an API-token principal use separate scopes. `TestEnqueueRejectsNonPositiveDedupKey`
  checks job keys. `TestSQLiteWorkspaceExport` and `TestPostgresWorkspaceExport` check
  that an exported item audit event carries the item's short ID and the actor's
  short user ID.
- Design points for owner review: `principal_kind` also holds `scim_token` and
  `oauth_grant` (not only `user` and `token`), and an MCP OAuth actor's idempotency
  scope moves from the access-token row to the grant. Audit targets with no integer
  key (`session`, `mfa_challenge`, `external_identity`, `notification_preference`,
  `scim_group`) store `NULL` and no longer identify the specific object. Both are
  recorded in the exception.
- Checks run with Go 1.27.4 at `97f5b50`: `make test` and `make lint` passed on SQLite;
  `go generate ./api` produced no drift on two runs; `go test -p 1 -count=1 ./...` with
  `POSTGRES_TEST_URL` passed against a fresh `postgres:14.24-alpine3.24` container.

## Shared navigation migration evidence (#434, 2026-11-16)

Shared navigation renders through templ, with an escaped bridge for remaining
`html/template` pages. Focused bridge and route tests cover active state, role
visibility, translated script messages, and logout CSRF escaping.

- Passed: 15 focused web tests, `go vet ./internal/web`, `make templ-check`,
  and `git diff --check`.
- Passed: `./scripts/playwright-smoke.sh ui.spec.mjs` (10 checks), including
  workspace selection and home snapshots on desktop and mobile in light and
  dark themes, the Items journey, and Spanish workspace creation without JavaScript.
- Passed: `npm run test:a11y` against an isolated server in English and Spanish;
  zero axe violations on covered routes, with keyboard, focus, 320px reflow,
  reduced-motion, and accessibility-tree checks.
- Not run: full test and verification suites, deferred while PR checks run.

## Account and public journey evidence (#453, 2026-11-17)

- Passed: `./scripts/playwright-smoke.sh --grep 'account and security pages|profile preference persists|profile saves and account deletion|session can be revoked'` (7 checks). Account, language, security, and session routes render across English/Spanish, desktop/mobile, and light/dark themes; profile persistence, ordinary-form deletion safeguards, and active-session revocation pass.
- Existing coverage: `scripts/accessibility.mjs` audits setup, sign-in, MFA, verification, recovery, account, language, security, sessions, public share, and MCP consent. `internal/browsertest/password_reset_test.go` covers password recovery. Invitation acceptance without JavaScript is in `internal/web/no_javascript_journeys_test.go`.
- Gaps: browser screenshots and an expired-session browser fixture remain uncovered; automated accessibility checks do not replace assistive-technology review.

## Account browser follow-up evidence (#453, 2026-11-17)

- Passed: `PLAYWRIGHT_PORT=58395 ./scripts/playwright-smoke.sh account.spec.mjs --grep 'session can be revoked|expired session'` (2/2). An expired fixture session is rejected on its next request and shown without a revoke action; an active session remains revocable.
- Added: `internal/browsertest/account_test.go` records account page baselines for desktop/mobile and light/dark themes. The full account suite must pass before these baselines count as verified.
- Limitation: automated accessibility checks do not replace assistive-technology review.

## Files evidence

Files metadata migration and workspace authorization, local filesystem uploads
and streams, private S3-compatible presigned GET downloads and streamed S3 uploads,
configurable 16 MiB object and 1 GiB workspace limits, safe filename and content
allowlists, browser ordinary-form fallback, REST/OpenAPI behavior, and generated
profile pruning are covered by focused SQLite tests and generated-app checks.
The browser list also uses saved per-member column visibility, typed filters,
stable sorting, numbered pages, and the shared responsive table/card view;
`TestFilesListUsesSharedPresentationAndSavedColumns` covers the list state and
cursor continuation in `internal/web/files_test.go`.
reconciliation, scanning, background jobs, and PostgreSQL/Docker execution
remain follow-up verification or deferred behavior for this slice.

Browser uploads use one multipart request to the files route. Evidence:
`TestFilesMultipartUploadStoresFileAndRedirects`, `TestFilesUploadStatusMessages`,
`TestFilesMultipartUploadDeniesViewer`, and `TestFilesInitiateAndCompleteRoutesReturnNotFound`
in `internal/web/files_test.go`; `FileUploader` lock and status transitions in
`internal/web/assets/app.test.mjs`. Verified with `go test ./internal/web/...`
and `node --test internal/web/assets/*.test.mjs`. Not run against a real S3
bucket for this path.

## HTMX 4 upgrade evidence

Verified 2026-11-10 with Go 1.27.0, HTMX 4.0.1, axe-core, and Chrome:

- vendored `htmx.min.js` is the npm `htmx.org@4.0.1` `dist` build; the
  upgrade-check scanner reports no remaining old events in application code
- `alpine-components.js` (wireRealtime) listens for `htmx:after:swap` and restores HTMX 2.x non-swap for
  `204`, `304`, `4xx`, and `5xx` so error pages never replace `#item-list`
- `go test ./...` passes, including the HTMX create, validation, and delete
  handler tests
- `make accessibility-smoke` passes with zero axe violations on login,
  workspaces, workspace, general settings, items, and item-validation, plus the
  keyboard, focus, reflow, reduced-motion, and accessibility-tree checks
- `make webmcp-smoke` passes the ordinary-fallback check on Chrome; WebMCP tool
  assertions were skipped because the browser exposes no `document.modelContext`
- not yet covered: a browser-level check that a 4xx response leaves the list
  unchanged under the restored non-swap config

## MCP MRTR approval evidence

Verified 2026-11-10 with Go 1.27.3 and go-sdk v1.8.0:

- `internal/mcpserver/approval_test.go` covers update and delete confirmation:
  `input_required` with a `human-approval` elicitation and request-state binding,
  no mutation before an accepted `confirm: true`, a retry on a second connection
  (stateless), decline, forged request state, changed arguments, a header-only
  call that does not approve, and a pre-MRTR protocol call with the old header
  that cannot update the item
- mutation check: removing the request-state comparison fails the forged-state
  assertion
- `go test ./...`, `go vet ./...`, `go generate ./api` with no drift, and
  `make verify` (including race) passed on the final code
- not run: `make docker-smoke`, `make secret-check`, `make vuln-check`,
  `make fuzz-smoke`, PostgreSQL checks (no data change), and the browser and
  WebMCP smoke targets (no browser surface change)
## MCP receiving middleware evidence

Verified 2026-11-10 with Go 1.27.0 on SQLite:

- receiving middleware audits, times, and recovers panics for every method the
  SDK dispatches to the server: tools, `tools/list`, and `prompts/list` are
  covered by `TestMCPReceivingMiddlewareAuditsEveryKnownMethod`; a panicking
  tool returns `internal failure`, leaks no panic value to logs, and is audited
  by `TestMCPReceivingMiddlewareRecoversPanicsWithoutLeakingValues`
- unregistered tool names are audited as `tools/call` without the client name
  by the same test; unknown method names are rejected by the SDK before
  middleware and write no audit record, pinned by
  `TestMCPUnknownMethodIsRejectedBeforeMiddleware`
- the existing tool-audit contract test still asserts ten `mcp.tool.called`
  events, `tool_version`, request ID, and no bearer or title leakage
- `go test ./...`, `go vet ./...`, `go generate ./api` with no drift,
  `make deps-check`, `make workflow-check`, `make generate-check`,
  `make build`, and `make template-smoke` pass
- `go test -race ./internal/mcpserver/` passes; the full `make race` run hit a
  timeout in `internal/bootstrap` `TestAgentSurfacesLiveSmoke` (login returned
  504 after 35s under full-suite load) and that test passes alone with race
- not run: PostgreSQL compatibility (`POSTGRES_TEST_URL` unset), `make
  docker-smoke`, `make secret-check`, `make vuln-check`, `make fuzz-smoke`
- not covered: an audit-write-failure test (the `internal failure` branch), and
  notifications, which are outside receiving middleware

## Historical MCP resources evidence

The Items resource and its tests were retired with the Items feature. Historical evidence follows.

Verified 2026-11-10 with Go 1.27.3 on SQLite:

- Former resource tests covered the template listing, own-workspace read with
  `application/json` content, unknown-item and item-in-other-workspace
  not-found, cross-workspace `access is denied` without item data, malformed
  URI rejection, write-only token rejection at connect, read-only token reads,
  and no `Mcp-Session-Id` issued on resource reads
- `make verify` exits 0: lint, `go test ./...`, `go vet ./...`, `go test -race
  ./...`, dependency and workflow checks, generated OpenAPI no-drift, command
  builds, and generated-app smoke
- not run: PostgreSQL compatibility (no data change), `make docker-smoke`,
  `make secret-check`, `make vuln-check`, `make fuzz-smoke`
- omitted surfaces, by reason: REST/OpenAPI and CLI need no resource form
  because items already have REST and CLI item APIs; WebMCP and browser are
  not agent-automation surfaces for read-only resources; realtime delivery and
  resource subscriptions are not needed because no client requires change
  notifications

## MCP prompts evidence

Verified 2026-11-10 with Go 1.27.0 and go-sdk v1.8.0 on SQLite:

- `items_summarize` and `items_triage` are listed and fetched through the
  stateless `prompts/list` and `prompts/get` methods; no `Mcp-Session-Id` is
  issued
- arguments are validated strictly (undeclared, missing, malformed, or
  unsupported values return `-32602` with `parameters are invalid`); unknown
  prompt names are rejected by the SDK
- prompts require `resources:read`: a write-only token receives HTTP `403`, a
  read-only token gets results, and a foreign workspace returns `access is denied`
- item titles are JSON-encoded inside a `<workspace_items>` block, and the item
  table is byte-identical before and after prompt calls (no mutation)
- every prompt call writes an `mcp.prompt.called` audit record without the bearer
  token or item titles
- `go test -count=1 -race ./internal/mcpserver/` passes, covering the prompt tests
  in `internal/mcpserver/prompts_test.go`
- `go test ./...`, `go vet ./...`, `make race`, `make deps-check`,
  `make workflow-check`, `make generate-check` (no OpenAPI drift), `make build`,
  and `make template-smoke` each exited 0
- `make verify` as one invocation first stopped at `make race` because
  `TestAgentSurfacesLiveSmoke` (`internal/bootstrap`) timed out on `/login` while
  the host load average was about 335; the test passed when run alone under
  `-race`, and the full `make race` passed on rerun
- not run: `make docker-smoke`, `make vuln-check`, `make secret-check`, and
  `make fuzz-smoke`; prompt behavior is not covered by a browser or PostgreSQL run

## MCP cacheable tool catalog evidence

Verified 2026-11-10 with Go 1.27.3, SQLite, and the vendored `go-sdk` v1.8.0:

- `tools/list` carries `ttlMs: 300000` and `cacheScope: "public"`; `ping` gains
  no cache fields; the catalog still lists the five `items_*_v1` tools; no
  `Mcp-Session-Id` is issued ([test](../internal/mcpserver/server_test.go))
- `go test ./...`, `go vet ./...`, `go test -race ./internal/mcpserver`, and
  `go generate ./api` with no generated drift pass
- `make verify` passes, including lint, actionlint, dependency and secret checks,
  generate check, build, and the generated-app template smoke test
- not covered: no resources or prompts exist, so their list hints are untested;
  no live-client cache behavior was exercised

## MCP typed-tool evidence

Verified 2026-11-10 with Go 1.27.3 on the rebased branch commit, after
rebasing onto `main` at `f5635f3`:

- `make verify` exited 0: formatting, `go vet ./...`, `go test ./...`,
  `go test -race ./...`, `go mod verify`, workflow checks, reproducible
  `go generate ./api` with no drift, command builds, and generated-application
  tests for the Core, Identity, and Agent profiles
- focused MCP tests cover the golden `tools/list` contract in
  `internal/mcpserver/testdata/tools-v1.json`, the SDK-applied published
  defaults, and rejected-argument audits without workspace attribution
- not run: `make docker-smoke`, `make secret-check`, `make vuln-check`,
  `make fuzz-smoke`, and the PostgreSQL suite; this change alters no SQL or
  migrations, and the MCP tools still reach data only through the item service
- known ceiling: output-validation failures after a handler returns are audited
  as success before the SDK rejects the output; outputs come from typed DTOs, so
  this is treated as a programming-error edge rather than a reachable input path

## MCP completion evidence

Verified 2026-11-10 with Go 1.27.3 and the go-sdk v1.8.0 stateless endpoint:

- completion and prompt tests cover the advertised `prompts` and `completions`
  capabilities, stateless responses without `Mcp-Session-Id`, read-scope
  enforcement (a write-only token is denied), read-only token access, status
  and workspace-scoped item ID completion, empty results for unauthorized,
  malformed, or missing workspaces, a 100-value bound with `hasMore`, and
  prompt authorization through the shared item service
- `go vet ./...`, `go test -race ./internal/mcpserver/`, and `go generate ./api`
  with no generated drift pass
- `go test ./...` passed in every package except `internal/bootstrap`, where
  `TestAgentSurfacesLiveSmoke` timed out once under full-suite load; the same
  test passed on an isolated rerun, so the timeout is recorded as unresolved load
  sensitivity, not as a fix
## MCP built-in authorization server evidence (partial)

Verified 2026-11-10 with Go 1.27.3 on macOS (SQLite only):

- `internal/identity/mcp_oauth_test.go`: client redirect validation, PKCE and
  binding checks, code reuse revokes the grant, refresh rotation with reuse
  detection, expiry, membership removal, session revocation, consent permission
  checks, and revocation
- `internal/mcpserver/oauth_token_test.go`: token issuance and refresh over HTTP,
  OAuth-format errors without echoing secrets, read-only scope enforcement,
  `error="invalid_token"` challenges, and revocation
- `make verify` passed on this tree (gofmt, vet, `go test ./...`,
  `go test -race ./...`, generate-check, build, template-smoke)
- `POST /oauth/register`, RFC 8414 metadata, and the localized consent page
  (`internal/web/mcp_consent_test.go`: sign-in redirect, escaped client name,
  invalid redirect and resource rejection, CSRF, approve and deny, code exchange)
- `internal/identity/mcp_oauth_postgres_test.go` on PostgreSQL 16
- `make accessibility-smoke` audited the public share and consent pages in
  English and Spanish with zero axe violations (2026-11-16)
- not yet implemented: expired-record pruning

## Object storage S3 conformance evidence

Verified 2026-11-11 with Go 1.27.4 on the in-process conformance suite:

- `TestS3ConformanceInProcess` (`internal/files/s3_conformance_test.go`) runs
  the S3 object contract through the production `newS3Store` constructor against
  an in-process S3-compatible endpoint. It covers a put/head/get round trip with
  size and content type, conditional create rejecting overwrite, not-found
  normalized to `ErrObjectNotFound` for head and get, a presigned GET whose
  `X-Amz-Expires` equals the requested TTL, unsigned requests refused so objects
  stay private, and a presigned GET refused after expiry. The presigned PUT
  assertions were removed in #272.
- large-object coverage: the suite writes an object larger than 16 MiB, verifies
  its size and content digest, and deletes it; the in-process endpoint rejects
  unsolicited `aws-chunked` or flexible checksum uploads above 16 MiB, and
  removing the S3 client's `RequestChecksumCalculationWhenRequired` /
  `ResponseChecksumValidationWhenRequired` configuration fails that upload
- mutation checks: disabling the expiry check fails the suite at the expired-URL
  assertion; disabling `If-None-Match` fails at the overwrite assertion
- the in-process endpoint does not verify SigV4 signatures. Signature validity
  requires a run against a real endpoint
- `TestS3ConformanceConfiguredEndpoint` runs the same suite when
  `S3_CONFORMANCE_ENDPOINT` and `S3_CONFORMANCE_BUCKET` are set, and skips
  otherwise. Credentials come from
  `STORAGE_S3_ACCESS_KEY_ID`/`STORAGE_S3_SECRET_ACCESS_KEY` when set as a
  complete pair; a partial pair is rejected. When neither is set, the AWS SDK
  standard chain is used; values are not logged.
- no new storage driver; the change adds tests and documentation only
- passed: `make test`, `make lint`, `make doc-links`, `make generate-check`,
  `make secret-check`, and `go test -race ./internal/files/...`
- not run: `make race` for the whole tree, PostgreSQL (`POSTGRES_TEST_URL` unset;
  no data change), `make docker-smoke` (no runtime change), and `make verify`
- Rechecked 2026-11-14 with Go 1.27.4 after #272: `make test`, `make lint`,
  and `verification/tools/run-tlc.sh verification/files FileUpload` passed; the
  in-process suite still checks presigned GET expiry.

Manual R2 run: **not run**. It is gated on R2 credentials and a dedicated test
bucket, neither of which was available to this run. Real MinIO and Railway
verification was also not performed. Procedure:
[deployment](deployment.md#cloudflare-r2-object-storage). Record the result as a
new dated section here: date, endpoint kind (no account ID), Go version, and
`go test` outcome. Real-provider verification remains required before enabling
`STORAGE_S3_CONFIRMED_PUT_SEMANTICS` or `STORAGE_S3_VERSIONED_SNAPSHOTS`; the
in-process large-object coverage does not replace it.

Not verified against R2 until that run passes: SigV4 signature validity for
presigned GET URLs, the configured when-required request/response checksum
behavior against a real provider, and conditional PUT with `If-None-Match`.
Browser CORS preflight: **not applicable**. Uploads stream
through the application, so the browser sends no request to the bucket
([ADR 0010](decisions/0010-streamed-s3-uploads.md)). The presigned PUT path that
required bucket CORS was removed in #272.

## Streamed S3 upload evidence

Verified 2026-11-13 with the in-process S3 endpoint ([ADR 0010](decisions/0010-streamed-s3-uploads.md)):

- REST initiate on S3 returns an application `uploadUrl` with no upload headers
  and a `completeUrl`; the content route requires a bearer token; a read-only
  token is refused with `insufficient-scope`
  (`TestS3InitiatedUploadStreamsThroughApplication`, `internal/httpapi/files_test.go`)
- the content write stores bytes and leaves the file pending; `complete` makes it
  ready; a viewer's content write is refused; a failed store write releases its
  quota (`TestStreamedS3UploadStaysPendingUntilComplete`,
  `TestStreamedS3ContentWriteDeniesViewer`, `TestStreamedS3WriteFailureReleasesQuota`,
  `internal/files/s3_streamed_test.go`)
- passed: `make test`, `make lint`, `go test -race ./internal/files/... ./internal/httpapi/...`,
  and `go generate ./api` with no drift on two runs (no OpenAPI text changed)
- blocked: `TestS3ConformanceConfiguredEndpoint` against R2 or S3 needs
  `S3_CONFORMANCE_ENDPOINT` and `S3_CONFORMANCE_BUCKET`, which were not set in this run
- not applicable: `make docker-smoke` (no delivery files changed)

## Workspace mode evidence

Verified 2026-11-11 with Go 1.27.4 on SQLite. Behavior for both modes is
documented in [web](web.md) and
[configuration](configuration.md). Evidence:

- mode parsing: `TestLoadFromWorkspaceModeDefaultsToSingle` and
  `TestLoadFromRejectsInvalidWorkspaceMode` in
  [config tests](../internal/platform/config/config_test.go)
- single mode: `TestWebRootLandsInOldestWorkspaceInSingleMode`,
  `TestWebRootShowsNoMembershipsInSingleMode`, and
  `TestSingleModeHidesWorkspaceListNavigation` in
  [browser mode tests](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/handler_test.go)
- multi mode: `TestWebRootListsWorkspacesInMultiMode` and
  `TestMultiModeKeepsWorkspaceListNavigation` in
  [browser mode tests](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/handler_test.go)
- the accessibility and WebMCP smoke scripts run the server with
  `MULTI_WORKSPACE_ENABLED=true` so their workspace-list flows stay covered

- single mode blocks browser workspace creation: the create form is hidden and
  `POST /workspaces` returns `404`. Evidence:
  `TestSingleWorkspaceModeHidesCreationAndReturnsNotFound` in
  [workspace mode tests](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/workspace_mode_test.go)
- multi mode keeps browser workspace creation: `TestMultiWorkspaceModeKeepsCreation`
  in [workspace mode tests](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/workspace_mode_test.go)
- the private shell context reports `multiWorkspaceEnabled` separately from
  `canCreateWorkspace`; the TanStack root route lists and creates workspaces in
  multi mode even with one membership, and redirects only in single mode.
  Evidence: `TestShellContextReportsWorkspaceCreationFact` and
  `frontend/src/routes/index.test.mjs`

- passed: `make test`, `make lint`, `make doc-links`, `make secret-check`, and
  `go test -count=1 -run` for the named config and web mode tests
- not run: PostgreSQL (`POSTGRES_TEST_URL` unset; no data change), `make race`
  (no concurrent code changed), `make generate-check` (no API change), and
  `make docker-smoke` (no runtime change)

## Identity key and short-ID documentation evidence

Ticket #196 records the identity key design and aligns the public docs with it.
[ADR 0011](decisions/0011-identity-integer-keys.md) covers integer entity keys,
the ADR 0009 codec with its optional seed and type codes, strict decode, and the
typed audit, idempotency, and job keys. It is `accepted`: the owner approved its
two points (principal kinds, and key-less audit targets) on 2026-11-13.
The ADR is linked from the [documentation router](README.md). The glossary defines
short ID, type code, and integer key. Architecture, API, MCP, CLI, and the upgrade
note describe short IDs and typed keys; `id.New()` values are described only as
credentials and protocol state.

- Covered: the ADR's statements match the code. `internal/platform/id` holds
  the 19-code registry and the empty-seed production codecs, and
  `TestTypeRegistryCodesAreUniqueAndNonEmpty`, `TestCodecRoundTripsEachTypeCode`,
  `TestDifferentSeedChangesEncodingForSameTypeAndInteger`, and
  `TestEntityKeysRejectMalformedShortIDs` cover the registry, codec, seed, and
  strict decode. The cross-type limit is the known limitation in the
  [webhook evidence](#webhook-and-job-short-id-evidence).
- Covered: `make doc-links` passed, and every relative link added in this change
  resolves to an existing file. Anchors added in this change point to existing
  headings.
- Stale hex check: `git grep -n -i hex -- docs` finds no current-tense claim that
  an entity ID is hex. Remaining hits are credential encodings in configuration,
  the `id.New()` description in architecture, the retired-format note in the CLI
  and upgrade docs, and the file-route probe in the file evidence. Dated evidence
  and exception records are unchanged.
- Not applicable: no code, migration, OpenAPI, or runtime change. `make generate-check`
  passed with no drift, and `make docker-smoke` was not run (no runtime change).
- Passed: `make test`, `make lint`, `make generate-check`, and `make doc-links`
  on branch `docs-short-id-196`.
- Owner approval: ADR 0011 and its two points, on 2026-11-13. The audit and idempotency
  exception was accepted by the owner and security owner on 2026-11-13 (PR #288); this
  change does not touch it.

## Workspace home and styling foundation evidence (2026-11-15)

Ticket #375 moves the workspace home to generated templ Go, adds a first-task
link and responsive tool cards, and uses shared light/dark/system theme state.
The app name is generated through `common.product_name`; brand color, font,
radius, and spacing tokens live in `internal/web/assets/app.css`. Tailwind CSS
4.3.5 and daisyUI 5.8.1 compile the embedded button stylesheet; templ 0.3.1020
generates and commits Go output.

- Passed: `make lint`, `make test-unit`, `go test ./internal/web ./internal/i18n -count=1`,
  `make templ-check css-check`, `make accessibility-smoke` (English and Spanish;
  0 axe violations; keyboard, focus, 320px reflow, reduced motion, and
  accessibility tree checks passed), and `make template-smoke`.
- Not run: full `make verify`; the ticket's focused, accessibility, and
  generated-app checks passed.

## Items journey presentation evidence (2026-11-15)

Ticket #376 aligns the Items page with the shared brand, adds a clear purpose
heading and find/sort label, and improves responsive create and edit layouts.
Active and complete states remain readable as text labels; query, form, edit,
autosave, conflict, and destructive-action behavior stays on the existing
server-rendered path.

- Passed: focused Items, form-markup, and create-model tests; `make browser-smoke`
  (42 checks); and `make accessibility-smoke` in English and Spanish (0 axe
  violations; keyboard, focus, 320px reflow, reduced motion, and accessibility
  tree checks passed).
- Not run: full `make test` and `make verify`; no domain or persistence behavior
  changed.

## Client interface evidence (2026-11-15)

Ticket #377 applies the shared branded workspace shell to client lists, details,
and custom-field management. Client lists keep shareable query state and
responsive table/card rendering. Permanent client and field deletion effects
are visible next to their controls, including without JavaScript.

- Passed: `go test ./internal/web -count=1`, `make lint`, and
  `make accessibility-smoke` in English and Spanish (zero axe violations;
  keyboard, focus, 320px reflow, reduced-motion, and accessibility-tree checks).
- Not run: full `make verify`; this ticket's web, lint, and accessibility checks
  passed.

## Account route templ migration evidence (#407)

- Verified `/account`, `/settings/language`, `/notifications` and recipient SSE,
  `/sessions`, and `/security` use generated templ renderers, including their
  error and lifecycle states. Removed the unused `account.html` dispatcher case;
  no account-family `html/template` caller remains.
- Route-family browser evidence: `internal/browsertest/account_test.go` and
  `internal/browsertest/admin_test.go`; route behavior tests are in
  `internal/web/handler_test.go` and `internal/web/notifications_test.go`.
  Inventory: [web route migration inventory](web.md#rendering-migration-inventory).

## Client custom-field templ migration evidence (2026-11-17)

Issue #441 migrates `/workspaces/{workspaceId}/client-fields` to generated
`client_fields.templ` and shared DaisyUI form, alert, and confirmation
components. Field and choice-option lifecycle remains on the shared clients
service. Route checks cover create, archive, restore, permanent delete,
option add/delete, validation, permission denial, escaped labels, and explicit
deletion consequences with ordinary CSRF-protected forms.

- Passed: `go test ./internal/web` (212 tests), `make templ-check`, and
  `make lint`, `make test` (39 JS and 1,070 Go tests), and the focused
  Playwright custom-field lifecycle journey.
- Not run: `npm run typecheck` and `npm run test`; this repository defines no
  such npm scripts. The full browser accessibility suite was not run.

## Client route templ migration evidence (#403, 2026-11-18)

Issues #498 and #508 complete the client list, detail, custom-field, and choice-option
route migration. The list and detail render through `clients.templ`; custom-field
management renders through `client_fields.templ` and shared components. Inspection
found no client-family `html/template` view or remaining client caller of the legacy
`render()` dispatcher, so no client-specific legacy path was removed. The shared
dispatcher remains for other route families. Route inventory is updated in
[Web and Realtime Interface](web.md#rendering-migration-inventory).

- Passed: `make lint`, `make test`, and `sh scripts/playwright-smoke.sh clients-list`
  (9 browser tests, including list, detail, field lifecycle, responsive layouts,
  localization, accessibility, and no-JavaScript fallback).
- The first parallel test/browser run hit resource-related timeouts; serial reruns
  passed all checks.

## File management progress and localization evidence (2026-11-15)

Ticket #378 adds determinate byte progress to the existing single-request
multipart upload, while retaining the ordinary form fallback. The native
progress element tracks computable upload events; the polite status announces
quarter milestones. Phase messages and safe server errors follow the selected
English or Spanish locale. File filters, sorting, pagination, responsive table
and card views, and workspace-authorized download routes remain in use.

- Passed: `go test ./internal/web -count=1` (160 tests), `make test-unit` (25
  tests), `make lint`, `node --check internal/web/assets/alpine-components.js`, and
  `node --check scripts/accessibility.mjs`.
- Passed: `make accessibility-smoke` in English and Spanish (zero axe
  violations; files page, named progress control, keyboard/focus, and 320px
  reflow checks passed).
- Not run: full `make test` and `make verify`.

## Member and invitation UX evidence (2026-11-15)

Ticket #379 adds role permission guidance and visible ownership-transfer
consequences to member administration. Invitation pages explain that acceptance
requires the invited email, give sign-in and sign-out paths for existing or
wrong accounts, and tell users how to recover from unavailable links. Failed
acceptance keeps one generic message; shared identity policy remains unchanged.

- Passed: `go test ./internal/web -count=1` (161 tests), `make lint`, and
  `make accessibility-smoke` in English and Spanish (members and invitations:
  zero axe violations; keyboard, focus, 320px reflow, reduced motion, and
  accessibility tree checks passed).
- Not run: full `make verify`; no authentication policy, schema, or migration
  changed. `CHANGELOG.md` is aggregated at PR merge time.

## Workspace settings and integrations evidence (2026-11-15)

Ticket #380 groups general and email setup, access and integrations, and data
and activity in the workspace settings navigation. Settings pages use the
generated product name and shared responsive panels. API token, webhook, and
SCIM credential notices explain one-time display and replacement or rotation.
Authorization checks, secret storage/display behavior, no-store responses, and
WebMCP exclusions remain in the existing handlers.

- Passed: focused settings and secret-lifecycle tests, `go test ./internal/web ./internal/i18n -count=1` (162 tests), `make lint`, `make browser-smoke` (42 checks), and `make accessibility-smoke` in English and Spanish (zero axe violations; all covered settings and browser journeys passed).
- The isolated accessibility smoke server uses higher request limits so its complete route audit does not hit production defaults.
- Not run: full `make test` and `make verify`.

## Invitation return and acceptance evidence (2026-11-17)

Ticket #421 stores invitation return state in the database as opaque,
browser-bound hashes. The short-lived handoff stores the invitation ID, not its
raw secret. Return targets use one fixed route; acceptance checks the invited
account and consumes the handoff atomically with membership creation. Expiry,
revocation, resend, replay, pruning, request-log redaction, CSRF, no-store, and
no-JavaScript form behavior have regression coverage.

- Passed: `make test` (34 browser unit tests and all Go packages), `make lint`,
  `make test-postgres` (identity and file packages),
  `go test -race ./internal/identity ./internal/web -count=1` (337 tests),
  `make templ-check`, `make css-check`, and the isolated invitation Playwright
  journey (no JavaScript).
- Passed: invitation lifecycle model check (61 distinct states, no invariant
  errors).
- Not run: full `make verify`; `CHANGELOG.md` is aggregated at PR merge time.

## Import preview evidence (2026-11-15)

Ticket #381 adds a read-only preview for bounded JSON and strict CSV item
imports. The preview validates every record, reports the record count, samples
at most five records, and returns at most ten actionable row errors. It writes
no items. Confirmation requires the same file digest, then the existing
portability transaction rechecks workspace permission and item quota before
creating every row atomically; duplicate titles stay distinct. Both steps use
ordinary forms and need no JavaScript.

- Passed: `go test ./internal/portability ./internal/web ./internal/i18n -count=1`
  (169 tests), `make test` (33 browser unit tests and all Go packages),
  `make lint`, and English/Spanish
  `make accessibility-smoke` (zero axe violations; keyboard, focus, 320px
  reflow, reduced motion, and accessibility-tree checks). Focused tests cover
  no-write preview, row-error bounds, duplicate titles, changed-file rejection,
  and stateless preview/confirmation across two handler instances.
- After stacking #376–#380, `make browser-smoke` passed all 42 checks and
  `make accessibility-smoke` passed in English and Spanish across all covered
  journeys, including import preview; zero axe violations.
- Not run: full `make verify`.

## Item route templ migration evidence (#402)

The Items list and Settings export/import views already render through
`items.templ` and `settings_pages.templ`; the legacy `client-list-view` in
`templates/list-view.html` remains live for the Members route and is not dead
code for this family. The [route inventory](web.md#rendering-migration-inventory)
records item filtering, sorting, paging, shareable URL state, export, and the
preview-first create-only import journey. Existing handler and browser tests
cover route behavior and no-JavaScript import/export.

- Passed: `make templ-check`, `make lint`, and
  `PLAYWRIGHT_PORT=58921 sh scripts/playwright-smoke.sh workspace-admin-data`
  (3 tests; the route-family journey passed).
- Blocked: `make test` timed out after 10 minutes in
  `cmd/template-init.TestGenerateWithClientsProfileRecordsLockAndBuilds`; all
  other packages shown before the timeout passed, including `internal/web`.
- No item-family `html/template` path was removed: the remaining shared list
  template still has a Members caller.

## Account and security UI evidence (#382)

Ticket #382 refreshes the account, language, sessions, security, and password
recovery pages on the shared responsive shell. Account deletion now requires
both the existing password and an explicit confirmation field; the handler
enforces the confirmation and retains the existing owner-transfer restriction.
Password reset errors retain the recovery form and valid CSRF state. EN/ES
strings cover the changed screens.

- Passed: `go test ./internal/web ./internal/i18n -count=1`,
  `make lint`, `git diff --check`, and `node --check scripts/accessibility.mjs`.
- Passed: `make accessibility-smoke` audited `/account`, `/settings/language`,
  `/sessions`, `/security`, and `/password-reset` in English and Spanish with
  zero axe violations and no 320px overflow.
- After stacking #376–#381, `make browser-smoke` passed all 42 checks and full
  `make accessibility-smoke` passed in English and Spanish across all covered
  journeys, including account and security; zero axe violations.
- Not run: full `make verify`; no authentication policy, schema, or API changes.

## Account profile, preferences, language, and appearance evidence (#442)

The `/account` and `/settings/language` templ pages render with the saved
English or Spanish locale and light, dark, or system theme. Existing handler
checks cover successful profile and notification preference saves, invalid
profile and language submissions without overwriting saved values, and
automatic language fallback. A focused rendering matrix covers both routes in
all six locale/theme combinations.

- Passed: `go test ./internal/web ./internal/i18n -count=1`,
  `npm run test:unit`, `make templ-check`, and `make css-check`.
- Blocked: `make lint` and `make test` stop at the existing broken relative
  Markdown link in `docs/htmx-review-438.md`.
- Not run: `npm run typecheck` and `npm run test`; `package.json` defines
  neither script.

## Session list and revocation UI evidence (#445, 2026-11-16)

Ticket #445 migrates `/sessions` to the generated templ account layout. The
page labels the current session and shows active, expired, and revoked status.
CSRF-protected ordinary forms revoke any active session, including the current
session; the latter redirects to sign-in on the next request. EN/ES cover the
status, feedback, and empty states. The page remains no-store and keeps its
WebMCP page marker and script.

- Passed: session rendering and lifecycle tests, including current-session
  revoke, cross-user denial, CSRF rejection, expired state, Spanish empty state,
  and ordinary form behavior; `make test`, `make lint`, `make templ-check`, and
  `make css-check`. English and Spanish `make accessibility-smoke` reported
  zero axe violations, including sessions, keyboard/focus, and 320px reflow.
  `make browser-smoke` passed 42 checks; `make browser-smoke` passed 14 Playwright
  tests.
- Not run: full `make verify`, race suite, security gates, and PostgreSQL tests.

## Items list and editing UI evidence (#413, 2026-11-16)

Ticket #413 migrates the workspace Items page and list fragment to generated
templ views. The route keeps existing workspace authorization, CSRF checks,
localized profile theme, ordinary form submissions, list preferences, sharing,
and responsive table treatment. Route-only JavaScript preserves dirty item
rows and standalone drafts across list swaps, applies successful row versions,
and retains submitted values on edit validation errors. Viewers see a read-only
list; create, edit, and delete writes remain forbidden.

- Passed: focused Items permission, list/preferences, and locale/theme Go tests;
  Items JavaScript regressions; `make verify` on `a605f7c`; and the normal
  generated-template, CSS, race, build, and repository checks.
- Passed: final ordered Playwright suite (30 passed, 2 notification tests
  skipped). It covers dirty row and draft preservation, successful autosave
  version updates before delete, hx-sync overlap, native query history, Spanish
  axe, ordinary no-JavaScript forms, and explicit light/dark/system themes.
  Desktop/mobile light/dark screenshot baselines were visually reviewed.
- Passed: `make accessibility-smoke` in English and Spanish with zero Items
  violations and keyboard/focus/reflow checks; `make browser-smoke` (42 checks);
  `make webmcp-smoke` fallback; and `make docker-smoke`.
- Passed: final spec and standards reviews found no actionable defects. The
  browser regression reproduces and guards the stale-version case where a dirty
  create draft used to cancel an unrelated successful item row swap.
- CI history: an earlier PR head failed accessibility on an ambiguous Items
  heading locator and CSP-blocked inline axe. Both test causes were fixed and
  the previous pushed head passed all 10 CI checks. The updated head still needs
  its CI run.
- Pending: normal-hook commit/push, updated-head CI, and merge verification.

## Notification center UX evidence (2026-11-15)

Ticket #383 restyles the recipient-scoped notification list, makes unread
counts and read state visible, and updates the count plus a polite status from
recipient-scoped SSE. The refresh link and server-rendered page work without
JavaScript; the notification accessibility runner checks the empty state.

- Passed: focused notification handler and JavaScript tests, `make test-unit`,
  `make lint`, `make browser-smoke` (42 checks), and full `make accessibility-smoke`
  in English and Spanish across all covered browser journeys (zero axe
  violations; notifications passed both locales).
- Not run: full `make verify`.

## Public sharing and MCP consent evidence (#385)

Public share pages identify the product, show only the shared item title and
status, and explain the link's scope. Invalid, expired, and revoked links use
the same localized unavailable response. Share creation and revocation show
their consequences in the ordinary workspace form. MCP consent identifies the
client, requested scopes, and selected workspace, and keeps approval as an
ordinary CSRF-protected form submission. Existing no-store, no-referrer,
noindex, session, workspace, scope, and redirect validation remain in force;
these pages do not enable WebMCP.

- Passed: focused public sharing, MCP consent, and WebMCP surface tests;
  `git diff --check`.
- Passed: focused public sharing, MCP consent, and WebMCP surface tests,
  `go test ./internal/web -count=1` (158 tests), `make lint`, and
  `git diff --check`.
- Not run: full `make test` and `make verify`; no data, API, or runtime contract
  changed.

## Public sharing, consent, and error-page templ verification (#409)

Issue #409's route family is already implemented by #430/#491. Public share
projection and unavailable responses use `public_pages.templ`; OAuth consent
and generic request errors dispatch to generated templ views. Existing route
coverage checks public projection, no-store/referrer/robots headers, localized
unavailable states, CSRF enforcement, approval and denial. The authentication
`login.html` file remains outside this family because login routes still use
the shared renderer.

- Route inventory: [public share, OAuth consent, and request errors](web.md#rendering-migration-inventory).
- Passed: `make lint`, `make templ-check`, `go test ./internal/web -run 'TestWebSharing|TestMCPConsent' -count=1`, and `make accessibility-smoke` (public share and MCP consent: zero axe violations in English and Spanish; keyboard/focus/reflow checks passed).
- Failed: `make test` timed out after 10 minutes in unrelated `cmd/template-init/TestGenerateWithoutAgentPrunesAgentSurfaceAndBuilds`; `internal/web` package tests passed in that run.
- Blocked: `sh scripts/playwright-smoke.sh share` found no matching Playwright spec. No dedicated Playwright spec exists for this route family.

## UI migration and generated-app evidence (#386, 2026-11-16)

Ticket #386 inventories all browser page and shared-template files in
[the web contract](web.md#rendering-migration-inventory). The workspace home
is generated by templ. The remaining named `html/template` views are explicitly
deferred there by route family; this is a rendering migration boundary, not an
exception to existing escaping, authorization, fallback, localization, or
accessibility requirements.

- `passed`: `make verify` (lint, unit and race suites, dependency and workflow
  checks, generated API and templ/CSS drift checks, build, and generated-app
  template smoke).
- `passed`: `make browser-smoke` (42 checks).
- `passed`: `make browser-smoke` (five Playwright/Chrome journeys, including
  desktop and mobile screenshots for light and dark themes).
- `passed`: `make accessibility-smoke` in English and Spanish; zero axe
  violations on covered routes, including public share and MCP consent, plus
  keyboard, focus, 320px reflow, reduced-motion, and accessibility-tree checks.
- `not applicable`: PostgreSQL and Docker smoke; this change adds no database,
  API, or runtime behavior.
- The first `make verify` attempt stopped at `css-check` because this fresh
  worktree had no installed npm packages. After `npm ci`, the complete rerun
  passed.

## Shared templ components (#411, 2026-11-16)

Workspace selection and home use shared headings, fields, feedback, buttons,
and cards. [Component rendering tests](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/web/components_test.go)
also cover the table, confirmation, validation, empty-state, and pagination
interfaces for the existing route patterns. A Chrome component fixture checks
the paired table and cards at mobile and desktop widths in both themes,
including keyboard focus, standalone table visibility, and axe. Those route
migrations remain separate; other unused components still require browser
validation as they are adopted.

- Passed: focused component and workspace tests; templ and CSS drift checks;
  lint; Chrome workspace screenshots and journeys; English and Spanish
  accessibility smoke; generated-app template smoke.
- Passed: [templ drift fixtures](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/scripts/test-templ-check.sh), including
  generator failure and added, removed, or changed outputs; the
  [responsive list fixture](https://github.com/dynamiscode/dynamis-code-apps-template/blob/4a282b65db2ad13531a675480c54e94fbd633be8/internal/browsertest/components_test.go).
- Deferred: full `make test` and release verification. No data, API, CLI,
  MCP, realtime, or operational behavior changed.

## Member management validation evidence (#418, 2026-11-17)

The Members route uses a responsive shared list with per-user columns, search,
role filters, sorting, and opt-in paging. Separate ordinary CSRF-protected
forms change roles, remove members, and transfer ownership. The server requires
explicit removal and transfer confirmation; shared identity authorization
continues to enforce owner/admin management and owner-only transfer. Issue #405
verification confirms member routes dispatch to `membersPage`, and invitation
routes dispatch through `renderInvitationComponent` to templ views including
`invitationManagementView`; the legacy `members.html` template has no route
caller. The shared `navigation.html` bridge remains because other
legacy route templates and its parity test still use it.

- Passed: `make test`, `make lint`, `go test ./internal/web/...` (198 tests),
  and `go test -race ./...` (1,050 tests across 36 packages) during initial
  #418 validation. The race run overlapped another worktree's race run; no
  process was interrupted, and this run exited successfully.
- Passed: latest normal pre-push `make ci-local` on `35d759e`; hosted CI
  [43997171044](https://github.com/dynamiscode/dynamis-code-apps-template/actions/runs/43997171044)
  passed `make verify`, PostgreSQL `go test -race ./...`, browser and
  accessibility smoke, WebMCP fallback, container, security, and fuzz checks.
  Source security run
  [43997171088](https://github.com/dynamiscode/dynamis-code-apps-template/actions/runs/43997171088)
  passed.
- Passed: full `PLAYWRIGHT_PORT=58125 ./scripts/playwright-smoke.sh` (20/20),
  including role, removal, transfer, permission denial, CSRF, validation,
  keyboard, Spanish, no-JavaScript forms, mobile axe, and screenshot comparisons
  against desktop/mobile light/dark baselines during initial #418 validation.
- Passed: hosted browser smoke compared desktop snapshots and separate Linux
  mobile light/dark snapshots. The Linux baselines match reviewed hosted CI
  actuals; Darwin and desktop snapshot names and the 5% threshold are unchanged.
- Partial: pinned Linux MCR Chrome 157.0.8103.78 member run passed 4/6 tests.
  Desktop and non-screenshot member tests passed; mobile comparisons expected
  390×1268 and received 390×1244. Hosted CI passes those same mobile checks.
- Passed: `A11Y_PORT=58126 make accessibility-smoke` in English and Spanish;
  Members had zero axe violations in both locales.
- Passed: `WEBMCP_PORT=58127 make webmcp-smoke` fallback and member browser
  action coverage. Native WebMCP was unavailable in the installed Chrome, so
  the member browser test invoked the production registered tool through its
  test shim. It verified the tool prepares and focuses the existing form and
  does not submit it; native-browser WebMCP integration remains unverified.
- Passed: `go generate ./internal/web` with zero generated drift.

## UI performance baseline evidence (#439, 2026-11-17)

- Measured one cold and warm workspace-home navigation and cold/warm settings,
  provisioning, webhooks, audit, import, export and delivery navigation on
  commit `1c2ff7f59d106988976daf1370e52463f60d0896` using isolated synthetic
  SQLite fixtures, Chrome 157.0.8103.79, Playwright 1.64.1 and an unthrottled
  loopback server. Full values and boundaries are in
  [UI measurement](ui-measurement.md) and
  [administration measurement](ui-measurement-admin.md).
- Measured selected warm audit-fragment, import-preview and export interactions.
  Export wire bytes are unavailable; CDP reported a transport failure although
  Playwright completed a local download. One cold favicon 404 appeared on each
  measured navigation; no fix is claimed.
- Partial: Items, Clients, Files, members/invitations, account/security,
  sessions/notifications, setup/login/MFA/recovery and public share have
  behavior tests but no performance measurements. State coverage remains
  incomplete for measured routes too. Both docs list unverified states and
  current route-ticket owners.
- No performance budget or optimization was proposed from one observation per
  cache condition. Per-resource attribution, HTTP compression, upload wire
  bytes, SSE, loading durations, and repeated-run variance remain unmeasured.

## UI performance baseline rerun (#439, 2026-11-18)

- Repeated workspace-home and administration measurements on
  `d47ad87eab45db60315310a662e3d57d46a91e4e` with isolated SQLite fixtures.
  Updated values and exact commands are in
  [UI measurement](ui-measurement.md) and
  [administration measurement](ui-measurement-admin.md).
- All cold navigations again reported a favicon 404. Export completed to a
  local file, but transfer bytes remained unavailable. These observations do
  not add per-resource attribution, loading-state timings, or repeated-run
  distributions.
- Route inventory and incomplete state coverage remain as documented above.
  No performance budgets or fixes are proposed from single samples.
- `go test ./...` passed (1070 tests in 37 packages). `npm run typecheck` and
  `npm run test` are unavailable because neither script is defined.

## UI baseline verification follow-up (#439, 2026-11-18)

- On `20aa17caf09d99acb0bc8b3cd69b9e7fb322fb63`, `npm run test:unit` passed
  (39 tests). The requested `npm run typecheck` and `npm run test` scripts are
  still undefined.
- The full Go suite was not rerun: `SANDCASTLE_VERIFY` is unset in this
  worktree, so the required verification wrapper is unavailable. The previous
  recorded `go test ./...` result remains the latest Go evidence.
- Issue #439 remains partial. The route and state gaps, unavailable wire-byte
  metrics, and no-budget decision remain as recorded above.

## UI identity measurement evidence (#439, 2026-11-18)

- Reused the isolated #449 account, authentication and public-screen evidence
  in [identity measurement](ui-measurement-identity.md). It records cold/warm
  navigation for setup, login, password recovery, account, security, sessions,
  notifications and unavailable public share, plus invalid-login and password
  recovery feedback timings.
- The evidence remains partial: MFA challenge and enrollment, valid public
  share, consent, session revocation, notification delivery, and additional
  validation/error/permission states remain unmeasured. No budget is proposed.
- `npm run test:journeys` passed 112 tests with 2 skipped on this issue branch.
  This is behavior evidence only. The reproducible identity measurement command
  is `UI_MEASURE=identity ./scripts/playwright-smoke.sh`; the home baseline uses
  `UI_MEASURE=1`. Coverage gaps and the no-budget decision remain in
  [identity measurement](ui-measurement-identity.md).

## UI core list measurement evidence (#439, 2026-11-18)

- Added `UI_MEASURE=core ./scripts/playwright-smoke.sh` for reproducible cold
  and warm empty Items, Clients and Files navigation, synthetic Item creation,
  and empty-title browser validation. One run passed on commit
  `4492d2c86536e6f528c7bb9a73287d568ee081ff`; exact values and conditions are
  in [UI measurement](ui-measurement.md).
- Cold list navigations each reported the favicon 404. Items and Clients had
  one unfinished live stream per navigation. The single run sets no budget.
- Populated states, Item edit/server validation, Client detail, member and
  invitation flows, upload/download transfer, permission/no-JavaScript states,
  and repeated-run variance remain unmeasured. Issue #439 remains partial.

## UI measurement rerun on issue branch (#439, 2026-11-18)

- Repeated core, administration, and identity isolated Playwright measurements
  on `132086464fa822f5b2510de4eb061ec3317d5fc5`. Exact commands, current
  interaction results, environment, and known limitations are recorded in the
  linked [UI measurement](ui-measurement.md), [administration evidence](ui-measurement-admin.md),
  and [identity evidence](ui-measurement-identity.md).
- Cold navigations again reported a favicon 404. Export transfer bytes remain
  unavailable; measured states remain partial. No budgets or fixes are claimed.
- `npm run typecheck` and `npm run test` are undefined. `SANDCASTLE_VERIFY` is
  unset, so required wrapped full-suite checks were unavailable. Issue #439
  remains partial; uncovered routes and state gaps are mapped in the evidence.

## UI members and invitations measurement (#439, 2026-11-18)

- Added `UI_MEASURE=members ./scripts/playwright-smoke.sh` for cold/warm
  Members and Invitations navigation and synthetic invitation creation.
  One isolated run passed; exact counts and timings are in
  [UI measurement](ui-measurement.md).
- The cold pages again reported one favicon 404. The invitation URL stayed in
  the browser and was not emitted. Member changes, acceptance and failure,
  permission and no-JavaScript states remain unmeasured. No budget is proposed.
- `npm run test:unit` passed 39 tests. `npm run typecheck` and `npm run test`
  are undefined. `SANDCASTLE_VERIFY` is unset, so wrapped full suites could not
  run. Issue #439 remains partial.

## UI baseline current follow-up (#439, 2026-11-18)

- Repeated the isolated members/invitations runner on
  `9fc03f2c6312086167949344bd97d91c837a3a20`; cold/warm navigation and
  invitation-creation values are recorded in [UI measurement](ui-measurement.md).
- The same-commit core runner reached upload but Chrome closed the page before
  observing its POST. No aggregate results were emitted; upload metrics remain
  unavailable and the failure needs diagnosis.
- `npm run test:unit` passed 39 tests and `git diff --check` passed. The
  requested npm `typecheck` and `test` scripts are undefined. `SANDCASTLE_VERIFY`
  is unset, so wrapped full-suite checks could not run. Issue #439 remains
  partial; route, state and transfer-metric gaps remain in the evidence.

## UI upload measurement follow-up (#439, 2026-11-18)

- Fixed the core measurement locator to target the upload submit button. The
  isolated 256 KiB upload returned 303 with 7 requests, 128,354 encoded bytes,
  1 redirect, zero transport failures and 89.6 ms feedback. Exact environment,
  command and list observations are in [UI measurement](ui-measurement.md).
- Upload failure, progress timing, download transfer, permission and
  no-JavaScript performance states remain unmeasured. Issue #439 remains
  partial; no budget or product fix is claimed.
- Passed: `node --check scripts/ui-measurement-core.mjs`,
  `npm run test:unit` (39 tests), and `git diff --check`. The required
  `npm run typecheck` and `npm run test` scripts are undefined, and
  `SANDCASTLE_VERIFY` is unset, so wrapped full-suite checks are unavailable.

## UI upload request-body measurement (#439, 2026-11-18)

- The core runner now measures the synthetic upload request-body size through
  CDP and keeps it separate from completed response bytes. It stores and emits
  no request headers or payloads. Evidence and exact run conditions are in
  [UI measurement](ui-measurement.md).
- On `e4302a4e831dd384bd65aa199530a7784c1f5ef2`, a 256 KiB upload returned
  303 with 262,477 request-body bytes, 128,354 completed response bytes, 7
  requests, 1 redirect and 83.2 ms feedback. These are body bytes, not full
  wire bytes, and one observation sets no budget.
- `npm run test:unit` passed 40 tests; syntax checks and `git diff --check`
  passed. Requested `npm run typecheck` and `npm run test` scripts are absent.
  `SANDCASTLE_VERIFY` is unset, so wrapped full suites were unavailable. Issue
  #439 remains partial; download bytes, upload failure/progress, and route/state
  coverage remain open.

## Legacy html/template renderer removal (templ finish, PR 1, 2026-11-18)

- Removed `templates/members.html`, `templates/list-view.html`,
  `templates/navigation.html`, the `html/template` navigation bridge, and the
  `html/template` parse and `default:` fallback in `render()`. Every literal view
  name already dispatched to templ, so runtime behavior is unchanged.
  `render()` now panics on an unknown view name.
- Replaced `TestLegacyNavigationBridge` with `TestNavigationComponentsEscapeInput`,
  which calls the templ navigation components directly.
- Removed `TestFormMarkupRules` with the legacy templates it scanned. Its regexes
  do not match templ syntax; the form-markup rules are now a manual review item
  (see `.agents/skills/form-markup/SKILL.md`).
- Updated the template-init pruning and its test, `scripts/check-web-conformance.sh`
  (the dead `templates/*.html` loop is gone), and the stale `docs/web.md` inventory
  text. Earlier dated sections above are historical records and were not rewritten.
- Verified: `make templ-check` (zero drift), `go vet`, `go test ./...`. See the
  command results in the change summary.

## Shared templ status, alert and confirm markup (templ finish, PR 2, 2026-11-18)

- Added `statusLine` in `components.templ` and replaced the text-only
  `p.status[role=status]` lines in clients, files, items and members, plus the
  import preview error in `settings_pages.templ`, which now uses `errorAlert`.
  The `errorAlert` swap adds `tabindex="-1"` to that alert.
- Intentional omissions, kept inline on purpose:
  - Clients delete button: `confirmButton` adds the `danger` class, and
    `.danger` sets a background, so the swap would change its look.
  - Files empty state (`div.file-empty-state.card`), webhook warning alerts,
    the items success alert with a link, members count status with
    conditional text, and the notification and invitation status lines have
    markup that the shared components do not cover.

## Account, language and notifications shell (templ finish, PR 4, 2026-11-18)

- `accountPageView`, `languageSettingsView` and `notificationsPage` now render
  inside `dashboardShell` with `accountHeader`, like security and sessions.
  Their hand-written document, head and topbar are gone. `data-account-page`
  moved from `body` to the page wrapper; no script or stylesheet read the body
  attribute.
- `dashboardShell` loads `/assets/notifications.js` for `NavPage` `notifications`
  (previously loaded from the page head).
- Accepted change: the language page crumb is now the account crumb
  (`accountHeader`) instead of the workspace list crumb, and the notifications
  topbar uses the standard account menu.
- Verified: `go test ./...`, `make templ-check`, `make lint`,
  `make accessibility-smoke` (0 violations on every route it scans).

## Duplicate settings shells folded into dashboardShell (templ finish, PR 5, 2026-11-18)

- Removed `webhooksShell` and `credentialSettingsShell`. Webhooks use
  `dashboardShell` with `dashboardSettingsNavigation`, which renders the same
  sidebar. API tokens and SCIM provisioning use `dashboardShell` with
  `settingsSidebar`, like the other settings pages. Their inner `main` wrappers
  are removed because the shell provides the same `main`.
- WebMCP markers are unchanged for API tokens (`data-webmcp-page="tokens"`) and
  the token page still loads `app.js`. The shell no longer emits
  `data-webmcp-page` for the webhooks or provisioning pages, so those pages keep
  no browser-agent marker.
- Accepted change: the token and SCIM pages now get the `dashboard-workspace`
  body class, the same as the other settings pages. `app.js` moved from the
  start of `body` to the end, like the other shell pages.
- Verified: a before/after render of the settings pages differed only in CSRF
  values, the body class and the `app.js` position. `go test ./internal/web/...`,
  `make templ-check`, `make lint`, `make accessibility-smoke` (0 violations on
  every route it scans).

## Shared page head (templ finish, PR 6, 2026-11-18)

- Added `pageHead(data, title)` in `components.templ`: charset, viewport,
  title, the two stylesheets and `uiHead`. `dashboardShell`, `authLayout` and
  `publicSharePage` render it instead of repeating those lines.
- Public share keeps its own `main` card on purpose. Its layout differs from the
  auth card, so a shared public layout would save little and was not added.
- Accepted change: `clients.css` on the clients pages now loads after `uiHead`
  instead of before it. Stylesheets are not affected by script order.
- Verified: `go test ./internal/web/...`, rendered-page diff against the
  previous state (only CSRF, timestamp and ID noise), `make templ-check`,
  `make lint`, `make accessibility-smoke` (0 violations on every route it scans).

## UI Item edit measurement (#439, 2026-11-18)

- Extended the isolated core runner to edit its synthetic Item and record
  request count, response bytes, request-body bytes, status and feedback time.
  One run returned 200 with one request, 7,273 completed encoded response
  bytes, 119 request-body bytes and 42.2 ms feedback. Full conditions and
  limitations are in [UI measurement](ui-measurement.md). No budget is set.
- Client detail, populated and failure states, permission/no-JavaScript
  coverage, download transfer bytes and other route/state gaps remain. Issue
  #439 remains partial.
- `node --check scripts/ui-measurement-core.mjs`, isolated core measurement,
  `npm run test:unit` (40 tests), and `git diff --check` passed. The requested
  `npm run typecheck` and `npm run test` scripts are absent. `SANDCASTLE_VERIFY`
  is unset, so wrapped full-suite checks are unavailable.

## Workspace home deferred extras (2026-12-23)

`GET /_internal/ui/v1/workspaces/{workspaceId}/home/extras` returns the deferred
workspace dashboard extras `{clientCount, engagementCount, fileCount,
moneyMonth, nextBooking}`. Each section is `null` when its read is denied or
unavailable, never a fabricated zero. The endpoint uses the same session and
`workspace:read` gate as workspace home (`400` invalid workspace, `401`
signed-out or invalid session, `403` non-member or missing read permission).
`moneyMonth` carries `{netMinor, currency, decimals}` for the current UTC month
or `null`; `nextBooking` uses the existing `WorkspaceNextBooking` shape or
`null`. The wire contract is declared in `api/private-ui-openapi.json` and
generated into `frontend/src/server/private-ui-schema.d.ts` and its starter
twin; the browser awaits core workspace home first, streams extras
independently (skeleton then values), keeps extras failures local, and restores
the hero client count from the deferred result. Evidence:
[`home_extras.go`](../internal/uiapi/home_extras.go),
[`home_extras_test.go`](../internal/uiapi/home_extras_test.go),
[`workspace-home.ts`](../frontend/src/server/workspace-home.ts) and focused home
route tests.

## Request observability verification limits (2026-12-23)

Slow request phases (at least 500 ms) log `slow request phase` without request
data. Operator verification of PostgreSQL `pg_stat_statements` is blocked
because the Railway-managed PostgreSQL verification instance does not currently
expose the extension; statement-level timing remains unmeasured. See
[operations](operations.md#health-telemetry-and-limits).
