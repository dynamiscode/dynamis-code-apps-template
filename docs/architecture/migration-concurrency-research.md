# Migration concurrency and template upgrades

Research date: 2026-12-07. This assesses the template at commit `8a1374e535c0f3a8a0a2cf25646823d4e0550267`; downstream applications and production databases were not inspected.

## Findings

At the researched commit, the runner embedded SQL files, sorted their names, parsed their numeric prefixes, and identified applied migrations only by numeric version in `schema_migrations`. It rejected duplicate versions in the files and applied missing versions even if a higher version was already applied. PostgreSQL used a transaction-scoped advisory lock. For the current implementation, see [migration lifecycle](../template/lifecycle.md#reconcile-application-and-template-migrations).

Consequently, two migrations with the same number cannot coexist. More seriously, a database that already recorded a company migration under a number later used by an upstream migration cannot distinguish them: the upstream migration may be skipped. A unique timestamp reduces collisions but does not prevent an older upstream migration from running after a newer company migration. A fresh database could run those same migrations in the opposite order. Those paths need not produce the same schema or data.

Generated applications are copies with `template.lock`; `docs/template/lifecycle.md` describes manually reviewing and porting changes from a regenerated target release. Automatic fork synchronization is not currently promised.

## How other systems handle concurrent work

- [Rails](https://guides.rubyonrails.org/active_record_migrations.html#creating-a-standalone-migration) uses UTC timestamp versions. These reduce routine collisions, but do not express dependencies or prove that differently ordered migrations commute.
- [Django](https://docs.djangoproject.com/en/5.2/topics/migrations/#version-control) uses named migrations with explicit dependencies. Parallel migrations can require a merge migration; resolving their graph does not automatically reconcile incompatible SQL.
- [Alembic](https://alembic.sqlalchemy.org/en/latest/branches.html) represents revisions as a directed graph and supports merge revisions. Both branches must reach the merge before it is crossed; conflicting changes still require human reconciliation.
- [Flyway](https://documentation.red-gate.com/fd/flyway-out-of-order-setting-277579015.html) can optionally apply a newly discovered older version after newer versions. Its documentation warns that reproducing the same history may produce different results. The template already has analogous out-of-order behavior.

## Recommendation

Separate identity from order. Preserve all existing numeric identities and compatibility hooks. For new migrations, consider globally unique immutable identifiers, an integrity checksum, and explicit prerequisites. Fail with an actionable error on missing prerequisites, duplicate identities, or changed applied content. Record identity and checksum atomically with execution. A timestamp plus random suffix is one possible identifier, not a dependency model. Define its collision and ordering behavior explicitly before implementation.

Use branch merging or an equivalent explicit integration step when upstream and a company independently change the same schema. A merge node establishes prerequisites but does not itself make incompatible operations commute. If two migrations are incompatible in one order, write an integration migration or revise the unreleased change; do not assume a graph repairs already applied operations. Test upgrades from each supported deployed history and compare with a fresh install.

For a smaller first step, adopt unique numeric timestamps for new migrations and continue reviewed manual ports. This reduces accidental filename collisions without changing the existing history table, but does not solve out-of-order execution, existing number reuse, or conflicting schema changes. Detect and reject unsafe backfilled versions or require an explicit reviewed exception; either policy must account for existing deployed databases. Never renumber a migration that may already have been applied without a verified history-reconciliation plan.

## Implementation boundaries and checks

The runner has version-specific behavior for 15, 51, and 63. `cmd/template-init/main.go` prunes specific migration paths, and `scripts/check-migration-history.sh` plus CI protect migration history. Any format or storage change must preserve those behaviors and update generator paths, history checks, fixtures, and callers as necessary. Existing histories contain no checksums, so establish an explicit baseline and recognize that it cannot prove historical file contents.

Before choosing or shipping a design, inventory actual deployed template and company histories. Exercise SQLite and PostgreSQL against: a fresh database; both orders of independently applied changes; upstream upgrades after company changes; duplicate identities; modified applied migrations; missing dependencies; rollback on failure; generator profiles; and existing numeric histories. Include data migrations and version-specific hooks. Reject or manually reconcile histories that cannot be mapped unambiguously.
