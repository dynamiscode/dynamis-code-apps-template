package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/httpapi"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/intake"
	"example.com/dynamis-code/apps-template/internal/managementinput"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

func TestPublicAPIUseCaseBearerWorkspaceAndProblemContracts(t *testing.T) {
	handler, db, workspace, token := testHandler(t)

	anonymous := serveAuthorized(handler, http.MethodGet, "/api/v1/workspaces/"+workspace+"/deletion", "", "", nil)
	assertProblem(t, anonymous, http.StatusUnauthorized, "unauthorized")
	if anonymous.Header().Get("WWW-Authenticate") != "Bearer" {
		t.Fatalf("unauthorized challenge = %q", anonymous.Header().Get("WWW-Authenticate"))
	}

	request := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/"+workspace+"/deletion", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("X-Request-ID", "uc17-request-id")
	scoped := httptest.NewRecorder()
	handler.ServeHTTP(scoped, request)
	assertProblem(t, scoped, http.StatusForbidden, "insufficient-scope")
	if scoped.Header().Get("X-Request-ID") != "uc17-request-id" {
		t.Fatalf("request ID header = %q", scoped.Header().Get("X-Request-ID"))
	}
	var problem struct {
		RequestID string `json:"requestId"`
	}
	if err := json.Unmarshal(scoped.Body.Bytes(), &problem); err != nil || problem.RequestID != "uc17-request-id" {
		t.Fatalf("problem request ID = %q, %v", problem.RequestID, err)
	}

	for _, probe := range []string{"1", "999999"} {
		response := serveAuthorized(handler, http.MethodGet, "/api/v1/workspaces/"+probe+"/deletion", "", token, nil)
		assertProblem(t, response, http.StatusNotFound, "not-found")
	}

	service, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	var userID identity.UserID
	var workspaceID identity.WorkspaceID
	if err := db.QueryRow(`SELECT user_id, workspace_id FROM workspace_members WHERE role = 'owner' LIMIT 1`).Scan(&userID, &workspaceID); err != nil {
		t.Fatal(err)
	}
	actor, err := service.Authorize(context.Background(), userID, workspaceID, identity.WorkspaceDelete)
	if err != nil {
		t.Fatal(err)
	}
	deleteToken, err := service.CreateAPIToken(context.Background(), actor, "delete", []identity.Permission{identity.WorkspaceRead}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE api_tokens SET scopes = ? WHERE id = ?`, string(identity.WorkspaceDelete), deleteToken.ID); err != nil {
		t.Fatal(err)
	}
	rootConflict := serveAuthorized(handler, http.MethodGet, "/api/v1/workspaces/"+workspace+"/deletion", "", deleteToken.Secret, nil)
	assertProblem(t, rootConflict, http.StatusConflict, "workspace-deletion-root")

	presets := serveAuthorized(handler, http.MethodGet, "/api/v1/workspaces/"+workspace+"/management/presets", "", token, nil)
	if presets.Code != http.StatusOK || !strings.Contains(presets.Body.String(), `"presets"`) || strings.Contains(presets.Body.String(), `"data"`) {
		t.Fatalf("raw preset response = %d %s", presets.Code, presets.Body.String())
	}

	exported := serveAuthorized(handler, http.MethodGet, "/api/v1/workspaces/"+workspace+"/export", "", token, nil)
	if exported.Code != http.StatusOK || exported.Header().Get("Cache-Control") != "no-store" ||
		!strings.Contains(exported.Header().Get("Content-Disposition"), "attachment") ||
		!strings.Contains(exported.Body.String(), `"formatVersion"`) {
		t.Fatalf("export response = %d, headers %v, body %s", exported.Code, exported.Header(), exported.Body.String())
	}
}

func TestPublicAPIUseCaseIdempotencyHeaders(t *testing.T) {
	handler, _, workspace, token := testHandler(t)
	base := "/api/v1/workspaces/" + workspace
	created := serveAuthorized(handler, http.MethodPost, base+"/clients", `{"displayName":"Idempotent client"}`, token, nil)
	if created.Code != http.StatusCreated {
		t.Fatalf("create client = %d %s", created.Code, created.Body.String())
	}
	var client struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &client); err != nil || client.ID == "" {
		t.Fatalf("created client = %s, %v", created.Body.String(), err)
	}
	path := base + "/clients/bulk-archive"
	firstBody := `{"items":[{"clientId":"` + client.ID + `"}]}`
	first := serveAuthorized(handler, http.MethodPost, path, firstBody, token, map[string]string{"Idempotency-Key": "uc17-idem"})
	if first.Code != http.StatusOK {
		t.Fatalf("first bulk archive = %d %s", first.Code, first.Body.String())
	}
	replay := serveAuthorized(handler, http.MethodPost, path, firstBody, token, map[string]string{"Idempotency-Key": "uc17-idem"})
	var firstPayload, replayPayload any
	if replay.Code != http.StatusOK ||
		json.Unmarshal(first.Body.Bytes(), &firstPayload) != nil ||
		json.Unmarshal(replay.Body.Bytes(), &replayPayload) != nil ||
		!reflect.DeepEqual(firstPayload, replayPayload) {
		t.Fatalf("idempotent replay = %d %s", replay.Code, replay.Body.String())
	}
	conflict := serveAuthorized(handler, http.MethodPost, path, `{"items":[{"clientId":"999999"}]}`, token, map[string]string{"Idempotency-Key": "uc17-idem"})
	assertProblem(t, conflict, http.StatusConflict, "idempotency-conflict")
}

func TestPublicAPIUseCasePublicIntakeExposureIsFailClosed(t *testing.T) {
	_, db, _, _ := testHandler(t)
	service, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	descriptors, err := (&intake.Service{}).UseCases()
	if err != nil {
		t.Fatal(err)
	}
	registry := usecases.NewRegistry()
	for _, descriptor := range descriptors {
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
	}
	exposure := usecases.Exposure{UseCases: map[string]usecases.ExposureRule{
		"public_intake_submit": {Deny: []usecases.Surface{usecases.SurfaceAPI}},
	}}
	kernel, err := usecases.NewKernel(registry, service, usecases.WithExposure(exposure))
	if err != nil {
		t.Fatal(err)
	}
	router := httpapi.NewRouter(httpapi.Core{
		DB: db, Identity: service,
		Config: config.HTTP{RequestsPerMinute: 100, AuthRequestsPerMin: 20, MaxConcurrent: 10, RequestTimeout: time.Second},
	})
	if err := httpapi.MountUseCaseAPIRoutes(router, registry, kernel, exposure); err != nil {
		t.Fatal(err)
	}
	response := serve(router.Handler(), http.MethodPost, "/api/v1/intake/disabled-token", `{"name":"Visitor","consent":true}`, "application/json")
	assertProblem(t, response, http.StatusNotFound, "not-found")
}

func TestPublicAPIMountRejectsUnverifiableTokenRoutes(t *testing.T) {
	_, db, _, _ := testHandler(t)
	service, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, tokenKind, path string
	}{
		{"unsupported kind", "unknown_token", "/api/v1/intake/{token}"},
		{"missing token path value", intake.PublicIntakeTokenKind, "/api/v1/intake/static"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			registry := usecases.NewRegistry()
			descriptor, err := usecases.Define[struct{}, map[string]any](usecases.Meta{
				ID: "token_route_probe", Version: "v1", Title: "Token route probe", Description: "Exercise token route mount validation.",
				Permissions: nil, PrincipalKinds: []usecases.PrincipalKind{usecases.PrincipalCapabilityToken},
				Risk: usecases.RiskRead, Classification: usecases.OrdinaryAction(),
				Scope: usecases.ScopeToken, TokenKind: tc.tokenKind,
				SupportedSurfaces: []usecases.Surface{usecases.SurfaceAPI},
				DefaultSurfaces:   []usecases.Surface{usecases.SurfaceAPI},
			}, func(context.Context, usecases.Execution, struct{}) (usecases.Reply[map[string]any], error) {
				return usecases.Reply[map[string]any]{}, nil
			}, usecases.WithRoute(usecases.RouteBinding{
				Surface: usecases.SurfaceAPI, Method: http.MethodPost, Path: tc.path,
				DecodeRequest: usecases.DefaultJSONRoute,
			}))
			if err != nil {
				t.Fatal(err)
			}
			if err := registry.Register(descriptor); err != nil {
				t.Fatal(err)
			}
			kernel, err := usecases.NewKernel(registry, service)
			if err != nil {
				t.Fatal(err)
			}
			router := httpapi.NewRouter(httpapi.Core{
				DB: db, Identity: service,
				Config: config.HTTP{RequestsPerMinute: 100, AuthRequestsPerMin: 20, MaxConcurrent: 10, RequestTimeout: time.Second},
			})
			err = httpapi.MountUseCaseAPIRoutes(router, registry, kernel, usecases.Exposure{})
			if err == nil || (!strings.Contains(err.Error(), "unsupported token kind") && !strings.Contains(err.Error(), "{token}")) {
				t.Fatalf("mount error = %v", err)
			}
		})
	}
}

func TestPublicAPIUseCaseExposureSkipsDisabledRoute(t *testing.T) {
	_, db, _, _ := testHandler(t)
	service, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	descriptors, err := managementinput.WorkspaceLifecycleUseCases(service)
	if err != nil {
		t.Fatal(err)
	}
	registry := usecases.NewRegistry()
	for _, descriptor := range descriptors {
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
	}
	exposure := usecases.Exposure{UseCases: map[string]usecases.ExposureRule{
		"recoverable_workspaces_list": {Deny: []usecases.Surface{usecases.SurfaceAPI}},
	}}
	kernel, err := usecases.NewKernel(registry, service, usecases.WithExposure(exposure))
	if err != nil {
		t.Fatal(err)
	}
	router := httpapi.NewRouter(httpapi.Core{
		Identity: service,
		Config:   config.HTTP{RequestsPerMinute: 100, AuthRequestsPerMin: 20, MaxConcurrent: 10, RequestTimeout: time.Second},
	})
	if err := httpapi.MountUseCaseAPIRoutes(router, registry, kernel, exposure); err != nil {
		t.Fatal(err)
	}
	handler := router.Handler()
	disabled := httptest.NewRecorder()
	handler.ServeHTTP(disabled, httptest.NewRequest(http.MethodGet, "/api/v1/recoverable-workspaces", nil))
	assertProblem(t, disabled, http.StatusNotFound, "not-found")
	enabled := httptest.NewRecorder()
	handler.ServeHTTP(enabled, httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/1/deletion", nil))
	assertProblem(t, enabled, http.StatusUnauthorized, "unauthorized")
}
