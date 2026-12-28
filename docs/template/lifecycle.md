# Template lifecycle

## Generate

Generate from a verified semantic release checkout into a destination that
does not exist:

```sh
go run ./cmd/scaffold \
  -output ../ledger -name Ledger -module example.com/acme/ledger \
  -repository https://github.com/acme/ledger \
  -security-url https://github.com/acme/ledger/security/advisories/new \
  -maintainer @acme/platform -capabilities Core,Identity,Agent,Clients \
  -source https://github.com/dynamiscode/dynamis-code-apps-template \
  -version 0.1.0 -commit 0123456789abcdef0123456789abcdef01234567
```

The generator validates metadata and selected capabilities before creating
output. `Core` and `Identity` are required. `Agent`, `Files`, and `Catalog`
require `Identity`. `Clients` requires `Identity` and `Agent`. `Transactions`
requires `Identity` and `Clients`. `Finance` requires `Transactions`.
`CompanySite` and `Integrations` are not
selectable. The resolver rejects missing dependencies instead of adding them.

Generated applications include selected Go services, REST or agent adapters,
workers, migrations, and OpenAPI fragments. Agent adds MCP. Clients adds client
services, REST routes, and REST-only CLI commands. Files adds file storage.
With Clients, Files also adds file-backed Engagement agreements. Catalog adds
catalog services and scheduling bookings. Clients with Catalog adds Engagement
links to bookings. Transactions adds audited money-in and money-out behavior.
Finance adds cash and bank accounts with dated opening balances.
Core retains resource and hours scheduling plus currency defaults when Catalog
or Transactions is absent.

### Approved future composition

[ADR 0034](../decisions/0034-finance-inventory-boundaries.md) specifies the
optional Finance and planned Inventory dependencies. Inventory is not yet
selectable. Generated profiles omit routes and dependencies for capabilities
that are not selected.

The generated repository keeps the Go module at its root and the TanStack Start
service in `frontend/`. Build and start the Go service with `go build ./cmd/...`
and `go run ./cmd/server`. Build and start the frontend from `frontend/` with
`npm ci`, `npm run build`, `npm run dev`, or `npm start`.

The generator writes `template.lock` with the source URL, semantic version,
full lowercase commit SHA, UTC generation time, and canonical capability
selection. The lock records operator-supplied release provenance. It does not
verify a remote release and contains no credentials.

## Update without overwriting customization

1. Read release notes and migrations between the locked version and the target.
2. Generate the target release into a new directory with the same application
   metadata and capability selection.
3. Compare the trees and port desired changes in reviewed commits. Resolve
   product-specific conflicts explicitly.
4. Run the generated application's Go, frontend, and product checks.
5. Update `template.lock` after the checks pass.

The generator refuses every existing destination. It has no in-place update or
automatic merge command. Never copy a generated tree over a customized app.

## Run the generated services independently

Build and run Go without Node:

```sh
go build ./cmd/...
go run ./cmd/server
```

Build and run the frontend without Go:

```sh
cd frontend
npm ci
npm run build
npm run dev
```

The development origin defaults to `http://127.0.0.1:5173`. If you change the
host or port, set `PUBLIC_ORIGIN` to the matching origin. For production, set
`PUBLIC_ORIGIN` to the exact public origin and run `npm start` after the build.

## Reconcile application and template migrations

The template's former numbered migrations were converted to immutable template
stream files before production deployment. Do not add numbered migrations.
Add new SQL files under `internal/platform/database/migrations/` using this filename format:

```text
<stream>_<UTC timestamp>_<uuid>_<description>.sql
```

The stream is `template` or `company`. Template releases add only `template`
migrations. Applications add company migrations only to the `company` stream.
This ownership rule is enforced by review, not database permissions.
Generated module assets mirror template migrations and review metadata under
`internal/appmodules/<module>/migrations/`. Preserve each migration's ID and
exact SQL bytes in both locations. Plans always include Core and include
optional module sources only when selected. Scheduling resources and hours
belong to Core, bookings and moves to Catalog, and booking-Engagement links to
Clients+Catalog.

The timestamp is a valid UTC date and time in `YYYYMMDDHHMMSS` format, with
exactly 14 ASCII digits. Generate a random UUID for each migration and write it
as lowercase canonical hexadecimal. The description is nonempty and contains
only lowercase ASCII letters, digits, and underscores. For example:

