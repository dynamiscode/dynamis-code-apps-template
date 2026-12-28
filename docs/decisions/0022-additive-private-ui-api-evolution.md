# 0022: Additive-only evolution of the private UI API

- Status: accepted (2026-12-11)
- Date: 2026-12-11
- Owners: product and application maintainers

## Context

ADR 0021 established the private UI API at `/_internal/ui/v1`, separate from
the public `/api/v1`, with `api/private-ui-openapi.json` as the wire source and
`docs/contracts/private-ui-api.md` as the contract. It deploys Go and the TanStack Start
frontend as two artifacts from the same repository revision, as one compatible
release.

A frontend freeze ("Go private UI API unchanged") cannot hold as a permanent
rule: planned frontend work (table facets and aggregation, async form
validation peeks, atomic client-field batch creation) needs new data that no
existing operation returns. Freezing the API would block those features or
force the frontend to compute incomplete results client-side — e.g. facet
counts or totals over a single 100-row page, which would be wrong. A new
protocol version for every addition would add version-skew cost with no
second consumer to protect: the private API has exactly one consumer, the
frontend in the same repository and release.

## Decision

The private UI API (`/_internal/ui/v1`) evolves additively only. The public
`/api/v1` is frozen and out of scope: no change to it is authorized by this
record; a public API change needs its own decision.

Additive changes allowed:

- New endpoints, each a per-resource operation (see below).
- New optional request fields and new optional query parameters, with
  defaults that preserve prior behavior when the field is absent.
- New optional response fields; consumers must ignore unknown fields.

Breaking changes are prohibited under this rule:

- Removing or renaming any endpoint, field, query parameter, or error code.
- Retyping a field, or changing its units, format, or meaning.
- Making an optional request field required, tightening validation, or
  changing defaults or status codes for an existing case.
- Changing response semantics (including ordering, filtering, concealment,
  or paging rules) for an existing operation.
- Adding enum/status values to an existing field unless every consumer is
  updated in the same release to tolerate unknown values.

Any change that needs a breaking change needs a new decision record (and, if
warranted, a new private API version) before implementation. It must not be
smuggled in as an addition.

Per-resource operations only: new endpoints are named, handwritten handlers
for one resource (e.g. facet counts on a list response, a `summary` field, a
`POST .../check` peek, a `.../client-fields/batch` create), calling existing
Go use cases with explicit workspace scope. No generic command/query bus, no
arbitrary predicate or script DSL, and no generic CRUD-on-a-table endpoint.
This restates ADR 0021's "do not invent a generic command bus" for API
growth. Additive does not waive authorization: workspace scoping, deny by
default, 403/404 concealment parity, session/CSRF checks, and
`private, no-store` response handling from the private API contract apply to
every new operation unchanged.

Same-release deploy: Go and frontend ship together from one repository
revision (ADR 0021). Additive changes therefore do not create a compatibility
obligation for independently deployed consumers — there are none — but they
keep any brief deploy skew (frontend ahead of Go, or the reverse) from
breaking served pages: an older frontend ignores new response fields, and a
new frontend must treat a missing optional field or unavailable new endpoint
as absent data, never as an error page. No long-lived multi-version support
is promised.

Contract and ledger obligation: an additive change is not done until, in the
same change set, it updates:

- `api/private-ui-openapi.json` (the wire source), with contract tests green;
- `docs/contracts/private-ui-api.md` (contract prose: shape, semantics, authz);
- generated TypeScript types from the OpenAPI document;
- `docs/template/capabilities.md` where the change discharges or alters a deferred
  trigger or conformance row.

An endpoint or field that exists in code but not in these records is a
defect, tracked like contract drift.

## Consequences

Benefits: frontend features blocked on missing data (facets, cross-page
totals, validation peeks, atomic batch creates) can proceed without a
protocol version bump or a separate frontend/backend release train. The
additive-only rule plus the mechanical OpenAPI diff keep accidental breaking
changes detectable in contract tests.

Costs: the private contract grows monotonically; dead fields cannot be
removed without a new decision and a versioned API. Per-resource operations
mean more endpoints and handlers than one generic bus would, accepted
deliberately: each operation keeps its own authorization, concealment, and
audit semantics auditable.

Rejected alternatives:

- Permanent freeze of the private UI API: blocks the features above or
  forces wrong client-side computation over partial pages.
- Version bump (`/_internal/ui/v2`) per addition: protects consumers that do
  not exist; the single in-repo consumer deploys in the same release.
- Generic query/command bus: loses per-operation authorization and
  concealment precision; explicitly rejected in ADR 0021.
- Changing public `/api/v1` to serve the browser UI: breaks the ADR 0021
  boundary (browser never calls Go directly; no signed user claims in the
  frontend).

Once accepted, this record supersedes any "private UI API unchanged" freeze
line in planning inventories for additive changes within this rule. It does
not amend ADR 0021; it governs evolution of the boundary ADR 0021 created.

## Revisit when

- A required change is breaking under the definition above (new decision
  record, possibly a versioned private API).
- Go and frontend release cadences decouple (independent deployment, support
  for skewed versions beyond one release, or a second private-API consumer).
- A measured product need requires a public `/api/v1` change, or a
  cross-resource operation that per-resource endpoints cannot express
  without duplication.
