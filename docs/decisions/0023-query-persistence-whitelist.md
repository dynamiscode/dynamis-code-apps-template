# 0023: Query persistence is off until a public key is approved

- Status: proposed
- Date: 2026-12-11
- Owners: product and application maintainers

## Context

QUERY-31 proposed persisting the TanStack Query cache
(`persistQueryClient` with a sync/async storage persister) so queries could
survive reloads. The private UI API contract
(`docs/contracts/private-ui-api.md`) requires Go to re-evaluate identity, membership,
and permissions on every request, sends authenticated responses as
`Cache-Control: private, no-store`, and forbids serializing session or CSRF
secrets into persisted/browser-readable stores. Browser storage outlives
the session that authorized the data: a persisted entry can be restored
after sign-out, revocation, a permission change, or under a different user
on a shared browser. Persistence is therefore a whitelist decision, and
the whitelist starts empty.

Audit method (2026-12-11): enumerated every `queryOptions(` factory under
`frontend/src/server/*.ts` (8 factories) plus the root shell loader
(`frontend/src/server/shell.ts`, consumed in `frontend/src/routes/__root.tsx`).
No persister exists in the tree today: `frontend/package.json` has
`@tanstack/react-query` but no persist-client/persister package, and the
only storage use in `frontend/src` is the hand-rolled invitation draft in
`sessionStorage` (not query data, not covered here).

A result is *public* for persistence only if it is unauthenticated,
identical for every user, carries no user/workspace identity, no personal
or workspace data, no permission facts, and no secret, and is safe to
serve stale. Everything else is *private*.

CSRF-embedding check: every audited `status: 'ok'` result carries the
session-bound CSRF secret as a `csrf` field, read server-side from the
`__Host-csrf` cookie (via `sessionMiddleware` context or direct cookie
read). Persisting any of these payloads verbatim would write that secret
to browser storage at rest and keep it readable after the session ends.

## Decision

Persistence is OFF. No query result is approved for browser-storage
persistence today: zero of eight `queryOptions` keys and zero shell
results pass. The verdict table below is the complete whitelist audit;
unlisted keys (including any future `queryOptions` factory) are DENY by
default until a row is added here and approved. `shouldDehydrateQuery`,
when persistence is ever proposed, must default-deny and allow only exact
approved key roots — never prefix-wide allows.

| Query key root | Factory (evidence) | Classification | Persist verdict |
| --- | --- | --- | --- |
| `workspace-clients` | `frontend/src/server/clients.ts:66` (`WorkspaceClientsLoadResult` at `:8`, `csrf` at `:59`) | Private: session + `workspaceId`-scoped client list, Go-gated on `clients:read`. Result embeds `csrf`. | DENY |
| `workspace-members` | `frontend/src/server/workspace-members.ts:69` (`WorkspaceMembersLoadResult` at `:16`, `csrf` at `:62`) | Private: member emails/roles in a workspace, permission-gated. Result embeds `csrf`. | DENY |
| `workspace-transactions` | `frontend/src/server/workspace-transactions.ts:95` (`WorkspaceTransactionsLoadResult` at `:17`, `csrf` at `:88`) | Private: workspace financial entries. Result embeds `csrf`. | DENY |
| `workspace-engagements` | `frontend/src/server/engagements.ts:68` (`WorkspaceEngagementsLoadResult` at `:14`, `csrf` at `:61`) | Private: workspace engagements. Result embeds `csrf`. | DENY |
| `workspace-files` | `frontend/src/server/files.ts:69` (`FilesLoadResult` at `:8`, `csrf` at `:62`) | Private: workspace file metadata. Result embeds `csrf`. | DENY |
| `workspace-catalog` | `frontend/src/server/catalog.ts:69` (`WorkspaceCatalogLoadResult` at `:24`, `csrf` at `:55`) | Private: workspace catalog entries/prices. Result embeds `csrf`. | DENY |
| `workspace-scheduling` | `frontend/src/server/scheduling.ts:62` (`WorkspaceSchedulingLoadResult` at `:22`, `csrf` at `:55`) | Private: workspace resources/bookings, incl. actor emails in move history. Result embeds `csrf`. | DENY |
| `notifications` | `frontend/src/server/notifications.ts:47` (`NotificationsLoadResult` at `:11`, `csrf` at `:40`) | Private: per-user notifications; key carries no user/workspace id, so a restored entry would leak across accounts on one browser. Result embeds `csrf`. | DENY |
| shell (not a `queryOptions`; root `beforeLoad`) | `frontend/src/server/shell.ts:8-10` (`{ shell, csrf }`), consumed at `frontend/src/routes/__root.tsx:91` with `staleTime: 0` | Private: user identity, workspaces, permissions, theme/locale, plus the CSRF secret. | DENY |

Scope notes:

- Denied/signed-out result variants are DENY too: the key itself encodes
  workspace id and filter identity, and a persisted denial would mask an
  authorization change.
- The remaining route loaders call server functions directly and never
  enter the `QueryClient`, so a query persister cannot reach them today.
  If one is ever migrated to `queryOptions`, it inherits DENY until
  audited into this table.
- Mutation state and variables are never persisted under this record:
  POST validators repeat the `csrf` field, and variables may carry the
  secrets and payloads they submit (QUERY-32 stays closed; see
  UNBLOCK-B6).

Persistence may be reconsidered only when all of these hold: a named
candidate passes every public criterion above, a measured consumer needs
reload/offline restoration, a CSRF-scrub guard test proves no approved
payload can embed `csrf`, and purge-on-sign-out/account-switch is proven
(UNBLOCK-B4). The first approval amends this table with that one key;
until then there is no persister to configure.

## Consequences

Benefits: no private payload or CSRF secret reaches browser storage;
permission revocation and sign-out keep taking effect on the next request
exactly as the private UI API contract requires; no cross-account leakage
on shared browsers.

Costs: no warm-cache restoration across reloads. No measured consumer
needs it today (in-memory cache plus SSR already cover navigation).

Rejected alternatives:

- Persist everything, scrub `csrf` only: the payload is still
  session/workspace-private and can be restored stale or cross-account.
- `sessionStorage` instead of `localStorage`: same prior-user problem
  inside a tab session, and drafts there are user-authored form state,
  not authorized server data.
- Encrypt/obfuscate persisted payloads: the key would ship in client JS,
  which is no security boundary.

## Revisit when

- A genuinely public result exists: unauthenticated, identical for all
  users, no identity, no secrets, no permission facts. None exists in the
  audited tree today.
- A measured reload/offline consumer appears together with the purge and
  CSRF-scrub proofs named in the Decision.
- A shell or loader result is redesigned to exclude `csrf` and all
  per-user/per-workspace fields; that redesign gets its own audit row
  before any persistence.
