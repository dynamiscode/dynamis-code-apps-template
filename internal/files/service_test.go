package files

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/iotest"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func testFileDigest(value string) [sha256.Size]byte {
	return sha256.Sum256([]byte(value))
}

func TestLocalFileLifecycleAndValidation(t *testing.T) {
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(context.Background(), identity.BootstrapInput{
		Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Files",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(filepath.Join(t.TempDir(), "objects"))
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 16, 16, 0, "prefix")
	actor, err := auth.Authorize(context.Background(), owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	file, err := service.Upload(context.Background(), actor, owner.WorkspaceID, "../notes.txt", strings.NewReader("hello"), identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if file.Status != Ready || file.OriginalName != "notes.txt" || file.Size != 5 || file.SHA256 == nil {
		t.Fatalf("file = %+v", file)
	}
	_, reader, err := service.Open(context.Background(), actor, owner.WorkspaceID, file.ID)
	if err != nil {
		t.Fatal(err)
	}
	content, err := io.ReadAll(reader)
	reader.Close()
	if err != nil || string(content) != "hello" {
		t.Fatalf("content = %q, error = %v", content, err)
	}
	otherService := NewService(db, config.SQLite, auth, store, 16, 32, 0, "changed-prefix")
	_, reader, err = otherService.Open(context.Background(), actor, owner.WorkspaceID, file.ID)
	if err != nil {
		t.Fatal(err)
	}
	content, err = io.ReadAll(reader)
	reader.Close()
	if err != nil || string(content) != "hello" {
		t.Fatalf("content after prefix change = %q, error = %v", content, err)
	}
	if _, err := service.Initiate(context.Background(), actor, owner.WorkspaceID, InitiateInput{
		OriginalName: "payload.exe", Size: 5,
	}, identity.AuditContext{}); err != ErrInvalidInput {
		t.Fatalf("unsupported initiated file error = %v, want ErrInvalidInput", err)
	}
	pending, err := service.Initiate(context.Background(), actor, owner.WorkspaceID, InitiateInput{
		OriginalName: "data.csv", Size: 5, ContentType: "text/csv",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Put(context.Background(), service.storedObjectKey(pending), strings.NewReader("123456"), 6, "text/plain"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.PutContent(context.Background(), actor, identity.WorkspaceID(999), pending.ID, strings.NewReader("123456"), identity.AuditContext{}); err != identity.ErrForbidden {
		t.Fatalf("cross-workspace content write error = %v, want forbidden", err)
	}
	if _, err := service.Complete(context.Background(), actor, owner.WorkspaceID, pending.ID, identity.AuditContext{}); err != ErrInvalidInput {
		t.Fatalf("mismatched external object error = %v, want ErrInvalidInput", err)
	}
	if _, err := service.Initiate(context.Background(), actor, owner.WorkspaceID, InitiateInput{
		OriginalName: "blocked.txt", Size: 7, ContentType: "text/plain",
	}, identity.AuditContext{}); err != ErrLimit {
		t.Fatalf("failed object quota error = %v, want ErrLimit", err)
	}
	if _, err := service.Upload(context.Background(), actor, owner.WorkspaceID, "bad.html", strings.NewReader("<html>"), identity.AuditContext{}); err != ErrInvalidInput {
		t.Fatalf("HTML upload error = %v, want ErrInvalidInput", err)
	}
	if _, err := service.CleanupStaleFiles(context.Background(), time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Upload(context.Background(), actor, owner.WorkspaceID, "too.txt", strings.NewReader("012345678901234567"), identity.AuditContext{}); err != ErrObjectLimit {
		t.Fatalf("oversized upload error = %v, want ErrObjectLimit", err)
	}
}

func TestWorkspaceQuotaAndIsolation(t *testing.T) {
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	first, err := auth.BootstrapFirstOwner(context.Background(), identity.BootstrapInput{
		Email: "first@example.com", Password: "long-enough-password", WorkspaceName: "First",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(filepath.Join(t.TempDir(), "objects"))
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 16, 5, 0, "")
	actor, err := auth.Authorize(context.Background(), first.UserID, first.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Upload(context.Background(), actor, first.WorkspaceID, "one.txt", strings.NewReader("hello"), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Upload(context.Background(), actor, first.WorkspaceID, "two.txt", strings.NewReader("x"), identity.AuditContext{}); err != ErrLimit {
		t.Fatalf("quota error = %v, want ErrLimit", err)
	}
	if _, err := service.List(context.Background(), actor, identity.WorkspaceID(999), 10); err != identity.ErrForbidden {
		t.Fatalf("cross-workspace list error = %v, want forbidden", err)
	}
}

func TestUploadReservesEachChunkBeforeStaging(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "chunks@example.com", Password: "long-enough-password", WorkspaceName: "Chunks",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 20, 4, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.Upload(ctx, actor, owner.WorkspaceID, "large.txt", iotest.OneByteReader(strings.NewReader("hello")), identity.AuditContext{})
	if !errors.Is(err, ErrLimit) {
		t.Fatalf("upload beyond quota = %v, want ErrLimit", err)
	}
	var size int64
	var status FileStatus
	if err := db.QueryRow(`SELECT size, status FROM files WHERE workspace_id = ?`, owner.WorkspaceID).Scan(&size, &status); err != nil {
		t.Fatal(err)
	}
	if size != 4 || status != Failed {
		t.Fatalf("failed reservation = %d, %s; want 4, failed", size, status)
	}
	if cleaned, err := service.CleanupStaleFiles(ctx, time.Now().Add(time.Minute)); err != nil || cleaned != 1 {
		t.Fatalf("cleanup = %d, %v", cleaned, err)
	}
	if _, err := service.Upload(ctx, actor, owner.WorkspaceID, "small.txt", strings.NewReader("okay"), identity.AuditContext{}); err != nil {
		t.Fatalf("upload after cleanup = %v", err)
	}
}

func TestRetainedBytesEnforceAncestorAndPreserveReservation(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "ancestor-files@example.com", Password: "long-enough-password", WorkspaceName: "Ancestor",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var child identity.WorkspaceID
	if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, "Child", now).Scan(&child); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`, child, owner.UserID, identity.Owner, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, ?)`, child, owner.WorkspaceID, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_limits (workspace_id, retained_file_bytes_limit) VALUES (?, 4)`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 20, 20, 0, "")
	parent, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	descendant, err := auth.Authorize(ctx, owner.UserID, child, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Upload(ctx, parent, owner.WorkspaceID, "parent.txt", strings.NewReader("hi"), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	pending, err := service.Initiate(ctx, descendant, child, InitiateInput{OriginalName: "child.txt", Size: 2, ContentType: "text/plain"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE managed_workspace_limits SET retained_file_bytes_limit = 1 WHERE workspace_id = ?`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.PutContent(ctx, descendant, child, pending.ID, strings.NewReader("ok"), identity.AuditContext{}); err != nil {
		t.Fatalf("reserved upload after reduction = %v", err)
	}
	if _, err := service.Upload(ctx, descendant, child, "blocked.txt", strings.NewReader("x"), identity.AuditContext{}); !errors.Is(err, ErrLimit) {
		t.Fatalf("growth above ancestor limit = %v, want ErrLimit", err)
	}
	if _, err := db.Exec(`UPDATE managed_workspace_limits SET retained_file_bytes_limit = NULL WHERE workspace_id = ?`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE files SET size = -1 WHERE id = ?`, pending.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Upload(ctx, parent, owner.WorkspaceID, "uncertain.txt", strings.NewReader("x"), identity.AuditContext{}); !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) {
		t.Fatalf("growth with invalid retained accounting = %v, want accounting uncertainty", err)
	}
	var alerts int
	if err := db.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE event_type = 'workspace.capacity.uncertain' AND workspace_id = ?`, owner.WorkspaceID).Scan(&alerts); err != nil || alerts != 1 {
		t.Fatalf("uncertain accounting audit = %d, %v", alerts, err)
	}
	if _, err := service.CleanupStaleFiles(ctx, time.Now()); err != nil {
		t.Fatalf("authoritative reconciliation: %v", err)
	}
	var size int64
	if err := db.QueryRow(`SELECT size FROM files WHERE id = ?`, pending.ID).Scan(&size); err != nil || size != 2 {
		t.Fatalf("reconciled stored bytes = %d, %v", size, err)
	}
	var repairs int
	if err := db.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE event_type = 'workspace.capacity.reconciled' AND target_key = ?`, pending.ID).Scan(&repairs); err != nil || repairs != 1 {
		t.Fatalf("reconciliation audit = %d, %v", repairs, err)
	}
	if _, err := service.Upload(ctx, parent, owner.WorkspaceID, "verified.txt", strings.NewReader("x"), identity.AuditContext{}); err != nil {
		t.Fatalf("growth after verified reconciliation = %v", err)
	}
}

func TestReconciliationDoesNotGuessOnMismatchOrOutage(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "reconcile@example.com", Password: "long-enough-password", WorkspaceName: "Reconcile"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 20, 20, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	file, err := service.Upload(ctx, actor, owner.WorkspaceID, "one.txt", strings.NewReader("hello"), identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE files SET size = -1 WHERE id = ?`, file.ID); err != nil {
		t.Fatal(err)
	}
	if err := store.Put(ctx, service.storedObjectKey(file), strings.NewReader("wrong"), 5, "text/plain"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CleanupStaleFiles(ctx, time.Now()); !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) {
		t.Fatalf("digest mismatch reconciliation = %v", err)
	}
	service.store = &getFailureStore{ObjectStore: store}
	if _, err := service.CleanupStaleFiles(ctx, time.Now()); err == nil {
		t.Fatal("storage outage reconciled unknown bytes")
	}
	var size int64
	if err := db.QueryRow(`SELECT size FROM files WHERE id = ?`, file.ID).Scan(&size); err != nil || size != -1 {
		t.Fatalf("unverified size was changed = %d, %v", size, err)
	}
	if _, err := service.Upload(ctx, actor, owner.WorkspaceID, "two.txt", strings.NewReader("x"), identity.AuditContext{}); !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) {
		t.Fatalf("growth while unresolved = %v", err)
	}
}

func TestReconciliationDetectsPositiveDriftAndOutage(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "positive-drift@example.com", Password: "long-enough-password", WorkspaceName: "Drift"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 20, 100, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	file, err := service.Upload(ctx, actor, owner.WorkspaceID, "one.txt", strings.NewReader("hello"), identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE files SET size = 1 WHERE id = ?`, file.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CleanupStaleFiles(ctx, time.Time{}); err != nil {
		t.Fatalf("verified positive drift = %v", err)
	}
	var size int64
	if err := db.QueryRow(`SELECT size FROM files WHERE id = ?`, file.ID).Scan(&size); err != nil || size != 5 {
		t.Fatalf("undercount reconciliation = %d, %v", size, err)
	}
	service.store = &getFailureStore{ObjectStore: store}
	if _, err := service.CleanupStaleFiles(ctx, time.Time{}); err == nil {
		t.Fatal("outage did not flag uncertain accounting")
	}
	if _, err := service.Upload(ctx, actor, owner.WorkspaceID, "blocked.txt", strings.NewReader("x"), identity.AuditContext{}); !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) {
		t.Fatalf("growth during storage uncertainty = %v", err)
	}
	service.store = store
	if _, err := service.CleanupStaleFiles(ctx, time.Time{}); err != nil {
		t.Fatalf("verified recovery = %v", err)
	}
	if _, err := service.Upload(ctx, actor, owner.WorkspaceID, "allowed.txt", strings.NewReader("x"), identity.AuditContext{}); err != nil {
		t.Fatalf("growth after verified recovery = %v", err)
	}
	if err := store.Put(ctx, service.storedObjectKey(file), strings.NewReader("wrong"), 5, "text/plain"); err != nil {
		t.Fatal(err)
	}
	var scanErr error
	for range 2 {
		if _, scanErr = service.CleanupStaleFiles(ctx, time.Time{}); scanErr != nil {
			break
		}
	}
	if !errors.Is(scanErr, identity.ErrManagedWorkspaceCapacityUncertain) {
		t.Fatalf("same-size corruption = %v", scanErr)
	}
	if _, err := service.Upload(ctx, actor, owner.WorkspaceID, "blocked-again.txt", strings.NewReader("x"), identity.AuditContext{}); !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) {
		t.Fatalf("growth during same-size corruption = %v", err)
	}
	if err := store.Put(ctx, service.storedObjectKey(file), strings.NewReader("hello"), 5, "text/plain"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CleanupStaleFiles(ctx, time.Time{}); err != nil {
		t.Fatalf("verified corruption recovery = %v", err)
	}
	pending, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "pending.txt", Size: 3}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE files SET tracked_staging = 0 WHERE id = ?`, pending.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CleanupStaleFiles(ctx, time.Time{}); !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) {
		t.Fatalf("untracked in-flight reconciliation = %v", err)
	}
	var alerts int
	if err := db.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE event_type = 'workspace.capacity.uncertain' AND target_key = ?`, pending.ID).Scan(&alerts); err != nil || alerts != 1 {
		t.Fatalf("untracked in-flight audit = %d, %v", alerts, err)
	}
}

func TestConcurrentAdmissionDoesNotClearUnverifiedDrift(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "drift-race@example.com", Password: "long-enough-password", WorkspaceName: "Drift race"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 20, 100, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	file, err := service.Upload(ctx, actor, owner.WorkspaceID, "race.txt", strings.NewReader("hello"), identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE files SET size = 1 WHERE id = ?`, file.ID); err != nil {
		t.Fatal(err)
	}
	gated := &gatedReadStore{ObjectStore: store, started: make(chan struct{}), release: make(chan struct{})}
	service.store = gated
	result := make(chan error, 1)
	go func() {
		_, err := service.CleanupStaleFiles(ctx, time.Time{})
		result <- err
	}()
	<-gated.started
	if _, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "concurrent.txt", Size: 1}, identity.AuditContext{}); err != nil {
		close(gated.release)
		<-result
		t.Fatal(err)
	}
	close(gated.release)
	if err := <-result; !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) {
		t.Fatalf("raced reconciliation = %v", err)
	}
	if _, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "blocked.txt", Size: 1}, identity.AuditContext{}); !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) {
		t.Fatalf("growth after raced verification = %v", err)
	}
}

