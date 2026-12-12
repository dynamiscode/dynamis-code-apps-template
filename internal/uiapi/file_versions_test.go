package uiapi

import (
	"bytes"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	appfiles "example.com/dynamis-code/apps-template/internal/files"
)

func fileVersionsUploadBody(t *testing.T, operationID, filename, content string) (*bytes.Buffer, string) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if operationID != "" {
		if err := writer.WriteField("operationId", operationID); err != nil {
			t.Fatal(err)
		}
	}
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(part, content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return &body, writer.FormDataContentType()
}

func (f fileCopyFixture) uploadRequest(path string, body io.Reader, contentType, secret, csrf string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, prefix+path, body)
	request.Header.Set("Authorization", "Bearer service-secret")
	request.Header.Set("Origin", "https://app.example")
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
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

func TestFileVersionsContextListsAndGates(t *testing.T) {
	f := newFileCopyFixture(t, &fakeFileCopy{})
	path := strings.Replace(f.path, "/copy", "/versions", 1)

	if response := f.request(http.MethodGet, path, "", "", ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out status = %d: %s", response.Code, response.Body.String())
	}
	denied := "/workspaces/99999/files/" + appfiles.FileID(7).String() + "/versions"
	if response := f.request(http.MethodGet, denied, "", f.secret, ""); response.Code != http.StatusForbidden {
		t.Fatalf("foreign workspace status = %d: %s", response.Code, response.Body.String())
	}
	response := f.request(http.MethodGet, path, "", f.secret, "")
	if response.Code != http.StatusOK {
		t.Fatalf("context status = %d: %s", response.Code, response.Body.String())
	}
	body := decodeJSON(t, response)
	if body["name"] != "report.txt" || body["canUpload"] != true || body["operationId"] == nil {
		t.Fatalf("context body: %v", body)
	}
	versions, ok := body["versions"].([]any)
	if !ok || len(versions) != 2 {
		t.Fatalf("versions body: %v", body["versions"])
	}
	first := versions[0].(map[string]any)
	if first["versionNumber"] != float64(2) || first["id"] != appfiles.FileID(8).String() {
		t.Fatalf("first version: %v", first)
	}
	missing := strings.Replace(path, appfiles.FileID(7).String(), appfiles.FileID(9).String(), 1)
	if response := f.request(http.MethodGet, missing, "", f.secret, ""); response.Code != http.StatusNotFound {
		t.Fatalf("missing file status = %d: %s", response.Code, response.Body.String())
	}
	if response := f.request(http.MethodGet, strings.Replace(path, appfiles.FileID(7).String(), "nope", 1), "", f.secret, ""); response.Code != http.StatusNotFound {
		t.Fatalf("malformed file status = %d: %s", response.Code, response.Body.String())
	}
}

func TestFileVersionsUploadAndErrors(t *testing.T) {
	f := newFileCopyFixture(t, &fakeFileCopy{})
	path := strings.Replace(f.path, "/copy", "/versions", 1)

	body, contentType := fileVersionsUploadBody(t, "op-version-1", "report.txt", "hello")
	if response := f.uploadRequest(path, body, contentType, f.secret, ""); response.Code != http.StatusForbidden {
		t.Fatalf("missing csrf status = %d: %s", response.Code, response.Body.String())
	}
	body, contentType = fileVersionsUploadBody(t, "op-version-1", "report.txt", "hello")
	response := f.uploadRequest(path, body, contentType, f.secret, f.csrf)
	if response.Code != http.StatusOK {
		t.Fatalf("upload status = %d: %s", response.Code, response.Body.String())
	}
	got := decodeJSON(t, response)
	if got["status"] != "ready" || got["name"] != "report.txt" {
		t.Fatalf("upload body: %v", got)
	}
	if f.fake.uploadOp != "op-version-1" || f.fake.uploadFile != "report.txt" || f.fake.uploadContent != "hello" || f.fake.uploadVersionOf != appfiles.FileID(7) {
		t.Fatalf("service call op=%q file=%q content=%q versionOf=%v", f.fake.uploadOp, f.fake.uploadFile, f.fake.uploadContent, f.fake.uploadVersionOf)
	}

	limit := newFileCopyFixture(t, &fakeFileCopy{uploadErr: appfiles.ErrLimit})
	body, contentType = fileVersionsUploadBody(t, "op-2", "report.txt", "x")
	response = limit.uploadRequest(path, body, contentType, limit.secret, limit.csrf)
	if response.Code != http.StatusConflict || decodeJSON(t, response)["code"] != "file-workspace-limit" {
		t.Fatalf("limit status = %d: %s", response.Code, response.Body.String())
	}

	oversize := newFileCopyFixture(t, &fakeFileCopy{uploadErr: appfiles.ErrObjectLimit})
	body, contentType = fileVersionsUploadBody(t, "op-3", "report.txt", "x")
	response = oversize.uploadRequest(path, body, contentType, oversize.secret, oversize.csrf)
	if response.Code != http.StatusRequestEntityTooLarge || decodeJSON(t, response)["code"] != "file-oversize" {
		t.Fatalf("oversize status = %d: %s", response.Code, response.Body.String())
	}

	unknown := newFileCopyFixture(t, &fakeFileCopy{uploadErr: fmt.Errorf("boom")})
	body, contentType = fileVersionsUploadBody(t, "op-4", "report.txt", "x")
	response = unknown.uploadRequest(path, body, contentType, unknown.secret, unknown.csrf)
	if response.Code != http.StatusServiceUnavailable || decodeJSON(t, response)["code"] != "file-unknown" {
		t.Fatalf("unknown status = %d: %s", response.Code, response.Body.String())
	}

	empty := newFileCopyFixture(t, &fakeFileCopy{})
	var emptyBody bytes.Buffer
	mw := multipart.NewWriter(&emptyBody)
	_ = mw.WriteField("operationId", "op-5")
	_ = mw.Close()
	response = empty.uploadRequest(path, &emptyBody, mw.FormDataContentType(), empty.secret, empty.csrf)
	if response.Code != http.StatusUnprocessableEntity || decodeJSON(t, response)["code"] != "file-choose" {
		t.Fatalf("no file status = %d: %s", response.Code, response.Body.String())
	}
}

