package uiapi

import (
	"bytes"
	"context"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	appfiles "example.com/dynamis-code/apps-template/internal/files"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transfer"
)

func TestExtractedFileTransfers(t *testing.T) {
	f := newClientsListFixture(t)
	session, err := f.service.CreateSession(context.Background(), f.owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	files := &fakeFileCopy{}
	h := transfer.New(f.service, nil, slog.Default())
	mux := http.NewServeMux()
	mux.HandleFunc("POST /workspaces/{workspaceId}/files", h.Upload(files, 1024))
	mux.HandleFunc("POST /workspaces/{workspaceId}/files/{fileId}/versions", h.Upload(files, 1024))
	mux.HandleFunc("GET /workspaces/{workspaceId}/files/{fileId}/content", h.Download(files))
	base := "/workspaces/" + f.owner.WorkspaceID.String() + "/files"
	upload := func(csrf, secret, suffix string) *httptest.ResponseRecorder {
		t.Helper()
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		if err := form.WriteField("csrf", csrf); err != nil {
			t.Fatal(err)
		}
		if err := form.WriteField("operationId", "operation-1"); err != nil {
			t.Fatal(err)
		}
		part, err := form.CreateFormFile("file", "report.txt")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write([]byte("hello")); err != nil {
			t.Fatal(err)
		}
		if err := form.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, base+suffix, &body)
		req.Header.Set("Content-Type", form.FormDataContentType())
		req.AddCookie(&http.Cookie{Name: "session", Value: secret})
		req.AddCookie(&http.Cookie{Name: "csrf", Value: "present"})
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, req)
		return response
	}
	if response := upload("wrong", session.Secret, ""); response.Code != http.StatusForbidden || files.uploads != 0 {
		t.Fatalf("invalid CSRF status = %d, uploads = %d", response.Code, files.uploads)
	}
	if response := upload(session.CSRFSecret, f.viewer, ""); response.Code != http.StatusForbidden || files.uploads != 0 {
		t.Fatalf("viewer status = %d, uploads = %d", response.Code, files.uploads)
	}
	if response := upload(session.CSRFSecret, session.Secret, ""); response.Code != http.StatusSeeOther || files.uploadContent != "hello" || files.uploadOp != "operation-1" || files.uploadFile != "report.txt" {
		t.Fatalf("upload status = %d, file = %q, content = %q, operation = %q", response.Code, files.uploadFile, files.uploadContent, files.uploadOp)
	}
	versionPath := "/" + appfiles.FileID(8).String() + "/versions"
	if response := upload(session.CSRFSecret, session.Secret, versionPath); response.Code != http.StatusSeeOther || files.uploadVersionOf != 8 {
		t.Fatalf("version status = %d, version of = %v", response.Code, files.uploadVersionOf)
	}
	request := httptest.NewRequest(http.MethodGet, base+"/"+appfiles.FileID(8).String()+"/content", nil)
	request.AddCookie(&http.Cookie{Name: "session", Value: session.Secret})
	request.AddCookie(&http.Cookie{Name: "csrf", Value: "present"})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || response.Body.String() != "version-two" || !strings.Contains(response.Header().Get("Content-Disposition"), "report.txt") {
		t.Fatalf("download status = %d, headers = %v, body = %q", response.Code, response.Header(), response.Body.String())
	}
}
