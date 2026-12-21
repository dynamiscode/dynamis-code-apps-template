# 0034: Optional finance and inventory boundaries

- Status: accepted; no-JavaScript browser-path clause superseded by [0036](0036-javascript-first-interactions.md)
- Date: 2026-12-17
- Owners: template maintainers

## Context

DCS-427 and its product and safety decisions approve optional finance and inventory capabilities (DCS-442 and its implementation tickets). Existing Transactions records money in and out; it is not a general ledger. The Results Boston demonstration is simulated, not evidence of production behavior, customer approval, or generic demand. This decision defines future behavior; it does not establish implementation or verification.

The owner superseded the earlier three-of-six and third-real-case product-scope gates only for the capabilities named in DCS-427, including these finance and inventory capabilities. Other applicable prior decisions remain in force unless explicitly superseded. Representative-user validation remains outstanding; arrange a representative-user pilot before enabling sensitive workflows in production.

## Decision

### Composition and existing transactions

Finance is optional and requires Transactions. Inventory is optional and requires Catalog and finance. Stripe is a separately enabled optional integration. Existing dependencies remain: Catalog requires Identity; Clients requires Identity and Agent; Transactions requires Identity and Clients; resource scheduling is Core and catalog bookings require Catalog. Group sessions require Catalog and Clients. Customer grants and communication are optional Clients capabilities; courtesy eligibility additionally requires group sessions. None forces AI. Action-queue categories and cross-capability reminders appear only when their source capabilities are enabled. Generated combinations must omit unavailable routes and dependencies cleanly and preserve existing behavior.

Accounts are cash or bank locations, not general-ledger accounts. Existing transactions are not assigned to accounts without explicit reconciliation. Preserve the revision-checked edits and other behavior in [ADR 0017](0017-transactions-entries.md) for unrelated entries. Once an entry is linked to an account movement, obligation, sale, or debt, balance-affecting edits and voids require an owner or admin with current required token scopes and complete related-record read access to review a reasoned compensating correction. Preserve and link original history; update affected balances atomically. Other authorized members may create permitted records but do not correct settled history.

### Financial invariants

Use enabled currencies and their configured precision, with integer minor units or equivalent exact arithmetic, never floating-point money. Do not combine currencies, convert implicitly, or provide foreign exchange. Opening balances are nonnegative, dated and supported by references; they are not income or expense. Reject a debit or same-currency atomic transfer that would make cash or bank negative. Transfers are neither income nor expense.

Use workspace-local calendar effective and due dates, with inclusive date ranges. An optional receivable due date cannot precede its issue date; an undated receivable is neither due nor overdue and schedules no overdue reminder. Overdue begins the following local day. Reasoned backdated records restate subsequent views of an earlier cutoff by effective date; retain creation time, reason and audit so restatement is visible. Effects cannot precede their source dates.

Receivables and supplier bills are obligations, separate from cash movements. Explicit partial allocations cannot exceed the outstanding obligation or available payment; installments are individually entered, not inferred. Each client installment is a separate receivable linked to its client and optional engagement. Expected expenses are not bills. Suppliers are distinct workspace records; client links are explicit, never inferred by name, and suppliers with history are archived rather than silently deleted.

Debt records principal owed by or to the workspace. An opening debt is already outstanding and has no new cash movement; a new loan links to an authorized actual movement. Principal is not revenue or expense. Interest and fees are separately recorded; no automatic amortization or recurring financial schedules. Explicit repayment allocations are bounded by the repayment and each unpaid installment; an unallocated repayment reduces principal without claiming an installment was paid. A counterparty is an explicitly linked authorized client or supplier, or a separately entered name.

A card is a liability, not bank cash. A card purchase settles the supplier obligation and increases card liability without a bank movement; a later payment reduces both bank cash and card liability once. Statement comparison is separate and its cancellation never undoes a successful payment. Actual interest, fees and corrections are reviewed, dated linked adjustments; annual rates and optional issuer-supplied minimums and due dates are reference information, not automatically calculated principal or interest. Hold an entire supplier credit exceeding current card liability for review, without a partial application or invented refund. Non-card credits link to unpaid bills and cannot exceed eligible outstanding amounts; hold excess or post-payment credits for review.

Prove read access to every related record needed for an invariant before checking it, otherwise deny without disclosing hidden records or amounts. Owners and admins retain existing authority; other staff need explicit separately grantable permissions. Give each committed financial operation a durable identity for the record lifetime: identical retries return the original result and mismatched retries fail.