func TestNativeFileVersionUploadRequiresFormCSRF(t *testing.T) {
	for _, valid := range []bool{false, true} {
		t.Run(fmt.Sprintf("valid=%v", valid), func(t *testing.T) {
			f := newFileCopyFixture(t, &fakeFileCopy{})
			path := strings.Replace(f.path, "/copy", "/versions", 1)
			var body bytes.Buffer
			writer := multipart.NewWriter(&body)
			token := "invalid"
			if valid {
				token = f.csrf
			}
			if err := writer.WriteField("csrf", token); err != nil {
				t.Fatal(err)
			}
			if err := writer.WriteField("operationId", "op-native"); err != nil {
				t.Fatal(err)
			}
			part, err := writer.CreateFormFile("file", "report.txt")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := io.WriteString(part, "hello"); err != nil {
				t.Fatal(err)
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest(http.MethodPost, prefix+path, &body)
			request.Header.Set("Authorization", "Bearer service-secret")
			request.Header.Set("Origin", "https://app.example")
			request.Header.Set("Content-Type", writer.FormDataContentType())
			request.Header.Set("X-CSRF-Token", f.csrf)
			request.Header.Set("X-UI-Native-Form", "1")
			request.AddCookie(&http.Cookie{Name: "session", Value: f.secret})
			response := httptest.NewRecorder()
			f.handler.ServeHTTP(response, request)
			want := http.StatusForbidden
			if valid {
				want = http.StatusOK
			}
			if response.Code != want {
				t.Fatalf("status = %d, want %d: %s", response.Code, want, response.Body.String())
			}
			if !valid && f.fake.uploadOp != "" {
				t.Fatal("upload executed with invalid form CSRF")
			}
		})
	}
}

func TestFileVersionDownloadStreamsAndConceals(t *testing.T) {
	f := newFileCopyFixture(t, &fakeFileCopy{})
	download := strings.Replace(f.path, "/copy", "/versions/"+appfiles.FileID(8).String()+"/content", 1)

	if response := f.request(http.MethodGet, download, "", "", ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out status = %d: %s", response.Code, response.Body.String())
	}
	response := f.request(http.MethodGet, download, "", f.secret, "")
	if response.Code != http.StatusOK {
		t.Fatalf("download status = %d: %s", response.Code, response.Body.String())
	}
	if got := response.Body.String(); got != "version-two" {
		t.Fatalf("download body = %q", got)
	}
	if response.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("download cache header = %q", response.Header().Get("Cache-Control"))
	}
	notVersion := strings.Replace(f.path, "/copy", "/versions/"+appfiles.FileID(42).String()+"/content", 1)
	if response := f.request(http.MethodGet, notVersion, "", f.secret, ""); response.Code != http.StatusNotFound {
		t.Fatalf("non-version status = %d: %s", response.Code, response.Body.String())
	}
}

func TestFileVersionRecoveryActions(t *testing.T) {
	f := newFileCopyFixture(t, &fakeFileCopy{})
	cancel := strings.Replace(f.path, "/copy", "/operation/cancel", 1)
	ack := strings.Replace(f.path, "/copy", "/operation/acknowledge", 1)

	if response := f.request(http.MethodPost, cancel, "", f.secret, ""); response.Code != http.StatusForbidden {
		t.Fatalf("cancel csrf status = %d: %s", response.Code, response.Body.String())
	}
	if response := f.request(http.MethodPost, cancel, "", f.secret, f.csrf); response.Code != http.StatusOK {
		t.Fatalf("cancel status = %d: %s", response.Code, response.Body.String())
	}
	if f.fake.cancelledID != appfiles.FileID(7) {
		t.Fatalf("cancelled id = %v", f.fake.cancelledID)
	}
	if response := f.request(http.MethodPost, ack, "", f.secret, f.csrf); response.Code != http.StatusOK {
		t.Fatalf("ack status = %d: %s", response.Code, response.Body.String())
	}
	if f.fake.acknowledgedID != appfiles.FileID(7) {
		t.Fatalf("acknowledged id = %v", f.fake.acknowledgedID)
	}
	pending := newFileCopyFixture(t, &fakeFileCopy{ackErr: appfiles.ErrNotReady})
	if response := pending.request(http.MethodPost, ack, "", pending.secret, pending.csrf); response.Code != http.StatusConflict {
		t.Fatalf("ack pending status = %d: %s", response.Code, response.Body.String())
	}
}
