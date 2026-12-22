package files

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	appfiles "example.com/dynamis-code/apps-template/internal/files"
	"example.com/dynamis-code/apps-template/internal/files/filestest"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func fileDigest(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func TestFileRESTLifecycle(t *testing.T) {
	handler, db, workspaceID, token := testHandler(t)
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("file", "notes.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("hello files")); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	payload := append([]byte(nil), body.Bytes()...)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+workspaceID+"/files", &body)
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", form.FormDataContentType())
	request.Header.Set("Idempotency-Key", "multipart-retry")
	request.Header.Set("File-SHA256", fileDigest("hello files"))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("upload = %d, %s", response.Code, response.Body.String())
	}
	var uploaded FileResponse
	if err := json.Unmarshal(response.Body.Bytes(), &uploaded); err != nil {
		t.Fatal(err)
	}
	if uploaded.OriginalName != "notes.txt" || uploaded.Status != appfiles.Ready || uploaded.Size != int64(len("hello files")) {
		t.Fatalf("uploaded = %+v", uploaded)
	}
	old := time.Now().UTC().Add(-25 * time.Hour).Format(time.RFC3339Nano)
	if _, err := db.Exec(`UPDATE files SET created_at = ?, updated_at = ? WHERE id = ?`, old, old, uploaded.ID); err != nil {
		t.Fatal(err)
	}
	retryRequest := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+workspaceID+"/files", bytes.NewReader(payload))
	retryRequest.Header.Set("Authorization", "Bearer "+token)
	retryRequest.Header.Set("Content-Type", form.FormDataContentType())
	retryRequest.Header.Set("Idempotency-Key", "multipart-retry")
	retryRequest.Header.Set("File-SHA256", fileDigest("hello files"))
	retryResponse := httptest.NewRecorder()
	handler.ServeHTTP(retryResponse, retryRequest)
	var replayed FileResponse
	if err := json.Unmarshal(retryResponse.Body.Bytes(), &replayed); err != nil || retryResponse.Code != http.StatusCreated || replayed.ID != uploaded.ID {
		t.Fatalf("multipart retry = %d, %s, %v", retryResponse.Code, retryResponse.Body.String(), err)
	}
	changed := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+workspaceID+"/files", bytes.NewReader(bytes.Replace(payload, []byte("hello files"), []byte("hello other"), 1)))
	changed.Header = retryRequest.Header.Clone()
	changed.Header.Set("File-SHA256", fileDigest("hello other"))
	conflict := httptest.NewRecorder()
	handler.ServeHTTP(conflict, changed)
	assertProblem(t, conflict, http.StatusConflict, "operation-conflict")
	renamed := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+workspaceID+"/files", bytes.NewReader(bytes.Replace(payload, []byte("notes.txt"), []byte("other.txt"), 1)))
	renamed.Header = retryRequest.Header.Clone()
	conflict = httptest.NewRecorder()
	handler.ServeHTTP(conflict, renamed)
	assertProblem(t, conflict, http.StatusConflict, "operation-conflict")
	content := serveAuthorized(handler, http.MethodGet, uploaded.DownloadURL, "", token, nil)
	if content.Code != http.StatusOK || content.Body.String() != "hello files" {
		t.Fatalf("download = %d, %q", content.Code, content.Body.String())
	}
	if content.Header().Get("Content-Disposition") == "" {
		t.Fatal("download filename missing")
	}
	copyPath := "/api/v1/workspaces/" + workspaceID + "/files/" + uploaded.ID.String() + "/copy"
	copyRequest := `{"operationId":"copy-retry-identity"}`
	var copied FileResponse
	for range 2 {
		copyResponse := serveAuthorized(handler, http.MethodPost, copyPath, copyRequest, token, map[string]string{"Content-Type": "application/json"})
		var result FileResponse
		if err := json.Unmarshal(copyResponse.Body.Bytes(), &result); err != nil || copyResponse.Code != http.StatusCreated {
			t.Fatalf("copy = %d, %s, %v", copyResponse.Code, copyResponse.Body.String(), err)
		}
		if copied.ID != 0 && copied.ID != result.ID {
			t.Fatalf("copy retry created another file: %v and %v", copied.ID, result.ID)
		}
		copied = result
	}
	copiedContent := serveAuthorized(handler, http.MethodGet, copied.DownloadURL, "", token, nil)
	if copiedContent.Code != http.StatusOK || copiedContent.Body.String() != "hello files" {
		t.Fatalf("copy content = %d, %q", copiedContent.Code, copiedContent.Body.String())
	}
	versionPath := "/api/v1/workspaces/" + workspaceID + "/files/" + uploaded.ID.String() + "/versions"
	initiated := serveAuthorized(handler, http.MethodPost, versionPath, `{"originalName":"notes.txt","size":11,"contentType":"text/plain","operationId":"version-one"}`, token, map[string]string{"Content-Type": "application/json"})
	var version FileResponse
	if err := json.Unmarshal(initiated.Body.Bytes(), &version); err != nil || initiated.Code != http.StatusCreated || version.UploadURL == "" {
		t.Fatalf("initiate version = %d, %s, %v", initiated.Code, initiated.Body.String(), err)
	}
	versionUpload := serveAuthorized(handler, http.MethodPut, version.UploadURL, "later files", token, map[string]string{"Content-Type": "application/octet-stream"})
	if versionUpload.Code != http.StatusOK {
		t.Fatalf("upload version = %d, %s", versionUpload.Code, versionUpload.Body.String())
	}
	history := serveAuthorized(handler, http.MethodGet, versionPath, "", token, nil)
	if history.Code != http.StatusOK || !bytes.Contains(history.Body.Bytes(), []byte(version.ID.String())) || !bytes.Contains(history.Body.Bytes(), []byte(uploaded.ID.String())) {
		t.Fatalf("version history = %d, %s", history.Code, history.Body.String())
	}
	wrongWorkspace := serveAuthorized(handler, http.MethodGet,
		"/api/v1/workspaces/00000000000000000000000000000000/files/"+uploaded.ID.String(), "", token, nil)
	assertProblem(t, wrongWorkspace, http.StatusNotFound, "not-found")
	list := serveAuthorized(handler, http.MethodGet, "/api/v1/workspaces/"+workspaceID+"/files", "", token, nil)
	if list.Code != http.StatusOK || !bytes.Contains(list.Body.Bytes(), []byte(version.ID.String())) || bytes.Contains(list.Body.Bytes(), []byte(uploaded.ID.String())) {
		t.Fatalf("list = %d, %s", list.Code, list.Body.String())
	}
}

