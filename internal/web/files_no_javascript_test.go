package web

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/iotest"

	appfiles "example.com/dynamis-code/apps-template/internal/files"
)

// Ported from scripts/playwright/files.spec.mjs (javaScriptEnabled:false block).

func TestNoJavaScriptFilesUploadFilterAndLocalizedValidation(t *testing.T) {
	env := newFilesTestEnv(t, 16<<20, 1<<30)
	upload := multipartRequest(t, env.routes, env.filesPath(), url.Values{"csrf": {env.csrf}}, "native-upload.txt", "native upload", env.cookies, nil)
	if upload.Code != http.StatusSeeOther {
		t.Fatalf("native upload = %d: %s", upload.Code, upload.Body.String())
	}
	list := request(env.routes, http.MethodGet, env.filesPath(), nil, env.cookies, nil)
	if !strings.Contains(list.Body.String(), "native-upload.txt") {
		t.Fatalf("uploaded file missing from list: %s", list.Body.String())
	}
	filtered := request(env.routes, http.MethodGet, env.filesPath()+"?search=missing-file", nil, env.cookies, nil)
	if !strings.Contains(filtered.Body.String(), "No files yet.") {
		t.Fatalf("filter with no matches missing empty state: %s", filtered.Body.String())
	}
	env.acknowledgeFileUpload(t)
	spanish := append(append([]*http.Cookie(nil), env.cookies...), &http.Cookie{Name: "locale", Value: "es"})
	invalid := multipartRequest(t, env.routes, env.filesPath(), url.Values{"csrf": {env.csrf}}, "unsupported.exe", "unsupported", spanish, nil)
	if invalid.Code != http.StatusUnprocessableEntity || !strings.Contains(invalid.Body.String(), "El archivo seleccionado no es válido.") {
		t.Fatalf("Spanish invalid upload = %d: %s", invalid.Code, invalid.Body.String())
	}
}

func TestNoJavaScriptRetryIdentityAndVersions(t *testing.T) {
	env := newFilesTestEnv(t, 20, 20)
	post := func(path, operation, filename, content string) *httptest.ResponseRecorder {
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		for _, field := range [][2]string{{"csrf", env.csrf}, {"operationId", operation}} {
			if err := writer.WriteField(field[0], field[1]); err != nil {
				t.Fatal(err)
			}
		}
		part, err := writer.CreateFormFile("file", filename)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, path, &body)
		req.Header.Set("Content-Type", writer.FormDataContentType())
		for _, cookie := range env.cookies {
			req.AddCookie(cookie)
		}
		response := httptest.NewRecorder()
		env.routes.ServeHTTP(response, req)
		return response
	}
	path := env.filesPath()
	for range 2 {
		response := post(path, "native-operation", "notes.txt", "first")
		if response.Code != http.StatusSeeOther {
			t.Fatalf("same operation retry = %d: %s", response.Code, response.Body.String())
		}
	}
	for _, test := range []struct{ operation, content string }{{"native-operation", "other"}, {"different-operation", "first"}} {
		response := post(path, test.operation, "notes.txt", test.content)
		if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), "We cannot confirm this retry") {
			t.Fatalf("unsafe retry = %d: %s", response.Code, response.Body.String())
		}
	}
	var fileID int64
	var count int
	if err := env.db.QueryRow(`SELECT MIN(id), COUNT(*) FROM files WHERE status = 'ready'`).Scan(&fileID, &count); err != nil || count != 1 {
		t.Fatalf("files after retries = %d, %v", count, err)
	}
	page := request(env.routes, http.MethodGet, path, nil, env.cookies, nil)
	if !strings.Contains(page.Body.String(), "Previous upload") || !strings.Contains(page.Body.String(), "/operation/form/acknowledge") {
		t.Fatalf("missing no-script recovery: %s", page.Body.String())
	}
	env.acknowledgeFileUpload(t)
	versionPath := path + "/" + appfiles.FileID(fileID).String() + "/versions"
	version := post(versionPath, "native-version", "replacement.txt", "later")
	if version.Code != http.StatusSeeOther {
		t.Fatalf("native version = %d: %s", version.Code, version.Body.String())
	}
	if retry := post(versionPath, "native-version", "replacement.txt", "later"); retry.Code != http.StatusSeeOther {
		t.Fatalf("native version retry = %d: %s", retry.Code, retry.Body.String())
	}
	if mismatch := post(versionPath, "native-version", "replacement.txt", "other"); mismatch.Code != http.StatusUnprocessableEntity {
		t.Fatalf("native version with changed content = %d: %s", mismatch.Code, mismatch.Body.String())
	}
	history := request(env.routes, http.MethodGet, versionPath, nil, env.cookies, nil)
	if history.Code != http.StatusOK || !strings.Contains(history.Body.String(), "Version 1") || !strings.Contains(history.Body.String(), "Version 2") {
		t.Fatalf("native version history = %d: %s", history.Code, history.Body.String())
	}
}

