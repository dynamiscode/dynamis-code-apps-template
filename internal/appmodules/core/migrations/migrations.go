package migrations

import (
	"embed"

	"example.com/dynamis-code/apps-template/internal/platform/database"
)

//go:embed migrations/*.sql migration_reviews.json
var files embed.FS

// Migrations returns this capability's reviewed schema changes and hooks.
func Migrations() database.MigrationSource {
	return database.MigrationSource{FS: files, Hooks: []database.MigrationHook{database.WorkspaceCurrenciesMigrationHook(), database.PresetExpiryMigrationHook()}}
}
