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

func filesListPath(fixture fileCopyFixture) string {
	parts := strings.Split(fixture.path, "/files/")
	return parts[0] + "/files"
}

func TestFilesListContextListsGatesAndQuery(t *testing.T) {
	f := newFileCopyFixture(t, &fakeFileCopy{})
	path := filesListPath(f)

	if response := f.request(http.MethodGet, path, "", "", ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out status = %d: %s", response.Code, response.Body.String())
	}
	foreign := strings.Replace(path, strings.Split(path, "/")[2], "99999", 1)
	if response := f.request(http.MethodGet, foreign, "", f.secret, ""); response.Code != http.StatusNotFound {
		t.Fatalf("foreign workspace status = %d: %s", response.Code, response.Body.String())
	}
	if response := f.request(http.MethodGet, path+"?bogus=1", "", f.secret, ""); response.Code != http.StatusBadRequest {
		t.Fatalf("unknown key status = %d: %s", response.Code, response.Body.String())
	}
	if response := f.request(http.MethodGet, path+"?sort=nope", "", f.secret, ""); response.Code != http.StatusBadRequest {
		t.Fatalf("bad sort status = %d: %s", response.Code, response.Body.String())
	}
	if response := f.request(http.MethodGet, path+"?min_size=50&max_size=10", "", f.secret, ""); response.Code != http.StatusBadRequest {
		t.Fatalf("inverted size status = %d: %s", response.Code, response.Body.String())
	}

	response := f.request(http.MethodGet, path+"?q=rep&mime=text/plain&min_size=1&max_size=100&sort=size&page=2&limit=10", "", f.secret, "")
	if response.Code != http.StatusOK {
		t.Fatalf("list status = %d: %s", response.Code, response.Body.String())
	}
	body := decodeJSON(t, response)
	if body["canRead"] != true || body["canUpload"] != true || body["total"] != float64(2) || body["page"] != float64(2) || body["limit"] != float64(10) || body["sort"] != "size" || body["operationId"] == nil {
		t.Fatalf("list body: %v", body)
	}
	files, ok := body["files"].([]any)
	if !ok || len(files) != 2 {
		t.Fatalf("files body: %v", body["files"])
	}
	first := files[0].(map[string]any)
	if first["name"] != "report.txt" || first["mime"] != "text/plain" || first["createdAt"] != "2026-01-02T03:04:05Z" {
		t.Fatalf("first file: %v", first)
	}
	if f.fake.listInput.Search != "rep" || f.fake.listInput.MIME != "text/plain" || f.fake.listInput.Sort != "size" || f.fake.listInput.Descending || f.fake.listInput.MinSize == nil || *f.fake.listInput.MinSize != 1 || f.fake.listInput.MaxSize == nil || *f.fake.listInput.MaxSize != 100 {
		t.Fatalf("service input: %+v", f.fake.listInput)
	}

	failed := newFileCopyFixture(t, &fakeFileCopy{listErr: fmt.Errorf("boom")})
	if response := failed.request(http.MethodGet, path, "", failed.secret, ""); response.Code != http.StatusInternalServerError {
		t.Fatalf("list failure status = %d: %s", response.Code, response.Body.String())
	}
}

