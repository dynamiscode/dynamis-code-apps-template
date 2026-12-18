package inventory

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func TestStockHistoryAndConflicts(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "stock@example.com", Password: "long-enough-password", WorkspaceName: "Stock"}, identity.AuditContext{})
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
	if _, _, err = s.Get(ctx, actor, owner.WorkspaceID, entry); !errors.Is(err, ErrNotTracked) {
		t.Fatalf("untracked: %v", err)
	}
	threshold := int64(2)
	input := EnableInput{Unit: "pieces", Quantity: 5, Threshold: &threshold, EffectiveOn: "2020-01-01", OperationKey: "opening"}
	invalid := input
	invalid.Unit = " \t "
	if _, err = s.Enable(ctx, actor, owner.WorkspaceID, entry, invalid); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid unit: %v", err)
	}
	opening, err := s.Enable(ctx, actor, owner.WorkspaceID, entry, input)
	if err != nil || opening.Quantity != 5 {
		t.Fatalf("opening: %+v %v", opening, err)
	}
	if replay, err := s.Enable(ctx, actor, owner.WorkspaceID, entry, input); err != nil || replay.Quantity != 5 {
		t.Fatalf("opening retry: %+v %v", replay, err)
	}
	bad := input
	bad.Quantity = 6
	if _, err = s.Enable(ctx, actor, owner.WorkspaceID, entry, bad); !errors.Is(err, ErrConflict) {
		t.Fatalf("mismatched retry: %v", err)
	}
	adjust := AdjustInput{Quantity: -3, EffectiveOn: "2020-02-01", Reason: "Count", OperationKey: "count", ExpectedRevision: 1}
	updated, err := s.Adjust(ctx, actor, owner.WorkspaceID, entry, adjust)
	if err != nil || updated.Quantity != 2 {
		t.Fatalf("adjust: %+v %v", updated, err)
	}
	if retry, err := s.Adjust(ctx, actor, owner.WorkspaceID, entry, adjust); err != nil || retry.Quantity != 2 || retry.Revision != 2 {
		t.Fatalf("retry: %+v %v", retry, err)
	}
	badAdjust := AdjustInput{Quantity: -3, EffectiveOn: "2020-01-15", Reason: "Backdated", OperationKey: "negative", ExpectedRevision: 2}
	if _, err = s.Adjust(ctx, actor, owner.WorkspaceID, entry, badAdjust); !errors.Is(err, ErrConflict) {
		t.Fatalf("negative historical balance: %v", err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, key := range []string{"race-one", "race-two"} {
		wg.Add(1)
		go func(key string) {
			defer wg.Done()
			_, err := s.Adjust(ctx, actor, owner.WorkspaceID, entry, AdjustInput{Quantity: -2, EffectiveOn: "2020-03-01", Reason: "Count", OperationKey: key, ExpectedRevision: 2})
			results <- err
		}(key)
	}
	wg.Wait()
	close(results)
	ok, conflicts := 0, 0
	for err := range results {
		if err == nil {
			ok++
		} else if errors.Is(err, ErrConflict) {
			conflicts++
		} else {
			t.Fatalf("concurrent adjustment: %v", err)
		}
	}
	if ok != 1 || conflicts != 1 {
		t.Fatalf("concurrent outcomes %d %d", ok, conflicts)
	}
	got, history, err := s.Get(ctx, actor, owner.WorkspaceID, entry)
	if err != nil || got.Quantity != 0 || len(history) != 3 {
		t.Fatalf("history: %+v %+v %v", got, history, err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var readerID identity.UserID
	var memberID identity.MemberID
	if err = db.QueryRowContext(ctx, `INSERT INTO users(email,created_at) VALUES($1,$2) RETURNING id`, "stock-reader@example.com", now).Scan(&readerID); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, `INSERT INTO workspace_members(workspace_id,user_id,role,created_at) VALUES($1,$2,$3,$4) RETURNING id`, owner.WorkspaceID, readerID, identity.Member, now).Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO workspace_roles(workspace_id,id,version,name,parents,grants) VALUES($1,'stock-reader',1,'Stock reader','[]',$2)`, owner.WorkspaceID, `[{"Permission":"inventory:read"},{"Permission":"catalog_entries:read"}]`); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, `INSERT INTO workspace_role_assignments(workspace_id,member_id,role_id) VALUES($1,$2,'stock-reader')`, owner.WorkspaceID, memberID); err != nil {
		t.Fatal(err)
	}
	reader := identity.Principal{UserID: readerID, WorkspaceID: owner.WorkspaceID, AuthMethod: "test"}
	if _, _, err = s.Get(ctx, reader, owner.WorkspaceID, entry); err != nil {
		t.Fatalf("reader detail: %v", err)
	}
	if _, err = s.Adjust(ctx, reader, owner.WorkspaceID, entry, AdjustInput{Quantity: 1, EffectiveOn: "2020-03-01", Reason: "Count", OperationKey: "reader", ExpectedRevision: 3}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("reader mutation: %v", err)
	}
	if _, err = s.Enable(ctx, reader, owner.WorkspaceID, entry, input); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("reader enable: %v", err)
	}
	if _, _, err = s.Get(ctx, actor, owner.WorkspaceID, entry+10000); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("missing entry: %v", err)
	}
	other, err := auth.CreateWorkspace(ctx, actor, identity.WorkspaceCreateInput{Name: "Other"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherActor, err := auth.Authorize(ctx, owner.UserID, other, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.Get(ctx, otherActor, other, entry); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("cross workspace: %v", err)
	}
	if _, err = s.Adjust(ctx, otherActor, other, entry, AdjustInput{Quantity: 1, EffectiveOn: "2020-03-01", Reason: "Count", OperationKey: "foreign", ExpectedRevision: 1}); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("foreign adjustment: %v", err)
	}
	if _, err = db.ExecContext(ctx, `DELETE FROM catalog_entries WHERE id=$1`, entry); err == nil {
		t.Fatal("deleted catalog item with history")
	}
}

func testSharedStockBehavior(t *testing.T, db *sql.DB, auth *identity.Service, owner identity.Principal) {
	t.Helper()
	ctx := context.Background()
	workspace, err := auth.CreateWorkspace(ctx, owner, identity.WorkspaceCreateInput{Name: "Inventory behavior"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, workspace, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	var entry catalog.EntryID
	if err := db.QueryRowContext(ctx, `INSERT INTO catalog_entries(workspace_id,name) VALUES($1,'Archived stock') RETURNING id`, workspace).Scan(&entry); err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	opening := EnableInput{Unit: "units", Quantity: 2, EffectiveOn: "2020-01-01", OperationKey: "shared-opening"}
	bad := opening
	bad.Quantity = -1
	if _, err := s.Enable(ctx, actor, workspace, entry, bad); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("negative opening: %v", err)
	}
	if _, err := s.Enable(ctx, actor, workspace, entry, opening); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Get(ctx, owner, owner.WorkspaceID, entry); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("cross-workspace read: %v", err)
	}
	type outcome struct {
		input  AdjustInput
		result Stock
		err    error
	}
	results := make(chan outcome, 2)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for _, key := range []string{"shared-one", "shared-two"} {
		wg.Add(1)
		go func(key string) {
			defer wg.Done()
			<-start
			input := AdjustInput{Quantity: 1, EffectiveOn: "2020-02-01", Reason: "Count", OperationKey: key, ExpectedRevision: 1}
			result, err := s.Adjust(ctx, actor, workspace, entry, input)
			results <- outcome{input, result, err}
		}(key)
	}
	close(start)
	wg.Wait()
	close(results)
	var success, stale outcome
	successes, conflicts := 0, 0
	for v := range results {
		if v.err == nil {
			success = v
			successes++
		} else if errors.Is(v.err, ErrConflict) {
			stale = v
			conflicts++
		} else {
			t.Fatalf("concurrent adjustment: %v", v.err)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("concurrent outcomes %d %d", successes, conflicts)
	}
	if replay, err := s.Adjust(ctx, actor, workspace, entry, success.input); err != nil || replay != success.result {
		t.Fatalf("idempotent retry: %+v %v", replay, err)
	}
	mismatch := success.input
	mismatch.Reason = "Changed"
	if _, err := s.Adjust(ctx, actor, workspace, entry, mismatch); !errors.Is(err, ErrConflict) {
		t.Fatalf("mismatched retry: %v", err)
	}
	stale.input.ExpectedRevision = success.result.Revision
	if v, err := s.Adjust(ctx, actor, workspace, entry, stale.input); err != nil || v.Quantity != 4 {
		t.Fatalf("reviewed retry: %+v %v", v, err)
	}
	invalid := AdjustInput{Quantity: -5, EffectiveOn: "2020-02-02", Reason: "Invalid", OperationKey: "shared-invalid", ExpectedRevision: 3}
	if _, err := s.Adjust(ctx, actor, workspace, entry, invalid); !errors.Is(err, ErrConflict) {
		t.Fatalf("negative stock: %v", err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE catalog_entries SET archived_at=$1 WHERE workspace_id=$2 AND id=$3`, "2020-03-01", workspace, entry); err != nil {
		t.Fatal(err)
	}
	stock, history, err := s.Get(ctx, actor, workspace, entry)
	if err != nil || stock.Quantity != 4 || len(history) != 3 {
		t.Fatalf("archived history: %+v %+v %v", stock, history, err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	section, count, err := s.ExportSection(ctx, tx, actor, workspace, 2)
	if err != nil || section != nil || count != 2 {
		t.Fatalf("bounded export: %v %d %v", section, count, err)
	}
	section, count, err = s.ExportSection(ctx, tx, actor, workspace, 5)
	if err != nil || count != 4 || len(section) == 0 {
		t.Fatalf("archived export: %v %d %v", section, count, err)
	}
}
