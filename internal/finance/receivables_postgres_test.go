package finance

import (
	"context"
	"sync"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestPostgresConcurrentReceivableCreate(t *testing.T) {
	ctx := context.Background()
	db := testdb.Postgres(t)
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "receivable-pg@example.com", Password: "long-enough-password", WorkspaceName: "Finance"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	var client int64
	if err := db.QueryRowContext(ctx, `INSERT INTO clients(workspace_id,created_by_user_id,display_name,version,created_at,updated_at) VALUES($1,$2,'Client',1,'2024-01-01','2024-01-01') RETURNING id`, owner.WorkspaceID, owner.UserID).Scan(&client); err != nil {
		t.Fatal(err)
	}
	service := NewService(db, auth)
	input := ReceivableInput{ClientID: client, Amount: "12.34", Currency: "USD", Locale: "en", IssueOn: "2024-01-01", Reason: "Historical agreement", OperationKey: "same"}
	var results [2]Receivable
	var errs [2]error
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			results[i], errs[i] = service.CreateReceivable(ctx, actor, owner.WorkspaceID, input)
		}(i)
	}
	close(start)
	wg.Wait()
	if errs[0] != nil || errs[1] != nil || results[0].ID == 0 || results[0].ID != results[1].ID {
		t.Fatalf("concurrent create: %+v %v", results, errs)
	}
	var count int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance_receivables WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("receivables: %d %v", count, err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM transactions_entries WHERE workspace_id=$1`, owner.WorkspaceID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("cash entries: %d %v", count, err)
	}
}
