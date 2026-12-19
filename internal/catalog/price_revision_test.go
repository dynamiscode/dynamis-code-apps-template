package catalog

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestPriceRevisionSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "catalog.db")})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(2)
	testPriceRevision(t, db, config.SQLite)
}

func TestPriceRevisionPostgres(t *testing.T) {
	testPriceRevision(t, testdb.Postgres(t), config.Postgres)
}

func rollbackCatalogTx(t *testing.T, tx *sql.Tx) {
	t.Helper()
	if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
		t.Fatalf("rollback: %v", err)
	}
}

func isCatalogConcurrentWriteConflict(err error) bool {
	var state interface{ SQLState() string }
	if errors.As(err, &state) && (state.SQLState() == "40001" || state.SQLState() == "40P01") {
		return true
	}
	var sqliteError interface{ Code() int }
	return errors.As(err, &sqliteError) && (sqliteError.Code()&255 == 5 || sqliteError.Code()&255 == 6)
}

func testPriceRevision(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "revision@example.com", Password: "long-enough-password", WorkspaceName: "Revision"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, auth, nil)
	original := PriceOption{Mode: "manual", Currency: "USD", Variant: "Original"}
	entry, err := service.Create(ctx, actor, owner.WorkspaceID, "Entry", nil, []PriceOption{original})
	if err != nil {
		t.Fatal(err)
	}
	list := func() Entry {
		t.Helper()
		entries, err := service.List(ctx, actor, owner.WorkspaceID, false)
		if err != nil || len(entries) != 1 || len(entries[0].Prices) != 1 {
			t.Fatalf("list: %+v, %v", entries, err)
		}
		return entries[0]
	}
	before := list()
	price := before.Prices[0]
	changed := original
	changed.Variant = "Changed"
	if err := service.UpdatePrice(ctx, actor, owner.WorkspaceID, entry.ID, price.ID, changed); err != nil {
		t.Fatal(err)
	}
	if err := service.UpdatePrice(ctx, actor, owner.WorkspaceID, entry.ID, price.ID, original); err != nil {
		t.Fatal(err)
	}
	if err := service.UpdatePriceAtRevision(ctx, actor, owner.WorkspaceID, entry.ID, price.ID, changed, price.Revision); !errors.Is(err, ErrConflict) {
		t.Fatalf("ABA stale edit: %v", err)
	}
	current := list()
	if current.Revision != before.Revision || current.Prices[0].Variant != "Original" || current.Prices[0].Revision <= price.Revision {
		t.Fatalf("after ABA: %+v", current)
	}
	if err := service.UpdatePriceAtRevision(ctx, actor, owner.WorkspaceID, entry.ID, price.ID, changed, current.Prices[0].Revision); err != nil {
		t.Fatalf("current edit: %v", err)
	}

	// A legacy writer may commit after a browser transaction has read its snapshot.
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		t.Fatal(err)
	}
	var snapshot int64
	if err := tx.QueryRowContext(ctx, `SELECT r.revision FROM catalog_prices p JOIN catalog_price_revision_seeds r ON r.price_id = p.id WHERE p.id = $1`, price.ID).Scan(&snapshot); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE catalog_prices SET variant = 'Legacy' WHERE id = $1`, price.ID); err != nil {
		t.Fatal(err)
	}
	_, staleErr := tx.ExecContext(ctx, `UPDATE catalog_prices SET variant = 'Stale' WHERE id = $1 AND EXISTS (SELECT 1 FROM catalog_price_revision_seeds WHERE price_id = $1 AND revision = $2)`, price.ID, snapshot)
	if staleErr == nil {
		t.Fatal("stale snapshot update unexpectedly succeeded")
	}
	rollbackCatalogTx(t, tx)
	if err := service.UpdatePriceAtRevision(ctx, actor, owner.WorkspaceID, entry.ID, price.ID, changed, snapshot); !errors.Is(err, ErrConflict) {
		t.Fatalf("legacy update conflict: %v", err)
	}
	if got := list().Prices[0].Variant; got != "Legacy" {
		t.Fatalf("legacy value lost: %q", got)
	}

	lockedRevision := list().Prices[0].Revision
	legacy, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := legacy.ExecContext(ctx, `UPDATE catalog_prices SET variant = 'Locked legacy' WHERE id = $1`, price.ID); err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 1)
	go func() {
		results <- service.UpdatePriceAtRevision(ctx, actor, owner.WorkspaceID, entry.ID, price.ID, changed, lockedRevision)
	}()
	if err := legacy.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := <-results; err == nil {
		t.Fatal("guarded save overwrote a concurrent legacy writer")
	}
	if got := list().Prices[0].Variant; got != "Locked legacy" {
		t.Fatalf("concurrent legacy value lost: %q", got)
	}

	oldRevision := list().Prices[0].Revision
	insert := `INSERT INTO catalog_prices (id, entry_id, mode, amount, currency, variant, eligibility) VALUES ($1, $2, 'manual', NULL, 'USD', 'Replacement', '')`
	if driver == config.Postgres {
		insert = `INSERT INTO catalog_prices (id, entry_id, mode, amount, currency, variant, eligibility) OVERRIDING SYSTEM VALUE VALUES ($1, $2, 'manual', NULL, 'USD', 'Replacement', '')`
	}
	tx, err = db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRowContext(ctx, `SELECT r.revision FROM catalog_prices p JOIN catalog_price_revision_seeds r ON r.price_id = p.id WHERE p.id = $1`, price.ID).Scan(&snapshot); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM catalog_prices WHERE id = $1`, price.ID); err != nil {
		t.Fatal(err)
	}
	result, deleteRaceErr := tx.ExecContext(ctx, `UPDATE catalog_prices SET variant = 'Stale' WHERE id = $1 AND EXISTS (SELECT 1 FROM catalog_price_revision_seeds WHERE price_id = $1 AND revision = $2)`, price.ID, snapshot)
	if deleteRaceErr != nil {
		if !isCatalogConcurrentWriteConflict(deleteRaceErr) {
			t.Fatalf("stale update after delete: %v", deleteRaceErr)
		}
	} else {
		affected, err := result.RowsAffected()
		if err != nil || affected != 0 {
			t.Fatalf("stale update after delete: rows=%d err=%v", affected, err)
		}
	}
	rollbackCatalogTx(t, tx)
	if err := service.UpdatePriceAtRevision(ctx, actor, owner.WorkspaceID, entry.ID, price.ID, changed, oldRevision); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted price edit: %v", err)
	}
	if _, err := db.ExecContext(ctx, insert, price.ID, entry.ID); err != nil {
		t.Fatal(err)
	}
	if err := service.UpdatePriceAtRevision(ctx, actor, owner.WorkspaceID, entry.ID, price.ID, changed, oldRevision); !errors.Is(err, ErrConflict) {
		t.Fatalf("reused ID stale edit: %v", err)
	}
	if got := list().Prices[0].Variant; got != "Replacement" {
		t.Fatalf("replacement overwritten: %q", got)
	}
}
