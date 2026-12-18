package finance

import (
	"context"
	"errors"
	"sync"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestPostgresConcurrentReceipts(t *testing.T) {
	testConcurrentReceipts(t, newReceiptFixture(t, testdb.Postgres(t), config.Postgres))
}

func TestSQLiteConcurrentReceipts(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	testConcurrentReceipts(t, newReceiptFixture(t, db, config.SQLite))
}

func testConcurrentReceipts(t *testing.T, f receiptFixture) {
	t.Helper()
	ctx := context.Background()
	var results [2]Receipt
	var errs [2]error
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			input := f.input()
			input.Amount = "70.00"
			input.Reference = []string{"race-a", "race-b"}[i]
			input.OperationKey = input.Reference
			<-start
			results[i], errs[i] = f.service.RecordReceipt(ctx, f.actor, f.workspace, input)
		}(i)
	}
	close(start)
	wg.Wait()
	if (errs[0] == nil) == (errs[1] == nil) {
		t.Fatalf("concurrent allocations: %+v %v", results, errs)
	}
	account, movements, err := f.service.Get(ctx, f.actor, f.workspace, f.account.ID)
	if err != nil || account.BalanceMinor != 17000 || len(movements) != 2 {
		t.Fatalf("concurrent account: %+v %+v %v", account, movements, err)
	}
	items, err := f.service.ListReceipts(ctx, f.actor, f.workspace, f.receivable.ID)
	if err != nil || len(items) != 1 || items[0].AmountMinor != 7000 {
		t.Fatalf("concurrent receipts: %+v %v", items, err)
	}
}

func TestReceiptHiddenRelatedAccess(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	f := newReceiptFixture(t, db, config.SQLite)
	var user identity.UserID
	var member identity.MemberID
	if err := db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES('receipt-scoped@example.com','2020') RETURNING id`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,$3,'2020') RETURNING id`, f.workspace, user, identity.Member).Scan(&member); err != nil {
		t.Fatal(err)
	}
	admin, err := f.auth.Authorize(ctx, f.actor.UserID, f.workspace, identity.RolesCreate)
	if err != nil {
		t.Fatal(err)
	}
	grants := []identity.RoleGrant{
		{Permission: "finance_accounts:read"}, {Permission: "finance_accounts:create"}, {Permission: "finance_accounts:update"},
		{Permission: "currencies:read"}, {Permission: "payment_methods:read"}, {Permission: "members:read"},
		{Permission: "transactions:read"}, {Permission: "transactions:create"},
		{Permission: "clients:read", Conditions: []identity.RoleCondition{identity.RoleConditionCreatedByCurrentMember}},
	}
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "receipt scoped", Grants: grants}}
	preview, err := f.auth.PreviewWorkspaceRoleChange(ctx, admin, change, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.auth.ApplyWorkspaceRoleChange(ctx, admin, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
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
	if err := f.auth.SetMemberWorkspaceRoles(ctx, admin, member, []identity.WorkspaceRoleID{role}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	actor := identity.Principal{UserID: user, WorkspaceID: f.workspace, AuthMethod: "test"}
	if _, err := db.ExecContext(ctx, `UPDATE clients SET created_by_user_id=$1 WHERE workspace_id=$2 AND id=$3`, user, f.workspace, f.client); err != nil {
		t.Fatal(err)
	}
	input := f.input()
	receipt, err := f.service.RecordReceipt(ctx, actor, f.workspace, input)
	if err != nil {
		t.Fatalf("visible receipt: %v", err)
	}
	if items, err := f.service.ListReceipts(ctx, actor, f.workspace, f.receivable.ID); err != nil || len(items) != 1 || items[0].ID != receipt.ID {
		t.Fatalf("visible history: %+v %v", items, err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE clients SET created_by_user_id=$1 WHERE workspace_id=$2 AND id=$3`, f.actor.UserID, f.workspace, f.client); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.ListReceipts(ctx, actor, f.workspace, f.receivable.ID); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("hidden receipt history: %v", err)
	}
	if _, err := f.service.RecordReceipt(ctx, actor, f.workspace, input); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("hidden receipt retry: %v", err)
	}
	input.OperationKey, input.Reference, input.ExpectedOutstandingMinor, input.ExpectedBalanceMinor, input.ExpectedRevision = "hidden-new", "hidden-new", "6000", "14000", "2"
	if _, err := f.service.RecordReceipt(ctx, actor, f.workspace, input); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("hidden receipt creation: %v", err)
	}
	correction := ReceiptCorrection{ReceiptID: receipt.ID, EffectiveOn: "2022-01-01", Reason: "Mistake", OperationKey: "hidden-correction", ExpectedOutstandingMinor: "6000", ExpectedBalanceMinor: "14000", ExpectedRevision: "2"}
	if _, err := f.service.CorrectReceipt(ctx, actor, f.workspace, correction); err == nil {
		t.Fatal("hidden receipt correction succeeded")
	}
	account, movements, err := f.service.Get(ctx, f.actor, f.workspace, f.account.ID)
	if err != nil || account.BalanceMinor != 14000 || len(movements) != 2 {
		t.Fatalf("hidden operations changed account: %+v %+v %v", account, movements, err)
	}
}
