package uiapi

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	appfiles "example.com/dynamis-code/apps-template/internal/files"
	"example.com/dynamis-code/apps-template/internal/identity"
)

type fakeFileCopy struct {
	copyErr    error
	copyStatus appfiles.FileStatus
	copies     int
	lastOp     string
}

func (f *fakeFileCopy) Get(_ context.Context, _ identity.Principal, _ identity.WorkspaceID, fileID appfiles.FileID) (appfiles.File, error) {
	if fileID != 7 {
		return appfiles.File{}, appfiles.ErrNotFound
	}
	return appfiles.File{ID: 7, OriginalName: "report.txt", Size: 5, Status: appfiles.Ready}, nil
}

func (f *fakeFileCopy) Copy(_ context.Context, _ identity.Principal, _ identity.WorkspaceID, _ appfiles.FileID, operationID string, _ identity.AuditContext) (appfiles.File, error) {
	f.copies++
	f.lastOp = operationID
	if f.copyErr != nil {
		return appfiles.File{}, f.copyErr
	}
	status := f.copyStatus
	if status == "" {
		status = appfiles.Ready
	}
	return appfiles.File{ID: 8, OriginalName: "report.txt", Size: 5, Status: status}, nil
}

type fileCopyFixture struct {
	handler http.Handler
	secret  string
	csrf    string
	path    string
	fake    *fakeFileCopy
}

func newFileCopyFixture(t *testing.T, fake *fakeFileCopy) fileCopyFixture {
	t.Helper()
	service, _ := testIdentity(t)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	return fileCopyFixture{
		handler: New(service, "service-secret", "https://app.example", WithFiles(fake)),
		secret:  session.Secret, csrf: session.CSRFSecret, fake: fake,
		path: fmt.Sprintf("/workspaces/%d/files/%s/copy", owner.WorkspaceID, appfiles.FileID(7).String()),
	}
}

func (f fileCopyFixture) request(method, path, body, secret, csrf string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, prefix+path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer service-secret")
	if method != http.MethodGet {
		request.Header.Set("Origin", "https://app.example")
	}
	if csrf != "" {
		request.Header.Set("X-CSRF-Token", csrf)
	}
	if secret != "" {
		request.AddCookie(&http.Cookie{Name: "session", Value: secret})
	}
	response := httptest.NewRecorder()
	f.handler.ServeHTTP(response, request)
	return response
}

func TestFileCopyContextAndCopy(t *testing.T) {
	f := newFileCopyFixture(t, &fakeFileCopy{})

	if response := f.request(http.MethodGet, f.path, "", "", ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out status = %d: %s", response.Code, response.Body.String())
	}
	denied := "/workspaces/99999/files/" + appfiles.FileID(7).String() + "/copy"
	if response := f.request(http.MethodGet, denied, "", f.secret, ""); response.Code != http.StatusForbidden {
		t.Fatalf("foreign workspace status = %d: %s", response.Code, response.Body.String())
	}

	response := f.request(http.MethodGet, f.path, "", f.secret, "")
	if response.Code != http.StatusOK {
		t.Fatalf("context status = %d: %s", response.Code, response.Body.String())
	}
	body := decodeJSON(t, response)
	if body["name"] != "report.txt" || body["fileId"] != appfiles.FileID(7).String() || body["workspaceId"] == nil {
		t.Fatalf("context body: %v", body)
	}
	operationID, _ := body["operationId"].(string)
	if operationID == "" {
		t.Fatalf("context missing operationId: %v", body)
	}

	missing := strings.Replace(f.path, appfiles.FileID(7).String(), appfiles.FileID(9).String(), 1)
	if response := f.request(http.MethodGet, missing, "", f.secret, ""); response.Code != http.StatusNotFound {
		t.Fatalf("missing file status = %d: %s", response.Code, response.Body.String())
	}
	if response := f.request(http.MethodGet, strings.Replace(f.path, appfiles.FileID(7).String(), "nope", 1), "", f.secret, ""); response.Code != http.StatusNotFound {
		t.Fatalf("malformed file status = %d: %s", response.Code, response.Body.String())
	}

	payload := fmt.Sprintf(`{"operationId":%q}`, operationID)
	if response := f.request(http.MethodPost, f.path, payload, f.secret, ""); response.Code != http.StatusForbidden {
		t.Fatalf("missing csrf status = %d: %s", response.Code, response.Body.String())
	}
	response = f.request(http.MethodPost, f.path, payload, f.secret, f.csrf)
	if response.Code != http.StatusOK {
		t.Fatalf("copy status = %d: %s", response.Code, response.Body.String())
	}
	body = decodeJSON(t, response)
	if body["status"] != "ready" || body["id"] != appfiles.FileID(8).String() || body["name"] != "report.txt" {
		t.Fatalf("copy body: %v", body)
	}
	if f.fake.lastOp != operationID || f.fake.copies != 1 {
		t.Fatalf("service call op=%q copies=%d", f.fake.lastOp, f.fake.copies)
	}
}

func TestFileCopyPendingLimitAndUnknown(t *testing.T) {
	pending := newFileCopyFixture(t, &fakeFileCopy{copyStatus: appfiles.Pending})
	body := `{"operationId":"op-pending"}`
	for range 2 {
		response := pending.request(http.MethodPost, pending.path, body, pending.secret, pending.csrf)
		if response.Code != http.StatusOK {
			t.Fatalf("pending status = %d: %s", response.Code, response.Body.String())
		}
		if got := decodeJSON(t, response); got["status"] != "pending" || got["operationId"] != "op-pending" {
			t.Fatalf("pending body: %v", got)
		}
	}
	if pending.fake.copies != 2 {
		t.Fatalf("pending retries = %d: %s", pending.fake.copies, "want same operation rechecked")
	}

	limit := newFileCopyFixture(t, &fakeFileCopy{copyErr: appfiles.ErrLimit})
	response := limit.request(http.MethodPost, limit.path, body, limit.secret, limit.csrf)
	if response.Code != http.StatusConflict || decodeJSON(t, response)["code"] != "workspace-limit" {
		t.Fatalf("limit status = %d: %s", response.Code, response.Body.String())
	}

	unknown := newFileCopyFixture(t, &fakeFileCopy{copyErr: fmt.Errorf("boom")})
	response = unknown.request(http.MethodPost, unknown.path, body, unknown.secret, unknown.csrf)
	if response.Code != http.StatusServiceUnavailable || decodeJSON(t, response)["code"] != "copy-unknown" {
		t.Fatalf("unknown status = %d: %s", response.Code, response.Body.String())
	}
}
