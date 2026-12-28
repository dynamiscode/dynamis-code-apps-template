# Exception: SPA mode in place of SSR-always

- Profile and requirement: TanStack Start frontend — SSR service and SSR/BFF boundary ([ADR 0021](../0021-tanstack-start-frontend.md)); deferred trigger for SPA mode (START-22 / UNBLOCK-R6) in [capabilities ledger](../../template/capabilities.md#deferred-capabilities).
- Status: proposed
- Responsible owner: repository maintainer
- Approving maintainer: not approved — unsigned draft prepared 2026-12-11; no approval text is recorded
- Security-owner approval, when required: required (first-hit auth gating and session handling change); not obtained
- Created: 2026-12-11
- Review by: 2027-03-11
- Expires: 2027-03-11

## Reason and evidence

This draft records the exception that UNBLOCK-R6 requires before any SPA-mode
trial: repealing the SSR-always invariant for an experimental SPA shell is a
deviation from ADR 0021 ("TanStack Start runs as a separate SSR service"). No
evidence currently supports the repeal. Measured counter-evidence: 74 of 91
route loaders require the server (session/Go private UI API) on first hit, so
an SPA shell moves auth gating to the client and breaks first-hit behavior for
no measured saving. No SSR cost measurement justifying SPA mode exists.

Signing this exception requires, before approval: (1) a measured SSR cost
saving on a named public route, and (2) a spike proving auth-gated first-hit
behavior (signed-out, revoked-session, and CSRF-failure cases) under SPA mode.

## User, security, compatibility, and operational risk

Users without JavaScript, with assistive technology relying on server-rendered
markup, or on slow connections lose first-rendered content. Security risk:
session/permission decisions made client-side before hydration can flash or
leak gated content; `private, no-store` SSR response guarantees of ADR 0021 no
longer apply to the shell. Compatibility: deep links, SEO/public routes, and
the no-JS native-form paths degrade or fail.

## Compensating controls

None approved. If ever signed for a scoped spike only: SPA shell limited to
named public routes, auth-gated routes keep SSR, Go still validates the live
session on every protected operation, and no private data is embedded in the
static shell.

## Replacement or removal path

This exception must not become permanent architecture. If SPA mode is adopted,
amend ADR 0021 and the architecture documentation in the same change set and
remove this exception. If the spike fails or is not run by the review date,
remove this draft unsigned; SSR-always remains in force.

## Verification

Before any approval: spike report on one public route showing measured SSR
cost saved, auth-gated first-hit behavior for signed-out/revoked/CSRF-failure
cases, and no-JS behavior. Until then, verification is this draft's presence in
the proposed state; no code is authorized by it.
