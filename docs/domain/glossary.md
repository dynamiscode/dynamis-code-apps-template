# Glossary

Canonical vocabulary for the Go-backed application and its frontend migration.
Use these terms in issues, docs, tests, and identifiers. Definitions point to
the source that owns the behavior; when they disagree, the source wins.

## Legacy generator terms

| Term | Meaning | Source |
|---|---|---|
| Legacy template | The former Go modular monolith and generator in this repository, replaced by the new application scaffold. | [Frontend migration decision](../decisions/0021-tanstack-start-frontend.md) |
| Release checkout | A verified semantic-version checkout used as generator input. | [Template lifecycle](../template/lifecycle.md) |
| Legacy generated application | A project created by legacy `template-init` from a release checkout; owns its product behavior. | [Template lifecycle](../template/lifecycle.md) |
| Legacy template lock | `template.lock`: legacy provenance (source, version, commit, UTC time, profiles). Contains no credentials. | [Template lifecycle](../template/lifecycle.md) |
| Profile | A selectable bundle of application capabilities: `Core`, `Identity`, `Agent`, `Files`, `Clients`, `Catalog`, and `Transactions`. `Core` and `Identity` are required; the target scaffold preserves the supported set and dependency graph. | [Template lifecycle](../template/lifecycle.md), [Frontend migration decision](../decisions/0021-tanstack-start-frontend.md) |
| Core | Always composed. The base application foundation. | [Template lifecycle](../template/lifecycle.md) |
| Identity | Always composed with Core. The shared authentication and authorization boundary. | [Authentication](../contracts/authentication.md) |
| Agent | Optional. Adds the MCP server, the REST-only `appctl` client, a bootstrap route, and an Agent smoke test. | [Template lifecycle](../template/lifecycle.md) |
| Files | Optional. Adds file support on object storage; requires Identity. | [Files decision](../decisions/0005-files-object-storage.md) |
| Streamed upload | A file upload whose bytes pass through the application to the object store, on every storage driver. Replaces the retired term "presigned upload". | [Streamed S3 uploads decision](../decisions/0010-streamed-s3-uploads.md) |
| Presigned URL | A short-lived, signed object-store URL. Used for S3 downloads. Presigned PUT is not a REST upload path; uploads are streamed uploads. | [Streamed S3 uploads decision](../decisions/0010-streamed-s3-uploads.md), [Files decision](../decisions/0005-files-object-storage.md) |
| Instance administrator | Installation-level administration. Never grants workspace access. | [Authentication](../contracts/authentication.md) |
| Workspace | The tenant boundary. Ordinary workspace authority comes from active membership; planned delegated management permits specified management operations without membership. | [Authentication](../contracts/authentication.md), [Delegated management decision](../decisions/0019-delegated-management-authority.md) |
| Workspace short ID | The public form of a workspace's integer key: a Sqids string. The only form in paths, arguments, bodies, and responses. | [Architecture](../architecture/architecture.md#ids-time-and-transactions) |
| File short ID | The public form of a file's integer key: a Sqids string with the `file` type code. The only form in file paths, bodies, and responses. | [Architecture](../architecture/architecture.md#ids-time-and-transactions) |
| Short ID | The public form of an entity's integer key: a Sqids string from a per-type alphabet. Strictly decoded; the only form of an entity ID in paths, arguments, bodies, and responses. Credentials are not short IDs. | [Identity keys decision](../decisions/0011-identity-integer-keys.md), [Short-ID codec decision](../decisions/0009-short-id-codec.md) |
| Type code | The registry name of an entity kind, such as `client` or `audit_event`. It seeds that kind's short-ID alphabet and is never placed in the encoded string. Audit `targetType` values use these codes, except key-less targets such as `session`. | [Identity keys decision](../decisions/0011-identity-integer-keys.md) |
| Integer key | An entity's internal primary key, stored in tables and references. Never accepted or returned by a public surface. | [Identity keys decision](../decisions/0011-identity-integer-keys.md) |
| Workspace mode | The instance setting that selects `single` or `multi` workspace operation. | [Configuration](../operations/configuration.md) |
| Management relationship | Planned relationship through which a managing workspace has specified management authority over a managed workspace, without membership. | [Delegated management decision](../decisions/0019-delegated-management-authority.md) |
| Management grant | Planned authorization for named management categories, with separate rights to exercise and delegate them. | [Delegated management decision](../decisions/0019-delegated-management-authority.md) |
| Child promotion | The planned move of a deleted managed workspace's direct children to its manager, without expanding that manager's authority. | [Management relationship lifecycle decision](../decisions/0020-management-relationship-lifecycle.md) |
| Management preset | A planned, workspace-owned reusable set of management controls applied as a snapshot, not a template profile or billing plan. | Plan: Define reusable management profiles (DCS-276) |
| Workspace creation allowance | Planned user-level limit on existing workspaces a person directly created, separate from managed workspace resource limits. | Plan: Define hierarchical resource and feature limits (DCS-274) |
| Workspace resource limit | Planned ceiling on a resource used by a workspace and its managed descendants; shared capacity is not reserved for individual descendants. | [Shared capacity decision](../decisions/0018-managed-workspace-shared-capacity.md) |
| Workspace feature restriction | Planned control that denies an installed feature to a workspace and its managed descendants without deleting feature data. | Plan: Define hierarchical resource and feature limits (DCS-274) |
| Membership | A user's link to one workspace, carrying one role. | [Authentication](../contracts/authentication.md) |
| Role | A protected permission collection: `owner`, `admin`, `member`, or `viewer`. Prose may say "administrator" for `admin`. | [Authentication](../contracts/authentication.md#workspace-permissions) |
| Owner | The role that can delete the workspace and transfer ownership. Cannot be removed or demoted by ordinary membership changes. | [Authentication](../contracts/authentication.md#workspace-permissions) |
| Invitation | A workspace invitation to join with a role. Managed by owners and admins. | [Authentication](../contracts/authentication.md#workspace-permissions) |
| Workspace creation invitation | A planned invitation to one email address to create and own a new managed workspace, distinct from an invitation to join an existing workspace. | Plan: Define managed workspace invitation journey (DCS-277) |
| Session | A browser authentication record. Stores only hashes of its secret and CSRF values; re-checks membership on protected operations. | [Authentication](../contracts/authentication.md) |
| Theme preference | A user's profile appearance setting: `system` (follows the OS), `light`, or `dark`. Owned by the user, not the workspace. | [Authentication](../contracts/authentication.md) |
| Token | A bearer credential for REST, MCP, or CLI access. Shown once; intersected with the user's current role on every use. | [Authentication](../contracts/authentication.md#workspace-permissions) |
| Clients profile | Optional profile for workspace clients and their custom fields. Requires Identity and Agent. | [Clients decision](../decisions/0013-clients-profile.md) |
| Client | A workspace-scoped record of a party the workspace manages, such as a customer. Holds common fields and custom values. | [Clients decision](../decisions/0013-clients-profile.md) |
| Customer-to-client grant | Planned revocable permission for an authenticated customer to use one linked client's customer journey, distinct from workspace membership. | [Customer access decision](../decisions/0033-customer-public-access.md) |
| Promotional permission | A person's permission for promotional communication for a specific channel and purpose, separate from operational communication. | [Customer access decision](../decisions/0033-customer-public-access.md) |
| Common field | A fixed client field every workspace has: display name, email, phone, notes, and archived-at. Defined by the template. | [Clients decision](../decisions/0013-clients-profile.md) |
| Custom field | A client field a workspace defines, typed as text, number, date, yes/no, or single choice. | [Clients decision](../decisions/0013-clients-profile.md) |
| Choice option | A selectable value of a single-choice custom field. | [Clients decision](../decisions/0013-clients-profile.md) |
| Archive | Hides a client or custom field from default views and keeps its data. Reversible. A client is archived by setting its archived-at date. | [Clients decision](../decisions/0013-clients-profile.md) |
| Audit event | An append-only identity record, shown read-only in Settings → Audit history. | [Audit decision](../decisions/0006-workspace-audit-history.md) |
| Export | The authorized `dynamis-code.workspace/v1` workspace export. | [Data lifecycle](../contracts/data-lifecycle.md) |
| Backup | A complete encrypted database backup. Not the same as an export. | [Data lifecycle](../contracts/data-lifecycle.md), [Operations](../operations/operations.md) |
| Webhook | A workspace-scoped HTTP delivery of Client events, signed with HMAC-SHA256. | [Webhooks decision](../decisions/0004-webhooks.md) |
| Outbox | Database rows written in the same transaction as a Client change, delivered later by a `webhook.delivery` job. | [Background jobs decision](../decisions/0005-background-jobs.md), [Operations](../operations/operations.md) |
| Background job | A durable database-queued job, claimed under a lease. | [Background jobs decision](../decisions/0005-background-jobs.md) |
| Workspace email settings | A workspace's email provider and sender identity. Unconfigured workspaces use the instance default; a planned managed connection can take precedence. | [Workspace email settings decision](../decisions/0009-workspace-email-settings.md), Plan: Define managed connection settings and secrets (DCS-275) |
| Managed connection | A planned, manager-applied snapshot of a connection configuration for a managed workspace, separate from its local configuration. | Plan: Define managed connection settings and secrets (DCS-275) |
| Provider | The external service that delivers email. Configured per workspace, or by the instance default. | [Workspace email settings decision](../decisions/0009-workspace-email-settings.md) |
| Sender identity | The address and display name email appears to come from. | [Workspace email settings decision](../decisions/0009-workspace-email-settings.md) |
| Account email | Email about a person's own account, such as verification or password recovery. Always uses the instance default. | [Workspace email settings decision](../decisions/0009-workspace-email-settings.md) |
| Workspace email | Email sent on behalf of a workspace, such as invitations. Uses that workspace's email settings. | [Workspace email settings decision](../decisions/0009-workspace-email-settings.md) |
| Instance default | The email configuration owned by the deployment. Fills in for unconfigured workspaces. | [Workspace email settings decision](../decisions/0009-workspace-email-settings.md) |
| Encryption key | A deployment-owned secret that protects credentials stored in the database. | [Workspace email settings decision](../decisions/0009-workspace-email-settings.md) |
| Realtime | One-way SSE delivery, such as recipient-scoped notification events. | [Web](../contracts/web.md#realtime-contract) |
| MCP | Server-side Model Context Protocol tools. Never access SQL or run shell commands. | [MCP](../contracts/mcp.md) |
| Use-case ID | Stable snake-case identifier for one action, without a version suffix. Shared across every surface. | [Architecture](../architecture/architecture.md#registering-a-use-case) |
| Use-case version | Explicit `vN` contract version on a use case. Keys the registry together with the use-case ID. | [Identity and versioning decision](../decisions/0037-usecase-identity-and-versioning.md) |
| Surface version placement | Public API and private UI routes carry the use-case version in their path; MCP and assistant expose unversioned names; private UI, MCP, and assistant serve the latest version only. Config keys use the stable use-case ID. | [Identity and versioning decision](../decisions/0037-usecase-identity-and-versioning.md) |
| WebMCP | Optional browser-tab enhancement, separate from server MCP. Feature-detected; the ordinary form path always works. | [Web](../contracts/web.md#webmcp-progressive-enhancement) |
| `appctl` | The REST-only remote CLI for the Client API. Has no database access. | [CLI](../contracts/cli.md) |
| Capability | A standard or feature recorded in the conformance ledger with its status and evidence. | [Capabilities](../template/capabilities.md) |
| Deferred trigger | The concrete condition that must be accepted before a deferred capability is added. | [Capabilities](../template/capabilities.md) |
| Exception | An approved, time-limited deviation from a normative standard. Security exceptions need security-owner approval. Expired exceptions are non-conforming. | [Exceptions](../decisions/exceptions/README.md) |
| Decision record | A durable architecture choice in `docs/decisions/NNNN-title.md`. Status: proposed, accepted, or superseded. | [Decisions](../decisions/README.md) |

## Planned finance and inventory terms

These terms describe the approved model, not implemented capabilities.

| Term | Meaning | Source |
|---|---|---|
| Account | A cash or bank location whose balance represents available funds, not a general-ledger account. | [Finance and inventory decision](../decisions/0034-finance-inventory-boundaries.md) |
| Receivable | An amount owed to the workspace, distinct from a receipt of money. | [Finance and inventory decision](../decisions/0034-finance-inventory-boundaries.md) |
| Payable | An obligation the workspace owes, such as a supplier bill, distinct from its payment. | [Finance and inventory decision](../decisions/0034-finance-inventory-boundaries.md) |
| Supplier | A distinct workspace party supplying goods or services; a client link is explicit. | [Finance and inventory decision](../decisions/0034-finance-inventory-boundaries.md) |
| Debt | Principal owed by or to the workspace, distinct from interest and fees. | [Finance and inventory decision](../decisions/0034-finance-inventory-boundaries.md) |
| Collection in transit | An identified collection not yet settled into a bank account. | [Finance and inventory decision](../decisions/0034-finance-inventory-boundaries.md) |
| Deposit | An evidenced bank receipt settling identified collections and their reconciled fees and adjustments. | [Finance and inventory decision](../decisions/0034-finance-inventory-boundaries.md) |
| Card liability | An amount owed on a card, not bank cash. | [Finance and inventory decision](../decisions/0034-finance-inventory-boundaries.md) |
| Stock movement | A recorded change in a product's physical quantity, including receipt, sale, consumption, return or correction. | [Finance and inventory decision](../decisions/0034-finance-inventory-boundaries.md) |
| FIFO cost lot | A purchase quantity with its exact unit cost, consumed in first-in, first-out order. | [Finance and inventory decision](../decisions/0034-finance-inventory-boundaries.md) |

## Target application terms

Vocabulary for the new reusable application scaffold and its UI/backend boundary.

| Term | Meaning | Source |
|---|---|---|
| Template | A reusable Go backend and TanStack Start application scaffold, built and maintained in this repository. | [Frontend migration decision](../decisions/0021-tanstack-start-frontend.md) |
| Browser-facing BFF | The same-origin TanStack service that owns browser routes, SSR, and cookies, then calls Go's private UI API from server-side code. The browser never receives Go's private service address or credential. | [Frontend migration decision](../decisions/0021-tanstack-start-frontend.md) |
| UI backend | The Go application that owns product rules, authorization, and persisted state for the user interface. | [Frontend migration decision](../decisions/0021-tanstack-start-frontend.md) |
| Private UI API | The private TanStack-to-Go HTTP/JSON contract consumed by the server-side BFF; separate from public `/api/v1`. | [Private UI API contract](../contracts/private-ui-api.md) |
| Go-issued session | An opaque session created and validated by Go. TanStack stores it in the host-only `__Host-session` cookie and forwards only its value over the private API; Go rechecks current authorization. | [Frontend migration decision](../decisions/0021-tanstack-start-frontend.md), [Authentication](../contracts/authentication.md) |
| shadcn/ui | The styled React component base; the new app owns its local components and visual composition. | [Frontend migration decision](../decisions/0021-tanstack-start-frontend.md) |
| Vercel UI SDK | Beta React UI behavior primitives supplied by `@ui-sdk/core` and `@ui-sdk/react`; distinct from Vercel AI SDK. | [Frontend migration decision](../decisions/0021-tanstack-start-frontend.md) |
