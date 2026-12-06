package database

import (
	"context"
	"os"
	"testing"

	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestPostgresCreatorBackfillUpgrade(t *testing.T) {
	url := os.Getenv("POSTGRES_CREATOR_UPGRADE_TEST_URL")
	if url == "" {
		t.Skip("POSTGRES_CREATOR_UPGRADE_TEST_URL requires a dedicated empty database")
	}
	ctx := context.Background()
	db, err := Open(ctx, config.Database{Driver: config.Postgres, URL: url, MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var tables int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = current_schema()`).Scan(&tables); err != nil {
		t.Fatal(err)
	}
	if tables != 0 {
		t.Fatal("upgrade test requires an empty database")
	}
	testCreatorBackfillUpgrade(t, db, config.Postgres)
}