func TestFilesListUploadAndErrors(t *testing.T) {
	f := newFileCopyFixture(t, &fakeFileCopy{})
	path := filesListPath(f)

	body, contentType := fileVersionsUploadBody(t, "op-list-1", "notes.txt", "hello")
	if response := f.uploadRequest(path, body, contentType, f.secret, ""); response.Code != http.StatusForbidden {
		t.Fatalf("missing csrf status = %d: %s", response.Code, response.Body.String())
	}
	body, contentType = fileVersionsUploadBody(t, "op-list-1", "notes.txt", "hello")
	response := f.uploadRequest(path, body, contentType, f.secret, f.csrf)
	if response.Code != http.StatusOK {
		t.Fatalf("upload status = %d: %s", response.Code, response.Body.String())
	}
	got := decodeJSON(t, response)
	if got["status"] != "ready" || got["name"] != "report.txt" {
		t.Fatalf("upload body: %v", got)
	}
	if f.fake.uploadOp != "op-list-1" || f.fake.uploadContent != "hello" || f.fake.uploadVersionOf != 0 {
		t.Fatalf("service call op=%q content=%q versionOf=%v", f.fake.uploadOp, f.fake.uploadContent, f.fake.uploadVersionOf)
	}

	limit := newFileCopyFixture(t, &fakeFileCopy{uploadErr: appfiles.ErrLimit})
	body, contentType = fileVersionsUploadBody(t, "op-2", "notes.txt", "x")
	response = limit.uploadRequest(path, body, contentType, limit.secret, limit.csrf)
	if response.Code != http.StatusConflict || decodeJSON(t, response)["code"] != "file-workspace-limit" {
		t.Fatalf("limit status = %d: %s", response.Code, response.Body.String())
	}

	oversize := newFileCopyFixture(t, &fakeFileCopy{uploadErr: appfiles.ErrObjectLimit})
	body, contentType = fileVersionsUploadBody(t, "op-3", "notes.txt", "x")
	response = oversize.uploadRequest(path, body, contentType, oversize.secret, oversize.csrf)
	if response.Code != http.StatusRequestEntityTooLarge || decodeJSON(t, response)["code"] != "file-oversize" {
		t.Fatalf("oversize status = %d: %s", response.Code, response.Body.String())
	}
}

func TestFilesNativeUploadRequiresFormCSRF(t *testing.T) {
	f := newFileCopyFixture(t, &fakeFileCopy{})
	for _, tc := range []struct {
		name, token string
		want        int
	}{{"missing", "", http.StatusForbidden}, {"invalid", "wrong", http.StatusForbidden}, {"valid", f.csrf, http.StatusOK}} {
		t.Run(tc.name, func(t *testing.T) {
			var body bytes.Buffer
			form := multipart.NewWriter(&body)
			if tc.token != "" {
				if err := form.WriteField("csrf", tc.token); err != nil {
					t.Fatal(err)
				}
			}
			if err := form.WriteField("operationId", "native-op"); err != nil {
				t.Fatal(err)
			}
			part, err := form.CreateFormFile("file", "notes.txt")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := io.WriteString(part, "hello"); err != nil {
				t.Fatal(err)
			}
			if err := form.Close(); err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest(http.MethodPost, prefix+filesListPath(f), &body)
			request.Header.Set("Authorization", "Bearer service-secret")
			request.Header.Set("Origin", "https://app.example")
			request.Header.Set("Content-Type", form.FormDataContentType())
			request.Header.Set("X-CSRF-Token", f.csrf)
			request.Header.Set("X-UI-Native-Form", "1")
			request.AddCookie(&http.Cookie{Name: "session", Value: f.secret})
			response := httptest.NewRecorder()
			f.handler.ServeHTTP(response, request)
			if response.Code != tc.want {
				t.Fatalf("status = %d, want %d: %s", response.Code, tc.want, response.Body.String())
			}
		})
	}
}

func TestFilesListDownloadStreamsAndConceals(t *testing.T) {
	f := newFileCopyFixture(t, &fakeFileCopy{})
	base := strings.TrimSuffix(filesListPath(f), "/files")
	download := base + "/files/" + appfiles.FileID(8).String() + "/content"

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
	if response.Header().Get("Cache-Control") != "private, no-store" || !strings.Contains(response.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("download headers = %v", response.Header())
	}
	missing := base + "/files/" + appfiles.FileID(42).String() + "/content"
	if response := f.request(http.MethodGet, missing, "", f.secret, ""); response.Code != http.StatusNotFound {
		t.Fatalf("missing file status = %d: %s", response.Code, response.Body.String())
	}
	malformed := base + "/files/nope/content"
	if response := f.request(http.MethodGet, malformed, "", f.secret, ""); response.Code != http.StatusNotFound {
		t.Fatalf("malformed file status = %d: %s", response.Code, response.Body.String())
	}
}
