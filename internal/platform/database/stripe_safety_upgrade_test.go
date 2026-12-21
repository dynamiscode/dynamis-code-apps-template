package database_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"testing/fstest"

	clientmigrations "example.com/dynamis-code/apps-template/internal/appmodules/clients/migrations"
	coremigrations "example.com/dynamis-code/apps-template/internal/appmodules/core/migrations"
	filemigrations "example.com/dynamis-code/apps-template/internal/appmodules/files/migrations"
	financemigrations "example.com/dynamis-code/apps-template/internal/appmodules/finance/migrations"
	transactionmigrations "example.com/dynamis-code/apps-template/internal/appmodules/transactions/migrations"
	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/scaffold"
)

const safetyMigration = "template_20200101000421_fe734333-743f-4d19-8ac6-bed757ac51ff_stripe_received_evidence.sql"
const safetyID = "fe734333-743f-4d19-8ac6-bed757ac51ff"
const reviewProvenanceMigration = "template_20200101000423_45500000-0000-4000-8000-000000000001_stripe_review_provenance.sql"
const companyID = "aaaa4540-0000-4000-8000-000000000001"
const companyFile = "migrations/company_20200101000001_aaaa4540-0000-4000-8000-000000000001_safety_fixture.sql"
const companySQL = "CREATE TABLE company_safety_fixture (value TEXT NOT NULL); INSERT INTO company_safety_fixture VALUES ('preserved');"

