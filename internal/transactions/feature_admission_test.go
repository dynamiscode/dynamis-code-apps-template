package transactions

import (
	"context"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func TestRestrictedTransactionsDenyAccessAndRetainData(t *testing.T) {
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "transactions-feature@example.com", Password: "long-enough-password", WorkspaceName: "Parent"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	parent, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	child, err := auth.CreateWorkspace(ctx, parent, identity.WorkspaceCreateInput{Name: "Child"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, child, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, child, owner.WorkspaceID, "2026-01-01T00:00:00Z", `{"features":{"exercise":true,"delegate":true}}`); err != nil {
		t.Fatal(err)
	}
	s := NewService(db, auth)
	input := Input{Description: "Existing", Direction: "in", AmountMinor: 100, Currency: "USD", PaymentMethod: "cash"}
	entry, err := s.Create(ctx, actor, child, input)
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.SetManagedFeatureRestriction(ctx, parent, child, "transactions", true, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create(ctx, actor, child, input); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("create: %v", err)
	}
	if _, err := s.Update(ctx, actor, child, entry.ID, UpdateInput{ExpectedRevision: entry.Revision, Field: "note", Value: "Denied", Kind: "non_refund"}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("update: %v", err)
	}
	if _, err := s.Void(ctx, actor, child, entry.ID, "", "non_refund"); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("void: %v", err)
	}
	if _, err := s.SaveMethod(ctx, actor, child, "", "Denied", true); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("method: %v", err)
	}
	if _, err := s.ChangeCategory(ctx, actor, child, 0, "Denied", false); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("category: %v", err)
	}
	if _, err := s.List(ctx, actor, child, ListFilter{Page: 1}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("restricted read: %v", err)
	}
	if err := auth.SetManagedFeatureRestriction(ctx, parent, child, "transactions", false, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	entries, err := s.List(ctx, actor, child, ListFilter{Page: 1})
	if err != nil || len(entries) != 1 || entries[0].ID != entry.ID {
		t.Fatalf("read: %+v, %v", entries, err)
	}
}
