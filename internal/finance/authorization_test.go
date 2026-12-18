package finance

import (
	"context"
	"errors"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func TestAccountReadAndCreatePermissions(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "finance-roles@example.com", Password: "long-enough-password", WorkspaceName: "Finance"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	admin, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.RolesCreate)
	if err != nil {
		t.Fatal(err)
	}
	makeActor := func(email, roleName string, grants []identity.RoleGrant) identity.Principal {
		t.Helper()
		now := time.Now().UTC().Format(time.RFC3339Nano)
		var user identity.UserID
		if err := db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES ($1,$2) RETURNING id`, email, now).Scan(&user); err != nil {
			t.Fatal(err)
		}
		var member identity.MemberID
		if err := db.QueryRowContext(ctx, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES ($1,$2,$3,$4) RETURNING id`, owner.WorkspaceID, user, identity.Member, now).Scan(&member); err != nil {
			t.Fatal(err)
		}
		change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: roleName, Grants: grants}}
		preview, err := auth.PreviewWorkspaceRoleChange(ctx, admin, change, identity.RoleImpactQuery{})
		if err != nil {
			t.Fatal(err)
		}
		if err := auth.ApplyWorkspaceRoleChange(ctx, admin, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
		roles, err := auth.ListWorkspaceRoles(ctx, admin)
		if err != nil {
			t.Fatal(err)
		}
		var roleID identity.WorkspaceRoleID
		for _, role := range roles {
			if role.Name == roleName {
				roleID = role.ID
			}
		}
		if roleID == "" {
			t.Fatal("role not found")
		}
		if err := auth.SetMemberWorkspaceRoles(ctx, admin, member, []identity.WorkspaceRoleID{roleID}, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
		return identity.Principal{UserID: user, WorkspaceID: owner.WorkspaceID, AuthMethod: "test"}
	}
	reader := makeActor("finance-reader@example.com", "Finance reader", []identity.RoleGrant{{Permission: "finance_accounts:read"}})
	writer := makeActor("finance-writer@example.com", "Finance writer", []identity.RoleGrant{{Permission: "finance_accounts:create"}, {Permission: "currencies:read"}})
	currencyEditor := makeActor("currency-editor@example.com", "Currency editor", []identity.RoleGrant{{Permission: "currencies:read"}, {Permission: "currencies:update"}})
	service := NewService(db, auth)
	input := CreateInput{Name: "Cash", Currency: "USD", OpeningAmount: "1.00", Locale: "en", OpeningOn: "2020-01-01", OpeningReference: "Count", OperationKey: "writer-create"}
	if _, err := service.Create(ctx, reader, owner.WorkspaceID, input); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("reader create: %v", err)
	}
	created, err := service.Create(ctx, writer, owner.WorkspaceID, input)
	if err != nil || created.ID != 0 {
		t.Fatalf("write-only result: %+v %v", created, err)
	}
	if _, err := service.List(ctx, writer, owner.WorkspaceID, false, 1); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("writer read: %v", err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	section, count, err := service.ExportSection(ctx, tx, writer, owner.WorkspaceID, 100)
	if err != nil || len(section) != 0 || count != 0 {
		t.Fatalf("write-only export: %#v %d %v", section, count, err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	accounts, err := service.List(ctx, reader, owner.WorkspaceID, false, 1)
	if err != nil || len(accounts) != 1 || accounts[0].BalanceMinor != 100 {
		t.Fatalf("reader list: %+v %v", accounts, err)
	}
	if err := service.Update(ctx, reader, owner.WorkspaceID, accounts[0].ID, accounts[0].Revision, "Changed", false, "reader-update"); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("reader update: %v", err)
	}
	currencies := currency.NewService(db, auth)
	if err := currencies.SetCurrencies(ctx, admin, owner.WorkspaceID, []currency.Currency{{Code: "USD", Decimals: 2, Default: true}, {Code: "EUR", Decimals: 2}}); err != nil {
		t.Fatal(err)
	}
	if err := currencies.SetCurrencies(ctx, currencyEditor, owner.WorkspaceID, []currency.Currency{{Code: "USD", Decimals: 2, Default: true}}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("currency removal without finance read: %v", err)
	}
}
