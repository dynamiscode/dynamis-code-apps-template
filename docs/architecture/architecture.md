# Architecture

This document describes the implemented modular-monolith boundaries.

## Runtime shape

The template is a Go modular monolith. `cmd/server` loads configuration and
calls one composition root in `internal/bootstrap`. Bootstrap opens the
selected database, applies migrations, owns resource shutdown, then waits for
process cancellation.

```text
cmd/server
    -> typed configuration
    -> bootstrap composition root
    -> web / REST adapters
    -> shared identity and item use cases
    -> SQLite or PostgreSQL adapters

optional Agent profile
    -> MCP adapter
    -> REST-only remote CLI

cmd/appctl -> remote REST API only (Agent profile)
```

Business features use vertical slices. Application packages own rules and
transactions. Web, REST, and optional MCP call the same item and identity use
cases. The CLI calls the remote REST API only. WebMCP is a browser-tab-bound
progressive enhancement over the server-rendered web surface; it prepares
visible controls and never becomes a backend or server-MCP transport.

## Dependency rules

- Constructors receive dependencies explicitly. No DI container or service
  locator.
- Interfaces exist only at external boundaries or useful test seams.
- Platform packages cannot import feature transport adapters.
- Request context is passed explicitly; no mutable global request state.
- Go standard library comes first. Database drivers cover the external storage
  boundary absent from the standard library.

## Data and scaling

SQLite is default and limited to one application instance. Startup enables
foreign keys, a 5-second busy timeout, WAL journaling, and one database
connection. The database file belongs on persistent storage.

PostgreSQL uses the same `database/sql` boundary and embedded ordered
migrations. Its pool defaults to four open and two idle connections.
PostgreSQL migrations take a transaction-scoped advisory lock. PostgreSQL is
required before multiple application instances.

