package clients

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestClientCapacityUncertaintyIsAudited(t *testing.T) {
	testClientCapacityUncertaintyIsAudited(t, config.SQLite)
}

func TestPostgresClientCapacityUncertaintyIsAudited(t *testing.T) {
	testClientCapacityUncertaintyIsAudited(t, config.Postgres)
}

func testClientCapacityUncertaintyIsAudited(t *testing.T, driver config.DatabaseDriver) {
	t.Helper()
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	var f fixture
	if driver == config.Postgres {
		f = newPostgresFixture(t)
	} else {
		f = newFixture(t)
	}
	if _, err := f.db.Exec(`INSERT INTO managed_workspace_limits (workspace_id, client_limit) VALUES ($1, 0)`, f.workspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.Create(f.ctx, f.owner, f.workspaceID, Input{DisplayName: "At limit"}, identity.AuditContext{}); !errors.Is(err, identity.ErrManagedClientCapacity) {
		t.Fatalf("ordinary capacity refusal: %v", err)
	}
	var count int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE event_type = 'workspace.capacity.uncertain' AND workspace_id = $1`, f.workspaceID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("ordinary refusal reported uncertainty: count=%d error=%v", count, err)
	}
	if _, err := f.db.Exec(`DELETE FROM managed_workspace_capacity_revision WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := f.db.Exec(`INSERT INTO managed_workspace_capacity_revision (id, revision) VALUES (1, 0)`); err != nil {
			t.Error(err)
		}
	})
	if _, err := f.service.Create(f.ctx, f.owner, f.workspaceID, Input{DisplayName: "Blocked"}, identity.AuditContext{}); !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) {
		t.Fatalf("uncertain accounting: %v", err)
	}
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE event_type = 'workspace.capacity.uncertain' AND workspace_id = $1`, f.workspaceID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("uncertainty audit: count=%d error=%v", count, err)
	}
	if !strings.Contains(logs.String(), "workspace capacity accounting uncertain") {
		t.Fatalf("missing operator alert: %s", logs.String())
	}
}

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

func TestManagedClientLimitChangeRaceSQLite(t *testing.T) {
	testManagedClientLimitChangeRace(t, newFixture(t), config.SQLite)
}

func TestManagedClientLimitChangeRacePostgres(t *testing.T) {
	testManagedClientLimitChangeRace(t, newPostgresFixture(t), config.Postgres)
}

func testManagedClientLimitChangeRace(t *testing.T, f fixture, driver config.DatabaseDriver) {
	t.Helper()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var child identity.WorkspaceID
	if err := f.db.QueryRowContext(f.ctx, `INSERT INTO workspaces (name, created_at) VALUES ($1, $2) RETURNING id`, "Child", now).Scan(&child); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(f.ctx, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES ($1, $2, 'owner', $3)`, child, f.owner.UserID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.ExecContext(f.ctx, `INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, grants, created_at) VALUES ($1, $2, $3, $4)`, child, f.workspaceID, `{"limits":{"exercise":true,"delegate":true}}`, now); err != nil {
		t.Fatal(err)
	}
	childActor := principalFor(t, f.auth, f.owner.UserID, child, identity.ResourcesWrite)
	one, zero := int64(1), int64(0)
	if err := f.auth.SetManagedLimits(f.ctx, f.owner, child, identity.ManagedWorkspaceLimits{Clients: &zero}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.Create(f.ctx, childActor, child, Input{DisplayName: "After reduction"}, identity.AuditContext{}); !errors.Is(err, identity.ErrManagedClientCapacity) {
		t.Fatalf("reduction before admission: %v", err)
	}
	if err := f.auth.SetManagedLimits(f.ctx, f.owner, child, identity.ManagedWorkspaceLimits{Clients: &one}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	admitted, err := f.service.Create(f.ctx, childActor, child, Input{DisplayName: "Before reduction"}, identity.AuditContext{})
	if err != nil {
		t.Fatalf("admission before reduction: %v", err)
	}
	if err := f.auth.SetManagedLimits(f.ctx, f.owner, child, identity.ManagedWorkspaceLimits{Clients: &zero}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.Get(f.ctx, childActor, child, admitted.ID); err != nil {
		t.Fatalf("reduction removed admitted client: %v", err)
	}
	if _, err := f.service.Create(f.ctx, childActor, child, Input{DisplayName: "Blocked after reduction"}, identity.AuditContext{}); !errors.Is(err, identity.ErrManagedClientCapacity) {
		t.Fatalf("growth after reduction: %v", err)
	}
	if err := f.service.Delete(f.ctx, childActor, child, admitted.ID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if err := f.auth.SetManagedLimits(f.ctx, f.owner, child, identity.ManagedWorkspaceLimits{Clients: &one}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	created := make(chan error, 1)
	changed := make(chan error, 1)
	go func() {
		<-start
		_, err := NewService(f.db, driver, f.auth, 50).Create(f.ctx, childActor, child, Input{DisplayName: "Racing"}, identity.AuditContext{})
		created <- err
	}()
	go func() {
		<-start
		changed <- f.auth.SetManagedLimits(f.ctx, f.owner, child, identity.ManagedWorkspaceLimits{Clients: &zero}, identity.AuditContext{})
	}()
	close(start)
	createErr, changeErr := <-created, <-changed
	if changeErr != nil {
		var state interface{ SQLState() string }
		if !errors.As(changeErr, &state) || state.SQLState() != "40001" {
			t.Fatalf("limit update: %v", changeErr)
		}
		if err := f.auth.SetManagedLimits(f.ctx, f.owner, child, identity.ManagedWorkspaceLimits{Clients: &zero}, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
	}
	if createErr != nil && !errors.Is(createErr, identity.ErrManagedClientCapacity) && !errors.Is(createErr, identity.ErrManagedWorkspaceCapacityUncertain) {
		t.Fatalf("admission: %v", createErr)
	}
	if _, err := f.service.Create(f.ctx, childActor, child, Input{DisplayName: "After reduction"}, identity.AuditContext{}); !errors.Is(err, identity.ErrManagedClientCapacity) {
		t.Fatalf("growth after reduction: %v", err)
	}
}
