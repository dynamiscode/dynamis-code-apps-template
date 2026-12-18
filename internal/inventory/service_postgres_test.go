package inventory

import (
	"context"
	"errors"
	"sync"
	"testing"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestPostgresConcurrentAdjustments(t *testing.T) {
	ctx := context.Background()
	db := testdb.Postgres(t)
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "inventory-pg@example.com", Password: "long-enough-password", WorkspaceName: "Inventory"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	var entry catalog.EntryID
	if err = db.QueryRowContext(ctx, `INSERT INTO catalog_entries(workspace_id,name) VALUES($1,'Item') RETURNING id`, owner.WorkspaceID).Scan(&entry); err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	testSharedStockBehavior(t, db, auth, actor)
	if _, err = s.Enable(ctx, actor, owner.WorkspaceID, entry, EnableInput{Unit: "pieces", Quantity: 4, EffectiveOn: "2020-01-01", OperationKey: "opening"}); err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for _, key := range []string{"first", "second"} {
		wg.Add(1)
		go func(key string) {
			defer wg.Done()
			<-start
			_, err := s.Adjust(ctx, actor, owner.WorkspaceID, entry, AdjustInput{Quantity: -3, EffectiveOn: "2020-02-01", Reason: "Count", OperationKey: key, ExpectedRevision: 1})
			results <- err
		}(key)
	}
	close(start)
	wg.Wait()
	close(results)
	ok, conflict := 0, 0
	for err := range results {
		if err == nil {
			ok++
		} else if errors.Is(err, ErrConflict) {
			conflict++
		} else {
			t.Fatalf("adjustment error: %v", err)
		}
	}
	if ok != 1 || conflict != 1 {
		t.Fatalf("outcomes %d %d", ok, conflict)
	}
	v, history, err := s.Get(ctx, actor, owner.WorkspaceID, entry)
	if err != nil || v.Quantity != 1 || len(history) != 2 {
		t.Fatalf("history: %+v %+v %v", v, history, err)
	}
}