func TestMultipartLimitRetryAndBodyConflict(t *testing.T) {
	handler, _, workspaceID, token := testHandlerWithStorage(t, func(storage *config.Storage) {
		storage.MaxObjectBytes = 20
		storage.MaxWorkspaceBytes = 5
	})
	post := func(contents string) *httptest.ResponseRecorder {
		t.Helper()
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		part, err := form.CreateFormFile("file", "quota.txt")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write([]byte(contents)); err != nil {
			t.Fatal(err)
		}
		if err := form.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+workspaceID+"/files", &body)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", form.FormDataContentType())
		req.Header.Set("Idempotency-Key", "quota-retry")
		req.Header.Set("File-SHA256", fileDigest(contents))
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		return response
	}
	assertProblem(t, post("123456"), http.StatusConflict, "storage-limit")
	assertProblem(t, post("123456"), http.StatusConflict, "storage-limit")
	assertProblem(t, post("654321"), http.StatusConflict, "operation-conflict")
}

func TestMultipartDeclaredDigestRequiredAndVerified(t *testing.T) {
	handler, db, workspaceID, token := testHandler(t)
	post := func(key, digest, content string) *httptest.ResponseRecorder {
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		part, err := form.CreateFormFile("file", "digest.txt")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
		if err := form.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+workspaceID+"/files", &body)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", form.FormDataContentType())
		req.Header.Set("Idempotency-Key", key)
		if digest != "" {
			req.Header.Set("File-SHA256", digest)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		return response
	}
	sum := sha256.Sum256([]byte("hello"))
	digest := hex.EncodeToString(sum[:])
	assertProblem(t, post("missing", "", "hello"), http.StatusBadRequest, "invalid-request")
	assertProblem(t, post("invalid", "bad", "hello"), http.StatusBadRequest, "invalid-request")
	assertProblem(t, post("invalid-hex", strings.Repeat("z", 64), "hello"), http.StatusBadRequest, "invalid-request")
	duplicate := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+workspaceID+"/files", nil)
	duplicate.Header.Set("Authorization", "Bearer "+token)
	duplicate.Header.Set("Content-Type", "multipart/form-data; boundary=test")
	duplicate.Header.Set("Idempotency-Key", "duplicate")
	duplicate.Header.Add("File-SHA256", digest)
	duplicate.Header.Add("File-SHA256", digest)
	duplicateResponse := httptest.NewRecorder()
	handler.ServeHTTP(duplicateResponse, duplicate)
	assertProblem(t, duplicateResponse, http.StatusBadRequest, "invalid-request")
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM files`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("invalid digest wrote %d files: %v", count, err)
	}
	assertProblem(t, post("wrong", digest, "other"), http.StatusBadRequest, "invalid-request")
	if result := post("correct", digest, "hello"); result.Code != http.StatusCreated {
		t.Fatalf("correct digest = %d %s", result.Code, result.Body.String())
	}
	assertProblem(t, post("correct", digest, "other"), http.StatusBadRequest, "invalid-request")
	other := sha256.Sum256([]byte("other"))
	assertProblem(t, post("correct", hex.EncodeToString(other[:]), "other"), http.StatusConflict, "operation-conflict")
}

func TestMultipartOversizedBodyDoesNotDrainOnRejection(t *testing.T) {
	handler, _, workspaceID, token := testHandlerWithStorage(t, func(storage *config.Storage) {
		storage.MaxObjectBytes = 5
		storage.MaxWorkspaceBytes = 100
	})
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("file", "large.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(bytes.Repeat([]byte("a"), 1<<20)); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	payload := body.Bytes()
	for range 2 {
		reader := bytes.NewReader(payload)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+workspaceID+"/files", reader)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", form.FormDataContentType())
		req.Header.Set("Idempotency-Key", "oversized-retry")
		req.Header.Set("File-SHA256", fileDigest(strings.Repeat("a", 1<<20)))
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		assertProblem(t, response, http.StatusRequestEntityTooLarge, "file-too-large")
		if len(payload)-reader.Len() > 32<<10 {
			t.Fatalf("rejection consumed %d bytes", len(payload)-reader.Len())
		}
	}
}

func TestMultipartRequiresOneValidIdentityBeforeWriting(t *testing.T) {
	handler, db, workspaceID, token := testHandler(t)
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("file", "required.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	for _, keys := range [][]string{nil, {""}, {"   "}, {strings.Repeat("a", 129)}, {"first", "second"}} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/"+workspaceID+"/files", bytes.NewReader(body.Bytes()))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", form.FormDataContentType())
		for _, key := range keys {
			req.Header.Add("Idempotency-Key", key)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		if response.Code != http.StatusBadRequest {
			t.Fatalf("keys %q: status = %d, body = %s", keys, response.Code, response.Body.String())
		}
	}
	var files int
	if err := db.QueryRow(`SELECT COUNT(*) FROM files`).Scan(&files); err != nil || files != 0 {
		t.Fatalf("invalid keys wrote %d files: %v", files, err)
	}
}

func TestLocalInitiatedUploadOmitsCompletionURL(t *testing.T) {
	handler, _, workspaceID, token := testHandler(t)
	response := serveAuthorized(handler, http.MethodPost,
		"/api/v1/workspaces/"+workspaceID+"/files/uploads",
		`{"originalName":"notes.txt","size":5,"contentType":"text/plain"}`,
		token, map[string]string{"Content-Type": "application/json"})
	if response.Code != http.StatusCreated {
		t.Fatalf("initiate = %d, %s", response.Code, response.Body.String())
	}
	var initiated FileResponse
	if err := json.Unmarshal(response.Body.Bytes(), &initiated); err != nil {
		t.Fatal(err)
	}
	if initiated.CompleteURL != "" {
		t.Fatalf("local completion URL = %q, want empty", initiated.CompleteURL)
	}
	uploaded := serveAuthorized(handler, http.MethodPut, initiated.UploadURL, "hello", token,
		map[string]string{"Content-Type": "application/octet-stream"})
	if uploaded.Code != http.StatusOK {
		t.Fatalf("local upload = %d, %s", uploaded.Code, uploaded.Body.String())
	}
}

func TestUploadStatusAndCancellation(t *testing.T) {
	handler, _, workspaceID, token := testHandler(t)
	initiatePath := "/api/v1/workspaces/" + workspaceID + "/files/uploads"
	input := `{"originalName":"notes.txt","size":5,"contentType":"text/plain","operationId":"operation-123"}`
	response := serveAuthorized(handler, http.MethodPost, initiatePath, input, token, map[string]string{"Content-Type": "application/json"})
	if response.Code != http.StatusCreated {
		t.Fatalf("initiate = %d, %s", response.Code, response.Body.String())
	}
	var initiated FileResponse
	if err := json.Unmarshal(response.Body.Bytes(), &initiated); err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/workspaces/" + workspaceID + "/files/" + initiated.ID.String() + "/upload"
	status := serveAuthorized(handler, http.MethodGet, path, "", token, nil)
	if status.Code != http.StatusOK || !strings.Contains(status.Body.String(), `"state":"pending"`) {
		t.Fatalf("initial status = %d, %s", status.Code, status.Body.String())
	}
	for range 2 {
		canceled := serveAuthorized(handler, http.MethodDelete, path, "", token, nil)
		if canceled.Code != http.StatusAccepted {
			t.Fatalf("cancel = %d, %s", canceled.Code, canceled.Body.String())
		}
	}
	status = serveAuthorized(handler, http.MethodGet, path, "", token, nil)
	if status.Code != http.StatusOK || !strings.Contains(status.Body.String(), `"state":"canceled"`) || !strings.Contains(status.Body.String(), `"cleanupPending":true`) {
		t.Fatalf("canceled status = %d, %s", status.Code, status.Body.String())
	}
	upload := serveAuthorized(handler, http.MethodPut, initiated.UploadURL, "hello", token, map[string]string{"Content-Type": "application/octet-stream"})
	if upload.Code != http.StatusNotFound {
		t.Fatalf("canceled write = %d, %s", upload.Code, upload.Body.String())
	}
	retry := serveAuthorized(handler, http.MethodPost, initiatePath, input, token, map[string]string{"Content-Type": "application/json"})
	var repeated FileResponse
	if err := json.Unmarshal(retry.Body.Bytes(), &repeated); err != nil || retry.Code != http.StatusCreated || repeated.ID != initiated.ID || repeated.UploadURL != "" || repeated.StatusURL != path {
		t.Fatalf("retry after cancel = %d, %s, %v", retry.Code, retry.Body.String(), err)
	}
	conflict := serveAuthorized(handler, http.MethodPost, initiatePath,
		`{"originalName":"other.txt","size":5,"contentType":"text/plain","operationId":"operation-123"}`,
		token, map[string]string{"Content-Type": "application/json"})
	assertProblem(t, conflict, http.StatusConflict, "operation-conflict")
}

// On S3 storage the initiate response points at the application's content
// route with no upload headers. The bytes stream through the application, the
// file stays pending until complete verifies it, and downloads stream through
// the authorized application route.
func TestS3InitiatedUploadStreamsThroughApplication(t *testing.T) {
	handler, db, workspaceID, token := testHandlerWithStorage(t, func(storage *config.Storage) {
		storage.Driver = config.StorageS3
		storage.S3Endpoint = filestest.S3Endpoint(t)
		storage.S3Region = "us-east-1"
		storage.S3Bucket = "files"
		storage.S3AccessKeyID = "conformance-access"
		storage.S3SecretAccessKey = "conformance-secret"
		storage.S3ForcePathStyle = true
		storage.S3ConfirmedPutSemantics = true
		storage.S3VersionedSnapshots = true
	})
	base := "/api/v1/workspaces/" + workspaceID + "/files"
	initiateBody := `{"originalName":"notes.txt","size":5,"contentType":"text/plain"}`
	jsonHeaders := map[string]string{"Content-Type": "application/json"}
	octetHeaders := map[string]string{"Content-Type": "application/octet-stream"}

	initiate := serveAuthorized(handler, http.MethodPost, base+"/uploads", initiateBody, token, jsonHeaders)
	if initiate.Code != http.StatusCreated {
		t.Fatalf("initiate = %d, %s", initiate.Code, initiate.Body.String())
	}
	var initiated FileResponse
	if err := json.Unmarshal(initiate.Body.Bytes(), &initiated); err != nil {
		t.Fatal(err)
	}
	fileBase := base + "/" + initiated.ID.String()
	if initiated.UploadURL != fileBase+"/content" || initiated.CompleteURL != fileBase+"/complete" {
		t.Fatalf("upload URLs = %q, %q; want application routes", initiated.UploadURL, initiated.CompleteURL)
	}
	if len(initiated.UploadHeaders) != 0 {
		t.Fatalf("upload headers = %v, want none", initiated.UploadHeaders)
	}

	anonymous := httptest.NewRecorder()
	handler.ServeHTTP(anonymous, httptest.NewRequest(http.MethodPut, initiated.UploadURL, strings.NewReader("hello")))
	if anonymous.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous content write = %d, want 401", anonymous.Code)
	}

	written := serveAuthorized(handler, http.MethodPut, initiated.UploadURL, "hello", token, octetHeaders)
	if written.Code != http.StatusOK {
		t.Fatalf("content write = %d, %s", written.Code, written.Body.String())
	}
	var stored FileResponse
	if err := json.Unmarshal(written.Body.Bytes(), &stored); err != nil {
		t.Fatal(err)
	}
	if stored.Status != appfiles.Pending {
		t.Fatalf("status after content write = %s, want pending", stored.Status)
	}

	completed := serveAuthorized(handler, http.MethodPost, initiated.CompleteURL, "", token, nil)
	if completed.Code != http.StatusOK {
		t.Fatalf("complete = %d, %s", completed.Code, completed.Body.String())
	}
	var ready FileResponse
	if err := json.Unmarshal(completed.Body.Bytes(), &ready); err != nil {
		t.Fatal(err)
	}
	if ready.Status != appfiles.Ready || ready.Size != 5 {
		t.Fatalf("completed file = %+v", ready)
	}

	download := serveAuthorized(handler, http.MethodGet, fileBase+"/content", "", token, nil)
	if download.Code != http.StatusOK || download.Body.String() != "hello" || download.Header().Get("Location") != "" {
		t.Fatalf("download = %d, body %q, location %q; want streamed content", download.Code, download.Body.String(), download.Header().Get("Location"))
	}

	second := serveAuthorized(handler, http.MethodPost, base+"/uploads", initiateBody, token, jsonHeaders)
	if second.Code != http.StatusCreated {
		t.Fatalf("second initiate = %d, %s", second.Code, second.Body.String())
	}
	var pending FileResponse
	if err := json.Unmarshal(second.Body.Bytes(), &pending); err != nil {
		t.Fatal(err)
	}
	denied := serveAuthorized(handler, http.MethodPut, pending.UploadURL, "hello", viewerAPIToken(t, db, workspaceID), octetHeaders)
	assertProblem(t, denied, http.StatusForbidden, "insufficient-scope")
}

func TestUnverifiedS3ProviderReturnsActionableError(t *testing.T) {
	handler, _, workspaceID, token := testHandlerWithStorage(t, func(storage *config.Storage) {
		storage.Driver = config.StorageS3
		storage.S3Endpoint = filestest.S3Endpoint(t)
		storage.S3Region = "us-east-1"
		storage.S3Bucket = "files"
		storage.S3AccessKeyID = "conformance-access"
		storage.S3SecretAccessKey = "conformance-secret"
		storage.S3ForcePathStyle = true
		storage.S3ConfirmedPutSemantics = false
	})
	path := "/api/v1/workspaces/" + workspaceID + "/files/uploads"
	response := serveAuthorized(handler, http.MethodPost, path, `{"originalName":"notes.txt","size":5,"contentType":"text/plain"}`, token, map[string]string{"Content-Type": "application/json"})
	assertProblem(t, response, http.StatusServiceUnavailable, "storage-provider-unverified")
	if !strings.Contains(response.Body.String(), "Ask the operator") {
		t.Fatalf("provider error omitted action: %s", response.Body.String())
	}
}

// viewerAPIToken returns a read-only bearer token for a new viewer member of the
// workspace. A viewer cannot grant write scope, so the token carries only read.
func viewerAPIToken(t *testing.T, db *sql.DB, workspaceID string) string {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var userID identity.UserID
	if err := db.QueryRow("INSERT INTO users (email, password_hash, created_at) VALUES (?, NULL, ?) RETURNING id", "viewer@example.com", now).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	workspaceKey, err := identity.ParseWorkspaceID(workspaceID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)", workspaceKey, userID, "viewer", now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, 'file-reader', 1, 'File reader', '[]', '[{"Permission":"files:read"}]')`, workspaceKey); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) SELECT workspace_id, id, 'file-reader' FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, workspaceKey, userID); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	principal, err := auth.Authorize(ctx, userID, workspaceKey, "files:read")
	if err != nil {
		t.Fatal(err)
	}
	token, err := auth.CreateAPIToken(ctx, principal, "viewer", []identity.Permission{"files:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	return token.Secret
}

// File paths and bodies carry only the file short ID. Integer keys, malformed
// and unknown IDs, and files reached through another workspace must return the
// same not-found response.
func TestFileRoutesAreShortIDOnlyAndUniform(t *testing.T) {
	handler, db, workspaceID, token := testHandler(t)
	response := serveAuthorized(handler, http.MethodPost,
		"/api/v1/workspaces/"+workspaceID+"/files/uploads",
		`{"originalName":"notes.txt","size":5,"contentType":"text/plain"}`,
		token, map[string]string{"Content-Type": "application/json"})
	if response.Code != http.StatusCreated {
		t.Fatalf("initiate = %d, %s", response.Code, response.Body.String())
	}
	var initiated FileResponse
	if err := json.Unmarshal(response.Body.Bytes(), &initiated); err != nil {
		t.Fatal(err)
	}
	if initiated.ID == 0 || !bytes.Contains(response.Body.Bytes(), []byte(`"id":"`+initiated.ID.String()+`"`)) {
		t.Fatalf("initiate body = %s, want the file short ID", response.Body.String())
	}
	fileKey := int64(initiated.ID)

	var otherKey, foreignFileKey int64
	if err := db.QueryRow(
		"INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id",
		"Foreign", "2026-11-11T00:00:00Z",
	).Scan(&otherKey); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`
		INSERT INTO files (workspace_id, object_key, original_name, size, status, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		otherKey, "foreign/object", "foreign.txt", 5, "ready", "2026-11-11T00:00:00Z", "2026-11-11T00:00:00Z",
	).Scan(&foreignFileKey); err != nil {
		t.Fatal(err)
	}

	base := "/api/v1/workspaces/" + workspaceID + "/files/"
	probes := map[string]string{
		"integer key":               "/api/v1/workspaces/" + workspaceID + "/files/" + strconv.FormatInt(fileKey, 10),
		"malformed":                 base + "not-a-short-id!",
		"hex legacy form":           base + "00000000000000000000000000000000",
		"unknown short ID":          base + appfiles.FileID(fileKey+1000).String(),
		"file in another workspace": base + appfiles.FileID(foreignFileKey).String(),
	}
	var reference map[string]any
	for name, path := range probes {
		probe := serveAuthorized(handler, http.MethodGet, path, "", token, nil)
		assertProblem(t, probe, http.StatusNotFound, "not-found")
		var body map[string]any
		if err := json.Unmarshal(probe.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		delete(body, "instance")
		delete(body, "requestId")
		if reference == nil {
			reference = body
			continue
		}
		if !reflect.DeepEqual(reference, body) {
			t.Fatalf("%s response = %v, want the same body as %v", name, body, reference)
		}
	}
}

func TestFileScopedUploadAndDownloadRevocation(t *testing.T) {
	handler, db, workspaceID, _ := testHandler(t)
	ctx := context.Background()
	workspaceKey, err := identity.ParseWorkspaceID(workspaceID)
	if err != nil {
		t.Fatal(err)
	}
	var ownerID identity.UserID
	if err := db.QueryRow("SELECT user_id FROM workspace_members WHERE workspace_id = ? AND role = 'owner'", workspaceKey).Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.Authorize(ctx, ownerID, workspaceKey, "files:create")
	if err != nil {
		t.Fatal(err)
	}
	createToken := func(name string, scopes ...identity.Permission) string {
		t.Helper()
		token, err := auth.CreateAPIToken(ctx, owner, name, scopes, nil, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		return token.Secret
	}
	writer := createToken("file-writer", "files:create")
	reader := createToken("file-reader", "files:read")
	base := "/api/v1/workspaces/" + workspaceID + "/files"
	initiated := serveAuthorized(handler, http.MethodPost, base+"/uploads",
		`{"originalName":"private.txt","size":5,"contentType":"text/plain"}`, writer,
		map[string]string{"Content-Type": "application/json"})
	if initiated.Code != http.StatusCreated {
		t.Fatalf("initiate = %d, %s", initiated.Code, initiated.Body.String())
	}
	var response map[string]any
	if err := json.Unmarshal(initiated.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	uploadURL, ok := response["uploadUrl"].(string)
	if !ok || len(response) != 3 || response["id"] == nil || response["statusUrl"] == nil {
		t.Fatalf("write-only initiate response = %v", response)
	}
	statusURL, ok := response["statusUrl"].(string)
	if !ok {
		t.Fatalf("write-only status URL = %v", response["statusUrl"])
	}
	status := serveAuthorized(handler, http.MethodGet, statusURL, "", writer, nil)
	if status.Code != http.StatusOK || strings.Contains(status.Body.String(), "private.txt") || strings.Contains(status.Body.String(), "sha256") {
		t.Fatalf("write-only status leaked file data: %d, %s", status.Code, status.Body.String())
	}
	written := serveAuthorized(handler, http.MethodPut, uploadURL, "hello", writer, nil)
	if written.Code != http.StatusNoContent || written.Body.Len() != 0 {
		t.Fatalf("write-only content response = %d, %s", written.Code, written.Body.String())
	}
	denied := serveAuthorized(handler, http.MethodGet, uploadURL, "", writer, nil)
	if denied.Code != http.StatusForbidden {
		t.Fatalf("write-only download = %d", denied.Code)
	}
	download := serveAuthorized(handler, http.MethodGet, uploadURL, "", reader, nil)
	if download.Code != http.StatusOK || download.Body.String() != "hello" || download.Header().Get("Location") != "" {
		t.Fatalf("read download = %d, %q", download.Code, download.Body.String())
	}
	if _, err := db.Exec("UPDATE api_tokens SET revoked_at = ? WHERE name = ?", time.Now().UTC().Format(time.RFC3339Nano), "file-reader"); err != nil {
		t.Fatal(err)
	}
	revoked := serveAuthorized(handler, http.MethodGet, uploadURL, "", reader, nil)
	if revoked.Code == http.StatusOK || revoked.Code == http.StatusFound {
		t.Fatalf("revoked download = %d", revoked.Code)
	}
}

func TestRestrictedFileOwnerExport(t *testing.T) {
	handler, db, workspace, token := testHandler(t)
	base := "/api/v1/workspaces/" + workspace + "/files"
	initiate := serveAuthorized(handler, http.MethodPost, base+"/uploads", `{"originalName":"notes.txt","size":5,"contentType":"text/plain"}`, token, map[string]string{"Content-Type": "application/json"})
	if initiate.Code != http.StatusCreated {
		t.Fatalf("initiate: %d %s", initiate.Code, initiate.Body.String())
	}
	var file FileResponse
	if err := json.Unmarshal(initiate.Body.Bytes(), &file); err != nil {
		t.Fatal(err)
	}
	if result := serveAuthorized(handler, http.MethodPut, file.UploadURL, "hello", token, map[string]string{"Content-Type": "application/octet-stream"}); result.Code != http.StatusOK {
		t.Fatalf("upload: %d %s", result.Code, result.Body.String())
	}
	ctx := context.Background()
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(workspace)
	var owner identity.UserID
	if err := db.QueryRow(`SELECT user_id FROM workspace_members WHERE workspace_id = ? AND role = 'owner'`, workspaceID).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	ownerPrincipal, err := auth.Authorize(ctx, owner, workspaceID, "files:read")
	if err != nil {
		t.Fatal(err)
	}
	limited, err := auth.CreateAPIToken(ctx, ownerPrincipal, "read only", []identity.Permission{"files:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	ownerExportToken, err := auth.CreateAPIToken(ctx, ownerPrincipal, "owner export", []identity.Permission{"files:read", "files:create", "exports:create"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var admin identity.UserID
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err := db.QueryRow(`INSERT INTO users (email, created_at) VALUES (?, ?) RETURNING id`, "file-admin@example.com", now).Scan(&admin); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'admin', ?)`, workspaceID, admin, now); err != nil {
		t.Fatal(err)
	}
	adminPrincipal, err := auth.Authorize(ctx, admin, workspaceID, "files:read")
	if err != nil {
		t.Fatal(err)
	}
	adminToken, err := auth.CreateAPIToken(ctx, adminPrincipal, "admin", []identity.Permission{"files:read", "exports:create"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var manager identity.WorkspaceID
	if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, "Manager", now).Scan(&manager); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, ?)`, workspaceID, manager, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_feature_restrictions (workspace_id, feature) VALUES (?, 'files')`, workspaceID); err != nil {
		t.Fatal(err)
	}
	content := base + "/" + file.ID.String() + "/content"
	if result := serveAuthorized(handler, http.MethodGet, content, "", token, nil); result.Code != http.StatusForbidden {
		t.Fatalf("ordinary download: %d %s", result.Code, result.Body.String())
	}
	if result := serveAuthorized(handler, http.MethodGet, base+"?export=1&page=1", "", ownerExportToken.Secret, nil); result.Code != http.StatusOK || !strings.Contains(result.Body.String(), file.ID.String()) {
		t.Fatalf("export listing: %d %s", result.Code, result.Body.String())
	}
	if result := serveAuthorized(handler, http.MethodGet, content+"?export=1", "", ownerExportToken.Secret, nil); result.Code != http.StatusOK || result.Body.String() != "hello" {
		t.Fatalf("export download: %d %s", result.Code, result.Body.String())
	}
	for _, secret := range []string{limited.Secret, adminToken.Secret} {
		if result := serveAuthorized(handler, http.MethodGet, content+"?export=1", "", secret, nil); result.Code != http.StatusForbidden {
			t.Fatalf("unauthorized export: %d %s", result.Code, result.Body.String())
		}
	}
	if _, err := db.Exec(`UPDATE workspace_members SET role = 'admin' WHERE workspace_id = ? AND user_id = ?`, workspaceID, owner); err != nil {
		t.Fatal(err)
	}
	if result := serveAuthorized(handler, http.MethodGet, content+"?export=1", "", ownerExportToken.Secret, nil); result.Code != http.StatusForbidden {
		t.Fatalf("former owner export: %d %s", result.Code, result.Body.String())
	}
}

