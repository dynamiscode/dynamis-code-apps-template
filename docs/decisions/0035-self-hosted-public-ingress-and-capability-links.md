# 0035: Self-hosted public ingress, rate limits, and capability links

- Status: accepted; limiter secret clause amended 2026-12-23
- Date: 2026-12-20
- Owners: product owner and template maintainers

## Context

DCS-500, DCS-437, and their consent-aware email and reminder dependents were blocked because the repository had no verified self-hosted public ingress guarantee. Railway deployments expose the frontend while the Go service stays private; VPS deployments had no supported public entry. The Go limiter is in-memory, keys only the immediate TCP peer, resets on restart, and misses frontend-BFF intake paths. The previous withdrawal design required a no-JavaScript confirmation page with a bearer token in the request URL.

Self-hosters run on their own VPS without trusting a third-party hosted edge. [ADR 0033](0033-customer-public-access.md) defines customer-access scope and [ADR 0036](0036-javascript-first-interactions.md) records the JavaScript policy; this record amends their ingress, rate-limit, interaction and link-carrier clauses.

## Decision

### Frontend public entry and transport

For a VPS installation, the frontend is the sole public application entry. The Go service and its private UI remain on loopback or private networking and are never published directly. The frontend proxies all intended Go public and machine routes (`/api/v1/*`, provider webhooks, `/mcp`, `/.well-known/*`, and public OAuth token/register/revoke routes) while preserving method, body, signatures, exact Origin and required protocol headers. Stripe webhook bodies and signatures are forwarded unchanged. The frontend strips untrusted forwarded-identity headers before applying source identity.

Public plain HTTP is the default VPS exposure. The product owner explicitly accepts the resulting interception risk for cookies, capability tokens and staff traffic, and accepts that Secure-cookie and HSTS protections are inapplicable or disabled in that mode. HTTPS is optional: the frontend may serve HTTPS directly using operator-mounted certificate and key paths. A separate TLS reverse proxy is not required by the supported VPS assembly.

### Source-scoped limits

The frontend enforces public limits using a dedicated server secret. Single-instance memory deployments generate a random per-process secret when `PUBLIC_LIMIT_HMAC_SECRET` is unset; database-backed shared limits require an explicit shared `PUBLIC_LIMIT_HMAC_SECRET`. Limit keys use a keyed hash of the verified peer source plus the route and capability or target scope; raw IP addresses, tokens and query strings are not logged. Per-source, per-target and global ceilings apply, with generic throttling responses.

Single-instance deployments use a bounded in-memory limiter. PostgreSQL-backed shared limits are required for multi-instance frontends; SQLite remains single-instance. Limiter-storage failures fail closed on public operations. Internal authenticated forwarding may carry verified source context to Go; Go never trusts arbitrary client-supplied forwarding headers.

### Capability links

Opaque capability tokens remain server-side hashes bound to their purpose, recipient or grant version, and single use. New unsubscribe and catalog-interest links place the opaque token in the URL fragment (`#`): the browser requests the page without the token, JavaScript reads the fragment, displays the purpose and confirmation, and submits the token only in an explicit POST body. Opening or prefetching the page cannot withdraw or submit. Outcomes for success, repeat, invalid, stale and changed-address requests stay generic and disclose no client data.

The existing generic `/intake/$token` path remains accepted for already-copied links and is treated as a capability: JavaScript-first interaction, no-referrer and no external assets, token values suppressed from frontend logs, and per-source plus per-token limits. New shares use fragment links.

Provider webhook callback endpoint tokens remain in the provider-supplied callback path because providers call that URL directly; they are routing material verified by signatures, redacted from logs and excluded from error output. Machine API and OAuth credentials use Authorization headers or request bodies, never URL paths or queries. Staff-initiated send, reply, schedule and reminder actions use staff sessions, not bearer links.

## Consequences

- Self-hosters need no third-party ingress service, but the frontend becomes a security boundary responsible for authenticated Go proxying, source identity, limit enforcement and log hygiene.
- Default plain HTTP exposes traffic to network attackers. Operators can enable frontend-direct HTTPS, but the default decision does not guarantee confidential transport.
- Multi-instance public protection requires PostgreSQL; memory-only limits reset on restart and serve one instance only.
- Fragment capability links remove token exposure from request URLs and logs but require JavaScript, consistent with ADR 0036, and still rely on possession of the email link as the withdrawal authority.
- Provider callbacks and machine clients retain separate authentication and redaction rules.

## Revisit when

- A deployment requires secure transport by default, a shared high-throughput limiter such as Redis, a trusted external proxy topology, or additional public route classes.
- Accessible or device constraints require non-script capability withdrawal, or link and referrer protections need a different token exchange.
