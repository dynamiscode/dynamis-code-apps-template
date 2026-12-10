# Private UI API contract

**Status:** Accepted target design. Not implemented.

This contract defines the TanStack-to-Go trust boundary, session forwarding, CSRF handling, and shared HTTP behavior. Page-specific resource and command schemas belong in the separate OpenAPI contract as the route tickets define them.

## Keep the Go API private

TanStack Start is the only public browser origin. The Go UI API uses `/_internal/ui/v1` and is reachable only through the deployment's private service network. A path prefix does not make an API private.

Every TanStack-to-Go request carries a separate service credential:

```http
Authorization: Bearer <tanstack-service-credential>
```

Use a high-entropy credential for each environment. Keep it in server-side configuration, never in browser data or logs. Require both private network access and this credential, including for login and other unauthenticated-user operations. Do not use mTLS in the baseline.

Keep the existing public REST API at `/api/v1` unchanged. Store the target private OpenAPI document at `api/private-ui-openapi.json`. Generate TypeScript types from that document. Keep Go handlers handwritten and use a small server-only TanStack fetch adapter; do not generate a full client.

The private API accepts JSON. It does not enable browser CORS. TanStack server functions call it from the server, not from the browser.

## Forward Go-owned sessions

Go creates random session and CSRF secrets. It stores only their SHA-256 hashes. Go remains authoritative for session expiry, revocation, identity, current workspace membership, and permission checks. Do not send signed user, workspace, role, or permission claims from TanStack.

The current Go session policy has a 24-hour default lifetime, a 30-day maximum, and a limit of 10 active sessions per user. Keep those limits. Go returns the actual `expiresAt`; TanStack does not extend it or implement sliding renewal.

After local login, MFA completion, or OIDC callback, Go returns the raw session and CSRF secrets only to the authenticated TanStack service over the private API. The response is `no-store`. TanStack consumes the values and sets these browser cookies:

| Cookie | Value | Flags |
| --- | --- | --- |
| `__Host-session` | Go-issued opaque session secret | `Secure; HttpOnly; SameSite=Lax; Path=/`; no `Domain` |
| `__Host-csrf` | Go-issued session-bound CSRF secret | `Secure; HttpOnly; SameSite=Lax; Path=/`; no `Domain` |

Set each cookie expiry no later than Go's `expiresAt`. Never serialize either secret in a server-function result, page data, or browser response body. The `__Host-` prefix requires `Secure`, `Path=/`, and no `Domain` attribute.

For an authenticated Go request, TanStack forwards only the session cookie:

```http
Cookie: session=<opaque-session-secret>
```

Do not forward the browser's complete `Cookie` header. Do not send the browser cookie to the public Go API. The private API must authenticate the service credential and the Go session independently.

For logout, Go revokes the current session. TanStack clears both browser cookies even if Go reports that the session has already expired or been revoked.

## Verify CSRF on every mutation

Private UI API resource `GET`, `HEAD`, and `OPTIONS` operations are read-only. OIDC initiation and callback are separate protocol routes. They may create or consume short-lived transaction state and rely on Go's state, nonce, and PKCE checks. Every authenticated `POST`, `PUT`, `PATCH`, or `DELETE` requires a CSRF token.

TanStack reads `__Host-csrf` on the server and includes its value in authenticated SSR loader data. The React client sends that value explicitly in `X-CSRF-Token` for each mutation. TanStack requires the request `Origin` to match the configured public origin exactly, then forwards the explicit header to Go:

```http
X-CSRF-Token: <session-bound-csrf-secret>
```

Go verifies the token against the current session's stored hash. TanStack must not copy the CSRF cookie into the request header automatically. Doing so would make a cross-site request appear to carry a token supplied by the user.

Require the exact configured origin for unauthenticated state-changing browser requests, including login. OIDC uses Go-owned state, nonce, PKCE, and short-lived flow cookies. SameSite cookies are defense in depth, not a replacement for origin and token checks.

## Authorize every private operation in Go

For every request, Go authenticates the service credential, validates the opaque session when present, and evaluates current identity, membership, and permissions. A permission change or session revocation takes effect on the next request. A workspace ID or user ID in a request selects a resource; it does not grant access to that resource.

Protect each TanStack server function that reads or mutates private data. A route guard can improve navigation, but it does not protect the server-function endpoint.

TanStack proxies local login, MFA, OIDC initiation, and OIDC callbacks. Go owns credential checks, MFA challenges, OIDC state and PKCE validation, and session creation. TanStack forwards Go's approved provider redirect and required short-lived flow cookies. The callback may return only to a safe same-origin route. The browser never calls Go directly and never sees the Go service address.

