package identity

import (
	"context"
	"testing"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestPostgresCreatorEvidence(t *testing.T) {
	ctx := context.Background()
	db := testdb.Postgres(t)
	s, err := NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := s.BootstrapFirstOwner(ctx, BootstrapInput{Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Owner"}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var workspace WorkspaceID
	if err := s.queryRow(ctx, db, `INSERT INTO workspaces (name, locale, created_at) VALUES (?, ?, ?) RETURNING id`, "Legacy", "en", timestamp(s.now())).Scan(&workspace); err != nil {
		t.Fatal(err)
	}
	actor := Principal{UserID: owner.UserID, AuthMethod: "session"}
	if err := s.AttestWorkspaceCreator(ctx, actor, workspace, owner.UserID, "Archive 42", true, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := s.queryRow(ctx, db, `SELECT COUNT(*) FROM workspace_creator_evidence WHERE workspace_id = ? AND creator_user_id = ? AND reference = ?`, workspace, owner.UserID, "Archive 42").Scan(&count); err != nil || count != 1 {
		t.Fatalf("evidence count %d: %v", count, err)
	}
}
