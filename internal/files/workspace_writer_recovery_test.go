package files

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"io"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func TestWorkspaceWriterRecoverySQLite(t *testing.T) {
	testWorkspaceWriterRecovery(t, openTestDB(t), config.SQLite)
}

func TestWorkspaceWriterRecoveryPostgres(t *testing.T) {
	baseURL := os.Getenv("POSTGRES_TEST_URL")
	if baseURL == "" {
		t.Skip("POSTGRES_TEST_URL is not set")
	}
	ctx := context.Background()
	admin, err := database.Open(ctx, config.Database{Driver: config.Postgres, URL: baseURL, MaxOpenConns: 2, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close() })
	var suffix [6]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		t.Fatal(err)
	}
	name := "writer_recovery_" + hex.EncodeToString(suffix[:])
	if _, err := admin.ExecContext(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = admin.ExecContext(context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
	})
	parsed, err := url.Parse(baseURL)
	if err != nil {
		t.Fatal(err)
	}
	parsed.Path = "/" + name
	db, err := database.Open(ctx, config.Database{Driver: config.Postgres, URL: parsed.String(), MaxOpenConns: 6, MaxIdleConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, config.Postgres); err != nil {
		t.Fatal(err)
	}
	testWorkspaceWriterRecovery(t, db, config.Postgres)
}

