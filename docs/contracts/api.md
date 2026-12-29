# HTTP and REST API

The server exposes health checks, workspace identity management, optional Clients, and private Files. The canonical machine contract is [`api/openapi.json`](../../api/openapi.json); the live reference is `GET /api/openapi.json`.

Quick check:

```sh
curl http://127.0.0.1:8080/api/openapi.json
```

Catalog profile: Readable entry create and list responses include a positive `revision` for name and duration. Send it as `If-Match: "v1"` (substituting the current number) on entry PUT. Missing preconditions return 428; malformed or stale preconditions return 412. Reload the entry before resolving a conflict. Browser and REST entry edits share the revision; price and archive changes do not affect it. This prerelease v1 cutover is covered by the [approved exception](../decisions/exceptions/2026-11-25-catalog-v1-revision-precondition.md).

Catalog profile: `GET /api/v1/workspaces/{workspaceId}/catalog` requires `catalog_entries:read` and returns active entries; `includeArchived=true` includes archived entries. Prices require `prices:read` and `currencies:read` to appear. Entry creation requires `catalog_entries:create`, `prices:create`, and `currencies:read`. Entry edits, archive, unarchive, and delete require `catalog_entries:update`, `catalog_entries:archive`, `catalog_entries:restore`, and `catalog_entries:delete`, respectively. Adding, editing, and removing prices require `prices:create`, `prices:update`, and `prices:delete`, respectively, plus `catalog_entries:read` and `currencies:read`. Fixed prices require a non-negative decimal string amount; manual prices omit amount. Both require currency and variant, and accept optional eligibility. New or changed prices must use an enabled workspace currency and its configured decimal precision; unchanged legacy prices remain editable. Price IDs are typed short IDs. Decimal amounts are returned exactly as supplied; currencies are trimmed. Invalid input returns 422. Deleting an entry reported in use returns 409 and recommends archiving. Creation requires a nonempty `prices` array and saves the entry and prices in one transaction. Removing the last price returns 409. Adding a row requires an active entry; a foreign entry or price cannot be mutated through another workspace. For legacy entries with no prices, list with `includeArchived=true`, unarchive an archived entry, add a real price with `POST /{entryId}/prices`, and archive it again if needed. No price is invented and existing data is retained; until repaired, legacy entries may remain price-less. Booked entries cannot be deleted; sale linkage remains deferred.

Booking routes require both Clients and Catalog. `GET /api/v1/workspaces/{workspaceId}/scheduling/resources/{resourceId}/bookings` requires `bookings:read` and returns the resource schedule in the workspace time zone. `POST` requires `bookings:create`, a catalog entry ID, and an RFC 3339 start instant. The service derives the end from the entry duration and returns `201` with the created booking. Missing duration and out-of-hours starts return distinct 422 problems; overlaps return 409. Bookings start in the `booked` state. `PUT /{bookingId}/status` requires `bookings:update` and records `done`, `cancelled`, or `no-show`; later changes return 409. Cancelled and no-show bookings release their slots; done bookings keep them.

Booking creation accepts an optional `engagementId`. `PUT /api/v1/workspaces/{workspaceId}/scheduling/bookings/{bookingId}/engagement` requires `bookings:update` and replaces or clears the link; the body requires `engagementId`, either a same-workspace ID or null.

Transactions payment methods: `GET /api/v1/workspaces/{workspaceId}/transactions/methods` requires `payment_methods:read`. Each result has a stable `id`, editable `name`, and `enabled` state. `POST` requires `payment_methods:create` and `{"name":"..."}`. `PUT` requires `payment_methods:update` and `{"id":"...","name":"...","enabled":false}`. Names are nonblank and at most 64 Unicode characters. Disabling the last enabled method returns `409` with code `last-payment-method`. Transactions entries use the stable method ID, not its current name.

