package identity

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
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

func TestWorkspaceDeletionInvitationSnapshotsSQLite(t *testing.T) {
	for _, scheduled := range []bool{false, true} {
		t.Run(fmt.Sprint("scheduled=", scheduled), func(t *testing.T) {
			service, db := newTestService(t)
			testWorkspaceDeletionInvitationSnapshots(t, service, db, scheduled)
		})
	}
}

func TestWorkspaceDeletionInvitationSnapshotsPostgres(t *testing.T) {
	for _, scheduled := range []bool{false, true} {
		t.Run(fmt.Sprint("scheduled=", scheduled), func(t *testing.T) {
			db := testdb.Postgres(t)
			service, err := NewService(db, config.Postgres)
			if err != nil {
				t.Fatal(err)
			}
			testWorkspaceDeletionInvitationSnapshots(t, service, db, scheduled)
		})
	}
}

func testWorkspaceDeletionInvitationSnapshots(t *testing.T, s *Service, db *sql.DB, scheduled bool) {
	t.Helper()
	ctx := context.Background()
	root := bootstrapOwner(t, s)
	var workspace WorkspaceID
	if err := s.queryRow(ctx, db, `INSERT INTO workspaces (name, locale, created_at) VALUES (?, ?, ?) RETURNING id`, "Managed", "en", timestamp(s.now())).Scan(&workspace); err != nil {
		t.Fatal(err)
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := s.exec(ctx, db, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`, workspace, root.UserID, Owner, timestamp(s.now()))
	exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, workspace, root.WorkspaceID, timestamp(s.now()), encodeManagementGrants(ManagementGrants{}))
	exec(`INSERT INTO workspace_email_settings (workspace_id, sender_address, sender_name, host, port, username, encrypted_password, secret_key_version, created_at, updated_at) VALUES (?, 'sender@example.com', '', 'localhost', 25, '', 'source-ciphertext', 1, ?, ?)`, workspace, timestamp(s.now()), timestamp(s.now()))
	exec(`INSERT INTO managed_workspace_limits (workspace_id, membership_limit) VALUES (?, 7)`, workspace)
	var member int64
	if err := s.queryRow(ctx, db, `SELECT id FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, workspace, root.UserID).Scan(&member); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO management_preset_invitation_reviews (secret_hash, managing_workspace_id, actor_user_id, actor_member_id, actor_role_revision, email, controls, authority_snapshot, connection_snapshot, expires_at) VALUES ('review-hash', ?, ?, ?, 0, 'review@example.com', '{}', '{}', 'review-ciphertext', ?)`, workspace, root.UserID, member, timestamp(s.now().Add(time.Hour)))
	var pending int64
	for i, state := range []string{"pending", "expired", "accepted", "declined", "revoked", "other"} {
		manager := workspace
		if state == "other" {
			manager = root.WorkspaceID
		}
		expires := s.now().Add(time.Hour)
		if state == "expired" {
			expires = s.now().Add(-time.Hour)
		}
		var accepted, declined, revoked any
		switch state {
		case "accepted":
			accepted = timestamp(s.now())
		case "declined":
			declined = timestamp(s.now())
		case "revoked":
			revoked = timestamp(s.now())
		}
		var id int64
		err := s.queryRow(ctx, db, `INSERT INTO managed_workspace_invitations (managing_workspace_id, invited_by_user_id, email, secret_hash, created_at, expires_at, accepted_at, declined_at, revoked_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`, manager, root.UserID, fmt.Sprintf("invite%d@example.com", i), fmt.Sprintf("hash%d", i), timestamp(s.now()), timestamp(expires), accepted, declined, revoked).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		exec(`INSERT INTO management_preset_invitation_offers (invitation_id, controls, connection_snapshot) VALUES (?, '{}', ?)`, id, "offer-ciphertext-"+state)
		if state == "pending" {
			pending = id
		}
	}
	actor := mustAuthorize(t, s, root.UserID, workspace, WorkspaceDelete)
	preview, err := s.PreviewWorkspaceDeletion(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	if scheduled {
		if err := s.ScheduleWorkspaceDeletion(ctx, actor, s.now().Add(time.Hour), preview.ConsequenceToken, AuditContext{}); err != nil {
			t.Fatal(err)
		}
		exec(`UPDATE managed_workspace_deletion_schedules SET scheduled_at = ? WHERE workspace_id = ?`, timestamp(s.now().Add(-time.Second)), workspace)
	}
	exec(`CREATE TABLE snapshot_delete_guard (invitation_id BIGINT REFERENCES management_preset_invitation_offers(invitation_id))`)
	exec(`INSERT INTO snapshot_delete_guard (invitation_id) VALUES (?)`, pending)
	remove := func() error {
		if scheduled {
			return s.ProcessScheduledWorkspaceDeletions(ctx)
		}
		return s.DeleteWorkspace(ctx, actor, preview.ConsequenceToken, AuditContext{})
	}
	if err := remove(); err == nil || strings.Contains(err.Error(), "ciphertext") {
		t.Fatalf("guarded deletion error = %v", err)
	}
	var deleted, offers, reviews, revoked int
	if err := s.queryRow(ctx, db, `SELECT (SELECT COUNT(*) FROM managed_workspace_deletions WHERE workspace_id = ?), (SELECT COUNT(*) FROM management_preset_invitation_offers WHERE invitation_id = ?), (SELECT COUNT(*) FROM management_preset_invitation_reviews WHERE managing_workspace_id = ?), (SELECT COUNT(*) FROM managed_workspace_invitations WHERE id = ? AND revoked_at IS NOT NULL)`, workspace, pending, workspace, pending).Scan(&deleted, &offers, &reviews, &revoked); err != nil {
		t.Fatal(err)
	}
	if deleted != 0 || offers != 1 || reviews != 1 || revoked != 0 {
		t.Fatalf("failed deletion was not rolled back: deleted=%d offers=%d reviews=%d revoked=%d", deleted, offers, reviews, revoked)
	}
	exec(`DROP TABLE snapshot_delete_guard`)
	if err := remove(); err != nil {
		t.Fatal(err)
	}
	var remaining, other, source, applied int
	if err := s.queryRow(ctx, db, `SELECT (SELECT COUNT(*) FROM management_preset_invitation_offers o JOIN managed_workspace_invitations i ON i.id = o.invitation_id WHERE i.managing_workspace_id = ?), (SELECT COUNT(*) FROM management_preset_invitation_offers o JOIN managed_workspace_invitations i ON i.id = o.invitation_id WHERE i.managing_workspace_id = ?), (SELECT COUNT(*) FROM workspace_email_settings WHERE workspace_id = ? AND encrypted_password = 'source-ciphertext'), (SELECT COUNT(*) FROM managed_workspace_limits WHERE workspace_id = ? AND membership_limit = 7), (SELECT COUNT(*) FROM management_preset_invitation_reviews WHERE managing_workspace_id = ?)`, workspace, root.WorkspaceID, workspace, workspace, workspace).Scan(&remaining, &other, &source, &applied, &reviews); err != nil {
		t.Fatal(err)
	}
	if remaining != 0 || other != 1 || source != 1 || applied != 1 || reviews != 0 {
		t.Fatalf("remaining=%d other=%d source=%d applied=%d reviews=%d", remaining, other, source, applied, reviews)
	}
	var leaked, livePending int
	if err := s.queryRow(ctx, db, `SELECT (SELECT COUNT(*) FROM audit_events WHERE metadata LIKE '%ciphertext%') + (SELECT COUNT(*) FROM notifications WHERE title LIKE '%ciphertext%' OR body LIKE '%ciphertext%'), (SELECT COUNT(*) FROM managed_workspace_invitations WHERE id = ? AND (revoked_at IS NULL OR secret_hash IS NOT NULL))`, pending).Scan(&leaked, &livePending); err != nil {
		t.Fatal(err)
	}
	if leaked != 0 || livePending != 0 {
		t.Fatalf("sensitive data leaked=%d or pending invitation remained usable=%d", leaked, livePending)
	}
}

func TestPostgresScheduledDeletionContinuesPastPersistentFailure(t *testing.T) {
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
	due := timestamp(s.now().Add(-time.Second))
	if _, err := s.exec(ctx, db, `INSERT INTO managed_workspace_deletion_schedules (workspace_id, requested_by_user_id, scheduled_at) VALUES (?, ?, ?)`, root.WorkspaceID, root.UserID, due); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		var workspace WorkspaceID
		if err := s.queryRow(ctx, db, `INSERT INTO workspaces (name, locale, created_at) VALUES (?, ?, ?) RETURNING id`, "Managed", "en", timestamp(s.now())).Scan(&workspace); err != nil {
			t.Fatal(err)
		}
		if _, err := s.exec(ctx, db, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`, workspace, root.UserID, Owner, timestamp(s.now())); err != nil {
			t.Fatal(err)
		}
		if _, err := s.exec(ctx, db, `INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, workspace, root.WorkspaceID, timestamp(s.now()), encodeManagementGrants(ManagementGrants{})); err != nil {
			t.Fatal(err)
		}
		if _, err := s.exec(ctx, db, `INSERT INTO managed_workspace_deletion_schedules (workspace_id, requested_by_user_id, scheduled_at) VALUES (?, ?, ?)`, workspace, root.UserID, due); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 2 {
		if err := s.ProcessScheduledWorkspaceDeletions(ctx); !errors.Is(err, ErrWorkspaceDeletionRoot) {
			t.Fatalf("run %d: %v", i, err)
		}
		var scheduled, deleted, notices int
		if err := s.queryRow(ctx, db, `SELECT (SELECT COUNT(*) FROM managed_workspace_deletion_schedules), (SELECT COUNT(*) FROM managed_workspace_deletions), (SELECT COUNT(*) FROM notifications WHERE title = 'Workspace deleted')`).Scan(&scheduled, &deleted, &notices); err != nil {
			t.Fatal(err)
		}
		if scheduled != 1 || deleted != 2 || notices != 2 {
			t.Fatalf("run %d: scheduled=%d deleted=%d notices=%d", i, scheduled, deleted, notices)
		}
		var failures int
		if err := s.queryRow(ctx, db, `SELECT COUNT(*) FROM notifications WHERE user_id = ? AND title = 'Scheduled deletion needs attention'`, root.UserID).Scan(&failures); err != nil || failures != 1 {
			t.Fatalf("run %d: failure notices=%d err=%v", i, failures, err)
		}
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

func TestScheduledDeletionNotifiesCurrentOutcomesSQLite(t *testing.T) {
	s, db := newTestService(t)
	testScheduledDeletionNotifiesCurrentOutcomes(t, s, db)
}

func TestScheduledDeletionNotifiesCurrentOutcomesPostgres(t *testing.T) {
	db := testdb.Postgres(t)
	s, err := NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	testScheduledDeletionNotifiesCurrentOutcomes(t, s, db)
}

func testScheduledDeletionNotifiesCurrentOutcomes(t *testing.T, s *Service, db *sql.DB) {
	t.Helper()
	ctx := context.Background()
	root := bootstrapOwner(t, s)
	var manager, child WorkspaceID
	for _, target := range []struct {
		id   *WorkspaceID
		name string
	}{{&manager, "Deleted"}, {&child, "Child"}} {
		if err := s.queryRow(ctx, db, `INSERT INTO workspaces (name, locale, created_at) VALUES (?, 'en', ?) RETURNING id`, target.name, timestamp(s.now())).Scan(target.id); err != nil {
			t.Fatal(err)
		}
		if _, err := s.exec(ctx, db, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`, *target.id, root.UserID, Owner, timestamp(s.now())); err != nil {
			t.Fatal(err)
		}
	}
	for _, edge := range [][2]WorkspaceID{{manager, root.WorkspaceID}, {child, manager}} {
		if _, err := s.exec(ctx, db, `INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, edge[0], edge[1], timestamp(s.now()), encodeManagementGrants(unrestrictedManagementGrants())); err != nil {
			t.Fatal(err)
		}
	}
	actor := mustAuthorize(t, s, root.UserID, manager, WorkspaceDelete)
	preview, err := s.PreviewWorkspaceDeletion(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ScheduleWorkspaceDeletion(ctx, actor, s.now().Add(time.Hour), preview.ConsequenceToken, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	changed := ManagementGrants{Limits: ManagementRight{Exercise: true}}
	if _, err := s.exec(ctx, db, `UPDATE managed_workspace_relationships SET grants = ? WHERE workspace_id = ?`, encodeManagementGrants(changed), child); err != nil {
		t.Fatal(err)
	}
	if _, err := s.exec(ctx, db, `INSERT INTO managed_feature_restrictions (workspace_id, feature) VALUES (?, 'private-feature')`, child); err != nil {
		t.Fatal(err)
	}
	if _, err := s.exec(ctx, db, `INSERT INTO managed_email_connections (workspace_id, managing_workspace_id, provider, sender_address, sender_name, host, port, username, encrypted_password, secret_key_version, encrypted_account_token, account_secret_key_version, sender_domain_status, source_updated_at, updated_at) VALUES (?, ?, 'smtp', 'sender@example.com', '', 'localhost', 25, '', 'secret-ciphertext', 1, '', 0, '', ?, ?)`, child, manager, timestamp(s.now()), timestamp(s.now())); err != nil {
		t.Fatal(err)
	}
	if _, err := s.exec(ctx, db, `UPDATE managed_workspace_deletion_schedules SET scheduled_at = ? WHERE workspace_id = ?`, timestamp(s.now().Add(-time.Second)), manager); err != nil {
		t.Fatal(err)
	}
	if err := s.ProcessScheduledWorkspaceDeletions(ctx); err != nil {
		t.Fatal(err)
	}
	var childBody, ownerBody string
	if err := s.queryRow(ctx, db, `SELECT body FROM notifications WHERE user_id = ? AND workspace_id = ? AND title = 'Management relationship changed'`, root.UserID, child).Scan(&childBody); err != nil {
		t.Fatal(err)
	}
	if err := s.queryRow(ctx, db, `SELECT body FROM notifications WHERE user_id = ? AND title = 'Workspace deleted'`, root.UserID).Scan(&ownerBody); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(childBody, "limits: exercise") || !strings.Contains(childBody, "features: none") || !strings.Contains(childBody, "connections: none") || !strings.Contains(childBody, "feature restrictions") || !strings.Contains(childBody, "review the effective email sender") || strings.Contains(childBody, "secret-ciphertext") {
		t.Fatalf("missing current child outcome: %s", childBody)
	}
	if !strings.Contains(ownerBody, "Direct children") || strings.Contains(ownerBody, "private-feature") || strings.Contains(ownerBody, "Child") {
		t.Fatalf("unsafe or incomplete owner outcome: %s", ownerBody)
	}
}
