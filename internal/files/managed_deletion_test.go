package files

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestDeletedWorkspaceRetainsFileReservationsSQLite(t *testing.T) {
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(context.Background(), identity.BootstrapInput{Email: "retained@example.com", Password: "long-enough-password", WorkspaceName: "Root"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	testDeletedWorkspaceRetainsFileReservations(t, db, config.SQLite, auth, owner.UserID)
}

func TestDeletedWorkspaceRetainsFileReservationsPostgres(t *testing.T) {
	db := testdb.Postgres(t)
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(context.Background(), identity.BootstrapInput{Email: "retained@example.com", Password: "long-enough-password", WorkspaceName: "Root"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	testDeletedWorkspaceRetainsFileReservations(t, db, config.Postgres, auth, owner.UserID)
}

func testDeletedWorkspaceRetainsFileReservations(t *testing.T, db *sql.DB, driver config.DatabaseDriver, auth *identity.Service, user identity.UserID) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var root, deleted, promoted identity.WorkspaceID
	for _, workspace := range []*identity.WorkspaceID{&root, &deleted, &promoted} {
		if err := db.QueryRowContext(ctx, `INSERT INTO workspaces (name, created_at) VALUES ($1, $2) RETURNING id`, "Retained accounting", now).Scan(workspace); err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES ($1, $2, 'owner', $3)`, *workspace, user, now); err != nil {
			t.Fatal(err)
		}
	}
	for _, workspace := range []identity.WorkspaceID{deleted, promoted} {
		if _, err := db.ExecContext(ctx, `INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES ($1, $2, $3)`, workspace, root, now); err != nil {
			t.Fatal(err)
		}
	}
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, driver, auth, store, 100, 100, 0, "")
	deletedActor, err := auth.Authorize(ctx, user, deleted, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	promotedActor, err := auth.Authorize(ctx, user, promoted, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	reservation, err := service.Initiate(ctx, deletedActor, deleted, InitiateInput{OriginalName: "pending.txt", Size: 5}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Initiate(ctx, promotedActor, promoted, InitiateInput{OriginalName: "promoted.txt", Size: 3}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO managed_workspace_limits (workspace_id, retained_file_bytes_limit) VALUES ($1, 8) ON CONFLICT (workspace_id) DO UPDATE SET retained_file_bytes_limit = 8`, root); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO managed_workspace_deletions (workspace_id, original_manager_id, deleted_at, recovery_deadline) VALUES ($1, $2, $3, $4)`, deleted, root, now, time.Now().Add(30*24*time.Hour).UTC().Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Initiate(ctx, promotedActor, promoted, InitiateInput{OriginalName: "blocked.txt", Size: 1}, identity.AuditContext{}); !errors.Is(err, ErrLimit) {
		t.Fatalf("retained reservation not charged: %v", err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE managed_workspace_limits SET retained_file_bytes_limit = 9 WHERE workspace_id = $1`, root); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Initiate(ctx, promotedActor, promoted, InitiateInput{OriginalName: "one.txt", Size: 1}, identity.AuditContext{}); err != nil {
		t.Fatalf("promoted child counted twice: %v", err)
	}
	if _, err := service.CleanupStaleFiles(ctx, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	var size int64
	var status FileStatus
	if err := db.QueryRowContext(ctx, `SELECT size, status FROM files WHERE id = $1`, reservation.ID).Scan(&size, &status); err != nil || size != 5 || status != Pending {
		t.Fatalf("reservation after cleanup = %d, %s, %v", size, status, err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM managed_workspace_deletions WHERE workspace_id = $1`, deleted); err != nil {
		t.Fatal(err)
	}
	if _, err := service.PutContent(ctx, deletedActor, deleted, reservation.ID, strings.NewReader("hello"), identity.AuditContext{}); err != nil {
		t.Fatalf("reserved upload after restoration: %v", err)
	}
	unpublished, err := service.Initiate(ctx, deletedActor, deleted, InitiateInput{OriginalName: "unpublished.txt", Size: 1}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO managed_workspace_deletions (workspace_id, original_manager_id, deleted_at, recovery_deadline, cleanup_started_at) VALUES ($1, $2, $3, $3, $3)`, deleted, root, now); err != nil {
		t.Fatal(err)
	}
	_, closeStage, err := store.Stage(ctx, service.storedObjectKey(reservation))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if closeStage != nil {
			if err := closeStage(); err != nil {
				t.Error(err)
			}
		}
	}()
	if err := service.CleanupExpiredWorkspaces(ctx); err == nil {
		t.Fatal("cleanup succeeded while a writer held the staging fence")
	}
	var cleaned bool
	if err := db.QueryRowContext(ctx, `SELECT size, status, cleaned_at IS NOT NULL FROM files WHERE id = $1`, unpublished.ID).Scan(&size, &status, &cleaned); err != nil || size != 0 || status != Failed || !cleaned {
		t.Fatalf("unpublished cleanup = %d, %s, %t, %v", size, status, cleaned, err)
	}
	err = closeStage()
	closeStage = nil
	if err != nil {
		t.Fatal(err)
	}
	service.store = failingFenceStore{ObjectStore: store}
	if err := service.CleanupExpiredWorkspaces(ctx); !errors.Is(err, ErrNotSupported) {
		t.Fatalf("unconfirmed cleanup = %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT size FROM files WHERE id = $1`, reservation.ID).Scan(&size); err != nil || size != 5 {
		t.Fatalf("failed cleanup released reservation: %d, %v", size, err)
	}
	if _, err := store.Head(ctx, service.storedObjectKey(reservation)); err != nil {
		t.Fatalf("failed cleanup removed object: %v", err)
	}
	service.store = store
	if err := service.CleanupExpiredWorkspaces(ctx); err != nil {
		t.Fatalf("cleanup retry: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT size FROM files WHERE id = $1`, reservation.ID).Scan(&size); err != nil || size != 0 {
		t.Fatalf("confirmed cleanup retained charge: %d, %v", size, err)
	}
	if _, err := store.Head(ctx, service.storedObjectKey(reservation)); !errors.Is(err, ErrObjectNotFound) {
		t.Fatalf("confirmed cleanup left object: %v", err)
	}
	if err := service.CleanupExpiredWorkspaces(ctx); err != nil {
		t.Fatalf("repeated cleanup: %v", err)
	}
}

type failingFenceStore struct{ ObjectStore }

func (failingFenceStore) FenceAndDelete(context.Context, string) error {
	return ErrNotSupported
}
