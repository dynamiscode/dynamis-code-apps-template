package currency

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestReceivableCurrencyProtectionSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testReceivableCurrencyProtection(t, db, config.SQLite)
}

func TestReceivableCurrencyProtectionPostgres(t *testing.T) {
	testReceivableCurrencyProtection(t, testdb.Postgres(t), config.Postgres)
}

func testReceivableCurrencyProtection(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "currency-receivables@example.com", Password: "long-enough-password", WorkspaceName: "Currency"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	admin, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, "currencies:update")
	if err != nil {
		t.Fatal(err)
	}
	var user identity.UserID
	if err := db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES ('currency-editor@example.com','2024-01-01') RETURNING id`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	var member identity.MemberID
	if err := db.QueryRowContext(ctx, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES ($1,$2,$3,'2024-01-01') RETURNING id`, owner.WorkspaceID, user, identity.Member).Scan(&member); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES ($1,'currency-editor',1,'Currency editor','[]',$2)`, owner.WorkspaceID, `[{"Permission":"currencies:read"},{"Permission":"currencies:update"},{"Permission":"finance_accounts:read"}]`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) VALUES ($1,$2,'currency-editor')`, owner.WorkspaceID, member); err != nil {
		t.Fatal(err)
	}
	editor := identity.Principal{UserID: user, WorkspaceID: owner.WorkspaceID, AuthMethod: "test"}
	service := NewService(db, auth)
	all := []Currency{{Code: "USD", Decimals: 2, Default: true}, {Code: "EUR", Decimals: 2}, {Code: "GBP", Decimals: 2}}
	withoutEUR := []Currency{{Code: "USD", Decimals: 2, Default: true}, {Code: "GBP", Decimals: 2}}
	if err := service.SetCurrencies(ctx, admin, owner.WorkspaceID, all); err != nil {
		t.Fatal(err)
	}
	if err := service.SetCurrencies(ctx, editor, owner.WorkspaceID, withoutEUR); err != nil {
		t.Fatalf("remove unused currency without related read: %v", err)
	}
	if err := service.SetCurrencies(ctx, admin, owner.WorkspaceID, all); err != nil {
		t.Fatal(err)
	}
	var client, receivable int64
	if err := db.QueryRowContext(ctx, `INSERT INTO clients(workspace_id,created_by_user_id,display_name,version,created_at,updated_at) VALUES($1,$2,'Client',1,'2024-01-01','2024-01-01') RETURNING id`, owner.WorkspaceID, owner.UserID).Scan(&client); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `INSERT INTO finance_receivables(workspace_id,client_id,amount_minor,currency,issue_on,canceled,created_by,created_at) VALUES($1,$2,100,'EUR','2024-01-01',TRUE,$3,'2024-01-01') RETURNING id`, owner.WorkspaceID, client, owner.UserID).Scan(&receivable); err != nil {
		t.Fatal(err)
	}
	if err := service.SetCurrencies(ctx, editor, owner.WorkspaceID, withoutEUR); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("hidden canceled reference: %v", err)
	}
	if err := service.SetCurrencies(ctx, admin, owner.WorkspaceID, withoutEUR); !errors.Is(err, ErrInUse) {
		t.Fatalf("visible canceled reference: %v", err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE finance_receivables SET currency='USD' WHERE workspace_id=$1 AND id=$2`, owner.WorkspaceID, receivable); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO finance_receivable_revisions(workspace_id,receivable_id,revision,amount_minor,currency,issue_on,due_on,canceled,reason,operation_key,created_by,created_at) VALUES($1,$2,1,100,'EUR','2024-01-01','',TRUE,'','history',$3,'2024-01-01')`, owner.WorkspaceID, receivable, owner.UserID); err != nil {
		t.Fatal(err)
	}
	if err := service.SetCurrencies(ctx, editor, owner.WorkspaceID, withoutEUR); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("hidden historical reference: %v", err)
	}
	if err := service.SetCurrencies(ctx, admin, owner.WorkspaceID, withoutEUR); !errors.Is(err, ErrInUse) {
		t.Fatalf("visible historical reference: %v", err)
	}
	withoutGBP := []Currency{{Code: "USD", Decimals: 2, Default: true}, {Code: "EUR", Decimals: 2}}
	if err := service.SetCurrencies(ctx, editor, owner.WorkspaceID, withoutGBP); err != nil {
		t.Fatalf("remove currency unrelated to hidden references: %v", err)
	}
}
