# 0024: Persisted TanStack Query mutations are rejected

- Status: proposed; no-JavaScript premise superseded by [0036](0036-javascript-first-interactions.md)
- Date: 2026-12-11
- Owners: product and application maintainers

## Context

QUERY-32 proposed persisting paused TanStack Query mutations across
reloads (`setMutationDefaults` plus hydration resume) so a write queued
while offline or mid-flight could resume after the page reloads. ADR 0023
already closed this in passing: mutation variables are never persisted
under the query-persistence whitelist, and that record names this
decision (UNBLOCK-B6) as the record that settles QUERY-32.

Persisting a mutation means persisting its variables — the exact payload
the mutation function will submit. In this frontend that payload routinely
carries the session-bound CSRF secret: POST validators repeat a `csrf`
field, read server-side from the `__Host-csrf` cookie (see ADR 0023's
CSRF-embedding check). Variables can also carry other secrets and
one-shot values (passwords, tokens, membership and invitation payloads)
and non-idempotent writes (creates, sends, payments-path submissions)
whose correct execution is exactly-once from the user's point of view.

A persisted mutation is therefore a replay artifact: browser storage
holds a ready-to-submit write, including its CSRF secret, after the
session, page lifetime, and user intent that produced it have ended.

## Decision

QUERY-32 is rejected. Mutation variables are never persisted to any
browser storage (`localStorage`, `sessionStorage`, IndexedDB, or a query
persister). No `setMutationDefaults`-based resume across reloads, no
persisted mutation queue, and no dehydration of mutation state.

Paused-in-memory mutations remain allowed. A mutation paused by the
query client while the page lives (offline pause, `networkMode` resume on
reconnect, retry backoff per QUERY-30) may resume in the same page
session, because its variables never leave memory, the session and CSRF
secret are still the ones the user submitted under, and Go re-evaluates
identity, membership, permissions, CSRF, and idempotency on the resumed
request exactly as on a fresh one. Paused state dies with the page:
reload, tab close, sign-out, and account switch all discard it, and the
user re-submits through the normal (native-form-capable) path.

The CSRF replay risk is the load-bearing reason, not a hygiene detail:

- A persisted `csrf` value outlives the session it was minted for.
  Resuming after sign-out, expiry, or rotation either replays a dead
  secret (spurious failure the user cannot diagnose) or — if a later
  session's secret is substituted silently — submits a write the current
  user never composed under their own intent.
- Storage readable at rest is readable by XSS in any future script, by
  the next user of a shared browser, and by any code that can read the
  same origin's storage. ADR 0023 forbids serializing CSRF secrets into
  browser-readable stores for queries; mutation variables are worse,
  because they are not just a leaked secret but a submittable write.
- Most POST mutations here are not idempotent: replaying one after an
  ambiguous timeout can duplicate the write (double create, double send)
  with no dedup key for Go to recognize the retry.

Revisit trigger — all three required, for one named mutation at a time:

1. A single named mutation with a measured reload/offline-resume consumer
   (not a blanket "persist all mutations" ask), whose variables contain
   no secrets and no CSRF field by construction.
2. Go-side idempotency for that exact operation: a client-supplied
   idempotency/dedup key honored server-side so a resumed or repeated
   submission is recognized and returns the original outcome instead of
   duplicating the write.
3. CSRF refresh at resume: the persisted variables carry no `csrf` value;
   on resume the client obtains the current session's CSRF secret fresh
   and Go re-validates session, workspace scope, and permissions before
   executing — a resume after sign-out, revocation, or account switch
   must fail closed, never replay.

Until a proposal meets all three, it is not a persistence configuration
question; it is a new decision amending this record for that one named
mutation.

## Consequences

Benefits: no submittable write and no CSRF secret at rest in browser
storage; no cross-session or cross-account replay on shared browsers;
exactly-once semantics stay with the synchronous submit path users
already have (native forms keep working without JS, per the SSR/no-JS
invariant, and persisted mutations never had a no-JS path at all).

Costs: a reload mid-flight or while offline loses the queued write; the
user re-enters or resubmits. No measured consumer needs reload-resume
today — the candidate writes named for QUERY-32 are ordinary form
submits already covered by paused-in-memory resume while the page lives.

Rejected alternatives:

- Persist all paused mutations with `setMutationDefaults`: persists
  variables wholesale, CSRF secret included — the replay artifact above.
- Persist but scrub the `csrf` field: the remaining variables still
  embed the intended write (and possibly other secrets), with no
  idempotency key and no guarantee the resuming session is the
  submitting user.
- `sessionStorage` instead of `localStorage`: shortens exposure but the
  tab session still outlives the authorizing session, and reload-resume
  is precisely the cross-session case being rejected.
- Encrypt/obfuscate persisted variables: the key ships in client JS,
  which is no security boundary (same reasoning as ADR 0023).

## Revisit when

- A named mutation meets all three gates in the Decision: secret-free
  variables, Go idempotency/dedup for that operation, and CSRF refresh
  with fail-closed re-authorization at resume.
- A measured reload/offline consumer appears that paused-in-memory
  resume demonstrably cannot serve, with the loss quantified.
- Go gains a general idempotency-key contract for private UI POSTs;
  that contract gets its own decision before any resume design uses it.
