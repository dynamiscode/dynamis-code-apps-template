package database

import (
	"context"
	"path/filepath"
	"testing"

	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestPresetExpiryBackfillsExistingProposal(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "app.db"), MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, query := range []string{
		`CREATE TABLE managed_workspace_grant_proposals (id INTEGER PRIMARY KEY, created_at TEXT NOT NULL)`,
		`CREATE TABLE management_preset_proposals (proposal_id INTEGER PRIMARY KEY, expires_at TEXT NOT NULL DEFAULT '')`,
		`INSERT INTO managed_workspace_grant_proposals VALUES (1, '2026-01-02T03:04:05.000000000Z')`,
		`INSERT INTO management_preset_proposals (proposal_id) VALUES (1)`,
	} {
		if _, err := db.ExecContext(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := backfillPresetProposalExpiry(ctx, tx, config.SQLite); err != nil {
		t.Fatal(err)
	}
	var expires string
	if err := tx.QueryRowContext(ctx, `SELECT expires_at FROM management_preset_proposals WHERE proposal_id = 1`).Scan(&expires); err != nil || expires != "2026-01-09T03:04:05.000000000Z" {
		t.Fatalf("backfilled expiry: %q %v", expires, err)
	}
}
