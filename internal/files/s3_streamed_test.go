package files

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/files/filestest"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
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
	if err := service.claimWriter(ctx, file.ID); err != nil {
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
		S3Bucket: "files", S3ForcePathStyle: true,
	}
}

type failingPutStore struct {
	ObjectStore
}

func (*failingPutStore) Put(context.Context, string, io.Reader, int64, string) error {
	return errors.New("put failed")
}
