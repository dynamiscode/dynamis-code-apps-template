package identity

import (
	"context"
	"sync"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestPostgresWorkspaceDeletionRacesCancellation(t *testing.T) {
	ctx := context.Background()
	db := testdb.Postgres(t)
	a, err := NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	root, err := a.BootstrapFirstOwner(ctx, BootstrapInput{Email: "root@example.com", Password: "long-enough-password", WorkspaceName: "Root"}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var workspace WorkspaceID
	if err := a.queryRow(ctx, db, `INSERT INTO workspaces (name, locale, created_at) VALUES (?, ?, ?) RETURNING id`, "Child", "en", timestamp(a.now())).Scan(&workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := a.exec(ctx, db, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`, workspace, root.UserID, Owner, timestamp(a.now())); err != nil {
		t.Fatal(err)
	}
	if _, err := a.exec(ctx, db, `INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, workspace, root.WorkspaceID, timestamp(a.now()), encodeManagementGrants(ManagementGrants{})); err != nil {
		t.Fatal(err)
	}
	actor := mustAuthorize(t, a, root.UserID, workspace, WorkspaceDelete)
	preview, err := a.PreviewWorkspaceDeletion(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.ScheduleWorkspaceDeletion(ctx, actor, a.now().Add(time.Hour), preview.ConsequenceToken, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.exec(ctx, db, `UPDATE managed_workspace_deletion_schedules SET scheduled_at = ? WHERE workspace_id = ?`, timestamp(a.now().Add(-time.Second)), workspace); err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	var wg sync.WaitGroup
	var executeErr, cancelErr error
	wg.Add(2)
	go func() { defer wg.Done(); <-start; executeErr = a.ProcessScheduledWorkspaceDeletions(ctx) }()
	go func() { defer wg.Done(); <-start; cancelErr = b.CancelWorkspaceDeletion(ctx, actor, AuditContext{}) }()
	close(start)
	wg.Wait()
	if executeErr != nil && cancelErr != nil {
		t.Fatalf("both transitions failed: execute=%v cancel=%v", executeErr, cancelErr)
	}
	var scheduled, deleted int
	if err := a.queryRow(ctx, db, `SELECT (SELECT COUNT(*) FROM managed_workspace_deletion_schedules WHERE workspace_id = ?), (SELECT COUNT(*) FROM managed_workspace_deletions WHERE workspace_id = ?)`, workspace, workspace).Scan(&scheduled, &deleted); err != nil {
		t.Fatal(err)
	}
	if scheduled != 0 || deleted > 1 {
		t.Fatalf("invalid result: scheduled=%d deleted=%d execute=%v cancel=%v", scheduled, deleted, executeErr, cancelErr)
	}
	if cancelErr == nil && deleted != 0 {
		t.Fatalf("successful cancellation followed by deletion")
	}
}
