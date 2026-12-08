package currency

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestCurrencyRevisionRaceSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: filepath.Join(t.TempDir(), "currency.db"), MaxOpenConns: 4, MaxIdleConns: 4})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(4)
	testCurrencyRevisionRace(t, db, config.SQLite)
}

func TestCurrencyRevisionRacePostgres(t *testing.T) {
	testCurrencyRevisionRace(t, testdb.Postgres(t), config.Postgres)
}

func testCurrencyRevisionRace(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "currency-race@example.com", Password: "long-enough-password", WorkspaceName: "Currency race"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, "currencies:update")
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, auth)
	snapshot, revision, err := service.ListCurrenciesSnapshot(ctx, actor, owner.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer legacy.Rollback()
	if _, err := legacy.ExecContext(ctx, `INSERT INTO workspace_currencies (workspace_id, code, decimals, is_default) VALUES ($1, 'EUR', 2, FALSE)`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	result := make(chan error, 1)
	go func() {
		close(started)
		result <- service.SetCurrenciesAtRevision(ctx, actor, owner.WorkspaceID, []Currency{{Code: "USD", Decimals: 2, Default: true}, {Code: "GBP", Decimals: 2}}, snapshot, revision)
	}()
	<-started
	if err := legacy.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := <-result; !errors.Is(err, ErrConflict) {
		t.Fatalf("stale guarded save: %v", err)
	}
	got, err := service.ListCurrencies(ctx, actor, owner.WorkspaceID)
	if err != nil || len(got) != 1 || got[0] != (Currency{Code: "EUR", Decimals: 2}) {
		t.Fatalf("legacy write lost: %+v, %v", got, err)
	}

	snapshot, revision, err = service.ListCurrenciesSnapshot(ctx, actor, owner.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	guard, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		t.Fatal(err)
	}
	defer guard.Rollback()
	var seen int64
	if err := guard.QueryRowContext(ctx, `SELECT currency_revision FROM workspaces WHERE id = $1`, owner.WorkspaceID).Scan(&seen); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE workspace_currencies SET decimals = 3 WHERE workspace_id = $1 AND code = 'EUR'`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := guard.ExecContext(ctx, `UPDATE workspaces SET locale = locale WHERE id = $1`, owner.WorkspaceID); err == nil {
		t.Fatal("stale serializable transaction acquired the workspace lock")
	}
	if err := guard.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err := service.SetCurrenciesAtRevision(ctx, actor, owner.WorkspaceID, snapshot, snapshot, revision); !errors.Is(err, ErrConflict) {
		t.Fatalf("legacy update did not invalidate snapshot: %v", err)
	}
	got, err = service.ListCurrencies(ctx, actor, owner.WorkspaceID)
	if err != nil || len(got) != 1 || got[0].Decimals != 3 {
		t.Fatalf("legacy update lost: %+v, %v", got, err)
	}
}
