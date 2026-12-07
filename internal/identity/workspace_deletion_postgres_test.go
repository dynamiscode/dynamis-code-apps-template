package identity

import (
	"context"
	"errors"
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

func TestPostgresWorkspaceDeletionReviewDetectsChangedControlsAndConnections(t *testing.T) {
	ctx := context.Background()
	db := testdb.Postgres(t)
	s, err := NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	root, err := s.BootstrapFirstOwner(ctx, BootstrapInput{Email: "root@example.com", Password: "long-enough-password", WorkspaceName: "Root"}, AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var workspace, child WorkspaceID
	for _, target := range []struct {
		id   *WorkspaceID
		name string
	}{{&workspace, "Managed"}, {&child, "Child"}} {
		if err := s.queryRow(ctx, db, `INSERT INTO workspaces (name, locale, created_at) VALUES (?, ?, ?) RETURNING id`, target.name, "en", timestamp(s.now())).Scan(target.id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.exec(ctx, db, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`, workspace, root.UserID, Owner, timestamp(s.now())); err != nil {
		t.Fatal(err)
	}
	for _, edge := range [][2]WorkspaceID{{workspace, root.WorkspaceID}, {child, workspace}} {
		if _, err := s.exec(ctx, db, `INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, edge[0], edge[1], timestamp(s.now()), encodeManagementGrants(unrestrictedManagementGrants())); err != nil {
			t.Fatal(err)
		}
	}
	actor := mustAuthorize(t, s, root.UserID, workspace, WorkspaceDelete)
	preview, err := s.PreviewWorkspaceDeletion(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.exec(ctx, db, `INSERT INTO managed_workspace_limits (workspace_id, membership_limit) VALUES (?, 7)`, workspace); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteWorkspace(ctx, actor, preview.ConsequenceToken, AuditContext{}); !errors.Is(err, ErrWorkspaceDeletionChanged) {
		t.Fatalf("changed limit: %v", err)
	}
	preview, err = s.PreviewWorkspaceDeletion(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.exec(ctx, db, `INSERT INTO managed_email_connections (workspace_id, managing_workspace_id, provider, sender_address, sender_name, host, port, username, encrypted_password, secret_key_version, encrypted_account_token, account_secret_key_version, sender_domain_status, source_updated_at, updated_at) VALUES (?, ?, 'smtp', 'sender@example.com', '', 'localhost', 25, '', 'secret-ciphertext', 1, '', 0, '', ?, ?)`, child, workspace, timestamp(s.now()), timestamp(s.now())); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteWorkspace(ctx, actor, preview.ConsequenceToken, AuditContext{}); !errors.Is(err, ErrWorkspaceDeletionChanged) {
		t.Fatalf("changed connection: %v", err)
	}
}
