package database

import (
	"context"
	"database/sql"
	"io/fs"
	"path/filepath"
	"testing"
	"testing/fstest"

	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestStripeIntakeMigrationUpgrade(t *testing.T) {
	for _, driver := range []config.DatabaseDriver{config.SQLite, config.Postgres} {
		t.Run(string(driver), func(t *testing.T) {
			ctx := context.Background()
			var db *sql.DB
			if driver == config.Postgres {
				db = identityPostgresDB(t)
			} else {
				var err error
				db, err = Open(ctx, config.Database{Driver: driver, SQLitePath: filepath.Join(t.TempDir(), "stripe.db"), MaxOpenConns: 1, MaxIdleConns: 1})
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { db.Close() })
			}

			before := fstest.MapFS{"migration_reviews.json": &fstest.MapFile{Data: []byte(`{"reviews":[]}`)}}
			after := fstest.MapFS{"migration_reviews.json": &fstest.MapFile{Data: []byte(`{"reviews":[]}`)}}
			names, err := fs.Glob(migrationFiles, "migrations/*.sql")
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range names {
				if name >= "migrations/template_20200101000259" {
					continue
				}
				data, err := fs.ReadFile(migrationFiles, name)
				if err != nil {
					t.Fatal(err)
				}
				after[name] = &fstest.MapFile{Data: data}
				if name < "migrations/template_20200101000258" {
					before[name] = &fstest.MapFile{Data: data}
				}
			}
			if err := migrateFS(ctx, db, driver, MigrationSource{FS: before}); err != nil {
				t.Fatal(err)
			}
			exec := func(query string, args ...any) {
				t.Helper()
				if _, err := db.ExecContext(ctx, query, args...); err != nil {
					t.Fatalf("%s: %v", query, err)
				}
			}
			var workspace, second, account int64
			if err := db.QueryRowContext(ctx, `INSERT INTO workspaces (name, created_at) VALUES ('existing', '2026-01-01') RETURNING id`).Scan(&workspace); err != nil {
				t.Fatal(err)
			}
			if err := db.QueryRowContext(ctx, `INSERT INTO workspaces (name, created_at) VALUES ('second', '2026-01-01') RETURNING id`).Scan(&second); err != nil {
				t.Fatal(err)
			}
			if err := db.QueryRowContext(ctx, `INSERT INTO finance_accounts (workspace_id, name, currency, opening_amount_minor, opening_on, opening_reference, created_by, created_at, operation_key) VALUES ($1, 'Existing account', 'USD', 123, '2026-01-01', 'opening', 1, '2026-01-01', 'existing') RETURNING id`, workspace).Scan(&account); err != nil {
				t.Fatal(err)
			}
			if err := migrateFS(ctx, db, driver, MigrationSource{FS: after}); err != nil {
				t.Fatal(err)
			}
			if err := migrateFS(ctx, db, driver, MigrationSource{FS: after}); err != nil {
				t.Fatalf("repeat upgrade: %v", err)
			}
			var amount int64
			if err := db.QueryRowContext(ctx, `SELECT opening_amount_minor FROM finance_accounts WHERE id = $1 AND workspace_id = $2`, account, workspace).Scan(&amount); err != nil || amount != 123 {
				t.Fatalf("existing account amount = %d, err = %v", amount, err)
			}
			exec(`INSERT INTO finance_stripe_connections (workspace_id, stripe_account_id, environment, active, endpoint_token_hash, encrypted_api_key, api_key_version, encrypted_webhook_secret, webhook_secret_key_version, created_at, updated_at) VALUES ($1, 'acct_1', 'test', TRUE, 'hash_1', 'cipher_key', 1, 'cipher_secret', 1, 'now', 'now')`, workspace)
			for _, tc := range []struct {
				query     string
				workspace int64
			}{
				{`INSERT INTO finance_stripe_connections (workspace_id, stripe_account_id, environment, active, endpoint_token_hash, created_at, updated_at) VALUES ($1, 'acct_2', 'test', TRUE, 'hash_2', 'now', 'now')`, workspace},
				{`INSERT INTO finance_stripe_connections (workspace_id, stripe_account_id, environment, active, endpoint_token_hash, created_at, updated_at) VALUES ($1, 'acct_1', 'live', TRUE, 'hash_3', 'now', 'now')`, second},
			} {
				if _, err := db.ExecContext(ctx, tc.query, tc.workspace); err == nil {
					t.Fatalf("duplicate active connection accepted: %s", tc.query)
				}
			}
			exec(`INSERT INTO finance_stripe_events (workspace_id, stripe_account_id, environment, event_id, event_type, event_created, received_at) VALUES ($1, 'acct_1', 'test', 'evt_1', 'charge.updated', 'then', 'now')`, workspace)
			if _, err := db.ExecContext(ctx, `INSERT INTO finance_stripe_events (workspace_id, stripe_account_id, environment, event_id, event_type, event_created, received_at) VALUES ($1, 'acct_1', 'test', 'evt_1', 'charge.updated', 'then', 'now')`, second); err == nil {
				t.Fatal("duplicate provider event accepted")
			}
			exec(`INSERT INTO finance_stripe_events (workspace_id, stripe_account_id, environment, event_id, event_type, event_created, received_at) VALUES ($1, 'acct_1', 'live', 'evt_1', 'charge.updated', 'then', 'now')`, second)
			exec(`INSERT INTO finance_stripe_object_reviews (workspace_id, stripe_account_id, environment, object_type, object_id, original_event_id, latest_event_id, created_at, updated_at) VALUES ($1, 'acct_1', 'test', 'charge', 'ch_1', 'evt_1', 'evt_1', 'now', 'now')`, workspace)
			var providerStatus, reconciliationStatus string
			if err := db.QueryRowContext(ctx, `SELECT provider_status, reconciliation_status FROM finance_stripe_object_reviews WHERE workspace_id = $1 AND object_id = 'ch_1'`, workspace).Scan(&providerStatus, &reconciliationStatus); err != nil || providerStatus != "unknown" || reconciliationStatus != "unknown" {
				t.Fatalf("statuses = %q/%q, err = %v", providerStatus, reconciliationStatus, err)
			}
			if _, err := db.ExecContext(ctx, `INSERT INTO finance_stripe_object_reviews (workspace_id, stripe_account_id, environment, object_type, object_id, original_event_id, latest_event_id, created_at, updated_at) VALUES ($1, 'acct_1', 'test', 'charge', 'ch_1', 'evt_1', 'evt_1', 'now', 'now')`, workspace); err == nil {
				t.Fatal("duplicate object review accepted")
			}
			if _, err := db.ExecContext(ctx, `INSERT INTO finance_stripe_object_reviews (workspace_id, stripe_account_id, environment, object_type, object_id, original_event_id, latest_event_id, created_at, updated_at) VALUES ($1, 'acct_1', 'test', 'charge', 'ch_2', 'evt_1', 'evt_1', 'now', 'now')`, second); err == nil {
				t.Fatal("cross-workspace event reference accepted")
			}
		})
	}
}
