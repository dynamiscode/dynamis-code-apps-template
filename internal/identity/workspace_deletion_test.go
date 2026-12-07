package identity

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestWorkspaceDeletionPromotesWithoutGrantExpansion(t *testing.T) {
	s, db := newTestService(t)
	ctx := context.Background()
	root := bootstrapOwner(t, s)
	middle := insertWorkspace(t, s, db, "Middle")
	child := insertWorkspace(t, s, db, "Child")
	middleOwner := insertUser(t, s, db, "middle-owner@example.com")
	insertMembership(t, s, db, middle, middleOwner, Owner)
	insertMembership(t, s, db, child, root.UserID, Owner)
	parentGrants := ManagementGrants{Limits: ManagementRight{Exercise: true}, Features: ManagementRight{Exercise: true, Delegate: true}}
	childGrants := unrestrictedManagementGrants()
	for _, edge := range []struct {
		child, parent WorkspaceID
		grants        ManagementGrants
	}{{middle, root.WorkspaceID, parentGrants}, {child, middle, childGrants}} {
		if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, edge.child, edge.parent, timestamp(s.now()), encodeManagementGrants(edge.grants)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO managed_email_connections (workspace_id, managing_workspace_id, provider, sender_address, sender_name, host, port, username, encrypted_password, secret_key_version, encrypted_account_token, account_secret_key_version, sender_domain_status, source_updated_at, updated_at) VALUES (?, ?, 'smtp', 'sender@example.com', '', 'localhost', 25, '', '', 0, '', 0, '', ?, ?)`, child, middle, timestamp(s.now()), timestamp(s.now())); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_feature_restrictions (workspace_id, feature) VALUES (?, 'clients')`, child); err != nil {
		t.Fatal(err)
	}
	actor := mustAuthorize(t, s, middleOwner, middle, WorkspaceDelete)
	preview, err := s.PreviewWorkspaceDeletion(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.DirectChildren) != 1 || preview.DirectChildren[0].ID != child {
		t.Fatalf("preview: %+v", preview)
	}
	found := false
	for _, control := range preview.ControlDetails {
		if control.WorkspaceName == "Child" && control.Kind == "features" && control.Resource == "clients" && control.Source == "Middle" && control.Effect == "transferred" {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing transferred child restriction: %+v", preview.ControlDetails)
	}
	if err := s.DeleteWorkspace(ctx, actor, preview.ConsequenceToken, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	var parent WorkspaceID
	var encoded string
	if err := db.QueryRow(`SELECT managing_workspace_id, grants FROM managed_workspace_relationships WHERE workspace_id = ?`, child).Scan(&parent, &encoded); err != nil {
		t.Fatal(err)
	}
	grants, err := decodeManagementGrants(encoded)
	if err != nil {
		t.Fatal(err)
	}
	want := ManagementGrants{Features: ManagementRight{Exercise: true, Delegate: true}}
	if parent != root.WorkspaceID || grants != want {
		t.Fatalf("promotion parent=%v grants=%+v", parent, grants)
	}
	var managerWarnings, actorWarnings int
	if err := db.QueryRow(`SELECT (SELECT COUNT(*) FROM notifications WHERE user_id = ? AND workspace_id = ? AND notification_type = 'managed_email'), (SELECT COUNT(*) FROM notifications WHERE user_id = ? AND notification_type = 'managed_email')`, root.UserID, root.WorkspaceID, middleOwner).Scan(&managerWarnings, &actorWarnings); err != nil {
		t.Fatal(err)
	}
	if managerWarnings != 1 || actorWarnings != 0 {
		t.Fatalf("manager warnings=%d deleted owner warnings=%d", managerWarnings, actorWarnings)
	}
	if _, err := s.Authorize(ctx, middleOwner, middle, WorkspaceRead); !errors.Is(err, ErrForbidden) {
		t.Fatalf("deleted workspace remained accessible: %v", err)
	}
}

func TestWorkspaceDeletionRejectsStalePreviewAndNonOwner(t *testing.T) {
	s, db := newTestService(t)
	ctx := context.Background()
	root := bootstrapOwner(t, s)
	middle := insertWorkspace(t, s, db, "Middle")
	insertMembership(t, s, db, middle, root.UserID, Owner)
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, middle, root.WorkspaceID, timestamp(s.now()), encodeManagementGrants(unrestrictedManagementGrants())); err != nil {
		t.Fatal(err)
	}
	admin := insertUser(t, s, db, "admin@example.com")
	insertMembership(t, s, db, middle, admin, Admin)
	adminActor := mustAuthorize(t, s, admin, middle, WorkspaceRead)
	if _, err := s.PreviewWorkspaceDeletion(ctx, adminActor); !errors.Is(err, ErrForbidden) {
		t.Fatalf("admin preview: %v", err)
	}
	actor := mustAuthorize(t, s, root.UserID, middle, WorkspaceDelete)
	preview, err := s.PreviewWorkspaceDeletion(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	child := insertWorkspace(t, s, db, "New child")
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, child, middle, timestamp(s.now()), encodeManagementGrants(ManagementGrants{})); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteWorkspace(ctx, actor, preview.ConsequenceToken, AuditContext{}); !errors.Is(err, ErrWorkspaceDeletionChanged) {
		t.Fatalf("stale preview: %v", err)
	}
	rootActor := mustAuthorize(t, s, root.UserID, root.WorkspaceID, WorkspaceDelete)
	if _, err := s.PreviewWorkspaceDeletion(ctx, rootActor); !errors.Is(err, ErrWorkspaceDeletionRoot) {
		t.Fatalf("root protection: %v", err)
	}
}

func TestUnmanagedRootDeletionIsAlwaysRejected(t *testing.T) {
	s, db := newTestService(t)
	ctx := context.Background()
	root := bootstrapOwner(t, s)
	actor := mustAuthorize(t, s, root.UserID, root.WorkspaceID, WorkspaceDelete)
	if _, err := s.PreviewWorkspaceDeletion(ctx, actor); !errors.Is(err, ErrWorkspaceDeletionRoot) {
		t.Fatalf("root preview: %v", err)
	}
	if err := s.DeleteWorkspace(ctx, actor, "", AuditContext{}); !errors.Is(err, ErrWorkspaceDeletionRoot) {
		t.Fatalf("root deletion: %v", err)
	}
	if err := s.ScheduleWorkspaceDeletion(ctx, actor, s.now().Add(time.Hour), "", AuditContext{}); !errors.Is(err, ErrWorkspaceDeletionRoot) {
		t.Fatalf("root scheduling: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_deletion_schedules (workspace_id, requested_by_user_id, scheduled_at) VALUES (?, ?, ?)`, root.WorkspaceID, root.UserID, timestamp(s.now().Add(-time.Second))); err != nil {
		t.Fatal(err)
	}
	if err := s.ProcessScheduledWorkspaceDeletions(ctx); !errors.Is(err, ErrWorkspaceDeletionRoot) {
		t.Fatalf("scheduled root deletion: %v", err)
	}
	var deleted int
	if err := db.QueryRow(`SELECT COUNT(*) FROM managed_workspace_deletions WHERE workspace_id = ?`, root.WorkspaceID).Scan(&deleted); err != nil || deleted != 0 {
		t.Fatalf("root deleted=%d err=%v", deleted, err)
	}
}

func TestScheduledWorkspaceDeletionRechecksOwner(t *testing.T) {
	s, db := newTestService(t)
	ctx := context.Background()
	root := bootstrapOwner(t, s)
	workspace := insertWorkspace(t, s, db, "Managed")
	insertMembership(t, s, db, workspace, root.UserID, Owner)
	next := insertUser(t, s, db, "next@example.com")
	insertMembership(t, s, db, workspace, next, Owner)
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, workspace, root.WorkspaceID, timestamp(s.now()), encodeManagementGrants(ManagementGrants{})); err != nil {
		t.Fatal(err)
	}
	actor := mustAuthorize(t, s, root.UserID, workspace, WorkspaceDelete)
	preview, err := s.PreviewWorkspaceDeletion(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ScheduleWorkspaceDeletion(ctx, actor, s.now().Add(time.Hour), preview.ConsequenceToken, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE workspace_members SET role = ? WHERE workspace_id = ? AND user_id = ?`, Admin, workspace, root.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE managed_workspace_deletion_schedules SET scheduled_at = ? WHERE workspace_id = ?`, timestamp(s.now().Add(-time.Second)), workspace); err != nil {
		t.Fatal(err)
	}
	if err := s.ProcessScheduledWorkspaceDeletions(ctx); err != nil {
		t.Fatal(err)
	}
	var scheduled, deleted, notified int
	if err := db.QueryRow(`SELECT (SELECT COUNT(*) FROM managed_workspace_deletion_schedules WHERE workspace_id = ?), (SELECT COUNT(*) FROM managed_workspace_deletions WHERE workspace_id = ?), (SELECT COUNT(*) FROM notifications WHERE user_id = ? AND workspace_id = ? AND title = ?)`, workspace, workspace, next, workspace, "Scheduled deletion canceled").Scan(&scheduled, &deleted, &notified); err != nil {
		t.Fatal(err)
	}
	if scheduled != 0 || deleted != 0 || notified != 1 {
		t.Fatalf("scheduled=%d deleted=%d notified=%d", scheduled, deleted, notified)
	}
}

func TestScheduledWorkspaceDeletionContinuesPastPersistentFailure(t *testing.T) {
	s, db := newTestService(t)
	ctx := context.Background()
	root := bootstrapOwner(t, s)
	due := timestamp(s.now().Add(-time.Second))
	if _, err := db.Exec(`INSERT INTO managed_workspace_deletion_schedules (workspace_id, requested_by_user_id, scheduled_at) VALUES (?, ?, ?)`, root.WorkspaceID, root.UserID, due); err != nil {
		t.Fatal(err)
	}
	for range 101 {
		workspace := insertWorkspace(t, s, db, "Managed")
		insertMembership(t, s, db, workspace, root.UserID, Owner)
		if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, workspace, root.WorkspaceID, timestamp(s.now()), encodeManagementGrants(ManagementGrants{})); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO managed_workspace_deletion_schedules (workspace_id, requested_by_user_id, scheduled_at) VALUES (?, ?, ?)`, workspace, root.UserID, due); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 2 {
		if err := s.ProcessScheduledWorkspaceDeletions(ctx); !errors.Is(err, ErrWorkspaceDeletionRoot) {
			t.Fatalf("run %d: %v", i, err)
		}
		var scheduled, deleted, notices int
		if err := db.QueryRow(`SELECT (SELECT COUNT(*) FROM managed_workspace_deletion_schedules), (SELECT COUNT(*) FROM managed_workspace_deletions), (SELECT COUNT(*) FROM notifications WHERE title = 'Workspace deleted')`).Scan(&scheduled, &deleted, &notices); err != nil {
			t.Fatal(err)
		}
		if scheduled != 1 || deleted != 101 || notices != 101 {
			t.Fatalf("run %d: scheduled=%d deleted=%d notices=%d", i, scheduled, deleted, notices)
		}
		var failures int
		if err := db.QueryRow(`SELECT COUNT(*) FROM notifications WHERE user_id = ? AND title = 'Scheduled deletion needs attention'`, root.UserID).Scan(&failures); err != nil || failures != 1 {
			t.Fatalf("run %d: failure notices=%d err=%v", i, failures, err)
		}
	}
}

func TestWorkspaceDeletionReviewExpiresAndCannotBeReplayed(t *testing.T) {
	s, db := newTestService(t)
	ctx := context.Background()
	root := bootstrapOwner(t, s)
	workspace := insertWorkspace(t, s, db, "Managed")
	insertMembership(t, s, db, workspace, root.UserID, Owner)
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, workspace, root.WorkspaceID, timestamp(s.now()), encodeManagementGrants(ManagementGrants{})); err != nil {
		t.Fatal(err)
	}
	actor := mustAuthorize(t, s, root.UserID, workspace, WorkspaceDelete)
	preview, err := s.PreviewWorkspaceDeletion(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ScheduleWorkspaceDeletion(ctx, actor, s.now().Add(time.Hour), preview.ConsequenceToken, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := s.ScheduleWorkspaceDeletion(ctx, actor, s.now().Add(time.Hour), preview.ConsequenceToken, AuditContext{}); !errors.Is(err, ErrWorkspaceDeletionChanged) {
		t.Fatalf("replayed review: %v", err)
	}
	preview, err = s.PreviewWorkspaceDeletion(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE workspace_deletion_reviews SET expires_at = ? WHERE secret_hash = ?`, timestamp(s.now().Add(-time.Second)), hashSecret(preview.ConsequenceToken)); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteWorkspace(ctx, actor, preview.ConsequenceToken, AuditContext{}); !errors.Is(err, ErrWorkspaceDeletionChanged) {
		t.Fatalf("expired review: %v", err)
	}
}

func TestWorkspaceDeletionReviewsControlsWithoutExposingDescendants(t *testing.T) {
	s, db := newTestService(t)
	ctx := context.Background()
	root := bootstrapOwner(t, s)
	workspace := insertWorkspace(t, s, db, "Managed")
	child := insertWorkspace(t, s, db, "Direct child")
	hidden := insertWorkspace(t, s, db, "Secret descendant")
	insertMembership(t, s, db, workspace, root.UserID, Owner)
	for _, edge := range []struct {
		child, parent WorkspaceID
		grants        ManagementGrants
	}{
		{workspace, root.WorkspaceID, unrestrictedManagementGrants()},
		{child, workspace, ManagementGrants{}},
		{hidden, child, unrestrictedManagementGrants()},
	} {
		if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, edge.child, edge.parent, timestamp(s.now()), encodeManagementGrants(edge.grants)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_limits (workspace_id, membership_limit) VALUES (?, 7)`, workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_feature_restrictions (workspace_id, feature) VALUES (?, 'private-feature')`, child); err != nil {
		t.Fatal(err)
	}
	actor := mustAuthorize(t, s, root.UserID, workspace, WorkspaceDelete)
	preview, err := s.PreviewWorkspaceDeletion(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.DirectChildren) != 1 || preview.DirectChildren[0].ID != child {
		t.Fatalf("children: %+v", preview.DirectChildren)
	}
	encoded, err := json.Marshal(preview.ControlDetails)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"resource":"memberships"`) || !strings.Contains(string(encoded), `"value":"7"`) {
		t.Fatalf("missing workspace limit: %s", encoded)
	}
	if strings.Contains(string(encoded), "private-feature") || strings.Contains(string(encoded), "Secret descendant") {
		t.Fatalf("exposed inaccessible controls: %s", encoded)
	}
	if _, err := db.Exec(`UPDATE managed_workspace_limits SET membership_limit = 8 WHERE workspace_id = ?`, workspace); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteWorkspace(ctx, actor, preview.ConsequenceToken, AuditContext{}); !errors.Is(err, ErrWorkspaceDeletionChanged) {
		t.Fatalf("changed limit: %v", err)
	}
	preview, err = s.PreviewWorkspaceDeletion(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_email_connections (workspace_id, managing_workspace_id, provider, sender_address, sender_name, host, port, username, encrypted_password, secret_key_version, encrypted_account_token, account_secret_key_version, sender_domain_status, source_updated_at, updated_at) VALUES (?, ?, 'smtp', 'sender@example.com', '', 'localhost', 25, '', 'secret-ciphertext', 1, '', 0, '', ?, ?)`, hidden, child, timestamp(s.now()), timestamp(s.now())); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteWorkspace(ctx, actor, preview.ConsequenceToken, AuditContext{}); !errors.Is(err, ErrWorkspaceDeletionChanged) {
		t.Fatalf("changed connection: %v", err)
	}
	preview, err = s.PreviewWorkspaceDeletion(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_email_settings (workspace_id, sender_address, sender_name, host, port, username, encrypted_password, secret_key_version, created_at, updated_at) VALUES (?, 'fallback@example.com', '', 'localhost', 25, '', '', 0, ?, ?)`, hidden, timestamp(s.now()), timestamp(s.now())); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteWorkspace(ctx, actor, preview.ConsequenceToken, AuditContext{}); !errors.Is(err, ErrWorkspaceDeletionChanged) {
		t.Fatalf("changed sender fallback: %v", err)
	}
}

func TestWorkspaceDeletionReviewWithoutChildrenIncludesOwnControls(t *testing.T) {
	s, db := newTestService(t)
	ctx := context.Background()
	root := bootstrapOwner(t, s)
	workspace := insertWorkspace(t, s, db, "Managed")
	insertMembership(t, s, db, workspace, root.UserID, Owner)
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, workspace, root.WorkspaceID, timestamp(s.now()), encodeManagementGrants(unrestrictedManagementGrants())); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_feature_restrictions (workspace_id, feature) VALUES (?, 'clients')`, workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_email_connections (workspace_id, managing_workspace_id, provider, sender_address, sender_name, host, port, username, encrypted_password, secret_key_version, encrypted_account_token, account_secret_key_version, sender_domain_status, source_updated_at, updated_at) VALUES (?, ?, 'smtp', 'sender@example.com', '', 'localhost', 25, '', 'secret-ciphertext', 1, '', 0, '', ?, ?)`, workspace, root.WorkspaceID, timestamp(s.now()), timestamp(s.now())); err != nil {
		t.Fatal(err)
	}
	actor := mustAuthorize(t, s, root.UserID, workspace, WorkspaceDelete)
	preview, err := s.PreviewWorkspaceDeletion(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(preview.ControlDetails)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.DirectChildren) != 0 || !strings.Contains(string(encoded), `"resource":"clients"`) || !strings.Contains(string(encoded), `"value":"sender@example.com"`) || strings.Contains(string(encoded), "secret-ciphertext") {
		t.Fatalf("preview children=%v controls=%s", preview.DirectChildren, encoded)
	}
	if _, err := db.Exec(`UPDATE managed_email_connections SET encrypted_password = 'changed-ciphertext' WHERE workspace_id = ?`, workspace); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteWorkspace(ctx, actor, preview.ConsequenceToken, AuditContext{}); !errors.Is(err, ErrWorkspaceDeletionChanged) {
		t.Fatalf("changed connection: %v", err)
	}
	preview, err = s.PreviewWorkspaceDeletion(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE FROM managed_feature_restrictions WHERE workspace_id = ? AND feature = 'clients'`, workspace); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteWorkspace(ctx, actor, preview.ConsequenceToken, AuditContext{}); !errors.Is(err, ErrWorkspaceDeletionChanged) {
		t.Fatalf("changed feature restriction: %v", err)
	}
}