```text
company_20261207103000_11111111-1111-4111-8111-111111111111_add_invoice.sql
```

The runner orders each stream independently by timestamp, then UUID, both
lexicographically. Timestamps are ordering labels, not proof of causality.
UUIDs must be unique across both streams. Migration files contain ordinary SQL,
without identity or parent headers. Do not edit, delete, or rename a released
migration. Do not put transaction-control statements in migration SQL. The
runner owns the transaction. The pre-commit hook and CI reject newly added
migrations that sort before a migration already present on the branch or target
branch.

The runner checks each applied stream against an exact prefix of its source:
UUID, SHA-256 checksum of the exact file bytes, and position must match. Missing
or changed applied files, unknown history, and a newly introduced earlier file
in a stream fail preflight. Profile omissions are valid only when the selected
source and applied history do not depend on the omitted files. A profile change
that causes a history mismatch requires a reviewed conversion.

After preflight, the runner applies pending template migrations, then company
migrations, in one transaction. Stream history is recorded in
`schema_migrations_streamed`. PostgreSQL migration runs also take an advisory
transaction lock.

### Review a late template migration

When a database already has an applied company migration, each pending template
migration needs a review against the company head applied at the start of the
transaction. Pending company migrations do not change that head for preflight.
A fresh database with no company head needs no such review. A later company
head requires a new review for a template migration that is still pending.

Store reviews in `internal/platform/database/migration_reviews.json`. The file
starts as `{"reviews":[]}` and must be present even when no review is needed.
Each entry in `reviews` has exactly these four string fields:

- `template_id` and `template_sha256`: the template migration UUID and the
  SHA-256 hash of its exact file bytes.
- `company_head_id` and `company_head_sha256`: the applied company head UUID and
  the SHA-256 hash of its exact file bytes.

Use lowercase canonical UUIDs and 64-character lowercase hexadecimal hashes.
The runner rejects unknown fields, duplicate entries, malformed values, missing
files, wrong-stream IDs, and hashes that do not match the files. A review is an
attestation of the tests and judgment below, not proof that SQL operations
commute.

1. Stop deployments, migration runners, and writers for every affected
   database. Take a consistent backup of each database and restore-test it in
   isolation. Keep each deployed release and its exact migration files.
2. Inspect `schema_migrations` and `schema_migrations_streamed` for each
   database. If the earlier draft's `schema_migrations_identified` table exists,
   inspect it too. A nonempty draft table requires a reviewed deployment-specific
   conversion; the runner does not reinterpret or rewrite its rows.
3. Compare the recorded stream IDs, positions, and checksums with the exact
   files. Identify every deployed company head and its file hash.
4. Apply the proposed template migration to restored copies representing each
   deployed company head. Test a fresh installation as well. Compare the
   resulting schema and required application data, and verify domain invariants.
   A schema diff alone does not prove data equivalence.
5. Only when the results and domain invariants are accepted, add the exact
   template ID and hash and the exact company head ID and hash for each
   reviewed combination. Review the manifest change as source code.

### Recover from incompatible SQL or divergent histories

If SQL is incompatible, or history diverges within a stream, stop. Keep each
deployment on its matching release. A database owner must produce a
deployment-specific forward conversion and an independent reviewer must verify
it on restored copies before release. Include the required schema and data
transformations, history treatment, domain invariants, and rollback plan. Do not
renumber applied migrations, guess a mapping, or mark SQL as applied to bypass
preflight.

No production database used the former numbered migrations. The runner refuses
development databases with numeric migration history rather than interpreting or
erasing their data. Before rebuilding a development database, stop writers, take
a consistent backup, and verify that it can be restored. Preserve any data you
need through a separately reviewed export or conversion. Rebuild only after the
database owner accepts the data loss and the backup is safe.

Numeric history records only version numbers, not filenames or checksums. If a
database contains data that must be retained, inventory its exact migration files
and historical rewrites. A database owner must produce a deployment-specific
conversion and an independent reviewer must verify it on restored copies. A
universal conversion cannot be derived from numeric rows alone.

If a deployment fails, keep writers stopped. Account for writes since the
backup, then restore the verified backup using the database's restore procedure.
