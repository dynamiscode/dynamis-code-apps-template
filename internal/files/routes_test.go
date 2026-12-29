package files

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/usecases/httpadapter"
)

func TestFileRouteBindingsMatchLegacyJSONRoutes(t *testing.T) {
	descriptors, err := (&Service{}).UseCases()
	if err != nil {
		t.Fatal(err)
	}
	byID := make(map[string]*usecases.Descriptor, len(descriptors))
	for _, descriptor := range descriptors {
		byID[descriptor.ID] = descriptor
	}
	type routeKey struct {
		id      string
		surface usecases.Surface
		method  string
		path    string
	}
	want := map[routeKey]int{
		{"files_list", usecases.SurfaceAPI, http.MethodGet, "/api/v1/workspaces/{workspaceId}/files"}:                                                                      http.StatusOK,
		{"files_list", usecases.SurfacePrivateUI, http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/files"}:                                                       http.StatusOK,
		{"files_get", usecases.SurfaceAPI, http.MethodGet, "/api/v1/workspaces/{workspaceId}/files/{fileId}"}:                                                              http.StatusOK,
		{"files_get", usecases.SurfacePrivateUI, http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/files/{fileId}"}:                                               http.StatusOK,
		{"files_create", usecases.SurfaceAPI, http.MethodPost, "/api/v1/workspaces/{workspaceId}/files"}:                                                                   http.StatusCreated,
		{"files_create", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/files"}:                                                    http.StatusOK,
		{"files_upload_content", usecases.SurfaceAPI, http.MethodPut, "/api/v1/workspaces/{workspaceId}/files/{fileId}/content"}:                                           http.StatusOK,
		{"files_content_download", usecases.SurfaceAPI, http.MethodGet, "/api/v1/workspaces/{workspaceId}/files/{fileId}/content"}:                                         http.StatusOK,
		{"files_content_download", usecases.SurfacePrivateUI, http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/files/{fileId}/content"}:                          http.StatusOK,
		{"files_version_download", usecases.SurfacePrivateUI, http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/files/{fileId}/versions/{versionFileId}/content"}: http.StatusOK,
		{"files_upload_initiate", usecases.SurfaceAPI, http.MethodPost, "/api/v1/workspaces/{workspaceId}/files/uploads"}:                                                  http.StatusCreated,
		{"files_upload_complete", usecases.SurfaceAPI, http.MethodPost, "/api/v1/workspaces/{workspaceId}/files/{fileId}/complete"}:                                        http.StatusOK,
		{"files_upload_status_get", usecases.SurfaceAPI, http.MethodGet, "/api/v1/workspaces/{workspaceId}/files/{fileId}/upload"}:                                         http.StatusOK,
		{"files_upload_cancel", usecases.SurfaceAPI, http.MethodDelete, "/api/v1/workspaces/{workspaceId}/files/{fileId}/upload"}:                                          http.StatusAccepted,
		{"files_upload_cancel", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/files/{fileId}/operation/cancel"}:                   http.StatusOK,
		{"files_upload_acknowledge", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/files/{fileId}/operation/acknowledge"}:         http.StatusOK,
		{"files_copy", usecases.SurfaceAPI, http.MethodPost, "/api/v1/workspaces/{workspaceId}/files/{fileId}/copy"}:                                                       http.StatusCreated,
		{"files_copy", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/files/{fileId}/copy"}:                                        http.StatusOK,
		{"files_versions_list", usecases.SurfaceAPI, http.MethodGet, "/api/v1/workspaces/{workspaceId}/files/{fileId}/versions"}:                                           http.StatusOK,
		{"files_versions_list", usecases.SurfacePrivateUI, http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/files/{fileId}/versions"}:                            http.StatusOK,
		{"files_version_upload", usecases.SurfaceAPI, http.MethodPost, "/api/v1/workspaces/{workspaceId}/files/{fileId}/versions"}:                                         http.StatusCreated,
		{"files_version_upload", usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/files/{fileId}/versions"}:                          http.StatusOK,
		{"files_export_get", usecases.SurfacePrivateUI, http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/settings/files/export"}:                                 http.StatusOK,
		{"files_export_download", usecases.SurfacePrivateUI, http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/settings/files/export/{fileId}/download"}:          http.StatusOK,
	}
	got := make(map[routeKey]int)
	for _, descriptor := range descriptors {
		for _, binding := range descriptor.Routes() {
			key := routeKey{descriptor.ID, binding.Surface, binding.Method, binding.Path}
			if _, exists := got[key]; exists {
				t.Fatalf("duplicate route %+v", key)
			}
			got[key] = binding.SuccessStatus
			if binding.DecodeRequest == nil {
				t.Fatalf("%s %s missing decoder", binding.Method, binding.Path)
			}
			if binding.StreamRequest != (binding.Method == http.MethodPost && strings.HasSuffix(binding.Path, "/files") || binding.Method == http.MethodPut && strings.HasSuffix(binding.Path, "/content") || binding.Method == http.MethodPost && strings.HasSuffix(binding.Path, "/versions") && binding.Surface == usecases.SurfacePrivateUI) {
				t.Fatalf("stream flag mismatch for route %+v: %v", key, binding.StreamRequest)
			}
		}
	}
	for key, status := range want {
		if got[key] != status {
			t.Errorf("route %+v status = %d, want %d", key, got[key], status)
		}
		delete(got, key)
	}
	for key := range got {
		t.Errorf("unexpected route %+v", key)
	}
	for _, binding := range byID["files_get"].Routes() {
		if binding.Surface == usecases.SurfaceAPI && binding.ResponseHeaders["Cache-Control"] != "private, no-store" {
			t.Fatalf("getFile Cache-Control = %q", binding.ResponseHeaders["Cache-Control"])
		}
	}
}

func TestFileAPIRouteDecoders(t *testing.T) {
	decoders := make(map[string]func(*http.Request) (json.RawMessage, error))
	for _, descriptor := range mustFileDescriptors(t) {
		for _, binding := range descriptor.Routes() {
			decoders[descriptor.ID+"|"+string(binding.Surface)+"|"+binding.Method+"|"+binding.Path] = binding.DecodeRequest
		}
	}
	decode := func(key string, request *http.Request) (map[string]any, error) {
		t.Helper()
		decoder, ok := decoders[key]
		if !ok {
			t.Fatalf("missing decoder %s", key)
		}
		raw, err := decoder(request)
		if err != nil {
			return nil, err
		}
		var value map[string]any
		if err := json.Unmarshal(raw, &value); err != nil {
			t.Fatal(err)
		}
		return value, nil
	}

	listAPI := "files_list|api|GET|/api/v1/workspaces/{workspaceId}/files"
	value, err := decode(listAPI, httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/1/files?export=1&page=2&limit=10", nil))
	if err != nil || value["export"] != true || value["page"] != float64(2) || value["limit"] != float64(10) {
		t.Fatalf("api list decode = %+v, err = %v", value, err)
	}
	for _, target := range []string{
		"/api/v1/workspaces/1/files?q=x",
		"/api/v1/workspaces/1/files?page=2",
		"/api/v1/workspaces/1/files?export=0",
		"/api/v1/workspaces/1/files?export=2",
		"/api/v1/workspaces/1/files?limit=0",
		"/api/v1/workspaces/1/files?limit=101",
		"/api/v1/workspaces/1/files?export=1&page=0",
		"/api/v1/workspaces/1/files?export=1&export=1",
	} {
		if _, err := decode(listAPI, httptest.NewRequest(http.MethodGet, target, nil)); err == nil {
			t.Errorf("api list accepted invalid query %s", target)
		}
	}

	create := func(body string) *http.Request {
		request := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/1/files/uploads", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		return request
	}
	if value, err := decode("files_upload_initiate|api|POST|/api/v1/workspaces/{workspaceId}/files/uploads", create(`{"originalName":"a.txt","size":1,"operationId":"op"}`)); err != nil || value["originalName"] != "a.txt" {
		t.Fatalf("initiate decode = %+v, err = %v", value, err)
	}
	if _, err := decode("files_upload_initiate|api|POST|/api/v1/workspaces/{workspaceId}/files/uploads", create(`{"originalName":"a.txt","size":1,"extra":true}`)); err == nil {
		t.Fatal("initiate accepted unknown field")
	}
	if _, err := decode("files_upload_initiate|api|POST|/api/v1/workspaces/{workspaceId}/files/uploads", httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/1/files/uploads", strings.NewReader(`{"originalName":"a.txt","size":1}`))); err == nil {
		t.Fatal("initiate accepted missing content type")
	}
	queryRequest := create(`{"originalName":"a.txt","size":1}`)
	queryRequest.URL.RawQuery = "x=1"
	if _, err := decode("files_upload_initiate|api|POST|/api/v1/workspaces/{workspaceId}/files/uploads", queryRequest); err == nil {
		t.Fatal("initiate accepted query")
	}

	pathRequest := func(method, target, fileID string) *http.Request {
		request := httptest.NewRequest(method, target, nil)
		request.SetPathValue("fileId", fileID)
		return request
	}
	value, err = decode("files_get|api|GET|/api/v1/workspaces/{workspaceId}/files/{fileId}", pathRequest(http.MethodGet, "/api/v1/workspaces/1/files/abc", "abc"))
	if err != nil || value["fileId"] != "abc" {
		t.Fatalf("get decode = %+v, err = %v", value, err)
	}
	if _, err := decode("files_get|api|GET|/api/v1/workspaces/{workspaceId}/files/{fileId}", func() *http.Request {
		request := pathRequest(http.MethodGet, "/api/v1/workspaces/1/files/abc?x=1", "abc")
		return request
	}()); err == nil {
		t.Fatal("get accepted query")
	}

	_, err = decodeUIReadFileID(pathRequest(http.MethodGet, "/", "1"))
	if status, code, _ := httpadapter.ClassifyError(err); status != http.StatusNotFound || code != "file-not-found" {
		t.Fatalf("invalid file link returned %d %s, want 404 file-not-found", status, code)
	}

	copyRequest := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/1/files/abc/copy", strings.NewReader(`{"operationId":"copy-op"}`))
	copyRequest.Header.Set("Content-Type", "application/json")
	copyRequest.SetPathValue("fileId", "abc")
	value, err = decode("files_copy|api|POST|/api/v1/workspaces/{workspaceId}/files/{fileId}/copy", copyRequest)
	if err != nil || value["fileId"] != "abc" || value["operationId"] != "copy-op" {
		t.Fatalf("copy decode = %+v, err = %v", value, err)
	}
	uiCopy := httptest.NewRequest(http.MethodPost, "/_internal/ui/v1/workspaces/1/files/abc/copy", strings.NewReader(`{"operationId":"copy-op","ignored":1}`))
	uiCopy.SetPathValue("fileId", "abc")
	value, err = decode("files_copy|private_ui|POST|/_internal/ui/v1/workspaces/{workspaceId}/files/{fileId}/copy", uiCopy)
	if err != nil || value["fileId"] != "abc" || value["operationId"] != "copy-op" {
		t.Fatalf("ui copy decode = %+v, err = %v", value, err)
	}

	versionRequest := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/1/files/abc/versions", strings.NewReader(`{"originalName":"a.txt","size":2,"operationId":"v-op"}`))
	versionRequest.Header.Set("Content-Type", "application/json")
	versionRequest.SetPathValue("fileId", "abc")
	value, err = decode("files_version_upload|api|POST|/api/v1/workspaces/{workspaceId}/files/{fileId}/versions", versionRequest)
	if err != nil || value["fileId"] != "abc" || value["originalName"] != "a.txt" {
		t.Fatalf("version upload decode = %+v, err = %v", value, err)
	}

	value, err = decode("files_list|private_ui|GET|/_internal/ui/v1/workspaces/{workspaceId}/files", httptest.NewRequest(http.MethodGet, "/_internal/ui/v1/workspaces/1/files?q=notes&sort=-size", nil))
	if err != nil || value["query"] != "q=notes&sort=-size" {
		t.Fatalf("ui list decode = %+v, err = %v", value, err)
	}
	value, err = decode("files_export_get|private_ui|GET|/_internal/ui/v1/workspaces/{workspaceId}/settings/files/export", httptest.NewRequest(http.MethodGet, "/_internal/ui/v1/workspaces/1/settings/files/export?page=2", nil))
	if err != nil || value["page"] != float64(2) {
		t.Fatalf("ui export decode = %+v, err = %v", value, err)
	}
	if _, err := decode("files_export_get|private_ui|GET|/_internal/ui/v1/workspaces/{workspaceId}/settings/files/export", httptest.NewRequest(http.MethodGet, "/_internal/ui/v1/workspaces/1/settings/files/export?page=0", nil)); err == nil {
		t.Fatal("ui export accepted page 0")
	}
	value, err = decode("files_upload_cancel|private_ui|POST|/_internal/ui/v1/workspaces/{workspaceId}/files/{fileId}/operation/cancel", pathRequest(http.MethodPost, "/_internal/ui/v1/workspaces/1/files/abc/operation/cancel", "abc"))
	if err != nil || value["fileId"] != "abc" {
		t.Fatalf("ui cancel decode = %+v, err = %v", value, err)
	}
}

func TestFileAPIRouteResponsesMatchLegacyShape(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "file-routes@example.com", Password: "long-enough-password", WorkspaceName: "File Routes",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, completionStore{ObjectStore: store}, 1024, 4096, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, "files:create")
	if err != nil {
		t.Fatal(err)
	}
	descriptors, err := service.UseCases()
	if err != nil {
		t.Fatal(err)
	}
	registry := usecases.NewRegistry()
	for _, descriptor := range descriptors {
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
	}
	kernel, err := usecases.NewKernel(registry, auth)
	if err != nil {
		t.Fatal(err)
	}
	execute := func(id string, surface usecases.Surface, kind usecases.PrincipalKind, input any) map[string]any {
		t.Helper()
		raw, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		response, err := kernel.Execute(ctx, usecases.Request{
			UseCase: id, Surface: surface, PrincipalKind: kind,
			Actor: actor, WorkspaceID: owner.WorkspaceID, Input: raw, RequestID: "route-" + id,
		})
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		encoded, err := json.Marshal(response.Data)
		if err != nil {
			t.Fatal(err)
		}
		var value map[string]any
		if err := json.Unmarshal(encoded, &value); err != nil {
			t.Fatal(err)
		}
		return value
	}

	initiated := execute("files_upload_initiate", usecases.SurfaceAPI, usecases.PrincipalAPIToken, map[string]any{
		"originalName": "route.txt", "size": 5, "contentType": "text/plain", "operationId": "route-initiate",
	})
	fileID, _ := initiated["id"].(string)
	if initiated["originalName"] != "route.txt" || initiated["status"] != string(Pending) {
		t.Fatalf("initiate api response = %+v", initiated)
	}
	prefix := "/api/v1/workspaces/" + owner.WorkspaceID.String() + "/files/" + fileID
	if initiated["statusUrl"] != prefix+"/upload" || initiated["uploadUrl"] != prefix+"/content" || initiated["completeUrl"] != prefix+"/complete" {
		t.Fatalf("initiate urls = %+v", initiated)
	}
	status := execute("files_upload_status_get", usecases.SurfaceAPI, usecases.PrincipalAPIToken, map[string]any{"fileId": fileID})
	if status["state"] != "pending" || status["cleanupPending"] != false {
		t.Fatalf("status api response = %+v", status)
	}
	fileIDValue, err := ParseFileID(fileID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.PutContent(ctx, actor, owner.WorkspaceID, fileIDValue, strings.NewReader("hello"), identity.AuditContext{RequestID: "route-content"}); err != nil {
		t.Fatal(err)
	}
	completed := execute("files_upload_complete", usecases.SurfaceAPI, usecases.PrincipalAPIToken, map[string]any{"fileId": fileID})
	if completed["status"] != string(Ready) || completed["originalName"] != "route.txt" {
		t.Fatalf("complete api response = %+v", completed)
	}
	if _, ok := completed["statusUrl"]; ok {
		t.Fatalf("complete api response must not include upload urls: %+v", completed)
	}
	got := execute("files_get", usecases.SurfaceAPI, usecases.PrincipalAPIToken, map[string]any{"fileId": fileID})
	if got["originalName"] != "route.txt" || got["downloadUrl"] != prefix+"/content" || got["workspaceId"] != owner.WorkspaceID.String() {
		t.Fatalf("get api response = %+v", got)
	}
	filesList := execute("files_list", usecases.SurfaceAPI, usecases.PrincipalAPIToken, map[string]any{"limit": 50})
	if filesList["files"] == nil || filesList["total"] != nil || filesList["page"] != nil {
		t.Fatalf("list api response = %+v", filesList)
	}
	exported := execute("files_list", usecases.SurfaceAPI, usecases.PrincipalAPIToken, map[string]any{"limit": 50, "export": true, "page": 1})
	if exported["files"] == nil || exported["page"] != float64(1) || exported["total"] == nil {
		t.Fatalf("export list api response = %+v", exported)
	}

	copied := execute("files_copy", usecases.SurfaceAPI, usecases.PrincipalAPIToken, map[string]any{"fileId": fileID, "operationId": "route-copy"})
	if copied["status"] != string(Ready) || copied["originalName"] != "route.txt" || copied["downloadUrl"] == nil {
		t.Fatalf("copy api response = %+v", copied)
	}
	versions := execute("files_versions_list", usecases.SurfaceAPI, usecases.PrincipalAPIToken, map[string]any{"fileId": fileID})
	versionItems, ok := versions["versions"].([]any)
	if !ok || len(versionItems) != 1 {
		t.Fatalf("versions api response = %+v", versions)
	}
	versionItem, ok := versionItems[0].(map[string]any)
	if !ok || versionItem["originalName"] != "route.txt" || versionItem["versionNumber"] != float64(1) {
		t.Fatalf("versions api item = %+v", versionItem)
	}
	versionUpload := execute("files_version_upload", usecases.SurfaceAPI, usecases.PrincipalAPIToken, map[string]any{
		"fileId": fileID, "originalName": "route.txt", "size": 5, "contentType": "text/plain", "operationId": "route-version",
	})
	if versionUpload["status"] != string(Pending) || versionUpload["statusUrl"] == nil || versionUpload["completeUrl"] == nil {
		t.Fatalf("version upload api response = %+v", versionUpload)
	}

	uiDetail := execute("files_get", usecases.SurfacePrivateUI, usecases.PrincipalUser, map[string]any{"fileId": fileID})
	if uiDetail["workspaceId"] != float64(owner.WorkspaceID) || uiDetail["fileId"] != fileID || uiDetail["name"] != "route.txt" || uiDetail["mime"] != "text/plain" {
		t.Fatalf("ui detail response = %+v", uiDetail)
	}
	uiCopy := execute("files_copy", usecases.SurfacePrivateUI, usecases.PrincipalUser, map[string]any{"fileId": fileID, "operationId": "route-ui-copy"})
	if uiCopy["status"] != "ready" || uiCopy["name"] != "route.txt" || uiCopy["id"] == nil {
		t.Fatalf("ui copy response = %+v", uiCopy)
	}
	pending := execute("files_upload_initiate", usecases.SurfaceAPI, usecases.PrincipalAPIToken, map[string]any{
		"originalName": "cancel.txt", "size": 4, "contentType": "text/plain", "operationId": "route-cancel",
	})
	cancelRequest := map[string]any{"fileId": pending["id"]}
	uiCancel := execute("files_upload_cancel", usecases.SurfacePrivateUI, usecases.PrincipalUser, cancelRequest)
	if uiCancel["ok"] != true {
		t.Fatalf("ui cancel response = %+v", uiCancel)
	}
	browserFile, err := service.UploadBrowser(ctx, actor, owner.WorkspaceID, "browser.txt", strings.NewReader("hi"), "route-browser", 0, identity.AuditContext{RequestID: "route-browser"})
	if err != nil {
		t.Fatal(err)
	}
	uiAcknowledge := execute("files_upload_acknowledge", usecases.SurfacePrivateUI, usecases.PrincipalUser, map[string]any{"fileId": browserFile.ID.String()})
	if uiAcknowledge["ok"] != true {
		t.Fatalf("ui acknowledge response = %+v", uiAcknowledge)
	}
	uiExport := execute("files_export_get", usecases.SurfacePrivateUI, usecases.PrincipalUser, map[string]any{"page": 1})
	if uiExport["page"] != float64(1) || uiExport["files"] == nil {
		t.Fatalf("ui export response = %+v", uiExport)
	}
}

func mustFileDescriptors(t *testing.T) []*usecases.Descriptor {
	t.Helper()
	descriptors, err := (&Service{}).UseCases()
	if err != nil {
		t.Fatal(err)
	}
	return descriptors
}

func TestFileTransferRouteDecoders(t *testing.T) {
	decoders := make(map[string]func(*http.Request) (json.RawMessage, error))
	for _, descriptor := range mustFileDescriptors(t) {
		for _, binding := range descriptor.Routes() {
			decoders[descriptor.ID+"|"+string(binding.Surface)+"|"+binding.Method+"|"+binding.Path] = binding.DecodeRequest
		}
	}
	download := "files_content_download|api|GET|/api/v1/workspaces/{workspaceId}/files/{fileId}/content"
	request := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/1/files/abc/content?export=1", nil)
	request.SetPathValue("fileId", "abc")
	raw, err := decoders[download](request)
	if err != nil {
		t.Fatal(err)
	}
	var input fileContentDownloadInput
	if err := json.Unmarshal(raw, &input); err != nil || input.FileID != "abc" || !input.Export || input.Preview {
		t.Fatalf("download decode = %+v, err = %v", input, err)
	}
	for _, target := range []string{
		"/api/v1/workspaces/1/files/abc/content?export=0",
		"/api/v1/workspaces/1/files/abc/content?export=1&preview=1",
		"/api/v1/workspaces/1/files/abc/content?other=1",
	} {
		request := httptest.NewRequest(http.MethodGet, target, nil)
		request.SetPathValue("fileId", "abc")
		if _, err := decoders[download](request); err == nil {
			t.Errorf("download accepted invalid query %s", target)
		}
	}
	uiDownload := "files_content_download|private_ui|GET|/_internal/ui/v1/workspaces/{workspaceId}/files/{fileId}/content"
	request = httptest.NewRequest(http.MethodGet, "/_internal/ui/v1/workspaces/1/files/abc/content?preview=1", nil)
	request.SetPathValue("fileId", "abc")
	raw, err = decoders[uiDownload](request)
	if err != nil {
		t.Fatal(err)
	}
	input = fileContentDownloadInput{}
	if err := json.Unmarshal(raw, &input); err != nil || input.FileID != "abc" || !input.Preview {
		t.Fatalf("ui download decode = %+v, err = %v", input, err)
	}
}

func TestPrivateUIFileTransferRoutes(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "file-ui-routes@example.com", Password: "long-enough-password", WorkspaceName: "File UI Routes",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	store, err := newLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	service := NewService(db, config.SQLite, auth, store, 4096, 8192, 0, "")
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, "files:create")
	if err != nil {
		t.Fatal(err)
	}
	descriptors, err := service.UseCases()
	if err != nil {
		t.Fatal(err)
	}
	registry := usecases.NewRegistry()
	for _, descriptor := range descriptors {
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
	}
	kernel, err := usecases.NewKernel(registry, auth)
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := httpadapter.New(registry, kernel, usecases.SurfacePrivateUI, usecases.Exposure{},
		func(*http.Request) (httpadapter.Authentication, error) {
			return httpadapter.Authentication{
				Actor: actor, WorkspaceID: owner.WorkspaceID,
				PrincipalKind: usecases.PrincipalUser, RequestID: "ui-file-route",
			}, nil
		},
		httpadapter.WithResponseTransform(func(response usecases.Response) any { return response.Data }),
	)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	if err := adapter.Register(mux); err != nil {
		t.Fatal(err)
	}
	base := "/_internal/ui/v1/workspaces/" + owner.WorkspaceID.String() + "/files"
	upload := func(target, operationID, filename, content string) *httptest.ResponseRecorder {
		t.Helper()
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		if err := form.WriteField("operationId", operationID); err != nil {
			t.Fatal(err)
		}
		part, err := form.CreateFormFile("file", filename)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
		if err := form.Close(); err != nil {
			t.Fatal(err)
		}
		request := httptest.NewRequest(http.MethodPost, target, &body)
		request.Header.Set("Content-Type", form.FormDataContentType())
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		return response
	}

	created := upload(base, "ui-create", "report.txt", "hello")
	if created.Code != http.StatusOK {
		t.Fatalf("ui create = %d, %s", created.Code, created.Body.String())
	}
	var createdView fileUIUploadResultView
	if err := json.Unmarshal(created.Body.Bytes(), &createdView); err != nil || createdView.Status != "ready" || createdView.Name != "report.txt" {
		t.Fatalf("ui create body = %s, %v", created.Body.String(), err)
	}
	fileID := createdView.ID
	download := httptest.NewRecorder()
	mux.ServeHTTP(download, httptest.NewRequest(http.MethodGet, base+"/"+fileID+"/content", nil))
	if download.Code != http.StatusOK || download.Body.String() != "hello" ||
		download.Header().Get("Cache-Control") != "private, no-store" ||
		!strings.Contains(download.Header().Get("Content-Disposition"), "attachment") ||
		download.Header().Get("Content-Length") != "5" {
		t.Fatalf("ui download = %d, headers %v, body %q", download.Code, download.Header(), download.Body.String())
	}

	acknowledge := httptest.NewRecorder()
	mux.ServeHTTP(acknowledge, httptest.NewRequest(http.MethodPost, base+"/"+fileID+"/operation/acknowledge", nil))
	if acknowledge.Code != http.StatusOK {
		t.Fatalf("ui acknowledge = %d, %s", acknowledge.Code, acknowledge.Body.String())
	}
	version := upload(base+"/"+fileID+"/versions", "ui-version", "report.txt", "later")
	if version.Code != http.StatusOK {
		t.Fatalf("ui version upload = %d, %s", version.Code, version.Body.String())
	}
	var versionView fileUIUploadResultView
	if err := json.Unmarshal(version.Body.Bytes(), &versionView); err != nil || versionView.Status != "ready" {
		t.Fatalf("ui version body = %s, %v", version.Body.String(), err)
	}
	history := httptest.NewRecorder()
	mux.ServeHTTP(history, httptest.NewRequest(http.MethodGet, base+"/"+fileID+"/versions", nil))
	var screen struct {
		FileID      string        `json:"fileId"`
		CanUpload   bool          `json:"canUpload"`
		OperationID string        `json:"operationId"`
		Versions    []FileVersion `json:"versions"`
	}
	if err := json.Unmarshal(history.Body.Bytes(), &screen); err != nil || history.Code != http.StatusOK ||
		screen.FileID != fileID || !screen.CanUpload || screen.OperationID == "" || len(screen.Versions) != 2 ||
		screen.Versions[0].OriginalName != "report.txt" || screen.Versions[0].VersionNumber != 2 {
		t.Fatalf("invalid private version history: status=%d err=%v", history.Code, err)
	}
	versionDownload := httptest.NewRecorder()
	mux.ServeHTTP(versionDownload, httptest.NewRequest(http.MethodGet, base+"/"+fileID+"/versions/"+versionView.ID+"/content", nil))
	if versionDownload.Code != http.StatusOK || versionDownload.Body.String() != "later" {
		t.Fatalf("ui version download = %d, %s", versionDownload.Code, versionDownload.Body.String())
	}

	exportDownload := httptest.NewRecorder()
	mux.ServeHTTP(exportDownload, httptest.NewRequest(http.MethodGet,
		"/_internal/ui/v1/workspaces/"+owner.WorkspaceID.String()+"/settings/files/export/"+fileID+"/download", nil))
	if exportDownload.Code != http.StatusOK || exportDownload.Body.String() != "hello" {
		t.Fatalf("ui export download = %d, %s", exportDownload.Code, exportDownload.Body.String())
	}

	missing := httptest.NewRecorder()
	mux.ServeHTTP(missing, httptest.NewRequest(http.MethodGet, base+"/"+FileID(999).String()+"/content", nil))
	if missing.Code != http.StatusNotFound {
		t.Fatalf("ui missing download = %d, %s", missing.Code, missing.Body.String())
	}
	invalidUpload := upload(base, "ui-invalid", "", "ignored")
	if invalidUpload.Code != http.StatusUnprocessableEntity {
		t.Fatalf("ui empty file name = %d, %s", invalidUpload.Code, invalidUpload.Body.String())
	}
}