Migrations are forward-only and run in one transaction. Applied stream, UUID,
checksum, position, and UTC timestamp live in `schema_migrations_streamed`.
See [migration lifecycle](../template/lifecycle.md#reconcile-application-and-template-migrations)
for ordering and review requirements. Integer primary keys are the main
dialect-specific fragment: the runner renders `{{integer_pk}}` per driver. The
only other one is `{{json_text_expr:COLUMN:KEY}}`, which renders a top-level
JSON text value as a `json_extract` (SQLite) or `::jsonb ->>` (PostgreSQL)
expression. Client custom-field slot indexes use it (ADR 0012). Migration
000044 also renders PostgreSQL identity override and sequence-reset fragments
when rebuilding action history; SQLite needs neither.
The following migration numbers refer to filenames before their conversion to
the template UUID stream. They document historical rewrites, not current filenames.

Migrations 000002 through 000016 and 000018 were rewritten in place for workspace,
member, invitation, API token, item, webhook, and job short IDs under recorded
exceptions: [workspaces, members, invitations, API tokens, and items](../decisions/exceptions/2026-11-11-workspace-short-id-migration-rewrite.md)
and [webhooks and jobs](../decisions/exceptions/2026-11-11-webhook-job-short-id-migration-rewrite.md),
accepted by the repository owner on 2026-11-12.
Migrations 000011, 000012, 000013, and 000016 were rewritten again for sharing, SCIM,
and MCP OAuth record keys under [recorded exception](../decisions/exceptions/2026-11-11-sharing-scim-oauth-short-id-migration-rewrite.md).
Migration 000007 was rewritten in place for the notification key under [recorded exception](../decisions/exceptions/2026-11-12-notification-account-token-short-id-migration-rewrite.md).
Migration 000015 was rewritten in place for the MFA passkey key
under [recorded exception](../decisions/exceptions/2026-11-12-mfa-short-id-migration-rewrite.md).
Migrations 000002, 000003, 000005, 000007, 000012, 000013, 000014, 000015, 000016,
and 000020 were rewritten in place for the user key (`BIGINT` user references and
the `user` short ID) under [recorded exception](../decisions/exceptions/2026-11-13-users-short-id-migration-rewrite.md),
which is `accepted`.
Upgrades use a documented
stop-the-world procedure; SQLite snapshots and PostgreSQL dumps have separate
verified restore paths.

## IDs, time, and transactions

Entity records are keyed by integers, and their public IDs are short IDs from
`internal/platform/id` ([decision 0011](../decisions/0011-identity-integer-keys.md),
[ADR 0009](../decisions/0009-short-id-codec.md)). `id.New()` creates 128 random bits
from `crypto/rand`, hex-encoded, for credentials and protocol state only, such as
session, CSRF, OAuth, MFA, and verification values. Those values are never entity IDs.
Persisted timestamps use UTC RFC 3339 with nanosecond precision. Application
use cases own transactions spanning multiple data operations; repositories do
not start hidden transactions.

Workspaces use an integer key (`INTEGER PRIMARY KEY` on SQLite,
`BIGINT GENERATED ALWAYS AS IDENTITY` on PostgreSQL). `identity.WorkspaceID`
marshals to its short ID, the only form that leaves the process. Webhooks, webhook
deliveries, webhook events, and background jobs use integer keys too;
`internal/webhooks/ids.go` marshals the first three to their short IDs under
their own type codes. Audit targets and actors, idempotency principals, and job
deduplication keys are typed integer keys as well; see the decision for the
exact columns and the two open owner decisions.

Files follow the same pattern with an integer key and the `file` type code.
Migration 000020 rebuilds `files` through a new table and renames it, copying `object_key` unchanged so
stored objects stay addressable. SQLite uses `AUTOINCREMENT` for file keys so a
deleted key is never reused; PostgreSQL identities never reuse keys either.
Object keys use an opaque token, not the integer key.

## Domain state machines

Domain entities with non-trivial lifecycles (such as invitations, jobs, webhooks,
and uploads) model state transitions explicitly rather than relying on implicit
database column nullability checks:

1. **Typed status enum**: Define an explicit string-backed status type
   (e.g., `InvitationStatus`) with named constants for all lifecycle states
   (`pending`, `accepted`, `revoked`, `expired`).
2. **Pure computed status**: Implement a pure method on the model
   `func (m Model) Status(now time.Time) StatusEnum` that evaluates timestamps
   and precedence to compute current status dynamically without side effects.
3. **Canonical transition validator**: Implement a pure transition function
   `func Validate<Resource>Transition(current, target StatusEnum) error`
   enforcing allowed state changes and returning wrapped domain errors
   on illegal transitions.
4. **Service enforcement**: Application services load current status, validate
   the transition before mutating state, execute atomic database updates, and
   record matching audit events.

## Go support

As verified on 2026-08-25, current stable Go is 1.27.0. The module keeps Go
1.26 as language baseline and records Go 1.27 as development toolchain, matching
Go's two-release support window. Version sources:
[Go downloads](https://go.dev/dl/) and
[Go release policy](https://go.dev/doc/devel/release).

OpenTelemetry instrumentation runs without requiring a backend. Bounded
workspace export, retention maintenance, backup/restore, and the database-backed
background-job queue remain platform services; no broker, cache, or
observability stack is bundled.

## Asynchronous state machines

Background queues, workers, and delivery state transitions use pure outcome
evaluators (`EvaluateJobOutcome`, `evaluateDeliveryOutcome`) with explicit typed
status enums (`JobPending`, `JobRunning`, `JobSucceeded`, `JobFailed`;
`DeliveryPending`, `DeliveryDelivered`, `DeliveryFailed`). Handlers and
persistence queries apply the evaluated outcome rather than branching on
attempt counts or lease boundaries inline. State transitions are verified
across attempt boundaries (initial attempt, retry backoff, exhaustion, and
stale lease reclamation) with unit tests before persistence updates.

## Use-case registry and kernel

Actions that have migrated to the shared execution path are registered use
cases in `internal/usecases`. Registration, not the handler, declares the
contract every surface shares for those actions; unmigrated routes remain
legacy handlers (see exclusions below).


### Registering a use case

- Define the action with `usecases.Define[TIn, TOut]`, `usecases.DefineBatch`
  (first-class batch), or `usecases.DefineRaw` (compatibility adapters only;
  prefer `Define`). Schemas are derived from the typed input/output at
  composition time, so surfaces never hand-maintain schema copies.
- `usecases.Meta` carries: `ID` (stable snake-case, e.g.
  `clients_archive`, never a version suffix), `Version` (required `vN`,
  e.g. `v1`), `Title`, `Description`, `Permissions`,
  `PrincipalKinds`, `Risk` (`read` or `write`), server-owned
  `Classification` (`OrdinaryAction()` or `HighRiskAction(category)`; stale or
  unknown metadata fails closed as unclassified), `AuditAction`, `Recovery`,
  `Idempotent` / `RequiresKey`, `ExceptionCandidate`, `NonDelegable`,
  `Scope` (`workspace`, `self`, `platform`, or `token`), `TokenKind` (token
  scope only), `SupportedSurfaces`, `DefaultSurfaces`, and optional `Batch`.
- Attach transport with options: `WithRoute` (HTTP method/path plus a
  `DecodeRequest` framing decoder), `WithScopeResolver` (resource-level
  narrowing of the decoded input), and `WithPropose` (exact pre-change
  preview for approval-gated surfaces). The handler owns domain transactions
  and row-level application of plans; it never re-checks transport-level
  exposure or principal kind.
- Compose once in `internal/appmodules/root`: domain packages return their
  descriptors, root registers them in one `usecases.Registry`, then builds
  one kernel. `Registry.Register` keys descriptors by `(ID, Version)`,
  rejects duplicate `(ID, Version)` pairs and duplicate surface routes, and
  requires a valid `vN` version; `Registry.Validate` (run by `NewKernel`)
  rejects unknown permissions and batch metadata that does not inherit
  scope, risk, permissions, and version from its parent action.

### Surfaces

Four surfaces exist: `api` (public `/api/vN`), `private_ui` (the TanStack
frontend's private API at `/_internal/ui/vN`), `mcp`, and `assistant`.
`WithRoute` applies the descriptor's `Version` to its route path. `api`
serves every registered version under its own version path;
`private_ui`, `mcp`, and `assistant` serve only the latest version of each
stable ID and expose unversioned names. `SupportedSurfaces` declares
where a descriptor *may* run; `DefaultSurfaces` (falling back to supported)
declares where it runs unless deployment exposure narrows it. Thin adapters
translate each transport to the same kernel `Request` and never duplicate
business logic: `httpadapter` (both HTTP surfaces, route bindings, error
classification), `mcpadapter` (tool definitions from input schemas), and
`assistantadapter` (workspace assistant tools).

### Exposure configuration

Deployment policy narrows exposure; it never grants a permission, supplies a
handler, or enables an unsupported surface. Set at most one of
`USECASE_EXPOSURE_FILE` or `USECASE_EXPOSURE_JSON` (see
[configuration](../operations/configuration.md#use-case-exposure)); startup fails on
unknown use-case IDs, unknown or duplicate surfaces, or an `allow` entry for
an unsupported surface. Precedence: global disable, disabled surfaces,
disabled use cases, descriptor defaults, then per-use-case `allow`/`deny`
rules. Config keys are stable use-case IDs and apply to every registered
version of that ID. Changes require restart.

### Kernel execution

`Kernel.Execute` is the single execution path for all surfaces, in this
order: lookup, exposure allow-check, principal-kind allow-check,
authorization, input normalization and schema validation, decode, optional
scope resolution, then the handler.

- **Authorization** is scope-driven. `workspace` requires a live actor in the
  target workspace and a `PlanResourceAccess` plan for *every* declared
  permission (with the owner-recovery plan as fallback for `:read`/`:delete`
  under a managed restriction). `self` requires an authenticated actor and
  any declared permissions on the principal itself. `platform` requires a
  service principal. `token` requires a verified capability-token context
  (for example invitation proof or public intake link), carries no workspace
  permissions, and requires no membership. Deny is the default.
- **Idempotency**: a descriptor with `Idempotent` (or `RequiresKey`, which
  also rejects a missing key) and a supplied key is replayed from the durable
  SQL store (`use_case_idempotency_records`, 24-hour TTL) when the request
  hash matches; reusing the key with different input is a conflict.
- **Audit**: after authorization and decoding succeed, the kernel records
  success or failure through the SQL audit sink into the shared
  `audit_events` table, so existing retention, export, and audit history
  apply. Pre-authorization rejections write no execution audit.
- **Proposals**: `Kernel.Propose` runs the same checks and then calls the
  descriptor's proposal handler. It mutates nothing and writes no execution
  audit.

### Batch use cases

A batch over an existing action is a wrapper descriptor built with
`usecases.DefineBatchActions` / `DefineBatchActionsForIDs`: it inherits
scope, risk, permissions, principal kinds, and classification from its
parent, reuses the parent's per-item input schema, and declares bounded
semantics in `BatchSpec` (`Action`, `MaxItems` 1–100, `Mode` `atomic` or
`partial`, `Deduplicate`). Each item is validated and executed independently
and reported with its own status; `atomic` pre-validates all items and stops
at the first failure. The wrapper invokes the parent handler directly — it
does **not** nest `Kernel.Execute` per item, so items get no individual
idempotency replay or audit records; the batch as a whole is audited once.
On the assistant surface, a batch wrapper is exposed only when its parent
carries a proposal handler: the wrapper then derives an exact aggregate
proposal from the per-item parent proposals. Without a parent proposal the
wrapper stays off the assistant surface whenever the parent also supports
another transport (see exclusions below).

### Permission catalog

`identity.PermissionDeclarations()` plus explicit
`Registry.DeclarePermission` registrations are the permission declaration
table — the definition source for workspace permissions: each declaration
states the permission key (`group:action`), its group and action,
supported grant conditions, and whether a custom workspace role may grant
it. Descriptor permission strings are never a source of permission
metadata. `usecases.Registry` derives the authoritative catalog from
those declarations plus descriptor usage: `Registry.Permissions()`
returns every declared permission with its declaration metadata, enriched
with the use cases, scopes, and scope resolvers that require it, sorted by
permission key, and `Registry.RoleCatalog()` returns the grantable subset
in declaration order for role-editor options and role grant validation.
Composition declares every identity permission into the registry with
`Registry.DeclarePermission`, then installs `RoleCatalog()` with
`Identity.SetPermissionCatalog`; API-token scope listing reads that same
installed catalog, and token minting rejects any scope outside the
installed grantable set, so token scopes cannot exceed what the catalog
declares grantable — except the legacy `resources:read`/`resources:write`
scopes, which remain mintable because the MCP server's API-token scope
check still requires them for tools without a more specific scope mapping.
The `identity` built-in role defaults (`rolePermissions`), the
`featureForPermission` managed-workspace axis, the MCP OAuth protocol
scope allowlist, and frontend i18n label maps are likewise deliberately
retained beside the catalog (listed below), not sources for it. When no
catalog is installed on the identity service (non-composed or test use
without `SetPermissionCatalog`), `Service.roleCatalog()` falls back to
`identity.GrantablePermissionDeclarations()`. Kernel surface checks are
the same funnel: registration and validation reject a descriptor
permission that is neither declared through `DeclarePermission` nor
present in the identity declaration table, and authorization plans access
for every permission a descriptor requires.

Rules that keep the catalog on the one declaration table:

- Grantable status is explicit. A declaration is non-grantable unless
  `RoleGrantable` is true; descriptor usage never makes a permission
  grantable, and a permission that appears only in a descriptor
  (descriptor-only) fails closed: it is rejected at registration and never
  synthesized into `Permissions()` or `RoleCatalog()`. Making one
  grantable requires an explicit `DeclarePermission` declaration with
  group, action, conditions, and grantable status, never inference from
  usage or from splitting the key string.
- Non-grantable declarations remain valid permissions for owner, admin,
  and service policy, but stay out of role-editor options, custom-role
  grants, and API-token scopes — except the legacy
  `resources:read`/`resources:write` token scopes the MCP API-token flow
  still requires (see retained exceptions below).
- Consumers do not fork permission-metadata lists (retained exceptions
  are listed immediately below: built-in role defaults, the feature axis,
  OAuth protocol scopes, frontend label maps, and legacy `resources:*`
  token scopes). Roles, API-token scopes, and kernel
  surfaces (public API, private UI, MCP, assistant) read the
  registry-derived catalog or validate against the declaration table. The
  assistant surface is no exception: a tool derived from a descriptor
  carries every permission the descriptor requires, tools are discovered
  only when the actor plans access for all of them, and approval authority
  is rechecked against all of them, matching the kernel's
  all-permissions check rather than the first permission alone.

Deliberately retained beside the catalog (not duplicates to delete without
replacing their consumers):

- `identity` built-in role defaults (`rolePermissions` in
  `identity/policy.go`) and the coarse `Can*` policy helpers: they define
  what owner/admin/member/viewer roles hold by default, including
  non-grantable legacy scopes, which the catalog does not express.
- `featureForPermission` (`identity/managed_workspace_features.go`): maps
  permissions to managed-workspace features, a different axis from the
  permission catalog.
- The MCP OAuth scope allowlist (`identity.MCPSupportedScopes`, consumed
  by `mcpserver` discovery metadata): a protocol list, not the catalog.
  It includes non-grantable `resources:read`/`resources:write` and omits
  most declared permissions by design; authorization still plans access
  per scope.
- Legacy `resources:read`/`resources:write` API-token scopes: token
  minting accepts these two non-grantable scopes because `mcpserver`
  API-token authentication still checks them for tools without a more
  specific scope mapping. This is the sole exception to grantable-only
  token minting; token scope listing still returns grantable scopes only.
- Frontend label maps for scopes and permission groups: display text
  only; gating facts come from the Go session/catalog responses.

Add a permission by adding one declaration to
`identity.PermissionDeclarations()` (or an explicit `DeclarePermission`
for a registry-only permission, declared before its descriptors register),
then referencing the key from descriptors as needed. Do not add a new
hardcoded permission list in a handler, editor, or surface adapter.

### Contract generation

`internal/usecases/contractgen.GenerateArtifacts(registry, exposure)`
renders deterministic, exposure-filtered contracts for every surface:
public API JSON, private-UI TypeScript types, MCP tool definitions, and
assistant tool definitions. The composed-registry snapshots live in
`internal/appmodules/root/testdata/contracts/`; regenerate them with
`UPDATE_CONTRACT_SNAPSHOTS=1 go test ./internal/appmodules/root -run
TestComposedContractsMatchSnapshots`. `make generate-check` additionally
regenerates `api/contract.gen.go` (`go generate ./api`) and fails if it
drifts. Registration order does not affect output.

### Deliberate exclusions and legacy boundaries

Migration to the registry is per-surface and not claimed complete. Recorded
boundaries:

- **Assistant proposals**: writable descriptors without an exact
  `WithPropose` handler are omitted from the assistant catalog rather than
  exposed as un-previewable writes. Batch wrappers inherit a synthesized
  aggregate proposal only when the parent action has one; otherwise they
  stay off the assistant surface (when the parent supports another transport).

- **Binary and multipart transport** stays a route-decoder hook, not kernel
  JSON input: file upload/download decoders attach the live stream to the
  request context and hand the kernel only JSON metadata. MCP and assistant
  tools carry no binary payloads.
- **Legacy HTTP/private-UI handlers** remain for routes not yet registered;
  exact registry route patterns are mounted alongside the legacy private-UI
  prefix and win in `ServeMux`, with everything else falling back.
  Parity tests (`internal/usecases/parity`) fail on any overlap between
  legacy and registry routes and on duplicate MCP identifiers.
- **MCP compatibility envelope**: a fixed set of legacy MCP tool IDs
  (`registryCompatTools` in `internal/mcpserver/usecase_tools.go`) keeps the
  legacy `workspaceId` argument envelope and legacy safe-error mapping, and
  destructive IDs additionally pass the human-approval gate
  (`registryApprovalTools`). Legacy MCP tools that have no descriptor remain
  direct calls into application services.
- **Token-scoped actions** (invitation proof/landing/continuation, public
  intake submit/check) are registered with `ScopeToken` and no workspace
  permissions; they are never given workspace permissions to fit the kernel.

## Profile composition

Generated applications require Core and Identity. Identity remains included
because Core web, REST, item, and bootstrap paths use its shared authentication
and workspace-authorization services. Agent is optional: when selected, the
generator retains the MCP server, its bootstrap route, the REST-only `appctl`
command, and their tests. Files is optional and requires Core plus Identity. It
adds workspace-scoped private file metadata with explicit state transitions
(Pending -> Ready, Pending -> Failed), local or S3-compatible object storage,
quota reservations across active and failed uploads, and browser/REST surfaces.
Clients is optional and requires Identity and Agent; generation refuses it
without both. It adds the `internal/clients` module (common client fields,
validation, authorization, audit), REST and web create and edit, and migrations
000022 (clients) and 000023 (custom field definitions and 50 slot indexes).
Clients does not depend on the sample Item. Omitting it removes its files
and wiring.
Catalog is optional and requires Identity. It stores workspace-scoped entries and exact decimal-string price options and exposes creation, editing, listing, archiving, unarchiving, and unused-entry deletion through its service, REST, and web. A transaction-scoped in-use checker is injectable; sale linkage is deferred.
Transactions is optional and requires Identity and Clients. It records
workspace-scoped money-in and money-out entries through shared policy. Owners
and admins confirm revision-checked edits; each changed field is audited in the
same transaction. The [Transactions decision](../decisions/0017-transactions-entries.md)
defines entry, correction, and access boundaries.

CompanySite and Integrations remain unimplemented.