type gatedReadStore struct {
	ObjectStore
	started, release chan struct{}
	once             sync.Once
	reads            atomic.Int64
}

func (s *gatedReadStore) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	reader, err := s.ObjectStore.Get(ctx, key)
	if err != nil {
		return nil, err
	}
	s.reads.Add(1)
	s.once.Do(func() {
		close(s.started)
		<-s.release
	})
	return reader, nil
}

type getFailureStore struct{ ObjectStore }

func (*getFailureStore) Get(context.Context, string) (io.ReadCloser, error) {
	return nil, errors.New("storage unavailable")
}

type countingReadStore struct {
	ObjectStore
	reads map[string]int
	fail  map[string]bool
}

func (s *countingReadStore) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	s.reads[key]++
	if s.fail[key] {
		return nil, errors.New("storage unavailable")
	}
	return s.ObjectStore.Get(ctx, key)
}

func TestReadyReconciliationIsBoundedAndResumesAfterRestart(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "scan@example.com", Password: "long-enough-password", WorkspaceName: "Scan"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 20, 100, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	var last File
	for range 7 {
		last, err = service.Upload(ctx, actor, owner.WorkspaceID, "one.txt", strings.NewReader("hello"), identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`UPDATE files SET accounting_uncertain = 1 WHERE id = ?`, last.ID); err != nil {
		t.Fatal(err)
	}
	counting := &countingReadStore{ObjectStore: store, reads: map[string]int{}}
	service.store = counting
	if _, err := service.CleanupStaleFiles(ctx, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if len(counting.reads) > 4 {
		t.Fatalf("first pass read %d objects, want at most 4", len(counting.reads))
	}
	if counting.reads[service.storedObjectKey(last)] != 1 {
		t.Fatal("flagged file was not prioritized")
	}
	restarted := NewService(db, config.SQLite, auth, counting, 20, 100, 0, "")
	if _, err := restarted.CleanupStaleFiles(ctx, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if len(counting.reads) != 7 {
		t.Fatalf("scan after restart visited %d of 7 objects", len(counting.reads))
	}
}

func TestReadyReconciliationBoundsBytesPerPhase(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "scan-bytes@example.com", Password: "long-enough-password", WorkspaceName: "Bytes"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 10<<20, 40<<20, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	body := strings.Repeat("a", 8<<20)
	for range 3 {
		if _, err := service.Upload(ctx, actor, owner.WorkspaceID, "one.txt", strings.NewReader(body), identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
	}
	counting := &countingReadStore{ObjectStore: store, reads: map[string]int{}}
	service.store = counting
	if _, err := service.CleanupStaleFiles(ctx, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if len(counting.reads) != 2 {
		t.Fatalf("16 MiB phase read %d eight-MiB objects", len(counting.reads))
	}
	if _, err := service.CleanupStaleFiles(ctx, time.Time{}); err != nil || len(counting.reads) != 3 {
		t.Fatalf("next phase visited %d objects: %v", len(counting.reads), err)
	}
}

func TestReadyReconciliationHoldsLargeUndercountUntilVerified(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "scan-large@example.com", Password: "long-enough-password", WorkspaceName: "Large"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 20<<20, 40<<20, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	file, err := service.Upload(ctx, actor, owner.WorkspaceID, "one.txt", strings.NewReader(strings.Repeat("a", 18<<20)), identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE files SET size = 1 WHERE id = ?`, file.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CleanupStaleFiles(ctx, time.Time{}); !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) {
		t.Fatalf("bounded partial verification = %v", err)
	}
	var size int64
	var uncertain int
	if err := db.QueryRow(`SELECT size, accounting_uncertain FROM files WHERE id = ?`, file.ID).Scan(&size, &uncertain); err != nil || size < 16<<20 || uncertain != 1 {
		t.Fatalf("observed lower bound = %d, uncertain = %d: %v", size, uncertain, err)
	}
	var offset int64
	if err := db.QueryRow(`SELECT byte_offset FROM file_reconciliation_progress WHERE file_id = ?`, file.ID).Scan(&offset); err != nil || offset != 16<<20 {
		t.Fatalf("durable checkpoint = %d: %v", offset, err)
	}
	restarted := NewService(db, config.SQLite, auth, store, 20<<20, 40<<20, 0, "")
	if _, err := restarted.CleanupStaleFiles(ctx, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT size, accounting_uncertain FROM files WHERE id = ?`, file.ID).Scan(&size, &uncertain); err != nil || size != 18<<20 || uncertain != 0 {
		t.Fatalf("verified size = %d, uncertain = %d: %v", size, uncertain, err)
	}
}

type interruptedSnapshotStore struct {
	*localStore
	key string
}

func (s *interruptedSnapshotStore) openSnapshot(ctx context.Context, key string) (*localSnapshot, error) {
	snapshot, err := s.localStore.openSnapshot(ctx, key)
	if err == nil && key == s.key {
		snapshot.reader = &interruptAfterTwoBytes{reader: snapshot.file}
	}
	return snapshot, err
}

type interruptAfterTwoBytes struct {
	reader io.Reader
	read   bool
}

func (r *interruptAfterTwoBytes) Read(p []byte) (int, error) {
	if r.read {
		return 0, context.DeadlineExceeded
	}
	r.read = true
	return r.reader.Read(p[:min(len(p), 2)])
}

func TestSnapshotHashResumesAfterInterruptionAndRestart(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "snapshot-restart@example.com", Password: "long-enough-password", WorkspaceName: "Snapshot"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 20, 100, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	file, err := service.Upload(ctx, actor, owner.WorkspaceID, "one.txt", strings.NewReader("hello"), identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	service.store = &interruptedSnapshotStore{localStore: store, key: service.storedObjectKey(file)}
	if _, err := service.CleanupStaleFiles(ctx, time.Time{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("interrupted scan = %v", err)
	}
	var offset int64
	var uncertain int
	if err := db.QueryRow(`SELECT byte_offset FROM file_reconciliation_progress WHERE file_id = ?`, file.ID).Scan(&offset); err != nil || offset != 2 {
		t.Fatalf("checkpoint = %d: %v", offset, err)
	}
	if err := db.QueryRow(`SELECT accounting_uncertain FROM files WHERE id = ?`, file.ID).Scan(&uncertain); err != nil || uncertain != 1 {
		t.Fatalf("uncertainty after interruption = %d: %v", uncertain, err)
	}
	restarted := NewService(db, config.SQLite, auth, store, 20, 100, 0, "")
	if _, err := restarted.CleanupStaleFiles(ctx, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT byte_offset FROM file_reconciliation_progress WHERE file_id = ?`, file.ID).Scan(&offset); err != nil || offset != 5 {
		t.Fatalf("resumed checkpoint = %d: %v", offset, err)
	}
	if err := db.QueryRow(`SELECT accounting_uncertain FROM files WHERE id = ?`, file.ID).Scan(&uncertain); err != nil || uncertain != 0 {
		t.Fatalf("uncertainty after verification = %d: %v", uncertain, err)
	}
	if _, err := db.Exec(`DELETE FROM file_reconciliation_progress WHERE file_id = ?`, file.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CleanupStaleFiles(ctx, time.Time{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("second interruption = %v", err)
	}
	if err := store.Put(ctx, service.storedObjectKey(file), strings.NewReader("wrong"), 5, "text/plain"); err != nil {
		t.Fatal(err)
	}
	if _, err := restarted.CleanupStaleFiles(ctx, time.Time{}); !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) {
		t.Fatalf("changed snapshot was accepted = %v", err)
	}
	if err := db.QueryRow(`SELECT accounting_uncertain FROM files WHERE id = ?`, file.ID).Scan(&uncertain); err != nil || uncertain != 1 {
		t.Fatalf("changed snapshot uncertainty = %d: %v", uncertain, err)
	}
	if err := store.Put(ctx, service.storedObjectKey(file), strings.NewReader("hello"), 5, "text/plain"); err != nil {
		t.Fatal(err)
	}
	if _, err := restarted.CleanupStaleFiles(ctx, time.Time{}); err != nil {
		t.Fatalf("restored snapshot = %v", err)
	}
}

func TestReadyReconciliationDoesNotStarveFlaggedOrRoutineFiles(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "scan-fair@example.com", Password: "long-enough-password", WorkspaceName: "Fair"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 20, 100, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	counting := &countingReadStore{ObjectStore: store, reads: map[string]int{}, fail: map[string]bool{}}
	var flagged []FileID
	for index := range 7 {
		file, err := service.Upload(ctx, actor, owner.WorkspaceID, "one.txt", strings.NewReader("hello"), identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		if index < 3 {
			counting.fail[service.storedObjectKey(file)] = true
			flagged = append(flagged, file.ID)
		}
	}
	for _, fileID := range flagged {
		if _, err := db.Exec(`UPDATE files SET accounting_uncertain = 1 WHERE id = ?`, fileID); err != nil {
			t.Fatal(err)
		}
	}
	service.store = counting
	for range 3 {
		if _, err := service.CleanupStaleFiles(ctx, time.Time{}); err == nil {
			t.Fatal("unavailable flagged objects were accepted")
		}
	}
	if len(counting.reads) != 7 {
		t.Fatalf("visited %d of 7 flagged and routine files", len(counting.reads))
	}
	var uncertain int
	if err := db.QueryRow(`SELECT COUNT(*) FROM files WHERE accounting_uncertain = 1`).Scan(&uncertain); err != nil || uncertain != 3 {
		t.Fatalf("unavailable files retained %d uncertainty flags: %v", uncertain, err)
	}
}

func TestScheduledReconciliationLeaseCoordinatesInstances(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "scan-lease@example.com", Password: "long-enough-password", WorkspaceName: "Lease"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 20, 100, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Upload(ctx, actor, owner.WorkspaceID, "one.txt", strings.NewReader("hello"), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	gated := &gatedReadStore{ObjectStore: store, started: make(chan struct{}), release: make(chan struct{})}
	service.store = gated
	peer := NewService(db, config.SQLite, auth, gated, 20, 100, 0, "")
	result := make(chan error, 1)
	go func() {
		_, err := service.CleanupScheduledFiles(ctx, time.Time{})
		result <- err
	}()
	<-gated.started
	if _, err := peer.CleanupScheduledFiles(ctx, time.Time{}); err != nil {
		close(gated.release)
		<-result
		t.Fatal(err)
	}
	close(gated.release)
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	if _, err := peer.CleanupScheduledFiles(ctx, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if gated.reads.Load() != 1 {
		t.Fatalf("scheduled scans read %d times before cooldown expired", gated.reads.Load())
	}
	if _, err := db.Exec(`UPDATE file_reconciliation_state SET lease_token = 'crashed', lease_until = ?, next_scan_at = ? WHERE id = 1`, stamp(time.Now().Add(-time.Second)), stamp(time.Now().Add(-time.Second))); err != nil {
		t.Fatal(err)
	}
	counting := &countingReadStore{ObjectStore: store, reads: map[string]int{}}
	restarted := NewService(db, config.SQLite, auth, counting, 20, 100, 0, "")
	if _, err := restarted.CleanupScheduledFiles(ctx, time.Time{}); err != nil || len(counting.reads) != 1 {
		t.Fatalf("scan after expired lease = %d reads, %v", len(counting.reads), err)
	}
}

func TestRetainedVersionsChargeAndStayReadable(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "versions@example.com", Password: "long-enough-password", WorkspaceName: "Versions"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 5, 10, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	first, err := service.Upload(ctx, actor, owner.WorkspaceID, "notes.txt", strings.NewReader("first"), identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM file_version_lineage WHERE file_id = ?`, first.ID); err != nil {
		t.Fatal(err)
	}
	legacy, err := service.Versions(ctx, actor, owner.WorkspaceID, first.ID)
	if err != nil || len(legacy) != 1 || legacy[0].ID != first.ID {
		t.Fatalf("legacy writer version = %+v, %v", legacy, err)
	}
	input := InitiateInput{OriginalName: "notes.txt", Size: 5, OperationID: "version-two"}
	second, err := service.InitiateVersion(ctx, actor, owner.WorkspaceID, first.ID, input, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	before, err := service.Versions(ctx, actor, owner.WorkspaceID, first.ID)
	if err != nil || len(before) != 1 {
		t.Fatalf("visible versions before completion = %+v, %v", before, err)
	}
	if _, err := service.PutContent(ctx, actor, owner.WorkspaceID, second.ID, strings.NewReader("later"), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	versions, err := service.Versions(ctx, actor, owner.WorkspaceID, second.ID)
	if err != nil || len(versions) != 2 || versions[0].ID != second.ID || versions[0].VersionNumber != 2 || versions[1].ID != first.ID {
		t.Fatalf("versions = %+v, %v", versions, err)
	}
	for pageNumber, expected := range []File{first, second} {
		page, err := service.ListOwnerExportPage(ctx, actor, owner.WorkspaceID, ListInput{Limit: 1, Page: pageNumber + 1, Sort: "created_at"})
		if err != nil || page.Total != 2 || len(page.Files) != 1 || page.Files[0].ID != expected.ID || page.Files[0].VersionNumber != int64(pageNumber+1) {
			t.Fatalf("export page %d = %+v, %v", pageNumber+1, page, err)
		}
	}
	current, err := service.List(ctx, actor, owner.WorkspaceID, 10)
	if err != nil || len(current) != 1 || current[0].ID != second.ID {
		t.Fatalf("current file list = %+v, %v", current, err)
	}
	_, reader, err := service.Open(ctx, actor, owner.WorkspaceID, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	content, err := io.ReadAll(reader)
	reader.Close()
	if err != nil || string(content) != "first" {
		t.Fatalf("retained version content = %q, %v", content, err)
	}
	input.OperationID = "version-three"
	if _, err := service.InitiateVersion(ctx, actor, owner.WorkspaceID, second.ID, input, identity.AuditContext{}); !errors.Is(err, ErrLimit) {
		t.Fatalf("retained version quota = %v", err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE files SET status = 'failed' WHERE id = ?`, first.ID); err != nil {
		t.Fatal(err)
	}
	input.OperationID = "version-two"
	replayed, err := service.InitiateVersion(ctx, actor, owner.WorkspaceID, first.ID, input, identity.AuditContext{})
	if err != nil || replayed.ID != second.ID || replayed.Status != Ready {
		t.Fatalf("version replay after source loss = %+v, %v", replayed, err)
	}
}

func TestCopyChargesEachLogicalFile(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "copy@example.com", Password: "long-enough-password", WorkspaceName: "Copies",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 10, 10, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	source, err := service.Upload(ctx, actor, owner.WorkspaceID, "source.txt", strings.NewReader("hello"), identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	copied, err := service.Copy(ctx, actor, owner.WorkspaceID, source.ID, "copy-one", identity.AuditContext{})
	if err != nil || copied.ID == source.ID || copied.Size != source.Size || copied.SHA256 == nil || *copied.SHA256 != *source.SHA256 {
		t.Fatalf("copy = %+v, %v", copied, err)
	}
	retry, err := service.Copy(ctx, actor, owner.WorkspaceID, source.ID, "copy-one", identity.AuditContext{})
	if err != nil || retry.ID != copied.ID {
		t.Fatalf("copy retry = %+v, %v", retry, err)
	}
	if _, err := service.Copy(ctx, actor, owner.WorkspaceID, source.ID, "copy-two", identity.AuditContext{}); !errors.Is(err, ErrLimit) {
		t.Fatalf("copy over quota = %v, want ErrLimit", err)
	}
	files, err := service.List(ctx, actor, owner.WorkspaceID, 10)
	if err != nil || len(files) != 2 {
		t.Fatalf("visible files = %+v, %v", files, err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM workspaces WHERE id = ?`, owner.WorkspaceID); err == nil {
		t.Fatal("workspace deletion discarded retained files")
	}
	if err := store.FenceAndDelete(ctx, service.storedObjectKey(source)); err != nil {
		t.Fatal(err)
	}
	service.now = func() time.Time { return time.Now().Add(25 * time.Hour) }
	retry, err = service.Copy(ctx, actor, owner.WorkspaceID, source.ID, "copy-one", identity.AuditContext{})
	if err != nil || retry.ID != copied.ID || retry.Status != Ready {
		t.Fatalf("copy retry after source unavailable = %+v, %v", retry, err)
	}
}

func TestCopyRejectsChangedSourceWithoutPublishing(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "changed-copy@example.com", Password: "long-enough-password", WorkspaceName: "Changed source",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 20, 20, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	source, err := service.Upload(ctx, actor, owner.WorkspaceID, "source.txt", strings.NewReader("hello"), identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Put(ctx, source.storageKey, strings.NewReader("other"), 5, "text/plain"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Copy(ctx, actor, owner.WorkspaceID, source.ID, "changed-copy", identity.AuditContext{}); !errors.Is(err, ErrNotReady) {
		t.Fatalf("copy of changed source = %v, want ErrNotReady", err)
	}
	files, err := service.List(ctx, actor, owner.WorkspaceID, 10)
	if err != nil || len(files) != 1 {
		t.Fatalf("visible files = %+v, %v", files, err)
	}
}

type gatedFileReader struct {
	started chan struct{}
	release chan struct{}
}

func (r *gatedFileReader) Read(p []byte) (int, error) {
	close(r.started)
	<-r.release
	return copy(p, "hello"), io.EOF
}

func TestConcurrentWritersCannotShareReservation(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "writers@example.com", Password: "long-enough-password", WorkspaceName: "Writers",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 10, 10, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	file, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "one.txt", Size: 5, ContentType: "text/plain"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	reader := &gatedFileReader{started: make(chan struct{}), release: make(chan struct{})}
	result := make(chan error, 1)
	go func() {
		_, err := service.PutContent(ctx, actor, owner.WorkspaceID, file.ID, reader, identity.AuditContext{})
		result <- err
	}()
	<-reader.started
	_, secondErr := service.PutContent(ctx, actor, owner.WorkspaceID, file.ID, strings.NewReader("other"), identity.AuditContext{})
	close(reader.release)
	if err := <-result; err != nil {
		t.Fatalf("first writer = %v", err)
	}
	if !errors.Is(secondErr, ErrNotReady) {
		t.Fatalf("second writer = %v, want ErrNotReady", secondErr)
	}
}

func TestConcurrentNativeRetryCannotCancelActiveWriter(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "native-writers@example.com", Password: "long-enough-password", WorkspaceName: "Native writers"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 5, 5, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	reader := &gatedFileReader{started: make(chan struct{}), release: make(chan struct{})}
	result := make(chan error, 1)
	go func() {
		_, err := service.UploadBrowser(ctx, actor, owner.WorkspaceID, "one.txt", reader, "same-native", 0, identity.AuditContext{})
		result <- err
	}()
	<-reader.started
	_, retryErr := service.UploadBrowser(ctx, actor, owner.WorkspaceID, "one.txt", strings.NewReader("hello"), "same-native", 0, identity.AuditContext{})
	close(reader.release)
	if err := <-result; err != nil {
		t.Fatalf("original native writer = %v", err)
	}
	if !errors.Is(retryErr, ErrNotReady) {
		t.Fatalf("concurrent native retry = %v", retryErr)
	}
}

func TestLiveStageSurvivesReconciliationAndLimitReduction(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "stage-race@example.com", Password: "long-enough-password", WorkspaceName: "Stage race"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 5, 10, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	file, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "one.txt", Size: 5}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	reader := &gatedFileReader{started: make(chan struct{}), release: make(chan struct{})}
	result := make(chan error, 1)
	go func() {
		_, err := service.PutContent(ctx, actor, owner.WorkspaceID, file.ID, reader, identity.AuditContext{})
		result <- err
	}()
	<-reader.started
	if _, err := service.CleanupStaleFiles(ctx, time.Time{}); err != nil {
		close(reader.release)
		<-result
		t.Fatalf("live staging inspection = %v", err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_limits (workspace_id, retained_file_bytes_limit) VALUES (?, 0)`, owner.WorkspaceID); err != nil {
		close(reader.release)
		<-result
		t.Fatal(err)
	}
	close(reader.release)
	if err := <-result; err != nil {
		t.Fatalf("reserved live writer did not finish after limit reduction = %v", err)
	}
	if _, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "blocked.txt", Size: 1}, identity.AuditContext{}); !errors.Is(err, ErrLimit) {
		t.Fatalf("growth after limit reduction = %v", err)
	}
}

type gatedInspectionStore struct {
	ObjectStore
	started chan struct{}
	release chan struct{}
}

func (s *gatedInspectionStore) InspectStage(ctx context.Context, key string) (int64, func(), error) {
	close(s.started)
	<-s.release
	return s.ObjectStore.InspectStage(ctx, key)
}

func TestWriterStartingDuringReconciliationCanComplete(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "scan-start@example.com", Password: "long-enough-password", WorkspaceName: "Scan start"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	local, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	store := &gatedInspectionStore{ObjectStore: local, started: make(chan struct{}), release: make(chan struct{})}
	service := NewService(db, config.SQLite, auth, store, 10, 10, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	file, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "one.txt", Size: 5}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	scan := make(chan error, 1)
	go func() {
		_, err := service.CleanupStaleFiles(ctx, time.Time{})
		scan <- err
	}()
	<-store.started
	reader := &gatedFileReader{started: make(chan struct{}), release: make(chan struct{})}
	upload := make(chan error, 1)
	go func() {
		_, err := service.PutContent(ctx, actor, owner.WorkspaceID, file.ID, reader, identity.AuditContext{})
		upload <- err
	}()
	<-reader.started
	close(store.release)
	scanErr := <-scan
	close(reader.release)
	uploadErr := <-upload
	if scanErr != nil || uploadErr != nil {
		t.Fatalf("reconciliation = %v, active upload = %v", scanErr, uploadErr)
	}
}

func TestStagingUndercountIsRaisedAndHeldUntilFenced(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "stage-undercount@example.com", Password: "long-enough-password", WorkspaceName: "Stage undercount"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 20, 100, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	file, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "one.txt", Size: 1}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	path, err := store.path(service.storedObjectKey(file))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".stage", []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE files SET writer_started = 1 WHERE id = ?`, file.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CleanupStaleFiles(ctx, time.Time{}); !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) {
		t.Fatalf("staging undercount inspection = %v", err)
	}
	var size int64
	var uncertain bool
	if err := db.QueryRow(`SELECT size, accounting_uncertain FROM files WHERE id = ?`, file.ID).Scan(&size, &uncertain); err != nil || size != 5 || !uncertain {
		t.Fatalf("staging reservation = %d, uncertain=%t, %v", size, uncertain, err)
	}
	if _, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "blocked.txt", Size: 1}, identity.AuditContext{}); !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) {
		t.Fatalf("growth with uncertain stage = %v", err)
	}
	if _, err := service.CleanupStaleFiles(ctx, time.Now()); err != nil {
		t.Fatalf("stage fence and cleanup = %v", err)
	}
	retained, err := service.Upload(ctx, actor, owner.WorkspaceID, "readable.txt", strings.NewReader("safe"), identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	pending, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "pending.txt", Size: 3}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	service.store = &stageFailureStore{ObjectStore: store}
	if _, err := db.Exec(`CREATE TRIGGER reject_capacity_audit BEFORE INSERT ON audit_events WHEN NEW.event_type = 'workspace.capacity.uncertain' BEGIN SELECT RAISE(FAIL, 'audit unavailable'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CleanupStaleFiles(ctx, time.Time{}); err == nil {
		t.Fatal("stage inspection outage was ignored")
	}
	if err := db.QueryRow(`SELECT accounting_uncertain FROM files WHERE id = ?`, pending.ID).Scan(&uncertain); err != nil || !uncertain {
		t.Fatalf("uncertainty lost during audit outage = %t, %v", uncertain, err)
	}
	if _, err := db.Exec(`DROP TRIGGER reject_capacity_audit`); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CleanupStaleFiles(ctx, time.Time{}); err == nil {
		t.Fatal("unavailable stage unexpectedly reconciled")
	}
	var audits int
	if err := db.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE event_type = 'workspace.capacity.uncertain' AND target_key = ?`, pending.ID).Scan(&audits); err != nil || audits != 1 {
		t.Fatalf("uncertainty audit was not retried = %d, %v", audits, err)
	}
	if _, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "blocked.txt", Size: 1}, identity.AuditContext{}); !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) {
		t.Fatalf("growth during stage inspection outage = %v", err)
	}
	_, readable, err := service.Open(ctx, actor, owner.WorkspaceID, retained.ID)
	if err != nil {
		t.Fatalf("read during stage uncertainty = %v", err)
	}
	body, readErr := io.ReadAll(readable)
	readable.Close()
	if readErr != nil || string(body) != "safe" {
		t.Fatalf("retained read during uncertainty = %q, %v", body, readErr)
	}
	service.store = store
	if _, err := service.CleanupStaleFiles(ctx, time.Time{}); err != nil {
		t.Fatalf("verified idle stage recovery = %v", err)
	}
	if err := db.QueryRow(`SELECT size, accounting_uncertain FROM files WHERE id = ?`, pending.ID).Scan(&size, &uncertain); err != nil || size != 3 || uncertain {
		t.Fatalf("idle stage recovery = %d, uncertain=%t, %v", size, uncertain, err)
	}

}

type stageFailureStore struct{ ObjectStore }

func (*stageFailureStore) InspectStage(context.Context, string) (int64, func(), error) {
	return 0, nil, errors.New("stage inspection unavailable")
}

type countingCleanupStore struct {
	ObjectStore
	deletes  map[string]int
	inspects map[string]int
}

func (s *countingCleanupStore) FenceAndDelete(_ context.Context, key string) error {
	s.deletes[key]++
	return ErrNotSupported
}

func (s *countingCleanupStore) InspectStage(_ context.Context, key string) (int64, func(), error) {
	s.inspects[key]++
	return 0, nil, ErrNotSupported
}

func TestScheduledCleanupBoundsAndCoordinatesPendingWork(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "cleanup-bounds@example.com", Password: "long-enough-password", WorkspaceName: "Cleanup"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 10, 100, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	for range 40 {
		if _, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "pending.txt", Size: 1}, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`UPDATE files SET status = 'failed', object_write_started = 1 WHERE status = 'pending'`); err != nil {
		t.Fatal(err)
	}
	counting := &countingCleanupStore{ObjectStore: store, deletes: map[string]int{}, inspects: map[string]int{}}
	service.store = counting
	peer := NewService(db, config.SQLite, auth, counting, 10, 100, 0, "")
	_, _ = service.CleanupScheduledFiles(ctx, time.Time{})
	if len(counting.deletes) > 16 || len(counting.inspects) > 16 {
		t.Fatalf("first scheduled pass deleted %d and inspected %d objects", len(counting.deletes), len(counting.inspects))
	}
	deletes, inspects := len(counting.deletes), len(counting.inspects)
	_, _ = peer.CleanupScheduledFiles(ctx, time.Time{})
	if len(counting.deletes) != deletes || len(counting.inspects) != inspects {
		t.Fatal("second instance repeated scheduled cleanup")
	}
	if _, err := db.Exec(`UPDATE file_reconciliation_state SET next_scan_at = ? WHERE id = 1`, stamp(time.Now().Add(-time.Second))); err != nil {
		t.Fatal(err)
	}
	_, _ = peer.CleanupScheduledFiles(ctx, time.Time{})
	if len(counting.deletes) <= deletes || len(counting.inspects) <= inspects {
		t.Fatal("cleanup cursors did not advance")
	}
}

func TestConcurrentMultipartRetryDoesNotDuplicateOrCancel(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "rest-writers@example.com", Password: "long-enough-password", WorkspaceName: "REST writers"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 5, 5, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	reader := &gatedFileReader{started: make(chan struct{}), release: make(chan struct{})}
	result := make(chan error, 1)
	go func() {
		_, err := service.UploadIdentified(ctx, actor, owner.WorkspaceID, "one.txt", reader, "same-rest", testFileDigest("hello"), identity.AuditContext{})
		result <- err
	}()
	<-reader.started
	_, retryErr := service.UploadIdentified(ctx, actor, owner.WorkspaceID, "one.txt", strings.NewReader("hello"), "same-rest", testFileDigest("hello"), identity.AuditContext{})
	close(reader.release)
	if err := <-result; err != nil {
		t.Fatalf("original REST writer = %v", err)
	}
	if !errors.Is(retryErr, ErrNotReady) {
		t.Fatalf("concurrent REST retry = %v", retryErr)
	}
	retry, err := service.UploadIdentified(ctx, actor, owner.WorkspaceID, "one.txt", strings.NewReader("hello"), "same-rest", testFileDigest("hello"), identity.AuditContext{})
	if err != nil || retry.Status != Ready {
		t.Fatalf("completed REST retry = %+v, %v", retry, err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM files`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("concurrent REST file count = %d, %v", count, err)
	}
}

func TestExpiredWriterCannotRestartBeforeCleanup(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "expired@example.com", Password: "long-enough-password", WorkspaceName: "Expired",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 5, 5, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	service.now = func() time.Time { return now }
	pending, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "old.txt", Size: 5}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(UploadLeaseDuration + time.Second)
	if _, err := service.PutContent(ctx, actor, owner.WorkspaceID, pending.ID, strings.NewReader("hello"), identity.AuditContext{}); !errors.Is(err, ErrNotReady) {
		t.Fatalf("expired writer = %v", err)
	}
	if _, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "new.txt", Size: 5}, identity.AuditContext{}); !errors.Is(err, ErrLimit) {
		t.Fatalf("expired reservation released before cleanup: %v", err)
	}
	if _, err := service.CleanupStaleFiles(ctx, now.Add(-UploadLeaseDuration)); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "new.txt", Size: 5}, identity.AuditContext{}); err != nil {
		t.Fatalf("verified cleanup did not release reservation: %v", err)
	}
}

func TestCancelRetainsReservationUntilWriterIsFenced(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "cancel@example.com", Password: "long-enough-password", WorkspaceName: "Cancel",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 5, 5, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	file, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "one.txt", Size: 5, ContentType: "text/plain"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	reader := &gatedFileReader{started: make(chan struct{}), release: make(chan struct{})}
	result := make(chan error, 1)
	go func() {
		_, err := service.PutContent(ctx, actor, owner.WorkspaceID, file.ID, reader, identity.AuditContext{})
		result <- err
	}()
	<-reader.started
	if err := service.CancelUpload(ctx, actor, owner.WorkspaceID, file.ID); err != nil {
		t.Fatal(err)
	}
	status, err := service.UploadStatus(ctx, actor, owner.WorkspaceID, file.ID)
	if err != nil || status.State != "canceled" || !status.CleanupPending {
		t.Fatalf("canceled status = %+v, %v", status, err)
	}
	if cleaned, err := service.CleanupStaleFiles(ctx, time.Now()); cleaned != 0 || err == nil {
		t.Fatalf("cleanup while writer active = %d, %v", cleaned, err)
	}
	if _, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "two.txt", Size: 5, ContentType: "text/plain"}, identity.AuditContext{}); !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) {
		t.Fatalf("reservation while canceled writer remains unfenced = %v", err)
	}
	close(reader.release)
	if err := <-result; !errors.Is(err, ErrNotReady) {
		t.Fatalf("canceled writer = %v", err)
	}
	if cleaned, err := service.CleanupStaleFiles(ctx, time.Now()); cleaned != 1 || err != nil {
		t.Fatalf("cleanup after writer stopped = %d, %v", cleaned, err)
	}
	status, err = service.UploadStatus(ctx, actor, owner.WorkspaceID, file.ID)
	if err != nil || status.State != "canceled" || status.CleanupPending {
		t.Fatalf("cleaned status = %+v, %v", status, err)
	}
	if err := service.CancelUpload(ctx, actor, owner.WorkspaceID, file.ID); err != nil {
		t.Fatalf("cancel retry = %v", err)
	}
}

func TestInitiationRetryIdentitySurvivesCleanupAndRejection(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "retry@example.com", Password: "long-enough-password", WorkspaceName: "Retry",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 5, 5, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	input := InitiateInput{OriginalName: "one.txt", Size: 5, ContentType: "text/plain", OperationID: "stable-operation"}
	first, err := service.Initiate(ctx, actor, owner.WorkspaceID, input, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	retry, err := service.Initiate(ctx, actor, owner.WorkspaceID, input, identity.AuditContext{})
	if err != nil || retry.ID != first.ID {
		t.Fatalf("identical retry = %+v, %v", retry, err)
	}
	different := input
	different.OriginalName = "different.txt"
	if _, err := service.Initiate(ctx, actor, owner.WorkspaceID, different, identity.AuditContext{}); !errors.Is(err, ErrOperationConflict) {
		t.Fatalf("mismatched retry = %v", err)
	}
	rejected := InitiateInput{OriginalName: "small.txt", Size: 1, ContentType: "text/plain", OperationID: "rejected-operation"}
	if _, err := service.Initiate(ctx, actor, owner.WorkspaceID, rejected, identity.AuditContext{}); !errors.Is(err, ErrLimit) {
		t.Fatalf("quota rejection = %v", err)
	}
	if err := service.CancelUpload(ctx, actor, owner.WorkspaceID, first.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CleanupStaleFiles(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	retry, err = service.Initiate(ctx, actor, owner.WorkspaceID, input, identity.AuditContext{})
	if err != nil || retry.ID != first.ID || retry.Status != Failed {
		t.Fatalf("retry after cleanup = %+v, %v", retry, err)
	}
	if _, err := service.Initiate(ctx, actor, owner.WorkspaceID, rejected, identity.AuditContext{}); !errors.Is(err, ErrLimit) {
		t.Fatalf("rejected retry after release = %v", err)
	}
	rejected.OperationID = "new-operation"
	if _, err := service.Initiate(ctx, actor, owner.WorkspaceID, rejected, identity.AuditContext{}); err != nil {
		t.Fatalf("new operation after release = %v", err)
	}
}

type cleanupOutageStore struct {
	ObjectStore
	unavailable bool
}

func (s *cleanupOutageStore) FenceAndDelete(ctx context.Context, key string) error {
	if s.unavailable {
		return errors.New("storage unavailable")
	}
	return s.ObjectStore.FenceAndDelete(ctx, key)
}

func TestCleanupOutageRetainsCapacityUntilRetry(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "cleanup-outage@example.com", Password: "long-enough-password", WorkspaceName: "Cleanup outage",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	local, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	store := &cleanupOutageStore{ObjectStore: local, unavailable: true}
	service := NewService(db, config.SQLite, auth, store, 5, 5, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	input := InitiateInput{OriginalName: "one.txt", Size: 5, ContentType: "text/plain"}
	file, err := service.Initiate(ctx, actor, owner.WorkspaceID, input, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE files SET object_write_started = 1 WHERE id = ?`, file.ID); err != nil {
		t.Fatal(err)
	}
	if err := service.CancelUpload(ctx, actor, owner.WorkspaceID, file.ID); err != nil {
		t.Fatal(err)
	}
	if cleaned, err := service.CleanupStaleFiles(ctx, time.Now()); cleaned != 0 || err == nil {
		t.Fatalf("cleanup during outage = %d, %v", cleaned, err)
	}
	if _, err := service.Initiate(ctx, actor, owner.WorkspaceID, input, identity.AuditContext{}); !errors.Is(err, ErrLimit) {
		t.Fatalf("admission during outage = %v", err)
	}
	store.unavailable = false
	if cleaned, err := service.CleanupStaleFiles(ctx, time.Now()); cleaned != 1 || err != nil {
		t.Fatalf("cleanup after recovery = %d, %v", cleaned, err)
	}
	if _, err := service.Initiate(ctx, actor, owner.WorkspaceID, input, identity.AuditContext{}); err != nil {
		t.Fatalf("admission after cleanup = %v", err)
	}
}

func TestBrowserStreamFailureRetainsIdentityAndCapacity(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "native-failure@example.com", Password: "long-enough-password", WorkspaceName: "Native"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, &putFailureStore{ObjectStore: store}, 5, 5, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.UploadBrowser(ctx, actor, owner.WorkspaceID, "native.txt", strings.NewReader("hello"), "native-failure", 0, identity.AuditContext{}); err == nil {
		t.Fatal("storage failure was ignored")
	}
	fileID, status, err := service.BrowserUnacknowledged(ctx, actor, owner.WorkspaceID)
	if err != nil || fileID == 0 || status.State != "failed" || !status.CleanupPending {
		t.Fatalf("failed operation = %s %+v %v", fileID, status, err)
	}
	retry, err := service.UploadBrowser(ctx, actor, owner.WorkspaceID, "native.txt", strings.NewReader("hello"), "native-failure", 0, identity.AuditContext{})
	if err != nil || retry.ID != fileID || retry.Status != Failed {
		t.Fatalf("failed operation retry = %+v, %v", retry, err)
	}
	if _, err := service.UploadBrowser(ctx, actor, owner.WorkspaceID, "native.txt", strings.NewReader("other"), "native-failure", 0, identity.AuditContext{}); !errors.Is(err, ErrOperationConflict) {
		t.Fatalf("changed failed operation = %v", err)
	}
	if _, err := service.UploadBrowser(ctx, actor, owner.WorkspaceID, "other.txt", strings.NewReader("hello"), "native-other", 0, identity.AuditContext{}); !errors.Is(err, ErrNotReady) {
		t.Fatalf("new operation before acknowledgement = %v", err)
	}
	if err := service.AcknowledgeBrowserOperation(ctx, actor, owner.WorkspaceID, fileID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "other.txt", Size: 5}, identity.AuditContext{}); !errors.Is(err, ErrLimit) {
		t.Fatalf("reservation released before cleanup = %v", err)
	}
	if cleaned, err := service.CleanupStaleFiles(ctx, time.Now()); cleaned != 1 || err != nil {
		t.Fatalf("verified cleanup = %d, %v", cleaned, err)
	}
	if _, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "other.txt", Size: 5}, identity.AuditContext{}); err != nil {
		t.Fatalf("capacity after verified cleanup = %v", err)
	}
}

func TestStreamQuotaRejectionReplaysLimit(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "stream-quota@example.com", Password: "long-enough-password", WorkspaceName: "Quota"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 20, 5, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := service.UploadBrowser(ctx, actor, owner.WorkspaceID, "one.txt", strings.NewReader("123456"), "stream-limit", 0, identity.AuditContext{}); !errors.Is(err, ErrLimit) {
			t.Fatalf("stream quota outcome = %v, want ErrLimit", err)
		}
	}
	if _, err := service.UploadBrowser(ctx, actor, owner.WorkspaceID, "one.txt", strings.NewReader("654321"), "stream-limit", 0, identity.AuditContext{}); !errors.Is(err, ErrOperationConflict) {
		t.Fatalf("changed rejected request = %v, want identity conflict", err)
	}
}

func TestNativeLongRejectedRetryRemainsUnconfirmed(t *testing.T) {
	for _, tc := range []struct {
		name           string
		maximum, quota int64
		want           error
	}{
		{"object", 5, 100, ErrObjectLimit},
		{"quota", 20, 5, ErrLimit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			db := openTestDB(t)
			auth, err := identity.NewService(db, config.SQLite)
			if err != nil {
				t.Fatal(err)
			}
			owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "native-" + tc.name + "@example.com", Password: "long-enough-password", WorkspaceName: "Native"}, identity.AuditContext{})
			if err != nil {
				t.Fatal(err)
			}
			store, err := newLocalStore(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			service := NewService(db, config.SQLite, auth, store, tc.maximum, tc.quota, 0, "")
			actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
			if err != nil {
				t.Fatal(err)
			}
			body := strings.Repeat("a", 100)
			if _, err := service.UploadBrowser(ctx, actor, owner.WorkspaceID, "one.txt", iotest.OneByteReader(strings.NewReader(body)), "native-long", 0, identity.AuditContext{}); !errors.Is(err, tc.want) {
				t.Fatalf("native rejection = %v, want %v", err, tc.want)
			}
			for _, retry := range []string{body, body[:99] + "b"} {
				reader := strings.NewReader(retry)
				if _, err := service.UploadBrowser(ctx, actor, owner.WorkspaceID, "one.txt", reader, "native-long", 0, identity.AuditContext{}); !errors.Is(err, ErrNotReady) || reader.Len() != len(retry) {
					t.Fatalf("native retry = %v, remaining %d", err, reader.Len())
				}
			}
			fileID, status, err := service.BrowserUnacknowledged(ctx, actor, owner.WorkspaceID)
			if err != nil || fileID == 0 || !status.CleanupPending {
				t.Fatalf("native unresolved operation = %s %+v: %v", fileID, status, err)
			}
			if cleaned, err := service.CleanupStaleFiles(ctx, time.Time{}); err != nil || cleaned != 1 {
				t.Fatalf("verified native cleanup = %d: %v", cleaned, err)
			}
		})
	}
}

func TestStreamTerminalOutcomesPersistAndReplay(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "terminal@example.com", Password: "long-enough-password", WorkspaceName: "Terminal"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 5, 100, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		key, name, contents string
		want                error
	}{
		{"oversized", "large.txt", "123456", ErrObjectLimit},
		{"invalid", "image.png", "text", ErrInvalidInput},
	} {
		for range 2 {
			if _, err := service.UploadIdentified(ctx, actor, owner.WorkspaceID, tc.name, strings.NewReader(tc.contents), tc.key, testFileDigest(tc.contents), identity.AuditContext{}); !errors.Is(err, tc.want) {
				t.Fatalf("%s retry = %v, want %v", tc.key, err, tc.want)
			}
		}
		var status string
		if err := db.QueryRow(`SELECT status FROM files WHERE original_name = ?`, tc.name).Scan(&status); err != nil || status != "failed" {
			t.Fatalf("%s terminal status = %s, %v", tc.key, status, err)
		}
	}
}

