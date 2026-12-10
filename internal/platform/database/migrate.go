package database

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"regexp"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

//go:embed migrations/*.sql migration_reviews.json
var migrationFiles embed.FS

func Migrate(
	ctx context.Context,
	db *sql.DB,
	driver config.DatabaseDriver,
) error {
	return MigrateFrom(ctx, db, driver, migrationFiles)
}

// MigrateFrom applies the migrations and review metadata present in source.
// A composed application supplies only its selected migration assets.
func MigrateFrom(
	ctx context.Context,
	db *sql.DB,
	driver config.DatabaseDriver,
	source fs.FS,
) error {
	return migrateFS(ctx, db, driver, source)
}

func migrateFS(
	ctx context.Context,
	db *sql.DB,
	driver config.DatabaseDriver,
	source fs.FS,
) error {
	identified, err := loadIdentifiedMigrations(source)
	if err != nil {
		return err
	}

	reviews, err := loadMigrationReviews(source, identified)
	if err != nil {
		return err
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin migrations: %w", err)
	}
	defer tx.Rollback()

	if driver == config.Postgres {
		if _, err := tx.ExecContext(
			ctx,
			"SELECT pg_advisory_xact_lock(1935767101)",
		); err != nil {
			return fmt.Errorf("lock migrations: %w", err)
		}
	}

	exists, err := migrationTableExists(ctx, tx, driver, "schema_migrations")
	if err != nil {
		return fmt.Errorf("check numeric migration history: %w", err)
	}
	if exists {
		var hasRows bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM schema_migrations)").Scan(&hasRows); err != nil {
			return fmt.Errorf("read numeric migration history: %w", err)
		}
		if hasRows {
			return fmt.Errorf("numeric schema_migrations contains history: inventory the original migration files and perform a reviewed deployment-specific conversion; do not erase the database")
		}
	}
	pending, _, err := preflightIdentifiedMigrations(ctx, tx, driver, identified, reviews)
	if err != nil {
		return err
	}

	for _, migration := range pending {
		skipSQL := false
		if migration.id == "f261a48f-78bd-449b-921a-5588ee0a4ecc" {
			skipSQL, err = mfaMigrationAlreadyApplied(ctx, tx, driver)
			if err != nil {
				return fmt.Errorf("check MFA migration compatibility: %w", err)
			}
		}
		if !skipSQL {
			if _, err := tx.ExecContext(ctx, renderMigration(migration.sql, driver)); err != nil {
				return fmt.Errorf("apply migration %s: %w", migration.name, err)
			}
		}
		if migration.id == "fe3aa7cf-8c2e-4c3a-a717-71ca34327861" {
			if err := backfillEngagementNames(ctx, tx, driver); err != nil {
				return fmt.Errorf("backfill engagement names: %w", err)
			}
		}
		if migration.id == "2a1c66a9-5f36-442c-8849-387cf5ca964b" {
			hasCatalogCurrencies, err := migrationTableExists(ctx, tx, driver, "catalog_currencies")
			if err != nil {
				return fmt.Errorf("check catalog currencies: %w", err)
			}
			if err := backfillWorkspaceCurrencies(ctx, tx, hasCatalogCurrencies); err != nil {
				return fmt.Errorf("backfill workspace currencies: %w", err)
			}
		}
		if migration.id == "c3589860-2255-4320-95c4-2b5e55435596" {
			if err := backfillPresetProposalExpiry(ctx, tx, driver); err != nil {
				return fmt.Errorf("backfill preset proposal expiry: %w", err)
			}
		}
		query := Rebind(driver, "INSERT INTO schema_migrations_streamed (stream, migration_id, checksum, position, applied_at) VALUES (?, ?, ?, ?, ?)")
		if _, err := tx.ExecContext(ctx, query, migration.stream, migration.id, migration.checksum, migration.position, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
			return fmt.Errorf("record migration %s: %w", migration.name, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit migrations: %w", err)
	}
	return nil
}

func backfillWorkspaceCurrencies(ctx context.Context, tx *sql.Tx, hasCatalogCurrencies bool) error {
	if hasCatalogCurrencies {
		if _, err := tx.ExecContext(ctx, `INSERT INTO workspace_currencies (workspace_id, code, decimals, is_default)
			SELECT workspace_id, code, decimals, is_default FROM catalog_currencies`); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO workspace_currencies (workspace_id, code, decimals, is_default)
		SELECT id, 'USD', 2, TRUE FROM workspaces w
		WHERE NOT EXISTS (SELECT 1 FROM workspace_currencies c WHERE c.workspace_id = w.id AND c.is_default = TRUE)
		ON CONFLICT (workspace_id, code) DO UPDATE SET is_default = TRUE`)
	return err
}

func backfillEngagementNames(ctx context.Context, tx *sql.Tx, driver config.DatabaseDriver) error {
	rows, err := tx.QueryContext(ctx, `SELECT e.id, c.display_name FROM engagements e JOIN clients c ON c.workspace_id = e.workspace_id AND c.id = e.client_id`)
	if err != nil {
		return err
	}
	type entry struct {
		key  int64
		name string
	}
	var entries []entry
	for rows.Next() {
		var value entry
		if err := rows.Scan(&value.key, &value.name); err != nil {
			rows.Close()
			return err
		}
		entries = append(entries, value)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, value := range entries {
		name := value.name + " — " + id.EncodeKey(id.TypeEngagement, value.key)
		if _, err := tx.ExecContext(ctx, Rebind(driver, `UPDATE engagements SET name = ? WHERE id = ?`), name, value.key); err != nil {
			return err
		}
	}
	return nil
}

// renderMigration fills the dialect-specific primary-key fragments in the shared
// migrations (workspace and file keys share one integer shape). SQLite needs INTEGER PRIMARY KEY for a rowid alias; PostgreSQL
// needs an identity column, which SQLite cannot parse.
func renderMigration(sql string, driver config.DatabaseDriver) string {
	pk := "INTEGER PRIMARY KEY"
	// Files never reuse a key: SQLite needs AUTOINCREMENT, or a deleted file's
	// short ID would resolve to the next file (PostgreSQL identities never reuse).
	filePK := pk
	if driver == config.Postgres {
		pk = "BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY"
		filePK = pk
	} else {
		filePK = "INTEGER PRIMARY KEY AUTOINCREMENT"
	}
	sql = strings.ReplaceAll(sql, "{{integer_pk}}", pk)
	sql = strings.ReplaceAll(sql, "{{file_id_pk}}", filePK)
	override, reset := "", ""
	if driver == config.Postgres {
		override = "OVERRIDING SYSTEM VALUE"
		reset = `SELECT setval(pg_get_serial_sequence('engagement_action_history_new', 'id'), GREATEST(COALESCE((SELECT MAX(id) FROM engagement_action_history), 0), (SELECT last_value FROM engagement_action_history_id_seq)), true);`
	}
	sql = strings.ReplaceAll(sql, "{{history_identity_override}}", override)
	sql = strings.ReplaceAll(sql, "{{history_identity_reset}}", reset)
	transactionsReset := ""
	if driver == config.Postgres {
		transactionsReset = `SELECT setval(pg_get_serial_sequence('transactions_entries_next', 'id'), GREATEST(COALESCE((SELECT MAX(id) FROM transactions_entries), 0), (SELECT last_value FROM transactions_entries_id_seq)), true);`
	}
	sql = strings.ReplaceAll(sql, "{{transactions_identity_reset}}", transactionsReset)
	clientRevisionTrigger := `CREATE TRIGGER transactions_client_revision AFTER UPDATE OF client_id ON transactions_entries
		WHEN OLD.client_id IS NOT NULL AND NEW.client_id IS NULL AND NEW.revision = OLD.revision
		BEGIN UPDATE transactions_entries SET revision = revision + 1 WHERE id = NEW.id; END;`
	if driver == config.Postgres {
		clientRevisionTrigger = `CREATE FUNCTION transactions_client_revision_fn() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF OLD.client_id IS NOT NULL AND NEW.client_id IS NULL AND NEW.revision = OLD.revision THEN
				UPDATE transactions_entries SET revision = revision + 1 WHERE id = NEW.id;
			END IF;
			RETURN NEW;
		END;
		$$;
		CREATE TRIGGER transactions_client_revision AFTER UPDATE OF client_id ON transactions_entries
		FOR EACH ROW EXECUTE FUNCTION transactions_client_revision_fn();`
	}
	sql = strings.ReplaceAll(sql, "{{transactions_client_revision_trigger}}", clientRevisionTrigger)
	workspaceFileDeleteGuard := `CREATE TRIGGER workspace_file_delete_guard BEFORE DELETE ON workspaces
		WHEN EXISTS (SELECT 1 FROM files WHERE workspace_id = OLD.id)
		BEGIN SELECT RAISE(ABORT, 'workspace has retained file records'); END;`
	if driver == config.Postgres {
		workspaceFileDeleteGuard = `CREATE FUNCTION workspace_file_delete_guard_fn() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF EXISTS (SELECT 1 FROM files WHERE workspace_id = OLD.id) THEN
				RAISE EXCEPTION 'workspace has retained file records';
			END IF;
			RETURN OLD;
		END;
		$$;
		CREATE TRIGGER workspace_file_delete_guard BEFORE DELETE ON workspaces
		FOR EACH ROW EXECUTE FUNCTION workspace_file_delete_guard_fn();`
	}
	sql = strings.ReplaceAll(sql, "{{workspace_file_delete_guard}}", workspaceFileDeleteGuard)
	sql = strings.ReplaceAll(sql, "{{workspace_currencies_revision_triggers}}", workspaceCurrenciesRevisionTriggers(driver))
	sql = strings.ReplaceAll(sql, "{{managed_limits_revision_triggers}}", managedLimitsRevisionTriggers(driver))
	sql = strings.ReplaceAll(sql, "{{managed_feature_revision_triggers}}", managedFeatureRevisionTriggers(driver))
	sql = strings.ReplaceAll(sql, "{{catalog_price_revision_triggers}}", catalogPriceRevisionTriggers(driver))
	return renderJSONTextExpr(sql, driver)
}

// jsonTextExprPattern matches {{json_text_expr:COLUMN:KEY}}, the only JSON
// placeholder. It names a text column and a top-level key (ADR 0012 slot keys).
var jsonTextExprPattern = regexp.MustCompile(`\{\{json_text_expr:([a-z_]+):([a-z0-9_]+)\}\}`)

// renderJSONTextExpr turns a top-level JSON text value into its dialect's
// expression, which migrations use to index one custom-field slot.
func renderJSONTextExpr(sql string, driver config.DatabaseDriver) string {
	return jsonTextExprPattern.ReplaceAllStringFunc(sql, func(match string) string {
		parts := jsonTextExprPattern.FindStringSubmatch(match)
		return JSONTextExpr(driver, parts[1], parts[2])
	})
}

// JSONTextExpr returns the dialect expression for a top-level text key of a JSON
// text column. Migrations index slots with it, and a query that must use those
// indexes repeats it exactly. Callers pass constant column and key names.
func JSONTextExpr(driver config.DatabaseDriver, column, key string) string {
	if driver == config.Postgres {
		return fmt.Sprintf("%s::jsonb ->> '%s'", column, key)
	}
	return fmt.Sprintf("json_extract(%s, '$.%s')", column, key)
}

func mfaMigrationAlreadyApplied(
	ctx context.Context,
	tx *sql.Tx,
	driver config.DatabaseDriver,
) (bool, error) {
	query := `
		SELECT COUNT(*) FROM sqlite_master
		WHERE type = 'table' AND name = 'mfa_challenges'
	`
	if driver == config.Postgres {
		query = `
			SELECT COUNT(*) FROM information_schema.tables
			WHERE table_schema = current_schema() AND table_name = 'mfa_challenges'
		`
	}
	var count int
	if err := tx.QueryRowContext(ctx, query).Scan(&count); err != nil {
		return false, err
	}
	return count > 0, nil
}

func migrationTableExists(ctx context.Context, tx *sql.Tx, driver config.DatabaseDriver, name string) (bool, error) {
	query := `SELECT EXISTS (SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = ?)`
	if driver == config.Postgres {
		query = `SELECT EXISTS (SELECT 1 FROM pg_catalog.pg_class WHERE oid = to_regclass(?) AND relkind IN ('r', 'p'))`
	}
	var exists bool
	err := tx.QueryRowContext(ctx, Rebind(driver, query), name).Scan(&exists)
	return exists, err
}
