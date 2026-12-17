package clients

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/usecases/contractgen"
	"example.com/dynamis-code/apps-template/internal/usecases/httpadapter"
)

type routeKey struct {
	surface usecases.Surface
	method  string
	path    string
}

func clientRouteRegistry(t *testing.T, service *Service) *usecases.Registry {
	t.Helper()
	registry := usecases.NewRegistry()
	descriptors, err := service.UseCases()
	if err != nil {
		t.Fatal(err)
	}
	batches, err := BatchUseCases(descriptors)
	if err != nil {
		t.Fatal(err)
	}
	for _, descriptor := range append(descriptors, batches...) {
		if err := registry.Register(descriptor); err != nil {
			t.Fatalf("register %s: %v", descriptor.ID, err)
		}
	}
	if err := registry.Validate(); err != nil {
		t.Fatalf("registry.Validate() = %v", err)
	}
	if err := contractgen.ValidateSurfaceMetadata(registry, usecases.Exposure{}); err != nil {
		t.Fatalf("ValidateSurfaceMetadata() = %v", err)
	}
	return registry
}

func TestClientUseCaseRoutesMatchLegacyContracts(t *testing.T) {
	descriptors, err := (&Service{}).UseCases()
	if err != nil {
		t.Fatal(err)
	}
	expected := map[string]map[routeKey]int{
		"clients_list_v1": {
			{usecases.SurfaceAPI, http.MethodGet, "/api/v1/workspaces/{workspaceId}/clients"}:                200,
			{usecases.SurfacePrivateUI, http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/clients"}: 200,
		},
		"clients_get_v1": {
			{usecases.SurfaceAPI, http.MethodGet, "/api/v1/workspaces/{workspaceId}/clients/{clientId}"}:                       200,
			{usecases.SurfacePrivateUI, http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/clients/{clientId}/detail"}: 200,
		},
		"clients_create_v1": {
			{usecases.SurfaceAPI, http.MethodPost, "/api/v1/workspaces/{workspaceId}/clients"}:                    201,
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/clients/new"}: 201,
		},
		"clients_update_v1": {
			{usecases.SurfaceAPI, http.MethodPatch, "/api/v1/workspaces/{workspaceId}/clients/{clientId}"}:                            200,
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/clients/{clientId}/detail"}:       200,
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/clients/{clientId}/detail/field"}: 200,
		},
		"clients_archive_v1": {
			{usecases.SurfaceAPI, http.MethodPost, "/api/v1/workspaces/{workspaceId}/clients/{clientId}/archive"}:                       200,
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/clients/{clientId}/detail/archive"}: 200,
		},
		"clients_unarchive_v1": {
			{usecases.SurfaceAPI, http.MethodPost, "/api/v1/workspaces/{workspaceId}/clients/{clientId}/unarchive"}:                       200,
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/clients/{clientId}/detail/unarchive"}: 200,
		},
		"clients_delete_v1": {
			{usecases.SurfaceAPI, http.MethodDelete, "/api/v1/workspaces/{workspaceId}/clients/{clientId}"}: 204,
		},
		"clients_values_list_v1": {
			{usecases.SurfaceAPI, http.MethodGet, "/api/v1/workspaces/{workspaceId}/clients/{clientId}/values"}: 200,
		},
		"clients_value_set_v1": {
			{usecases.SurfaceAPI, http.MethodPut, "/api/v1/workspaces/{workspaceId}/clients/{clientId}/values/{fieldId}"}:                        200,
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/clients/{clientId}/detail/values/{fieldId}"}: 200,
		},
		"clients_value_clear_v1": {
			{usecases.SurfaceAPI, http.MethodDelete, "/api/v1/workspaces/{workspaceId}/clients/{clientId}/values/{fieldId}"}:                           200,
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/clients/{clientId}/detail/values/{fieldId}/clear"}: 200,
		},
		"clients_timeline_list_v1": {
			{usecases.SurfaceAPI, http.MethodGet, "/api/v1/workspaces/{workspaceId}/clients/{clientId}/timeline"}: 200,
		},
		"clients_timeline_add_v1": {
			{usecases.SurfaceAPI, http.MethodPost, "/api/v1/workspaces/{workspaceId}/clients/{clientId}/timeline"}:                       201,
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/clients/{clientId}/detail/timeline"}: 201,
		},
		"client_fields_list_v1": {
			{usecases.SurfaceAPI, http.MethodGet, "/api/v1/workspaces/{workspaceId}/client-fields"}:                         200,
			{usecases.SurfacePrivateUI, http.MethodGet, "/_internal/ui/v1/workspaces/{workspaceId}/settings/client-fields"}: 200,
		},
		"client_fields_define_v1": {
			{usecases.SurfaceAPI, http.MethodPost, "/api/v1/workspaces/{workspaceId}/client-fields"}:                         201,
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/client-fields"}: 201,
		},
		"client_fields_batch_create_v1": {
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/client-fields/batch"}: 201,
		},
		"client_fields_archive_v1": {
			{usecases.SurfaceAPI, http.MethodPost, "/api/v1/workspaces/{workspaceId}/client-fields/{fieldId}/archive"}:                         200,
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/client-fields/{fieldId}/archive"}: 200,
		},
		"client_fields_restore_v1": {
			{usecases.SurfaceAPI, http.MethodPost, "/api/v1/workspaces/{workspaceId}/client-fields/{fieldId}/restore"}:                         200,
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/client-fields/{fieldId}/restore"}: 200,
		},
		"client_fields_delete_v1": {
			{usecases.SurfaceAPI, http.MethodDelete, "/api/v1/workspaces/{workspaceId}/client-fields/{fieldId}"}:                              204,
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/client-fields/{fieldId}/delete"}: 200,
		},
		"client_field_options_list_v1": {
			{usecases.SurfaceAPI, http.MethodGet, "/api/v1/workspaces/{workspaceId}/client-fields/{fieldId}/options"}: 200,
		},
		"client_field_options_add_v1": {
			{usecases.SurfaceAPI, http.MethodPost, "/api/v1/workspaces/{workspaceId}/client-fields/{fieldId}/options"}:                         201,
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/client-fields/{fieldId}/options"}: 201,
		},
		"client_field_options_delete_v1": {
			{usecases.SurfaceAPI, http.MethodDelete, "/api/v1/workspaces/{workspaceId}/client-fields/{fieldId}/options/{optionId}"}:                              204,
			{usecases.SurfacePrivateUI, http.MethodPost, "/_internal/ui/v1/workspaces/{workspaceId}/settings/client-fields/{fieldId}/options/{optionId}/delete"}: 200,
		},
	}
	seenRoutes := map[routeKey]string{}
	seenClients := map[string]bool{}
	for _, descriptor := range descriptors {
		seenClients[descriptor.ID] = true
		wantRoutes, isMapped := expected[descriptor.ID]
		if !isMapped {
			// Bulk batch wrappers are registry-only routes already covered by their own contracts.
			continue
		}
		gotRoutes := map[routeKey]int{}
		for _, binding := range descriptor.Routes() {
			key := routeKey{binding.Surface, binding.Method, binding.Path}
			if owner, exists := seenRoutes[key]; exists {
				t.Fatalf("route %s %s on %s declared by both %s and %s", binding.Method, binding.Path, binding.Surface, owner, descriptor.ID)
			}
			seenRoutes[key] = descriptor.ID
			if binding.SuccessStatus == 0 {
				t.Fatalf("%s route %s %s has zero success status", descriptor.ID, binding.Method, binding.Path)
			}
			if binding.DecodeRequest == nil {
				t.Fatalf("%s route %s %s has no decoder", descriptor.ID, binding.Method, binding.Path)
			}
			if _, duplicate := gotRoutes[key]; duplicate {
				t.Fatalf("%s declares duplicate route %s %s on %s", descriptor.ID, binding.Method, binding.Path, binding.Surface)
			}
			gotRoutes[key] = binding.SuccessStatus
		}
		if len(gotRoutes) != len(wantRoutes) {
			t.Fatalf("%s routes = %v, want %v", descriptor.ID, gotRoutes, wantRoutes)
		}
		for key, status := range wantRoutes {
			if gotRoutes[key] != status {
				t.Fatalf("%s route %s %s on %s status = %d, want %d", descriptor.ID, key.method, key.path, key.surface, gotRoutes[key], status)
			}
			if !descriptor.Supports(key.surface) {
				t.Fatalf("%s has %s route but does not support %s", descriptor.ID, key.surface, key.surface)
			}
		}
	}
	for id := range expected {
		if !seenClients[id] {
			t.Fatalf("missing use case %q", id)
		}
	}
}

func TestClientUseCaseRouteBindingsHaveNoCollisions(t *testing.T) {
	service := &Service{}
	registry := clientRouteRegistry(t, service)
	seen := map[string]string{}
	for _, descriptor := range registry.All() {
		for _, binding := range descriptor.Routes() {
			key := string(binding.Surface) + "|" + binding.Method + "|" + binding.Path
			if existing, ok := seen[key]; ok {
				t.Fatalf("route %s declared by %s and %s", key, existing, descriptor.ID)
			}
			seen[key] = descriptor.ID
		}
	}
	if len(seen) == 0 {
		t.Fatal("no client routes registered")
	}
}

func TestClientRouteDecodersMergePathQueryAndBody(t *testing.T) {
	t.Run("api list query preserves raw REST list parameters", func(t *testing.T) {
		const rawQuery = "limit=2&page=1&sort=-displayName&filter=email:contains:acme&archived=all"
		request := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/1/clients?"+rawQuery, nil)
		raw, err := decodeClientListAPIRoute(request)
		if err != nil {
			t.Fatal(err)
		}
		var input clientListUseCaseInput
		if err := json.Unmarshal(raw, &input); err != nil {
			t.Fatal(err)
		}
		if input.Query != rawQuery {
			t.Fatalf("raw list query = %q, want %q", input.Query, rawQuery)
		}
		parsed, err := parseAPIClientListQuery(input.Query)
		if err != nil {
			t.Fatal(err)
		}
		if parsed.Limit != 2 || parsed.Page != 1 || parsed.Sort.Field != "displayName" || !parsed.Sort.Descending ||
			parsed.Archived != "all" || len(parsed.Filters) != 1 || parsed.Filters[0] != (FilterInput{Field: "email", Op: OpContains, Value: "acme"}) {
			t.Fatalf("parsed list input = %+v", parsed)
		}
	})
	t.Run("api list rejects unknown query keys", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/1/clients?q=acme", nil)
		if _, err := decodeClientListAPIRoute(request); err == nil {
			t.Fatal("unknown list query accepted")
		}
	})
	t.Run("private ui list passes raw query", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodGet, "/_internal/ui/v1/workspaces/1/clients?q=acme&match=any&filter=email:contains:acme", nil)
		raw, err := decodeClientListPrivateUIRoute(request)
		if err != nil {
			t.Fatal(err)
		}
		var input clientListUseCaseInput
		if err := json.Unmarshal(raw, &input); err != nil {
			t.Fatal(err)
		}
		if input.Query != "q=acme&match=any&filter=email:contains:acme" {
			t.Fatalf("private ui query = %q", input.Query)
		}
	})
	t.Run("api update merges path if-match and body", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodPatch, "/api/v1/workspaces/1/clients/c_abc", bytes.NewBufferString(`{"displayName":"Ada"}`))
		request.SetPathValue("clientId", "c_abc")
		request.Header.Set("If-Match", `"v3"`)
		raw, err := decodeClientUpdateAPIRoute(request)
		if err != nil {
			t.Fatal(err)
		}
		var input clientUpdateUseCaseInput
		if err := json.Unmarshal(raw, &input); err != nil {
			t.Fatal(err)
		}
		if input.ClientID != "c_abc" || input.ExpectedVersion != 3 || input.DisplayName == nil || *input.DisplayName != "Ada" || input.Email != nil {
			t.Fatalf("api update input = %+v", input)
		}
	})
	t.Run("private ui detail field maps field name", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodPost, "/_internal/ui/v1/workspaces/1/clients/c_abc/detail/field", bytes.NewBufferString(`{"field":"email","value":"ada@example.com","version":2}`))
		request.SetPathValue("clientId", "c_abc")
		raw, err := decodeClientDetailFieldPrivateUIRoute(request)
		if err != nil {
			t.Fatal(err)
		}
		var input clientUpdateUseCaseInput
		if err := json.Unmarshal(raw, &input); err != nil {
			t.Fatal(err)
		}
		if input.ClientID != "c_abc" || input.ExpectedVersion != 2 || input.Email == nil || *input.Email != "ada@example.com" || input.DisplayName != nil {
			t.Fatalf("detail field input = %+v", input)
		}
	})
	t.Run("private ui numeric client path normalizes to short id", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodPost, "/_internal/ui/v1/workspaces/1/clients/42/detail/timeline", bytes.NewBufferString(`{"type":"note","text":"Called"}`))
		request.SetPathValue("clientId", "42")
		raw, err := decodeClientTimelineAddPrivateUIRoute(request)
		if err != nil {
			t.Fatal(err)
		}
		var input clientTimelineUseCaseInput
		if err := json.Unmarshal(raw, &input); err != nil {
			t.Fatal(err)
		}
		if input.ClientID != ClientID(42).String() || input.Type != "note" || input.Text != "Called" {
			t.Fatalf("timeline input = %+v", input)
		}
	})
	t.Run("api timeline list validates paging", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/1/clients/c_abc/timeline?limit=5&page=2", nil)
		request.SetPathValue("clientId", "c_abc")
		raw, err := decodeClientTimelineListAPIRoute(request)
		if err != nil {
			t.Fatal(err)
		}
		var input clientTimelineListUseCaseInput
		if err := json.Unmarshal(raw, &input); err != nil {
			t.Fatal(err)
		}
		if input.ClientID != "c_abc" || input.Limit != 5 || input.Page != 2 {
			t.Fatalf("timeline list input = %+v", input)
		}
		bad := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/1/clients/c_abc/timeline?limit=0", nil)
		bad.SetPathValue("clientId", "c_abc")
		if _, err := decodeClientTimelineListAPIRoute(bad); err == nil {
			t.Fatal("zero timeline limit accepted")
		}
	})
	t.Run("api field list parses includeArchived", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/1/client-fields?includeArchived=true", nil)
		raw, err := decodeClientFieldsListAPIRoute(request)
		if err != nil {
			t.Fatal(err)
		}
		var input clientFieldsListUseCaseInput
		if err := json.Unmarshal(raw, &input); err != nil {
			t.Fatal(err)
		}
		if !input.IncludeArchived {
			t.Fatal("includeArchived = false, want true")
		}
		bad := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/1/client-fields?includeArchived=yes", nil)
		if _, err := decodeClientFieldsListAPIRoute(bad); err == nil {
			t.Fatal("invalid includeArchived accepted")
		}
	})
	t.Run("api value set merges path if-match and body", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodPut, "/api/v1/workspaces/1/clients/c_abc/values/f_1", bytes.NewBufferString(`{"value":"x"}`))
		request.SetPathValue("clientId", "c_abc")
		request.SetPathValue("fieldId", "f_1")
		request.Header.Set("If-Match", `"v4"`)
		raw, err := decodeClientValueSetAPIRoute(request)
		if err != nil {
			t.Fatal(err)
		}
		var input clientValueUseCaseInput
		if err := json.Unmarshal(raw, &input); err != nil {
			t.Fatal(err)
		}
		if input.ClientID != "c_abc" || input.FieldID != "f_1" || input.ExpectedVersion != 4 || input.Value != "x" {
			t.Fatalf("value set input = %+v", input)
		}
	})
	t.Run("private ui value clear reads body version", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodPost, "/_internal/ui/v1/workspaces/1/clients/c_abc/detail/values/f_1/clear", bytes.NewBufferString(`{"version":5}`))
		request.SetPathValue("clientId", "c_abc")
		request.SetPathValue("fieldId", "f_1")
		raw, err := decodeClientValueClearPrivateUIRoute(request)
		if err != nil {
			t.Fatal(err)
		}
		var input clientValueUseCaseInput
		if err := json.Unmarshal(raw, &input); err != nil {
			t.Fatal(err)
		}
		if input.ClientID != "c_abc" || input.FieldID != "f_1" || input.ExpectedVersion != 5 {
			t.Fatalf("value clear input = %+v", input)
		}
	})
	t.Run("api option delete merges paths", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodDelete, "/api/v1/workspaces/1/client-fields/f_1/options/o_1", nil)
		request.SetPathValue("fieldId", "f_1")
		request.SetPathValue("optionId", "o_1")
		raw, err := decodeClientFieldOptionDeleteAPIRoute(request)
		if err != nil {
			t.Fatal(err)
		}
		var input clientOptionDeleteUseCaseInput
		if err := json.Unmarshal(raw, &input); err != nil {
			t.Fatal(err)
		}
		if input.FieldID != "f_1" || input.OptionID != "o_1" {
			t.Fatalf("option delete input = %+v", input)
		}
	})
	t.Run("missing if-match marks precondition required sentinel", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodPatch, "/api/v1/workspaces/1/clients/c_abc", bytes.NewBufferString(`{"displayName":"Ada"}`))
		request.SetPathValue("clientId", "c_abc")
		raw, err := decodeClientUpdateAPIRoute(request)
		if err != nil {
			t.Fatal(err)
		}
		var input clientUpdateUseCaseInput
		if err := json.Unmarshal(raw, &input); err != nil {
			t.Fatal(err)
		}
		if input.ExpectedVersion != 0 {
			t.Fatalf("missing If-Match expectedVersion = %d, want 0", input.ExpectedVersion)
		}
		malformed := httptest.NewRequest(http.MethodPatch, "/api/v1/workspaces/1/clients/c_abc", bytes.NewBufferString(`{"displayName":"Ada"}`))
		malformed.SetPathValue("clientId", "c_abc")
		malformed.Header.Set("If-Match", "v1")
		raw, err = decodeClientUpdateAPIRoute(malformed)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &input); err != nil || input.ExpectedVersion != -1 {
			t.Fatalf("malformed If-Match input = %+v, %v", input, err)
		}
	})
}

