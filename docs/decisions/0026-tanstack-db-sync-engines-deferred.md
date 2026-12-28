# 0026: TanStack DB sync engines are not adopted; trigger absent

- Status: accepted (2026-12-11)
- Date: 2026-12-11
- Owners: product and application maintainers

## Context

DB-09 (`@tanstack/db` sync engines: Electric, PowerSync, Neon Realtime,
Supabase, RxDB, Convex, TrailBase) would give browser collections a
live-replicating backend instead of the current request path: Go private
UI API → TanStack Start server functions / loaders → paginated
view-models (74 loaders, 76 server-function files). The inventory maps
this row as rejected on an architectural counterexample, and
UNBLOCK-R310 records the evidence and sizing this decision needs before
any adoption could be proposed as accepted.

Three facts block adoption today:

- **The Go API is the only source of truth, and its contract is frozen**
  except under ADR 0022's additive-only rule. A sync engine reads the
  database (or a replica) directly and therefore bypasses both the
  frozen contract and the Go use-case layer that owns authorization,
  masking, and audit. Workspace scope is explicit in every Go call
  (repo invariant: pass workspace scope explicitly, deny authorization
  by default in shared application policy, never only in a handler);
  a replication stream has no equivalent per-request check unless one
  is built into the engine's publication/auth layer.
- **The engines are Postgres-shaped.** Electric/PowerSync/Neon-style
  sync is logical replication from Postgres: publications, replication
  slots, per-table shapes, and a sync-service deployment. This repo
  runs SQLite in development (and file-backed local deployments) and
  Postgres in production, behind one schema/migration line. SQLite has
  no logical replication to offer these engines, so dev and production
  would diverge: either Postgres becomes mandatory for every
  contributor/CI/local run, or a custom SQLite adapter reimplements
  the sync protocol — forking the exact behavior the engine is bought
  for.
- **No measured consumer pulls this way.** Every list surface is
  server-paginated at ≤100 rows/page (clients, files, members,
  transactions, engagements; notifications 20/page, board 25/column).
  Live collections would load full collections (DB-02's measured
  counterexample) to join/filter client-side what Go already returns
  as one authorized page. Realtime need is already served by SSE
  invalidation on two surfaces (clients, notifications), which
  re-runs the authorized loader rather than replicating raw rows.

## Decision

Do not adopt a DB sync engine now. DB-09 stays rejected-with-trigger:
no sync engine, no replication publication, no browser database
credentials, and no direct database access from the frontend. Data
continues to reach the browser only through the Go private UI API
(session cookie + CSRF, workspace-scoped use cases) via Start server
functions and loaders, with SSE invalidation for realtime refresh.

Sizing if the trigger ever fires: **L/XL** — XL for the first engine
end-to-end (it is a new backend service plus replication plus auth
plus an offline story, not a frontend change), L per additional
collection thereafter. The first-engine bill, itemized:

| Work item | Why it is required |
| --- | --- |
| New always-on sync service (hosting, upgrades, backups, alerting, cost) | Directly contradicts the current "no additional backend service until its trigger in `docs/template/capabilities.md` is accepted" invariant; needs its own deploy/rollback story |
| Postgres logical replication setup (publications, slots, retention, lag monitoring) | Engine input; slot retention also becomes a disk-growth failure mode to own |
| SQLite story (decision required, see below) | Dev/local/CI parity; the largest single unknown |
| Per-workspace authorization in the sync path (shape/publication scoping by membership, checked at subscribe and on every change) | Replaces the Go handler's 403/404 concealment parity; a leak here is cross-workspace data exposure, not a UI bug |
| Additive Go bootstrap endpoint (UNBLOCK-R311): initial shape/permission payload under ADR 0022 | Clients still need an authorized entry point; contract change must be additive-only |
| Deletion/retention propagation (hard deletes, row purge, account/workspace erasure reaching replicas and browser stores) | Replication copies data *out* of Go's lifecycle control |
| Browser store lifecycle (quota, purge on sign-out/account switch, cross-workspace eviction) | DB-10/QUERY-31 territory; ADR 0023 already denies persisting private query data by default |

Rule changes adoption would require, recorded here so a future
proposal does not smuggle them in:

1. `CLAUDE.md` architecture invariant: permit one named additional
   backend service (the sync engine) as a recorded exception to
   "no broker/service until its trigger is accepted," with the
   trigger text in `docs/template/capabilities.md` accepted first.
2. ADR 0022 scope: an additive bootstrap/shape endpoint is contract
   change under the additive-only rule; anything beyond additive
   (changing existing list endpoints to feed the engine) is a
   breaking change needing its own decision and same-release deploy.
3. Authorization invariant restated for the sync path: deny-by-default
   must hold in publications/shapes, with concealment parity tests
   (non-member sees zero rows, never a 403-shaped leak of existence).
4. Database invariant: either Postgres-only development (CI, local
   preview, template users lose the SQLite path) or a funded custom
   SQLite adapter. This is a product decision, not an implementation
   detail; silent Postgres-only dev would break the template's
   local-run story.

SQLite story, stated plainly: the Postgres-shaped engines do not
support SQLite as a replication source. Options, in cost order:
(a) require Postgres everywhere the sync feature runs and keep SQLite
record-only deployments on the current loader path — two data paths
to maintain and prove equivalent; (b) custom SQLite change-capture
adapter (triggers/outbox in Go) speaking the engine protocol — this
is building the sync engine, XL on its own; (c) run the sync service
against a Postgres read replica fed by Go dual-writes — dual-write
correctness becomes a new consistency problem. None is free, which is
why the sizing is XL, not L.

## Consequences

Benefits: one authorized data path to audit (Go use cases), dev =
production database story (SQLite and Postgres), no new service to
operate, no replication-lag or slot-retention failure modes, and
paginated pages stay small.

Costs: no client-side joins/live queries (DB-02 stays rejected on the
same evidence), no offline-first reads, and realtime freshness costs
one loader refetch per SSE event rather than a streamed delta —
measured acceptable at ≤100-row pages.

Rejected alternatives:

- Adopt one engine now for one collection (e.g. clients): the
  first-engine cost above is paid in full for a surface whose
  authorized page already fits in one request; UNBLOCK-A3's DB-01
  spike must first show a GO on measured payloads.
- Eager sync of full collections: contradicts server pagination caps
  and DB-02's full-load counterexample.
- Browser-direct Postgres access without an engine: worse — database
  credentials in the browser, no Go-layer masking at all.

## Revisit when

- A named product requirement needs offline-first or multi-collection
  live-query behavior that loaders + SSE invalidation demonstrably
  cannot serve, with the gap measured (payload, latency, or
  interaction), not asserted.
- `docs/template/capabilities.md` accepts the sync-service trigger and the
  rule changes 1–4 above are recorded as accepted decisions,
  including an explicit SQLite decision (option a, b, or c).
- A spike (UNBLOCK-A3/A4 GO first) proves a collection's client-side
  working set is bounded and the authorized page load is the measured
  bottleneck.

Until all three hold, DB-09 remains rejected and this record is the
trigger definition, not an adoption plan.
