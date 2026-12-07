package identity

import (
	"context"
	"errors"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestWorkspaceRecoveryRequiresFormerOwnerAndRestoresAccess(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	service.SetWorkspaceMode(config.WorkspaceModeSingle)
	owner := bootstrapOwner(t, service)
	workspace := insertWorkspace(t, service, db, "Recoverable")
	former := insertUser(t, service, db, "former@example.com")
	other := insertUser(t, service, db, "other@example.com")
	insertMembership(t, service, db, workspace, former, Owner)
	now := service.now().UTC()
	grants := encodeManagementGrants(unrestrictedManagementGrants())
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, workspace, owner.WorkspaceID, timestamp(now), grants); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_deletions (workspace_id, original_manager_id, original_grants, deleted_at, recovery_deadline) VALUES (?, ?, ?, ?, ?)`, workspace, owner.WorkspaceID, grants, timestamp(now), timestamp(now.Add(30*24*time.Hour))); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_deletion_owners (workspace_id, user_id) VALUES (?, ?)`, workspace, former); err != nil {
		t.Fatal(err)
	}
	formerActor, err := service.AuthenticateRecoverySession(ctx, ownershipTestSession(t, service, former))
	if err != nil {
		t.Fatal(err)
	}
	otherActor, err := service.AuthenticateRecoverySession(ctx, ownershipTestSession(t, service, other))
	if err != nil {
		t.Fatal(err)
	}
	if err := service.RestoreWorkspace(ctx, otherActor, workspace, AuditContext{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("non-owner recovery: %v", err)
	}
	if _, err := service.AuthorizePrincipal(ctx, Principal{UserID: former, WorkspaceID: workspace}, workspace, WorkspaceRead); !errors.Is(err, ErrForbidden) {
		t.Fatalf("deleted workspace access: %v", err)
	}
	items, err := service.ListRecoverableWorkspaces(ctx, formerActor)
	if err != nil || len(items) != 1 || items[0].UnavailableReason != "" {
		t.Fatalf("recovery list: %#v, %v", items, err)
	}
	if err := service.RestoreWorkspace(ctx, formerActor, workspace, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.AuthorizePrincipal(ctx, Principal{UserID: former, WorkspaceID: workspace}, workspace, WorkspaceRead); err != nil {
		t.Fatalf("restored workspace access: %v", err)
	}
}

func TestWorkspaceRecoveryExpiryNoticeIsSentOnce(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	owner := bootstrapOwner(t, service)
	workspace := insertWorkspace(t, service, db, "Expiring")
	now := service.now().UTC()
	if _, err := db.Exec(`INSERT INTO managed_workspace_deletions (workspace_id, original_manager_id, original_grants, deleted_at, recovery_deadline) VALUES (?, ?, ?, ?, ?)`, workspace, owner.WorkspaceID, encodeManagementGrants(ManagementGrants{}), timestamp(now.Add(-29*24*time.Hour)), timestamp(now.Add(24*time.Hour))); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_deletion_owners (workspace_id, user_id) VALUES (?, ?)`, workspace, owner.UserID); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := service.WarnExpiringWorkspaceRecoveries(ctx); err != nil {
			t.Fatal(err)
		}
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM notifications WHERE user_id = ? AND notification_type = 'workspace_recovery'`, owner.UserID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("expiry notices: %d, %v", count, err)
	}
	if _, err := db.Exec(`UPDATE managed_workspace_deletions SET recovery_deadline = ? WHERE workspace_id = ?`, timestamp(now.Add(-time.Hour)), workspace); err != nil {
		t.Fatal(err)
	}
	if err := service.BeginExpiredWorkspaceCleanup(ctx); err != nil {
		t.Fatal(err)
	}
	actor, err := service.AuthenticateRecoverySession(ctx, ownershipTestSession(t, service, owner.UserID))
	if err != nil {
		t.Fatal(err)
	}
	if err := service.RestoreWorkspace(ctx, actor, workspace, AuditContext{}); !errors.Is(err, ErrWorkspaceRecoveryUnavailable) {
		t.Fatalf("restore after cleanup began: %v", err)
	}
}
