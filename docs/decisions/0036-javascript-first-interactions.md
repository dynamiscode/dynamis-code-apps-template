# 0036: JavaScript-first product interactions

- Status: accepted
- Date: 2026-12-20
- Owners: product owner and template maintainers

## Context

The product owner decided on 2026-12-20 that JavaScript is allowed and that no-JavaScript behavior is no longer required or enforced. Existing UX standards, accepted decisions and many open tickets still require ordinary no-JavaScript paths or list no-JavaScript browser coverage. Normal browser sessions already use TanStack Start SSR with hydrated JavaScript under [ADR 0021](0021-tanstack-start-frontend.md), so the no-JavaScript surface consists mainly of native form fallbacks, server-only form handlers and no-JavaScript tests. [ADR 0027](0027-store-actions-ui-only.md) already records that the no-JavaScript invariant can be repealed by an accepted amendment.

This record amends [ADR 0032](0032-reply-draft-policy.md) and [ADR 0033](0033-customer-public-access.md) where they require or promise no-JavaScript behavior. [ADR 0035](0035-self-hosted-public-ingress-and-capability-links.md) records the public link-carrier design that uses this policy.

## Decision

JavaScript is allowed and may be required for product interactions. No-JavaScript operation is removed as a product invariant, acceptance criterion and browser-test requirement across the repository and generated application templates.

The architectural baseline remains TanStack Start SSR with hydrated JavaScript and the private Go API boundary from ADR 0021. This decision does not convert the application to a pure SPA and does not remove server loaders, authorization, validation, CSRF/Origin checks, idempotency or immutable server-side enforcement.

The owner directed an immediate full migration rather than a future-only policy change. The migration covers the root frontend and every starter/capability template:

- Remove native no-JavaScript form fallbacks, `action`/method-only mutation paths and server handlers that exist only to serve no-JavaScript submissions.
- Replace no-JavaScript browser modes and server-only fallback tests with JavaScript-enabled browser and handler coverage.
- Keep keyboard operation, focus restoration, accessible names, error association, narrow layouts and the remaining accessibility requirements for JavaScript-enabled interfaces.
- Keep provider callbacks, machine APIs, private service credentials and other non-browser protocol boundaries unchanged.

Open tickets, governing UX documentation and active decisions are updated to reflect this policy. Completed tickets retain their historical acceptance criteria and evidence as a record of what was delivered; this ADR supersedes conflicting no-JavaScript requirements in them. The DCS-440-only no-JavaScript exception in ADR 0032 is obsolete, while its provider-retention, authority, budget and evidence gates remain in force. The no-JavaScript withdrawal wording in ADR 0033 is superseded by ADR 0035.

## Consequences

- Existing native forms and their tests are scheduled for removal or replacement; they are no longer supported obligations or compatibility contracts.
- JavaScript failure or a browser environment without JavaScript can prevent interactions. That trade-off is accepted.
- The migration is cross-cutting and must preserve server-side security, accessibility and generated-template parity while removing fallback code.
- New work may use JavaScript-only interactions and does not need to add a no-JavaScript path.

## Revisit when

- A required accessibility, customer or deployment contract needs no-JavaScript operation for a named surface, or an exception is needed for a constrained client.
