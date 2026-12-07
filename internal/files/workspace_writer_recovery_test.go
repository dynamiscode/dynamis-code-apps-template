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
	"os/exec"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/files/filestest"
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
	if driver == config.Postgres {
		testClaimWaitsForDeletion(t, db, auth, service, workspace, owner.WorkspaceID, pending.ID)
	}
	abandon := func(name, content string, reserved int64) File {
		t.Helper()
		file, err := service.Initiate(ctx, actor, workspace, InitiateInput{OriginalName: name, Size: reserved}, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := service.claimWriter(ctx, file.ID); err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestAbandonedWorkspaceStageProcess$")
		cmd.Env = append(os.Environ(), "DCS305_STAGE_ROOT="+store.root, "DCS305_STAGE_KEY="+service.storedObjectKey(file), "DCS305_STAGE_CONTENT="+content)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("abandoned stage process: %v: %s", err, output)
		}
		return file
	}
	crashed := abandon("crashed.txt", "data", 4)
	markedCrash := abandon("marked-crash.txt", "data", 4)
	var markedToken string
	if err := db.QueryRowContext(ctx, `SELECT writer_token FROM files WHERE id = $1`, markedCrash.ID).Scan(&markedToken); err != nil {
		t.Fatal(err)
	}
	if err := service.markObjectWriteStarted(ctx, markedCrash.ID, markedToken); err != nil {
		t.Fatal(err)
	}
	markedClean, err := service.Initiate(ctx, actor, workspace, InitiateInput{OriginalName: "marked-clean.txt", Size: 4}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cleanToken, err := service.claimWriter(ctx, markedClean.ID)
	if err != nil {
		t.Fatal(err)
	}
	cleanStage, closeClean, err := store.Stage(ctx, service.storedObjectKey(markedClean))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cleanStage.WriteString("data"); err != nil {
		t.Fatal(err)
	}
	if err := service.markObjectWriteStarted(ctx, markedClean.ID, cleanToken); err != nil {
		t.Fatal(err)
	}
	service.finishStage(ctx, markedClean.ID, cleanToken, closeClean)
	oversized := abandon("oversized.txt", "big", 2)
	s3Store, err := newS3Store(ctx, s3TestStorage(filestest.S3Endpoint(t)))
	if err != nil {
		t.Fatal(err)
	}
	s3Service := NewService(db, driver, auth, s3Store, 100, 100, 0, "s3-recovery")
	s3Pending, err := s3Service.Initiate(ctx, actor, workspace, InitiateInput{OriginalName: "s3-pending.txt", Size: 3}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	s3Token, err := s3Service.claimWriter(ctx, s3Pending.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := s3Service.markObjectWriteStarted(ctx, s3Pending.ID, s3Token); err != nil {
		t.Fatal(err)
	}
	ambiguous, err := service.Initiate(ctx, actor, workspace, InitiateInput{OriginalName: "ambiguous.txt", Size: 2}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE files SET writer_started = 1, writer_token = 'old', object_write_started = 1, staging_removed = 1 WHERE id = $1`, ambiguous.ID); err != nil {
		t.Fatal(err)
	}
	if err := store.Put(ctx, service.storedObjectKey(ambiguous), strings.NewReader("hi"), 2, "text/plain"); err != nil {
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
	if _, err := service.PutContent(ctx, actor, workspace, crashed.ID, strings.NewReader("data"), identity.AuditContext{}); err != nil {
		t.Fatalf("crashed local writer did not resume: %v", err)
	}
	if _, err := service.PutContent(ctx, actor, workspace, markedCrash.ID, strings.NewReader("data"), identity.AuditContext{}); err != nil {
		t.Fatalf("marked crashed writer did not resume: %v", err)
	}
	if _, err := service.PutContent(ctx, actor, workspace, markedClean.ID, strings.NewReader("data"), identity.AuditContext{}); err != nil {
		t.Fatalf("marked writer with removed stage did not resume: %v", err)
	}
	if _, err := s3Service.PutContent(ctx, actor, workspace, s3Pending.ID, strings.NewReader("s3!"), identity.AuditContext{}); !errors.Is(err, ErrNotReady) {
		t.Fatalf("unproven S3 writer resumed: %v", err)
	}
	if _, err := service.UploadIdentified(ctx, actor, workspace, "stream.txt", strings.NewReader("hello"), "resume-stream", testFileDigest("hello"), identity.AuditContext{}); err != nil {
		t.Fatalf("fenced stream did not resume its reservation: %v", err)
	}
	var bytes int64
	if err := db.QueryRowContext(ctx, `SELECT SUM(size) FROM files WHERE workspace_id = $1`, workspace).Scan(&bytes); err != nil || bytes != 29 {
		t.Fatalf("retained bytes = %d, %v; want 29", bytes, err)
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
	if err := db.QueryRowContext(ctx, `SELECT SUM(size) FROM files WHERE workspace_id = $1`, workspace).Scan(&bytes); err != nil || bytes != 34 {
		t.Fatalf("retried retained bytes = %d, %v; want 34", bytes, err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE managed_workspace_limits SET retained_file_bytes_limit = 100 WHERE workspace_id = $1`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	contended, err := service.Initiate(ctx, actor, workspace, InitiateInput{OriginalName: "contended.txt", Size: 3}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	_, releaseStage, err := store.Stage(ctx, service.storedObjectKey(contended))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.PutContent(ctx, actor, workspace, contended.ID, strings.NewReader("hey"), identity.AuditContext{}); !errors.Is(err, ErrNotReady) {
		t.Fatalf("contended stage = %v", err)
	}
	if err := releaseStage(); err != nil {
		t.Fatal(err)
	}
	if _, err := service.PutContent(ctx, actor, workspace, contended.ID, strings.NewReader("hey"), identity.AuditContext{}); err != nil {
		t.Fatalf("contended reservation did not retry: %v", err)
	}
	testWorkspaceFileFinalization(t, db, auth, service, store, owner.WorkspaceID, owner.UserID)
	if driver == config.Postgres {
		testPutMarkerLosesDeletionRace(t, db, auth, service, store, recovery, owner.WorkspaceID, owner.UserID)
	}
	if _, err := service.PutContent(ctx, actor, workspace, ambiguous.ID, strings.NewReader("hi"), identity.AuditContext{}); !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) {
		t.Fatalf("ambiguous local object was retried: %v", err)
	}
	if _, err := store.Head(ctx, service.storedObjectKey(ambiguous)); err != nil {
		t.Fatalf("ambiguous local object was removed: %v", err)
	}
	if _, err := service.PutContent(ctx, actor, workspace, oversized.ID, strings.NewReader("ok"), identity.AuditContext{}); !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) {
		t.Fatalf("oversized abandoned stage = %v", err)
	}
	stagePath, err := store.path(service.storedObjectKey(oversized))
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(stagePath + ".stage")
	if err != nil || string(data) != "big" {
		t.Fatalf("unverified stage was removed: %q, %v", data, err)
	}
	var uncertain bool
	if err := db.QueryRowContext(ctx, `SELECT size, accounting_uncertain FROM files WHERE id = $1`, oversized.ID).Scan(&bytes, &uncertain); err != nil || bytes != 2 || !uncertain {
		t.Fatalf("unverified stage accounting = %d, %t, %v", bytes, uncertain, err)
	}
	var alerts int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_events WHERE workspace_id = $1 AND event_type = 'workspace.capacity.uncertain'`, workspace).Scan(&alerts); err != nil || alerts == 0 {
		t.Fatalf("missing uncertainty audit: %d, %v", alerts, err)
	}
	if _, err := service.Initiate(ctx, actor, workspace, InitiateInput{OriginalName: "blocked.txt", Size: 1}, identity.AuditContext{}); !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) {
		t.Fatalf("unverified stage did not block growth: %v", err)
	}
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

func testClaimWaitsForDeletion(t *testing.T, db *sql.DB, auth *identity.Service, service *Service, workspace, manager identity.WorkspaceID, file FileID) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := auth.LockManagedWorkspaceGraphInTx(ctx, tx); err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() {
		_, err := service.claimWriter(ctx, file)
		result <- err
	}()
	for {
		var waiting bool
		err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname = current_database() AND pid <> pg_backend_pid() AND wait_event_type = 'Lock' AND query LIKE '%managed_workspace_capacity_revision%')`).Scan(&waiting)
		if err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		select {
		case err := <-result:
			t.Fatalf("claim did not wait for graph lock: %v", err)
		case <-ctx.Done():
			t.Fatal("claim did not reach graph lock")
		case <-time.After(10 * time.Millisecond):
		}
	}
	now := time.Now().UTC()
	if _, err := tx.ExecContext(ctx, `INSERT INTO managed_workspace_deletions (workspace_id, original_manager_id, deleted_at, recovery_deadline) VALUES ($1, $2, $3, $4)`, workspace, manager, now.Format(time.RFC3339Nano), now.Add(time.Hour).Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE files SET writer_fenced = 1 WHERE id = $1`, file); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := <-result; err == nil {
		t.Fatal("claim succeeded after deletion won the lock")
	}
	var started, fenced bool
	if err := db.QueryRowContext(ctx, `SELECT writer_started, writer_fenced FROM files WHERE id = $1`, file).Scan(&started, &fenced); err != nil || started || !fenced {
		t.Fatalf("deletion fence lost: started=%t fenced=%t err=%v", started, fenced, err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM managed_workspace_deletions WHERE workspace_id = $1`, workspace); err != nil {
		t.Fatal(err)
	}
}

