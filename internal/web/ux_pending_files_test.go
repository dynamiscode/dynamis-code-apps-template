package web

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"

	appfiles "example.com/dynamis-code/apps-template/internal/files"
)

func TestUXPendingFileDownloadAndVersionPermissions(t *testing.T) {
	env := newFilesTestEnv(t, 2<<20, 4<<20)
	content := strings.Repeat("synthetic file contents\n", 32768)
	upload := multipartRequest(t, env.routes, env.filesPath(), url.Values{"csrf": {env.csrf}}, "synthetic.txt", content, env.cookies, nil)
	if upload.Code != http.StatusSeeOther {
		t.Fatalf("upload = %d: %s", upload.Code, upload.Body.String())
	}
	var id appfiles.FileID
	if err := env.db.QueryRow(`SELECT id FROM files WHERE status = 'ready'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	base := env.filesPath() + "/" + id.String()
	download := request(env.routes, http.MethodGet, base+"/content", nil, env.viewerCookies, nil)
	if download.Code != http.StatusOK || download.Body.String() != content || download.Header().Get("Content-Length") != strconv.Itoa(len(content)) || !strings.Contains(download.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("download = %d, length %q, disposition %q", download.Code, download.Header().Get("Content-Length"), download.Header().Get("Content-Disposition"))
	}
	versions := request(env.routes, http.MethodGet, base+"/versions", nil, env.viewerCookies, nil)
	if versions.Code != http.StatusOK || !strings.Contains(versions.Body.String(), "Version 1") || strings.Contains(versions.Body.String(), `type="file"`) {
		t.Fatalf("read-only versions = %d: %s", versions.Code, versions.Body.String())
	}
	denied := multipartRequest(t, env.routes, base+"/versions", url.Values{"csrf": {env.viewerCSRF}}, "replacement.txt", "replacement", env.viewerCookies, nil)
	if denied.Code != http.StatusForbidden {
		t.Fatalf("viewer version upload = %d", denied.Code)
	}
	env.acknowledgeFileUpload(t)
	version := multipartRequest(t, env.routes, base+"/versions", url.Values{"csrf": {env.csrf}}, "replacement.txt", "new version", env.cookies, nil)
	if version.Code != http.StatusSeeOther {
		t.Fatalf("version upload = %d", version.Code)
	}
	var versionID appfiles.FileID
	if err := env.db.QueryRow(`SELECT f.id FROM files f JOIN file_version_lineage v ON v.file_id = f.id WHERE v.root_id = ? AND v.version_number = 2 AND f.status = 'ready'`, id).Scan(&versionID); err != nil {
		t.Fatal(err)
	}
	history := request(env.routes, http.MethodGet, base+"/versions", nil, env.viewerCookies, nil)
	if history.Code != http.StatusOK || !strings.Contains(history.Body.String(), "Version 2") || !strings.Contains(history.Body.String(), env.filesPath()+"/"+versionID.String()+"/content") {
		t.Fatalf("version history = %d", history.Code)
	}
	newContent := request(env.routes, http.MethodGet, env.filesPath()+"/"+versionID.String()+"/content", nil, env.viewerCookies, nil)
	oldContent := request(env.routes, http.MethodGet, base+"/content", nil, env.viewerCookies, nil)
	if newContent.Code != http.StatusOK || newContent.Body.String() != "new version" || oldContent.Code != http.StatusOK || oldContent.Body.String() != content {
		t.Fatalf("version downloads = %d and %d", oldContent.Code, newContent.Code)
	}
	if _, err := env.db.Exec(`UPDATE workspace_roles SET grants = '[{"Permission":"workspace:read"}]' WHERE workspace_id = ? AND id = 'file-reader'`, env.workspaceID); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{base + "/content", base + "/versions", env.filesPath()} {
		response := request(env.routes, http.MethodGet, path, nil, env.viewerCookies, nil)
		if response.Code != http.StatusForbidden || strings.Contains(response.Body.String(), content[:100]) {
			t.Errorf("revoked access to %s = %d", path, response.Code)
		}
	}
}

func TestUXPendingFileExportPermissionsAndDownload(t *testing.T) {
	env := newFilesTestEnv(t, 1024, 4096)
	upload := multipartRequest(t, env.routes, env.filesPath(), url.Values{"csrf": {env.csrf}}, "export.txt", "export fixture", env.cookies, nil)
	if upload.Code != http.StatusSeeOther {
		t.Fatalf("upload = %d: %s", upload.Code, upload.Body.String())
	}
	var id appfiles.FileID
	if err := env.db.QueryRow(`SELECT id FROM files WHERE status = 'ready'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	pagePath := "/workspaces/" + env.workspaceID.String() + "/settings/management/features/files"
	downloadPath := env.filesPath() + "/" + id.String() + "/content?export=1"
	page := request(env.routes, http.MethodGet, pagePath, nil, env.cookies, nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "export.txt") || !strings.Contains(page.Body.String(), "export=1") {
		t.Fatalf("export page = %d: %s", page.Code, page.Body.String())
	}
	download := request(env.routes, http.MethodGet, downloadPath, nil, env.cookies, nil)
	if download.Code != http.StatusOK || download.Body.String() != "export fixture" {
		t.Fatalf("export download = %d: %s", download.Code, download.Body.String())
	}
	deniedPage := request(env.routes, http.MethodGet, pagePath, nil, env.viewerCookies, nil)
	deniedDownload := request(env.routes, http.MethodGet, downloadPath, nil, env.viewerCookies, nil)
	if deniedPage.Code != http.StatusForbidden || deniedDownload.Code != http.StatusNotFound || strings.Contains(deniedDownload.Body.String(), "export fixture") {
		t.Fatalf("viewer export page = %d, download = %d", deniedPage.Code, deniedDownload.Code)
	}
	invalid := request(env.routes, http.MethodGet, pagePath+"?page=0", nil, env.cookies, nil)
	if invalid.Code != http.StatusBadRequest {
		t.Fatalf("invalid export page = %d", invalid.Code)
	}
}

func TestFileExportLabelsRetainedVersionsAndStandalone(t *testing.T) {
	env := newFilesTestEnv(t, 1024, 4096)
	upload := multipartRequest(t, env.routes, env.filesPath(), url.Values{"csrf": {env.csrf}}, "same.txt", "first", env.cookies, nil)
	if upload.Code != http.StatusSeeOther {
		t.Fatalf("upload = %d: %s", upload.Code, upload.Body.String())
	}
	var first appfiles.FileID
	if err := env.db.QueryRow(`SELECT id FROM files WHERE original_name = 'same.txt'`).Scan(&first); err != nil {
		t.Fatal(err)
	}
	env.acknowledgeFileUpload(t)
	version := multipartRequest(t, env.routes, env.filesPath()+"/"+first.String()+"/versions", url.Values{"csrf": {env.csrf}}, "same.txt", "second", env.cookies, nil)
	if version.Code != http.StatusSeeOther {
		t.Fatalf("version upload = %d: %s", version.Code, version.Body.String())
	}
	var second appfiles.FileID
	if err := env.db.QueryRow(`SELECT file_id FROM file_version_lineage WHERE root_id = ? AND version_number = 2`, first).Scan(&second); err != nil {
		t.Fatal(err)
	}
	env.acknowledgeFileUpload(t)
	standalone := multipartRequest(t, env.routes, env.filesPath(), url.Values{"csrf": {env.csrf}}, "standalone.txt", "standalone", env.cookies, nil)
	if standalone.Code != http.StatusSeeOther {
		t.Fatalf("standalone upload = %d: %s", standalone.Code, standalone.Body.String())
	}
	var standaloneID appfiles.FileID
	if err := env.db.QueryRow(`SELECT id FROM files WHERE original_name = 'standalone.txt'`).Scan(&standaloneID); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.Exec(`DELETE FROM file_version_lineage WHERE file_id = ?`, standaloneID); err != nil {
		t.Fatal(err)
	}
	page := request(env.routes, http.MethodGet, "/workspaces/"+env.workspaceID.String()+"/settings/management/features/files", nil, env.cookies, nil)
	if page.Code != http.StatusOK {
		t.Fatalf("export page = %d: %s", page.Code, page.Body.String())
	}
	for _, item := range []struct {
		id    appfiles.FileID
		label string
	}{{first, "same.txt — Version 1"}, {second, "same.txt — Version 2"}, {standaloneID, "standalone.txt — Version 1"}} {
		link := `href="` + env.filesPath() + `/` + item.id.String() + `/content?export=1">` + item.label + `</a>`
		if !strings.Contains(page.Body.String(), link) {
			t.Errorf("export missing %q: %s", link, page.Body.String())
		}
	}
}

func TestUXPendingInterruptedFileOperationCanRecover(t *testing.T) {
	env := newFilesTestEnv(t, 1024, 4096)
	call := func(method, path string, body io.Reader) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, body)
		req.Header.Set("X-CSRF-Token", env.csrf)
		for _, cookie := range env.cookies {
			req.AddCookie(cookie)
		}
		response := httptest.NewRecorder()
		env.routes.ServeHTTP(response, req)
		return response
	}
	init := call(http.MethodPost, env.filesPath()+"/operations", strings.NewReader(`{"originalName":"interrupted.txt","size":10,"contentType":"text/plain","operationId":"interrupted-fixture"}`))
	var operation struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(init.Body.Bytes(), &operation); err != nil || init.Code != http.StatusOK || operation.ID == "" {
		t.Fatalf("initiate = %d, decode error %v", init.Code, err)
	}
	path := env.filesPath() + "/" + operation.ID + "/operation"
	body := io.MultiReader(strings.NewReader("short"), iotest.ErrReader(errors.New("synthetic interrupted transfer")))
	interrupted := call(http.MethodPut, path, body)
	if interrupted.Code != http.StatusServiceUnavailable {
		t.Fatalf("interrupted upload = %d", interrupted.Code)
	}
	status := call(http.MethodGet, path, nil)
	if status.Code != http.StatusOK || !strings.Contains(status.Body.String(), `"state":"failed"`) {
		t.Fatalf("interrupted status = %d: %s", status.Code, status.Body.String())
	}
	recovery := call(http.MethodGet, env.filesPath()+"/operations", nil)
	if recovery.Code != http.StatusOK || !strings.Contains(recovery.Body.String(), operation.ID) {
		t.Fatalf("interrupted recovery = %d: %s", recovery.Code, recovery.Body.String())
	}
	ack := call(http.MethodPost, path+"/ack", nil)
	if ack.Code != http.StatusOK {
		t.Fatalf("acknowledge interrupted upload = %d", ack.Code)
	}
	list := request(env.routes, http.MethodGet, env.filesPath(), nil, env.cookies, nil)
	if strings.Contains(list.Body.String(), "interrupted.txt") {
		t.Fatal("interrupted upload appeared as a completed file")
	}
}