func testWorkspaceWriterRecovery(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "resume@example.com", Password: "long-enough-password", WorkspaceName: "Manager"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var workspace identity.WorkspaceID
	if err := db.QueryRowContext(ctx, `INSERT INTO workspaces (name, created_at) VALUES ($1, $2) RETURNING id`, "Managed", now).Scan(&workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES ($1, $2, 'owner', $3)`, workspace, owner.UserID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES ($1, $2, $3)`, workspace, owner.WorkspaceID, now); err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, workspace, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	deleteActor, err := auth.Authorize(ctx, owner.UserID, workspace, identity.WorkspaceDelete)
	if err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	recovery, err := auth.AuthenticateRecoverySession(ctx, session.Secret)
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, driver, auth, store, 100, 100, 0, "")
	pending, err := service.Initiate(ctx, actor, workspace, InitiateInput{OriginalName: "reserved.txt", Size: 5}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	ambiguous, err := service.Initiate(ctx, actor, workspace, InitiateInput{OriginalName: "ambiguous.txt", Size: 2}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE files SET writer_started = 1, writer_token = 'old', object_write_started = 1, staging_removed = 1 WHERE id = $1`, ambiguous.ID); err != nil {
		t.Fatal(err)
	}
	reader := &eofSignalReader{reader: strings.NewReader("hello"), done: make(chan struct{})}
	results := make(chan error, 1)
	service.finalizationMu.Lock()
	go func() {
		_, err := service.UploadIdentified(ctx, actor, workspace, "stream.txt", reader, "resume-stream", testFileDigest("hello"), identity.AuditContext{})
		results <- err
	}()
	<-reader.done
	preview, err := auth.PreviewWorkspaceDeletion(ctx, deleteActor)
	if err != nil {
		service.finalizationMu.Unlock()
		t.Fatal(err)
	}
	if err := auth.DeleteWorkspace(ctx, deleteActor, preview.ConsequenceToken, identity.AuditContext{}); err != nil {
		service.finalizationMu.Unlock()
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO managed_workspace_limits (workspace_id, retained_file_bytes_limit) VALUES ($1, 1)`, owner.WorkspaceID); err != nil {
		service.finalizationMu.Unlock()
		t.Fatal(err)
	}
	if err := auth.RestoreWorkspace(ctx, recovery, workspace, identity.AuditContext{}); err != nil {
		service.finalizationMu.Unlock()
		t.Fatal(err)
	}
	if _, err := service.UploadIdentified(ctx, actor, workspace, "stream.txt", strings.NewReader("hello"), "resume-stream", testFileDigest("hello"), identity.AuditContext{}); !errors.Is(err, ErrNotReady) {
		service.finalizationMu.Unlock()
		t.Fatalf("new writer claimed live stage: %v", err)
	}
	service.finalizationMu.Unlock()
	if err := <-results; err == nil {
		t.Fatal("pre-deletion writer published after restoration")
	}
	var key string
	if err := db.QueryRowContext(ctx, `SELECT object_key FROM files WHERE workspace_id = $1 AND original_name = 'stream.txt'`, workspace).Scan(&key); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Head(ctx, key); !errors.Is(err, ErrObjectNotFound) {
		t.Fatalf("fenced writer left an object: %v", err)
	}
	if _, err := service.PutContent(ctx, actor, workspace, pending.ID, strings.NewReader("hello"), identity.AuditContext{}); err != nil {
		t.Fatalf("unstarted reservation did not resume over limit: %v", err)
	}
	if _, err := service.UploadIdentified(ctx, actor, workspace, "stream.txt", strings.NewReader("hello"), "resume-stream", testFileDigest("hello"), identity.AuditContext{}); err != nil {
		t.Fatalf("fenced stream did not resume its reservation: %v", err)
	}
	if _, err := service.PutContent(ctx, actor, workspace, ambiguous.ID, strings.NewReader("hi"), identity.AuditContext{}); !errors.Is(err, ErrNotReady) {
		t.Fatalf("ambiguous prior PUT was retried: %v", err)
	}
	var bytes int64
	if err := db.QueryRowContext(ctx, `SELECT SUM(size) FROM files WHERE workspace_id = $1`, workspace).Scan(&bytes); err != nil || bytes != 12 {
		t.Fatalf("retained bytes = %d, %v; want 12", bytes, err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE managed_workspace_limits SET retained_file_bytes_limit = 100 WHERE workspace_id = $1`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	reader2 := &interruptedWorkspaceReader{ready: make(chan struct{}), resume: make(chan struct{})}
	go func() {
		_, err := service.UploadIdentified(ctx, actor, workspace, "interrupted.txt", reader2, "resume-interrupted", testFileDigest("hello"), identity.AuditContext{})
		results <- err
	}()
	<-reader2.ready
	preview, err = auth.PreviewWorkspaceDeletion(ctx, deleteActor)
	if err != nil {
		close(reader2.resume)
		t.Fatal(err)
	}
	if err := auth.DeleteWorkspace(ctx, deleteActor, preview.ConsequenceToken, identity.AuditContext{}); err != nil {
		close(reader2.resume)
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE managed_workspace_limits SET retained_file_bytes_limit = 1 WHERE workspace_id = $1`, owner.WorkspaceID); err != nil {
		close(reader2.resume)
		t.Fatal(err)
	}
	if err := auth.RestoreWorkspace(ctx, recovery, workspace, identity.AuditContext{}); err != nil {
		close(reader2.resume)
		t.Fatal(err)
	}
	close(reader2.resume)
	if err := <-results; !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("interrupted old writer = %v", err)
	}
	if _, err := service.UploadIdentified(ctx, actor, workspace, "interrupted.txt", strings.NewReader("hello"), "resume-interrupted", testFileDigest("hello"), identity.AuditContext{}); err != nil {
		t.Fatalf("old writer failure invalidated restored reservation: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT SUM(size) FROM files WHERE workspace_id = $1`, workspace).Scan(&bytes); err != nil || bytes != 17 {
		t.Fatalf("retried retained bytes = %d, %v; want 17", bytes, err)
	}
	testWorkspaceFileFinalization(t, db, auth, service, store, owner.WorkspaceID, owner.UserID)
}

type interruptedWorkspaceReader struct {
	sent   bool
	ready  chan struct{}
	resume chan struct{}
}

func (r *interruptedWorkspaceReader) Read(p []byte) (int, error) {
	if !r.sent {
		r.sent = true
		return copy(p, "hello"), nil
	}
	close(r.ready)
	<-r.resume
	return 0, io.ErrUnexpectedEOF
}

func testWorkspaceFileFinalization(t *testing.T, db *sql.DB, auth *identity.Service, service *Service, store ObjectStore, manager identity.WorkspaceID, user identity.UserID) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()
	var workspace identity.WorkspaceID
	if err := db.QueryRowContext(ctx, `INSERT INTO workspaces (name, created_at) VALUES ($1, $2) RETURNING id`, "Cleanup", now.Format(time.RFC3339Nano)).Scan(&workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES ($1, $2, 'owner', $3)`, workspace, user, now.Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES ($1, $2, $3)`, workspace, manager, now.Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE managed_workspace_limits SET retained_file_bytes_limit = 100 WHERE workspace_id = $1`, manager); err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, user, workspace, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	deleteActor, err := auth.Authorize(ctx, user, workspace, identity.WorkspaceDelete)
	if err != nil {
		t.Fatal(err)
	}
	ready, err := service.Upload(ctx, actor, workspace, "ready.txt", strings.NewReader("hello"), identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Initiate(ctx, actor, workspace, InitiateInput{OriginalName: "pending.txt", Size: 3}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	preview, err := auth.PreviewWorkspaceDeletion(ctx, deleteActor)
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.DeleteWorkspace(ctx, deleteActor, preview.ConsequenceToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE managed_workspace_deletions SET recovery_deadline = $1 WHERE workspace_id = $2`, now.Add(-time.Hour).Format(time.RFC3339Nano), workspace); err != nil {
		t.Fatal(err)
	}
	if err := auth.BeginExpiredWorkspaceCleanup(ctx); err != nil {
		t.Fatal(err)
	}
	if err := auth.FinalizeExpiredWorkspaceCleanup(ctx); !errors.Is(err, identity.ErrWorkspaceCleanupPending) {
		t.Fatalf("finalization before file removal: %v", err)
	}
	var count int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM workspaces WHERE id = $1`, workspace).Scan(&count); err != nil || count != 1 {
		t.Fatalf("workspace finalized before file removal: %d, %v", count, err)
	}
	if err := service.CleanupExpiredWorkspaces(ctx); err != nil {
		t.Fatal(err)
	}
	if err := auth.FinalizeExpiredWorkspaceCleanup(ctx); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM workspaces WHERE id = $1`, workspace).Scan(&count); err != nil || count != 0 {
		t.Fatalf("workspace not finalized after file removal: %d, %v", count, err)
	}
	if _, err := store.Head(ctx, service.storedObjectKey(ready)); !errors.Is(err, ErrObjectNotFound) {
		t.Fatalf("finalized workspace retained object: %v", err)
	}
}
