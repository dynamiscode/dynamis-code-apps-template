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
	for _, limit := range []int{0, -1} {
		if _, _, err := NewService(db, config.SQLite, auth, nil, 0, 0, 0, "").ExportSection(ctx, tx, actor, owner.WorkspaceID, limit); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("limit %d: %v", limit, err)
		}
	}
}

func TestExportSectionRedactsOtherOwnersWithoutMemberAccess(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "export-owner@example.com", Password: "long-enough-password", WorkspaceName: "Files"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	ownerActor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	var viewerID identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email, password_hash, created_at) VALUES ('export-viewer@example.com', NULL, '2026-01-01') RETURNING id`).Scan(&viewerID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, 'file-viewer', 1, 'File viewer', '[]', '[{"Permission":"files:read"}]')`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if err := auth.AddMember(ctx, ownerActor, viewerID, identity.Member, identity.AuditContext{}, "file-viewer"); err != nil {
		t.Fatal(err)
	}
	viewer, err := auth.Authorize(ctx, viewerID, owner.WorkspaceID, "files:read")
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct {
		key   string
		owner identity.UserID
	}{{"owner-file", owner.UserID}, {"viewer-file", viewerID}} {
		if _, err := db.Exec(`INSERT INTO files (workspace_id, owner_user_id, object_key, original_name, size, status, created_at, updated_at) VALUES (?, ?, ?, ?, 1, 'ready', '2026-01-01', '2026-01-01')`, owner.WorkspaceID, item.owner, item.key, item.key); err != nil {
			t.Fatal(err)
		}
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	service := NewService(db, config.SQLite, auth, nil, 0, 0, 0, "")
	if _, count, err := service.ExportSection(ctx, tx, viewer, owner.WorkspaceID, 1); err != nil || count != 1 {
		t.Fatalf("bounded export: count=%d err=%v", count, err)
	}
	section, count, err := service.ExportSection(ctx, tx, viewer, owner.WorkspaceID, 2)
	if err != nil || count != 2 {
		t.Fatalf("viewer export: count=%d err=%v", count, err)
	}
	exported := section["files"].([]exportFile)
	if exported[0].OwnerID != nil || exported[1].OwnerID == nil || *exported[1].OwnerID != viewerID {
		t.Fatalf("viewer owners: %#v", exported)
	}
	section, _, err = service.ExportSection(ctx, tx, ownerActor, owner.WorkspaceID, 2)
	if err != nil {
		t.Fatal(err)
	}
	exported = section["files"].([]exportFile)
	if exported[0].OwnerID == nil || *exported[0].OwnerID != owner.UserID || exported[1].OwnerID == nil || *exported[1].OwnerID != viewerID {
		t.Fatalf("owner owners: %#v", exported)
	}
	if _, err := tx.Exec(`UPDATE files SET status = 'pending' WHERE object_key = 'owner-file'`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`INSERT INTO file_version_lineage (file_id, root_id, version_number) SELECT child.id, root.id, 2 FROM files child, files root WHERE child.object_key = 'viewer-file' AND root.object_key = 'owner-file'`); err != nil {
		t.Fatal(err)
	}
	if _, _, err := service.ExportSection(ctx, tx, viewer, owner.WorkspaceID, 2); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("inaccessible root: %v", err)
	}
}
