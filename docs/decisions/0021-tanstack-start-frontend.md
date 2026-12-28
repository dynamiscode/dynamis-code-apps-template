# 0021: TanStack Start frontend with Go UI backend

- Status: accepted
- Date: 2026-12-09
- Owners: product and application maintainers

## Context

The current server-rendered UI is not the desired product experience. The application needs a fresh React interface with server-side rendering, while preserving Go ownership of business rules and authorization. The current ADR 0001 architecture is superseded for this application migration; its generator/template assumptions are not constraints on the target architecture.

## Decision

Replace the current generator and Go-rendered UI with a new reusable Go + TanStack Start application scaffold built from scratch. TanStack Start runs as a separate SSR service. Do not reuse the old generator or its UI implementation.
Use shadcn/ui for styled React components and Vercel UI SDK (`@ui-sdk/react`, `@ui-sdk/core`) for unstyled interaction primitives where they fit. Pin versions and review upgrades deliberately because the SDK is beta. Vercel AI SDK is not approved. The workspace AI assistant architecture is accepted separately in [ADR 0029](0029-ai-integration-amendment-proposed.md).

TanStack Start owns browser routes, SSR, browser cookies, and the BFF. Go creates and stores opaque sessions and session-bound CSRF secrets. TanStack sets host-only `__Host-session` and `__Host-csrf` cookies from values returned only over the private API. Go stores only SHA-256 hashes. Go validates the live session and rechecks current membership and permissions for every protected operation; TanStack issues no signed user claims.
The private UI API uses `/_internal/ui/v1`, is reachable only through the private service network, and requires a separate per-environment bearer service credential. The BFF forwards only `Cookie: session=<opaque secret>` to Go. It requires an explicit `X-CSRF-Token` for mutations and checks the exact public origin; Go verifies the session-bound token. Keep the API separate from public `/api/v1`. See the [Private UI API contract](../contracts/private-ui-api.md) for cookie, error, cache, auth-flow, and streaming rules.
TanStack streams Go-authorized files and event streams without buffering. Go owns content access and event authorization.
The Go service serves no browser UI: no HTML rendering, UI assets, or page routes. It retains domain/application services and the private UI API, plus required machine-facing public APIs and protocols. The initial vertical slice is sign-in, workspace selection, and workspace home; migrate incrementally, with no Go-rendered UI remaining at cutover. ADR 0029 defines the separate optional AI architecture and its release gates; it does not claim the feature is implemented. [ADR 0032](0032-reply-draft-policy.md) records a scoped DCS-440 reply-draft policy amendment without changing this service or security boundary.

## Target repository and service boundary

Keep one versioned repository and the current root Go module. Add `frontend/` as
an independently built TanStack Start service with its own package manifest and
lockfile. Keep root orchestration thin; do not add a root Go workspace, root
npm workspace, cross-language runtime library, or separate repository.

```text
repo/
├── go.mod, go.sum
├── cmd/server/                 Go executable
├── internal/bootstrap/         configuration, composition, lifecycle
├── internal/httpapi/           existing public REST API
├── internal/uiapi/             private UI API adapter
├── internal/web/               legacy UI, removed at cutover
├── internal/...                domain, auth, persistence, jobs, protocols
├── frontend/
│   ├── package.json, lockfile
│   └── src/                    TanStack routes, React UI, server-only BFF
├── api/private-ui-openapi.json accepted private wire contract
└── Makefile                    thin service orchestration
```

The existing public `/api/v1` contract and its source documentation stay
unchanged. The private API document is `api/private-ui-openapi.json`; it is the
wire source for that boundary. Generate TypeScript types from it. Keep Go
handlers handwritten and use the small server-only TanStack fetch adapter
defined in the [private API contract](../contracts/private-ui-api.md). Do not generate a
full client or invent a generic command bus. Domain and persistence packages
know neither HTTP wire types nor frontend code.

Go builds and runs without Node dependencies. The frontend builds from
`frontend/` without importing Go runtime code. Root commands delegate to each
service's native commands. Build two service artifacts from the same repository
revision; deploy them as one compatible release. The root Go module remains the
Go service boundary.

## Request and runtime ownership

```mermaid
flowchart LR
  Browser[Browser UI] -->|same-origin UI requests| Edge[Public ingress]
  Edge -->|UI routes and SSR requests| Web[TanStack SSR and BFF]
  Client[Public API client] -->|/api/v1| Edge
  Edge -->|/api/v1| Public[Go public API]
  Web -->|private network, service credential, session, CSRF on writes| Private[Go private UI API]
  Public --> Domain[Go application services]
  Private --> Domain
  Domain --> Store[(Database and object storage)]
```

TanStack owns browser routes, React rendering, SSR, host-only cookies, and
server functions. Its server-only adapter calls `/_internal/ui/v1`; the browser
never receives the Go private address or service credential. Forward only the
opaque session value, not the browser's complete cookie header. Send the
explicit CSRF header for mutations and require the exact configured origin.
Go authenticates the service credential, validates the session, and checks
current authorization on every operation. For writes, it also validates CSRF.
Keep the public API separate; the browser UI uses TanStack server functions,
not `/api/v1`.