func clientRouteAdapter(t *testing.T, service *Service, fixture fixture, surface usecases.Surface) http.Handler {
	t.Helper()
	registry := usecases.NewRegistry()
	descriptors, err := service.UseCases()
	if err != nil {
		t.Fatal(err)
	}
	for _, descriptor := range descriptors {
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
	}
	kernel, err := usecases.NewKernel(registry, fixture.auth)
	if err != nil {
		t.Fatal(err)
	}
	kind := usecases.PrincipalUser
	if surface == usecases.SurfaceAPI {
		kind = usecases.PrincipalAPIToken
	}
	adapter, err := httpadapter.New(registry, kernel, surface, usecases.Exposure{},
		func(*http.Request) (httpadapter.Authentication, error) {
			return httpadapter.Authentication{
				Actor: fixture.owner, WorkspaceID: fixture.workspaceID, PrincipalKind: kind,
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
	return mux
}

func serveClientRoute(t *testing.T, handler http.Handler, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func TestClientRouteBindingsReturnContractStatusAndShapes(t *testing.T) {
	f := newFixture(t)
	api := clientRouteAdapter(t, f.service, f, usecases.SurfaceAPI)
	privateUI := clientRouteAdapter(t, f.service, f, usecases.SurfacePrivateUI)
	workspacePath := "/api/v1/workspaces/" + f.workspaceID.String()
	uiWorkspacePath := "/_internal/ui/v1/workspaces/" + f.workspaceID.String()

	t.Run("api create get update timeline delete", func(t *testing.T) {
		created := serveClientRoute(t, api, http.MethodPost, workspacePath+"/clients", `{"displayName":"API Client","email":"api@example.com"}`, nil)
		if created.Code != http.StatusCreated {
			t.Fatalf("api create = %d %s", created.Code, created.Body.String())
		}
		var createdClient Client
		if err := json.Unmarshal(created.Body.Bytes(), &createdClient); err != nil {
			t.Fatal(err)
		}
		if createdClient.ID == 0 || createdClient.DisplayName != "API Client" || createdClient.Email != "api@example.com" ||
			!strings.Contains(created.Body.String(), `"workspaceId"`) || strings.Contains(created.Body.String(), `"data"`) {
			t.Fatalf("api create body = %s", created.Body.String())
		}
		got := serveClientRoute(t, api, http.MethodGet, workspacePath+"/clients/"+createdClient.ID.String(), "", nil)
		if got.Code != http.StatusOK {
			t.Fatalf("api get = %d %s", got.Code, got.Body.String())
		}
		var gotClient Client
		if err := json.Unmarshal(got.Body.Bytes(), &gotClient); err != nil || gotClient.ID != createdClient.ID || gotClient.Version != 1 {
			t.Fatalf("api get body = %s, %v", got.Body.String(), err)
		}
		updated := serveClientRoute(t, api, http.MethodPatch, workspacePath+"/clients/"+createdClient.ID.String(),
			`{"displayName":"Updated"}`, map[string]string{"If-Match": `"v1"`})
		if updated.Code != http.StatusOK {
			t.Fatalf("api update = %d %s", updated.Code, updated.Body.String())
		}
		var updatedClient Client
		if err := json.Unmarshal(updated.Body.Bytes(), &updatedClient); err != nil || updatedClient.DisplayName != "Updated" || updatedClient.Version != 2 {
			t.Fatalf("api update body = %s, %v", updated.Body.String(), err)
		}
		timeline := serveClientRoute(t, api, http.MethodPost, workspacePath+"/clients/"+createdClient.ID.String()+"/timeline",
			`{"type":"call","channel":"phone","text":"Called"}`, nil)
		if timeline.Code != http.StatusCreated {
			t.Fatalf("api timeline add = %d %s", timeline.Code, timeline.Body.String())
		}
		var entry map[string]any
		if err := json.Unmarshal(timeline.Body.Bytes(), &entry); err != nil || entry["type"] != "call" || entry["text"] != "Called" || entry["clientId"] != createdClient.ID.String() {
			t.Fatalf("api timeline body = %s, %v", timeline.Body.String(), err)
		}
		listedTimeline := serveClientRoute(t, api, http.MethodGet, workspacePath+"/clients/"+createdClient.ID.String()+"/timeline?limit=5&page=1", "", nil)
		if listedTimeline.Code != http.StatusOK {
			t.Fatalf("api timeline list = %d %s", listedTimeline.Code, listedTimeline.Body.String())
		}
		var entries []map[string]any
		if err := json.Unmarshal(listedTimeline.Body.Bytes(), &entries); err != nil || len(entries) != 1 || entries[0]["text"] != "Called" {
			t.Fatalf("api timeline list body = %s, %v", listedTimeline.Body.String(), err)
		}
		deleted := serveClientRoute(t, api, http.MethodDelete, workspacePath+"/clients/"+createdClient.ID.String(), "", nil)
		if deleted.Code != http.StatusNoContent || deleted.Body.Len() != 0 {
			t.Fatalf("api delete = %d %q", deleted.Code, deleted.Body.String())
		}
	})

	t.Run("api list returns page", func(t *testing.T) {
		if _, err := f.service.Create(f.ctx, f.member, f.workspaceID, Input{DisplayName: "Listed Client"}, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
		response := serveClientRoute(t, api, http.MethodGet, workspacePath+"/clients?limit=1&sort=-displayName", "", nil)
		if response.Code != http.StatusOK {
			t.Fatalf("api list = %d %s", response.Code, response.Body.String())
		}
		var page Page
		if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil || len(page.Clients) != 1 || page.Page != 1 {
			t.Fatalf("api list body = %s, %v", response.Body.String(), err)
		}
		if strings.Contains(response.Body.String(), `"data"`) || strings.Contains(response.Body.String(), `"facets"`) {
			t.Fatalf("api list leaked envelope or facets: %s", response.Body.String())
		}
	})

	t.Run("private ui list context", func(t *testing.T) {
		if _, err := f.service.Create(f.ctx, f.member, f.workspaceID, Input{DisplayName: "UI Client", Email: "ui@example.com"}, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
		response := serveClientRoute(t, privateUI, http.MethodGet, uiWorkspacePath+"/clients?limit=10&q=UI", "", nil)
		if response.Code != http.StatusOK {
			t.Fatalf("private ui list = %d %s", response.Code, response.Body.String())
		}
		var payload map[string]any
		if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		if _, wrapped := payload["data"]; wrapped {
			t.Fatalf("private ui list returned envelope: %s", response.Body.String())
		}
		for _, key := range []string{"workspaceId", "locale", "clients", "total", "totalAll", "page", "limit", "archived", "archivedCount", "canCreate", "canUpdate", "canArchive", "canRestore", "canDelete", "fields", "filters", "match", "facets"} {
			if _, ok := payload[key]; !ok {
				t.Fatalf("private ui list missing %q in %s", key, response.Body.String())
			}
		}
		clients, ok := payload["clients"].([]any)
		if !ok || len(clients) != 1 {
			t.Fatalf("private ui list clients = %#v", payload["clients"])
		}
		item, _ := clients[0].(map[string]any)
		if item["displayName"] != "UI Client" {
			t.Fatalf("private ui client item = %#v", item)
		}
		if _, ok := item["customValues"].(map[string]any); !ok {
			t.Fatalf("private ui client customValues = %#v", item["customValues"])
		}
	})

	t.Run("private ui detail context", func(t *testing.T) {
		created, err := f.service.Create(f.ctx, f.member, f.workspaceID, Input{DisplayName: "Detail Client"}, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		response := serveClientRoute(t, privateUI, http.MethodGet, uiWorkspacePath+"/clients/"+created.ID.String()+"/detail?timeline_page=1", "", nil)
		if response.Code != http.StatusOK {
			t.Fatalf("private ui detail = %d %s", response.Code, response.Body.String())
		}
		var payload map[string]any
		if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"workspaceId", "locale", "client", "canUpdate", "canArchive", "canRestore", "canManageFields", "customValuesVisible", "customValues", "timeline", "timelinePage", "timelineHasMore", "engagementsEnabled", "engagements", "hasOpenStage", "canCreateEngagement", "canReadStages"} {
			if _, ok := payload[key]; !ok {
				t.Fatalf("private ui detail missing %q in %s", key, response.Body.String())
			}
		}
		if _, ok := payload["client"].(map[string]any); !ok {
			t.Fatalf("private ui detail client = %#v", payload["client"])
		}
	})

	t.Run("private ui create update value timeline", func(t *testing.T) {
		created := serveClientRoute(t, privateUI, http.MethodPost, uiWorkspacePath+"/clients/new",
			`{"displayName":"UI Created","email":"created@example.com","phone":"123","notes":"note"}`, nil)
		if created.Code != http.StatusCreated {
			t.Fatalf("private ui create = %d %s", created.Code, created.Body.String())
		}
		var createdPayload struct {
			Client clientCreatedView `json:"client"`
		}
		if err := json.Unmarshal(created.Body.Bytes(), &createdPayload); err != nil {
			t.Fatal(err)
		}
		if createdPayload.Client.ID == "" || createdPayload.Client.DisplayName != "UI Created" || createdPayload.Client.PossibleDuplicate {
			t.Fatalf("private ui create payload = %s", created.Body.String())
		}
		clientID := createdPayload.Client.ID

		field := serveClientRoute(t, privateUI, http.MethodPost, uiWorkspacePath+"/settings/client-fields",
			`{"label":"Source","type":"text"}`, nil)
		if field.Code != http.StatusCreated {
			t.Fatalf("private ui field create = %d %s", field.Code, field.Body.String())
		}
		var fieldPayload struct {
			Saved  bool                      `json:"saved"`
			Field  *clientSettingsFieldView  `json:"field"`
			Option *clientSettingsOptionView `json:"option"`
		}
		if err := json.Unmarshal(field.Body.Bytes(), &fieldPayload); err != nil || !fieldPayload.Saved || fieldPayload.Field == nil || fieldPayload.Field.Label != "Source" || fieldPayload.Option != nil {
			t.Fatalf("private ui field create payload = %s, %v", field.Body.String(), err)
		}
		fieldID := fieldPayload.Field.ID

		updated := serveClientRoute(t, privateUI, http.MethodPost, uiWorkspacePath+"/clients/"+clientID+"/detail",
			`{"version":1,"displayName":"UI Updated","email":"updated@example.com","phone":"","notes":""}`, nil)
		if updated.Code != http.StatusOK {
			t.Fatalf("private ui detail update = %d %s", updated.Code, updated.Body.String())
		}
		var updatedPayload struct {
			Client clientDetailClientView `json:"client"`
		}
		if err := json.Unmarshal(updated.Body.Bytes(), &updatedPayload); err != nil || updatedPayload.Client.DisplayName != "UI Updated" || updatedPayload.Client.Version != 2 {
			t.Fatalf("private ui detail update payload = %s, %v", updated.Body.String(), err)
		}

		fieldUpdate := serveClientRoute(t, privateUI, http.MethodPost, uiWorkspacePath+"/clients/"+clientID+"/detail/field",
			`{"field":"phone","value":"555","version":2}`, nil)
		if fieldUpdate.Code != http.StatusOK {
			t.Fatalf("private ui detail field = %d %s", fieldUpdate.Code, fieldUpdate.Body.String())
		}
		var fieldUpdatedPayload struct {
			Client clientDetailClientView `json:"client"`
		}
		if err := json.Unmarshal(fieldUpdate.Body.Bytes(), &fieldUpdatedPayload); err != nil || fieldUpdatedPayload.Client.Phone != "555" || fieldUpdatedPayload.Client.Version != 3 {
			t.Fatalf("private ui detail field payload = %s, %v", fieldUpdate.Body.String(), err)
		}

		valueSet := serveClientRoute(t, privateUI, http.MethodPost, uiWorkspacePath+"/clients/"+clientID+"/detail/values/"+fieldID,
			`{"value":"Referral","version":3}`, nil)
		if valueSet.Code != http.StatusOK {
			t.Fatalf("private ui value set = %d %s", valueSet.Code, valueSet.Body.String())
		}
		var valueSetPayload struct {
			Client clientDetailClientView `json:"client"`
		}
		if err := json.Unmarshal(valueSet.Body.Bytes(), &valueSetPayload); err != nil || valueSetPayload.Client.Version != 4 {
			t.Fatalf("private ui value set payload = %s, %v", valueSet.Body.String(), err)
		}

		valueClear := serveClientRoute(t, privateUI, http.MethodPost, uiWorkspacePath+"/clients/"+clientID+"/detail/values/"+fieldID+"/clear",
			`{"version":4}`, nil)
		if valueClear.Code != http.StatusOK {
			t.Fatalf("private ui value clear = %d %s", valueClear.Code, valueClear.Body.String())
		}

		timeline := serveClientRoute(t, privateUI, http.MethodPost, uiWorkspacePath+"/clients/"+clientID+"/detail/timeline",
			`{"type":"note","channel":"email","text":"Followed up"}`, nil)
		if timeline.Code != http.StatusCreated {
			t.Fatalf("private ui timeline add = %d %s", timeline.Code, timeline.Body.String())
		}
		var timelinePayload clientTimelineResultView
		if err := json.Unmarshal(timeline.Body.Bytes(), &timelinePayload); err != nil || timelinePayload.TimelineEntry.Text != "Followed up" || timelinePayload.TimelineEntry.AuthorEmail != "owner@example.com" {
			t.Fatalf("private ui timeline payload = %s, %v", timeline.Body.String(), err)
		}

		archived := serveClientRoute(t, privateUI, http.MethodPost, uiWorkspacePath+"/clients/"+clientID+"/detail/archive", `{}`, nil)
		if archived.Code != http.StatusOK {
			t.Fatalf("private ui archive = %d %s", archived.Code, archived.Body.String())
		}
		var archivedPayload struct {
			Client clientDetailClientView `json:"client"`
		}
		if err := json.Unmarshal(archived.Body.Bytes(), &archivedPayload); err != nil || archivedPayload.Client.ArchivedAt == nil {
			t.Fatalf("private ui archive payload = %s, %v", archived.Body.String(), err)
		}
		restored := serveClientRoute(t, privateUI, http.MethodPost, uiWorkspacePath+"/clients/"+clientID+"/detail/unarchive", `{}`, nil)
		if restored.Code != http.StatusOK {
			t.Fatalf("private ui unarchive = %d %s", restored.Code, restored.Body.String())
		}
	})

	t.Run("private ui client fields context batch and options", func(t *testing.T) {
		context := serveClientRoute(t, privateUI, http.MethodGet, uiWorkspacePath+"/settings/client-fields", "", nil)
		if context.Code != http.StatusOK {
			t.Fatalf("private ui fields context = %d %s", context.Code, context.Body.String())
		}
		var contextPayload clientSettingsContextView
		if err := json.Unmarshal(context.Body.Bytes(), &contextPayload); err != nil || contextPayload.WorkspaceID != int64(f.workspaceID) || !contextPayload.CanRead {
			t.Fatalf("private ui fields context payload = %s, %v", context.Body.String(), err)
		}
		batch := serveClientRoute(t, privateUI, http.MethodPost, uiWorkspacePath+"/settings/client-fields/batch",
			`{"label":"Tier","type":"single_choice","options":["Gold","Silver"]}`, nil)
		if batch.Code != http.StatusCreated {
			t.Fatalf("private ui batch field = %d %s", batch.Code, batch.Body.String())
		}
		var batchPayload struct {
			Saved  bool                      `json:"saved"`
			Field  *clientSettingsFieldView  `json:"field"`
			Option *clientSettingsOptionView `json:"option"`
		}
		if err := json.Unmarshal(batch.Body.Bytes(), &batchPayload); err != nil || !batchPayload.Saved || batchPayload.Field == nil ||
			len(batchPayload.Field.Options) != 2 || batchPayload.Field.Options[0].Label != "Gold" || batchPayload.Field.Options[1].Label != "Silver" || batchPayload.Option != nil {
			t.Fatalf("private ui batch payload = %s, %v", batch.Body.String(), err)
		}
		fieldID := batchPayload.Field.ID
		option := serveClientRoute(t, privateUI, http.MethodPost, uiWorkspacePath+"/settings/client-fields/"+fieldID+"/options",
			`{"label":"Bronze"}`, nil)
		if option.Code != http.StatusCreated {
			t.Fatalf("private ui option add = %d %s", option.Code, option.Body.String())
		}
		var optionPayload struct {
			Saved  bool                      `json:"saved"`
			Field  *clientSettingsFieldView  `json:"field"`
			Option *clientSettingsOptionView `json:"option"`
		}
		if err := json.Unmarshal(option.Body.Bytes(), &optionPayload); err != nil || !optionPayload.Saved || optionPayload.Field != nil || optionPayload.Option == nil || optionPayload.Option.Label != "Bronze" {
			t.Fatalf("private ui option payload = %s, %v", option.Body.String(), err)
		}
		optionID := optionPayload.Option.ID
		optionList := serveClientRoute(t, api, http.MethodGet, workspacePath+"/client-fields/"+fieldID+"/options", "", nil)
		if optionList.Code != http.StatusOK {
			t.Fatalf("api option list = %d %s", optionList.Code, optionList.Body.String())
		}
		var optionsPayload struct {
			Options []Option `json:"options"`
		}
		if err := json.Unmarshal(optionList.Body.Bytes(), &optionsPayload); err != nil || len(optionsPayload.Options) != 3 {
			t.Fatalf("api option list payload = %s, %v", optionList.Body.String(), err)
		}
		deleteOption := serveClientRoute(t, privateUI, http.MethodPost, uiWorkspacePath+"/settings/client-fields/"+fieldID+"/options/"+optionID+"/delete", `{}`, nil)
		if deleteOption.Code != http.StatusOK {
			t.Fatalf("private ui option delete = %d %s", deleteOption.Code, deleteOption.Body.String())
		}
		var deleteOptionPayload struct {
			Saved bool `json:"saved"`
		}
		if err := json.Unmarshal(deleteOption.Body.Bytes(), &deleteOptionPayload); err != nil || !deleteOptionPayload.Saved {
			t.Fatalf("private ui option delete payload = %s, %v", deleteOption.Body.String(), err)
		}
		archive := serveClientRoute(t, privateUI, http.MethodPost, uiWorkspacePath+"/settings/client-fields/"+fieldID+"/archive", `{}`, nil)
		if archive.Code != http.StatusOK {
			t.Fatalf("private ui field archive = %d %s", archive.Code, archive.Body.String())
		}
		var archivePayload struct {
			Saved bool                     `json:"saved"`
			Field *clientSettingsFieldView `json:"field"`
		}
		if err := json.Unmarshal(archive.Body.Bytes(), &archivePayload); err != nil || !archivePayload.Saved || archivePayload.Field == nil || !archivePayload.Field.Archived {
			t.Fatalf("private ui field archive payload = %s, %v", archive.Body.String(), err)
		}
		restore := serveClientRoute(t, privateUI, http.MethodPost, uiWorkspacePath+"/settings/client-fields/"+fieldID+"/restore", `{}`, nil)
		if restore.Code != http.StatusOK {
			t.Fatalf("private ui field restore = %d %s", restore.Code, restore.Body.String())
		}
		archiveAgain := serveClientRoute(t, privateUI, http.MethodPost, uiWorkspacePath+"/settings/client-fields/"+fieldID+"/archive", `{}`, nil)
		if archiveAgain.Code != http.StatusOK {
			t.Fatalf("private ui field rearchive = %d %s", archiveAgain.Code, archiveAgain.Body.String())
		}
		deleteField := serveClientRoute(t, privateUI, http.MethodPost, uiWorkspacePath+"/settings/client-fields/"+fieldID+"/delete", `{}`, nil)
		if deleteField.Code != http.StatusOK {
			t.Fatalf("private ui field delete = %d %s", deleteField.Code, deleteField.Body.String())
		}
		var deleteFieldPayload map[string]any
		if err := json.Unmarshal(deleteField.Body.Bytes(), &deleteFieldPayload); err != nil || deleteFieldPayload["saved"] != true || deleteFieldPayload["field"] != nil || deleteFieldPayload["option"] != nil {
			t.Fatalf("private ui field delete payload = %s, %v", deleteField.Body.String(), err)
		}
	})

	t.Run("api field and option delete are empty 204", func(t *testing.T) {
		field := serveClientRoute(t, api, http.MethodPost, workspacePath+"/client-fields",
			`{"label":"API Field","type":"text"}`, nil)
		if field.Code != http.StatusCreated {
			t.Fatalf("api field create = %d %s", field.Code, field.Body.String())
		}
		var createdField Field
		if err := json.Unmarshal(field.Body.Bytes(), &createdField); err != nil || createdField.ID == 0 {
			t.Fatalf("api field create payload = %s, %v", field.Body.String(), err)
		}
		fieldID := createdField.ID.String()
		list := serveClientRoute(t, api, http.MethodGet, workspacePath+"/client-fields", "", nil)
		if list.Code != http.StatusOK {
			t.Fatalf("api field list = %d %s", list.Code, list.Body.String())
		}
		var listPayload struct {
			Fields []Field `json:"fields"`
		}
		if err := json.Unmarshal(list.Body.Bytes(), &listPayload); err != nil || len(listPayload.Fields) == 0 || listPayload.Fields[len(listPayload.Fields)-1].WorkspaceID != f.workspaceID {
			t.Fatalf("api field list payload = %s, %v", list.Body.String(), err)
		}
		archive := serveClientRoute(t, api, http.MethodPost, workspacePath+"/client-fields/"+fieldID+"/archive", "", nil)
		if archive.Code != http.StatusOK {
			t.Fatalf("api field archive = %d %s", archive.Code, archive.Body.String())
		}
		var archivedField Field
		if err := json.Unmarshal(archive.Body.Bytes(), &archivedField); err != nil || archivedField.ArchivedAt == nil {
			t.Fatalf("api field archive payload = %s, %v", archive.Body.String(), err)
		}
		deleted := serveClientRoute(t, api, http.MethodDelete, workspacePath+"/client-fields/"+fieldID, "", nil)
		if deleted.Code != http.StatusNoContent || deleted.Body.Len() != 0 {
			t.Fatalf("api field delete = %d %q", deleted.Code, deleted.Body.String())
		}
	})
}
