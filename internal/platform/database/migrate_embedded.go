package database

import (
	"context"
	"database/sql"
	"embed"

	"example.com/dynamis-code/apps-template/internal/platform/config"
)

//go:embed migrations/*.sql migration_reviews.json
var migrationFiles embed.FS

var defaultMigrationHooks = []MigrationHook{
	EngagementNamesMigrationHook(),
	WorkspaceCurrenciesMigrationHook(),
	PresetExpiryMigrationHook(),
}

func defaultMigrationSource() MigrationSource {
	return MigrationSource{FS: migrationFiles, Hooks: defaultMigrationHooks}
}

// Migrate applies the full source-repository schema. Generated apps call MigrateFrom
// with capability-owned sources instead.
func Migrate(ctx context.Context, db *sql.DB, driver config.DatabaseDriver) error {
	return MigrateFrom(ctx, db, driver, defaultMigrationSource())
}