func safetyUpgradeDB(t *testing.T, driver config.DatabaseDriver) *sql.DB {
	t.Helper()
	cfg := config.Database{Driver: driver, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1}
	if driver == config.Postgres {
		cfg.URL = os.Getenv("POSTGRES_TEST_URL")
		if cfg.URL == "" {
			t.Skip("POSTGRES_TEST_URL is not set")
		}
	}
	db, err := database.Open(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if driver == config.Postgres {
		var random [8]byte
		if _, err = rand.Read(random[:]); err != nil {
			t.Fatal(err)
		}
		schema := "safety_upgrade_" + hex.EncodeToString(random[:])
		if _, err = db.Exec(`CREATE SCHEMA "` + schema + `"`); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if _, err := db.Exec(`DROP SCHEMA "` + schema + `" CASCADE`); err != nil {
				t.Error(err)
			}
		})
		if _, err = db.Exec(`SET search_path TO "` + schema + `"`); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

func safetyProfile(t *testing.T, includeFinance, includeFiles bool) database.MigrationSource {
	t.Helper()
	sources := []database.MigrationSource{coremigrations.Migrations(), clientmigrations.Migrations(), transactionmigrations.Migrations()}
	if includeFinance {
		sources = append(sources, financemigrations.Migrations())
	}
	if includeFiles {
		sources = append(sources, filemigrations.Migrations())
	}
	source, err := database.CombineMigrationSources(sources...)
	if err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(t.TempDir(), "app")
	capabilities := []scaffold.CapabilityID{scaffold.CapabilityCore, scaffold.CapabilityIdentity, scaffold.CapabilityAgent, scaffold.CapabilityClients, scaffold.CapabilityTransactions}
	if includeFinance {
		capabilities = append(capabilities, scaffold.CapabilityFinance)
	}
	if includeFiles {
		capabilities = append(capabilities, scaffold.CapabilityFiles)
	}
	if err = scaffold.Generate(context.Background(), scaffold.Input{
		Destination: destination, Name: "Safety fixture", Module: "example.com/safety/fixture",
		RepositoryURL: "https://example.com/safety/fixture", SecurityURL: "https://example.com/security",
		Maintainer: "@fixture", SourceURL: "https://example.com/template", Version: "0.1.0",
		Commit: strings.Repeat("a", 40), Capabilities: capabilities,
	}); err != nil {
		t.Fatal(err)
	}
	files := fstest.MapFS{"migration_reviews.json": &fstest.MapFile{Data: []byte(`{"reviews":[]}`)}}
	err = filepath.WalkDir(filepath.Join(destination, "internal", "appmodules"), func(file string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !strings.Contains(filepath.ToSlash(file), "/migrations/migrations/") || !strings.HasSuffix(file, ".sql") {
			return nil
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		name := path.Join("migrations", entry.Name())
		if previous := files[name]; previous != nil && !bytes.Equal(previous.Data, data) {
			return fmt.Errorf("different generated migration bytes for %s", name)
		}
		files[name] = &fstest.MapFile{Data: data}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return database.MigrationSource{FS: files, Hooks: source.Hooks}
}

func safetyFiles(t *testing.T, source database.MigrationSource) fstest.MapFS {
	t.Helper()
	files := fstest.MapFS{}
	entries, err := fs.ReadDir(source.FS, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		name := path.Join("migrations", entry.Name())
		data, err := fs.ReadFile(source.FS, name)
		if err != nil {
			t.Fatal(err)
		}
		files[name] = &fstest.MapFile{Data: data}
	}
	data, err := fs.ReadFile(source.FS, "migration_reviews.json")
	if err != nil {
		t.Fatal(err)
	}
	files["migration_reviews.json"] = &fstest.MapFile{Data: data}
	return files
}

func safetyHistory(t *testing.T, db *sql.DB) map[string]string {
	t.Helper()
	rows, err := db.Query(`SELECT stream,migration_id,position,checksum FROM schema_migrations_streamed`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	history := map[string]string{}
	for rows.Next() {
		var stream, id, checksum string
		var position int
		if err := rows.Scan(&stream, &id, &position, &checksum); err != nil {
			t.Fatal(err)
		}
		history[fmt.Sprintf("%s:%s:%d", stream, id, position)] = checksum
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return history
}

func TestStripeSafetyUpgradeSQLite(t *testing.T)   { testStripeSafetyUpgrade(t, config.SQLite) }
func TestStripeSafetyUpgradePostgres(t *testing.T) { testStripeSafetyUpgrade(t, config.Postgres) }

func testStripeSafetyUpgrade(t *testing.T, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	for _, filesEnabled := range []bool{false, true} {
		t.Run(fmt.Sprintf("finance-files-%t", filesEnabled), func(t *testing.T) {
			db := safetyUpgradeDB(t, driver)
			source := safetyProfile(t, true, filesEnabled)
			files := safetyFiles(t, source)
			name := path.Join("migrations", safetyMigration)
			migration := files[name]
			if migration == nil {
				t.Fatal("finance profile omits safety migration")
			}
			rootBytes, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			moduleBytes, err := fs.ReadFile(financemigrations.Migrations().FS, name)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(migration.Data, rootBytes) || !bytes.Equal(migration.Data, moduleBytes) {
				t.Fatal("generated, root and finance safety migrations differ")
			}
			delete(files, name)
			provenanceName := path.Join("migrations", reviewProvenanceMigration)
			provenance := files[provenanceName]
			if provenance == nil {
				t.Fatal("finance profile omits review provenance migration")
			}
			provenanceRoot, err := os.ReadFile(provenanceName)
			if err != nil {
				t.Fatal(err)
			}
			provenanceModule, err := fs.ReadFile(financemigrations.Migrations().FS, provenanceName)
			if err != nil || !bytes.Equal(provenance.Data, provenanceRoot) || !bytes.Equal(provenance.Data, provenanceModule) {
				t.Fatal("generated, root and finance review provenance migrations differ")
			}
			pending := make(map[string]*fstest.MapFile)
			var pendingNames []string
			for file, data := range files {
				parts := strings.Split(path.Base(file), "_")
				if strings.HasPrefix(file, "migrations/template_") && len(parts) >= 4 && parts[1] >= "20200101000421" {
					pending[file] = data
					pendingNames = append(pendingNames, file)
					delete(files, file)
				}
			}
			// The safety migration was checked and removed above.
			pending[name] = migration
			pendingNames = append(pendingNames, name)
			sort.Strings(pendingNames)
			files[companyFile] = &fstest.MapFile{Data: []byte(companySQL)}
			if err := database.MigrateFrom(ctx, db, driver, database.MigrationSource{FS: files, Hooks: source.Hooks}); err != nil {
				t.Fatal(err)
			}
			auth, err := identity.NewService(db, driver)
			if err != nil {
				t.Fatal(err)
			}
			owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "upgrade@example.com", Password: "long-enough-password", WorkspaceName: "Upgrade"}, identity.AuditContext{})
			if err != nil {
				t.Fatal(err)
			}
			actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
			if err != nil {
				t.Fatal(err)
			}
			var client int64
			if err = db.QueryRowContext(ctx, `INSERT INTO clients(workspace_id,created_by_user_id,display_name,version,created_at,updated_at) VALUES($1,$2,'Client',1,'2020','2020') RETURNING id`, owner.WorkspaceID, owner.UserID).Scan(&client); err != nil {
				t.Fatal(err)
			}
			service := finance.NewService(db, auth)
			var receivable finance.Receivable
			if err = db.QueryRowContext(ctx, `INSERT INTO finance_receivables(workspace_id,client_id,amount_minor,currency,issue_on,due_on,created_by,created_at) VALUES($1,$2,1000,'USD','2020-01-01','2020-01-01',$3,'2020') RETURNING id`, owner.WorkspaceID, client, owner.UserID).Scan(&receivable.ID); err != nil {
				t.Fatal(err)
			}
			if _, err = db.ExecContext(ctx, `INSERT INTO finance_receivable_revisions(workspace_id,receivable_id,revision,amount_minor,currency,issue_on,due_on,canceled,reason,operation_key,created_by,created_at) VALUES($1,$2,1,1000,'USD','2020-01-01','2020-01-01',FALSE,'Historical','upgrade-receivable',$3,'2020')`, owner.WorkspaceID, receivable.ID, owner.UserID); err != nil {
				t.Fatal(err)
			}
			if _, err = db.ExecContext(ctx, `INSERT INTO finance_provider_collections(workspace_id,receivable_id,amount_minor,currency,collected_on,provider,provider_account,provider_environment,provider_object_type,provider_reference,reason,operation_key,request_hash,created_by,created_at) VALUES($1,$2,1000,'USD','2021-01-01','stripe','acct_test','test','payment_intent','pi_upgrade','Historical','old-writer','hash',$3,'2021')`, owner.WorkspaceID, receivable.ID, owner.UserID); err != nil {
				t.Fatal(err)
			}
			if _, err = db.ExecContext(ctx, `INSERT INTO finance_stripe_events(workspace_id,stripe_account_id,environment,event_id,event_type,object_type,object_id,event_created,received_at) VALUES($1,'acct_test','test','evt_legacy_provenance','refund.updated','refund','re_legacy','2020','2020')`, owner.WorkspaceID); err != nil {
				t.Fatal(err)
			}
			var oldHash string
			if err = db.QueryRowContext(ctx, `SELECT checksum FROM schema_migrations_streamed WHERE migration_id=$1`, companyID).Scan(&oldHash); err != nil {
				t.Fatal(err)
			}
			beforeHistory := safetyHistory(t, db)

			// A later applied ID cannot stand in for a missing prefix migration.
			divergentDB := safetyUpgradeDB(t, driver)
			if err = database.MigrateFrom(ctx, divergentDB, driver, database.MigrationSource{FS: files, Hooks: source.Hooks}); err != nil {
				t.Fatal(err)
			}
			later := pendingNames[len(pendingNames)-1]
			laterParts := strings.Split(path.Base(later), "_")
			laterHash := sha256.Sum256(pending[later].Data)
			if _, err = divergentDB.ExecContext(ctx, `INSERT INTO schema_migrations_streamed(stream,migration_id,checksum,position,applied_at) SELECT 'template',$1,$2,COALESCE(MAX(position),0)+1,'2021' FROM schema_migrations_streamed WHERE stream='template'`, laterParts[2], hex.EncodeToString(laterHash[:])); err != nil {
				t.Fatal(err)
			}
			divergentHistory := safetyHistory(t, divergentDB)
			for file, data := range pending {
				files[file] = data
			}
			err = database.MigrateFrom(ctx, divergentDB, driver, database.MigrationSource{FS: files, Hooks: source.Hooks})
			if err == nil || !strings.Contains(err.Error(), "divergent or unknown applied template migration") {
				t.Fatalf("out-of-order applied migration accepted: %v", err)
			}
			var divergentValue string
			if err = divergentDB.QueryRowContext(ctx, `SELECT value FROM company_safety_fixture`).Scan(&divergentValue); err != nil || divergentValue != "preserved" || !reflect.DeepEqual(divergentHistory, safetyHistory(t, divergentDB)) {
				t.Fatalf("rejected migration changed company data or history: %q %v", divergentValue, err)
			}
			if err = database.MigrateFrom(ctx, db, driver, database.MigrationSource{FS: files, Hooks: source.Hooks}); err == nil {
				t.Fatal("unreviewed company head accepted")
			}
			if !reflect.DeepEqual(beforeHistory, safetyHistory(t, db)) {
				t.Fatal("unreviewed upgrade changed migration history")
			}
			var companyValue string
			if err = db.QueryRowContext(ctx, `SELECT value FROM company_safety_fixture`).Scan(&companyValue); err != nil || companyValue != "preserved" {
				t.Fatalf("company data changed: %q %v", companyValue, err)
			}
			companyHash := sha256.Sum256([]byte(companySQL))
			var reviewed []map[string]string
			for _, file := range pendingNames {
				parts := strings.Split(path.Base(file), "_")
				hash := sha256.Sum256(pending[file].Data)
				reviewed = append(reviewed, map[string]string{"template_id": parts[2], "template_sha256": hex.EncodeToString(hash[:]), "company_head_id": companyID, "company_head_sha256": hex.EncodeToString(companyHash[:])})
			}
			reviews, err := json.Marshal(map[string]any{"reviews": reviewed})
			if err != nil {
				t.Fatal(err)
			}
			files["migration_reviews.json"] = &fstest.MapFile{Data: reviews}
			if err = database.MigrateFrom(ctx, db, driver, database.MigrationSource{FS: files, Hooks: source.Hooks}); err != nil {
				t.Fatal(err)
			}
			var legacyPI, legacyCharge sql.NullString
			if err = db.QueryRowContext(ctx, `SELECT review_payment_intent_id,review_charge_id FROM finance_stripe_events WHERE workspace_id=$1 AND event_id='evt_legacy_provenance'`, owner.WorkspaceID).Scan(&legacyPI, &legacyCharge); err != nil || legacyPI.Valid || legacyCharge.Valid {
				t.Fatalf("legacy event provenance was inferred: %+v %+v %v", legacyPI, legacyCharge, err)
			}
			var amount int64
			var evidence sql.NullString
			if err = db.QueryRowContext(ctx, `SELECT amount_minor,stripe_evidence_event_id FROM finance_provider_collections WHERE workspace_id=$1 AND provider_reference='pi_upgrade'`, owner.WorkspaceID).Scan(&amount, &evidence); err != nil || amount != 1000 || evidence.Valid {
				t.Fatalf("legacy collection changed: %d %+v %v", amount, evidence, err)
			}
			var afterHash string
			if err = db.QueryRowContext(ctx, `SELECT checksum FROM schema_migrations_streamed WHERE migration_id=$1`, companyID).Scan(&afterHash); err != nil || oldHash != afterHash {
				t.Fatalf("company history changed: %v", err)
			}
			afterHistory := safetyHistory(t, db)
			for key, checksum := range beforeHistory {
				if afterHistory[key] != checksum {
					t.Fatalf("upgrade changed prior migration checksum or position: %s", key)
				}
			}
			if len(afterHistory) != len(beforeHistory)+len(pending) {
				t.Fatalf("upgrade history has unexpected length: before=%d after=%d pending=%d", len(beforeHistory), len(afterHistory), len(pending))
			}
			if _, _, err = service.GetReceivable(ctx, actor, owner.WorkspaceID, receivable.ID, ""); err != nil {
				t.Fatalf("held receivable inaccessible: %v", err)
			}
			var id int64
			if err = db.QueryRowContext(ctx, `SELECT id FROM finance_provider_collections WHERE workspace_id=$1 AND provider_reference='pi_upgrade'`, owner.WorkspaceID).Scan(&id); err != nil {
				t.Fatal(err)
			}
			collection, err := service.GetProviderCollection(ctx, actor, owner.WorkspaceID, id)
			if err != nil || !collection.ReconciliationRequired {
				t.Fatalf("legacy collection not held: %+v %v", collection, err)
			}
			var oldWriterID int64
			err = db.QueryRowContext(ctx, `INSERT INTO finance_provider_collections(workspace_id,receivable_id,amount_minor,currency,collected_on,provider,provider_account,provider_environment,provider_object_type,provider_reference,reason,operation_key,request_hash,created_by,created_at) VALUES($1,$2,1000,'USD','2021-01-01','stripe','acct_test','test','payment_intent','pi_old_writer','Historical','old-writer-after-upgrade','hash',$3,'2021') RETURNING id`, owner.WorkspaceID, receivable.ID, owner.UserID).Scan(&oldWriterID)
			if err != nil {
				var state interface{ SQLState() string }
				if strings.Contains(strings.ToLower(err.Error()), "constraint failed") || errors.As(err, &state) && (state.SQLState() == "23514" || state.SQLState() == "42501") {
					return
				}
				t.Fatalf("old writer probe: %v", err)
			}
			oldWriterCollection, err := service.GetProviderCollection(ctx, actor, owner.WorkspaceID, oldWriterID)
			if err != nil || !oldWriterCollection.ReconciliationRequired {
				t.Fatalf("old-writer collection not held by new reader: %+v %v", oldWriterCollection, err)
			}
		})
	}
	t.Run("without-finance", func(t *testing.T) {
		db := safetyUpgradeDB(t, driver)
		source := safetyProfile(t, false, false)
		files := safetyFiles(t, source)
		for name := range files {
			if strings.Contains(name, safetyID) {
				t.Fatalf("non-finance profile includes %s", name)
			}
		}
		if err := database.MigrateFrom(ctx, db, driver, source); err != nil {
			t.Fatal(err)
		}
		var n int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations_streamed WHERE migration_id=$1`, safetyID).Scan(&n); err != nil || n != 0 {
			t.Fatalf("non-finance migration count=%d: %v", n, err)
		}
		var before int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations_streamed`).Scan(&before); err != nil {
			t.Fatal(err)
		}
		financeSource := safetyProfile(t, true, false)
		if err := database.MigrateFrom(ctx, db, driver, financeSource); err == nil {
			t.Fatal("unreviewed profile introduction unexpectedly accepted")
		}
		var after int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations_streamed`).Scan(&after); err != nil || after != before {
			t.Fatalf("failed profile conversion changed history: %d to %d: %v", before, after, err)
		}
	})
}
