package finance

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestReceivableScopedAccess(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testReceivableScopedAccess(t, db, config.SQLite)
}

func TestPostgresReceivableScopedAccess(t *testing.T) {
	testReceivableScopedAccess(t, testdb.Postgres(t), config.Postgres)
}

func testReceivableScopedAccess(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "receivable-scope@example.com", Password: "long-enough-password", WorkspaceName: "Scoped"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	admin, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.RolesCreate)
	if err != nil {
		t.Fatal(err)
	}
	var user identity.UserID
	var member identity.MemberID
	if err := db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES('receivable-scoped@example.com','2020') RETURNING id`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,$3,'2020') RETURNING id`, owner.WorkspaceID, user, identity.Member).Scan(&member); err != nil {
		t.Fatal(err)
	}
	grants := []identity.RoleGrant{
		{Permission: "finance_accounts:read"}, {Permission: "finance_accounts:create"}, {Permission: "currencies:read"}, {Permission: "members:read"},
		{Permission: "clients:read", Conditions: []identity.RoleCondition{identity.RoleConditionCreatedByCurrentMember}},
		{Permission: "engagements:read", Conditions: []identity.RoleCondition{identity.RoleConditionAssignedToCurrentMember}},
	}
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "receivable scoped", Grants: grants}}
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
	var role identity.WorkspaceRoleID
	for _, r := range roles {
		if r.Name == change.Draft.Name {
			role = r.ID
		}
	}
	if err := auth.SetMemberWorkspaceRoles(ctx, admin, member, []identity.WorkspaceRoleID{role}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	actor := identity.Principal{UserID: user, WorkspaceID: owner.WorkspaceID, AuthMethod: "test"}
	service := NewService(db, auth)
	var ownClient, foreignClient, stage, ownEngagement, foreignEngagement int64
	for _, v := range []struct {
		creator identity.UserID
		id      *int64
	}{{user, &ownClient}, {owner.UserID, &foreignClient}} {
		if err := db.QueryRowContext(ctx, `INSERT INTO clients(workspace_id,created_by_user_id,display_name,version,created_at,updated_at) VALUES($1,$2,'Client',1,'2020','2020') RETURNING id`, owner.WorkspaceID, v.creator).Scan(v.id); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.QueryRowContext(ctx, `INSERT INTO engagement_stages(workspace_id,name,kind,position) VALUES($1,'Stage','open',9999) RETURNING id`, owner.WorkspaceID).Scan(&stage); err != nil {
		t.Fatal(err)
	}
	for _, v := range []struct {
		assignee identity.UserID
		id       *int64
	}{{user, &ownEngagement}, {owner.UserID, &foreignEngagement}} {
		if err := db.QueryRowContext(ctx, `INSERT INTO engagements(workspace_id,client_id,stage_id,assignee_id) VALUES($1,$2,$3,$4) RETURNING id`, owner.WorkspaceID, ownClient, stage, v.assignee).Scan(v.id); err != nil {
			t.Fatal(err)
		}
	}
	input := ReceivableInput{ClientID: ownClient, Amount: "1.00", Currency: "USD", Locale: "en", IssueOn: "2024-01-01", Reason: "Historical", OperationKey: "scope-own"}
	own, err := service.CreateReceivable(ctx, actor, owner.WorkspaceID, input)
	if err != nil {
		t.Fatal(err)
	}
	withEngagement := input
	withEngagement.OperationKey, withEngagement.EngagementID = "scope-engagement", &ownEngagement
	engaged, err := service.CreateReceivable(ctx, actor, owner.WorkspaceID, withEngagement)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []ReceivableInput{{ClientID: foreignClient, Amount: input.Amount, Currency: input.Currency, Locale: input.Locale, IssueOn: input.IssueOn, Reason: input.Reason, OperationKey: "scope-foreign-client"}, {ClientID: ownClient, EngagementID: &foreignEngagement, Amount: input.Amount, Currency: input.Currency, Locale: input.Locale, IssueOn: input.IssueOn, Reason: input.Reason, OperationKey: "scope-foreign-engagement"}} {
		if _, err := service.CreateReceivable(ctx, actor, owner.WorkspaceID, bad); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("hidden related record: %v", err)
		}
		if _, err := service.CreateReceivable(ctx, admin, owner.WorkspaceID, bad); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 52 {
		v := input
		v.OperationKey = fmt.Sprintf("scope-page-%d", i)
		if _, err := service.CreateReceivable(ctx, actor, owner.WorkspaceID, v); err != nil {
			t.Fatal(err)
		}
	}
	first, err := service.ListReceivables(ctx, actor, owner.WorkspaceID, "", 1)
	if err != nil || len(first) != 51 {
		t.Fatalf("first page: %d %v", len(first), err)
	}
	second, err := service.ListReceivables(ctx, actor, owner.WorkspaceID, "", 2)
	if err != nil || len(second) != 4 {
		t.Fatalf("second page: %d %v", len(second), err)
	}
	for _, r := range append(first, second...) {
		if r.ClientID != ownClient || r.EngagementID != nil && *r.EngagementID != ownEngagement {
			t.Fatalf("hidden receivable exposed: %+v", r)
		}
	}
	change = identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "receivable without engagement", Grants: grants[:len(grants)-1]}}
	preview, err = auth.PreviewWorkspaceRoleChange(ctx, admin, change, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.ApplyWorkspaceRoleChange(ctx, admin, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	roles, err = auth.ListWorkspaceRoles(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range roles {
		if r.Name == change.Draft.Name {
			role = r.ID
		}
	}
	if err := auth.SetMemberWorkspaceRoles(ctx, admin, member, []identity.WorkspaceRoleID{role}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := service.GetReceivable(ctx, actor, owner.WorkspaceID, own.ID, ""); err != nil {
		t.Fatalf("no-engagement detail: %v", err)
	}
	if _, _, err := service.GetReceivable(ctx, actor, owner.WorkspaceID, engaged.ID, ""); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("hidden engagement detail: %v", err)
	}
	second, err = service.ListReceivables(ctx, actor, owner.WorkspaceID, "", 2)
	if err != nil || len(second) != 3 {
		t.Fatalf("no-engagement page: %d %v", len(second), err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	sections, count, err := service.exportAccounts(ctx, tx, actor, owner.WorkspaceID, 107)
	if err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if count != 106 || len(sections["financeReceivables"].([]Receivable)) != 53 {
		t.Fatalf("scoped export: count=%d sections=%v", count, sections)
	}
	if _, err := db.ExecContext(ctx, `UPDATE clients SET created_by_user_id=$1 WHERE id=$2 AND workspace_id=$3`, owner.UserID, ownClient, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := service.GetReceivable(ctx, actor, owner.WorkspaceID, own.ID, ""); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("revoked detail: %v", err)
	}
	if _, err := service.CreateReceivable(ctx, actor, owner.WorkspaceID, input); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("revoked retry: %v", err)
	}
}
