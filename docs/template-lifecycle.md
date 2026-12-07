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
adds the client module, its REST and web surfaces, and migration 000022; omitting
it removes those files and their wiring. Catalog requires Identity and adds an initially empty active catalog list through web and REST; omitting it removes the module and its routes. Transactions requires Identity and Clients (and therefore Agent, which Clients requires). It records workspace money-in and money-out entries with audited corrections; omitting Transactions removes its module, surfaces, migrations 000057–000062, and wiring. No other profile content is currently defined, including CompanySite and Integrations.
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

Keep the existing numbered migrations unchanged. New migrations use a UUID
filename and declare their identity and parent in the first two lines:

```sql
-- migration: 11111111-1111-4111-8111-111111111111
-- parent: legacy
CREATE TABLE example (id INTEGER PRIMARY KEY);
```

Name this file `11111111-1111-4111-8111-111111111111_example.sql`. Use a new
UUID for each migration. The first new migration names `legacy` as its parent;
each later migration names its immediate predecessor's UUID. Do not edit a
released migration, including its parent. The runner records a checksum of
the file and rejects changed files and divergent histories.
Do not put transaction-control statements in migration SQL. The runner owns
the transaction.

When upstream and application migrations have the same parent, the runner
rejects the source before it executes SQL. It also requires every database's
identified history to be an exact prefix of the source chain, including each
file's SHA-256 checksum and position. Adding a migration after the two branches
does not merge them.

### Recover from divergent deployed histories

1. Stop deployments, migration runners, and writers for every affected
   database. Keep the last working release and its migration files available.
   Take a consistent backup of each database and verify that it can be restored
   to an isolated environment. Include both migration history tables and the
   application data.
2. For each database, record its release and query its history:

   ```sql
   SELECT version, applied_at FROM schema_migrations ORDER BY version;
   SELECT migration_id, checksum, position, applied_at
   FROM schema_migrations_identified ORDER BY position;
   ```

   If the identified table does not exist, record that fact rather than creating
   it. Preserve the exact migration files used by each release, including their
   headers. Compare their complete-file SHA-256 checksums with the recorded
   checksums, and compare the actual schema and data with the expected effects
   of each branch. Legacy version numbers alone cannot prove file contents.
3. If only one branch has ever been deployed, retain its entire chain unchanged.
   If the other branch was never released or applied anywhere, replace its
   migration with a newly identified migration after the deployed chain's tip.
   Review and adapt its SQL for that schema and data. Apply it with the normal
   runner to restored copies of each affected database and to a fresh database.
   Verify the resulting schema, data, and history before deploying the same
   reviewed release. If any branch's deployment status or effects are unknown,
   stop and investigate instead.
4. If both branches have been deployed, stop. No single linear source chain can
   preserve both sibling histories as prefixes, and this runner has no merge or
   history-reconciliation operation. A new migration cannot run until preflight
   accepts the history. Reverting a parent or marking a sibling as applied
   would change or misrepresent history, and may skip SQL that never ran.
   Keep each database on its matching release while the database owner designs
   and reviews a deployment-specific conversion, including verified schema and
   data transformations, history treatment, and a rollback plan. Do not change
   history or deploy a common release until that conversion has been proven on
   restored copies for every deployed history and on a fresh installation.

If a tested recovery fails during deployment, keep writers stopped and restore
the verified backup using the database's restore procedure. A restore discards
changes made after the backup, so account for those changes before restarting
writers. Never edit migration history solely to bypass a preflight error.

Legacy history records only version numbers, not filenames or checksums. Before
adopting this runner, compare deployed application migration files and schema
with the intended legacy history. A reused legacy number or a historical
rewrite cannot be detected from the database history alone. Resolve any
ambiguity before applying further migrations.
