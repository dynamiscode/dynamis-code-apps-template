package files

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestRestrictedFilesDenyPendingContent(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "files-feature@example.com", Password: "long-enough-password", WorkspaceName: "Parent"}, identity.AuditContext{})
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
	store, err := newLocalStore(filepath.Join(t.TempDir(), "objects"))
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(db, config.SQLite, auth, store, 100, 100, 0, "")
	pending, err := s.Initiate(ctx, actor, child, InitiateInput{OriginalName: "pending.txt", Size: 5, ContentType: "text/plain"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.SetManagedFeatureRestriction(ctx, parent, child, "files", true, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Initiate(ctx, actor, child, InitiateInput{OriginalName: "denied.txt", Size: 5, ContentType: "text/plain"}, identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("initiate: %v", err)
	}
	if _, err := s.PutContent(ctx, actor, child, pending.ID, strings.NewReader("hello"), identity.AuditContext{}); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("put: %v", err)
	}
	if _, err := store.Head(ctx, s.storedObjectKey(pending)); !errors.Is(err, ErrObjectNotFound) {
		t.Fatalf("object after denied put: %v", err)
	}
}