Ingress sends UI routes to TanStack and the existing public `/api/v1` path to
Go. It never exposes `/_internal/ui/v1`. OIDC initiation, callbacks, and
browser-facing consent pages belong to TanStack; Go retains credential, MFA,
state, nonce, PKCE, session, and authorization checks. Preserve other
machine-facing protocols and their existing owners. Any handler or service
currently wired only through `internal/web` must be retained or moved if a
public protocol, worker, private UI operation, or other supported behavior uses
it.

Go startup keeps its current configuration, database migrations, domain
composition, workers, and public APIs, and adds only the private UI adapter. It
serves no HTML, page routes, or frontend assets. TanStack loads only its
server-side configuration and serves SSR/BFF traffic. Deployment supplies one
canonical public origin to the services that need it; the frontend alone owns
the private Go address and per-environment service credential. Neither value
enters browser bundles or responses.

Keep service-specific health and readiness checks. The Go service drains
requests and workers before closing persistence; TanStack drains active SSR and
BFF requests while Go remains available. DCS-326 owns exact probes, routing,
environment wiring, shutdown order, local topology, and deployment artifacts.

## Retained and removed behavior

Retain Go domain and application services, authorization, persistence and
migrations, background jobs, public REST and machine protocols, data behavior,
and the current capability combinations. Keep `internal/httpapi` separate from
`internal/uiapi`; both call the same Go-owned services.

Remove Go page handlers, templates, embedded UI assets, browser-specific
mutations, view-only formatting, UI middleware, HTMX/Alpine behavior, and old
Go UI routes only after their page or protocol owners have migrated. Do not add
compatibility routes for old UI URLs. Remove the old release-checkout
copy/prune/rewrite generator after DCS-325 replaces it. Do not delete shared Go
services merely because the legacy page handler constructed them.

The route inventory owns 72 page/state families and three non-page contracts.
DCS-350 removes Go UI only after all of them have TanStack/BFF owners. Public
protocols, OIDC validation, uploads/downloads, event streams, and other
machine-facing behavior remain available through their assigned adapters.

## Capability and implementation boundaries

Preserve the current capability set and dependency graph: `Core` and `Identity`
are required; `Agent`, `Files`, `Clients`, `Catalog`, and `Transactions` remain
optional. `Agent`, `Files`, and `Catalog` require `Identity`; `Clients`
requires `Identity` and `Agent`; `Transactions` requires `Identity` and
`Clients` (therefore `Agent`). `CompanySite` and `Integrations` remain
non-selectable. DCS-325 owns the new capability manifest, dependency closure,
generation, and checks that omitted capabilities leave no imports, routes,
schemas, or configuration references. It does not port the legacy generator's
release-checkout copy/prune/rewriter workflow.

DCS-324 records architecture only. DCS-325 builds the scaffold and generator;
DCS-326 implements local and production topology on that scaffold; DCS-323
wires the BFF to the private API after the service layout and topology exist.
DCS-327 configures shadcn/ui and Vercel UI SDK in the new frontend. Later design
system and page tickets build on that scaffold. Page tickets own their
screen-specific behavior; shared UI behavior belongs in shared components.

Keep verification focused on shared boundaries and distinct risks. Follow the
minimum proof in the private API contract: service-auth rejection, expired or
revoked sessions, CSRF failures, permission changes, signed-out SSR, and one
representative BFF mutation. Do not add a page-by-page end-to-end suite.

## Architecture synthesis

Retain the Go module at the repository root and add a separate frontend service.
Moving Go under `services/go-api` would relocate build configuration and
tooling without improving runtime or API boundaries; separate repositories
would add release and contract coordination. Adopt the service-directory
candidate's explicit ingress split, warning about services wired only through
`internal/web`, and capability-output validation. The selected design keeps
public and private API contracts distinct, avoids its generic command
abstraction, and follows the accepted session-forwarding contract exactly.

The chosen visual stack remains React, shadcn/ui, and Vercel UI SDK. Vercel AI
SDK remains unapproved. ADR 0029 defines the optional workspace AI architecture.

## Consequences

SSR and browser mutations share the TanStack BFF boundary; the browser never calls Go directly. Deploy both services from the same release. Go session issuance, CSRF, current authorization, the private OpenAPI contract, `private, no-store` SSR responses, and file/event streaming are security- and correctness-critical.

The current Go-rendered UI and generator are replaced, not extended. Existing Go use cases and domain behavior remain authoritative; TypeScript owns presentation only. Removing page handlers must not remove behavior used by the private UI API, public REST API, CLI, MCP, authentication protocols, realtime delivery, uploads/downloads, or other machine-facing protocols.

## Revisit when

The TanStack service cannot meet deployment or security requirements, Go needs to own browser sessions directly, or a measured product requirement shows the private UI API boundary is unnecessary.
