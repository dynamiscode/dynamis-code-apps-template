package identity

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"
)

func TestMembershipRemovalLifecycleHooksRunAroundCommit(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	root := bootstrapOwner(t, service)
	target := insertUser(t, service, db, "hook-member@example.com")
	insertMembership(t, service, db, root.WorkspaceID, target, Member)
	owner := mustAuthorize(t, service, root.UserID, root.WorkspaceID, MembersManage)
	memberID := memberIDFor(t, service, owner, target)

	events := []string{}
	service.SetMembershipRevokedHook(func(ctx context.Context, tx *sql.Tx, workspaceID WorkspaceID, userID UserID, now time.Time) error {
		var memberships int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, workspaceID, userID).Scan(&memberships); err != nil {
			return err
		}
		if memberships != 0 {
			t.Error("membership row remained inside removal hook transaction")
		}
		events = append(events, "in-tx")
		return nil
	})
	service.SetMembershipRevokedEffect(func(_ context.Context, workspaceID WorkspaceID, userID UserID) {
		if workspaceID != root.WorkspaceID || userID != target {
			t.Errorf("membership effect ids = %v %v", workspaceID, userID)
		}
		var memberships int
		if err := db.QueryRow(`SELECT COUNT(*) FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, workspaceID, userID).Scan(&memberships); err != nil {
			t.Errorf("post-commit membership query: %v", err)
		}
		if memberships != 0 {
			t.Error("post-commit effect saw membership row")
		}
		events = append(events, "post-commit")
	})
	if err := service.RemoveMember(ctx, owner, memberID, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[0] != "in-tx" || events[1] != "post-commit" {
		t.Fatalf("membership hook order = %v", events)
	}
}

func TestMembershipRemovalHookFailureRollsBack(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	root := bootstrapOwner(t, service)
	target := insertUser(t, service, db, "hook-fail@example.com")
	insertMembership(t, service, db, root.WorkspaceID, target, Member)
	owner := mustAuthorize(t, service, root.UserID, root.WorkspaceID, MembersManage)
	memberID := memberIDFor(t, service, owner, target)
	effectCalled := false
	service.SetMembershipRevokedHook(func(context.Context, *sql.Tx, WorkspaceID, UserID, time.Time) error {
		return errors.New("dependent deletion unavailable")
	})
	service.SetMembershipRevokedEffect(func(context.Context, WorkspaceID, UserID) { effectCalled = true })
	if err := service.RemoveMember(ctx, owner, memberID, AuditContext{}); err == nil {
		t.Fatal("RemoveMember succeeded despite hook failure")
	}
	var memberships int
	if err := db.QueryRow(`SELECT COUNT(*) FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, root.WorkspaceID, target).Scan(&memberships); err != nil || memberships != 1 {
		t.Fatalf("membership not rolled back: %d, %v", memberships, err)
	}
	if effectCalled {
		t.Fatal("post-commit membership effect ran for rolled-back removal")
	}
}

func TestWorkspaceDeletionLifecycleHooksAndRollback(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	root := bootstrapOwner(t, service)
	middle := insertWorkspace(t, service, db, "Managed")
	middleOwner := insertUser(t, service, db, "managed-owner@example.com")
	insertMembership(t, service, db, middle, middleOwner, Owner)
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, middle, root.WorkspaceID, timestamp(service.now()), encodeManagementGrants(unrestrictedManagementGrants())); err != nil {
		t.Fatal(err)
	}
	actor := mustAuthorize(t, service, middleOwner, middle, WorkspaceDelete)
	preview, err := service.PreviewWorkspaceDeletion(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	events := []string{}
	service.SetWorkspaceDeletedHook(func(ctx context.Context, tx *sql.Tx, workspaceID WorkspaceID, now time.Time) error {
		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM workspaces WHERE id = ?`, workspaceID).Scan(&exists); err != nil {
			return err
		}
		if exists != 1 || workspaceID != middle {
			t.Errorf("workspace deletion hook workspace = %v exists=%d", workspaceID, exists)
		}
		events = append(events, "in-tx")
		return nil
	})
	service.SetWorkspaceDeletedEffect(func(_ context.Context, workspaceID WorkspaceID) {
		if workspaceID != middle {
			t.Errorf("workspace effect id = %v", workspaceID)
		}
		events = append(events, "post-commit")
	})
	if err := service.DeleteWorkspace(ctx, actor, preview.ConsequenceToken, AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[0] != "in-tx" || events[1] != "post-commit" {
		t.Fatalf("workspace hook order = %v", events)
	}

	// A failing deletion hook rolls back the deletion and never runs effects.
	other := insertWorkspace(t, service, db, "Managed two")
	otherOwner := insertUser(t, service, db, "managed-two-owner@example.com")
	insertMembership(t, service, db, other, otherOwner, Owner)
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, other, root.WorkspaceID, timestamp(service.now()), encodeManagementGrants(unrestrictedManagementGrants())); err != nil {
		t.Fatal(err)
	}
	otherActor := mustAuthorize(t, service, otherOwner, other, WorkspaceDelete)
	otherPreview, err := service.PreviewWorkspaceDeletion(ctx, otherActor)
	if err != nil {
		t.Fatal(err)
	}
	effectCalled := false
	service.SetWorkspaceDeletedHook(func(context.Context, *sql.Tx, WorkspaceID, time.Time) error {
		return errors.New("dependent deletion unavailable")
	})
	service.SetWorkspaceDeletedEffect(func(context.Context, WorkspaceID) { effectCalled = true })
	if err := service.DeleteWorkspace(ctx, otherActor, otherPreview.ConsequenceToken, AuditContext{}); err == nil {
		t.Fatal("DeleteWorkspace succeeded despite hook failure")
	}
	var deletions int
	if err := db.QueryRow(`SELECT COUNT(*) FROM managed_workspace_deletions WHERE workspace_id = ?`, other).Scan(&deletions); err != nil || deletions != 0 {
		t.Fatalf("workspace deletion not rolled back: %d, %v", deletions, err)
	}
	if effectCalled {
		t.Fatal("workspace effect ran for rolled-back deletion")
	}
}

func TestWorkspaceCleanupCheckBlocksFinalizeUntilResolved(t *testing.T) {
	service, db := newTestService(t)
	ctx := context.Background()
	workspace := insertWorkspace(t, service, db, "Cleanup")
	now := service.now().UTC()
	if _, err := db.Exec(`INSERT INTO managed_workspace_deletions (workspace_id, deleted_at, recovery_deadline, cleanup_started_at) VALUES (?, ?, ?, ?)`,
		workspace, timestamp(now.Add(-31*24*time.Hour)), timestamp(now.Add(-time.Hour)), timestamp(now.Add(-time.Hour))); err != nil {
		t.Fatal(err)
	}
	blocked := true
	service.SetWorkspaceCleanupCheck(func(context.Context, *sql.Tx, WorkspaceID, time.Time) error {
		if blocked {
			return ErrWorkspaceCleanupPending
		}
		return nil
	})
	if err := service.FinalizeExpiredWorkspaceCleanup(ctx); !errors.Is(err, ErrWorkspaceCleanupPending) {
		t.Fatalf("blocked cleanup err = %v", err)
	}
	var exists int
	if err := db.QueryRow(`SELECT COUNT(*) FROM workspaces WHERE id = ?`, workspace).Scan(&exists); err != nil || exists != 1 {
		t.Fatalf("workspace cleaned while pending: %d, %v", exists, err)
	}
	blocked = false
	if err := service.FinalizeExpiredWorkspaceCleanup(ctx); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM workspaces WHERE id = ?`, workspace).Scan(&exists); err != nil || exists != 0 {
		t.Fatalf("workspace remained after cleanup: %d, %v", exists, err)
	}
}
