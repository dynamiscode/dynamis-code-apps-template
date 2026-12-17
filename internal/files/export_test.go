package files

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestExportSectionContainsOnlyReadyMetadata(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "export-files@example.com", Password: "long-enough-password", WorkspaceName: "Files"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, "files:read")
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct{ key, status string }{{"private-object-key", "ready"}, {"pending-object-key", "pending"}} {
		_, err := db.ExecContext(ctx, `INSERT INTO files (workspace_id, owner_user_id, object_key, original_name, size, status, created_at, updated_at) VALUES (?, ?, ?, 'document.txt', 12, ?, '2026-01-01', '2026-01-01')`, owner.WorkspaceID, owner.UserID, item.key, item.status)
		if err != nil {
			t.Fatal(err)
		}
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	section, count, err := NewService(db, config.SQLite, auth, nil, 0, 0, 0, "").ExportSection(ctx, tx, actor, owner.WorkspaceID, 2)
	if err != nil || count != 1 {
		t.Fatalf("export: count=%d err=%v", count, err)
	}
	data, err := json.Marshal(section)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "document.txt") || strings.Contains(string(data), "object-key") || strings.Contains(string(data), "pending") {
		t.Fatalf("unexpected export: %s", data)
	}
	_, _, err = NewService(db, config.SQLite, auth, nil, 0, 0, 0, "").ExportSection(ctx, tx, actor, identity.WorkspaceID(999999), 2)
	if !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("cross-workspace export: %v", err)
	}
}
