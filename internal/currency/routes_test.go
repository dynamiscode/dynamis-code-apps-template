package currency

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

func TestCurrencySettingsRouteBindingsAndDecoders(t *testing.T) {
	descriptors, err := (&Service{auth: &identity.Service{}}).AssistantUseCases()
	if err != nil {
		t.Fatal(err)
	}
	registry := usecases.NewRegistry()
	for _, descriptor := range descriptors {
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
	}
	if err := registry.Validate(); err != nil {
		t.Fatal(err)
	}
	expected := map[string]struct {
		method string
		status int
	}{
		"currency_settings_get_v1":  {http.MethodGet, 200},
		"currency_settings_save_v1": {http.MethodPost, 200},
	}
	for _, descriptor := range registry.All() {
		want, ok := expected[descriptor.ID]
		if !ok {
			t.Fatalf("unexpected descriptor %q", descriptor.ID)
		}
		if !descriptor.Supports(usecases.SurfacePrivateUI) || !descriptor.Supports(usecases.SurfaceAssistant) {
			t.Fatalf("%s surfaces = %v", descriptor.ID, descriptor.SupportedSurfaces)
		}
		routes := descriptor.Routes()
		if len(routes) != 1 {
			t.Fatalf("%s routes = %d, want 1", descriptor.ID, len(routes))
		}
		binding := routes[0]
		if binding.Surface != usecases.SurfacePrivateUI || binding.Method != want.method ||
			binding.Path != "/_internal/ui/v1/workspaces/{workspaceId}/settings/currencies" ||
			binding.SuccessStatus != want.status || binding.DecodeRequest == nil {
			t.Fatalf("%s binding = %+v", descriptor.ID, binding)
		}
		if descriptor.ID == "currency_settings_save_v1" {
			if descriptor.Propose() == nil || descriptor.Classification.Class != usecases.ActionClassOrdinary {
				t.Fatalf("save proposal/classification = %v, %+v", descriptor.Propose(), descriptor.Classification)
			}
		} else if descriptor.Permissions[0] != permissionCurrenciesRead {
			t.Fatalf("get permissions = %v", descriptor.Permissions)
		}
	}

	valid := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"revision":1,"current":[{"code":"USD","decimals":2,"default":true}],"defaultCode":"USD"}`))
	raw, err := decodeCurrencySaveRoute(valid)
	if err != nil {
		t.Fatal(err)
	}
	var input currencySaveInput
	if err := json.Unmarshal(raw, &input); err != nil || input.Revision == nil || *input.Revision != 1 || len(input.Current) != 1 || input.Current[0].Code != "USD" {
		t.Fatalf("decoded save input = %+v, %v", input, err)
	}
	unknown := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"revision":1,"extra":true}`))
	if _, err := decodeCurrencySaveRoute(unknown); err == nil {
		t.Fatal("unknown save field decoded without error")
	}
	if _, err := decodeCurrencySaveRoute(httptest.NewRequest(http.MethodPost, "/", nil)); err == nil {
		t.Fatal("empty save body decoded without error")
	}
}

func TestCurrencySettingsPrivateUIExecution(t *testing.T) {
	_, actor, workspace, kernel := currencyUseCaseFixture(t)
	ctx := context.Background()
	get, err := kernel.Execute(ctx, usecases.Request{
		UseCase: "currency_settings_get_v1", Surface: usecases.SurfacePrivateUI, PrincipalKind: usecases.PrincipalUser,
		Actor: actor, WorkspaceID: workspace, Input: json.RawMessage(`{}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	view, ok := get.Data.(currencySettingsView)
	if !ok || !view.CanRead || !view.CanWrite || view.WorkspaceID != int64(workspace) || len(view.Currencies) != 1 || view.Currencies[0].Code != "USD" || len(view.Available) == 0 {
		t.Fatalf("private UI currency settings = %#v", get.Data)
	}
	encoded, err := json.Marshal(get.Data)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"workspaceId"`, `"canRead"`, `"canWrite"`, `"canReadWorkspace"`, `"revision"`, `"currencies"`, `"available"`, `"legacy"`, `"legacyDefault"`} {
		if !strings.Contains(string(encoded), field) {
			t.Fatalf("currency settings payload missing %s: %s", field, encoded)
		}
	}

	body := `{"revision":0,"current":[{"code":"USD","decimals":2,"default":true}],"defaultCode":"USD"}`
	raw, err := decodeCurrencySaveRoute(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)))
	if err != nil {
		t.Fatal(err)
	}
	saved, err := kernel.Execute(ctx, usecases.Request{
		UseCase: "currency_settings_save_v1", Surface: usecases.SurfacePrivateUI, PrincipalKind: usecases.PrincipalUser,
		Actor: actor, WorkspaceID: workspace, Input: raw,
	})
	if err != nil {
		t.Fatal(err)
	}
	savedView, ok := saved.Data.(currencySettingsView)
	if !ok || savedView.Revision == 0 || len(savedView.Currencies) != 1 || !savedView.Currencies[0].Default {
		t.Fatalf("private UI currency save = %#v", saved.Data)
	}
	if _, err := kernel.Execute(ctx, usecases.Request{
		UseCase: "currency_settings_save_v1", Surface: usecases.SurfacePrivateUI, PrincipalKind: usecases.PrincipalUser,
		Actor: actor, WorkspaceID: workspace, Input: raw,
	}); !errors.Is(err, workspacetools.ErrPreconditionFailed) {
		t.Fatalf("stale private UI currency save err = %v", err)
	}
	// Cross-workspace denial stays intact through the private UI surface.
	other, err := kernel.Execute(ctx, usecases.Request{
		UseCase: "currency_settings_get_v1", Surface: usecases.SurfacePrivateUI, PrincipalKind: usecases.PrincipalUser,
		Actor: identity.Principal{UserID: actor.UserID, AuthMethod: actor.AuthMethod}, WorkspaceID: workspace + 999,
		Input: json.RawMessage(`{}`),
	})
	if err == nil || other.Data != nil {
		t.Fatalf("foreign workspace currency read = %#v, %v", other, err)
	}
}
