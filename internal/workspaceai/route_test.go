package workspaceai

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/aiproviders"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/usecases/httpadapter"
)

type privateUIRouteExpectation struct {
	id     string
	method string
	path   string
	status int
}

func assertWorkspaceAIRoutes(t *testing.T, descriptors []*usecases.Descriptor, expected []privateUIRouteExpectation) {
	t.Helper()
	byID := make(map[string]*usecases.Descriptor, len(descriptors))
	for _, descriptor := range descriptors {
		byID[descriptor.ID] = descriptor
	}
	for _, want := range expected {
		descriptor, ok := byID[want.id]
		if !ok {
			t.Fatalf("missing workspace AI descriptor %s", want.id)
		}
		routes := descriptor.Routes()
		if len(routes) != 1 {
			t.Fatalf("%s private UI routes = %+v, want exactly one", want.id, routes)
		}
		route := routes[0]
		if route.Surface != usecases.SurfacePrivateUI || route.Method != want.method || route.Path != want.path || route.SuccessStatus != want.status {
			t.Fatalf("%s route = %+v, want %s %s status %d", want.id, route, want.method, want.path, want.status)
		}
	}
	if len(descriptors) != len(expected) {
		t.Fatalf("workspace AI descriptors = %d, want %d", len(descriptors), len(expected))
	}
}

func TestWorkspaceAIRouteBindingsExposePrivateUIExpectations(t *testing.T) {
	f := newSQLiteFixture(t, true)
	settings, err := f.service.UseCases()
	if err != nil {
		t.Fatal(err)
	}
	providers := &fakeProviders{}
	catalog := &fakeCatalog{}
	management, err := f.service.ManagementUseCases(providers, catalog)
	if err != nil {
		t.Fatal(err)
	}
	prefix := "/_internal/ui/v1/workspaces/{workspaceId}/settings/ai"
	assertWorkspaceAIRoutes(t, settings, []privateUIRouteExpectation{
		{"workspace_ai_provider_privacy_list_v1", http.MethodGet, prefix + "/provider-privacy", http.StatusOK},
		{"workspace_ai_provider_privacy_save_v1", http.MethodPost, prefix + "/provider-privacy", http.StatusOK},
		{"workspace_ai_settings_get_v1", http.MethodGet, prefix, http.StatusOK},
		{"workspace_ai_settings_update_v1", http.MethodPatch, prefix, http.StatusOK},
		{"workspace_ai_enable_v1", http.MethodPost, prefix + "/enable", http.StatusOK},
		{"workspace_ai_disable_v1", http.MethodPost, prefix + "/disable", http.StatusOK},
		{"workspace_ai_skills_get_v1", http.MethodGet, prefix + "/skills", http.StatusOK},
		{"workspace_ai_skills_update_v1", http.MethodPatch, prefix + "/skills", http.StatusOK},
		{"workspace_ai_exceptions_get_v1", http.MethodGet, prefix + "/exceptions", http.StatusOK},
		{"workspace_ai_exceptions_update_v1", http.MethodPatch, prefix + "/exceptions", http.StatusOK},
		{"workspace_ai_models_list_v1", http.MethodGet, prefix + "/models", http.StatusOK},
		{"workspace_ai_model_default_set_v1", http.MethodPost, prefix + "/models/default", http.StatusOK},
		{"workspace_ai_model_enabled_set_v1", http.MethodPost, prefix + "/models/enabled", http.StatusOK},
		{"workspace_ai_model_delete_v1", http.MethodPost, prefix + "/models/delete", http.StatusOK},
	})
	assertWorkspaceAIRoutes(t, management, []privateUIRouteExpectation{
		{"workspace_ai_providers_list_v1", http.MethodGet, prefix + "/providers", http.StatusOK},
		{"workspace_ai_provider_save_v1", http.MethodPost, prefix + "/providers", http.StatusOK},
		{"workspace_ai_provider_delete_v1", http.MethodPost, prefix + "/providers/{connectionId}/delete", http.StatusOK},
		{"workspace_ai_catalog_get_v1", http.MethodGet, prefix + "/catalog", http.StatusOK},
		{"operator_ai_catalog_action_v1", http.MethodPost, "/_internal/ui/v1/internal/ai/catalog/{action}", http.StatusOK},
	})
}

