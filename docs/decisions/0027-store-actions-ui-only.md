# 0027: TanStack Store actions are UI-only, never a submit path

- Status: accepted (2026-12-11); no-JavaScript premise superseded by [0036](0036-javascript-first-interactions.md)
- Date: 2026-12-11
- Owners: product and application maintainers

## Context

STORE-04 maps TanStack Store's actions pattern
(`createStore(value, actionsFactory)` → `store.actions.*`) onto this
frontend and rejects it for mutations: store actions are client-only
JavaScript methods, and every mutation here travels a native
`<form method="post">` (146 native POST forms) to a Start server
handler / server function with the session cookie and CSRF field,
enforced again by Go. The no-JS invariant is load-bearing — the same
form must submit correctly with JavaScript disabled — and a store
action has no no-JS path at all. UNBLOCK-R304 records the boundary so
a future store adoption (STORE-01, itself blocked on a named
cross-route consumer per STORE-08's census: 0 context providers, 0
cross-route consumers today) cannot quietly become a second,
unauthorized write path.

The boundary matters beyond forms. A store action named *submit*,
*save*, or *delete* would: bypass the native form's field names and
retry-page behavior (`server/*-form.ts` re-render); skip the
`router.invalidate()` / `invalidateQueries` freshness discipline
mutations follow today; hold CSRF/session values in client state
(ADR 0023/0024 already deny persisting or replaying these); and
duplicate Go's authorization decision in a layer that cannot make it.

## Decision

If TanStack Store is ever adopted, store actions are **UI-only**:
they may change client presentation state and must never submit,
mutate server state, or stand in for a form's submit path.

Allowed (presentation state, loss of which is cosmetic):

- Disclosure/open state (sidebar, dropdowns, dialogs), transient
  selection/highlight, scroll-adjacent UI flags.
- Derived display values recomputed from loader/query data already
  on screen (counts, filtered views) — the loader remains the source
  of truth; the store holds no second copy of server data (STORE-03).
- Draft-adjacent UI state that is *not* submitted from the store:
  e.g. which section of a form is expanded. The draft's submit still
  happens through the native form carrying the fields.

Forbidden (submit path and its inputs):

- Any action that calls a server function, `fetch`, or a mutation to
  create/update/delete server state. Mutations keep exactly one path:
  native form → server handler/server function → Go use case
  (TanStack Query `useMutation` as a JS-enhancement layer over that
  path, per QUERY-21, is a separate decision and is not a store
  action).
- Holding or applying credentials: no CSRF token, session value,
  invitation token, or workspace permission set in a store, action
  closure, or persisted store state (extends the ADR 0023 denylist
  and STORE-11).
- Action names or shapes that present as commands over server data
  (`store.actions.deleteClient()`, `saveSettings()`). Review treats
  these as boundary violations even if the implementation currently
  routes through a form submit under the hood.

Enforcement: adoption PRs grep for mutation calls reachable from
store actions (the UNBLOCK-R304 acceptance: ADR text plus grep showing
no mutation via store actions). A store found on a submit path blocks
merge until the write moves to the native-form path.

## Consequences

Benefits: the no-JS invariant has one mechanical meaning — every
write is a form the server can render, retry, and re-validate; CSRF
and authorization stay in the two places that already enforce them
(server function validators, Go use cases); store adoption, if a
consumer ever appears, cannot fork the write path by accident.

Costs: store-driven conveniences that *feel* like actions (instant
toggle-save without a form) stay unavailable; a toggle that must
persist is a native POST button-form (the FORM-30 confirm-only
pattern), which is more markup than a store call but works without
JS.

Rejected alternatives:

- Store actions as the mutation API with native forms kept only as a
  legacy fallback: two write paths, one untestable without JS, and
  the exact QUERY-22 outcome already rejected (mutation as sole
  submit path destroys the no-JS fallback).
- Store actions allowed when they merely *trigger* an existing form
  submit programmatically: indistinguishable in review from a direct
  mutation call, and couples UI state to submit semantics; the form
  submit stays user-event-driven.
- Rely on naming ("UI actions only" by convention, no record): the
  R304 gap this ADR closes; conventions without a grep-backed rule
  drift on the first urgent feature.

## Revisit when

- STORE-01 is adopted for a named cross-route consumer (R301
  threshold met) and the census names an action-shaped consumer that
  this boundary blocks, with the no-JS cost of that specific action
  stated and accepted as a new decision.
- The no-JS invariant itself is repealed by an accepted amendment
  (UNBLOCK-R6-class exception first) — this boundary falls with it
  and must be re-decided, not silently dropped.
- A second submit mechanism is accepted for a named surface
  (e.g. QUERY-22 after amendment), making "the submit path" plural
  by decision rather than by drift.
