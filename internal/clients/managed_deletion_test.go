package clients

import (
	"errors"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestDeletedWorkspaceClientAccountingSQLite(t *testing.T) {
	testDeletedWorkspaceClientAccounting(t, newFixture(t))
}

func TestDeletedWorkspaceClientAccountingPostgres(t *testing.T) {
	testDeletedWorkspaceClientAccounting(t, newPostgresFixture(t))
}

func testDeletedWorkspaceClientAccounting(t *testing.T, f fixture) {
	t.Helper()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var deleted, promoted identity.WorkspaceID
	for _, workspace := range []*identity.WorkspaceID{&deleted, &promoted} {
		if err := f.db.QueryRowContext(f.ctx, `INSERT INTO workspaces (name, created_at) VALUES ($1, $2) RETURNING id`, "Child", now).Scan(workspace); err != nil {
			t.Fatal(err)
		}
		if _, err := f.db.ExecContext(f.ctx, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES ($1, $2, 'owner', $3)`, *workspace, f.owner.UserID, now); err != nil {
			t.Fatal(err)
		}
		if _, err := f.db.ExecContext(f.ctx, `INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES ($1, $2, $3)`, *workspace, f.workspaceID, now); err != nil {
			t.Fatal(err)
		}
	}
	deletedActor := principalFor(t, f.auth, f.owner.UserID, deleted, identity.ResourcesWrite)
	promotedActor := principalFor(t, f.auth, f.owner.UserID, promoted, identity.ResourcesWrite)
	if _, err := f.service.Create(f.ctx, deletedActor, deleted, Input{DisplayName: "Retained"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.Create(f.ctx, promotedActor, promoted, Input{DisplayName: "Promoted"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(f.ctx, `INSERT INTO managed_workspace_limits (workspace_id, client_limit) VALUES ($1, 2)`, f.workspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(f.ctx, `INSERT INTO managed_workspace_deletions (workspace_id, original_manager_id, deleted_at, recovery_deadline) VALUES ($1, $2, $3, $4)`, deleted, f.workspaceID, now, time.Now().Add(30*24*time.Hour).UTC().Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.Create(f.ctx, promotedActor, promoted, Input{DisplayName: "Blocked"}, identity.AuditContext{}); !errors.Is(err, identity.ErrManagedClientCapacity) {
		t.Fatalf("retained client not charged: %v", err)
	}
	if _, err := f.db.ExecContext(f.ctx, `UPDATE managed_workspace_limits SET client_limit = 3 WHERE workspace_id = $1`, f.workspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.Create(f.ctx, promotedActor, promoted, Input{DisplayName: "Allowed"}, identity.AuditContext{}); err != nil {
		t.Fatalf("promoted client counted twice: %v", err)
	}
	if _, err := f.db.ExecContext(f.ctx, `DELETE FROM managed_workspace_deletions WHERE workspace_id = $1`, deleted); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.Create(f.ctx, deletedActor, deleted, Input{DisplayName: "Blocked after restore"}, identity.AuditContext{}); !errors.Is(err, identity.ErrManagedClientCapacity) {
		t.Fatalf("restored usage not charged: %v", err)
	}
}
