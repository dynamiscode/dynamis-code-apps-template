package identity

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestManagedFeatureAdmissionRaceSQLite(t *testing.T) {
	s, db := newTestService(t)
	testManagedFeatureAdmissionRace(t, s, db)
}

func TestManagedFeatureAdmissionRacePostgres(t *testing.T) {
	db := testdb.Postgres(t)
	s, err := NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	testManagedFeatureAdmissionRace(t, s, db)
}

func testManagedFeatureAdmissionRace(t *testing.T, s *Service, db *sql.DB) {
	t.Helper()
	ctx := context.Background()
	root := bootstrapOwner(t, s)
	actor := mustAuthorize(t, s, root.UserID, root.WorkspaceID, WorkspaceUpdate)
	var child WorkspaceID
	if err := s.queryRow(ctx, db, `INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, "Child", timestamp(s.now())).Scan(&child); err != nil {
		t.Fatal(err)
	}
	if _, err := s.exec(ctx, db, `INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, child, root.WorkspaceID, timestamp(s.now()), encodeManagementGrants(ManagementGrants{Features: ManagementRight{Exercise: true}})); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	available, err := s.FeatureAvailableInTx(ctx, tx, child, "clients")
	if err != nil || !available {
		t.Fatalf("admission: %v %v", available, err)
	}
	started := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		close(started)
		done <- s.SetManagedFeatureRestriction(ctx, actor, child, "clients", true, AuditContext{})
	}()
	<-started
	select {
	case err := <-done:
		t.Fatalf("restriction passed active admission: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	now := timestamp(s.now())
	if _, err := s.exec(ctx, tx, `INSERT INTO clients (workspace_id, display_name, version, created_at, updated_at) VALUES (?, ?, 1, ?, ?)`, child, "Admitted", now, now); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		var state interface{ SQLState() string }
		if !errors.As(err, &state) || state.SQLState() != "40001" {
			t.Fatalf("restriction failed: %v", err)
		}
		if err := s.SetManagedFeatureRestriction(ctx, actor, child, "clients", true, AuditContext{}); err != nil {
			t.Fatalf("restriction retry: %v", err)
		}
	}
	tx, err = db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	available, err = s.FeatureAvailableInTx(ctx, tx, child, "clients")
	if err != nil || available {
		t.Fatalf("later admission: %v %v", available, err)
	}
}
