package files

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"

	"example.com/dynamis-code/apps-template/internal/files/filestest"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

// A streamed S3 upload is written by the application, so the content write
// stores the bytes and leaves the file pending. Only Complete verifies the
// stored object and makes the file ready.
func TestStreamedS3UploadStaysPendingUntilComplete(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "streamed@example.com", Password: "long-enough-password", WorkspaceName: "Streamed",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newS3Store(ctx, s3TestStorage(filestest.S3Endpoint(t)))
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 16, 1024, 0, "streamed")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	if !service.RequiresCompletion() {
		t.Fatal("S3 content writes must wait for Complete before the file is ready")
	}
	pending, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{
		OriginalName: "notes.txt", Size: 5, ContentType: "text/plain",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	written, err := service.PutContent(ctx, actor, owner.WorkspaceID, pending.ID, strings.NewReader("hello"), identity.AuditContext{})
	if err != nil {
		t.Fatalf("content write = %v", err)
	}
	if written.Status != Pending {
		t.Fatalf("status after content write = %s, want pending", written.Status)
	}
	var confirmed int
	var writerToken string
	if err := db.QueryRow(`SELECT storage_write_confirmed, writer_token FROM files WHERE id = ?`, pending.ID).Scan(&confirmed, &writerToken); err != nil || confirmed != 1 || writerToken == "" {
		t.Fatalf("confirmed publication = %d, writer token %q: %v", confirmed, writerToken, err)
	}
	if _, err := service.Get(ctx, actor, owner.WorkspaceID, pending.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("get before complete = %v, want ErrNotFound", err)
	}
	ready, err := service.Complete(ctx, actor, owner.WorkspaceID, pending.ID, identity.AuditContext{})
	if err != nil {
		t.Fatalf("complete = %v", err)
	}
	if ready.Status != Ready || ready.SHA256 == nil || ready.Size != 5 {
		t.Fatalf("completed file = %+v", ready)
	}
	_, reader, err := service.Open(ctx, actor, owner.WorkspaceID, pending.ID)
	if err != nil {
		t.Fatal(err)
	}
	content, err := io.ReadAll(reader)
	reader.Close()
	if err != nil || string(content) != "hello" {
		t.Fatalf("content = %q, error = %v", content, err)
	}
}

func TestS3CompleteRejectsUnconfirmedObject(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "s3-unconfirmed@example.com", Password: "long-enough-password", WorkspaceName: "Unconfirmed"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newS3Store(ctx, s3TestStorage(filestest.S3Endpoint(t)))
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 10, 100, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	file, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "one.txt", Size: 5}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	token, err := service.claimWriter(ctx, file.ID)
	if err != nil || token == "" {
		t.Fatalf("writer claim = %q: %v", token, err)
	}
	if err := store.Put(ctx, service.storedObjectKey(file), strings.NewReader("hello"), 5, "text/plain"); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.confirmStorageWrite(ctx, tx, file, "stale-token"); !errors.Is(err, ErrNotReady) {
		tx.Rollback()
		t.Fatalf("stale writer confirmed publication = %v", err)
	}
	_ = tx.Rollback()
	if _, err := service.claimWriter(ctx, file.ID); !errors.Is(err, ErrNotReady) {
		t.Fatalf("concurrent writer reused key = %v", err)
	}
	if _, err := service.Complete(ctx, actor, owner.WorkspaceID, file.ID, identity.AuditContext{}); !errors.Is(err, ErrNotReady) {
		t.Fatalf("unconfirmed S3 object completed = %v", err)
	}
	if _, err := db.Exec(`UPDATE files SET updated_at = ? WHERE id = ?`, stamp(time.Now().Add(-UploadLeaseDuration-time.Second)), file.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.claimWriter(ctx, file.ID); !errors.Is(err, ErrNotReady) {
		t.Fatalf("expired writer reused key = %v", err)
	}
	if cleaned, err := service.CleanupStaleFiles(ctx, time.Now()); cleaned != 0 || !errors.Is(err, ErrNotSupported) {
		t.Fatalf("ambiguous S3 cleanup = %d: %v", cleaned, err)
	}
	var confirmed int
	var retained int64
	if err := db.QueryRow(`SELECT storage_write_confirmed, size FROM files WHERE id = ?`, file.ID).Scan(&confirmed, &retained); err != nil || confirmed != 0 || retained != 5 {
		t.Fatalf("ambiguous S3 reservation = %d, confirmed %d: %v", retained, confirmed, err)
	}
}