Transactions entries use `GET/POST /api/v1/workspaces/{workspaceId}/transactions/entries`.
Creating an entry requires a nonblank `description` of at most 200 Unicode
characters after trimming. `note` remains optional and separate. Readable entry
responses include `description`; historical entries can have an empty description.
Listing requires `transactions:read`. Creation requires `transactions:create`,
unrestricted `currencies:read` and `payment_methods:read`, and applicable read
access to any selected client or expense category. A refund uses
`refundOfEntryId` and requires unrestricted `transactions:read`. Refunds cannot
exceed the unrefunded remainder. A replacement using `replacesEntryId` requires
read and void access to the original entry. A refund replacement must retain its
original receipt link.

`POST /transactions/entries/{entryId}/void` requires `transactions:void` and a
JSON body with `kind` set to `refund` or `non_refund`, matching the entry, and an
optional `reason`. Voiding a refund or a receipt requires unrestricted
`transactions:read`. A receipt with active refunds cannot be voided. Readable
responses include correction links and void details.
List accepts optional `clientId`, `categoryId`, `paymentMethod`, `direction`
(`in` or `out`), `from`, and `to` query parameters. Filters combine with AND;
dates use inclusive `YYYY-MM-DD` bounds. `page` is 1-based, with 100 entries
per page.

`GET /api/v1/workspaces/{workspaceId}/transactions/totals` requires `transaction_totals:read` and returns totals over visible transactions.
The `period` query parameter is `this_month` (default), `last_month`, or
`custom`. Custom periods require inclusive `start` and `end` dates in
`YYYY-MM-DD` format. Presets use the workspace time zone. Results contain
separate totals per currency, with payment-method and expense-category
breakdowns. Amounts are exact decimal strings in minor units. Categories include
their stable ID and archived state. Refunds count as money out; voided entries
are excluded.


## Consumer quickstart

API tokens are created from the workspace Settings API-token screen or through
`POST /api/v1/workspaces/{workspaceId}/tokens` using an existing bearer token
with `workspace:read`. The token secret is returned once. Keep it in an
environment variable; do not commit or log it.

```sh
export BASE_URL=http://127.0.0.1:8080 # no trailing slash
export WORKSPACE_ID='<workspace short ID>'
export TOKEN='<token secret>'
```