func TestAbandonedWorkspaceStageProcess(t *testing.T) {
	root := os.Getenv("DCS305_STAGE_ROOT")
	if root == "" {
		t.Skip("subprocess fixture")
	}
	store, err := newLocalStore(root)
	if err != nil {
		t.Fatal(err)
	}
	stage, _, err := store.Stage(context.Background(), os.Getenv("DCS305_STAGE_KEY"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := stage.WriteString(os.Getenv("DCS305_STAGE_CONTENT")); err != nil {
		t.Fatal(err)
	}
	if err := stage.Sync(); err != nil {
		t.Fatal(err)
	}
	os.Exit(0)
}

func testPutMarkerLosesDeletionRace(t *testing.T, db *sql.DB, auth *identity.Service, service *Service, store *localStore, recovery identity.Principal, manager identity.WorkspaceID, user identity.UserID) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	now := time.Now().UTC()
	var workspace identity.WorkspaceID
	if err := db.QueryRowContext(ctx, `INSERT INTO workspaces (name, created_at) VALUES ($1, $2) RETURNING id`, "Marker race", now.Format(time.RFC3339Nano)).Scan(&workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES ($1, $2, 'owner', $3)`, workspace, user, now.Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES ($1, $2, $3)`, workspace, manager, now.Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, user, workspace, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	reader := &eofSignalReader{reader: strings.NewReader("hello"), done: make(chan struct{})}
	result := make(chan error, 1)
	service.finalizationMu.Lock()
	locked := true
	defer func() {
		if locked {
			service.finalizationMu.Unlock()
		}
	}()
	go func() {
		_, err := service.UploadIdentified(ctx, actor, workspace, "marker-race.txt", reader, "marker-race", testFileDigest("hello"), identity.AuditContext{})
		result <- err
	}()
	<-reader.done
	var file FileID
	var key, oldToken string
	if err := db.QueryRowContext(ctx, `SELECT id, object_key, writer_token FROM files WHERE workspace_id = $1`, workspace).Scan(&file, &key, &oldToken); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := auth.LockManagedWorkspaceGraphInTx(ctx, tx); err != nil {
		t.Fatal(err)
	}
	service.finalizationMu.Unlock()
	locked = false
	for {
		var marked, waiting bool
		if err := db.QueryRowContext(ctx, `SELECT object_write_started FROM files WHERE id = $1`, file).Scan(&marked); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname = current_database() AND pid <> pg_backend_pid() AND wait_event_type = 'Lock' AND query LIKE '%managed_workspace_capacity_revision%')`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if marked && waiting {
			break
		}
		select {
		case err := <-result:
			t.Fatalf("writer did not wait after marking PUT: %v", err)
		case <-ctx.Done():
			t.Fatal("writer did not reach the marked-PUT interleaving")
		case <-time.After(10 * time.Millisecond):
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO managed_workspace_deletions (workspace_id, original_manager_id, original_grants, deleted_at, recovery_deadline) VALUES ($1, $2, '{}', $3, $4)`, workspace, manager, now.Format(time.RFC3339Nano), now.Add(time.Hour).Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO managed_workspace_deletion_owners (workspace_id, user_id) VALUES ($1, $2)`, workspace, user); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE files SET writer_fenced = 1 WHERE workspace_id = $1 AND status = 'pending'`, workspace); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := <-result; err == nil {
		t.Fatal("writer published after deletion won the graph lock")
	}
	if _, err := store.Head(ctx, key); !errors.Is(err, ErrObjectNotFound) {
		t.Fatalf("old writer published an object: %v", err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE managed_workspace_limits SET retained_file_bytes_limit = 1 WHERE workspace_id = $1`, manager); err != nil {
		t.Fatal(err)
	}
	if err := auth.RestoreWorkspace(ctx, recovery, workspace, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	restored, err := service.UploadIdentified(ctx, actor, workspace, "marker-race.txt", strings.NewReader("hello"), "marker-race", testFileDigest("hello"), identity.AuditContext{})
	if err != nil {
		t.Fatalf("marked reservation did not resume: %v", err)
	}
	var newToken string
	if err := db.QueryRowContext(ctx, `SELECT writer_token FROM files WHERE id = $1`, file).Scan(&newToken); err != nil || restored.ID != file || newToken == oldToken {
		t.Fatalf("restored identity id=%v token changed=%t err=%v", restored.ID, newToken != oldToken, err)
	}
}