func TestS3UnpublishedFailureCleanupAndAmbiguousPut(t *testing.T) {
	testS3UnpublishedFailureCleanupAndAmbiguousPut(t, openTestDB(t), config.SQLite)
}

func testS3UnpublishedFailureCleanupAndAmbiguousPut(t *testing.T, db *sql.DB, driver config.DatabaseDriver) {
	t.Helper()
	ctx := context.Background()
	auth, err := identity.NewService(db, driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "s3-preput@example.com", Password: "long-enough-password", WorkspaceName: "Pre-PUT"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newS3Store(ctx, s3TestStorage(filestest.S3Endpoint(t)))
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, driver, auth, store, 4, 4, 0, "")
	peer := NewService(db, driver, auth, store, 4, 4, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	unclaimed, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "unclaimed.txt", Size: 4}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.CancelUpload(ctx, actor, owner.WorkspaceID, unclaimed.ID); err != nil {
		t.Fatal(err)
	}
	if cleaned, err := peer.CleanupStaleFiles(ctx, time.Time{}); err != nil || cleaned != 1 {
		t.Fatalf("unclaimed upload cleanup = %d: %v", cleaned, err)
	}
	if _, err := service.claimWriter(ctx, unclaimed.ID); !errors.Is(err, ErrNotReady) {
		t.Fatalf("writer started after unclaimed cleanup: %v", err)
	}
	digest := sha256.Sum256([]byte("text"))
	if _, err := service.UploadIdentified(ctx, actor, owner.WorkspaceID, "image.png", strings.NewReader("text"), "invalid-content", digest, identity.AuditContext{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid upload = %v", err)
	}
	var invalidID FileID
	if err := db.QueryRow(`SELECT id FROM files WHERE original_name = 'image.png'`).Scan(&invalidID); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	released, releaseErr := peer.releaseUnpublishedReservation(ctx, tx, invalidID)
	rollbackErr := tx.Rollback()
	if releaseErr != nil || !released || rollbackErr != nil {
		t.Fatalf("transactional unpublished release = %t, %v, rollback %v", released, releaseErr, rollbackErr)
	}
	if _, err := peer.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "blocked.txt", Size: 1}, identity.AuditContext{}); !errors.Is(err, ErrLimit) {
		t.Fatalf("uncleaned stage did not retain charge: %v", err)
	}
	if cleaned, err := peer.CleanupStaleFiles(ctx, time.Time{}); err != nil || cleaned != 1 {
		t.Fatalf("confirmed unpublished cleanup = %d: %v", cleaned, err)
	}
	if _, err := peer.UploadIdentified(ctx, actor, owner.WorkspaceID, "image.png", strings.NewReader("text"), "invalid-content", digest, identity.AuditContext{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid upload retry = %v", err)
	}
	pending, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "held.txt", Size: 4}, identity.AuditContext{})
	if err != nil {
		t.Fatalf("capacity not released after stage removal: %v", err)
	}
	reader := &gatedFileReader{started: make(chan struct{}), release: make(chan struct{})}
	result := make(chan error, 1)
	go func() {
		_, err := service.PutContent(ctx, actor, owner.WorkspaceID, pending.ID, reader, identity.AuditContext{})
		result <- err
	}()
	<-reader.started
	_, ageErr := db.Exec(database.Rebind(driver, `UPDATE files SET updated_at = ? WHERE id = ?`), stamp(time.Now().Add(-UploadLeaseDuration-time.Second)), pending.ID)
	cleaned, cleanupErr := peer.CleanupStaleFiles(ctx, time.Now())
	close(reader.release)
	<-result
	if ageErr != nil || cleaned != 0 || !errors.Is(cleanupErr, ErrNotSupported) {
		t.Fatalf("live staging released before owner cleanup: aged=%v, cleaned=%d, err=%v", ageErr, cleaned, cleanupErr)
	}
	if cleaned, err := peer.CleanupStaleFiles(ctx, time.Now()); err != nil || cleaned != 1 {
		t.Fatalf("staging cleanup retry = %d: %v", cleaned, err)
	}
	var staleToken string
	if err := db.QueryRow(database.Rebind(driver, `SELECT writer_token FROM files WHERE id = ?`), pending.ID).Scan(&staleToken); err != nil {
		t.Fatal(err)
	}
	if err := service.markObjectWriteStarted(ctx, pending.ID, staleToken); !errors.Is(err, ErrNotReady) {
		t.Fatalf("stale writer started PUT after cleanup: %v", err)
	}
	pending, err = peer.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "ambiguous.txt", Size: 4}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	timeoutService := NewService(db, driver, auth, &timeoutPutStore{ObjectStore: store}, 4, 4, 0, "")
	if _, err := timeoutService.PutContent(ctx, actor, owner.WorkspaceID, pending.ID, strings.NewReader("good"), identity.AuditContext{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("ambiguous S3 PUT = %v", err)
	}
	for range 2 {
		if cleaned, err := peer.CleanupStaleFiles(ctx, time.Now()); cleaned != 0 || !errors.Is(err, ErrNotSupported) {
			t.Fatalf("ambiguous S3 cleanup = %d: %v", cleaned, err)
		}
	}
	var retained int64
	if err := db.QueryRow(database.Rebind(driver, `SELECT size FROM files WHERE id = ?`), pending.ID).Scan(&retained); err != nil || retained != 4 {
		t.Fatalf("ambiguous PUT retained charge = %d: %v", retained, err)
	}
}