Public intake contract (DCS-368): the browser returns only to the TanStack route `/intake/$token`. The BFF forwards the token in the JSON body — never a URL query, log line, or page data beyond the route param — to `POST /_internal/ui/v1/intake/check` and `POST /_internal/ui/v1/intake/submit`. Checking peeks through the existing intake service without consuming or disabling the link and returns the workspace consent text only when the form is open; unknown, disabled, restricted, and no-open-stage tokens are the one unavailable state. Submit is unauthenticated with the exact-origin check only (no session or CSRF), creates a lead through the existing intake service, returns per-field validation messages in the problem body's `fields` member on 422, and accepts a filled honeypot field without creating anything, exactly as the legacy form did.

OIDC callback contract (DCS-357): the browser returns from the provider only to the TanStack route `/auth/oidc/{providerId}/callback`. The BFF forwards `code`/`state` (and any provider `error`) to `POST /_internal/ui/v1/auth/oidc-callback` in the JSON body — never a URL or log line — together with the short-lived initiation cookies `oidc_flow`, `oidc_browser`, `oidc_state`, `oidc_verifier`, and `oidc_nonce`. Go compares `state` against its cookie in constant time, consumes the transaction, exchanges the code, and either establishes the Go-owned session or hands off an MFA challenge, exactly as password sign-in. The return target is state-bound: initiation stores the sanitized target in the `oidc_return` cookie beside the state cookie, the BFF forwards only that cookie value, and Go re-sanitizes it; the callback query can never supply a return target. Every provider-side failure (denied, expired or tampered state, exchange failure) is one generic `401` problem, and the BFF redirects to `/login?oidc=failed`, which renders the same single generic message. Link and ownership re-authentication purposes remain separate flows and are rejected by this operation.

Workspace general settings contract (DCS-372): the BFF reads `GET /_internal/ui/v1/workspaces/{workspaceId}/settings/general` and saves with session + CSRF `PATCH` on the same path (locale fallback) and `PATCH .../general/notification-preferences`. Go gates the read on `workspace:read` or `workspace:update` and conceals the stored locale and notification preferences from update-only editors, matching the legacy page; the locale save requires `workspace:update` and the notification save requires `workspace:read`, both rechecked by the identity service. An invalid locale is a 422 `invalid-locale` problem so the BFF can attach it to the language field.

## Return JSON and preserve Go errors

Use JSON for successful resource responses and `application/problem+json` for errors. Reuse RFC 9457 Problem Details with the existing `type`, `status`, `detail`, `instance`, `code`, and `requestId` fields. The BFF preserves Go's status and problem body.

- On an authenticated operation, `401` means the session is missing, expired, or revoked. Clear both cookies. SSR pages redirect to sign-in; server functions return `401`.
- Login and MFA credential or challenge failures do not clear an existing session. Render the relevant authentication error.
- `403` means CSRF validation or authorization failed. Do not clear a valid session.
- Preserve Go's `404` concealment and all other conflict, validation, and dependency error codes.

Set `Cache-Control: private, no-store` on authenticated API responses, authenticated SSR responses, and authentication responses. Never log cookies, CSRF values, session secrets, service credentials, passwords, or authorization headers. Preserve or generate `X-Request-ID` for correlation.

## Stream protected data through the BFF

Go authorizes file downloads and event streams. TanStack forwards their response streams without buffering the full body. Go sets the content headers and filters events. Protected streams use `private, no-store`; the browser does not access the Go service directly.

## Minimum implementation proof

Use focused behavior checks for service-auth rejection, expired or revoked sessions, missing or invalid CSRF, current-permission changes, signed-out SSR, and one representative BFF mutation. Do not add a page-by-page end-to-end suite.

Managed limits contract (DCS-380): the browser returns only to the TanStack route `/workspaces/$workspaceId/settings/managed-workspaces/$targetId/limits`. Go owns the editor via `GET /_internal/ui/v1/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/limits` and session + CSRF `POST` on the same path. The read requires `workspace:read` in the managing workspace and the applicable `ManagementLimits` grant on the target (400 `invalid-workspace`/`invalid-target`, 403 `limits-denied`); only the direct managing workspace is `editable`, others see direct and inherited limits read-only. The save sends each visible ceiling as a string (blank means unlimited) plus the snapshot `revision`; invalid values return 422 `limits-invalid` with per-field messages, a stale or missing revision returns 409 `limits-stale`, and disabled clients/files ceilings keep their stored values. Success returns the fresh context with the new revision.

