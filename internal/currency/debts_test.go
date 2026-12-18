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

func TestDebtCurrencyProtectionSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testDebtCurrencyProtection(t, db, config.SQLite)
}

func TestDebtCurrencyProtectionPostgres(t *testing.T) {
	testDebtCurrencyProtection(t, testdb.Postgres(t), config.Postgres)
}

func testDebtCurrencyProtection(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "debt-currency@example.com", Password: "long-enough-password", WorkspaceName: "Currency"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	admin, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, "currencies:update")
	if err != nil {
		t.Fatal(err)
	}
	var user identity.UserID
	if err := db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES('debt-currency-editor@example.com','2024-01-01') RETURNING id`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	var member identity.MemberID
	if err := db.QueryRowContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,$3,'2024-01-01') RETURNING id`, owner.WorkspaceID, user, identity.Member).Scan(&member); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_roles(workspace_id,id,version,name,parents,grants) VALUES($1,'debt-currency-editor',1,'Currency editor','[]',$2)`, owner.WorkspaceID, `[{"Permission":"currencies:read"},{"Permission":"currencies:update"},{"Permission":"finance_accounts:read"}]`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_role_assignments(workspace_id,member_id,role_id) VALUES($1,$2,'debt-currency-editor')`, owner.WorkspaceID, member); err != nil {
		t.Fatal(err)
	}
	editor := identity.Principal{UserID: user, WorkspaceID: owner.WorkspaceID, AuthMethod: "test"}
	s := NewService(db, auth)
	all := []Currency{{Code: "USD", Decimals: 2, Default: true}, {Code: "EUR", Decimals: 2}, {Code: "GBP", Decimals: 2}}
	withoutEUR := []Currency{{Code: "USD", Decimals: 2, Default: true}, {Code: "GBP", Decimals: 2}}
	withoutGBP := []Currency{{Code: "USD", Decimals: 2, Default: true}, {Code: "EUR", Decimals: 2}}
	if err := s.SetCurrencies(ctx, admin, owner.WorkspaceID, all); err != nil {
		t.Fatal(err)
	}
	var client int64
	if err := db.QueryRowContext(ctx, `INSERT INTO clients(workspace_id,created_by_user_id,display_name,version,created_at,updated_at) VALUES($1,$2,'Client',1,'2024-01-01','2024-01-01') RETURNING id`, owner.WorkspaceID, owner.UserID).Scan(&client); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO finance_debts(workspace_id,client_id,counterparty,direction,principal_minor,currency,start_on,operation_key,reason,created_by,created_at) VALUES($1,$2,'','owe',100,'EUR','2024-01-01','opening','evidence',$3,'2024-01-01')`, owner.WorkspaceID, client, owner.UserID); err != nil {
		t.Fatal(err)
	}
	if err := s.SetCurrencies(ctx, editor, owner.WorkspaceID, withoutEUR); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("hidden debt: %v", err)
	}
	if err := s.SetCurrencies(ctx, admin, owner.WorkspaceID, withoutEUR); !errors.Is(err, ErrInUse) {
		t.Fatalf("visible debt: %v", err)
	}
	if err := s.SetCurrencies(ctx, editor, owner.WorkspaceID, withoutGBP); err != nil {
		t.Fatalf("unrelated currency: %v", err)
	}
	if err := s.SetCurrencies(ctx, admin, owner.WorkspaceID, all); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO finance_accounts(workspace_id,name,currency,opening_amount_minor,opening_on,opening_reference,created_by,created_at,operation_key) VALUES($1,'Euro','EUR',0,'2024-01-01','evidence',$2,'2024-01-01','account')`, owner.WorkspaceID, owner.UserID); err != nil {
		t.Fatal(err)
	}
	if err := s.SetCurrencies(ctx, editor, owner.WorkspaceID, withoutEUR); !errors.Is(err, ErrInUse) {
		t.Fatalf("visible account independently blocks removal: %v", err)
	}
}