func TestReplayRejectsLongChangedBodyWithoutDrainingIt(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "bounded-replay@example.com", Password: "long-enough-password", WorkspaceName: "Replay"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 5, 100, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.UploadIdentified(ctx, actor, owner.WorkspaceID, "one.txt", strings.NewReader("123456"), "bounded-replay", testFileDigest("123456"), identity.AuditContext{}); !errors.Is(err, ErrObjectLimit) {
		t.Fatalf("original rejection = %v", err)
	}
	body := strings.NewReader(strings.Repeat("x", 1000))
	if _, err := service.UploadIdentified(ctx, actor, owner.WorkspaceID, "one.txt", body, "bounded-replay", testFileDigest(strings.Repeat("x", 1000)), identity.AuditContext{}); !errors.Is(err, ErrOperationConflict) {
		t.Fatalf("changed long replay = %v", err)
	}
	if consumed := 1000 - body.Len(); consumed > 12 {
		t.Fatalf("replay consumed %d bytes, want at most 12", consumed)
	}
}

func TestOversizedTerminalRetryUsesDeclaredDigest(t *testing.T) {
	for _, tc := range []struct {
		name           string
		maximum, quota int64
		want           error
	}{
		{"object", 5, 100, ErrObjectLimit},
		{"quota", 20, 5, ErrLimit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			db := openTestDB(t)
			auth, err := identity.NewService(db, config.SQLite)
			if err != nil {
				t.Fatal(err)
			}
			owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "long-" + tc.name + "@example.com", Password: "long-enough-password", WorkspaceName: "Long"}, identity.AuditContext{})
			if err != nil {
				t.Fatal(err)
			}
			store, err := newLocalStore(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			service := NewService(db, config.SQLite, auth, store, tc.maximum, tc.quota, 0, "")
			actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
			if err != nil {
				t.Fatal(err)
			}
			original := strings.Repeat("a", 100)
			if _, err := service.UploadIdentified(ctx, actor, owner.WorkspaceID, "one.txt", iotest.OneByteReader(strings.NewReader(original)), "long-retry", testFileDigest(original), identity.AuditContext{}); !errors.Is(err, tc.want) {
				t.Fatalf("initial rejection = %v, want %v", err, tc.want)
			}
			service = NewService(db, config.SQLite, auth, store, tc.maximum, tc.quota, 0, "")
			for _, body := range []string{original, original[:99] + "b"} {
				reader := strings.NewReader(body)
				if _, err := service.UploadIdentified(ctx, actor, owner.WorkspaceID, "one.txt", reader, "long-retry", testFileDigest(original), identity.AuditContext{}); !errors.Is(err, tc.want) {
					t.Fatalf("declared retry = %v, want %v", err, tc.want)
				}
				if reader.Len() != len(body) {
					t.Fatal("unverifiable retry consumed input")
				}
			}
			changed := original[:99] + "b"
			if _, err := service.UploadIdentified(ctx, actor, owner.WorkspaceID, "one.txt", strings.NewReader(changed), "long-retry", testFileDigest(changed), identity.AuditContext{}); !errors.Is(err, ErrOperationConflict) {
				t.Fatalf("changed declaration after restart = %v", err)
			}
		})
	}
}