func TestUXPendingMissingStoredFileIsNotDownloaded(t *testing.T) {
	env := newFilesTestEnv(t, 1024, 4096)
	upload := multipartRequest(t, env.routes, env.filesPath(), url.Values{"csrf": {env.csrf}}, "missing.txt", "synthetic content", env.cookies, nil)
	if upload.Code != http.StatusSeeOther {
		t.Fatalf("upload = %d", upload.Code)
	}
	var id appfiles.FileID
	if err := env.db.QueryRow(`SELECT id FROM files WHERE status = 'ready'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.Exec(`UPDATE files SET object_key = ? WHERE id = ?`, env.workspaceID.String()+"/missing-synthetic-object", id); err != nil {
		t.Fatal(err)
	}
	path := env.filesPath() + "/" + id.String() + "/content"
	for _, suffix := range []string{"", "?export=1"} {
		response := request(env.routes, http.MethodGet, path+suffix, nil, env.cookies, nil)
		if response.Code != http.StatusNotFound || strings.Contains(response.Body.String(), "synthetic content") || strings.Contains(response.Header().Get("Content-Disposition"), "attachment") {
			t.Errorf("missing stored file %q = %d", suffix, response.Code)
		}
	}
}

func TestUXPendingFileExportSurvivesFeatureRestriction(t *testing.T) {
	env := newFilesTestEnv(t, 1024, 4096)
	upload := multipartRequest(t, env.routes, env.filesPath(), url.Values{"csrf": {env.csrf}}, "recovery.txt", "recoverable fixture", env.cookies, nil)
	if upload.Code != http.StatusSeeOther {
		t.Fatalf("upload = %d", upload.Code)
	}
	var id appfiles.FileID
	if err := env.db.QueryRow(`SELECT id FROM files WHERE status = 'ready'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	var parent int64
	if err := env.db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES ('Synthetic manager', 'now') RETURNING id`).Scan(&parent); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, 'now')`, env.workspaceID, parent); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.Exec(`INSERT INTO managed_feature_restrictions (workspace_id, feature) VALUES (?, 'files')`, env.workspaceID); err != nil {
		t.Fatal(err)
	}
	list := request(env.routes, http.MethodGet, env.filesPath(), nil, env.cookies, nil)
	if list.Code == http.StatusOK {
		t.Fatal("restricted file list remained accessible")
	}
	pagePath := "/workspaces/" + env.workspaceID.String() + "/settings/management/features/files"
	page := request(env.routes, http.MethodGet, pagePath, nil, env.cookies, nil)
	download := request(env.routes, http.MethodGet, env.filesPath()+"/"+id.String()+"/content?export=1", nil, env.cookies, nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "recovery.txt — Version 1") || download.Code != http.StatusOK || download.Body.String() != "recoverable fixture" {
		t.Fatalf("restricted export page = %d, download = %d", page.Code, download.Code)
	}
}