type unconfirmedStageRemovalStore struct{ ObjectStore }

func (s *unconfirmedStageRemovalStore) Stage(ctx context.Context, key string) (*os.File, func() error, error) {
	file, closeStage, err := s.ObjectStore.Stage(ctx, key)
	if err != nil {
		return nil, nil, err
	}
	return file, func() error {
		return errors.Join(closeStage(), errors.New("stage removal could not be confirmed"))
	}, nil
}

func TestS3UnconfirmedStageRemovalRetainsCharge(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "s3-stage-error@example.com", Password: "long-enough-password", WorkspaceName: "Stage error"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newS3Store(ctx, s3TestStorage(filestest.S3Endpoint(t)))
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, &unconfirmedStageRemovalStore{ObjectStore: store}, 4, 4, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Upload(ctx, actor, owner.WorkspaceID, "image.png", strings.NewReader("text"), identity.AuditContext{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid upload = %v", err)
	}
	if cleaned, err := service.CleanupStaleFiles(ctx, time.Now()); cleaned != 0 || !errors.Is(err, ErrNotSupported) {
		t.Fatalf("unconfirmed stage cleanup = %d: %v", cleaned, err)
	}
	var size int64
	if err := db.QueryRow(`SELECT size FROM files`).Scan(&size); err != nil || size != 4 {
		t.Fatalf("unconfirmed stage retained charge = %d: %v", size, err)
	}
}

// Failed writes retain their reservation until storage fencing and cleanup succeed.
func TestStreamedS3WriteFailureRetainsQuota(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "streamfail@example.com", Password: "long-enough-password", WorkspaceName: "StreamFail",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newS3Store(ctx, s3TestStorage(filestest.S3Endpoint(t)))
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, &failingPutStore{ObjectStore: store}, 5, 5, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	file, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{
		OriginalName: "one.txt", Size: 5, ContentType: "text/plain",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.PutContent(ctx, actor, owner.WorkspaceID, file.ID, strings.NewReader("hello"), identity.AuditContext{}); err == nil {
		t.Fatal("content write error = nil, want the store failure")
	}
	if _, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{
		OriginalName: "two.txt", Size: 5, ContentType: "text/plain",
	}, identity.AuditContext{}); !errors.Is(err, ErrLimit) {
		t.Fatalf("quota after failed write = %v, want ErrLimit", err)
	}
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM files WHERE id = ?", file.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("reserved file count = %d, want 1", count)
	}
	if cleaned, err := service.CleanupStaleFiles(ctx, time.Now().Add(time.Minute)); cleaned != 0 || !errors.Is(err, ErrNotSupported) {
		t.Fatalf("unfenced S3 cleanup = %d, %v", cleaned, err)
	}
}