func TestMultipartIdentityIsBoundAcrossActorsTargetsAndTypes(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "binding@example.com", Password: "long-enough-password", WorkspaceName: "Binding"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var otherUser identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email, created_at) VALUES (?, ?) RETURNING id`, "other-binding@example.com", now).Scan(&otherUser); err != nil {
		t.Fatal(err)
	}
	var otherWorkspace identity.WorkspaceID
	if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, "Other", now).Scan(&otherWorkspace); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'owner', ?), (?, ?, 'owner', ?)`, owner.WorkspaceID, otherUser, now, otherWorkspace, owner.UserID, now); err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 20, 100, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	otherActor, err := auth.Authorize(ctx, otherUser, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	otherTarget, err := auth.Authorize(ctx, owner.UserID, otherWorkspace, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	first, err := service.UploadIdentified(ctx, actor, owner.WorkspaceID, "one.txt", strings.NewReader("hello"), "binding-key", testFileDigest("hello"), identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	retry, err := service.UploadIdentified(ctx, actor, owner.WorkspaceID, "one.txt", strings.NewReader("hello"), "binding-key", testFileDigest("hello"), identity.AuditContext{})
	if err != nil || retry.ID != first.ID {
		t.Fatalf("same request retry = %+v, %v", retry, err)
	}
	restarted := NewService(db, config.SQLite, auth, store, 20, 100, 0, "")
	retry, err = restarted.UploadIdentified(ctx, actor, owner.WorkspaceID, "one.txt", strings.NewReader("hello"), "binding-key", testFileDigest("hello"), identity.AuditContext{})
	if err != nil || retry.ID != first.ID {
		t.Fatalf("retry after service restart = %+v, %v", retry, err)
	}
	for _, tc := range []struct {
		actor     identity.Principal
		workspace identity.WorkspaceID
	}{
		{otherActor, owner.WorkspaceID},
		{otherTarget, otherWorkspace},
	} {
		if _, err := service.UploadIdentified(ctx, tc.actor, tc.workspace, "one.txt", strings.NewReader("hello"), "binding-key", testFileDigest("hello"), identity.AuditContext{}); !errors.Is(err, ErrOperationConflict) {
			t.Fatalf("actor or target reuse = %v", err)
		}
	}
	if _, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "one.txt", Size: 5, OperationID: "binding-key"}, identity.AuditContext{}); !errors.Is(err, ErrOperationConflict) {
		t.Fatalf("operation type reuse = %v", err)
	}
}