func TestWorkspaceAIRouteDecodersMatchLegacyShapes(t *testing.T) {
	deleteRequest := httptest.NewRequest(http.MethodPost, "/providers/42/delete", strings.NewReader(`{"confirmed":true}`))
	deleteRequest.SetPathValue("connectionId", "42")
	raw, err := providerDeleteRouteInput(deleteRequest)
	if err != nil {
		t.Fatal(err)
	}
	var deleted deleteProviderUseCaseInput
	if err := json.Unmarshal(raw, &deleted); err != nil {
		t.Fatal(err)
	}
	if deleted.ConnectionID != 42 || !deleted.Confirmed {
		t.Fatalf("delete decoder = %+v, raw %s", deleted, raw)
	}
	badDelete := httptest.NewRequest(http.MethodPost, "/providers/bad/delete", nil)
	badDelete.SetPathValue("connectionId", "bad")
	if _, err := providerDeleteRouteInput(badDelete); err == nil {
		t.Fatal("invalid connectionId should fail decoding")
	}

	catalogRequest := httptest.NewRequest(http.MethodGet,
		"/catalog?provider=openai&q=gpt&lifecycle=ga&tools=true&vision=1&reasoning=yes&streaming=TRUE&structuredOutput=0&minContext=128000&sort=price&offset=5&limit=10", nil)
	raw, err = catalogQueryRouteInput(catalogRequest)
	if err != nil {
		t.Fatal(err)
	}
	var query catalogQueryUseCaseInput
	if err := json.Unmarshal(raw, &query); err != nil {
		t.Fatal(err)
	}
	want := catalogQueryUseCaseInput{
		Provider: "openai", Q: "gpt", Lifecycle: "ga", Tools: true, Vision: true, Reasoning: true,
		Streaming: true, StructuredOutput: false, MinContext: 128000, Sort: "price", Offset: 5, Limit: 10,
	}
	if query != want {
		t.Fatalf("catalog decoder = %+v, want %+v", query, want)
	}

	operatorRequest := httptest.NewRequest(http.MethodPost, "/internal/ai/catalog/rollback", strings.NewReader(`{"snapshotId":7,"action":"sync"}`))
	operatorRequest.SetPathValue("action", "rollback")
	raw, err = operatorCatalogRouteInput(operatorRequest)
	if err != nil {
		t.Fatal(err)
	}
	var operator map[string]any
	if err := json.Unmarshal(raw, &operator); err != nil {
		t.Fatal(err)
	}
	if operator["action"] != "rollback" || operator["snapshotId"] != float64(7) {
		t.Fatalf("operator decoder = %v", operator)
	}
	syncRequest := httptest.NewRequest(http.MethodPost, "/internal/ai/catalog/sync", nil)
	syncRequest.SetPathValue("action", "sync")
	raw, err = operatorCatalogRouteInput(syncRequest)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(raw, []byte(`"action":"sync"`)) {
		t.Fatalf("sync operator decoder = %s", raw)
	}
}

func mountWorkspaceAIRoutes(t *testing.T, registry *usecases.Registry, kernel *usecases.Kernel, actor identity.Principal, workspaceID identity.WorkspaceID) *http.ServeMux {
	t.Helper()
	authenticate := func(r *http.Request) (httpadapter.Authentication, error) {
		if strings.Contains(r.URL.Path, "/internal/ai/catalog/") {
			return httpadapter.Authentication{PrincipalKind: usecases.PrincipalPrivateUIService, RequestID: "workspace-ai-route"}, nil
		}
		return httpadapter.Authentication{
			Actor: actor, WorkspaceID: workspaceID, PrincipalKind: usecases.PrincipalUser,
			RequestID: "workspace-ai-route",
		}, nil
	}
	adapter, err := httpadapter.New(registry, kernel, usecases.SurfacePrivateUI, usecases.Exposure{}, authenticate,
		httpadapter.WithResponseTransform(func(response usecases.Response) any { return response.Data }))
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	if err := adapter.Register(mux); err != nil {
		t.Fatal(err)
	}
	return mux
}

