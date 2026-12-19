package identity

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"testing"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/testdb"
)

func TestWorkspaceCleanupSQLite(t *testing.T) {
	s, _ := newTestService(t)
	testWorkspaceCleanup(t, s)
}

func TestWorkspaceCleanupPostgres(t *testing.T) {
	db := testdb.Postgres(t)
	s, err := NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	testWorkspaceCleanup(t, s)
}

func testWorkspaceCleanup(t *testing.T, s *Service) {
	t.Helper()
	ctx := context.Background()
	workspace := func(name string) WorkspaceID {
		t.Helper()
		var id WorkspaceID
		if err := s.queryRow(ctx, s.db, `INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, name, "2000-01-01T00:00:00Z").Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := s.exec(ctx, s.db, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	parent := workspace("parent")
	child := workspace("child")
	exec(`INSERT INTO managed_workspace_deletions (workspace_id, deleted_at, recovery_deadline, cleanup_started_at) VALUES (?, ?, ?, ?)`, parent, "2000-01-01T00:00:00Z", "2000-01-02T00:00:00Z", "2000-01-03T00:00:00Z")
	var file int64
	if err := s.queryRow(ctx, s.db, `INSERT INTO files (workspace_id, object_key, original_name, size, status, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?) RETURNING id`, parent, "cleanup-object", "file", 12, "failed", "2000", "2000").Scan(&file); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO file_version_lineage (file_id, root_id, version_number) VALUES (?, ?, 1)`, file, file)
	exec(`INSERT INTO browser_file_operations (file_id) VALUES (?)`, file)
	assertRetained := func() {
		t.Helper()
		if err := s.FinalizeExpiredWorkspaceCleanup(ctx); !errors.Is(err, ErrWorkspaceCleanupPending) {
			t.Fatalf("cleanup should remain pending: %v", err)
		}
		var size int
		if err := s.queryRow(ctx, s.db, `SELECT size FROM files WHERE id = ?`, file).Scan(&size); err != nil {
			t.Fatalf("file record lost: %v", err)
		}
	}
	assertRetained()
	exec(`UPDATE files SET size = 0, cleaned_at = ? WHERE id = ?`, "2000-01-03T00:00:00Z", file)
	exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, ?)`, child, parent, "2000")
	assertRetained()
	exec(`DELETE FROM managed_workspace_relationships WHERE workspace_id = ?`, child)
	exec(`INSERT INTO managed_workspace_deletions (workspace_id, original_manager_id, deleted_at, recovery_deadline) VALUES (?, ?, ?, ?)`, child, parent, "2000-01-01T00:00:00Z", "2999-01-01T00:00:00Z")
	assertRetained()
	exec(`DELETE FROM managed_workspace_deletions WHERE workspace_id = ?`, child)

	var foreignFile int64
	if err := s.queryRow(ctx, s.db, `INSERT INTO files (workspace_id, object_key, original_name, size, status, created_at, updated_at, cleaned_at) VALUES (?, ?, ?, 0, 'failed', ?, ?, ?) RETURNING id`, child, "foreign-object", "foreign", "2000", "2000", "2000").Scan(&foreignFile); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO file_version_lineage (file_id, root_id, version_number) VALUES (?, ?, 2)`, foreignFile, file)
	if err := s.FinalizeExpiredWorkspaceCleanup(ctx); err == nil {
		t.Fatal("cleanup removed a file referenced by another workspace")
	}
	var retained int64
	if err := s.queryRow(ctx, s.db, `SELECT file_id FROM file_version_lineage WHERE file_id = ?`, file).Scan(&retained); err != nil {
		t.Fatalf("failed cleanup did not roll back: %v", err)
	}
	exec(`DELETE FROM file_version_lineage WHERE file_id = ?`, foreignFile)
	exec(`DELETE FROM files WHERE id = ?`, foreignFile)

	var wg sync.WaitGroup
	results := make([]error, 2)
	for i := range 2 {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			results[index] = s.FinalizeExpiredWorkspaceCleanup(ctx)
		}(i)
	}
	wg.Wait()
	succeeded := 0
	for i, err := range results {
		if err == nil {
			succeeded++
			continue
		}
		if !isConcurrentWriteConflict(err) {
			t.Fatalf("concurrent cleanup %d: %v", i, err)
		}
	}
	if succeeded == 0 {
		t.Fatalf("no concurrent cleanup succeeded: %v", results)
	}
	if err := s.FinalizeExpiredWorkspaceCleanup(ctx); err != nil {
		t.Fatalf("cleanup retry: %v", err)
	}
	var id int64
	if err := s.queryRow(ctx, s.db, `SELECT id FROM workspaces WHERE id = ?`, parent).Scan(&id); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("workspace retained after cleanup: %v", err)
	}
	if err := s.queryRow(ctx, s.db, `SELECT id FROM files WHERE id = ?`, file).Scan(&id); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("file retained after cleanup: %v", err)
	}
}

func isConcurrentWriteConflict(err error) bool {
	var state interface{ SQLState() string }
	if errors.As(err, &state) && (state.SQLState() == "40001" || state.SQLState() == "40P01") {
		return true
	}
	var sqliteError interface{ Code() int }
	return errors.As(err, &sqliteError) && (sqliteError.Code()&255 == 5 || sqliteError.Code()&255 == 6)
}

func TestWorkspaceCleanupEmptyWorkspace(t *testing.T) {
	s, db := newTestService(t)
	ctx := context.Background()
	workspace := insertWorkspace(t, s, db, "expired")
	if _, err := db.Exec(`INSERT INTO managed_workspace_deletions (workspace_id, deleted_at, recovery_deadline, cleanup_started_at) VALUES (?, ?, ?, ?)`, workspace, "2000-01-01T00:00:00Z", "2000-01-02T00:00:00Z", "2000-01-03T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	if err := s.FinalizeExpiredWorkspaceCleanup(ctx); err != nil {
		t.Fatal(err)
	}
	var id WorkspaceID
	if err := db.QueryRow(`SELECT id FROM workspaces WHERE id = ?`, workspace).Scan(&id); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("empty workspace retained: %v", err)
	}
}
