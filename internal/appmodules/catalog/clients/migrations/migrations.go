package migrations

import (
	"embed"

	"example.com/dynamis-code/apps-template/internal/platform/database"
)

//go:embed migrations/*.sql migration_reviews.json
var files embed.FS

// Migrations returns the Catalog and Clients integration migration source.
func Migrations() database.MigrationSource {
	return database.MigrationSource{FS: files}
}