func TestBrowserS3FailureNeverReleasesUnfencedCapacity(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "native-s3@example.com", Password: "long-enough-password", WorkspaceName: "Native S3"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newS3Store(ctx, s3TestStorage(filestest.S3Endpoint(t)))
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, &failingPutStore{ObjectStore: store}, 5, 5, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.UploadBrowser(ctx, actor, owner.WorkspaceID, "one.txt", strings.NewReader("hello"), "native-s3", 0, identity.AuditContext{}); err == nil {
		t.Fatal("S3 write failure was ignored")
	}
	fileID, status, err := service.BrowserUnacknowledged(ctx, actor, owner.WorkspaceID)
	if err != nil || status.State != "failed" || !status.CleanupPending {
		t.Fatalf("native S3 outcome = %s %+v %v", fileID, status, err)
	}
	if err := service.AcknowledgeBrowserOperation(ctx, actor, owner.WorkspaceID, fileID); err != nil {
		t.Fatal(err)
	}
	if cleaned, err := service.CleanupStaleFiles(ctx, time.Now().Add(time.Minute)); cleaned != 0 || !errors.Is(err, ErrNotSupported) {
		t.Fatalf("unfenced native S3 cleanup = %d, %v", cleaned, err)
	}
	if _, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "two.txt", Size: 5}, identity.AuditContext{}); !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) {
		t.Fatalf("unfenced native S3 reservation did not block growth: %v", err)
	}
	var size int64
	if err := db.QueryRow(`SELECT size FROM files WHERE id = ?`, fileID).Scan(&size); err != nil || size != 5 {
		t.Fatalf("unfenced native S3 charge = %d, %v", size, err)
	}
}

func TestS3ExpiredStageRemainsUncertainAndCharged(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "active-s3@example.com", Password: "long-enough-password", WorkspaceName: "Active S3"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newS3Store(ctx, s3TestStorage(filestest.S3Endpoint(t)))
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 5, 10, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	file, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "pending.txt", Size: 5}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.claimWriter(ctx, file.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CleanupStaleFiles(ctx, time.Time{}); err != nil {
		t.Fatalf("live S3 lease incorrectly blocked = %v", err)
	}
	if _, err := db.Exec(`UPDATE files SET updated_at = ? WHERE id = ?`, stamp(time.Now().Add(-UploadLeaseDuration-time.Second)), file.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CleanupStaleFiles(ctx, time.Time{}); !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) || !errors.Is(err, ErrNotSupported) {
		t.Fatalf("S3 stage uncertainty = %v", err)
	}
	if _, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "blocked.txt", Size: 1}, identity.AuditContext{}); !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) {
		t.Fatalf("S3 uncertain stage allowed growth: %v", err)
	}
	if cleaned, err := service.CleanupStaleFiles(ctx, time.Now()); cleaned != 0 || !errors.Is(err, ErrNotSupported) {
		t.Fatalf("S3 unfenced cleanup = %d, %v", cleaned, err)
	}
	var size int64
	if err := db.QueryRow(`SELECT size FROM files WHERE id = ?`, file.ID).Scan(&size); err != nil || size != 5 {
		t.Fatalf("S3 uncertain charge = %d, %v", size, err)
	}
}

// A viewer can read the workspace but cannot stream content into it.
func TestStreamedS3ContentWriteDeniesViewer(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "viewerwrite@example.com", Password: "long-enough-password", WorkspaceName: "ViewerWrite",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newS3Store(ctx, s3TestStorage(filestest.S3Endpoint(t)))
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 16, 1024, 0, "")
	ownerActor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	pending, err := service.Initiate(ctx, ownerActor, owner.WorkspaceID, InitiateInput{
		OriginalName: "notes.txt", Size: 5, ContentType: "text/plain",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var viewerID identity.UserID
	if err := db.QueryRow("INSERT INTO users (email, password_hash, created_at) VALUES (?, NULL, ?) RETURNING id", "viewer-only@example.com", now).Scan(&viewerID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, 'viewer', 1, 'Viewer', '[]', '[{\"Permission\":\"resources:read\"},{\"Permission\":\"files:read\"}]')", owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if err := auth.AddMember(ctx, ownerActor, viewerID, identity.Member, identity.AuditContext{}, "viewer"); err != nil {
		t.Fatal(err)
	}
	viewer, err := auth.Authorize(ctx, viewerID, owner.WorkspaceID, identity.ResourcesRead)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.PutContent(ctx, viewer, owner.WorkspaceID, pending.ID, strings.NewReader("hello"), identity.AuditContext{}); err != identity.ErrForbidden {
		t.Fatalf("viewer content write = %v, want forbidden", err)
	}
	if _, err := store.Head(ctx, service.storedObjectKey(pending)); !errors.Is(err, ErrObjectNotFound) {
		t.Fatalf("object after denied write = %v, want ErrObjectNotFound", err)
	}
}

