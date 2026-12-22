# 0025: SSE-owned queries do not refetch on window focus

- Status: proposed; no-JavaScript clause superseded by [0036](0036-javascript-first-interactions.md)
- Date: 2026-12-11
- Owners: product and application maintainers

## Context

QUERY-06 left `refetchOnWindowFocus` undecided per surface: the router
sets no override (`frontend/src/router.tsx:9-20` sets `staleTime`,
`gcTime`, and `retry` only), so the TanStack Query default applies —
a stale query refetches when the window regains focus. That default is
right for queries nothing else refreshes. It is wrong for the two
queries an SSE stream already keeps fresh.

UNBLOCK-D1 measured the overlap on the clients list: a tab refocus
after a stale period can race an SSE `client.changed` event, and both
paths fetch — 1–2 requests for one logical refresh, bounded only
because the race window is small. The waste is structural, not
accidental:

- Both SSE queries are forever-stale by design: `workspaceClientsOptions`
  (`frontend/src/server/clients.ts:67-70`) and `notificationsOptions`
  (`frontend/src/server/notifications.ts:48-51`) set `staleTime: 0`
  so loader-prefetched authorized data is never served stale across
  navigations (revoked access must bite). Forever-stale means the
  focus default fires on *every* refocus, not only after real elapsed
  staleness.
- Focus refetch buys nothing on these surfaces. Both streams resync
  on (re)connect: clients refreshes on `client.changed` and `resync`
  (`frontend/src/routes/workspaces/$workspaceId/clients/index.tsx:340-346`),
  notifications on `notification.created` and `resync`
  (`frontend/src/routes/notifications.tsx:118-127`). Events missed
  while the tab was away arrive as the connect-time `resync`
  invalidation, so the data is already current when focus returns —
  the focus fetch only duplicates it.

## Decision

SSE-owned queries set `refetchOnWindowFocus: false` in their
`queryOptions`. The global default stays unchanged: non-SSE queries
keep the library default and refetch on focus once stale.

Named surfaces:

| Surface | Query options | SSE refresh today |
| --- | --- | --- |
| Clients list (`workspace-clients`) | `frontend/src/server/clients.ts` | `EventSource` on `client.changed`/`resync` → `router.invalidate()` (`clients/index.tsx:341-344`); policy applies now (UNBLOCK-D3 owns the flag). |
| Notifications (`notifications`) | `frontend/src/server/notifications.ts` | Already switched: SSE `refresh` calls keyed `queryClient.invalidateQueries({ queryKey: ['notifications'] })` (`notifications.tsx:122`, QUERY-28 slice). Policy applies to `notificationsOptions` as that switch lands; no transport change. |

Rule for future SSE surfaces: when a query's freshness is owned by an
SSE stream that invalidates it on events and resyncs on (re)connect,
its `queryOptions` set `refetchOnWindowFocus: false` in the same
change that wires the stream. A query with no SSE owner never opts
out under this record.

Boundaries:

- The opt-out is per-query, never a `QueryClient` global. A global
  `false` would leave every non-SSE stale query frozen until mount,
  reconnect, or explicit invalidation — for the many `staleTime: 0`
  queries that is exactly the long-lived tab case focus refetch
  exists for.
- SSR and no-JS are untouched: loaders still prefetch, `staleTime: 0`
  still bites on navigation, and SSE remains a JS-only enhancement
  over server-rendered lists.
- `refetchOnReconnect` is out of scope: reconnect is the moment the
  SSE `resync` lands, and QUERY-30 owns offline/reconnect policy.

## Consequences

Benefits: refocus on an SSE surface costs zero extra fetches (the
stream owns freshness); SSE events cost exactly one refresh; non-SSE
pages keep bounded staleness on refocus.

Costs: an SSE surface depends on the stream for changes made while
the tab was hidden. If the stream silently dies without a `resync`
on the next connect, the page shows stale data until navigation or
manual refresh — accepted because both current streams resync on
(re)connect and the server re-runs loaders on navigation.

Rejected alternatives:

- Global `refetchOnWindowFocus: false`: removes the only bounded-
  staleness mechanism for non-SSE queries in long-lived tabs.
- Keep the default everywhere: D1's measured 1–2× duplicate fetch on
  every refocus of a forever-stale query, for freshness the `resync`
  already provides.
- Coalesce focus + SSE fetches instead (cancel/dedupe in the
  observer): more machinery to save a bounded race the opt-out
  deletes outright.

## Revisit when

- D1-style measurement shows a focus+SSE race or a missed update
  while away on a named surface (stale-after-refocus in browser
  proof), or either stream loses its resync-on-connect guarantee.
- A new SSE surface cannot resync on (re)connect; it does not inherit
  the opt-out until its gap coverage is proven.
- The TanStack Query focus default or `focusManager` semantics
  change under the pinned version; re-measure before re-deciding.
