package webhooks

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/usecases/httpadapter"
)

func webhookRouteMux(t *testing.T, registry *usecases.Registry, kernel *usecases.Kernel, surface usecases.Surface, actor identity.Principal) *http.ServeMux {
	t.Helper()
	adapter, err := httpadapter.New(registry, kernel, surface, usecases.Exposure{},
		func(*http.Request) (httpadapter.Authentication, error) {
			return httpadapter.Authentication{
				Actor: actor, WorkspaceID: actor.WorkspaceID,
				PrincipalKind: usecases.PrincipalUser, RequestID: "webhook-route",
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

func webhookJSON(t *testing.T, recorder *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var value map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &value); err != nil {
		t.Fatalf("decode %s: %v", recorder.Body.String(), err)
	}
	if _, wrapped := value["data"]; wrapped {
		t.Fatalf("route returned registry envelope: %s", recorder.Body.String())
	}
	return value
}

func TestWebhookRoutesMatchLegacyContractsPerSurface(t *testing.T) {
	db, auth, owner := webhookTestDB(t)
	service := NewService(db, config.SQLite, auth, testKeyring(), nil)
	registry, kernel := webhookUseCaseKernel(t, service)
	ui := webhookRouteMux(t, registry, kernel, usecases.SurfacePrivateUI, owner)
	api := webhookRouteMux(t, registry, kernel, usecases.SurfaceAPI, owner)
	tokenID := webhookTestToken(t, auth, owner)
	workspace := int64(owner.WorkspaceID)
	apiBase := fmt.Sprintf("/api/v1/workspaces/%d/webhooks", workspace)
	uiBase := fmt.Sprintf("/_internal/ui/v1/workspaces/%d/settings/webhooks", workspace)

	do := func(mux *http.ServeMux, method, path, body string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		request.Header.Set("Content-Type", "application/json")
		mux.ServeHTTP(recorder, request)
		return recorder
	}

	createBody := fmt.Sprintf(`{"name":"Hook","url":"https://hooks.example.test/events","events":["client.created"],"tokenId":%q}`, tokenID.String())
	created := do(api, http.MethodPost, apiBase, createBody)
	if created.Code != http.StatusCreated || created.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("public create = %d, %v: %s", created.Code, created.Header(), created.Body.String())
	}
	publicCreated := webhookJSON(t, created)
	if publicCreated["secret"] == "" || publicCreated["workspaceId"] != owner.WorkspaceID.String() || publicCreated["id"] == "" {
		t.Fatalf("public create body = %#v", publicCreated)
	}
	if _, nested := publicCreated["webhook"]; nested {
		t.Fatalf("public create nested webhook: %#v", publicCreated)
	}
	webhookID := fmt.Sprint(publicCreated["id"])
	publicSecret := fmt.Sprint(publicCreated["secret"])

	listed := do(api, http.MethodGet, apiBase, "")
	if listed.Code != http.StatusOK || strings.Contains(listed.Body.String(), publicSecret) {
		t.Fatalf("public list = %d: %s", listed.Code, listed.Body.String())
	}
	publicList := webhookJSON(t, listed)
	if _, ok := publicList["webhooks"].([]any); !ok {
		t.Fatalf("public list missing webhooks page: %#v", publicList)
	}
	rotated := do(api, http.MethodPost, apiBase+"/"+webhookID+"/secret", "")
	if rotated.Code != http.StatusOK || rotated.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("public rotate = %d, %v: %s", rotated.Code, rotated.Header(), rotated.Body.String())
	}
	rotatedBody := webhookJSON(t, rotated)
	if rotatedBody["secret"] == "" || rotatedBody["secret"] == publicSecret {
		t.Fatalf("public rotate body = %#v", rotatedBody)
	}
	if _, extra := rotatedBody["webhookId"]; extra {
		t.Fatalf("public rotate leaked extra field: %#v", rotatedBody)
	}
	deliveries := do(api, http.MethodGet, apiBase+"/"+webhookID+"/deliveries", "")
	if deliveries.Code != http.StatusOK {
		t.Fatalf("public deliveries = %d: %s", deliveries.Code, deliveries.Body.String())
	}
	if _, ok := webhookJSON(t, deliveries)["deliveries"].([]any); !ok {
		t.Fatalf("public deliveries missing page: %s", deliveries.Body.String())
	}
	deleted := do(api, http.MethodDelete, apiBase+"/"+webhookID, "")
	if deleted.Code != http.StatusNoContent || deleted.Body.Len() != 0 {
		t.Fatalf("public delete = %d: %q", deleted.Code, deleted.Body.String())
	}
	if missing := do(api, http.MethodGet, apiBase+"/missing/deliveries", ""); missing.Code != http.StatusNotFound {
		t.Fatalf("public missing deliveries = %d: %s", missing.Code, missing.Body.String())
	}

	uiCreated := do(ui, http.MethodPost, uiBase+"/create", createBody)
	if uiCreated.Code != http.StatusCreated {
		t.Fatalf("ui create = %d: %s", uiCreated.Code, uiCreated.Body.String())
	}
	uiCreatedBody := webhookJSON(t, uiCreated)
	webhook, _ := uiCreatedBody["webhook"].(map[string]any)
	if webhook == nil || webhook["id"] == "" || uiCreatedBody["secret"] == "" {
		t.Fatalf("ui create body = %#v", uiCreatedBody)
	}
	uiWebhookID := fmt.Sprint(webhook["id"])
	uiSecret := fmt.Sprint(uiCreatedBody["secret"])

	uiList := do(ui, http.MethodGet, uiBase, "")
	if uiList.Code != http.StatusOK || strings.Contains(uiList.Body.String(), uiSecret) {
		t.Fatalf("ui list = %d: %s", uiList.Code, uiList.Body.String())
	}
	uiListBody := webhookJSON(t, uiList)
	for _, key := range []string{"workspaceId", "canCreate", "canRead", "canDelete", "canRotate", "secretKeyConfigured", "supportedEvents", "webhooks", "tokens"} {
		if _, ok := uiListBody[key]; !ok {
			t.Fatalf("ui list missing %q: %#v", key, uiListBody)
		}
	}
	if uiListBody["canCreate"] != true || uiListBody["canRead"] != true || len(uiListBody["tokens"].([]any)) == 0 {
		t.Fatalf("ui list capabilities = %#v", uiListBody)
	}
	uiRotated := do(ui, http.MethodPost, uiBase+"/"+uiWebhookID+"/rotate", `{}`)
	if uiRotated.Code != http.StatusOK || webhookJSON(t, uiRotated)["secret"] == "" {
		t.Fatalf("ui rotate = %d: %s", uiRotated.Code, uiRotated.Body.String())
	}
	uiDeliveries := do(ui, http.MethodGet, uiBase+"/"+uiWebhookID+"/deliveries", "")
	if uiDeliveries.Code != http.StatusOK {
		t.Fatalf("ui deliveries = %d: %s", uiDeliveries.Code, uiDeliveries.Body.String())
	}
	uiDeliveriesBody := webhookJSON(t, uiDeliveries)
	if uiDeliveriesBody["webhookName"] != "Hook" || uiDeliveriesBody["webhookId"] != uiWebhookID {
		t.Fatalf("ui deliveries body = %#v", uiDeliveriesBody)
	}
	if unconfirmed := do(ui, http.MethodPost, uiBase+"/"+uiWebhookID+"/delete", `{}`); unconfirmed.Code != http.StatusBadRequest {
		t.Fatalf("ui unconfirmed delete = %d: %s", unconfirmed.Code, unconfirmed.Body.String())
	}
	uiDeleted := do(ui, http.MethodPost, uiBase+"/"+uiWebhookID+"/delete", `{"confirm":true}`)
	if uiDeleted.Code != http.StatusOK || webhookJSON(t, uiDeleted)["deleted"] != true {
		t.Fatalf("ui delete = %d: %s", uiDeleted.Code, uiDeleted.Body.String())
	}
}