Clients endpoints use operation-specific permissions such as `clients:read`, `clients:create`, and `clients:update`. Tokens must belong to the workspace in the URL. See [Clients endpoints](#endpoints) for supported operations.

Managed workspace limit reads return the direct limits' `revision`. Send that
value as `expectedRevision` when updating limits through REST or the
`managed_limits_update` MCP tool. Direct managers with `invitations:create`
and `workspace:update` can read only the revision through
`GET .../managed-workspaces/{targetId}/limits/revision` or
`managed_limits_revision`. A stale revision is rejected; read the revision
again before retrying. Existing clients must add this field.

The `appctl management limits-revision` command reads the revision. Pass it to
`appctl management limits-set --expected-revision`; the command does not retry
a stale update automatically.

Errors use RFC 9457 Problem Details. Missing or invalid credentials return `401`; insufficient scope returns `403`; malformed, unknown, or foreign workspace IDs return `404`. Stale `If-Match` writes return `412`; stale managed-limit writes return `409`.

Every problem includes `type`, `status`, `detail`, `instance`, `code`, and
`requestId`. Include `X-Request-ID` on requests when correlating a client log;
the server returns the accepted or generated request ID.

## Endpoints

- `GET /api/v1/intake/{token}` returns the current consent statement, its
  version, and owner-published active catalog offerings for that intake link,
  without workspace or client data. Unknown, disabled and unavailable links
  return `404`.
- `POST /api/v1/intake/{token}` accepts a public intake submission. Name,
  consent, and phone or email are required; notes are limited to 2,000
  characters. Offering selections include the published entry and price
  revisions, request key and reviewed consent version from discovery; a stale
  consent version returns `409` without storing a client. Success returns `204`
  without workspace or submission data; unavailable links, archived or
  unpublished offerings, and workspaces without an open stage return `404`.
  A matching workspace client flags the new client as a possible duplicate;
  no existing record is changed. Offering interest stores an informational
  timestamped snapshot, not a sale, contract or binding price.
- `GET /health/live` reports process liveness without dependencies.
- `GET /health/ready` checks the database with a bounded timeout.
- `GET /api/openapi.json` serves the exact embedded contract.
- `POST /api/v1/auth/login` creates an HTTP-only browser session and returns
  its CSRF token, or returns a short-lived MFA challenge when a configured
  factor is required. Complete that challenge with
  `POST /api/v1/auth/mfa/passkey`, `/mfa/totp`, or `/mfa/recovery`.
  `POST /api/v1/auth/logout` requires the session CSRF token.
- MFA status and factor management use the session-cookie endpoints under
  `/api/v1/auth/mfa`. Enrollment/removal requires CSRF plus fresh
  authentication; a current password is accepted, while a recent OIDC sign-in
  or MFA-authenticated session can satisfy the same step-up. Enrollment
  responses show recovery codes once only.
  TOTP enrollment material is `no-store`; factor secrets are never returned
  after enrollment. Passkey IDs in list and removal (`DELETE
  /api/v1/auth/mfa/passkeys/{passkeyId}`) are short IDs; a malformed or unknown
  ID returns the same `mfa-invalid` problem as a missing passkey. Challenge tokens and
  recovery codes are secrets, never row IDs.
API resources use `Authorization: Bearer <token>`. The token must belong to the
path workspace and include each permission required by the operation. The user's
current workspace grants and any resource conditions also apply. Related resources
can require additional permissions. Browser session rules are documented in
[authentication](authentication.md).

Some mutations return `204` without a record when the caller cannot read the
affected resource. A generic response does not confirm that a particular hidden
record exists or changed.

- `GET /api/v1/workspaces/{workspaceId}/export` returns the bounded versioned
  workspace export described in [data lifecycle](data-lifecycle.md). With Clients enabled, `engagementNextActions` and `engagementActionHistory` include nullable owner and actor user short IDs; `engagementStageHistory` includes retained actor user short IDs and stage transitions.
- Members: `GET /members` returns all members unless `limit` or `page` is
  supplied; with either parameter it returns `total`, the number of members,
  and the `page` returned. Also `PATCH /members/{memberId}`, `DELETE /members/{memberId}`,
  and `POST /ownership` with body `{"memberId": "<short ID>"}`.
- Invitations: `GET/POST /invitations`, `POST /invitations/{invitationId}/resend`,
  and `DELETE /invitations/{invitationId}`.
- Current-user tokens: `GET/POST /tokens`, `PATCH/DELETE /tokens/{tokenId}`.
- Member, invitation, and token paths take short IDs only. A malformed,
  unknown, or foreign ID returns `404`, code `not-found`, with the same body.
  Token secrets are random values, not encoded IDs, and are returned once on create.
- Current-user sessions: `GET /api/v1/sessions` and
  `DELETE /api/v1/sessions/{sessionId}`.
- Webhooks: `GET/POST /api/v1/workspaces/{workspaceId}/webhooks`,
  `DELETE/POST /api/v1/workspaces/{workspaceId}/webhooks/{webhookId}` (delete
  or rotate at `/secret`), and `GET /api/v1/workspaces/{workspaceId}/webhooks/{webhookId}/deliveries`.
- Files: `GET/POST /api/v1/workspaces/{workspaceId}/files` lists, uploads, or
  initiates a file; `GET /files/{fileId}` returns metadata and a short-lived
  download URL; `PUT /files/{fileId}/content` streams the bytes of an initiated
  upload through the application on every driver, and the file becomes ready
  there for local storage. On S3 the file stays pending until
  `POST /files/{fileId}/complete` verifies the stored object, and the initiate
  response's `uploadUrl` points at the content route. File IDs are the file
  short ID (ADR 0009, type `file`) and the only form in paths and bodies;
  malformed, unknown, and integer-key IDs return the same not-found problem.
  Multipart `POST /files` requires one nonblank `Idempotency-Key` header of at
  most 128 bytes and one `File-SHA256` header containing the 64 hexadecimal
  characters of the SHA-256 digest of the file part's bytes. This breaks existing
  multipart clients. Generate a new unpredictable key for each upload and reuse
  it with the same filename and declared digest when retrying. A changed
  declaration returns `409`; an accepted upload is checked against its actual
  bytes. Limit rejections replay for matching declarations without reading the
  entire rejected stream, so the server cannot independently verify unseen bytes.
  Results remain recoverable for at least 24 hours. Missing or invalid headers
  return `400` before writing. JSON upload initiation does not require them.
  In the browser, a retry of a rejected upload can remain unconfirmed if the
  original body was not fully read. Check the previous upload and acknowledge it
  before starting another. Temporary storage remains charged until cleanup is
  verified.
- SCIM: create/revoke the dedicated credential with
  `POST/DELETE /api/v1/workspaces/{workspaceId}/scim-token`, then use
  `GET/POST /scim/v2/{workspaceId}/Users`, `GET/PATCH/DELETE
  /scim/v2/{workspaceId}/Users/{userId}`, `GET
  /scim/v2/{workspaceId}/Groups`, and `GET/PATCH
  /scim/v2/{workspaceId}/Groups/{admin|member|viewer}`. SCIM uses
  `application/scim+json`, exact `userName`/`externalId` filters, bounded
  `startIndex`/`count` pagination, strong ETag/If-Match, and safe SCIM error
  responses. Group ETags advance for SCIM user changes and ordinary workspace
  membership changes, including both sides of a role move. Group PATCH supports
  member arrays and bounded filtered member removals. User DELETE deactivates
  the workspace mapping; POST retries without `externalId` return the existing
  normalized workspace mapping.
- SCIM resource `id` and group `members.value` are the user's short ID. The
  `{userId}` path takes only that short ID; the IdP `externalId` is stored and
  filtered as an IdP value but is never accepted in a path or member value.
  Malformed, unknown, and foreign IDs, and external IDs, return the same SCIM
  not-found error. When `externalId` is omitted, the stored external ID defaults
  to the user's short ID.
- User IDs in responses and exports are short IDs only: `userId` on tokens and
  sessions, `ExportMember.userId`, file `ownerUserId`,
  and audit `actorUserId` and user `targetId`. Integer keys are never emitted.
  An audit `targetId` is the short ID of the entity named by `targetType`; a
  target with no integer key (a session, MFA challenge, external identity,
  notification preference, or SCIM group) has no `targetId`.
- Audit `targetType` for a keyed target is that entity's registry type code,
  for example `user`, `token`, `public_link`, `mfa_passkey`, or `workspace`
  (registry in `internal/platform/id`). Key-less targets use their own names (`session`, `mfa_challenge`, `external_identity`,
  `notification_preference`, `scim_group`). The earlier names `scim_user`,
  `api_token`, `public_share`, `passkey`, and `workspace_email` are retired.

Identity and workspace routes use `Authorization: Bearer <token>`. The token
must belong to the path workspace and include each permission required by the
operation. Member and invitation actions use separate permissions, such as
`members:read`, `members:delete`, `invitations:read`, and `invitations:create`.
Ownership transfer is restricted to the owner. Export requires `exports:create`.
REST intentionally has no workspace list/create endpoint; those operations are browser-only.

Token create returns `secret` once only; token lists never return it. Invitation
create/resend returns an invitation URL and delivery status, not a standalone
secret. Session responses contain metadata only and never session or CSRF
secrets. Problem details and logs exclude credentials, authorization headers,
session values, invitation values, connection strings, and signed URLs.

- Engagement stages: `GET` and `POST /api/v1/workspaces/{workspaceId}/engagement-stages` list and append stages. Reads require `engagement_stages:read`; creation requires `engagement_stages:create`. Supply a nonblank name of at most 200 characters and kind `open`, `won`, or `lost`. New workspaces have no stages. Lists include archived stages and their archive state. Archive with `POST .../engagement-stages/{stageId}/archive`, requiring `engagement_stages:archive`. Reordering requires `engagement_stages:update`. Both archive and reorder mutations are audited.

  `GET .../engagement-stages/{stageId}/engagement-count` requires `engagement_stages:read` and, when Clients is enabled, `engagements:read`. The count includes only visible engagements and returns `{"count": integer}`. A missing, archived, or foreign stage returns HTTP 400; an unauthorized request returns HTTP 403. Use this count as `expectedCount` when preparing a reorder.

  `POST .../engagement-stages/reorder` requires all of these JSON fields:

  - `ids`: every stage short ID exactly once, in the requested order.
  - `snapshot`: every stage in the current list order, with its `id`, `name`, `kind`, and `archived` values.
  - `movedId`: the short ID of the stage being moved.
  - `newKind`: the destination kind, `open`, `won`, or `lost`.
  - `expectedCount`: the number of engagements currently in the moved stage.
  - `confirmed`: a boolean confirming a change of kind.

  A stale snapshot or engagement count returns HTTP 409 `stale-stages`. A kind change without confirmation returns HTTP 409 `confirmation-required`. The server applies the stage kind, order, and audit event atomically without changing engagement or history rows. This is a breaking change to REST v1: an older request containing only `ids` returns HTTP 400. Upgrade clients together with the server.
- Engagements: `POST /api/v1/workspaces/{workspaceId}/engagements` requires `engagements:create`, `engagement_stages:read`, access to the selected client, a nonblank name (trimmed, at most 200 Unicode code points), a workspace client short ID, an unarchived open stage short ID, and optional notes. Clients omitting the name or stage ID must update their requests. `PUT .../engagements/{engagementId}/name` requires `engagements:update` and a `name` with the same validation; an unchanged migrated name longer than 200 code points remains valid. Name changes are audited. Creation fails if the selected stage is missing, closed, archived, or belongs to another workspace. `GET .../engagements/{engagementId}` requires `engagements:read`; stage history depends on stage read access. `POST .../engagements/{engagementId}/stage` requires `engagements:update`, `engagement_stages:read`, and a `stageId` belonging to an unarchived workspace stage. Each move records actor, time, and both stage IDs and writes an audit event. Closed engagements can be reopened. Client deletion also deletes its engagements, next actions, and stage history.
- Engagement label: `GET` and `PUT /api/v1/workspaces/{workspaceId}/engagement-label` read and set the workspace label. An empty label resets it. Reading requires `workspace:read`; changes require `workspace:update` and are audited. REST resource names remain canonical.
- Next actions: `PUT .../engagements/{engagementId}/next-action` sets text, an optional `dueDate` (YYYY-MM-DD), and optional `ownerId` (a workspace member's user short ID); an empty object clears it. Changes require `engagements:update` and are audited. `GET .../engagements/due` requires `engagements:read` and lists visible open-stage engagements due on or before the current UTC date. Stage moves preserve the action.
- Quotes: `PUT .../engagements/{engagementId}/quote` sets `status` to `not_sent`, `sent`, `pending`, `accepted`, or `declined`, with optional `amount` (non-negative decimal string, up to 12 integer and two fractional digits) and `dateSent` (YYYY-MM-DD). New engagements default to `not_sent`. Changes require `engagements:update` and are audited; stage moves preserve the quote. No document or signature is created.
- Assignment: `PUT .../engagements/{engagementId}/assignee` sets `assigneeId` to a workspace member's user short ID; an empty value or object clears it. Changes require `engagements:update` and are audited. Assignment survives stage changes.
- Agreement: `PUT .../engagements/{engagementId}/agreement` records or clears `recorded` and an optional `fileId`. The file short ID must identify a ready file in the same workspace. Changes require `engagements:update` and are audited. The reference grants no file access and survives stage changes.
- Clients (Clients profile): `GET` and `POST /api/v1/workspaces/{workspaceId}/clients`
  list and create clients. `GET` and `PATCH /api/v1/workspaces/{workspaceId}/clients/{clientId}`
  read and edit one client; `PATCH` requires `If-Match` with the client ETag.
  `POST .../clients/{clientId}/archive` sets `archivedAt` and requires `clients:archive`; `POST .../unarchive` clears it and requires `clients:restore`. Both are idempotent. Readable clients are returned with their ETag; a caller without read access can receive `204` instead.
  `DELETE .../clients/{clientId}` permanently deletes a client, its custom values, engagements, next actions, and engagement stage history in one transaction. It requires applicable `clients:delete` access and an unconditional `engagements:delete` grant. The latter is required even when the client has no engagements. OAuth credentials must include that permission too. The endpoint returns `204`.
  The list pages newest first by default, numbered from `page`, takes the `sort` and
  `filter` parameters below, and has no free-text search in v1.
  Client IDs are short IDs. Malformed, integer, unknown, and foreign IDs return
  the same `not-found` problem. Reads require `clients:read`; creation requires
  `clients:create`, and edits require `clients:update`.
- Client timeline: `GET .../clients/{clientId}/timeline` returns manual entries in ascending date order, 50 per page by default; `limit` accepts 1–100 and `page` is 1-based (maximum 1,000,000). Continue until a page contains fewer entries than the limit. `POST` appends an entry with `type`, `text`, optional `channel`, and optional `correctsId` (an entry of the same client). Types are `note`, `call`, `visit`, `document`, `update`, `change`, and `delay`; channels are `phone`, `whatsapp`, `email`, `in_person`, and `other`. Text is required and limited to 2,000 characters after trimming. Entries include author, creation time, and correction reference; they cannot be edited or deleted. Reads require client read permission; writes require client write permission.
- Client custom values: `GET .../clients/{clientId}/values` lists the active
  fields with each value (`null` when unset). `PUT .../clients/{clientId}/values/{fieldId}`
  stores a text value (`{"value": "..."}`, 1 to 500 characters after trimming) and
  `DELETE` on the same path clears it. Reads require `clients:read` and applicable
  field access; writes require `clients:update` and applicable field access. Both
  writes need `If-Match` with the client ETag. A readable client is returned with
  a new ETag; otherwise the response can be `204`. Archived fields refuse writes. A blank value
  is refused; use `DELETE` to clear. A value is returned as text: a canonical
  decimal for `number`, `YYYY-MM-DD` for `date`, and `true` or `false` for
  `yes_no`.
- Client list query: `sort=<field>` orders the list by one field, and
  `sort=-<field>` descends. A field is `displayName`, `email`, `phone`, `notes`,
  `createdAt`, `updatedAt`, or a custom field's short ID. Number fields sort
  numerically, and other text sorts by bytes. Empty values sort last in both
  directions. Ties break by client ID in the same direction.
  `filter=<field>:<operator>:<value>` may repeat, and conditions combine with AND.
  The value may contain colons. `is_empty` takes an empty value (for example,
  `filter=email:is_empty:`) and matches absent, null, or empty values. Operators by field kind:
  - Text (`displayName`, `email`, `phone`, `notes`, and custom text): `equals` or
    `contains`. Matching is case-insensitive for ASCII letters only, in both
    dialects. Non-ASCII letters match as typed.
  - Number, date, and timestamps (`createdAt`, `updatedAt`): `equals`, `before`,
    `after`, or `between`. Timestamps take RFC3339 values. `before` and `after`
    are strict. `between` takes `from,to` and is inclusive. A number's `equals`
    compares canonical decimal text, so `10.0` matches `10`.
  - Yes/no: `equals` with `true` or `false`.
  - Single choice: `equals` with one or more comma-separated option IDs. It
    matches any listed option.
  `archived=<value>` selects which clients the list shows. `active` (the default)
  excludes archived clients, `archived` shows only archived clients, and `all`
  shows both. Any other value returns `invalid-request` (400). A sort or filter
  that is unknown, archived, or malformed returns `invalid-request` (400).
  A client list always includes `total`, the number of clients the filters and archived value match across all pages. Clients have no free-text search in v1.
- Client custom fields: `GET` and `POST /api/v1/workspaces/{workspaceId}/client-fields`
  list fields (archived ones only with `includeArchived=true`) and define a text,
  number, date, or yes/no field (`type`: `text`, `number`, `date`, or `yes_no`).
  `POST .../client-fields/{fieldId}/archive` and `.../restore` change a
  field's archive state. Listing, creation, archive, and restore require
  `client_fields:read`, `client_fields:create`, `client_fields:archive`, and
  `client_fields:restore`, respectively. A field has no slot in responses.
  Refused definitions return `resource-limit` (409) when
  `CLIENT_FIELDS_MAX_PER_WORKSPACE` is reached.

## Webhooks

Webhook management requires `webhooks:read` or `webhooks:manage`. Creation and
secret rotation return a secret once; all later responses omit it. Delivery
requests include `Webhook-Id`, `Webhook-Timestamp`, and
`Webhook-Signature: v1,<base64>` where the HMAC input is
`Webhook-Id + "." + Webhook-Timestamp + "." + body`. Consumers must verify the
signature, reject stale timestamps, and deduplicate by `Webhook-Id` because
retries are at-least-once. The server records at most five attempts and
exposes only redacted delivery status and error categories.

Webhook, delivery, and event IDs are short IDs, and `Webhook-Id` is the event's
short ID (type `webhook_event`). Integer keys and malformed IDs are never
accepted: a malformed, integer, or unknown webhook ID gets the same not-found
problem as a missing webhook.

## Transactions expense categories

Creating, renaming, and archiving workspace categories require
`expense_categories:create`, `expense_categories:update`, and
`expense_categories:archive`, respectively. Listing requires `expense_categories:read` and includes archived categories.
There are no defaults. Active category names must be unique within a workspace;
an archived name may be reused. Entries accept an optional active `categoryId`
only for money out. Historical entries expose the current name even after archival.
Audit history records category names on creation and archival, and the previous
and new names on rename. See the OpenAPI contract for routes.

## Contract rules

Errors use RFC 9457 `application/problem+json` with a stable `type`, `code`,
HTTP `status`, safe `detail`, request `instance`, and `requestId`. Internal
errors never expose implementation details.

Common error codes are `invalid-request`, `not-found`, `precondition-required`,
`precondition-failed`, `idempotency-key-required`, `idempotency-conflict`,
`insufficient-scope`, and `rate-limited`. Clients should branch on `status` and
stable `code`, not on human-readable `title` or `detail`.

Clients collections support numbered pages, documented filters and sorting. Client updates require `If-Match` with the current ETag; stale writes return `412`. See the Clients endpoint contract above.

## Compatibility

Additive response fields and new endpoints are backward compatible. Clients
must ignore unknown response fields. Removing or changing a field, status,
operation, or meaning requires a new major path such as `/api/v2`.

Deprecated operations remain available for at least one published minor
release and 90 days. Mark them in OpenAPI with `deprecated: true`, publish the
replacement and removal date, and keep generated artifacts synchronized with:

```sh
go generate ./api
git diff --exit-code -- api/contract.gen.go
```