func TestNoJavaScriptLongRejectedRetryShowsUnconfirmed(t *testing.T) {
	for _, tc := range []struct {
		name           string
		maximum, quota int64
	}{
		{"object", 5, 100},
		{"quota", 20, 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := newFilesTestEnv(t, tc.maximum, tc.quota)
			post := func(content string) *httptest.ResponseRecorder {
				var body bytes.Buffer
				writer := multipart.NewWriter(&body)
				for _, field := range [][2]string{{"csrf", env.csrf}, {"operationId", "native-long"}} {
					if err := writer.WriteField(field[0], field[1]); err != nil {
						t.Fatal(err)
					}
				}
				part, err := writer.CreateFormFile("file", "large.txt")
				if err != nil {
					t.Fatal(err)
				}
				if _, err := part.Write([]byte(content)); err != nil {
					t.Fatal(err)
				}
				if err := writer.Close(); err != nil {
					t.Fatal(err)
				}
				req := httptest.NewRequest(http.MethodPost, env.filesPath(), iotest.OneByteReader(&body))
				req.Header.Set("Content-Type", writer.FormDataContentType())
				for _, cookie := range env.cookies {
					req.AddCookie(cookie)
				}
				response := httptest.NewRecorder()
				env.routes.ServeHTTP(response, req)
				return response
			}
			body := strings.Repeat("a", 100)
			if response := post(body); response.Code != http.StatusUnprocessableEntity || tc.name == "object" && !strings.Contains(response.Body.String(), "per-file size limit") || tc.name == "quota" && !strings.Contains(response.Body.String(), "file storage limit") {
				t.Fatalf("native %s rejection = %d: %s", tc.name, response.Code, response.Body.String())
			}
			for _, retry := range []string{body, body[:99] + "b"} {
				response := post(retry)
				if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), "We cannot confirm this retry") || !strings.Contains(response.Body.String(), "Previous upload") {
					t.Fatalf("native retry = %d: %s", response.Code, response.Body.String())
				}
			}
		})
	}
}

func TestLegacyMultipartRetryRequiresRecovery(t *testing.T) {
	env := newFilesTestEnv(t, 20, 20)
	fields := url.Values{"csrf": {env.csrf}}
	first := multipartRequest(t, env.routes, env.filesPath(), fields, "legacy.txt", "hello", env.cookies, nil)
	if first.Code != http.StatusSeeOther {
		t.Fatalf("legacy upload = %d: %s", first.Code, first.Body.String())
	}
	retry := multipartRequest(t, env.routes, env.filesPath(), fields, "legacy.txt", "hello", env.cookies, nil)
	if retry.Code != http.StatusUnprocessableEntity || !strings.Contains(retry.Body.String(), "Previous upload") {
		t.Fatalf("legacy retry did not offer recovery = %d: %s", retry.Code, retry.Body.String())
	}
	var count int
	if err := env.db.QueryRow(`SELECT COUNT(*) FROM files WHERE status = 'ready'`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("legacy retry created duplicate: %d, %v", count, err)
	}
}
