package files

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	awss3 "github.com/aws/aws-sdk-go-v2/service/s3"

	"example.com/dynamis-code/apps-template/internal/files/filestest"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

// TestPostgresFileStateTransitions exercises the file transition executor
// against a fresh PostgreSQL database, covering Postgres placeholder rebinding
// and the typed FileStatus scan on the Postgres driver.
func TestPostgresFileStateTransitions(t *testing.T) {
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
	name := "files_" + hex.EncodeToString(suffix[:])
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
	db, err := database.Open(ctx, config.Database{Driver: config.Postgres, URL: parsed.String(), MaxOpenConns: 4, MaxIdleConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, config.Postgres); err != nil {
		t.Fatal(err)
	}

	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "files-postgres@example.com", Password: "long-enough-password", WorkspaceName: "Files PostgreSQL",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(filepath.Join(t.TempDir(), "objects"))
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.Postgres, auth, store, 100, 100, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	initiate := func(originalName string) File {
		t.Helper()
		file, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{
			OriginalName: originalName, Size: 10, ContentType: "text/plain",
		}, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		return file
	}
	statusOf := func(fileID FileID) FileStatus {
		t.Helper()
		var status FileStatus
		if err := db.QueryRowContext(ctx, "SELECT status FROM files WHERE id = $1", fileID).Scan(&status); err != nil {
			t.Fatal(err)
		}
		return status
	}
	seedVerifiedObject := func(file File) {
		t.Helper()
		const contents = "0123456789"
		if err := store.Put(ctx, service.storedObjectKey(file), strings.NewReader(contents), int64(len(contents)), "text/plain"); err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256([]byte(contents))
		if _, err := db.ExecContext(ctx, `UPDATE files SET sha256 = $1 WHERE id = $2`, hex.EncodeToString(digest[:]), file.ID); err != nil {
			t.Fatal(err)
		}
	}

	ready := initiate("postgres_ready.txt")
	seedVerifiedObject(ready)
	if err := service.transitionFile(ctx, nil, ready.ID, Pending, Ready); err != nil {
		t.Fatalf("Pending -> Ready on Postgres failed: %v", err)
	}
	if got := statusOf(ready.ID); got != Ready {
		t.Fatalf("status = %q, want %q", got, Ready)
	}
	if err := service.transitionFile(ctx, nil, ready.ID, Pending, Failed); err == nil {
		t.Fatal("stale Pending -> Failed on a Ready file succeeded, want error")
	}

	failed := initiate("postgres_failed.txt")
	service.markFailed(ctx, failed.ID)
	if got := statusOf(failed.ID); got != Failed {
		t.Fatalf("markFailed status = %q, want %q", got, Failed)
	}

	inTx := initiate("postgres_tx.txt")
	seedVerifiedObject(inTx)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := service.transitionFile(ctx, tx, inTx.ID, Pending, Ready); err != nil {
		t.Fatalf("transaction Pending -> Ready on Postgres failed: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if got := statusOf(inTx.ID); got != Ready {
		t.Fatalf("transaction status = %q, want %q", got, Ready)
	}
	uploaded, err := service.Upload(ctx, actor, owner.WorkspaceID, "postgres_upload.txt", strings.NewReader("hello"), identity.AuditContext{})
	if err != nil || uploaded.Size != 5 || uploaded.Status != Ready {
		t.Fatalf("Postgres staged upload = %+v, %v", uploaded, err)
	}
	service2 := NewService(db, config.Postgres, auth, store, 100, 100, 0, "")
	input := InitiateInput{OriginalName: "retry.txt", Size: 5, ContentType: "text/plain", OperationID: "postgres-concurrent-retry"}
	type attempt struct {
		file File
		err  error
	}
	start := make(chan struct{})
	results := make(chan attempt, 2)
	for _, instance := range []*Service{service, service2} {
		go func(instance *Service) {
			<-start
			file, err := instance.Initiate(ctx, actor, owner.WorkspaceID, input, identity.AuditContext{})
			results <- attempt{file, err}
		}(instance)
	}
	close(start)
	var operationID FileID
	for range 2 {
		result := <-results
		if result.err != nil {
			result.file, result.err = service.Initiate(ctx, actor, owner.WorkspaceID, input, identity.AuditContext{})
		}
		if result.err != nil {
			t.Fatalf("concurrent initiation = %v", result.err)
		}
		if operationID != 0 && result.file.ID != operationID {
			t.Fatalf("concurrent retry created different operations: %v and %v", operationID, result.file.ID)
		}
		operationID = result.file.ID
	}
	if err := service2.CancelUpload(ctx, actor, owner.WorkspaceID, operationID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CleanupStaleFiles(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	status, err := service2.UploadStatus(ctx, actor, owner.WorkspaceID, operationID)
	if err != nil || status.State != "canceled" || status.CleanupPending {
		t.Fatalf("Postgres canceled status = %+v, %v", status, err)
	}
	copyFile, err := service2.Copy(ctx, actor, owner.WorkspaceID, uploaded.ID, "postgres-copy", identity.AuditContext{})
	if err != nil || copyFile.Status != Ready || copyFile.ID == uploaded.ID {
		t.Fatalf("Postgres copy = %+v, %v", copyFile, err)
	}
	retry, err := service.Copy(ctx, actor, owner.WorkspaceID, uploaded.ID, "postgres-copy", identity.AuditContext{})
	if err != nil || retry.ID != copyFile.ID {
		t.Fatalf("Postgres copy retry = %+v, %v", retry, err)
	}
	type versionAttempt struct {
		operation string
		file      File
		err       error
	}
	versionResults := make(chan versionAttempt, 2)
	startVersions := make(chan struct{})
	for _, operation := range []string{"postgres-version-a", "postgres-version-b"} {
		go func(operation string) {
			<-startVersions
			file, err := service.InitiateVersion(ctx, actor, owner.WorkspaceID, uploaded.ID, InitiateInput{OriginalName: uploaded.OriginalName, Size: 5, OperationID: operation}, identity.AuditContext{})
			versionResults <- versionAttempt{operation, file, err}
		}(operation)
	}
	close(startVersions)
	for range 2 {
		result := <-versionResults
		if result.err != nil {
			result.file, result.err = service.InitiateVersion(ctx, actor, owner.WorkspaceID, uploaded.ID, InitiateInput{OriginalName: uploaded.OriginalName, Size: 5, OperationID: result.operation}, identity.AuditContext{})
		}
		if result.err != nil {
			t.Fatalf("Postgres version %s: %v", result.operation, result.err)
		}
		if _, err := service.PutContent(ctx, actor, owner.WorkspaceID, result.file.ID, strings.NewReader("later"), identity.AuditContext{}); err != nil {
			t.Fatalf("Postgres version content: %v", err)
		}
	}
	versions, err := service.Versions(ctx, actor, owner.WorkspaceID, uploaded.ID)
	if err != nil || len(versions) != 3 || versions[0].VersionNumber != 3 || versions[1].VersionNumber != 2 || versions[2].VersionNumber != 1 {
		t.Fatalf("Postgres version history = %+v, %v", versions, err)
	}
	var child identity.WorkspaceID
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err := db.QueryRowContext(ctx, `INSERT INTO workspaces (name, created_at) VALUES ($1, $2) RETURNING id`, "File child", now).Scan(&child); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES ($1, $2, $3, $4)`, child, owner.UserID, identity.Owner, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, grants, created_at) VALUES ($1, $2, $3, $4)`, child, owner.WorkspaceID, `{"limits":{"exercise":true,"delegate":true}}`, now); err != nil {
		t.Fatal(err)
	}
	manager, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	childActor, err := auth.Authorize(ctx, owner.UserID, child, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	ceiling := int64(10)
	if err := auth.SetManagedLimits(ctx, manager, child, identity.ManagedWorkspaceLimits{RetainedBytes: &ceiling}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	childAttempts := make(chan error, 2)
	startChildren := make(chan struct{})
	for _, operation := range []string{"child-a", "child-b"} {
		go func(operation string) {
			<-startChildren
			_, err := service.Initiate(ctx, childActor, child, InitiateInput{OriginalName: "child.txt", Size: 6, OperationID: operation}, identity.AuditContext{})
			if err != nil && !errors.Is(err, ErrLimit) {
				_, err = service.Initiate(ctx, childActor, child, InitiateInput{OriginalName: "child.txt", Size: 6, OperationID: operation}, identity.AuditContext{})
			}
			childAttempts <- err
		}(operation)
	}
	close(startChildren)
	admitted := 0
	for range 2 {
		err := <-childAttempts
		if err == nil {
			admitted++
		} else if !errors.Is(err, ErrLimit) {
			t.Fatalf("Postgres child admission = %v", err)
		}
	}
	if admitted != 1 {
		t.Fatalf("Postgres concurrent admissions = %d, want 1", admitted)
	}
	zero := int64(0)
	raceStart := make(chan struct{})
	limitResult, uploadResult := make(chan error, 1), make(chan error, 1)
	go func() {
		<-raceStart
		limitResult <- auth.SetManagedLimits(ctx, manager, child, identity.ManagedWorkspaceLimits{RetainedBytes: &zero}, identity.AuditContext{})
	}()
	go func() {
		<-raceStart
		_, err := service.Initiate(ctx, childActor, child, InitiateInput{OriginalName: "race.txt", Size: 1, OperationID: "child-race"}, identity.AuditContext{})
		uploadResult <- err
	}()
	close(raceStart)
	if err := <-limitResult; err != nil {
		if err := auth.SetManagedLimits(ctx, manager, child, identity.ManagedWorkspaceLimits{RetainedBytes: &zero}, identity.AuditContext{}); err != nil {
			t.Fatalf("retry lower limit: %v", err)
		}
	}
	_ = <-uploadResult
	if _, err := service.Initiate(ctx, childActor, child, InitiateInput{OriginalName: "blocked.txt", Size: 1, OperationID: "child-blocked"}, identity.AuditContext{}); !errors.Is(err, ErrLimit) {
		t.Fatalf("growth after concurrent limit reduction = %v", err)
	}
	invitation, err := auth.CreateManagedWorkspaceInvitation(ctx, manager, "new-child@example.com", identity.ManagementGrants{}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var recipient identity.UserID
	if err := db.QueryRowContext(ctx, `INSERT INTO users (email, created_at, email_verified_at) VALUES ($1, $2, $2) RETURNING id`, "new-child@example.com", now).Scan(&recipient); err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, recipient, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handoff, err := auth.BeginManagedWorkspaceInvitationReturn(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	var used int64
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(SUM(size), 0) FROM files WHERE workspace_id IN ($1, $2)`, owner.WorkspaceID, child).Scan(&used); err != nil {
		t.Fatal(err)
	}
	rootLimit := used + 5
	if _, err := db.ExecContext(ctx, `INSERT INTO managed_workspace_limits (workspace_id, retained_file_bytes_limit) VALUES ($1, $2) ON CONFLICT (workspace_id) DO UPDATE SET retained_file_bytes_limit = EXCLUDED.retained_file_bytes_limit`, owner.WorkspaceID, rootLimit); err != nil {
		t.Fatal(err)
	}
	hierarchyStart := make(chan struct{})
	hierarchyResult, fileResult := make(chan error, 1), make(chan error, 1)
	go func() {
		<-hierarchyStart
		_, err := auth.AcceptManagedWorkspaceInvitation(ctx, session.Secret, handoff.Token, handoff.Binding, identity.WorkspaceCreateInput{Name: "Concurrent child"}, identity.AuditContext{})
		hierarchyResult <- err
	}()
	go func() {
		<-hierarchyStart
		_, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "hierarchy.txt", Size: 5, OperationID: "hierarchy-race"}, identity.AuditContext{})
		fileResult <- err
	}()
	close(hierarchyStart)
	if err := <-hierarchyResult; err != nil {
		if _, err := auth.AcceptManagedWorkspaceInvitation(ctx, session.Secret, handoff.Token, handoff.Binding, identity.WorkspaceCreateInput{Name: "Concurrent child"}, identity.AuditContext{}); err != nil {
			t.Fatalf("retry hierarchy creation: %v", err)
		}
	}
	if err := <-fileResult; err != nil {
		if _, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "hierarchy.txt", Size: 5, OperationID: "hierarchy-race"}, identity.AuditContext{}); err != nil {
			t.Fatalf("retry hierarchy reservation: %v", err)
		}
	}
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(SUM(size), 0) FROM files WHERE workspace_id IN ($1, $2)`, owner.WorkspaceID, child).Scan(&used); err != nil || used != rootLimit {
		t.Fatalf("hierarchy retained usage = %d, %v", used, err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE managed_workspace_limits SET retained_file_bytes_limit = NULL WHERE workspace_id = $1`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	native, err := service.UploadBrowser(ctx, actor, owner.WorkspaceID, "native.txt", strings.NewReader("first"), "postgres-native", 0, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	replayed, err := service2.UploadBrowser(ctx, actor, owner.WorkspaceID, "native.txt", strings.NewReader("first"), "postgres-native", 0, identity.AuditContext{})
	if err != nil || replayed.ID != native.ID {
		t.Fatalf("Postgres native replay = %+v, %v", replayed, err)
	}
	if _, err := service.UploadBrowser(ctx, actor, owner.WorkspaceID, "native.txt", strings.NewReader("other"), "postgres-native", 0, identity.AuditContext{}); !errors.Is(err, ErrOperationConflict) {
		t.Fatalf("Postgres mismatched native retry = %v", err)
	}
	if _, err := service.UploadBrowser(ctx, actor, owner.WorkspaceID, "new.txt", strings.NewReader("later"), "postgres-native-new", 0, identity.AuditContext{}); !errors.Is(err, ErrNotReady) {
		t.Fatalf("Postgres unresolved native operation = %v", err)
	}
	if err := service.AcknowledgeBrowserOperation(ctx, actor, owner.WorkspaceID, native.ID); err != nil {
		t.Fatal(err)
	}
	nativeVersion, err := service.UploadBrowser(ctx, actor, owner.WorkspaceID, "replacement.txt", strings.NewReader("later"), "postgres-native-version", native.ID, identity.AuditContext{})
	if err != nil || nativeVersion.ID == native.ID {
		t.Fatalf("Postgres native version = %+v, %v", nativeVersion, err)
	}
	if err := service.AcknowledgeBrowserOperation(ctx, actor, owner.WorkspaceID, nativeVersion.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE files SET size = -1 WHERE id = $1`, native.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "uncertain.txt", Size: 1}, identity.AuditContext{}); !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) {
		t.Fatalf("Postgres uncertain admission = %v", err)
	}
	var alerts int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_events WHERE event_type = 'workspace.capacity.uncertain' AND workspace_id = $1`, owner.WorkspaceID).Scan(&alerts); err != nil || alerts == 0 {
		t.Fatalf("Postgres uncertainty audit = %d, %v", alerts, err)
	}
	if _, err := service.CleanupStaleFiles(ctx, time.Time{}); err != nil {
		t.Fatalf("Postgres reconciliation = %v", err)
	}
	var reconciled int64
	if err := db.QueryRowContext(ctx, `SELECT size FROM files WHERE id = $1`, native.ID).Scan(&reconciled); err != nil || reconciled != 5 {
		t.Fatalf("Postgres reconciled size = %d, %v", reconciled, err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE files SET size = 1 WHERE id = $1`, native.ID); err != nil {
		t.Fatal(err)
	}
	for range 8 {
		if _, err := service.CleanupStaleFiles(ctx, time.Time{}); err != nil {
			t.Fatalf("Postgres positive drift repair = %v", err)
		}
		if err := db.QueryRowContext(ctx, `SELECT size FROM files WHERE id = $1`, native.ID).Scan(&reconciled); err != nil {
			t.Fatal(err)
		}
		if reconciled == 5 {
			break
		}
	}
	if reconciled != 5 {
		t.Fatalf("Postgres positive drift size = %d", reconciled)
	}
	service.store = &getFailureStore{ObjectStore: store}
	if _, err := service.CleanupStaleFiles(ctx, time.Time{}); err == nil {
		t.Fatal("Postgres storage outage did not mark accounting uncertain")
	}
	if _, err := service.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "unavailable.txt", Size: 1}, identity.AuditContext{}); !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) {
		t.Fatalf("Postgres admission during storage outage = %v", err)
	}
	service.store = store
	var uncertain int
	for range 8 {
		if _, err := service.CleanupStaleFiles(ctx, time.Time{}); err != nil {
			t.Fatalf("Postgres verified outage recovery = %v", err)
		}
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM files WHERE status = 'ready' AND accounting_uncertain = 1`).Scan(&uncertain); err != nil {
			t.Fatal(err)
		}
		if uncertain == 0 {
			break
		}
	}
	if uncertain != 0 {
		t.Fatalf("Postgres unresolved ready files after recovery = %d", uncertain)
	}
	gated := &gatedReadStore{ObjectStore: store, started: make(chan struct{}), release: make(chan struct{})}
	service.store, service2.store = gated, gated
	scanResult := make(chan error, 1)
	go func() {
		_, err := service.CleanupScheduledFiles(ctx, time.Time{})
		scanResult <- err
	}()
	<-gated.started
	if _, err := service2.CleanupScheduledFiles(ctx, time.Time{}); err != nil {
		close(gated.release)
		<-scanResult
		t.Fatal(err)
	}
	close(gated.release)
	if err := <-scanResult; err != nil {
		t.Fatal(err)
	}
	firstReads := gated.reads.Load()
	if firstReads == 0 || firstReads > 4 {
		t.Fatalf("Postgres scheduled scan read %d files", firstReads)
	}
	if _, err := service2.CleanupScheduledFiles(ctx, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if gated.reads.Load() != firstReads {
		t.Fatal("Postgres peer repeated scan during cooldown")
	}
	service.store, service2.store = store, store
	concurrentStart := make(chan struct{})
	concurrentResults := make(chan error, 2)
	for _, operation := range []string{"postgres-native-race-a", "postgres-native-race-b"} {
		go func(operation string) {
			<-concurrentStart
			_, err := service.UploadBrowser(ctx, actor, owner.WorkspaceID, "race.txt", strings.NewReader("hello"), operation, 0, identity.AuditContext{})
			concurrentResults <- err
		}(operation)
	}
	close(concurrentStart)
	nativeSuccesses := 0
	for range 2 {
		err := <-concurrentResults
		if err == nil {
			nativeSuccesses++
			continue
		}
		var state interface{ SQLState() string }
		if !errors.Is(err, ErrNotReady) && !(errors.As(err, &state) && state.SQLState() == "40001") {
			t.Fatalf("Postgres concurrent native upload = %v", err)
		}
	}
	if nativeSuccesses != 1 {
		t.Fatalf("Postgres concurrent native successes = %d, want 1", nativeSuccesses)
	}
	restStart := make(chan struct{})
	restResults := make(chan attempt, 2)
	for _, instance := range []*Service{service, service2} {
		go func(instance *Service) {
			<-restStart
			file, err := instance.UploadIdentified(ctx, actor, owner.WorkspaceID, "rest-race.txt", strings.NewReader("hello"), "postgres-rest-race", testFileDigest("hello"), identity.AuditContext{})
			restResults <- attempt{file, err}
		}(instance)
	}
	close(restStart)
	firstAttempt, secondAttempt := <-restResults, <-restResults
	var restID FileID
	for _, result := range []attempt{firstAttempt, secondAttempt} {
		if result.err != nil {
			result.file, result.err = service.UploadIdentified(ctx, actor, owner.WorkspaceID, "rest-race.txt", strings.NewReader("hello"), "postgres-rest-race", testFileDigest("hello"), identity.AuditContext{})
		}
		if result.err != nil || result.file.Status != Ready {
			t.Fatalf("Postgres concurrent REST retry = %+v, %v", result.file, result.err)
		}
		if restID != 0 && restID != result.file.ID {
			t.Fatalf("Postgres REST retry created multiple files: %s, %s", restID, result.file.ID)
		}
		restID = result.file.ID
	}
	limited := NewService(db, config.Postgres, auth, store, 20, 1, 0, "")
	for range 2 {
		if _, err := limited.UploadIdentified(ctx, actor, owner.WorkspaceID, "quota.txt", strings.NewReader("hello"), "postgres-stream-limit", testFileDigest("hello"), identity.AuditContext{}); !errors.Is(err, ErrLimit) {
			t.Fatalf("Postgres streamed quota retry = %v", err)
		}
	}
	if _, err := limited.UploadIdentified(ctx, actor, owner.WorkspaceID, "quota.txt", strings.NewReader("other"), "postgres-stream-limit", testFileDigest("other"), identity.AuditContext{}); !errors.Is(err, ErrOperationConflict) {
		t.Fatalf("Postgres streamed quota mismatch = %v", err)
	}
	terminal := NewService(db, config.Postgres, auth, store, 5, 200, 0, "")
	for _, tc := range []struct {
		key, name, contents string
		want                error
	}{
		{"postgres-object-limit", "large.txt", "123456", ErrObjectLimit},
		{"postgres-invalid", "invalid.png", "text", ErrInvalidInput},
	} {
		for range 2 {
			if _, err := terminal.UploadIdentified(ctx, actor, owner.WorkspaceID, tc.name, strings.NewReader(tc.contents), tc.key, testFileDigest(tc.contents), identity.AuditContext{}); !errors.Is(err, tc.want) {
				t.Fatalf("Postgres %s replay = %v", tc.key, err)
			}
		}
	}
	for _, tc := range []struct {
		key      string
		instance *Service
		want     error
	}{
		{"postgres-long-object", terminal, ErrObjectLimit},
		{"postgres-long-quota", limited, ErrLimit},
	} {
		body := strings.Repeat("a", 100)
		if _, err := tc.instance.UploadIdentified(ctx, actor, owner.WorkspaceID, "long.txt", iotest.OneByteReader(strings.NewReader(body)), tc.key, testFileDigest(body), identity.AuditContext{}); !errors.Is(err, tc.want) {
			t.Fatalf("Postgres long rejection = %v, want %v", err, tc.want)
		}
		retry := strings.NewReader(body)
		if _, err := service2.UploadIdentified(ctx, actor, owner.WorkspaceID, "long.txt", retry, tc.key, testFileDigest(body), identity.AuditContext{}); !errors.Is(err, tc.want) || retry.Len() != len(body) {
			t.Fatalf("Postgres long retry = %v, remaining %d", err, retry.Len())
		}
		changed := body[:99] + "b"
		if _, err := service2.UploadIdentified(ctx, actor, owner.WorkspaceID, "long.txt", strings.NewReader(changed), tc.key, testFileDigest(changed), identity.AuditContext{}); !errors.Is(err, ErrOperationConflict) {
			t.Fatalf("Postgres changed declaration = %v", err)
		}
	}
	if _, err := service.UploadIdentified(ctx, childActor, child, "large.txt", strings.NewReader("123456"), "postgres-object-limit", testFileDigest("123456"), identity.AuditContext{}); !errors.Is(err, ErrOperationConflict) {
		t.Fatalf("Postgres cross-workspace identity reuse = %v", err)
	}
	stageService := NewService(db, config.Postgres, auth, store, 20, 200, 0, "")
	stageFile, err := stageService.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "stage.txt", Size: 1}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	stagePath, err := store.path(stageService.storedObjectKey(stageFile))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(stagePath), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stagePath+".stage", []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE files SET writer_started = 1 WHERE id = $1`, stageFile.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := stageService.CleanupStaleFiles(ctx, time.Time{}); !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) {
		t.Fatalf("Postgres staging undercount = %v", err)
	}
	var stageSize int64
	var stageUncertain bool
	if err := db.QueryRowContext(ctx, `SELECT size, accounting_uncertain FROM files WHERE id = $1`, stageFile.ID).Scan(&stageSize, &stageUncertain); err != nil || stageSize != 5 || !stageUncertain {
		t.Fatalf("Postgres staged reservation = %d, %t, %v", stageSize, stageUncertain, err)
	}
	if _, err := stageService.CleanupStaleFiles(ctx, time.Now()); err != nil {
		t.Fatalf("Postgres staging cleanup = %v", err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM workspaces WHERE id = $1`, owner.WorkspaceID); err == nil {
		t.Fatal("Postgres workspace deletion discarded retained file records")
	}
	testDeletedWorkspaceRetainsFileReservations(t, db, config.Postgres, auth, owner.UserID)
}

func TestPostgresSnapshotResumeAndScheduledCleanup(t *testing.T) {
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
	name := "snapshot_" + hex.EncodeToString(suffix[:])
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
	db, err := database.Open(ctx, config.Database{Driver: config.Postgres, URL: parsed.String(), MaxOpenConns: 4, MaxIdleConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, config.Postgres); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.Postgres)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "snapshot-postgres@example.com", Password: "long-enough-password", WorkspaceName: "Snapshot"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.Postgres, auth, store, 20, 100, 0, "")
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
		t.Fatalf("Postgres interrupted snapshot = %v", err)
	}
	var offset int64
	if err := db.QueryRow(`SELECT byte_offset FROM file_reconciliation_progress WHERE file_id = $1`, file.ID).Scan(&offset); err != nil || offset != 2 {
		t.Fatalf("Postgres checkpoint = %d: %v", offset, err)
	}
	restarted := NewService(db, config.Postgres, auth, store, 20, 100, 0, "")
	if _, err := restarted.CleanupStaleFiles(ctx, time.Time{}); err != nil {
		t.Fatal(err)
	}
	var uncertain int
	if err := db.QueryRow(`SELECT byte_offset FROM file_reconciliation_progress WHERE file_id = $1`, file.ID).Scan(&offset); err != nil || offset != 5 {
		t.Fatalf("Postgres resumed checkpoint = %d: %v", offset, err)
	}
	if err := db.QueryRow(`SELECT accounting_uncertain FROM files WHERE id = $1`, file.ID).Scan(&uncertain); err != nil || uncertain != 0 {
		t.Fatalf("Postgres resumed uncertainty = %d: %v", uncertain, err)
	}
	for range 40 {
		if _, err := restarted.Initiate(ctx, actor, owner.WorkspaceID, InitiateInput{OriginalName: "pending.txt", Size: 1}, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(`UPDATE files SET status = 'failed', object_write_started = 1 WHERE status = 'pending'`); err != nil {
		t.Fatal(err)
	}
	counting := &countingCleanupStore{ObjectStore: store, deletes: map[string]int{}, inspects: map[string]int{}}
	restarted.store = counting
	peer := NewService(db, config.Postgres, auth, counting, 20, 100, 0, "")
	_, _ = restarted.CleanupScheduledFiles(ctx, time.Time{})
	if len(counting.deletes) > 16 || len(counting.inspects) > 16 {
		t.Fatalf("Postgres pass deleted %d, inspected %d", len(counting.deletes), len(counting.inspects))
	}
	deletes, inspects := len(counting.deletes), len(counting.inspects)
	_, _ = peer.CleanupScheduledFiles(ctx, time.Time{})
	if len(counting.deletes) != deletes || len(counting.inspects) != inspects {
		t.Fatal("Postgres peer repeated scheduled cleanup")
	}
	if _, err := db.Exec(`UPDATE file_reconciliation_state SET next_scan_at = $1 WHERE id = 1`, stamp(time.Now().Add(-time.Second))); err != nil {
		t.Fatal(err)
	}
	_, _ = peer.CleanupScheduledFiles(ctx, time.Time{})
	if len(counting.deletes) <= deletes || len(counting.inspects) <= inspects {
		t.Fatal("Postgres cleanup cursors did not advance")
	}
	s3, err := newS3Store(ctx, s3TestStorage(filestest.S3Endpoint(t)))
	if err != nil {
		t.Fatal(err)
	}
	s3Service := NewService(db, config.Postgres, auth, s3, 20<<20, 40<<20, 0, "postgres")
	s3File, err := s3Service.Upload(ctx, actor, owner.WorkspaceID, "large.txt", strings.NewReader(strings.Repeat("a", 17<<20)), identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE files SET accounting_uncertain = 1 WHERE id = $1`, s3File.ID); err != nil {
		t.Fatal(err)
	}
	interrupted, cancel := context.WithCancel(ctx)
	options := s3.client.Options()
	options.HTTPClient = &interruptRangeClient{client: options.HTTPClient, cancel: cancel}
	interruptedStore := *s3
	interruptedStore.client = awss3.New(options)
	interruptedService := NewService(db, config.Postgres, auth, &interruptedStore, 20<<20, 40<<20, 0, "postgres")
	err = interruptedService.ReconcileConfirmedS3(interrupted)
	cancel()
	if !errors.Is(err, identity.ErrManagedWorkspaceCapacityUncertain) {
		t.Fatalf("Postgres interrupted S3 verification = %v", err)
	}
	if err := db.QueryRow(`SELECT byte_offset FROM file_s3_progress WHERE file_id = $1`, s3File.ID).Scan(&offset); err != nil || offset != 4<<20 {
		t.Fatalf("Postgres S3 checkpoint = %d: %v", offset, err)
	}
	if err := s3Service.ReconcileConfirmedS3(ctx); err != nil {
		t.Fatalf("Postgres confirmed S3 verification = %v", err)
	}
	if err := db.QueryRow(`SELECT accounting_uncertain FROM files WHERE id = $1`, s3File.ID).Scan(&uncertain); err != nil || uncertain != 0 {
		t.Fatalf("Postgres S3 uncertainty = %d: %v", uncertain, err)
	}
}

func TestPostgresS3UnpublishedFailureCleanupAndAmbiguousPut(t *testing.T) {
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
	name := "s3_preput_" + hex.EncodeToString(suffix[:])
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
	db, err := database.Open(ctx, config.Database{Driver: config.Postgres, URL: parsed.String(), MaxOpenConns: 4, MaxIdleConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, config.Postgres); err != nil {
		t.Fatal(err)
	}
	testS3UnpublishedFailureCleanupAndAmbiguousPut(t, db, config.Postgres)
}
