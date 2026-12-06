package clients

import (
	"errors"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestManagedClientCapacityCountsArchivedAndAllowsRecovery(t *testing.T) {
	f := newFixture(t)
	if _, err := f.db.ExecContext(f.ctx, `INSERT INTO managed_workspace_limits (workspace_id, client_limit) VALUES (?, 1)`, f.workspaceID); err != nil {
		t.Fatal(err)
	}
	first, err := f.service.Create(f.ctx, f.owner, f.workspaceID, Input{DisplayName: "First"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.service.Archive(f.ctx, f.owner, f.workspaceID, first.ID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err = f.service.Create(f.ctx, f.owner, f.workspaceID, Input{DisplayName: "Second"}, identity.AuditContext{}); !errors.Is(err, identity.ErrManagedClientCapacity) {
		t.Fatalf("archived client must count: %v", err)
	}
	if _, err = f.service.Get(f.ctx, f.owner, f.workspaceID, first.ID); err != nil {
		t.Fatalf("read while at limit: %v", err)
	}
	if err = f.service.Delete(f.ctx, f.owner, f.workspaceID, first.ID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err = f.service.Create(f.ctx, f.owner, f.workspaceID, Input{DisplayName: "Second"}, identity.AuditContext{}); err != nil {
		t.Fatalf("create after deletion: %v", err)
	}
}

func TestManagedClientCapacityCompetingChildrenSQLite(t *testing.T) {
	testManagedClientCapacityCompetingChildren(t, newFixture(t), config.SQLite)
}

func TestManagedClientCapacityCompetingChildrenPostgres(t *testing.T) {
	testManagedClientCapacityCompetingChildren(t, newPostgresFixture(t), config.Postgres)
}

func testManagedClientCapacityCompetingChildren(t *testing.T, f fixture, driver config.DatabaseDriver) {
	t.Helper()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var children [2]identity.WorkspaceID
	var actors [2]identity.Principal
	for i := range children {
		if err := f.db.QueryRowContext(f.ctx, `INSERT INTO workspaces (name, created_at) VALUES ($1, $2) RETURNING id`, "Child", now).Scan(&children[i]); err != nil {
			t.Fatal(err)
		}
		if _, err := f.db.ExecContext(f.ctx, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES ($1, $2, 'owner', $3)`, children[i], f.owner.UserID, now); err != nil {
			t.Fatal(err)
		}
		if _, err := f.db.ExecContext(f.ctx, `INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES ($1, $2, $3)`, children[i], f.workspaceID, now); err != nil {
			t.Fatal(err)
		}
		actors[i] = principalFor(t, f.auth, f.owner.UserID, children[i], identity.ResourcesWrite)
	}
	if _, err := f.db.ExecContext(f.ctx, `INSERT INTO managed_workspace_limits (workspace_id, client_limit) VALUES ($1, 1)`, f.workspaceID); err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	for i := range children {
		go func(i int) {
			service := NewService(f.db, driver, f.auth, 50)
			<-start
			_, err := service.Create(f.ctx, actors[i], children[i], Input{DisplayName: "Competing"}, identity.AuditContext{})
			results <- err
		}(i)
	}
	close(start)
	successes, refused := 0, 0
	for range children {
		err := <-results
		if err == nil {
			successes++
		} else if errors.Is(err, identity.ErrManagedClientCapacity) {
			refused++
		} else {
			t.Fatalf("unexpected admission result: %v", err)
		}
	}
	if successes != 1 || refused != 1 {
		t.Fatalf("successes=%d refused=%d", successes, refused)
	}
}