func TestFileJSONCreateAndLargeBinaryUpload(t *testing.T) {
	large := bytes.Repeat([]byte("a"), 1<<20+1024)
	handler, _, workspaceID, token := testHandlerWithStorage(t, func(storage *config.Storage) {
		storage.MaxObjectBytes = 2 << 20
		storage.MaxWorkspaceBytes = 4 << 20
	})
	base := "/api/v1/workspaces/" + workspaceID + "/files"
	initiate := serveAuthorized(handler, http.MethodPost, base,
		`{"originalName":"large.txt","size":`+strconv.Itoa(len(large))+`,"contentType":"text/plain","operationId":"large-create"}`,
		token, map[string]string{"Content-Type": "application/json"})
	if initiate.Code != http.StatusCreated {
		t.Fatalf("json create = %d, %s", initiate.Code, initiate.Body.String())
	}
	var created FileResponse
	if err := json.Unmarshal(initiate.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.UploadURL == "" || initiate.Header().Get("Location") != base+"/"+created.ID.String() ||
		initiate.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("json create = %d, headers %v, body %s", initiate.Code, initiate.Header(), initiate.Body.String())
	}
	written := serveAuthorized(handler, http.MethodPut, created.UploadURL, string(large), token,
		map[string]string{"Content-Type": "application/octet-stream"})
	if written.Code != http.StatusOK {
		t.Fatalf("large content write = %d, %s", written.Code, written.Body.String())
	}
	var stored FileResponse
	if err := json.Unmarshal(written.Body.Bytes(), &stored); err != nil {
		t.Fatal(err)
	}
	if stored.Status != appfiles.Ready {
		completed := serveAuthorized(handler, http.MethodPost, base+"/"+created.ID.String()+"/complete", "", token, nil)
		if completed.Code != http.StatusOK {
			t.Fatalf("complete large file = %d, %s", completed.Code, completed.Body.String())
		}
	}
	download := serveAuthorized(handler, http.MethodGet, base+"/"+created.ID.String()+"/content", "", token, nil)
	if download.Code != http.StatusOK || download.Body.Len() != len(large) {
		t.Fatalf("large download = %d, %d bytes", download.Code, download.Body.Len())
	}
}
