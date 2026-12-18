package finance

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestSupplierAuthorizationAndExport(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testSupplierAuthorizationAndExport(t, db, config.SQLite)
}

func TestSupplierAuthorizationAndExportPostgres(t *testing.T) {
	testSupplierAuthorizationAndExport(t, testdb.Postgres(t), config.Postgres)
}

func testSupplierAuthorizationAndExport(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "supplier-auth@example.com", Password: "long-enough-password", WorkspaceName: "Finance"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	admin, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.RolesCreate)
	if err != nil {
		t.Fatal(err)
	}
	actor := func(name string, grants []identity.RoleGrant) identity.Principal {
		t.Helper()
		now := time.Now().UTC().Format(time.RFC3339Nano)
		var user identity.UserID
		var member identity.MemberID
		if err := db.QueryRowContext(ctx, `INSERT INTO users (email,created_at) VALUES ($1,$2) RETURNING id`, name+"@example.com", now).Scan(&user); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRowContext(ctx, `INSERT INTO workspace_members (workspace_id,user_id,role,created_at) VALUES ($1,$2,$3,$4) RETURNING id`, owner.WorkspaceID, user, identity.Member, now).Scan(&member); err != nil {
			t.Fatal(err)
		}
		change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: name, Grants: grants}}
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
		var id identity.WorkspaceRoleID
		for _, role := range roles {
			if role.Name == name {
				id = role.ID
			}
		}
		if id == "" {
			t.Fatal("missing role")
		}
		if err := auth.SetMemberWorkspaceRoles(ctx, admin, member, []identity.WorkspaceRoleID{id}, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
		return identity.Principal{UserID: user, WorkspaceID: owner.WorkspaceID, AuthMethod: "test"}
	}
	reader := actor("supplier-reader", []identity.RoleGrant{{Permission: "suppliers:read"}})
	writer := actor("supplier-writer", []identity.RoleGrant{{Permission: "suppliers:create"}, {Permission: "suppliers:update"}})
	restricted := actor("supplier-restricted", []identity.RoleGrant{{Permission: "suppliers:read"}, {Permission: "suppliers:update"}, {Permission: "clients:read", Conditions: []identity.RoleCondition{identity.RoleConditionCreatedByCurrentMember}}})
	accountReader := actor("supplier-account", []identity.RoleGrant{{Permission: "finance_accounts:read"}, {Permission: "currencies:read"}, {Permission: "members:read"}})
	service := NewService(db, auth)
	input := SupplierInput{Name: "Supplier"}
	if _, err := service.CreateSupplier(ctx, reader, owner.WorkspaceID, input); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("reader create: %v", err)
	}
	if result, err := service.CreateSupplier(ctx, writer, owner.WorkspaceID, input); err != nil || result.ID != 0 {
		t.Fatalf("write-only result: %+v %v", result, err)
	}
	values, err := service.ListSuppliers(ctx, reader, owner.WorkspaceID, false)
	if err != nil || len(values) != 1 {
		t.Fatalf("reader list: %+v %v", values, err)
	}
	if err := service.UpdateSupplier(ctx, reader, owner.WorkspaceID, values[0].ID, values[0].Revision, input, true); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("reader update: %v", err)
	}
	var clientID clients.ClientID
	if err := db.QueryRowContext(ctx, `INSERT INTO clients (workspace_id,created_by_user_id,display_name,version,created_at,updated_at) VALUES ($1,$2,'Hidden',1,'2020','2020') RETURNING id`, owner.WorkspaceID, owner.UserID).Scan(&clientID); err != nil {
		t.Fatal(err)
	}
	if err := service.LinkSupplierClient(ctx, restricted, owner.WorkspaceID, values[0].ID, values[0].Revision, clientID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("hidden link: %v", err)
	}
	if err := service.LinkSupplierClient(ctx, admin, owner.WorkspaceID, values[0].ID, values[0].Revision, clientID); err != nil {
		t.Fatal(err)
	}
	_, links, err := service.GetSupplier(ctx, restricted, owner.WorkspaceID, values[0].ID)
	if err != nil || len(links) != 0 {
		t.Fatalf("hidden detail: %+v %v", links, err)
	}
	for _, tc := range []struct {
		actor     identity.Principal
		suppliers bool
	}{{reader, true}, {accountReader, false}, {writer, false}} {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		section, _, err := service.ExportSection(ctx, tx, tc.actor, owner.WorkspaceID, 100)
		tx.Rollback()
		if err != nil {
			t.Fatal(err)
		}
		_, ok := section["suppliers"]
		if ok != tc.suppliers {
			t.Fatalf("supplier export: %#v", section)
		}
		if ok && len(section["supplierClientLinks"].([]supplierExportLink)) != 0 {
			t.Fatalf("hidden link exported: %#v", section)
		}
	}
}
