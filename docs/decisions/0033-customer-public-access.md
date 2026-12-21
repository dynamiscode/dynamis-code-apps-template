# 0033: Customer and public access boundaries

- Status: accepted; public ingress, rate-limit, link-carrier and JavaScript clauses amended by [0035](0035-self-hosted-public-ingress-and-capability-links.md) and [0036](0036-javascript-first-interactions.md)
- Date: 2026-12-17
- Owners: template maintainers and product owner

## Context

DCS-427's product and safety decisions approve narrow customer access and promotional withdrawal alongside the existing public intake. This decision records the approved design, not implemented functionality or production authorization. DCS-501 records it before the affected implementation tickets: DCS-437 for catalog interest, DCS-470 for customer grants, DCS-430 for preferences, DCS-500 for withdrawal, and DCS-436 and DCS-441 for promotional messages. DCS-434 covers customer reservations; DCS-471 covers address verification.

[Decision 0005](0005-public-sharing.md) limits Item sharing to read-only access. [Decision 0016](0016-public-intake.md) permits a separate narrow public intake write but excludes public listings and read-back. Customer journeys require a separate grant, not a workspace role. Mail scanners may follow links without a recipient's intent to withdraw.

## Decision

### Published offerings and intake

Owners may explicitly publish selected active catalog offerings and their configured price and conditions through the intake journey. No other catalog records or workspace information become public. The visitor's selected offering and price option are an informational, timestamped snapshot, not a sale or a binding price. This is a limited exception to decision 0016's prohibition on public listing and workspace data read-back; its generic submission confirmation still contains no workspace or client data or submitted details.

The existing intake remains the narrow public submission that creates a client and engagement. Rate limits, the honeypot, possible-duplicate flags and no automatic merge remain. Item sharing remains read-only and its token, exposure, and access restrictions remain unchanged. No general public search, listing of other records, or new public workspace access follows from this decision.

### Promotional withdrawal

Each promotional email must include a single-use opaque link bound to the current recipient address, promotional purpose and grant version. Store only the token hash; rate-limit the public path and keep tokens out of logs, referrers and external assets. Address or grant changes invalidate prior links. Re-grant creates a new version.

The landing page displays the purpose and an explicit confirmation control without mutation; under ADR 0035 new links carry the opaque token in the URL fragment and the JavaScript page submits it only on an explicit POST, while legacy path links remain capability-redacted. Only the POST withdraws the bound current grant once. Success, repeat, invalid and stale requests return generic outcomes without revealing other client data or falsely claiming a newer grant was withdrawn. Record source and time. Export authorized withdrawal history without tokens.

Serialize withdrawal and promotional dispatch for the same recipient and purpose. Once withdrawal commits, no new promotional send may start and pending affected work is suppressed. An in-flight or provider-accepted send cannot be recalled. A later re-grant permits future eligible events but never revives canceled work. Operational email remains separate.

### Customer grant

A customer-to-client grant is separate from workspace membership and confers no staff or workspace permissions. Authorized staff verify identity out of band. The customer authenticates, proves control of the exact invited current email address, reviews the client and workspace, and explicitly accepts a single-use invitation within 24 hours. Email, name or phone matching alone never links or merges records. Relevant address or grant changes invalidate invitations and challenges; verification challenges are single-use, expire after 24 hours, are rate-limited and return generic errors.

The revocable grant permits only the linked client's customer journey: eligible sessions and their own reservations, including permitted reserve, move and cancel actions. It exposes neither other clients nor staff records or schedules. Revocation blocks new access. A narrowly scoped verification or account-link challenge may reach an unverified address, but operational and promotional content must wait for verification.

### Optional composition and storage

Preserve existing generator dependencies: Catalog requires Identity; Clients requires Identity and Agent; Transactions requires Identity and Clients. Resource scheduling is Core, and catalog bookings require Catalog. Group sessions require Catalog and Clients. Customer grants and communication are optional Clients capabilities; courtesy eligibility also requires group sessions. None requires AI. Action-queue categories appear only with their source capabilities.

Finance is optional and requires Transactions. Inventory is optional and requires Catalog and finance. Stripe and the shared DCS-483 AI foundation are separately enabled optional integrations. Cross-capability reminders require all source capabilities. Generated combinations must omit unavailable routes and dependencies and preserve existing behavior.

These slices may reference an existing authorized Ready file or a plain external reference. They do not upload, copy, delete or reserve object storage, and financial commits do not depend on external object-store writes. An unavailable file does not change financial history.

## Consequences

The approved exceptions are narrower than general guest access, a public catalog API or unrestricted public writes. They add security and lifecycle obligations to the affected implementation tickets. The owner decision does not establish legal compliance, representative-user validation, provider guarantees or implementation security. Deployment legal review and a representative-user pilot remain production gates; affected tickets must verify authorization, token handling, recovery and dispatch ordering.

## Revisit when

A need for broader public disclosure, additional customer authority, another withdrawal purpose, or object-store mutations has an approved contract and evidence.
