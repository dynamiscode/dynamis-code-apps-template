package workspacesettings

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/usecases/httpadapter"
)

func settingsRouteMux(t *testing.T, f settingsFixture) *http.ServeMux {
	t.Helper()
	adapter, err := httpadapter.New(f.registry, f.kernel, usecases.SurfacePrivateUI, usecases.Exposure{},
		func(*http.Request) (httpadapter.Authentication, error) {
			return httpadapter.Authentication{
				Actor: f.principal, WorkspaceID: f.workspace,
				PrincipalKind: usecases.PrincipalUser, RequestID: "settings-route",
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

func TestWorkspaceSettingsRoutesMatchLegacyRawShapeAndMaskTokens(t *testing.T) {
	f := newSettingsFixture(t)
	mux := settingsRouteMux(t, f)
	base := fmt.Sprintf("/_internal/ui/v1/workspaces/%d", f.workspace)

	get := func(path string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, base+path, nil))
		return recorder
	}
	write := func(method, path, body string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(method, base+path, bytes.NewBufferString(body))
		request.Header.Set("Content-Type", "application/json")
		mux.ServeHTTP(recorder, request)
		return recorder
	}

	for _, path := range []string{"/home", "/settings", "/settings/general", "/settings/audit", "/settings/reminder-authority"} {
		response := get(path)
		if response.Code != http.StatusOK {
			t.Fatalf("GET %s = %d: %s", path, response.Code, response.Body.String())
		}
		var payload map[string]any
		if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
			t.Fatalf("GET %s decode: %v", path, err)
		}
		if _, wrapped := payload["data"]; wrapped {
			t.Fatalf("GET %s returned registry envelope: %s", path, response.Body.String())
		}
	}

	created := write(http.MethodPatch, "/settings/general", `{"locale":"es"}`)
	if created.Code != http.StatusOK {
		t.Fatalf("PATCH general = %d: %s", created.Code, created.Body.String())
	}
	if !strings.Contains(created.Body.String(), `"locale":"es"`) || strings.Contains(created.Body.String(), `"data"`) {
		t.Fatalf("PATCH general body = %s", created.Body.String())
	}
	if response := write(http.MethodPatch, "/settings/general/terminology", `{"singularLabel":"Matter","pluralLabel":"Matters"}`); response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"workItemLabelSingular":"Matter"`) {
		t.Fatalf("PATCH terminology = %d: %s", response.Code, response.Body.String())
	}
	if response := write(http.MethodPatch, "/settings/general/notification-preferences", `{"notificationType":"security","enabled":true}`); response.Code != http.StatusOK {
		t.Fatalf("PATCH notification preference = %d: %s", response.Code, response.Body.String())
	}

	token, err := f.auth.CreateAPIToken(context.Background(), f.principal, "reminder delivery", []identity.Permission{"bookings:read", "engagements:read", "clients:read"}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	reminders := get("/settings/reminder-authority")
	if reminders.Code != http.StatusOK || strings.Contains(reminders.Body.String(), token.Secret) || !strings.Contains(reminders.Body.String(), token.ID.String()) {
		t.Fatalf("reminder authority = %d: %s", reminders.Code, reminders.Body.String())
	}
	if response := write(http.MethodPost, "/settings/reminder-authority", `{"action":"clear"}`); response.Code != http.StatusOK {
		t.Fatalf("POST reminder authority = %d: %s", response.Code, response.Body.String())
	}
}