func TestWorkspaceDeletionReviewShowsResultingChildSender(t *testing.T) {
	s, db := newTestService(t)
	ctx := context.Background()
	root := bootstrapOwner(t, s)
	workspace := insertWorkspace(t, s, db, "Managed")
	child := insertWorkspace(t, s, db, "Child")
	insertMembership(t, s, db, workspace, root.UserID, Owner)
	for _, edge := range [][2]WorkspaceID{{workspace, root.WorkspaceID}, {child, workspace}} {
		if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, edge[0], edge[1], timestamp(s.now()), encodeManagementGrants(unrestrictedManagementGrants())); err != nil {
			t.Fatal(err)
		}
	}
	for _, connection := range []struct {
		manager WorkspaceID
		sender  string
	}{{workspace, "removed@example.com"}, {root.WorkspaceID, "inherited@example.com"}} {
		if _, err := db.Exec(`INSERT INTO managed_email_connections (workspace_id, managing_workspace_id, provider, sender_address, sender_name, host, port, username, encrypted_password, secret_key_version, encrypted_account_token, account_secret_key_version, sender_domain_status, source_updated_at, updated_at) VALUES (?, ?, 'smtp', ?, '', 'localhost', 25, '', '', 0, '', 0, '', ?, ?)`, child, connection.manager, connection.sender, timestamp(s.now()), timestamp(s.now())); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`INSERT INTO workspace_email_settings (workspace_id, sender_address, sender_name, host, port, username, encrypted_password, secret_key_version, created_at, updated_at) VALUES (?, 'local@example.com', '', 'localhost', 25, '', '', 0, ?, ?)`, child, timestamp(s.now()), timestamp(s.now())); err != nil {
		t.Fatal(err)
	}
	actor := mustAuthorize(t, s, root.UserID, workspace, WorkspaceDelete)
	check := func(resource, value, source, effect string) WorkspaceDeletionPreview {
		t.Helper()
		preview, err := s.PreviewWorkspaceDeletion(ctx, actor)
		if err != nil {
			t.Fatal(err)
		}
		for _, control := range preview.ControlDetails {
			if control.WorkspaceName == "Child" && control.Kind == "connections" && control.Resource == resource && control.Value == value && control.Source == source && control.Effect == effect {
				return preview
			}
		}
		t.Fatalf("missing resulting sender: %+v", preview.ControlDetails)
		return WorkspaceDeletionPreview{}
	}
	preview := check("smtp", "inherited@example.com", "Workspace", "retained")
	if _, err := db.Exec(`INSERT INTO workspace_email_settings (workspace_id, sender_address, sender_name, host, port, username, encrypted_password, secret_key_version, created_at, updated_at) VALUES (?, 'source@example.com', '', 'localhost', 25, '', '', 0, ?, ?)`, root.WorkspaceID, timestamp(s.now()), timestamp(s.now())); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteWorkspace(ctx, actor, preview.ConsequenceToken, AuditContext{}); !errors.Is(err, ErrWorkspaceDeletionChanged) {
		t.Fatalf("changed sender source: %v", err)
	}
	preview = check("smtp", "inherited@example.com", "Workspace", "retained")
	if _, err := db.Exec(`DELETE FROM managed_email_connections WHERE workspace_id = ? AND managing_workspace_id = ?`, child, root.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteWorkspace(ctx, actor, preview.ConsequenceToken, AuditContext{}); !errors.Is(err, ErrWorkspaceDeletionChanged) {
		t.Fatalf("changed inherited sender: %v", err)
	}
	check("smtp", "local@example.com", "Child", "retained")
	if _, err := db.Exec(`DELETE FROM workspace_email_settings WHERE workspace_id = ?`, child); err != nil {
		t.Fatal(err)
	}
	check("instance_default", "", "", "fallback")
}