Workspace deletion contract (DCS-373): the browser returns only to the TanStack route `/workspaces/$workspaceId/settings/deletion`. Go owns owner-only deletion via `GET /_internal/ui/v1/workspaces/{workspaceId}/settings/deletion` (preview with consequence token, direct children, affected controls, recovery deadline, and any scheduled time), `POST .../deletion/delete`, `POST .../deletion/schedule`, and `POST .../deletion/cancel`. Mutations require session, exact origin, CSRF, explicit confirmation, and the current consequence token; unmanaged roots are the blocked 409 `workspace-deletion-root` state and stale previews are 409 `workspace-deletion-changed`. The BFF never carries a permission rule: Go rechecks current owner authority inside the identity service transaction.

Managed grants contract (DCS-378): the browser returns only to the TanStack route `/workspaces/$workspaceId/settings/managed-workspaces/$targetId/grants`. Go owns the view via `GET /_internal/ui/v1/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/grants` (direct and effective grants, inherited sources, pending proposal, recent changes, and whether the session workspace directly manages the target), `POST .../grants/preview` (single-use review token plus downstream impact), and `POST .../grants/apply` (reviewed apply: immediate when the change does not expand rights, owner-approval proposal when it does). Mutations require session, exact origin, and CSRF; the identity service rechecks manager authority, so a stale revision, altered reviewed draft, or changed authority is the 409 `grants-stale` state and a non-manager is 403 `grants-denied`. The BFF carries no permission rule.

Managed features contract (DCS-381): the browser returns only to the TanStack route `/workspaces/$workspaceId/settings/managed-workspaces/$targetId/features`. The BFF reads `GET /_internal/ui/v1/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/features` and toggles with session + CSRF `POST` on the same path, sending `{feature, restricted, revision}`. Go mirrors the legacy page: a `workspace:read` session in the managing workspace plus a readable management grant view, the feature snapshot's `ManagementFeatures` authority (direct or delegated), and direct-manager-only writes rechecked by `SetManagedFeatureRestrictionIfRevision` — restrictions carry their managing-workspace sources (direct or inherited) and per-feature direct-control revisions, and only installed features are listed. A missing or stale revision is the 409 `managed-feature-stale` state; an uninstalled feature or revoked authority is the 409 `managed-feature-unavailable` state, both leaving state unchanged. The BFF then resyncs from Go and surfaces the error; it carries no permission rule.
File copy contract (DCS-383): the browser returns only to `/workspaces/$workspaceId/files/$fileId/copy`. Go owns the copy via `GET /_internal/ui/v1/workspaces/{workspaceId}/files/{fileId}/copy` (source name/size plus a fresh operation id; `files:create` gate, malformed or missing files conceal as 404) and session+CSRF `POST` on the same path with `{operationId}` through the existing files service `Copy`. Ready and pending copies return 200 (`pending` rechecks with the same operation id and never creates another copy); workspace-limit, operation-conflict, and failed copies are terminal 409s, and unknown outcomes are 503 `copy-unknown` so the page can check again. The BFF carries no permission rule: Go rechecks `files:create` (and the service rechecks `files:read`) on every operation.