func TestKnownSizeBrowserUploadsCanOverlap(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "parallel-browser@example.com", Password: "long-enough-password", WorkspaceName: "Parallel"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 5, 10, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	for _, operation := range []string{"known-a", "known-b"} {
		_, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "file.txt", Size: 5, OperationID: operation, RecoverInBrowser: true}, identity.AuditContext{})
		if err != nil {
			t.Fatalf("known-size operation %s = %v", operation, err)
		}
	}
}

func TestStreamedWriteFailureReleasesPendingQuota(t *testing.T) {
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(context.Background(), identity.BootstrapInput{
		Email: "streamed-failure@example.com", Password: "long-enough-password", WorkspaceName: "StreamedFailure",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(filepath.Join(t.TempDir(), "objects"))
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, &putFailureStore{ObjectStore: store}, 5, 5, 0, "")
	actor, err := auth.Authorize(context.Background(), owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	file, err := service.Initiate(context.Background(), actor, owner.WorkspaceID, InitiateInput{
		OriginalName: "one.txt", Size: 5, ContentType: "text/plain",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.PutContent(context.Background(), actor, owner.WorkspaceID, file.ID, strings.NewReader("hello"), identity.AuditContext{}); err == nil {
		t.Fatal("content write error = nil")
	}
	if _, err := service.Initiate(context.Background(), actor, owner.WorkspaceID, InitiateInput{
		OriginalName: "two.txt", Size: 5, ContentType: "text/plain",
	}, identity.AuditContext{}); !errors.Is(err, ErrLimit) {
		t.Fatalf("quota after content write failure = %v, want ErrLimit", err)
	}
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM files WHERE id = ?", file.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("reserved file count = %d, want 1", count)
	}
}

type putFailureStore struct {
	ObjectStore
}

func (*putFailureStore) Put(context.Context, string, io.Reader, int64, string) error {
	return errors.New("put failed")
}

func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(context.Background(), db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestFileStateTransitions(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "transitions@example.com", Password: "long-enough-password", WorkspaceName: "Transitions",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(filepath.Join(t.TempDir(), "objects"))
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 100, 100, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}

	// 1. Pending -> Ready (valid transition)
	file1, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{
		OriginalName: "valid_ready.txt", Size: 10, ContentType: "text/plain",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.transitionFile(ctx, nil, file1.ID, Pending, Ready); err != nil {
		t.Fatalf("Pending -> Ready transition failed: %v", err)
	}
	var status1 FileStatus
	if err := db.QueryRow("SELECT status FROM files WHERE id = ?", file1.ID).Scan(&status1); err != nil {
		t.Fatal(err)
	}
	if status1 != Ready {
		t.Fatalf("expected status %s, got %s", Ready, status1)
	}

	// 2. Pending -> Failed (valid transition)
	file2, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{
		OriginalName: "valid_failed.txt", Size: 10, ContentType: "text/plain",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.transitionFile(ctx, nil, file2.ID, Pending, Failed); err != nil {
		t.Fatalf("Pending -> Failed transition failed: %v", err)
	}
	var status2 FileStatus
	if err := db.QueryRow("SELECT status FROM files WHERE id = ?", file2.ID).Scan(&status2); err != nil {
		t.Fatal(err)
	}
	if status2 != Failed {
		t.Fatalf("expected status %s, got %s", Failed, status2)
	}

	// 3. Failed -> Ready (invalid transition: must fail)
	if err := service.transitionFile(ctx, nil, file2.ID, Failed, Ready); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("Failed -> Ready error = %v, want ErrInvalidTransition", err)
	}

	// 4. Ready -> Failed (invalid transition: must fail)
	if err := service.transitionFile(ctx, nil, file1.ID, Ready, Failed); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("Ready -> Failed error = %v, want ErrInvalidTransition", err)
	}

	// 5. Ready -> Ready (invalid self transition)
	if err := service.transitionFile(ctx, nil, file1.ID, Ready, Ready); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("Ready -> Ready error = %v, want ErrInvalidTransition", err)
	}

	// 6. Failed -> Failed (invalid self transition)
	if err := service.transitionFile(ctx, nil, file2.ID, Failed, Failed); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("Failed -> Failed error = %v, want ErrInvalidTransition", err)
	}

	// 7. Pending -> Pending (invalid self transition)
	file3, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{
		OriginalName: "pending_pending.txt", Size: 10, ContentType: "text/plain",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.transitionFile(ctx, nil, file3.ID, Pending, Pending); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("Pending -> Pending error = %v, want ErrInvalidTransition", err)
	}

	// 8. Transition on non-existent file
	if err := service.transitionFile(ctx, nil, FileID(999999), Pending, Ready); !errors.Is(err, ErrNotFound) {
		t.Fatalf("non-existent file transition error = %v, want ErrNotFound", err)
	}

	// 9. FromStatus mismatch when file in DB is already Failed
	if err := service.transitionFile(ctx, nil, file2.ID, Pending, Ready); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("stale fromStatus transition error = %v, want ErrInvalidTransition", err)
	}

	// 10. Within a transaction
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := service.transitionFile(ctx, tx, file3.ID, Pending, Ready); err != nil {
		t.Fatalf("tx transition Pending -> Ready failed: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	var status3 FileStatus
	if err := db.QueryRow("SELECT status FROM files WHERE id = ?", file3.ID).Scan(&status3); err != nil {
		t.Fatal(err)
	}
	if status3 != Ready {
		t.Fatalf("expected status %s, got %s", Ready, status3)
	}
}

func TestQuotaCalculationCleanupStaleAndFailedFiles(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "quota_cleanup@example.com", Password: "long-enough-password", WorkspaceName: "QuotaCleanup",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(filepath.Join(t.TempDir(), "objects"))
	if err != nil {
		t.Fatal(err)
	}
	// Total workspace quota is 10 bytes.
	service := NewService(db, config.SQLite, auth, store, 10, 10, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}

	// File 1: Ready file of 5 bytes.
	_, err = service.Upload(ctx, actor, owner.WorkspaceID, "file1.txt", strings.NewReader("12345"), identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}

	// File 2: Initiate 5 bytes (Pending) -> used is now 10 (quota full).
	file2, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{
		OriginalName: "file2.txt", Size: 5, ContentType: "text/plain",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}

	// Attempting file 3 should fail due to quota limit.
	_, err = service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{
		OriginalName: "file3.txt", Size: 5, ContentType: "text/plain",
	}, identity.AuditContext{})
	if !errors.Is(err, ErrLimit) {
		t.Fatalf("expected ErrLimit, got %v", err)
	}

	// Transition file2 to Failed. It should still count against quota until cleaned up.
	if err := service.transitionFile(ctx, nil, file2.ID, Pending, Failed); err != nil {
		t.Fatal(err)
	}

	// Attempting file 3 should still fail because failed files are quota-reserved.
	_, err = service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{
		OriginalName: "file3.txt", Size: 5, ContentType: "text/plain",
	}, identity.AuditContext{})
	if !errors.Is(err, ErrLimit) {
		t.Fatalf("expected ErrLimit for failed file still reserving quota, got %v", err)
	}

	cleaned, err := service.CleanupStaleFiles(ctx, time.Now().Add(time.Minute))
	if cleaned != 1 || err != nil {
		t.Fatalf("tracked cleanup = %d, %v", cleaned, err)
	}
	if _, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{
		OriginalName: "file3.txt", Size: 5, ContentType: "text/plain",
	}, identity.AuditContext{}); err != nil {
		t.Fatalf("quota after tracked cleanup = %v", err)
	}
}