func s3TestStorage(endpoint string) config.Storage {
	return config.Storage{
		Driver: config.StorageS3, S3Endpoint: endpoint, S3Region: "us-east-1",
		S3Bucket: "files", S3AccessKeyID: testS3AccessKeyID, S3SecretAccessKey: testS3SecretAccessKey,
		S3ForcePathStyle: true, S3ConfirmedPutSemantics: true, S3VersionedSnapshots: true,
	}
}

type failingPutStore struct {
	ObjectStore
}

func (*failingPutStore) Put(context.Context, string, io.Reader, int64, string) error {
	return errors.New("put failed")
}

type timeoutPutStore struct{ ObjectStore }

func (*timeoutPutStore) Put(context.Context, string, io.Reader, int64, string) error {
	return context.DeadlineExceeded
}

func TestS3AmbiguousPutTimeoutNeverProvesPublication(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "s3-timeout@example.com", Password: "long-enough-password", WorkspaceName: "Timeout"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newS3Store(ctx, s3TestStorage(filestest.S3Endpoint(t)))
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, &timeoutPutStore{ObjectStore: store}, 5, 5, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Upload(ctx, actor, owner.WorkspaceID, "one.txt", strings.NewReader("hello"), identity.AuditContext{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("ambiguous PUT = %v", err)
	}
	var fileID FileID
	var confirmed int
	var retained int64
	if err := db.QueryRow(`SELECT id, storage_write_confirmed, size FROM files`).Scan(&fileID, &confirmed, &retained); err != nil || confirmed != 0 || retained != 5 {
		t.Fatalf("ambiguous publication = %s, confirmed %d, retained %d: %v", fileID, confirmed, retained, err)
	}
	if _, err := service.claimWriter(ctx, fileID); !errors.Is(err, ErrNotReady) {
		t.Fatalf("second claimant after timeout = %v", err)
	}
	if cleaned, err := service.CleanupStaleFiles(ctx, time.Now()); cleaned != 0 || !errors.Is(err, ErrNotSupported) {
		t.Fatalf("ambiguous timeout cleanup = %d: %v", cleaned, err)
	}
}

type interruptRangeClient struct {
	client s3.HTTPClient
	cancel context.CancelFunc
	ranges int
}

func (c *interruptRangeClient) Do(request *http.Request) (*http.Response, error) {
	if request.Header.Get("Range") != "" {
		c.ranges++
		if c.ranges == 2 {
			c.cancel()
			return nil, context.Canceled
		}
	}
	return c.client.Do(request)
}

type mutateRangeClient struct {
	client s3.HTTPClient
	mutate func() error
	ranges int
}

func (c *mutateRangeClient) Do(request *http.Request) (*http.Response, error) {
	if request.Header.Get("Range") != "" {
		c.ranges++
		if c.ranges == 2 {
			if err := c.mutate(); err != nil {
				return nil, err
			}
		}
	}
	return c.client.Do(request)
}

type invalidRangeClient struct {
	client s3.HTTPClient
	status bool
}

func (c *invalidRangeClient) Do(request *http.Request) (*http.Response, error) {
	response, err := c.client.Do(request)
	if err == nil && request.Header.Get("Range") != "" {
		if c.status {
			response.StatusCode = http.StatusOK
		} else {
			response.Header.Set("Content-Range", "bytes 0-0/1")
		}
	}
	return response, err
}

func TestS3LargeConfirmedObjectResumesWithFullStream(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "s3-large@example.com", Password: "long-enough-password", WorkspaceName: "Large"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newS3Store(ctx, s3TestStorage(filestest.S3Endpoint(t)))
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 20<<20, 40<<20, 0, "large")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if _, err := db.Exec(`UPDATE file_reconciliation_state SET s3_lease_token = ?, s3_lease_until = ? WHERE id = 1`, "live", stamp(now.Add(time.Minute))); err != nil {
		t.Fatal(err)
	}
	if err := service.renewS3Lease(ctx, "stale", now); !errors.Is(err, ErrNotReady) {
		t.Fatalf("stale S3 lease renewal = %v", err)
	}
	if err := service.renewS3Lease(ctx, "live", now); err != nil {
		t.Fatalf("live S3 lease renewal = %v", err)
	}
	if err := service.renewS3Lease(ctx, "live", now.Add(3*time.Minute)); !errors.Is(err, ErrNotReady) {
		t.Fatalf("expired S3 lease renewal = %v", err)
	}
	if _, err := db.Exec(`UPDATE file_reconciliation_state SET s3_lease_token = NULL, s3_lease_until = NULL WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	file, err := service.Upload(ctx, actor, owner.WorkspaceID, "one.txt", strings.NewReader(strings.Repeat("a", 17<<20)), identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE files SET accounting_uncertain = 1 WHERE id = ?`, file.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CleanupStaleFiles(ctx, time.Time{}); err != nil {
		t.Fatalf("deferred S3 verification = %v", err)
	}
	var size int64
	var uncertain int
	if err := db.QueryRow(`SELECT size, accounting_uncertain FROM files WHERE id = ?`, file.ID).Scan(&size, &uncertain); err != nil || size != 17<<20 || uncertain != 1 {
		t.Fatalf("S3 retained accounting = %d, uncertain = %d: %v", size, uncertain, err)
	}
	if _, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "blocked.txt", Size: 1}, identity.AuditContext{}); !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) {
		t.Fatalf("growth with unverified S3 object = %v", err)
	}
	var previousOffset int64
	for range 2 {
		interrupted, cancel := context.WithCancel(ctx)
		options := store.client.Options()
		options.HTTPClient = &interruptRangeClient{client: options.HTTPClient, cancel: cancel}
		interruptedStore := *store
		interruptedStore.client = s3.New(options)
		restarted := NewService(db, config.SQLite, auth, &interruptedStore, 20<<20, 40<<20, 0, "large")
		err := restarted.ReconcileConfirmedS3(interrupted)
		cancel()
		if !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) {
			t.Fatalf("interrupted S3 verification = %v", err)
		}
		var offset int64
		if err := db.QueryRow(`SELECT byte_offset FROM file_s3_progress WHERE file_id = ?`, file.ID).Scan(&offset); err != nil || offset <= previousOffset {
			t.Fatalf("S3 checkpoint did not advance from %d to %d: %v", previousOffset, offset, err)
		}
		previousOffset = offset
		if err := db.QueryRow(`SELECT size, accounting_uncertain FROM files WHERE id = ?`, file.ID).Scan(&size, &uncertain); err != nil || size != 17<<20 || uncertain != 1 {
			t.Fatalf("interrupted S3 accounting = %d, uncertain = %d: %v", size, uncertain, err)
		}
		if _, err := restarted.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "blocked.txt", Size: 1}, identity.AuditContext{}); !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) {
			t.Fatalf("growth after interrupted S3 verification = %v", err)
		}
	}
	restarted := NewService(db, config.SQLite, auth, store, 20<<20, 40<<20, 0, "large")
	if err := restarted.ReconcileConfirmedS3(ctx); err != nil {
		t.Fatalf("confirmed S3 verification after restart = %v", err)
	}
	if err := db.QueryRow(`SELECT size, accounting_uncertain FROM files WHERE id = ?`, file.ID).Scan(&size, &uncertain); err != nil || size != 17<<20 || uncertain != 0 {
		t.Fatalf("verified S3 accounting = %d, uncertain = %d: %v", size, uncertain, err)
	}
	var scans int
	if err := db.QueryRow(`SELECT COUNT(*) FROM file_s3_verification WHERE file_id = ?`, file.ID).Scan(&scans); err != nil || scans != 1 {
		t.Fatalf("durable S3 verification = %d: %v", scans, err)
	}
	if _, err := store.client.PutObject(ctx, &s3.PutObjectInput{Bucket: aws.String(store.bucket), Key: aws.String(service.storedObjectKey(file)), Body: strings.NewReader(strings.Repeat("b", 17<<20)), ContentLength: aws.Int64(17 << 20)}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE file_s3_verification SET verified_at = ? WHERE file_id = ?`, stamp(time.Now().Add(-25*time.Hour)), file.ID); err != nil {
		t.Fatal(err)
	}
	if err := restarted.ReconcileConfirmedS3(ctx); !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) {
		t.Fatalf("S3 changed object verification = %v", err)
	}
	if err := db.QueryRow(`SELECT size, accounting_uncertain FROM files WHERE id = ?`, file.ID).Scan(&size, &uncertain); err != nil || size != 17<<20 || uncertain != 1 {
		t.Fatalf("changed S3 accounting = %d, uncertain = %d: %v", size, uncertain, err)
	}
}

func TestS3VersionChangeDuringVerificationRetainsCharge(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "s3-mutation@example.com", Password: "long-enough-password", WorkspaceName: "Mutation"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newS3Store(ctx, s3TestStorage(filestest.S3Endpoint(t)))
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 6<<20, 12<<20, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	file, err := service.Upload(ctx, actor, owner.WorkspaceID, "one.txt", strings.NewReader(strings.Repeat("a", 5<<20)), identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE files SET accounting_uncertain = 1 WHERE id = ?`, file.ID); err != nil {
		t.Fatal(err)
	}
	options := store.client.Options()
	client := &mutateRangeClient{client: options.HTTPClient}
	client.mutate = func() error {
		_, err := store.client.PutObject(ctx, &s3.PutObjectInput{Bucket: aws.String(store.bucket), Key: aws.String(service.storedObjectKey(file)), Body: strings.NewReader(strings.Repeat("b", 5<<20)), ContentLength: aws.Int64(5 << 20)})
		return err
	}
	options.HTTPClient = client
	mutatingStore := *store
	mutatingStore.client = s3.New(options)
	scanner := NewService(db, config.SQLite, auth, &mutatingStore, 6<<20, 12<<20, 0, "")
	if err := scanner.ReconcileConfirmedS3(ctx); !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) {
		t.Fatalf("changed current version accepted: %v", err)
	}
	var size int64
	var uncertain int
	if err := db.QueryRow(`SELECT size, accounting_uncertain FROM files WHERE id = ?`, file.ID).Scan(&size, &uncertain); err != nil || size != 5<<20 || uncertain != 1 {
		t.Fatalf("changed version accounting = %d, uncertain = %d: %v", size, uncertain, err)
	}
	if _, err := store.client.PutObject(ctx, &s3.PutObjectInput{Bucket: aws.String(store.bucket), Key: aws.String(service.storedObjectKey(file)), Body: strings.NewReader(strings.Repeat("a", 5<<20)), ContentLength: aws.Int64(5 << 20)}); err != nil {
		t.Fatal(err)
	}
	client.ranges = 0
	client.mutate = func() error {
		_, err := db.Exec(`UPDATE file_reconciliation_state SET s3_lease_token = ?, s3_lease_until = ? WHERE id = 1`, "replacement-worker", stamp(time.Now().Add(time.Minute)))
		return err
	}
	if err := scanner.ReconcileConfirmedS3(ctx); !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) {
		t.Fatalf("stale worker committed after lease replacement: %v", err)
	}
	if err := db.QueryRow(`SELECT size, accounting_uncertain FROM files WHERE id = ?`, file.ID).Scan(&size, &uncertain); err != nil || size != 5<<20 || uncertain != 1 {
		t.Fatalf("stale worker accounting = %d, uncertain = %d: %v", size, uncertain, err)
	}
	if _, err := db.Exec(`UPDATE file_reconciliation_state SET s3_lease_token = NULL, s3_lease_until = NULL WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	for _, badStatus := range []bool{false, true} {
		options = store.client.Options()
		options.HTTPClient = &invalidRangeClient{client: options.HTTPClient, status: badStatus}
		invalidStore := *store
		invalidStore.client = s3.New(options)
		invalidScanner := NewService(db, config.SQLite, auth, &invalidStore, 6<<20, 12<<20, 0, "")
		if err := invalidScanner.ReconcileConfirmedS3(ctx); !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) {
			t.Fatalf("invalid range (bad status %t) accepted: %v", badStatus, err)
		}
		if err := db.QueryRow(`SELECT size, accounting_uncertain FROM files WHERE id = ?`, file.ID).Scan(&size, &uncertain); err != nil || size != 5<<20 || uncertain != 1 {
			t.Fatalf("invalid range accounting = %d, uncertain = %d: %v", size, uncertain, err)
		}
	}
}

func TestS3LegacyReadyObjectRequiresWriterEvidence(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "s3-legacy@example.com", Password: "long-enough-password", WorkspaceName: "Legacy"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newS3Store(ctx, s3TestStorage(filestest.S3Endpoint(t)))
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
	if _, err := db.Exec(`UPDATE files SET accounting_uncertain = 1, confirmed_provider = 'other-provider' WHERE id = ?`, file.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CleanupStaleFiles(ctx, time.Time{}); !errors.Is(err, ErrNotSupported) {
		t.Fatalf("mismatched provider proof = %v", err)
	}
	if err := service.ReconcileConfirmedS3(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE files SET accounting_uncertain = 1, confirmed_provider = ?, confirmed_writer_token = 'stale' WHERE id = ?`, store.PublicationProvider(), file.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CleanupStaleFiles(ctx, time.Time{}); !errors.Is(err, ErrNotSupported) {
		t.Fatalf("mismatched writer proof = %v", err)
	}
	if err := service.ReconcileConfirmedS3(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE files SET accounting_uncertain = 1, storage_write_confirmed = 0, writer_token = NULL WHERE id = ?`, file.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CleanupStaleFiles(ctx, time.Time{}); !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) || !errors.Is(err, ErrNotSupported) {
		t.Fatalf("legacy S3 verification = %v", err)
	}
	if err := service.ReconcileConfirmedS3(ctx); err != nil {
		t.Fatal(err)
	}
	var size int64
	var uncertain, audits int
	if err := db.QueryRow(`SELECT size, accounting_uncertain FROM files WHERE id = ?`, file.ID).Scan(&size, &uncertain); err != nil || size != 5 || uncertain != 1 {
		t.Fatalf("legacy S3 accounting = %d, uncertain = %d: %v", size, uncertain, err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM audit_events WHERE target_key = ? AND event_type = 'workspace.capacity.uncertain'`, file.ID).Scan(&audits); err != nil || audits == 0 {
		t.Fatalf("legacy S3 audit count = %d: %v", audits, err)
	}
	if _, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "blocked.txt", Size: 1}, identity.AuditContext{}); !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) {
		t.Fatalf("legacy S3 growth = %v", err)
	}
}