Invitation email proof contract (DCS-382): the browser returns only to the TanStack route `/invitations/$token/verify`. The token travels in each `/invitations/$token/verify` path parameter and only in POST JSON bodies between the BFF and Go (`POST /_internal/ui/v1/invitations/proof/check` peeks without consuming and returns the invited email; `POST /_internal/ui/v1/invitations/proof/complete` creates the invited account, accepts the invitation, consumes the proof token, and returns session secrets to the BFF only). Both ops are unauthenticated behind the service credential and exact-origin middleware, matching the legacy signed-out proof page. Go mirrors the legacy proof POST: an invalid, expired, or used token reports `invitation-token-invalid` (check reports `valid: false` without disclosing an email), a weak password reports `invitation-password-invalid` and leaves the token usable, managed-capacity failures keep their legacy problem codes, and a membership-notification failure still opens the session flagged `notificationFailed`. The BFF sets the `__Host-session`/`__Host-csrf` cookies and never returns a secret to the browser; the page then continues to `/` (single-workspace resolution) or shows the legacy joined-workspace notice. No handoff cookie is set here: the DCS-388 invitation-continue handoff remains a separate legacy flow.
Managed invitation start contract (DCS-389): the browser returns only to the TanStack route `/managed-invitations/$token`. The secret travels in the route path parameter and only in the POST JSON body between the BFF and Go (`POST /_internal/ui/v1/managed-invitations/start`), an unauthenticated op behind the service credential and exact-origin middleware matching the legacy signed-out start page. Go mirrors the legacy `GET /managed-invitations/{secret}`: a usable secret opens a return handoff without consuming the invitation and returns the handoff token, binding, and expiry to the BFF only; unknown, expired, revoked, and already-used secrets report `valid: false` with no handoff secret and no offer detail. The BFF sets the `__Host-managed_invitation_handoff`/`__Host-managed_invitation_binding` cookies, returns only `valid` to the page, and the start state links to `/managed-invitations/continue` (DCS-390), which reads those cookies.
Invitation landing contract (DCS-387): the browser returns only to the TanStack route `/invitations/$token`. The invitation secret travels only in POST JSON bodies between the BFF and Go (`POST /_internal/ui/v1/invitations/landing/check` peeks through `InvitationForSecret` without consuming and returns the invited email, workspace name, offered role, expiry, and whether a forwarded session cookie authenticates; `POST /_internal/ui/v1/invitations/landing/register` starts email verification and mails a fresh proof link for the DCS-382 verify page, reusing the preset-invitation delivery wiring and reporting `invitation-delivery-failed` when no mailer is configured). Both ops are unauthenticated behind the service credential and exact-origin middleware, matching the legacy signed-out landing page; unknown, expired, revoked, and accepted links are the one unavailable state (`valid: false` on check, 422 `invitation-token-invalid` on register), and the invitation secret never appears in a response or email. Acceptance for an existing account stays with the DCS-388 continuation route, which the landing page links to instead of implementing.
Managed connections contract (DCS-379): the browser returns only to the TanStack route `/workspaces/$workspaceId/settings/managed-workspaces/$targetId/connections`. Go owns the read via `GET /_internal/ui/v1/workspaces/{workspaceId}/settings/managed-workspaces/{targetId}/connections` (effective, applied, and source summaries plus after-apply/after-removal previews and one review token) and the mutations `POST .../connections/apply` and `POST .../connections/remove`, which take that review token. Mutations require session, exact origin, and CSRF. The legacy gate is preserved: the session needs `workspace:read` in the managing workspace, and the workspaceemail service rechecks the connections management grant (managing owner/admin, delegation, and the relationship chain) on every operation. A stale token is the 409 `connection-stale` state, a missing source or fallback is 409 `connection-unavailable`, a target not managed here is 403 `target-invalid`, and a managed target without the grant is 403 `managed-connections-denied`. Without a configured connection service the operations stay unavailable (404), matching the legacy page. The BFF carries no permission rule.

Invitation continuation contract (DCS-388): the browser returns only to the TanStack route `/invitations/continue`. The return handoff minted by `BeginInvitationReturn` (via `POST /_internal/ui/v1/invitations/continue/begin`, unauthenticated behind the service credential and exact origin, with session + CSRF when a session is forwarded) rides in HttpOnly `__Host-invitation-handoff`/`__Host-invitation-handoff-binding` cookies and travels to Go only in POST JSON bodies (`POST /_internal/ui/v1/invitations/continue/check` peeks at the offer without consuming it; `POST /_internal/ui/v1/invitations/continue/accept` requires session + CSRF). Go mirrors the legacy continue page order: a dead, consumed, or expired handoff is 404 `invitation-unavailable` before any session question; a live handoff without a valid session is 401 so the BFF redirects to sign-in with `return_to=/invitations/continue`; accept joins the session user through `AcceptInvitationReturn` (verified invited email must match), returns 200 `{workspaceId, notificationFailed}` (a membership-notification failure still joins), and refuses 409 `invitation-accept-failed`/`invitation-capacity-reached`/`invitation-capacity-unknown`/`invitation-admission-retry` with no partial join when the handoff is still live. The BFF clears both handoff cookies on accept or unavailable.
Invitation administration contract (DCS-386): the browser returns only to the TanStack route `/workspaces/$workspaceId/settings/invitations`. Go owns the view via `GET /_internal/ui/v1/workspaces/{workspaceId}/settings/invitations` (invitation list with Go-computed pending/accepted/expired/revoked states, offerable workspace roles, and the read/create/resend/delete permission facts; any one invitation permission opens the page and none is 403 `workspace-forbidden`) and the session + CSRF mutations `POST .../invitations/create`, `POST .../invitations/resend`, and `POST .../invitations/revoke`. Create mirrors the legacy form (member or admin status, at least one workspace role for a member, optional lifetime in minutes, optional replacement of a pending invitation) through the existing identity invitation services, which recheck authority in their transactions; duplicate active invitations are 409 `invitation-active`, stale state transitions are 409 `invitation-conflict`, and unknown invitations are 404 `invitation-not-found`. Create and resend return the invitation link only to invitation readers, matching the legacy concealment for write-only managers. Revoke requires explicit confirmation.
