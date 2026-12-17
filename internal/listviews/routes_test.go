package listviews

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/listprefs"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/usecases/httpadapter"
)

func TestListViewRoutesDecodePathParamsAndMatchLegacyShapes(t *testing.T) {
	ctx := context.Background()
	service, actor, workspace := newTestService(t)
	owner, err := service.auth.Authorize(ctx, actor.UserID, workspace, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	preferences := listprefs.NewService(service.db, service.driver, service.auth)
	descriptors, err := service.UseCases(preferences, nil)
	if err != nil {
		t.Fatal(err)
	}
	registry := usecases.NewRegistry()
	for _, descriptor := range descriptors {
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
	}
	kernel, err := usecases.NewKernel(registry, service.auth)
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := httpadapter.New(registry, kernel, usecases.SurfacePrivateUI, usecases.Exposure{},
		func(*http.Request) (httpadapter.Authentication, error) {
			return httpadapter.Authentication{
				Actor: owner, WorkspaceID: workspace,
				PrincipalKind: usecases.PrincipalUser, RequestID: "listviews-route",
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
	base := fmt.Sprintf("/_internal/ui/v1/workspaces/%d/lists/%s/views", workspace, ListMembers)
	do := func(method, path, body string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		request.Header.Set("Content-Type", "application/json")
		mux.ServeHTTP(recorder, request)
		return recorder
	}
	decode := func(recorder *httptest.ResponseRecorder) map[string]any {
		var value map[string]any
		if err := json.Unmarshal(recorder.Body.Bytes(), &value); err != nil {
			t.Fatalf("decode %s: %v", recorder.Body.String(), err)
		}
		if _, wrapped := value["data"]; wrapped {
			t.Fatalf("route returned registry envelope: %s", recorder.Body.String())
		}
		return value
	}

	listed := do(http.MethodGet, base, "")
	if listed.Code != http.StatusOK || decode(listed)["listKey"] != ListMembers {
		t.Fatalf("GET views = %d: %s", listed.Code, listed.Body.String())
	}
	created := do(http.MethodPost, base, `{"name":"Big deals","query":"role=admin&sort=email"}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("POST views = %d: %s", created.Code, created.Body.String())
	}
	createdBody := decode(created)
	views, _ := createdBody["views"].([]any)
	if len(views) != 1 {
		t.Fatalf("created views = %#v", createdBody["views"])
	}
	view := views[0].(map[string]any)
	if view["query"] != "role=admin" {
		t.Fatalf("created query = %#v", view["query"])
	}
	viewID := int64(view["id"].(float64))
	viewBase := fmt.Sprintf("%s/%d", base, viewID)

	renamed := do(http.MethodPost, viewBase+"/rename", `{"name":"Renamed"}`)
	if renamed.Code != http.StatusOK {
		t.Fatalf("POST rename = %d: %s", renamed.Code, renamed.Body.String())
	}
	renamedView := decode(renamed)["views"].([]any)[0].(map[string]any)
	if renamedView["name"] != "Renamed" || renamedView["query"] != "role=admin" {
		t.Fatalf("renamed view = %#v", renamedView)
	}
	updated := do(http.MethodPost, viewBase+"/update", `{"query":"sort=email"}`)
	if updated.Code != http.StatusOK {
		t.Fatalf("POST update = %d: %s", updated.Code, updated.Body.String())
	}
	updatedView := decode(updated)["views"].([]any)[0].(map[string]any)
	if updatedView["name"] != "Renamed" || updatedView["query"] != "" {
		t.Fatalf("updated view = %#v", updatedView)
	}
	applied := do(http.MethodPost, viewBase+"/apply", `{"q":"ignored"}`)
	if applied.Code != http.StatusOK || decode(applied)["name"] != "Renamed" {
		t.Fatalf("POST apply = %d: %s", applied.Code, applied.Body.String())
	}
	columns := do(http.MethodPost, base+"/columns", `{"visible":{"email":false},"order":["role","email"]}`)
	if columns.Code != http.StatusOK || decode(columns)["visible"] == nil || decode(columns)["views"] == nil {
		t.Fatalf("POST columns = %d: %s", columns.Code, columns.Body.String())
	}
	if response := do(http.MethodPost, viewBase+"/default", ""); response.Code != http.StatusOK || int64(decode(response)["defaultViewId"].(float64)) != viewID {
		t.Fatalf("POST default = %d: %s", response.Code, response.Body.String())
	}
	if response := do(http.MethodPost, base+"/clear/default", ""); response.Code != http.StatusOK || int64(decode(response)["defaultViewId"].(float64)) != 0 {
		t.Fatalf("POST clear default = %d: %s", response.Code, response.Body.String())
	}
	deleted := do(http.MethodPost, viewBase+"/delete", "")
	if deleted.Code != http.StatusOK || len(decode(deleted)["views"].([]any)) != 0 {
		t.Fatalf("POST delete = %d: %s", deleted.Code, deleted.Body.String())
	}
	if missing := do(http.MethodPost, viewBase+"/apply", `{}`); missing.Code != http.StatusNotFound {
		t.Fatalf("POST missing apply = %d: %s", missing.Code, missing.Body.String())
	}
}
