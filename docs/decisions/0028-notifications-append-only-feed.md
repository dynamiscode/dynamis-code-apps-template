# 0028: Notifications load-more is an append-only JS feed; URL pagination elsewhere is preserved

- Status: accepted (2026-12-11); no-JavaScript path clause superseded by [0036](0036-javascript-first-interactions.md)
- Date: 2026-12-11
- Owners: product and application maintainers

## Context

QUERY-26 rejected replacing URL page-param pagination with
`useInfiniteQuery` generally: pagination is URL-addressable today
(notifications prev/next `page±1` search links at
`routes/notifications.tsx:231,241`; `hrefFor(...,{page})` resets in
clients; pagination nav in engagements actions), and an infinite
cache loses bookmark, back-button, and no-JS access. QUERY-27 left
one door open: an append-only JS list could use infinite queries if
such a surface were specced. UNBLOCK-R8 is that spec, naming the one
candidate surface — notifications, the only list whose interaction
is "show me more of what just arrived" rather than "navigate to a
known page" — and requiring the non-addressable-position cost to be
signed off in advance, not discovered after the pilot.

Current notifications facts the spec builds on (inventory baseline):
`PAGE_SIZE = 20` (`routes/notifications.tsx:52`), Go clamp
`pageSize > 100 → 100` (`internal/uiapi/notifications.go:43-51`),
prev/next links render from the `page` search param, and SSE
(`notification.created` / `resync`) invalidates the notifications
query. The pilot changes how pages 2+ are *reached with JS on*; it
does not change the Go endpoint, the page size, or the SSR first
page.

## Decision

Notifications may gain a JS-only "Load more" append (TanStack Query
`useInfiniteQuery`) under these terms; every other paginated surface
keeps URL pagination unchanged.

1. **Non-addressable position, accepted explicitly.** Pages appended
   via Load more are client-cache state only. They are not written to
   the URL, cannot be bookmarked or shared, and are not restored by
   back/forward. Reload, direct link, or no-JS visit always starts at
   the SSR first page (respecting an explicit `?page=N` in the URL,
   which remains supported as today). The user-visible read position
   after appending several pages is therefore not an address —
   signing this off is the point of this record.
2. **Bounded accumulation: `maxPages = 5`.** At `PAGE_SIZE = 20` the
   feed holds at most 100 rows in cache and DOM — matching the Go
   100-row clamp every other list surface already lives under.
   Reaching the cap evicts the oldest fetched page (TanStack Query
   `maxPages` semantics); evicted rows are reachable again by reload
   / URL pagination, and the UI must say so ("Showing the 100 most
   recent — reload to load older") rather than silently shorten.
   No unbounded growth, ever: `maxPages` is set in the pilot from
   day one, not tuned later.
3. **Native path preserved.** The SSR page and prev/next links stay
   as the no-JS and deep-link path. Load more is an enhancement on
   top: with JS it appends (`fetchNextPage`, `getNextPageParam` =
   next page number while `hasNextPage`), without JS the links work
   exactly as today. The pilot must not remove or hide the native
   pagination for JS users in a way that makes position unrecoverable
   beyond term 1's accepted loss.
4. **Dedup and shift tolerance.** Page-param fetching over a live
   feed can repeat or skip rows when a new notification lands
   between page fetches. The pilot dedups by notification id on
   append and accepts a bounded possibility of a gap at page
   boundaries (rows remain reachable via reload/URL page); it must
   never render duplicate ids.
5. **SSE interaction.** An SSE invalidation resets the feed to the
   first page (standard infinite-query invalidation refetches loaded
   pages; the pilot instead resets to page 1 so "new since you
   loaded" always means from the top, and any appended pages are
   re-fetched by Load more). Freshness ownership stays with SSE per
   ADR 0025; Load more adds no polling and no focus refetch.

Elsewhere preserved, unchanged: clients, files, transactions,
engagements, members, and every other list keep URL search-param
pagination (shareable, back-button-correct, no-JS-correct). This
record is scoped to the notifications surface by name; extending
append-only behavior to any other surface needs its own record
applying terms 1–5.

## Consequences

Benefits: notifications become a scannable feed without a page
reload per 20 rows, at a hard 100-row bound; the Go contract, page
size, SSR, and no-JS path are untouched; the acceptance cost
(non-addressable position) is decided before the pilot, per R8.

Costs: appended position is lost on reload/back and cannot be linked;
rows evict at `maxPages` and need reload/URL pagination to recover;
page-shift gaps are possible between fetches (bounded, deduped,
recoverable); two reach-more mechanisms (links and button) coexist
on one surface.

Rejected alternatives:

- Infinite query on all paginated surfaces (QUERY-26 as written):
  destroys bookmark/back/no-JS position everywhere for a gain only
  notifications' interaction pattern justifies.
- Append-only without `maxPages`: unbounded cache/DOM growth on a
  long-lived tab; the 100-row cap every sibling surface obeys.
- Write the appended page count back to the URL (`?pages=3`):
  re-addressable in name only — back/forward across appends becomes
  cache reconstruction, and the URL stops meaning "the page the
  server rendered."
- Cursor-based append now: the Go endpoint is page-param based and
  the contract is additive-only (ADR 0022); a cursor needs a new
  endpoint for a bounded dedup problem term 4 already tolerates.

## Revisit when

- The R8 pilot's browser proof shows the accepted losses biting in
  practice (users losing place on reload, eviction confusion at the
  100-row cap, or page-shift gaps visible despite dedup) — then the
  surface reverts to links-only or this record is amended.
- A second surface is proposed for append-only treatment; it needs
  its own record naming its page size, `maxPages` bound (rows, not
  pages), and SSE/refresh semantics.
- Go gains an additive cursor endpoint for notifications and
  page-shift gaps are measured as user-visible; dedup-by-id is
  replaced, not accumulated upon.
- `PAGE_SIZE` changes: `maxPages` is re-derived so
  `maxPages × PAGE_SIZE ≤ 100` still holds, in the same change.