func TestMarkFailedLogsTransitionError(t *testing.T) {
	var logs bytes.Buffer
	service := NewService(openTestDB(t), config.SQLite, nil, nil, 0, 0, 0, "")
	service.logger = slog.New(slog.NewTextHandler(&logs, nil))
	missingID := FileID(999999)
	service.markFailed(context.Background(), missingID)

	if !strings.Contains(logs.String(), "file_id="+missingID.String()) || !strings.Contains(logs.String(), ErrNotFound.Error()) {
		t.Fatalf("markFailed did not log its transition error; logs = %q", logs.String())
	}
}

func TestLocalCleanupFencesLaterWrites(t *testing.T) {
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := store.Put(ctx, "object", strings.NewReader("hello"), 5, "text/plain"); err != nil {
		t.Fatal(err)
	}
	if err := store.FenceAndDelete(ctx, "object"); err != nil {
		t.Fatal(err)
	}
	if err := store.Put(ctx, "object", strings.NewReader("hello"), 5, "text/plain"); !errors.Is(err, ErrNotReady) {
		t.Fatalf("write after cleanup = %v, want ErrNotReady", err)
	}
	if _, err := store.Head(ctx, "object"); !errors.Is(err, ErrObjectNotFound) {
		t.Fatalf("object after cleanup = %v, want ErrObjectNotFound", err)
	}
}
