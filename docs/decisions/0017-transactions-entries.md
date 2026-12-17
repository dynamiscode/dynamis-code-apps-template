# 0017: Workspace transactions

- Status: accepted
- Date: 2026-11-26
- Owners: template maintainers

## Context

Small businesses need a workspace-scoped record of money in and out, including
cash, with auditable corrections and without mixing currencies.

## Decision

Transactions is optional and requires Identity and Clients. Each entry belongs to one
workspace and records direction, description, a positive integer amount in minor
units, currency, payment method, occurred-on date, optional same-workspace client and
note, creator, and creation time. An omitted occurred-on date defaults to today
in the workspace time zone; backdated entries are allowed. Check, transfer,
cash, and card are the initial methods. Cash follows the same entry rules as
other methods.

Owners and admins can confirm in-place changes using optimistic revision checks.
Each changed field is audited atomically with the update. For `client_id`,
`note`, and `description`, audit records the field, revision, and change marker
without either value. Other permitted fields include before and after values;
currency changes include before and after amounts. Audit history cannot
reconstruct omitted sensitive values. Creation metadata and refund links do
not change. Updates preserve workspace isolation and refund integrity, including
the receipt's remaining refundable amount. Lists use pages
of at most 100, numbered 1 through 1,000,000; MCP and CLI accept a page argument.
Creation is audited. Owners, admins, and members can create and read entries;
viewers and outsiders cannot. Shared policy enforces authorization and workspace
isolation across surfaces. Members cannot access totals.
For existing entries without linked new financial records, permanent client
deletion clears the client reference while preserving the money entry and its
other fields. The planned financial-history restriction in
[ADR 0034](0034-finance-inventory-boundaries.md) blocks deletion while linked
financial records remain unresolved.
The web form offers a searchable, paginated client selector. Entry lists show
client and current member names, and a former-member label when the author is
no longer a workspace member. Successful creation displays confirmation at the
entry list; invalid currency has an associated field error.

## Consequences

Integer amounts avoid floating-point rounding and retain the original currency;
no conversion or cross-currency total is implied. Owners and admins may void
entries, retaining their details, actor, time, and optional reason. A new entry
may reference a voided entry as its replacement. Staff can record refunds
against a same-workspace, unvoided receipt, capped at its remaining amount in
the same currency. A receipt cannot be voided while it has active refunds.
Voided refunds no longer consume the remainder; replacement refunds retain the
original receipt link. Method management, categories, and reporting are separate.
Engagement and Catalog integration, expected payments, and tax reporting remain
outside this slice.

## Approved future extension

[ADR 0034](0034-finance-inventory-boundaries.md) defines optional finance and
inventory, including explicit account reconciliation and compensating corrections
for linked entries. It does not change revision-checked edits for unrelated
transactions or imply those capabilities are implemented.

## Revisit when

A new integration changes the entry model or authorization boundary.