func TestWorkspaceAIPrivateUIRoutesReturnRawMaskedData(t *testing.T) {
	f := newSQLiteFixture(t, true)
	descriptors, err := f.service.UseCases()
	if err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(f.db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	registry, kernel := newWorkspaceAIKernel(t, descriptors, auth)
	mux := mountWorkspaceAIRoutes(t, registry, kernel, f.owner, f.boot.WorkspaceID)
	base := fmt.Sprintf("/_internal/ui/v1/workspaces/%d/settings/ai", f.boot.WorkspaceID)
	do := func(method, path, body string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		return response
	}

	get := do(http.MethodGet, base, "")
	if get.Code != http.StatusOK {
		t.Fatalf("get settings status = %d, body = %s", get.Code, get.Body.String())
	}
	var initial map[string]any
	if err := json.Unmarshal(get.Body.Bytes(), &initial); err != nil {
		t.Fatal(err)
	}
	if _, wrapped := initial["data"]; wrapped {
		t.Fatalf("settings response returned registry envelope: %s", get.Body.String())
	}
	if initial["apiKeySet"] != false {
		t.Fatalf("initial masked settings = %v", initial)
	}

	updateBody := `{
		"revision": 0, "provider": "openai", "model": "gpt-one",
		"models": [{"provider": "openai", "model": "gpt-one", "maxInputTokens": 128000,
			"inputPriceMicrosPerMillion": 1000, "outputPriceMicrosPerMillion": 1000}],
		"workspaceMonthlyBudgetCents": 5000, "userMonthlyBudgetCents": 1000,
		"apiKey": "sk-route-secret"
	}`
	updated := do(http.MethodPatch, base, updateBody)
	if updated.Code != http.StatusOK {
		t.Fatalf("update settings status = %d, body = %s", updated.Code, updated.Body.String())
	}
	if strings.Contains(updated.Body.String(), "sk-route-secret") {
		t.Fatalf("settings route leaked API key: %s", updated.Body.String())
	}
	var masked map[string]any
	if err := json.Unmarshal(updated.Body.Bytes(), &masked); err != nil {
		t.Fatal(err)
	}
	if _, wrapped := masked["data"]; wrapped {
		t.Fatalf("update response returned registry envelope: %s", updated.Body.String())
	}
	if masked["apiKeySet"] != true {
		t.Fatalf("masked update response = %v", masked)
	}
}

func TestWorkspaceAIManagementPrivateUIRoutes(t *testing.T) {
	f := newSQLiteFixture(t, true)
	providers := &fakeProviders{connections: []aiproviders.Connection{{
		ID: 1, Provider: "openai", Status: aiproviders.StatusValidated,
		AvailableModels: []string{"gpt-one"}, ModelsEnumerated: true,
	}}}
	catalog := &fakeCatalog{}
	descriptors, err := f.service.ManagementUseCases(providers, catalog)
	if err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(f.db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	registry, kernel := newWorkspaceAIKernel(t, descriptors, auth)
	mux := mountWorkspaceAIRoutes(t, registry, kernel, f.owner, f.boot.WorkspaceID)
	prefix := fmt.Sprintf("/_internal/ui/v1/workspaces/%d/settings/ai", f.boot.WorkspaceID)
	do := func(method, path, body string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, path, strings.NewReader(body))
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, request)
		return response
	}

	list := do(http.MethodGet, prefix+"/providers", "")
	if list.Code != http.StatusOK || strings.Contains(list.Body.String(), `"data"`) {
		t.Fatalf("providers list = %d %s", list.Code, list.Body.String())
	}

	saved := do(http.MethodPost, prefix+"/providers", `{"provider":"openai","name":"Primary","apiKey":"sk-provider-secret"}`)
	if saved.Code != http.StatusOK {
		t.Fatalf("provider save = %d %s", saved.Code, saved.Body.String())
	}
	if providers.lastSave.APIKey != "sk-provider-secret" || strings.Contains(saved.Body.String(), "sk-provider-secret") {
		t.Fatalf("provider save input=%+v body=%s", providers.lastSave, saved.Body.String())
	}
	var savedBody map[string]any
	if err := json.Unmarshal(saved.Body.Bytes(), &savedBody); err != nil {
		t.Fatal(err)
	}
	if _, wrapped := savedBody["data"]; wrapped {
		t.Fatalf("provider save returned registry envelope: %s", saved.Body.String())
	}
	savedConnection, ok := savedBody["saved"].(map[string]any)
	if !ok || savedConnection["apiKeySet"] != true {
		t.Fatalf("provider saved payload = %v", savedBody)
	}

	deleted := do(http.MethodPost, prefix+"/providers/42/delete", `{"confirmed":true}`)
	if deleted.Code != http.StatusOK {
		t.Fatalf("provider delete = %d %s", deleted.Code, deleted.Body.String())
	}
	if providers.lastDelete != 42 {
		t.Fatalf("deleted connection = %d", providers.lastDelete)
	}

	catalogResponse := do(http.MethodGet, prefix+"/catalog?provider=openai&q=gpt&tools=true&limit=10&offset=2&minContext=1000", "")
	if catalogResponse.Code != http.StatusOK {
		t.Fatalf("catalog get = %d %s", catalogResponse.Code, catalogResponse.Body.String())
	}
	if catalog.query.Provider != "openai" || catalog.query.Q != "gpt" || !catalog.query.Tools ||
		catalog.query.Limit != 10 || catalog.query.Offset != 2 || catalog.query.MinContext != 1000 {
		t.Fatalf("catalog query = %+v", catalog.query)
	}

	sync := do(http.MethodPost, "/_internal/ui/v1/internal/ai/catalog/sync", "")
	if sync.Code != http.StatusOK || !catalog.syncCalled {
		t.Fatalf("operator sync = %d called=%v body=%s", sync.Code, catalog.syncCalled, sync.Body.String())
	}
	rollback := do(http.MethodPost, "/_internal/ui/v1/internal/ai/catalog/rollback", `{"snapshotId":3}`)
	if rollback.Code != http.StatusOK || catalog.pinID != 3 {
		t.Fatalf("operator rollback = %d pin=%d body=%s", rollback.Code, catalog.pinID, rollback.Body.String())
	}
}
