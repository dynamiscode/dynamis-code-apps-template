package identity

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestManagedLimitsRevisionRaceSQLite(t *testing.T) {
	for _, existing := range []bool{false, true} {
		name := "missing"
		if existing {
			name = "existing"
		}
		t.Run(name, func(t *testing.T) {
			s, db := newTestService(t)
			db.SetMaxOpenConns(4)
			testManagedLimitsRevisionRace(t, s, db, existing)
		})
	}
}

func TestManagedLimitsRevisionRacePostgres(t *testing.T) {
	for _, existing := range []bool{false, true} {
		name := "missing"
		if existing {
			name = "existing"
		}
		t.Run(name, func(t *testing.T) {
			db := testdb.Postgres(t)
			s, err := NewService(db, config.Postgres)
			if err != nil {
				t.Fatal(err)
			}
			testManagedLimitsRevisionRace(t, s, db, existing)
		})
	}
}

func testManagedLimitsRevisionRace(t *testing.T, s *Service, db *sql.DB, existing bool) {
	t.Helper()
	ctx := context.Background()
	owner := bootstrapOwner(t, s)
	actor := mustAuthorize(t, s, owner.UserID, owner.WorkspaceID, WorkspaceUpdate)
	var child WorkspaceID
	if err := s.queryRow(ctx, db, `INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, "Child", timestamp(s.now())).Scan(&child); err != nil {
		t.Fatal(err)
	}
	if _, err := s.exec(ctx, db, `INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, child, owner.WorkspaceID, timestamp(s.now()), encodeManagementGrants(ManagementGrants{Limits: ManagementRight{Exercise: true}})); err != nil {
		t.Fatal(err)
	}
	if existing {
		if _, err := s.exec(ctx, db, `INSERT INTO managed_workspace_limits (workspace_id, membership_limit) VALUES (?, 1)`, child); err != nil {
			t.Fatal(err)
		}
	}
	view, err := s.ManagedLimits(ctx, actor, child)
	if err != nil {
		t.Fatal(err)
	}
	guarded, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		t.Fatal(err)
	}
	defer guarded.Rollback()
	var revision int64
	if err := s.queryRow(ctx, guarded, `SELECT COALESCE((SELECT revision FROM managed_limits_revision WHERE workspace_id = ?), 0)`, child).Scan(&revision); err != nil || revision != view.Revision {
		t.Fatalf("guard snapshot = %d, want %d: %v", revision, view.Revision, err)
	}
	legacy, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer legacy.Rollback()
	if _, err := s.exec(ctx, legacy, `INSERT INTO managed_workspace_limits (workspace_id, membership_limit) VALUES (?, 7) ON CONFLICT (workspace_id) DO UPDATE SET membership_limit = excluded.membership_limit`, child); err != nil {
		t.Fatal(err)
	}
	if err := legacy.Commit(); err != nil {
		t.Fatal(err)
	}
	nine := int64(9)
	err = s.setManagedLimitsInTxCompared(ctx, guarded, actor, child, ManagedWorkspaceLimits{Memberships: &nine}, AuditContext{}, false, false, &revision)
	if err == nil {
		err = guarded.Commit()
	}
	if err == nil {
		t.Fatal("guarded save committed over a concurrent legacy write")
	}
	var state interface{ SQLState() string }
	var sqliteError interface{ Code() int }
	if !errors.Is(err, ErrManagedLimitsStale) &&
		!(errors.As(err, &state) && (state.SQLState() == "40001" || state.SQLState() == "40P01")) &&
		!(errors.As(err, &sqliteError) && (sqliteError.Code()&255 == 5 || sqliteError.Code()&255 == 6)) {
		t.Fatalf("unexpected guard failure: %v", err)
	}
	if err := guarded.Rollback(); err != nil && err != sql.ErrTxDone {
		t.Fatal(err)
	}
	var actual int64
	if err := s.queryRow(ctx, db, `SELECT membership_limit FROM managed_workspace_limits WHERE workspace_id = ?`, child).Scan(&actual); err != nil || actual != 7 {
		t.Fatalf("legacy limit = %d, want 7: %v", actual, err)
	}
}