func TestUXPendingNativeCopyPreservesValidatedListQuery(t *testing.T) {
	env := newFilesTestEnv(t, 1024, 4096)
	upload := multipartRequest(t, env.routes, env.filesPath(), url.Values{"csrf": {env.csrf}}, "copy-context.txt", "synthetic", env.cookies, nil)
	if upload.Code != http.StatusSeeOther {
		t.Fatalf("upload = %d", upload.Code)
	}
	var id appfiles.FileID
	if err := env.db.QueryRow(`SELECT id FROM files WHERE status = 'ready'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	query := "?q=copy-context&sort=original_name"
	copyPath := env.filesPath() + "/" + id.String() + "/copy"
	list := request(env.routes, http.MethodGet, env.filesPath()+query, nil, env.cookies, nil)
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), copyPath+"?q=copy-context&amp;sort=original_name") {
		t.Fatalf("filtered list missing copy context: %d", list.Code)
	}
	review := request(env.routes, http.MethodGet, copyPath+query, nil, env.cookies, nil)
	if review.Code != http.StatusOK || !strings.Contains(review.Body.String(), `action="`+copyPath+`?q=copy-context&amp;sort=original_name"`) || !strings.Contains(review.Body.String(), `href="`+env.filesPath()+`?q=copy-context&amp;sort=original_name"`) {
		t.Fatalf("copy review lost context: %d", review.Code)
	}
	pagedQuery := "?page=3&q=copy-context&sort=original_name"
	copied := request(env.routes, http.MethodPost, copyPath+pagedQuery, url.Values{"csrf": {env.csrf}, "operationId": {"copy-context-operation"}}, env.cookies, nil)
	var copiedID appfiles.FileID
	if err := env.db.QueryRow(`SELECT id FROM files WHERE status = 'ready' AND id != ?`, id).Scan(&copiedID); err != nil {
		t.Fatal(err)
	}
	body := copied.Body.String()
	if copied.Code != http.StatusOK || !strings.Contains(body, `href="`+env.filesPath()+`?page=3&amp;q=copy-context&amp;sort=original_name"`) ||
		!strings.Contains(body, `href="`+env.filesPath()+"/"+copiedID.String()+`/content"`) {
		t.Fatalf("copy return = %d %s", copied.Code, body)
	}
	untrusted := request(env.routes, http.MethodPost, copyPath+"?return=https%3A%2F%2Fexample.invalid", url.Values{"csrf": {env.csrf}, "operationId": {"copy-context-second"}}, env.cookies, nil)
	if untrusted.Code != http.StatusOK || !strings.Contains(untrusted.Body.String(), `href="`+env.filesPath()+`"`) || strings.Contains(untrusted.Body.String(), "example.invalid") {
		t.Fatalf("untrusted return = %d %s", untrusted.Code, untrusted.Body.String())
	}
}
