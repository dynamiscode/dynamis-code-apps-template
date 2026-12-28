> **Obsolete (2026-12-20):** [ADR 0036](../0036-javascript-first-interactions.md) removes the no-JavaScript invariant and directs the JavaScript-first migration. This unsigned draft is retained only as historical context and is not an active implementation rule.

# Exception: mutation-only submit in place of native forms

- Profile and requirement: no-JS native-form fallback invariant for the TanStack Start frontend (native `<form method=post action=>` submit path; see FORM-26 / QUERY-22 and [ADR 0021](../0021-tanstack-start-frontend.md) SSR/BFF boundary); deferred trigger in [capabilities ledger](../../template/capabilities.md#deferred-capabilities).
- Status: obsolete — superseded by [ADR 0036](../0036-javascript-first-interactions.md); this draft authorizes nothing
- Responsible owner: repository maintainer
- Approving maintainer: not applicable — obsolete under ADR 0036
- Security-owner approval, when required: required (CSRF/session submit path changes); not obtained
- Created: 2026-12-11
- Review by: 2027-03-11
- Expires: 2027-03-11

## Reason and evidence

This draft records the exception that UNBLOCK-R7 requires before the native
submit path may be removed in favour of mutation-only (`useMutation`) submit.
No evidence currently supports the repeal. Measured counter-evidence: 95
native `action=` occurrences and 146 native POST forms across the route files;
removing them deletes the working no-JS path for every form. The `useMutation`
JS-enhancement layer that keeps the native `action` (QUERY-21) needs no
exception and is unaffected by this draft.

Signing this exception requires, before approval: (1) a named set of pilot
forms, (2) per-form no-JS-loss acceptance, and (3) CSRF/idempotency tests for
the mutation-only submit path on those pilots.

## User, security, compatibility, and operational risk

Users without JavaScript, or whose scripts fail, cannot submit any affected
form — loss of core account and workspace operations, not just degradation.
Security risk: mutation-only submit concentrates CSRF token handling in the
client bundle path; a regression silently disables writes or weakens the
double-submit check. Compatibility: bookmarks, password managers, and plain
HTML form semantics change for affected forms.

## Compensating controls

None approved. If ever signed for a scoped pilot only: native `action` retained
on all non-pilot forms, server functions keep session + CSRF validation, and
each pilot form keeps a tested native fallback until the pilot is reviewed.

## Replacement or removal path

This exception must not become permanent architecture. If mutation-only submit
is adopted, amend ADR 0021 and the architecture documentation in the same
change set and remove this exception. If no pilot is approved by the review
date, remove this draft unsigned; the no-JS native-form invariant remains in
force.

## Verification

Before any approval: pilot submit-path tests (JS mutation, CSRF failure,
idempotent retry) and a recorded no-JS behavior statement per pilot form.
Until then, verification is this draft's presence in the proposed state; no
code is authorized by it.