### Collection and settlement

Stripe intake is read-only and never initiates a charge. A workspace has at most one active Stripe account and a Stripe account belongs to at most one workspace in an installation. Verify raw-body signatures before acknowledging, deduplicate deliveries by event ID and effects by workspace, account, object type and provider ID, and allow legitimate later object updates. Use snapshot events pinned to API version `2026-10-28.endive`: `payment_intent.succeeded`, `refund.created`, `refund.updated`, `refund.failed`, `charge.dispute.created`, and `charge.dispute.closed`. Verify the actual account and environment configuration before enablement. Retrieve current state read-only for conflicts; unsupported, ambiguous and dispute events remain for review without automatic balance changes. Disconnect stops imports but preserves records and pending exceptions.

Staff explicitly match verified collections to eligible same-workspace records. A collection remains in transit, not bank cash. An evidence-backed manual deposit can settle multiple identified collections once: itemize fees and authorized adjustments, reconcile exactly, remove settled transit, and record one actual bank deposit. No unexplained balancing entry. Collections, deposits, credits and reversals require a reference; ordinary manual support references may be absent. Manual references are unique within workspace and source when required. Provider acceptance or event delivery is not proof of a deposit.

Partial returns cannot exceed unreturned original amounts. A refund before settlement reduces transit and reopens the receivable; after settlement it records the evidenced bank effect and reopens the receivable. Retain provider fees unless a separately evidenced fee refund is recorded. Preserve original sale, receipt and settlement history.

### Inventory and reporting

Inventory is optional, non-serialized whole units at one workspace-wide location. Reject negative stock and concurrent oversell. FIFO purchase cost lots retain exact unit costs; recognize inventory cost on sale, not purchase. Return known sold units at their original assigned cost through an audited compensating movement. Non-sale consumption records quantity, date, reason, FIFO cost and expense classification, with review of stock and financial effects. A configured whole-unit low-stock threshold applies at or below the threshold. Specialized warehouse and construction-project materials workflows are outside scope.

Preserve fixed and manual catalog prices: authorized staff enter nonnegative manual prices, and only owners/admins can override fixed prices with a reason. Snapshot listed and agreed prices separately. A sale is not a receipt. An explicit positive immediate-receipt choice records sale, receipt and stock atomically; a zero-price sale creates no zero-value receipt.

Management results recognize sales, supplier expenses, inventory costs and fees on their respective effective dates, using workspace-managed fixed/variable categories. Report cash flow separately, grouped by currency. These reports are not certified accounting, tax reporting or audited financial statements.

### Privacy, evidence and portability

Financial records remain for workspace lifetime. Block permanent deletion of a client with linked financial records until an approved retention or anonymization process resolves the links. Export financial records only to authorized readers; never export credentials, secrets or inaccessible metadata. Deployment owners must address applicable legal retention and erasure obligations.

Reference only an existing authorized Ready file or a plain external reference. These operations do not upload, copy, delete or reserve object storage, and financial commits do not rely on object-store writes. Show unavailable files without changing financial history; a textual reference does not prove an original document.

Extend authorized workspace export to referenced existing catalog, currency, transaction, scheduling and supplier records and new business records. Include permitted file-reference metadata, mark file bytes excluded and require a separate file backup. Preserve the existing limit of 1,000 records or 4 MiB; fail clearly before returning partial output. Report CSV includes all and only authorized filtered rows in selected order across pages, up to 10,000 rows and 10 MiB; fail before returning partial output and request narrower filters. Prefix spreadsheet-formula-leading user text with an apostrophe and document this escaping; retain exact numeric and date fields. Inventory CSV describes current stock, not a historical date-filtered snapshot.

## Consequences

The model distinguishes obligations, transit, deposits, cash, liabilities and stock valuation without claiming a complete accounting product. Implementations must verify atomicity, concurrent operations, rollback and idempotency on SQLite and PostgreSQL; provider behavior and configuration require separate evidence. Browser journeys must verify permissions, recovery, accessibility, narrow layouts and ordinary no-JavaScript paths. Provider documentation and this decision do not prove financial correctness, legal compliance, database concurrency, representative-user validation or accounting certification.

## Revisit when

Approved product scope, applicable retention requirements, provider contracts or evidence, supported deployment guarantees, or representative-user findings require a different boundary.
