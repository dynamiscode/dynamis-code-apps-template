package finance

import (
	"context"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestProviderSettlementScopeSQLite(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testProviderSettlementScope(t, newReceiptFixture(t, db, config.SQLite))
}
func TestProviderSettlementScopePostgres(t *testing.T) {
	testProviderSettlementScope(t, newReceiptFixture(t, testdb.Postgres(t), config.Postgres))
}
func testProviderSettlementScope(t *testing.T, f receiptFixture) {
	t.Helper()
	ctx := context.Background()
	var user identity.UserID
	var member identity.MemberID
	if err := f.db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES('provider-scope@example.com','2020') RETURNING id`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if err := f.db.QueryRowContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,$3,'2020') RETURNING id`, f.workspace, user, identity.Member).Scan(&member); err != nil {
		t.Fatal(err)
	}
	admin, err := f.auth.Authorize(ctx, f.actor.UserID, f.workspace, identity.RolesCreate)
	if err != nil {
		t.Fatal(err)
	}
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "provider scoped", Grants: []identity.RoleGrant{
		{Permission: "finance_accounts:read"}, {Permission: "finance_accounts:update"}, {Permission: "currencies:read"}, {Permission: "payment_methods:read"}, {Permission: "members:read"}, {Permission: "transactions:read"},
		{Permission: "clients:read", Conditions: []identity.RoleCondition{identity.RoleConditionCreatedByCurrentMember}},
	}}}
	preview, err := f.auth.PreviewWorkspaceRoleChange(ctx, admin, change, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err = f.auth.ApplyWorkspaceRoleChange(ctx, admin, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	roles, err := f.auth.ListWorkspaceRoles(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	var role identity.WorkspaceRoleID
	for _, r := range roles {
		if r.Name == change.Draft.Name {
			role = r.ID
		}
	}
	if err = f.auth.SetMemberWorkspaceRoles(ctx, admin, member, []identity.WorkspaceRoleID{role}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	scoped := identity.Principal{UserID: user, WorkspaceID: f.workspace, AuthMethod: "test"}
	if _, _, err = f.service.Get(ctx, scoped, f.workspace, f.account.ID); err != nil {
		t.Fatalf("account before settlement: %v", err)
	}
	var visibleClient int64
	if err = f.db.QueryRowContext(ctx, `INSERT INTO clients(workspace_id,created_by_user_id,display_name,version,created_at,updated_at) VALUES($1,$2,'Visible',1,'2020','2020') RETURNING id`, f.workspace, user).Scan(&visibleClient); err != nil {
		t.Fatal(err)
	}
	visible, err := f.service.CreateReceivable(ctx, f.actor, f.workspace, ReceivableInput{ClientID: visibleClient, Amount: "10.00", Currency: "USD", Locale: "en", IssueOn: "2020-01-01", Reason: "Historical", OperationKey: "scope-visible"})
	if err != nil {
		t.Fatal(err)
	}
	inputs := []ProviderCollectionInput{
		{ReceivableID: visible.ID, Amount: "10.00", Currency: "USD", Locale: "en", CollectedOn: "2021-01-01", Provider: "manual", ProviderReference: "scope-visible", Reason: "Historical", OperationKey: "scope-visible-collection"},
		{ReceivableID: f.receivable.ID, Amount: "10.00", Currency: "USD", Locale: "en", CollectedOn: "2021-01-01", Provider: "manual", ProviderReference: "scope-hidden", Reason: "Historical", OperationKey: "scope-hidden-collection"},
	}
	var ids []int64
	for _, input := range inputs {
		c, e := f.service.IdentifyProviderCollection(ctx, f.actor, f.workspace, input)
		if e != nil {
			t.Fatal(e)
		}
		ids = append(ids, c.ID)
	}
	if _, err = f.service.GetProviderCollectionsByIDs(ctx, scoped, f.workspace, ids); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("mixed visibility collection review: %v", err)
	}
	if _, err = f.service.GetProviderCollection(ctx, scoped, f.workspace, ids[1]); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("hidden collection detail: %v", err)
	}
	deniedInput := ProviderSettlementInput{AccountID: f.account.ID, ExpectedRevision: f.account.Revision, CollectionIDs: ids[:1], SettledOn: "2021-01-02", Amount: "10.00", Currency: "USD", Locale: "en", Reference: "no-transaction-create", Reason: "Historical", OperationKey: "no-transaction-create"}
	if _, err = f.service.SettleProviderCollections(ctx, scoped, f.workspace, deniedInput); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("settlement without transaction create: %v", err)
	}
	change = identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "provider scoped writer", Grants: append(change.Draft.Grants, identity.RoleGrant{Permission: "transactions:create"})}}
	preview, err = f.auth.PreviewWorkspaceRoleChange(ctx, admin, change, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err = f.auth.ApplyWorkspaceRoleChange(ctx, admin, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	roles, err = f.auth.ListWorkspaceRoles(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range roles {
		if r.Name == change.Draft.Name {
			role = r.ID
		}
	}
	if err = f.auth.SetMemberWorkspaceRoles(ctx, admin, member, []identity.WorkspaceRoleID{role}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	input := ProviderSettlementInput{AccountID: f.account.ID, ExpectedRevision: f.account.Revision, CollectionIDs: ids, SettledOn: "2021-01-02", Amount: "20.00", Currency: "USD", Locale: "en", Reference: "scope-deposit", Reason: "Historical", OperationKey: "scope-deposit"}
	if _, err = f.service.SettleProviderCollections(ctx, scoped, f.workspace, input); err == nil {
		t.Fatal("mixed visibility settlement allowed")
	}
	settlement, err := f.service.SettleProviderCollections(ctx, f.actor, f.workspace, input)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = f.service.Get(ctx, scoped, f.workspace, f.account.ID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("account with hidden collection: %v", err)
	}
	if _, _, err = f.service.GetProviderSettlement(ctx, scoped, f.workspace, settlement.ID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("settlement with hidden collection: %v", err)
	}
	if _, _, err = f.service.GetProviderSettlement(ctx, f.actor, f.workspace, settlement.ID); err != nil {
		t.Fatalf("owner settlement: %v", err)
	}
	other, err := f.auth.CreateWorkspace(ctx, admin, identity.WorkspaceCreateInput{Name: "Other scope"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherActor, err := f.auth.Authorize(ctx, f.actor.UserID, other, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = f.service.GetProviderSettlement(ctx, otherActor, other, settlement.ID); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("cross-workspace settlement: %v", err)
	}
	if _, err = f.service.GetProviderCollectionsByIDs(ctx, otherActor, other, ids); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("cross-workspace collection: %v", err)
	}
	if _, err = f.service.GetProviderCollection(ctx, otherActor, other, ids[0]); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("cross-workspace collection detail: %v", err)
	}
	cross := inputs[0]
	cross.OperationKey = "cross-workspace"
	cross.ProviderReference = "cross-workspace"
	if _, err = f.service.IdentifyProviderCollection(ctx, otherActor, other, cross); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("cross-workspace receivable: %v", err)
	}
}
