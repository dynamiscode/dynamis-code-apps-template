package identity

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
)

func TestWorkspaceCreatorAllowanceCountsCreatedWorkspacesAndFailsClosed(t *testing.T) {
	service, db := newTestService(t)
	var logs bytes.Buffer
	service.logger = slog.New(slog.NewTextHandler(&logs, nil))
	ctx := context.Background()
	owner := bootstrapOwner(t, service)
	actor := Principal{UserID: owner.UserID, AuthMethod: "session"}
	if _, err := db.Exec(`INSERT INTO workspace_creation_allowances (user_id, workspace_limit) VALUES (?, ?)`, owner.UserID, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CreateWorkspace(ctx, actor, WorkspaceCreateInput{Name: "Second"}, AuditContext{}); err != nil {
		t.Fatalf("create within allowance: %v", err)
	}
	_, err := service.CreateWorkspace(ctx, actor, WorkspaceCreateInput{Name: "Third"}, AuditContext{})
	var allowance *WorkspaceCreatorAllowanceError
	if !errors.Is(err, ErrWorkspaceCreatorAllowance) || !errors.As(err, &allowance) || allowance.Count != 2 || allowance.Limit != 2 {
		t.Fatalf("creation allowance error = %#v: %v", allowance, err)
	}
	if _, err := db.Exec(`UPDATE workspace_creation_allowances SET workspace_limit = 10 WHERE user_id = ?`, owner.UserID); err != nil {
		t.Fatal(err)
	}
	insertWorkspace(t, service, db, "Unattributed legacy workspace")
	if _, err := service.CreateWorkspace(ctx, actor, WorkspaceCreateInput{Name: "Unknown usage"}, AuditContext{}); err == nil {
		t.Fatal("finite allowance allowed creation with unverifiable legacy attribution")
	}
	var auditCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE event_type = 'workspace.capacity.uncertain' AND workspace_id IS NULL`).Scan(&auditCount); err != nil || auditCount != 1 {
		t.Fatalf("missing attribution uncertainty audit: count=%d error=%v", auditCount, err)
	}
	if !strings.Contains(logs.String(), "workspace capacity accounting uncertain") {
		t.Fatalf("missing attribution uncertainty alert: %s", logs.String())
	}
	if _, err := db.Exec(`DELETE FROM workspace_creation_allowances WHERE user_id = ?`, owner.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CreateWorkspace(ctx, actor, WorkspaceCreateInput{Name: "Unlimited"}, AuditContext{}); err != nil {
		t.Fatalf("unlimited creation with unattributed legacy workspace: %v", err)
	}
}