func TestUnverifiedS3ProviderBlocksNewWritesBeforeReservation(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "s3-provider@example.com", Password: "long-enough-password", WorkspaceName: "Provider"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cfg := s3TestStorage(filestest.S3Endpoint(t))
	cfg.S3ConfirmedPutSemantics = false
	store, err := newS3Store(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 20, 100, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "one.txt", Size: 5}, identity.AuditContext{}); !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) || !errors.Is(err, ErrNotSupported) {
		t.Fatalf("unverified provider admission = %v", err)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM files`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("unverified provider reserved %d files: %v", count, err)
	}
	cfg.S3ConfirmedPutSemantics = true
	verifiedStore, err := newS3Store(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	verified := NewService(db, config.SQLite, auth, verifiedStore, 20, 100, 0, "")
	file, err := verified.Upload(ctx, actor, owner.WorkspaceID, "one.txt", strings.NewReader("hello"), identity.AuditContext{})
	if err != nil {
		t.Fatalf("verified instance upload = %v", err)
	}
	_, reader, err := service.Open(ctx, actor, owner.WorkspaceID, file.ID)
	if err != nil {
		t.Fatalf("read through unverified instance = %v", err)
	}
	content, readErr := io.ReadAll(reader)
	_ = reader.Close()
	if readErr != nil || string(content) != "hello" {
		t.Fatalf("read through unverified instance = %q: %v", content, readErr)
	}
	if _, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "two.txt", Size: 1}, identity.AuditContext{}); !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) {
		t.Fatalf("unverified instance accepted write in mixed configuration = %v", err)
	}
	cfg.S3VersionedSnapshots = false
	unversionedStore, err := newS3Store(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	unversioned := NewService(db, config.SQLite, auth, unversionedStore, 20, 100, 0, "")
	_, reader, err = unversioned.Open(ctx, actor, owner.WorkspaceID, file.ID)
	if err != nil {
		t.Fatalf("read through unversioned instance = %v", err)
	}
	content, readErr = io.ReadAll(reader)
	_ = reader.Close()
	if readErr != nil || string(content) != "hello" {
		t.Fatalf("read through unversioned instance = %q: %v", content, readErr)
	}
	if _, err := unversioned.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "three.txt", Size: 1}, identity.AuditContext{}); !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) {
		t.Fatalf("unversioned provider accepted write = %v", err)
	}
	if err := unversioned.ReconcileConfirmedS3(ctx); !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) {
		t.Fatalf("unversioned provider reconciliation = %v", err)
	}
}
