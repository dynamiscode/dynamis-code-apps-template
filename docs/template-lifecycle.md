# Template Lifecycle

## Generate

Generate only from a verified semantic release checkout. `template-init`
requires the release source URL and full commit SHA, application repository,
private security-reporting URL, maintainer, and selected profiles. It refuses
any symlink except a relative one that stays inside the template (the
`.claude/skills` link to `../.agents/skills`), refuses an existing output
directory, regenerates OpenAPI, and writes a
mode-0600 `template.lock` containing:

- template source, semantic version, and commit;
- UTC generation time; and
- the selected profiles from `Core`, `Identity`, `Agent`, `Files`, `Clients`, `Catalog`, and `Transactions`.

Identity is required because it is the shared authentication and authorization
boundary for Core. Core and Identity are always composed into a generated
application. Selecting Agent additionally composes the MCP server and
MCP bootstrap route. REST-only `appctl` commands are included when Clients is selected;
omitting Agent or Files removes their respective code. Files requires Identity. Clients
requires Identity and Agent; generation refuses it otherwise. Selecting Clients
adds the client module, its REST and web surfaces, and its migrations; omitting
it removes those files and their wiring. Catalog requires Identity and adds an initially empty active catalog list through web and REST; omitting it removes the module and its routes. Transactions requires Identity and Clients (and therefore Agent, which Clients requires). It records workspace money-in and money-out entries with audited corrections; omitting Transactions removes its module, surfaces, migrations, and wiring. No other profile content is currently defined, including CompanySite and Integrations.
The generated application receives repository-specific README, support and
security links, CODEOWNERS, image, telemetry, package, and runtime-branding
values. It copies
the MIT `LICENSE`, dependency `NOTICE`, and package SPDX metadata, rewriting
the copyright line to the application name and `contributors`. It does not
retain template repository ownership, maintainer details, or app-facing
template branding. The
README points to implemented documentation and marks product purpose and
domain behavior as application-owned work.

The command is documented in the root [README](../README.md). Commit the lock
with the generated application; it contains provenance, not credentials.

Generated applications retain the [UX standard](ux.md) and
[browser review gate](ux-review.md). Adapt product context and visual identity
without removing task, accessibility, and evidence requirements.

## Set up agent docs in a generated application

For the full post-generation map (identity, sample feature, demo seed, and the
verify gate), use the [`setup-generated-app`](../.agents/skills/setup-generated-app/SKILL.md)
skill. The steps below cover its agent-docs part.

`template-init` does not copy the agent setup. After generation, before the
first feature change:

1. Set up repository-specific domain documentation and the `## Agent skills`
   domain-docs block.
2. Add the application's product terms to the application-owned section of
   `GLOSSARY.md`. Keep the template terms unchanged.
3. Commit `AGENTS.md`, `docs/agents/`, and `GLOSSARY.md` with the generated
   application.

## Update without overwriting customization

1. Back up the application and read release notes and migrations between the
   version in `template.lock` and the target release.
2. Generate the target release into a new empty directory with the same name,
   module, repository, security URL, maintainer, source, and selected profiles.
3. Review `git diff --no-index <application> <generated-directory>` and port
   changes through normal reviewed commits. Resolve product-specific conflicts
   explicitly; never copy over the application tree wholesale.
4. Run `make verify`, the relevant database checks, accessibility checks,
   `make webmcp-smoke`, and runtime smoke in the application. WebMCP support
   is optional; its fallback path must remain green when the browser API is
   absent.
5. Replace `template.lock` with the newly generated lock only after every
   applicable check passes.

If a release needs a data migration, follow its release notes and the backup,
restore, and upgrade procedure before advancing the lock. A customized
application may stop following the template by documenting that decision and
removing `template.lock`; no automatic merge path is implied.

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
runner owns the transaction.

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
