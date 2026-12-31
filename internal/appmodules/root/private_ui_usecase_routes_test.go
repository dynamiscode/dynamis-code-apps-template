package root

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/appmodules/base"
	"example.com/dynamis-code/apps-template/internal/assistant"
	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/uiapi"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/workspaceai"
)

func TestClientBulkArchiveUseCaseOnPrivateUI(t *testing.T) {
	f := newClientAuthorizationFixture(t, identity.Owner, false)
	path := fmt.Sprintf("/_internal/ui/v1/workspaces/%d/clients/bulk-archive", f.a.id)
	body := fmt.Sprintf(`{"items":[{"clientId":%q}]}`, f.a.client.String())

	request := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
	request.Header.Set("Authorization", "Bearer matrix-service-secret")
	request.Header.Set("Origin", "https://matrix.example")
	request.Header.Set("X-CSRF-Token", f.actor.csrf)
	request.Header.Set("Content-Type", "application/json")
	request.AddCookie(&http.Cookie{Name: "session", Value: f.actor.cookies[0].Value})
	response := httptest.NewRecorder()
	f.app.Handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("bulk archive status = %d, body = %s", response.Code, response.Body.String())
	}
	var payload struct {
		Mode  string `json:"mode"`
		Items []struct {
			Status string `json:"status"`
			Result *struct {
				Data struct {
					Status string `json:"status"`
				} `json:"data"`
			} `json:"result"`
		} `json:"items"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Mode != "partial" || len(payload.Items) != 1 || payload.Items[0].Status != "archived" {
		t.Fatalf("bulk archive response = %+v", payload)
	}
	var rawBody map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &rawBody); err != nil {
		t.Fatal(err)
	}
	if _, wrapped := rawBody["data"]; wrapped {
		t.Fatalf("bulk archive returned registry envelope: %s", response.Body.String())
	}
	if response.Header().Get("Cache-Control") != "private, no-store" || response.Header().Get("X-Request-ID") == "" {
		t.Fatalf("response headers = %v", response.Header())
	}

	noCredential := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
	noCredential.AddCookie(&http.Cookie{Name: "session", Value: f.actor.cookies[0].Value})
	noCredentialResponse := httptest.NewRecorder()
	f.app.Handler.ServeHTTP(noCredentialResponse, noCredential)
	if noCredentialResponse.Code != http.StatusUnauthorized || !bytes.Contains(noCredentialResponse.Body.Bytes(), []byte("service-authentication-required")) {
		t.Fatalf("missing service credential status = %d body = %s", noCredentialResponse.Code, noCredentialResponse.Body.String())
	}

	badOrigin := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
	badOrigin.Header.Set("Authorization", "Bearer matrix-service-secret")
	badOrigin.Header.Set("Origin", "https://attacker.example")
	badOrigin.Header.Set("X-CSRF-Token", f.actor.csrf)
	badOrigin.AddCookie(&http.Cookie{Name: "session", Value: f.actor.cookies[0].Value})
	badOriginResponse := httptest.NewRecorder()
	f.app.Handler.ServeHTTP(badOriginResponse, badOrigin)
	if badOriginResponse.Code != http.StatusForbidden || !bytes.Contains(badOriginResponse.Body.Bytes(), []byte("origin-forbidden")) {
		t.Fatalf("bad origin status = %d body = %s", badOriginResponse.Code, badOriginResponse.Body.String())
	}

	noCSRF := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
	noCSRF.Header.Set("Authorization", "Bearer matrix-service-secret")
	noCSRF.Header.Set("Origin", "https://matrix.example")
	noCSRF.AddCookie(&http.Cookie{Name: "session", Value: f.actor.cookies[0].Value})
	noCSRFResponse := httptest.NewRecorder()
	f.app.Handler.ServeHTTP(noCSRFResponse, noCSRF)
	if noCSRFResponse.Code != http.StatusForbidden || !bytes.Contains(noCSRFResponse.Body.Bytes(), []byte("csrf-invalid")) {
		t.Fatalf("missing csrf status = %d body = %s", noCSRFResponse.Code, noCSRFResponse.Body.String())
	}

	viewer := newClientAuthorizationFixture(t, identity.Viewer, false)
	viewerPath := fmt.Sprintf("/_internal/ui/v1/workspaces/%d/clients/bulk-archive", viewer.a.id)
	viewerBody := fmt.Sprintf(`{"items":[{"clientId":%q}]}`, viewer.a.client.String())
	viewerRequest := httptest.NewRequest(http.MethodPost, viewerPath, bytes.NewBufferString(viewerBody))
	viewerRequest.Header.Set("Authorization", "Bearer matrix-service-secret")
	viewerRequest.Header.Set("Origin", "https://matrix.example")
	viewerRequest.Header.Set("X-CSRF-Token", viewer.actor.csrf)
	viewerRequest.AddCookie(&http.Cookie{Name: "session", Value: viewer.actor.cookies[0].Value})
	viewerResponse := httptest.NewRecorder()
	viewer.app.Handler.ServeHTTP(viewerResponse, viewerRequest)
	if viewerResponse.Code != http.StatusForbidden || !bytes.Contains(viewerResponse.Body.Bytes(), []byte("forbidden")) {
		t.Fatalf("viewer bulk archive status = %d body = %s", viewerResponse.Code, viewerResponse.Body.String())
	}
}

func TestInvitationTokenPeeksReportInvalidAsValidFalse(t *testing.T) {
	f := newClientAuthorizationFixture(t, identity.Owner, false)
	post := func(path, body string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
		request.Header.Set("Authorization", "Bearer matrix-service-secret")
		request.Header.Set("Origin", "https://matrix.example")
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		f.app.Handler.ServeHTTP(response, request)
		return response
	}
	for _, path := range []string{"/_internal/ui/v1/invitations/landing/check", "/_internal/ui/v1/invitations/proof/check"} {
		response := post(path, `{"token":"nope"}`)
		var status struct {
			Valid bool `json:"valid"`
		}
		if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &status) != nil || status.Valid {
			t.Fatalf("%s unknown token = %d %s", path, response.Code, response.Body.String())
		}
	}
	// Writes keep refusing an unavailable invitation with 422.
	response := post("/_internal/ui/v1/invitations/landing/register", `{"token":"nope"}`)
	if response.Code != http.StatusUnprocessableEntity || !bytes.Contains(response.Body.Bytes(), []byte("invitation-token-invalid")) {
		t.Fatalf("register unknown token = %d %s", response.Code, response.Body.String())
	}
}

func TestPrivateUIScopeAuthorizationHandlesZeroPermissionSelfAndToken(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	service, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "scope-owner@example.com", Password: "scope-owner-password", WorkspaceName: "Scope",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	inviteActor, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.Permission("invitations:create"))
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := service.CreateInvitation(ctx, inviteActor, "invitee@example.com", identity.Admin, time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatalf("create invitation: %v", err)
	}

	shared := &base.Services{Context: ctx, DB: db, Identity: service}
	cfg := config.RootConfig{PrivateUIServiceCredential: "scope-service-secret"}
	cfg.PublicURL = "https://scope.example"
	registry := usecases.NewRegistry()
	privateUI := []usecases.Surface{usecases.SurfacePrivateUI}
	self, err := usecases.Define(usecases.Meta{
		ID: "private_ui_self_probe", Version: "v1", Title: "Self probe", Description: "Exercise zero-permission self scope on the private UI surface.",
		Permissions: nil, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: usecases.RiskRead, Classification: usecases.OrdinaryAction(), Scope: usecases.ScopeSelf,
		SupportedSurfaces: privateUI, DefaultSurfaces: privateUI,
	}, func(_ context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[map[string]any], error) {
		return usecases.Reply[map[string]any]{Data: map[string]any{"userId": ex.Actor.UserID.String()}}, nil
	}, usecases.WithRoute(usecases.RouteBinding{
		Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
		Path: "/_internal/ui/v1/__test/self", DecodeRequest: usecases.DefaultJSONRoute,
	}))
	if err != nil {
		t.Fatal(err)
	}
	tokenProbe, err := usecases.Define(usecases.Meta{
		ID: "private_ui_token_probe", Version: "v1", Title: "Token probe", Description: "Exercise verified capability-token scope on the private UI surface.",
		Permissions: nil, PrincipalKinds: []usecases.PrincipalKind{usecases.PrincipalCapabilityToken},
		Risk: usecases.RiskRead, Classification: usecases.OrdinaryAction(), Scope: usecases.ScopeToken,
		TokenKind: "invitation_link", SupportedSurfaces: privateUI, DefaultSurfaces: privateUI,
	}, func(_ context.Context, ex usecases.Execution, _ struct {
		Token string `json:"token"`
	}) (usecases.Reply[map[string]any], error) {
		return usecases.Reply[map[string]any]{Data: map[string]any{"kind": ex.Token.Kind, "subject": ex.Token.Subject}}, nil
	}, usecases.WithRoute(usecases.RouteBinding{
		Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
		Path: "/_internal/ui/v1/__test/token", DecodeRequest: usecases.DefaultJSONRoute,
	}))
	if err != nil {
		t.Fatal(err)
	}
	rawProbe, err := usecases.Define(usecases.Meta{
		ID: "private_ui_raw_probe", Version: "v1", Title: "Raw probe", Description: "Exercise raw response shape and headers on the private UI surface.",
		Permissions: []identity.Permission{identity.WorkspaceRead}, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: usecases.RiskRead, Classification: usecases.OrdinaryAction(), Scope: usecases.ScopeWorkspace,
		SupportedSurfaces: privateUI, DefaultSurfaces: privateUI,
	}, func(_ context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[map[string]any], error) {
		return usecases.Reply[map[string]any]{Data: map[string]any{"workspaceId": ex.WorkspaceID, "raw": true}, Summary: "ignored"}, nil
	}, usecases.WithRoute(usecases.RouteBinding{
		Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
		Path: "/_internal/ui/v1/workspaces/{workspaceId}/__test/raw", DecodeRequest: usecases.DefaultJSONRoute,
		ResponseHeaders: map[string]string{"X-Contract": "legacy"},
	}))
	if err != nil {
		t.Fatal(err)
	}
	emptyProbe, err := usecases.Define(usecases.Meta{
		ID: "private_ui_empty_probe", Version: "v1", Title: "Empty probe", Description: "Exercise 204 empty-body behavior on the private UI surface.",
		Permissions: []identity.Permission{identity.WorkspaceRead}, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: usecases.RiskRead, Classification: usecases.OrdinaryAction(), Scope: usecases.ScopeWorkspace,
		SupportedSurfaces: privateUI, DefaultSurfaces: privateUI,
	}, func(_ context.Context, _ usecases.Execution, _ struct{}) (usecases.Reply[struct{}], error) {
		return usecases.Reply[struct{}]{Summary: "removed"}, nil
	}, usecases.WithRoute(usecases.RouteBinding{
		Surface: usecases.SurfacePrivateUI, Method: http.MethodPost,
		Path: "/_internal/ui/v1/workspaces/{workspaceId}/__test/empty", DecodeRequest: usecases.DefaultJSONRoute,
		SuccessStatus: http.StatusNoContent,
	}))
	if err != nil {
		t.Fatal(err)
	}
	problemProbe, err := usecases.Define(usecases.Meta{
		ID: "private_ui_problem_probe", Version: "v1", Title: "Problem probe", Description: "Exercise problem-details error framing on the private UI surface.",
		Permissions: []identity.Permission{identity.WorkspaceRead}, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: usecases.RiskRead, Classification: usecases.OrdinaryAction(), Scope: usecases.ScopeWorkspace,
		SupportedSurfaces: privateUI, DefaultSurfaces: privateUI,
	}, func(_ context.Context, _ usecases.Execution, _ struct{}) (usecases.Reply[struct{}], error) {
		return usecases.Reply[struct{}]{}, fmt.Errorf("%w: probe rejected", usecases.ErrInvalidInput)
	}, usecases.WithRoute(usecases.RouteBinding{
		Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
		Path: "/_internal/ui/v1/workspaces/{workspaceId}/__test/problem", DecodeRequest: usecases.DefaultJSONRoute,
	}))
	if err != nil {
		t.Fatal(err)
	}
	for _, descriptor := range []*usecases.Descriptor{self, tokenProbe, rawProbe, emptyProbe, problemProbe} {
		if err := registry.Register(descriptor); err != nil {
			t.Fatal(err)
		}
	}
	kernel, err := usecases.NewKernel(registry, service)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	if err := mountUseCasePrivateUIRoutes(shared, nil, cfg, registry, kernel, usecases.Exposure{}, mux); err != nil {
		t.Fatal(err)
	}

	selfRequest := httptest.NewRequest(http.MethodGet, "/_internal/ui/v1/__test/self", nil)
	selfRequest.Header.Set("Authorization", "Bearer scope-service-secret")
	selfRequest.AddCookie(&http.Cookie{Name: "session", Value: session.Secret})
	selfResponse := httptest.NewRecorder()
	mux.ServeHTTP(selfResponse, selfRequest)
	if selfResponse.Code != http.StatusOK || !bytes.Contains(selfResponse.Body.Bytes(), []byte(owner.UserID.String())) {
		t.Fatalf("self scope status = %d, body = %s", selfResponse.Code, selfResponse.Body.String())
	}
	noSession := httptest.NewRequest(http.MethodGet, "/_internal/ui/v1/__test/self", nil)
	noSession.Header.Set("Authorization", "Bearer scope-service-secret")
	noSessionResponse := httptest.NewRecorder()
	mux.ServeHTTP(noSessionResponse, noSession)
	if noSessionResponse.Code != http.StatusUnauthorized || !bytes.Contains(noSessionResponse.Body.Bytes(), []byte("session-required")) {
		t.Fatalf("self scope missing session = %d %s", noSessionResponse.Code, noSessionResponse.Body.String())
	}
	noCredential := httptest.NewRequest(http.MethodGet, "/_internal/ui/v1/__test/self", nil)
	noCredential.AddCookie(&http.Cookie{Name: "session", Value: session.Secret})
	noCredentialResponse := httptest.NewRecorder()
	mux.ServeHTTP(noCredentialResponse, noCredential)
	if noCredentialResponse.Code != http.StatusUnauthorized || !bytes.Contains(noCredentialResponse.Body.Bytes(), []byte("service-authentication-required")) {
		t.Fatalf("self scope missing credential = %d %s", noCredentialResponse.Code, noCredentialResponse.Body.String())
	}

	tokenRequest := httptest.NewRequest(http.MethodPost, "/_internal/ui/v1/__test/token", bytes.NewBufferString(`{"token":"`+invitation.Secret+`"}`))
	tokenRequest.Header.Set("Authorization", "Bearer scope-service-secret")
	tokenRequest.Header.Set("Origin", "https://scope.example")
	tokenResponse := httptest.NewRecorder()
	mux.ServeHTTP(tokenResponse, tokenRequest)
	if tokenResponse.Code != http.StatusOK || !bytes.Contains(tokenResponse.Body.Bytes(), []byte(invitation.ID.String())) || !bytes.Contains(tokenResponse.Body.Bytes(), []byte("invitation_link")) {
		t.Fatalf("token scope status = %d, body = %s", tokenResponse.Code, tokenResponse.Body.String())
	}
	badOrigin := httptest.NewRequest(http.MethodPost, "/_internal/ui/v1/__test/token", bytes.NewBufferString(`{"token":"`+invitation.Secret+`"}`))
	badOrigin.Header.Set("Authorization", "Bearer scope-service-secret")
	badOrigin.Header.Set("Origin", "https://attacker.example")
	badOriginResponse := httptest.NewRecorder()
	mux.ServeHTTP(badOriginResponse, badOrigin)
	if badOriginResponse.Code != http.StatusForbidden || !bytes.Contains(badOriginResponse.Body.Bytes(), []byte("origin-forbidden")) {
		t.Fatalf("token scope bad origin = %d %s", badOriginResponse.Code, badOriginResponse.Body.String())
	}
	badToken := httptest.NewRequest(http.MethodPost, "/_internal/ui/v1/__test/token", bytes.NewBufferString(`{"token":"not-a-real-invitation"}`))
	badToken.Header.Set("Authorization", "Bearer scope-service-secret")
	badToken.Header.Set("Origin", "https://scope.example")
	badTokenResponse := httptest.NewRecorder()
	mux.ServeHTTP(badTokenResponse, badToken)
	if badTokenResponse.Code != http.StatusUnprocessableEntity || !bytes.Contains(badTokenResponse.Body.Bytes(), []byte("invitation-token-invalid")) {
		t.Fatalf("token scope invalid token = %d %s", badTokenResponse.Code, badTokenResponse.Body.String())
	}

	workspaceBase := fmt.Sprintf("/_internal/ui/v1/workspaces/%d/__test", owner.WorkspaceID)
	rawRequest := httptest.NewRequest(http.MethodGet, workspaceBase+"/raw", nil)
	rawRequest.Header.Set("Authorization", "Bearer scope-service-secret")
	rawRequest.Header.Set("X-Request-ID", "raw-probe-request")
	rawRequest.AddCookie(&http.Cookie{Name: "session", Value: session.Secret})
	rawResponse := httptest.NewRecorder()
	mux.ServeHTTP(rawResponse, rawRequest)
	if rawResponse.Code != http.StatusOK {
		t.Fatalf("workspace raw status = %d, body = %s", rawResponse.Code, rawResponse.Body.String())
	}
	var rawPayload map[string]any
	if err := json.Unmarshal(rawResponse.Body.Bytes(), &rawPayload); err != nil {
		t.Fatal(err)
	}
	if _, wrapped := rawPayload["data"]; wrapped || rawPayload["raw"] != true {
		t.Fatalf("workspace raw payload = %s", rawResponse.Body.String())
	}
	if rawResponse.Header().Get("X-Contract") != "legacy" ||
		rawResponse.Header().Get("Cache-Control") != "private, no-store" ||
		rawResponse.Header().Get("X-Request-ID") != "raw-probe-request" ||
		rawResponse.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("workspace raw headers = %v", rawResponse.Header())
	}

	emptyRequest := httptest.NewRequest(http.MethodPost, workspaceBase+"/empty", nil)
	emptyRequest.Header.Set("Authorization", "Bearer scope-service-secret")
	emptyRequest.Header.Set("Origin", "https://scope.example")
	emptyRequest.Header.Set("X-CSRF-Token", session.CSRFSecret)
	emptyRequest.AddCookie(&http.Cookie{Name: "session", Value: session.Secret})
	emptyResponse := httptest.NewRecorder()
	mux.ServeHTTP(emptyResponse, emptyRequest)
	if emptyResponse.Code != http.StatusNoContent || emptyResponse.Body.Len() != 0 || emptyResponse.Header().Get("Content-Type") != "" {
		t.Fatalf("workspace empty response = %d, headers %v, body %q", emptyResponse.Code, emptyResponse.Header(), emptyResponse.Body.String())
	}

	problemRequest := httptest.NewRequest(http.MethodGet, workspaceBase+"/problem", nil)
	problemRequest.Header.Set("Authorization", "Bearer scope-service-secret")
	problemRequest.Header.Set("X-Request-ID", "problem-probe-request")
	problemRequest.AddCookie(&http.Cookie{Name: "session", Value: session.Secret})
	problemResponse := httptest.NewRecorder()
	mux.ServeHTTP(problemResponse, problemRequest)
	if problemResponse.Code != http.StatusBadRequest || problemResponse.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatalf("workspace problem status = %d, headers %v, body = %s", problemResponse.Code, problemResponse.Header(), problemResponse.Body.String())
	}
	var problemBody map[string]any
	if err := json.Unmarshal(problemResponse.Body.Bytes(), &problemBody); err != nil {
		t.Fatal(err)
	}
	if problemBody["code"] != "invalid_input" || problemBody["requestId"] != "problem-probe-request" {
		t.Fatalf("workspace problem body = %s", problemResponse.Body.String())
	}
}

func TestPrivateUIRouteAttachesSessionForAssistantUseCases(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, config.Database{Driver: config.SQLite, SQLitePath: ":memory:", MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	service, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "assistant-route-owner@example.com", Password: "assistant-route-password", WorkspaceName: "Assistant Route",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	settings := workspaceai.NewService(db, config.SQLite, service, secretbox.New(map[int][]byte{1: make([]byte, 32)}, 1), false)
	assistantService := assistant.NewService(db, config.SQLite, service, settings)
	assistantUseCases, err := assistantService.UseCases()
	if err != nil {
		t.Fatal(err)
	}
	var contextUseCase *usecases.Descriptor
	for _, descriptor := range assistantUseCases {
		if descriptor.ID == "assistant_context_get" {
			contextUseCase = descriptor
			break
		}
	}
	if contextUseCase == nil {
		t.Fatal("assistant_context_get descriptor is missing")
	}
	usecases.WithRoute(usecases.RouteBinding{
		Surface: usecases.SurfacePrivateUI, Method: http.MethodGet,
		Path: "/_internal/ui/v1/workspaces/{workspaceId}/__test/assistant-context",
	})(contextUseCase)

	shared := &base.Services{Context: ctx, DB: db, Identity: service}
	cfg := config.RootConfig{PrivateUIServiceCredential: "assistant-route-secret"}
	cfg.PublicURL = "https://assistant-route.example"
	registry := usecases.NewRegistry()
	if err := registry.Register(contextUseCase); err != nil {
		t.Fatal(err)
	}
	kernel, err := usecases.NewKernel(registry, service)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	if err := mountUseCasePrivateUIRoutes(shared, nil, cfg, registry, kernel, usecases.Exposure{}, mux); err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/_internal/ui/v1/workspaces/%d/__test/assistant-context", owner.WorkspaceID), nil)
	request.Header.Set("Authorization", "Bearer assistant-route-secret")
	request.AddCookie(&http.Cookie{Name: "session", Value: session.Secret})
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("assistant context route status = %d, body = %s", response.Code, response.Body.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if _, ok := payload["available"]; !ok {
		t.Fatalf("assistant context raw payload = %s", response.Body.String())
	}
}

func TestLegacyPrivateUIRoutesKeepLegacyResponseShapes(t *testing.T) {
	f := newClientAuthorizationFixture(t, identity.Owner, false)
	get := func(path string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.Header.Set("Authorization", "Bearer matrix-service-secret")
		request.AddCookie(&http.Cookie{Name: "session", Value: f.actor.cookies[0].Value})
		response := httptest.NewRecorder()
		f.app.Handler.ServeHTTP(response, request)
		return response
	}

	overviewPath := fmt.Sprintf("/_internal/ui/v1/workspaces/%d/managed-workspaces", f.a.id)
	overview := get(overviewPath)
	if overview.Code != http.StatusOK {
		t.Fatalf("managed overview status = %d, body = %s", overview.Code, overview.Body.String())
	}
	var overviewBody map[string]any
	if err := json.Unmarshal(overview.Body.Bytes(), &overviewBody); err != nil {
		t.Fatal(err)
	}
	if _, wrapped := overviewBody["data"]; wrapped {
		t.Fatalf("managed overview returned registry envelope: %s", overview.Body.String())
	}
	if workspaceID, ok := overviewBody["workspaceId"].(float64); !ok || int64(workspaceID) != int64(f.a.id) {
		t.Fatalf("managed overview workspaceId = %#v, want integer %d", overviewBody["workspaceId"], f.a.id)
	}
	if got := overview.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Fatalf("Cache-Control = %q", got)
	}

	deletionPath := fmt.Sprintf("/_internal/ui/v1/workspaces/%d/settings/deletion", f.a.id)
	deletion := get(deletionPath)
	if deletion.Code != http.StatusConflict || !bytes.Contains(deletion.Body.Bytes(), []byte("workspace-deletion-root")) {
		t.Fatalf("deletion preview fallback = %d %s", deletion.Code, deletion.Body.String())
	}
}

// TestLegacyPrivateUIRoutesAreRegistryBacked checks representative routes
// that previously used the legacy fallback now run through the registry
// adapter with the legacy private UI response shapes and problem codes.
func TestLegacyPrivateUIRoutesAreRegistryBacked(t *testing.T) {
	f := newClientAuthorizationFixture(t, identity.Owner, false)
	clientPath := fmt.Sprintf("/_internal/ui/v1/workspaces/%d/clients/%s/detail", f.a.id, f.a.client.String())

	invalidList := serveMatrixWeb(f.app.Handler, f.actor, matrixRequest{method: http.MethodGet, path: fmt.Sprintf("/_internal/ui/v1/workspaces/%d/clients?limit=0", f.a.id)})
	if invalidList.Code != http.StatusBadRequest || !bytes.Contains(invalidList.Body.Bytes(), []byte(`"code":"invalid-clients-query"`)) {
		t.Fatalf("invalid clients query = %d %s", invalidList.Code, invalidList.Body.String())
	}

	stale := serveMatrixWeb(f.app.Handler, f.actor, matrixRequest{
		method: http.MethodPost, path: clientPath,
		body: fmt.Sprintf(`{"version":%d,"displayName":"Stale"}`, f.a.version+99),
	})
	if stale.Code != http.StatusPreconditionFailed || !bytes.Contains(stale.Body.Bytes(), []byte(`"code":"client-changed"`)) {
		t.Fatalf("stale client update = %d %s", stale.Code, stale.Body.String())
	}

	missing := serveMatrixWeb(f.app.Handler, f.actor, matrixRequest{method: http.MethodGet, path: fmt.Sprintf("/_internal/ui/v1/workspaces/%d/clients/%d/detail", f.a.id, matrixMissingID)})
	if missing.Code != http.StatusNotFound || !bytes.Contains(missing.Body.Bytes(), []byte(`"code":"client-not-found"`)) {
		t.Fatalf("missing client detail = %d %s", missing.Code, missing.Body.String())
	}

	export := serveMatrixWeb(f.app.Handler, f.actor, matrixRequest{method: http.MethodGet, path: fmt.Sprintf("/_internal/ui/v1/workspaces/%d/settings/export", f.a.id)})
	if export.Code != http.StatusOK {
		t.Fatalf("export settings = %d %s", export.Code, export.Body.String())
	}
	var exportBody map[string]any
	if err := json.Unmarshal(export.Body.Bytes(), &exportBody); err != nil {
		t.Fatal(err)
	}
	if _, wrapped := exportBody["data"]; wrapped {
		t.Fatalf("export settings returned registry envelope: %s", export.Body.String())
	}
	if workspaceID, ok := exportBody["workspaceId"].(float64); !ok || int64(workspaceID) != int64(f.a.id) {
		t.Fatalf("export workspaceId = %#v, want integer %d", exportBody["workspaceId"], f.a.id)
	}
}

func TestPrivateUIClientDetailAndManagementProblemContracts(t *testing.T) {
	f := newClientAuthorizationFixture(t, identity.Owner, false)
	newManagedTarget := func(t *testing.T) identity.WorkspaceID {
		t.Helper()
		now := time.Now().UTC().Format(time.RFC3339Nano)
		var target identity.WorkspaceID
		if err := f.app.DB.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, "Managed Target", now).Scan(&target); err != nil {
			t.Fatal(err)
		}
		grants := `{"limits":{"exercise":true,"delegate":false},"features":{"exercise":true,"delegate":false},"connections":{"exercise":true,"delegate":false}}`
		if _, err := f.app.DB.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, target, f.a.id, now, grants); err != nil {
			t.Fatal(err)
		}
		return target
	}

	t.Run("client detail", func(t *testing.T) {
		ctx := context.Background()
		var ownerID identity.UserID
		if err := f.app.DB.QueryRowContext(ctx, `SELECT id FROM users WHERE email = ?`, "owner@example.com").Scan(&ownerID); err != nil {
			t.Fatal(err)
		}
		ownerActor, err := f.app.Identity.Authorize(ctx, ownerID, f.a.id, identity.Permission("engagements:create"))
		if err != nil {
			t.Fatal(err)
		}
		engSvc := engagement.NewService(f.app.DB, config.SQLite, f.app.Identity)
		stage, err := engSvc.CreateStage(ctx, ownerActor, f.a.id, engagement.StageInput{Name: "Discovery", Kind: "open"}, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := engSvc.Create(ctx, ownerActor, f.a.id, engagement.Input{Name: "Website redo", ClientID: f.a.client, StageID: stage.ID}, identity.AuditContext{}); err != nil {
			t.Fatal(err)
		}
		clientPath := fmt.Sprintf("/_internal/ui/v1/workspaces/%d/clients/%s/detail", f.a.id, f.a.client.String())
		detail := serveMatrixWeb(f.app.Handler, f.actor, matrixRequest{method: http.MethodGet, path: clientPath})
		if detail.Code != http.StatusOK {
			t.Fatalf("client detail = %d %s", detail.Code, detail.Body.String())
		}
		var detailBody map[string]any
		if err := json.Unmarshal(detail.Body.Bytes(), &detailBody); err != nil {
			t.Fatal(err)
		}
		if _, wrapped := detailBody["data"]; wrapped {
			t.Fatalf("client detail returned registry envelope: %s", detail.Body.String())
		}
		if workspaceID, ok := detailBody["workspaceId"].(float64); !ok || int64(workspaceID) != int64(f.a.id) {
			t.Fatalf("client detail workspaceId = %#v", detailBody["workspaceId"])
		}
		engagements, _ := detailBody["engagements"].([]any)
		if detailBody["engagementsEnabled"] != true || len(engagements) != 1 || detailBody["hasOpenStage"] != true {
			t.Fatalf("client detail engagements = %#v enabled=%#v hasOpenStage=%#v", detailBody["engagements"], detailBody["engagementsEnabled"], detailBody["hasOpenStage"])
		}
	})

	t.Run("limits", func(t *testing.T) {
		target := newManagedTarget(t)
		limitsPath := fmt.Sprintf("/_internal/ui/v1/workspaces/%d/settings/managed-workspaces/%d/limits", f.a.id, target)
		limits := serveMatrixWeb(f.app.Handler, f.actor, matrixRequest{method: http.MethodGet, path: limitsPath})
		if limits.Code != http.StatusOK {
			t.Fatalf("limits load = %d %s", limits.Code, limits.Body.String())
		}
		var limitsBody map[string]any
		if err := json.Unmarshal(limits.Body.Bytes(), &limitsBody); err != nil {
			t.Fatal(err)
		}
		if limitsBody["workspaceId"] != float64(f.a.id) || limitsBody["targetId"] != float64(target) {
			t.Fatalf("limits identity = %#v", limitsBody)
		}
		invalid := serveMatrixWeb(f.app.Handler, f.actor, matrixRequest{
			method: http.MethodPost, path: limitsPath, body: `{"descendants":"-1","memberships":"1.5","revision":0}`,
		})
		if invalid.Code != http.StatusUnprocessableEntity || !bytes.Contains(invalid.Body.Bytes(), []byte(`"code":"limits-invalid"`)) {
			t.Fatalf("limits invalid = %d %s", invalid.Code, invalid.Body.String())
		}
		var invalidBody struct {
			Fields map[string]string `json:"fields"`
		}
		if err := json.Unmarshal(invalid.Body.Bytes(), &invalidBody); err != nil {
			t.Fatal(err)
		}
		if invalidBody.Fields["descendants"] == "" || invalidBody.Fields["memberships"] == "" {
			t.Fatalf("limits fields = %#v", invalidBody.Fields)
		}
		stale := serveMatrixWeb(f.app.Handler, f.actor, matrixRequest{
			method: http.MethodPost, path: limitsPath, body: `{"descendants":"3","memberships":"","revision":99}`,
		})
		if stale.Code != http.StatusConflict || !bytes.Contains(stale.Body.Bytes(), []byte(`"code":"limits-stale"`)) {
			t.Fatalf("limits stale = %d %s", stale.Code, stale.Body.String())
		}
	})

	t.Run("features", func(t *testing.T) {
		target := newManagedTarget(t)
		featuresPath := fmt.Sprintf("/_internal/ui/v1/workspaces/%d/settings/managed-workspaces/%d/features", f.a.id, target)
		features := serveMatrixWeb(f.app.Handler, f.actor, matrixRequest{method: http.MethodGet, path: featuresPath})
		if features.Code != http.StatusOK || !bytes.Contains(features.Body.Bytes(), []byte(`"features"`)) {
			t.Fatalf("features load = %d %s", features.Code, features.Body.String())
		}
		featureStale := serveMatrixWeb(f.app.Handler, f.actor, matrixRequest{
			method: http.MethodPost, path: featuresPath, body: `{"feature":"clients","restricted":true}`,
		})
		if featureStale.Code != http.StatusConflict || !bytes.Contains(featureStale.Body.Bytes(), []byte(`"code":"managed-feature-stale"`)) {
			t.Fatalf("features missing revision = %d %s", featureStale.Code, featureStale.Body.String())
		}
	})

	t.Run("preset review", func(t *testing.T) {
		reviewPath := fmt.Sprintf("/_internal/ui/v1/workspaces/%d/settings/managed-workspaces/preset-invitations/review", f.a.id)
		review := serveMatrixWeb(f.app.Handler, f.actor, matrixRequest{
			method: http.MethodPost, path: reviewPath,
			body: `{"email":"not-an-email","controls":{"memberships":{"action":"set","value":-1},"connection":"bogus","features":{"bogus":"set"}}}`,
		})
		if review.Code != http.StatusUnprocessableEntity || !bytes.Contains(review.Body.Bytes(), []byte(`"code":"preset-invitation-invalid"`)) {
			t.Fatalf("preset review invalid = %d %s", review.Code, review.Body.String())
		}
		var reviewBody struct {
			Fields map[string]string `json:"fields"`
		}
		if err := json.Unmarshal(review.Body.Bytes(), &reviewBody); err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"email", "memberships", "connection", "features"} {
			if reviewBody.Fields[key] == "" {
				t.Fatalf("preset review fields missing %s: %#v", key, reviewBody.Fields)
			}
		}

		validReview := serveMatrixWeb(f.app.Handler, f.actor, matrixRequest{
			method: http.MethodPost, path: reviewPath,
			body: `{"email":"recipient@example.com","controls":{}}`,
		})
		if validReview.Code != http.StatusOK {
			t.Fatalf("preset review = %d %s", validReview.Code, validReview.Body.String())
		}
		var validReviewBody struct {
			ReviewToken string `json:"reviewToken"`
		}
		if err := json.Unmarshal(validReview.Body.Bytes(), &validReviewBody); err != nil || validReviewBody.ReviewToken == "" {
			t.Fatalf("preset review token = %s %v", validReview.Body.String(), err)
		}
		sendPath := fmt.Sprintf("/_internal/ui/v1/workspaces/%d/settings/managed-workspaces/preset-invitations/send", f.a.id)
		send := serveMatrixWeb(f.app.Handler, f.actor, matrixRequest{
			method: http.MethodPost, path: sendPath,
			body: fmt.Sprintf(`{"email":"recipient@example.com","controls":{},"reviewToken":%q}`, validReviewBody.ReviewToken),
		})
		if send.Code != http.StatusOK {
			t.Fatalf("preset send = %d %s", send.Code, send.Body.String())
		}
		var sendBody map[string]any
		if err := json.Unmarshal(send.Body.Bytes(), &sendBody); err != nil {
			t.Fatal(err)
		}
		link, _ := sendBody["link"].(string)
		if !bytes.HasPrefix([]byte(link), []byte("https://matrix.example/managed-invitations/")) || sendBody["email"] != "recipient@example.com" {
			t.Fatalf("preset send body = %#v", sendBody)
		}
		if _, ok := sendBody["secret"]; ok {
			t.Fatalf("preset send leaked secret: %#v", sendBody)
		}
	})

	t.Run("connections", func(t *testing.T) {
		target := newManagedTarget(t)
		connectionsPath := fmt.Sprintf("/_internal/ui/v1/workspaces/%d/settings/managed-workspaces/%d/connections", f.a.id, target)
		connections := serveMatrixWeb(f.app.Handler, f.actor, matrixRequest{method: http.MethodGet, path: connectionsPath})
		if connections.Code != http.StatusOK {
			t.Fatalf("connections load = %d %s", connections.Code, connections.Body.String())
		}
		var connectionsBody map[string]any
		if err := json.Unmarshal(connections.Body.Bytes(), &connectionsBody); err != nil {
			t.Fatal(err)
		}
		if connectionsBody["workspaceId"] != float64(f.a.id) || connectionsBody["targetId"] != float64(target) {
			t.Fatalf("connections identity = %#v", connectionsBody)
		}
	})

	t.Run("grants", func(t *testing.T) {
		target := newManagedTarget(t)
		grantsPath := fmt.Sprintf("/_internal/ui/v1/workspaces/%d/settings/managed-workspaces/%d/grants", f.a.id, target)
		grantsResponse := serveMatrixWeb(f.app.Handler, f.actor, matrixRequest{method: http.MethodGet, path: grantsPath})
		if grantsResponse.Code != http.StatusOK {
			t.Fatalf("grants load = %d %s", grantsResponse.Code, grantsResponse.Body.String())
		}
		var grantsBody map[string]any
		if err := json.Unmarshal(grantsResponse.Body.Bytes(), &grantsBody); err != nil {
			t.Fatal(err)
		}
		if grantsBody["workspaceId"] != float64(f.a.id) || grantsBody["targetId"] != float64(target) || grantsBody["managingWorkspaceId"] != float64(f.a.id) {
			t.Fatalf("grants identity = %#v", grantsBody)
		}
		if _, ok := grantsBody["pending"]; !ok || grantsBody["pending"] != nil {
			t.Fatalf("grants pending = %#v, want null", grantsBody["pending"])
		}
		narrowed := `{"limits":{"exercise":false,"delegate":false},"features":{"exercise":true,"delegate":false},"connections":{"exercise":true,"delegate":false}}`
		preview := serveMatrixWeb(f.app.Handler, f.actor, matrixRequest{method: http.MethodPost, path: grantsPath + "/preview", body: `{"revision":0,"grants":` + narrowed + `}`})
		if preview.Code != http.StatusOK {
			t.Fatalf("grants preview = %d %s", preview.Code, preview.Body.String())
		}
		applied := serveMatrixWeb(f.app.Handler, f.actor, matrixRequest{
			method: http.MethodPost, path: grantsPath + "/apply",
			body: `{"revision":9,"grants":` + narrowed + `,"reviewToken":"bogus"}`,
		})
		if applied.Code != http.StatusConflict || !bytes.Contains(applied.Body.Bytes(), []byte(`"code":"grants-stale"`)) {
			t.Fatalf("grants stale apply = %d %s", applied.Code, applied.Body.String())
		}
	})
}

func TestPrivateUIDeletionAndExportContractsThroughRegistry(t *testing.T) {
	f := newClientAuthorizationFixture(t, identity.Owner, false)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var parent identity.WorkspaceID
	if err := f.app.DB.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, "Manager", now).Scan(&parent); err != nil {
		t.Fatal(err)
	}
	if _, err := f.app.DB.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, ?)`, f.a.id, parent, now); err != nil {
		t.Fatal(err)
	}
	base := fmt.Sprintf("/_internal/ui/v1/workspaces/%d/settings/deletion", f.a.id)
	preview := serveMatrixWeb(f.app.Handler, f.actor, matrixRequest{method: http.MethodGet, path: base})
	if preview.Code != http.StatusOK {
		t.Fatalf("deletion preview = %d %s", preview.Code, preview.Body.String())
	}
	var previewBody map[string]any
	if err := json.Unmarshal(preview.Body.Bytes(), &previewBody); err != nil {
		t.Fatal(err)
	}
	if previewBody["workspaceId"] != float64(f.a.id) {
		t.Fatalf("deletion preview = %#v", previewBody)
	}
	token, _ := previewBody["consequenceToken"].(string)
	if token == "" {
		t.Fatalf("deletion consequence token missing: %#v", previewBody)
	}
	past := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	badSchedule := serveMatrixWeb(f.app.Handler, f.actor, matrixRequest{
		method: http.MethodPost, path: base + "/schedule",
		body: `{"confirm":true,"consequenceToken":"` + token + `","at":"` + past + `"}`,
	})
	if badSchedule.Code != http.StatusUnprocessableEntity || !bytes.Contains(badSchedule.Body.Bytes(), []byte(`"code":"invalid-deletion"`)) {
		t.Fatalf("past deletion schedule = %d %s", badSchedule.Code, badSchedule.Body.String())
	}
	unconfirmed := serveMatrixWeb(f.app.Handler, f.actor, matrixRequest{
		method: http.MethodPost, path: base + "/delete",
		body: `{"confirm":false,"consequenceToken":"` + token + `"}`,
	})
	if unconfirmed.Code != http.StatusUnprocessableEntity || !bytes.Contains(unconfirmed.Body.Bytes(), []byte(`"code":"confirmation-required"`)) {
		t.Fatalf("unconfirmed deletion = %d %s", unconfirmed.Code, unconfirmed.Body.String())
	}
	future := time.Now().UTC().Add(48 * time.Hour).Format(time.RFC3339)
	scheduled := serveMatrixWeb(f.app.Handler, f.actor, matrixRequest{
		method: http.MethodPost, path: base + "/schedule",
		body: `{"confirm":true,"consequenceToken":"` + token + `","at":"` + future + `"}`,
	})
	if scheduled.Code != http.StatusOK {
		t.Fatalf("deletion schedule = %d %s", scheduled.Code, scheduled.Body.String())
	}
	var scheduleBody map[string]any
	if err := json.Unmarshal(scheduled.Body.Bytes(), &scheduleBody); err != nil {
		t.Fatal(err)
	}
	if scheduleBody["workspaceId"] != float64(f.a.id) || scheduleBody["scheduled"] != true {
		t.Fatalf("deletion schedule body = %#v", scheduleBody)
	}
	canceled := serveMatrixWeb(f.app.Handler, f.actor, matrixRequest{method: http.MethodPost, path: base + "/cancel", body: `{}`})
	if canceled.Code != http.StatusOK || !bytes.Contains(canceled.Body.Bytes(), []byte(`"canceled":true`)) {
		t.Fatalf("deletion cancel = %d %s", canceled.Code, canceled.Body.String())
	}

	exportDownloadPath := fmt.Sprintf("/_internal/ui/v1/workspaces/%d/settings/export/download", f.a.id)
	download := serveMatrixWeb(f.app.Handler, f.actor, matrixRequest{method: http.MethodGet, path: exportDownloadPath})
	if download.Code != http.StatusOK {
		t.Fatalf("export download = %d %s", download.Code, download.Body.String())
	}
	if download.Header().Get("Content-Disposition") != `attachment; filename="workspace-export.json"` ||
		download.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("export download headers = %v", download.Header())
	}
	var exportBody map[string]any
	if err := json.Unmarshal(download.Body.Bytes(), &exportBody); err != nil || exportBody["formatVersion"] == nil {
		t.Fatalf("export download body = %s %v", download.Body.String(), err)
	}
	for _, key := range []string{"currencies", "catalogEntries", "schedulingResources", "schedulingBookings", "transactions", "files"} {
		if _, ok := exportBody[key]; !ok {
			t.Fatalf("export missing %s", key)
		}
	}
	if _, err := f.app.DB.Exec(`WITH RECURSIVE n(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM n WHERE x<1001)
		INSERT INTO audit_events (event_type, auth_method, workspace_id, target_type, action, outcome, metadata, created_at)
		SELECT 'fixture.limit', 'test', ?, 'workspace', 'fixture', 'success', '{}', '2026-01-01T00:00:00Z' FROM n`, f.a.id); err != nil {
		t.Fatal(err)
	}
	limited := serveMatrixWeb(f.app.Handler, f.actor, matrixRequest{method: http.MethodGet, path: exportDownloadPath})
	if limited.Code != http.StatusConflict || !bytes.Contains(limited.Body.Bytes(), []byte(`"code":"export-limit"`)) || bytes.Contains(limited.Body.Bytes(), []byte(`"catalogEntries"`)) {
		t.Fatalf("over-limit download = %d %s", limited.Code, limited.Body.String())
	}
	viewer := newClientAuthorizationFixture(t, identity.Viewer, false)
	viewerExport := serveMatrixWeb(viewer.app.Handler, viewer.actor, matrixRequest{method: http.MethodGet, path: fmt.Sprintf("/_internal/ui/v1/workspaces/%d/settings/export", viewer.a.id)})
	if viewerExport.Code != http.StatusForbidden || !bytes.Contains(viewerExport.Body.Bytes(), []byte(`"code":"workspace-export-denied"`)) {
		t.Fatalf("viewer export = %d %s", viewerExport.Code, viewerExport.Body.String())
	}
}

func TestCatalogMissingStartupDescriptorsCannotFallThrough(t *testing.T) {
	f := newClientAuthorizationFixture(t, identity.Owner, false)
	path := fmt.Sprintf("/_internal/ui/v1/workspaces/%d/catalog", f.a.id)
	created := serveMatrixWeb(f.app.Handler, f.actor, matrixRequest{
		method: http.MethodPost, path: path, body: `{"name":"Startup missing","price":{"currency":"USD"}}`,
	})
	var entry struct {
		ID string `json:"id"`
	}
	if created.Code != http.StatusCreated || json.Unmarshal(created.Body.Bytes(), &entry) != nil || entry.ID == "" {
		t.Fatalf("seed entry = %d %s", created.Code, created.Body.String())
	}

	registry := usecases.NewRegistry()
	kernel, err := usecases.NewKernel(registry, f.app.Identity)
	if err != nil {
		t.Fatal(err)
	}
	exposure := usecases.Exposure{}
	mux := http.NewServeMux()
	mux.Handle("/_internal/ui/v1/", uiapi.New(f.app.Identity, "matrix-service-secret", "https://matrix.example",
		uiapi.WithCatalog(catalog.NewService(f.app.DB, f.app.Identity, nil), currency.NewService(f.app.DB, f.app.Identity)),
		uiapi.WithUseCaseExposure(func(id string) bool {
			descriptor, ok := registry.Get(id)
			return ok && exposure.Allows(registry, descriptor, usecases.SurfacePrivateUI)
		})))
	cfg := config.RootConfig{PrivateUIServiceCredential: "matrix-service-secret"}
	cfg.PublicURL = "https://matrix.example"
	if err := mountUseCasePrivateUIRoutes(&base.Services{Identity: f.app.Identity}, nil, cfg, registry, kernel, exposure, mux); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ suffix, body string }{
		{"/archive", `{"archived":true}`},
		{"/archive", `{"archived":false}`},
		{"/unarchive", `{}`},
	} {
		rec := serveMatrixWeb(mux, f.actor, matrixRequest{method: http.MethodPost, path: path + "/" + entry.ID + test.suffix, body: test.body})
		if rec.Code != http.StatusNotFound {
			t.Errorf("missing descriptor %s %s = %d, want 404", test.suffix, test.body, rec.Code)
		}
	}
	var active bool
	if err := f.app.DB.QueryRow(`SELECT archived_at IS NULL FROM catalog_entries WHERE workspace_id = ? AND name = ?`, f.a.id, "Startup missing").Scan(&active); err != nil {
		t.Fatal(err)
	}
	if !active {
		t.Fatal("missing descriptor changed catalog entry")
	}
}

func TestCatalogPageAndIndependentArchiveExposure(t *testing.T) {
	for _, disabled := range []string{"", "catalog_archive", "catalog_unarchive"} {
		t.Run(disabled, func(t *testing.T) {
			if disabled != "" {
				t.Setenv("USECASE_EXPOSURE_JSON", fmt.Sprintf(`{"disabledUseCases":[%q]}`, disabled))
			}
			f := newClientAuthorizationFixture(t, identity.Owner, false)
			base := fmt.Sprintf("/_internal/ui/v1/workspaces/%d/catalog", f.a.id)
			request := func(method, path, body string) *httptest.ResponseRecorder {
				return serveMatrixWeb(f.app.Handler, f.actor, matrixRequest{method: method, path: path, body: body})
			}
			page := request(http.MethodGet, base+"/context", "")
			var context struct {
				CanArchive bool `json:"canArchive"`
				CanRestore bool `json:"canRestore"`
				Entries    []struct {
					ID       string `json:"id"`
					Archived bool   `json:"archived"`
				} `json:"entries"`
				Currencies []struct {
					Code string `json:"code"`
				} `json:"currencies"`
			}
			if page.Code != http.StatusOK || json.Unmarshal(page.Body.Bytes(), &context) != nil || len(context.Currencies) == 0 {
				t.Fatalf("catalog context = %d %s", page.Code, page.Body.String())
			}
			if context.CanArchive != (disabled != "catalog_archive") || context.CanRestore != (disabled != "catalog_unarchive") {
				t.Fatalf("archive facts = %+v", context)
			}
			created := request(http.MethodPost, base, fmt.Sprintf(`{"name":"Visit","price":{"currency":%q}}`, context.Currencies[0].Code))
			var entry struct {
				ID string `json:"id"`
			}
			if created.Code != http.StatusCreated || json.Unmarshal(created.Body.Bytes(), &entry) != nil || entry.ID == "" {
				t.Fatalf("create catalog = %d %s", created.Code, created.Body.String())
			}
			path := base + "/" + entry.ID
			if disabled == "" {
				incorrect := request(http.MethodPost, path+"/archive", `{"archived":false}`)
				if incorrect.Code < 400 {
					t.Fatalf("restore request archived entry: %d %s", incorrect.Code, incorrect.Body.String())
				}
				page = request(http.MethodGet, base+"/context", "")
				if page.Code != http.StatusOK || json.Unmarshal(page.Body.Bytes(), &context) != nil || len(context.Entries) != 1 || context.Entries[0].Archived {
					t.Fatalf("rejected restore changed catalog: %d %s", page.Code, page.Body.String())
				}
			}
			archive := request(http.MethodPost, path+"/archive", `{"archived":true}`)
			if disabled == "catalog_archive" {
				if archive.Code != http.StatusNotFound {
					t.Fatalf("disabled archive = %d %s", archive.Code, archive.Body.String())
				}
				if _, err := f.app.DB.Exec(`UPDATE catalog_entries SET archived_at = '2026-01-01T00:00:00Z' WHERE workspace_id = ? AND name = 'Visit'`, f.a.id); err != nil {
					t.Fatal(err)
				}
			} else if archive.Code != http.StatusOK {
				t.Fatalf("archive = %d %s", archive.Code, archive.Body.String())
			}
			restore := request(http.MethodPost, path+"/unarchive", `{}`)
			if disabled == "catalog_unarchive" {
				if restore.Code != http.StatusNotFound {
					t.Fatalf("disabled restore = %d %s", restore.Code, restore.Body.String())
				}
				return
			}
			if restore.Code != http.StatusOK {
				t.Fatalf("restore = %d %s", restore.Code, restore.Body.String())
			}
			page = request(http.MethodGet, base+"/context", "")
			if page.Code != http.StatusOK || json.Unmarshal(page.Body.Bytes(), &context) != nil || len(context.Entries) != 1 || context.Entries[0].Archived {
				t.Fatalf("restored catalog = %d %s", page.Code, page.Body.String())
			}
		})
	}
}

func TestCatalogPageConcealsDisabledData(t *testing.T) {
	for _, tc := range []struct {
		disabled     string
		canRead      bool
		canCreate    bool
		wantEntries  int
		wantCurrency bool
	}{
		{"catalog_list", false, true, 0, true},
		{"currency_settings_get", true, false, 1, false},
	} {
		t.Run(tc.disabled, func(t *testing.T) {
			t.Setenv("USECASE_EXPOSURE_JSON", fmt.Sprintf(`{"disabledUseCases":[%q]}`, tc.disabled))
			f := newClientAuthorizationFixture(t, identity.Owner, false)
			base := fmt.Sprintf("/_internal/ui/v1/workspaces/%d/catalog", f.a.id)
			created := serveMatrixWeb(f.app.Handler, f.actor, matrixRequest{method: http.MethodPost, path: base, body: `{"name":"Visible offering","price":{"currency":"USD"}}`})
			if created.Code != http.StatusCreated {
				t.Fatalf("create catalog = %d %s", created.Code, created.Body.String())
			}
			page := serveMatrixWeb(f.app.Handler, f.actor, matrixRequest{method: http.MethodGet, path: base + "/context"})
			var context struct {
				CanRead    bool              `json:"canRead"`
				CanCreate  bool              `json:"canCreate"`
				Entries    []json.RawMessage `json:"entries"`
				Currencies []json.RawMessage `json:"currencies"`
			}
			if page.Code != http.StatusOK || json.Unmarshal(page.Body.Bytes(), &context) != nil {
				t.Fatalf("catalog context = %d %s", page.Code, page.Body.String())
			}
			if context.CanRead != tc.canRead || context.CanCreate != tc.canCreate || len(context.Entries) != tc.wantEntries || (len(context.Currencies) > 0) != tc.wantCurrency {
				t.Fatalf("catalog exposure context = %s", page.Body.String())
			}
		})
	}
}

func TestPageContextsReaderAndDenied(t *testing.T) {
	viewer := newClientAuthorizationFixture(t, identity.Owner, false)
	ctx := context.Background()
	var ownerID, readerID identity.UserID
	if err := viewer.app.DB.QueryRowContext(ctx, `SELECT user_id FROM workspace_members WHERE workspace_id = ? AND role = 'owner'`, viewer.a.id).Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	owner, err := viewer.app.Identity.Authorize(ctx, ownerID, viewer.a.id, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := viewer.app.DB.ExecContext(ctx, `INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, 'page-reader', 1, 'Page reader', '[]', '[{"Permission":"catalog_entries:read"},{"Permission":"prices:read"},{"Permission":"currencies:read"},{"Permission":"scheduling_resources:read"},{"Permission":"working_hours:read"},{"Permission":"bookings:read"}]')`, viewer.a.id); err != nil {
		t.Fatal(err)
	}
	if err := viewer.app.DB.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES ('page-reader@example.com', '2026-01-01T00:00:00Z') RETURNING id`).Scan(&readerID); err != nil {
		t.Fatal(err)
	}
	if err := viewer.app.Identity.AddMember(ctx, owner, readerID, identity.Member, identity.AuditContext{}, "page-reader"); err != nil {
		t.Fatal(err)
	}
	session, err := viewer.app.Identity.CreateSession(ctx, readerID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	viewer.actor = matrixActor{cookies: []*http.Cookie{{Name: "session", Value: session.Secret}}, csrf: session.CSRFSecret}
	for _, page := range []struct {
		name       string
		createBody string
		readFact   string
		writeFact  string
	}{
		{"catalog", `{"name":"Denied","price":{"currency":"USD"}}`, "canRead", "canCreate"},
		{"scheduling", `{"name":"Denied"}`, "canReadResources", "canCreateResource"},
	} {
		t.Run(page.name, func(t *testing.T) {
			base := fmt.Sprintf("/_internal/ui/v1/workspaces/%d/%s", viewer.a.id, page.name)
			response := serveMatrixWeb(viewer.app.Handler, viewer.actor, matrixRequest{method: http.MethodGet, path: base + "/context"})
			var body map[string]any
			if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &body) != nil || body[page.readFact] != true || body[page.writeFact] != false {
				t.Fatalf("reader context = %d %s", response.Code, response.Body.String())
			}
			denied := serveMatrixWeb(viewer.app.Handler, viewer.actor, matrixRequest{method: http.MethodPost, path: base, body: page.createBody})
			if denied.Code != http.StatusForbidden {
				t.Fatalf("reader create = %d %s", denied.Code, denied.Body.String())
			}
			noCredential := httptest.NewRequest(http.MethodGet, base+"/context", nil)
			noCredential.AddCookie(&http.Cookie{Name: "session", Value: viewer.actor.cookies[0].Value})
			missing := httptest.NewRecorder()
			viewer.app.Handler.ServeHTTP(missing, noCredential)
			if missing.Code != http.StatusUnauthorized {
				t.Fatalf("context without service credential = %d", missing.Code)
			}
		})
	}
	outsider := newClientAuthorizationFixture(t, identity.Owner, true)
	for _, page := range []string{"catalog", "scheduling"} {
		path := fmt.Sprintf("/_internal/ui/v1/workspaces/%d/%s/context", outsider.a.id, page)
		response := serveMatrixWeb(outsider.app.Handler, outsider.bAdmin, matrixRequest{method: http.MethodGet, path: path})
		if response.Code != http.StatusForbidden && response.Code != http.StatusNotFound {
			t.Fatalf("outsider %s context = %d %s", page, response.Code, response.Body.String())
		}
	}
}

func TestSchedulingPageIndependentActionExposure(t *testing.T) {
	for _, tc := range []struct {
		disabled string
		field    string
		other    string
		suffix   string
		body     string
	}{
		{"scheduling_hours_set", "canUpdateHours", "canUpdateTimeZone", "/{resource}/working-hours", `{"hours":[]}`},
		{"scheduling_timezone_set", "canUpdateTimeZone", "canUpdateHours", "/time-zone", `{"timeZone":"UTC"}`},
		{"scheduling_booking_move", "canMoveBooking", "canSetBookingStatus", "/{resource}/bookings/missing/move", `{"start":"2026-07-13T10:00"}`},
		{"scheduling_booking_status_set", "canSetBookingStatus", "canMoveBooking", "/{resource}/bookings/missing/status", `{"status":"cancelled"}`},
	} {
		t.Run(tc.disabled, func(t *testing.T) {
			t.Setenv("USECASE_EXPOSURE_JSON", fmt.Sprintf(`{"disabledUseCases":[%q]}`, tc.disabled))
			f := newClientAuthorizationFixture(t, identity.Owner, false)
			base := fmt.Sprintf("/_internal/ui/v1/workspaces/%d/scheduling", f.a.id)
			page := serveMatrixWeb(f.app.Handler, f.actor, matrixRequest{method: http.MethodGet, path: base + "/context"})
			var context map[string]any
			if page.Code != http.StatusOK || json.Unmarshal(page.Body.Bytes(), &context) != nil {
				t.Fatalf("scheduling context = %d %s", page.Code, page.Body.String())
			}
			if context[tc.field] != false || context[tc.other] != true {
				t.Fatalf("scheduling action facts = %s", page.Body.String())
			}
			created := serveMatrixWeb(f.app.Handler, f.actor, matrixRequest{method: http.MethodPost, path: base, body: `{"name":"Staff","userId":null}`})
			var resource struct {
				ID string `json:"id"`
			}
			if created.Code != http.StatusCreated || json.Unmarshal(created.Body.Bytes(), &resource) != nil || resource.ID == "" {
				t.Fatalf("create resource = %d %s", created.Code, created.Body.String())
			}
			disabledPath := base + strings.ReplaceAll(tc.suffix, "{resource}", resource.ID)
			denied := serveMatrixWeb(f.app.Handler, f.actor, matrixRequest{method: http.MethodPost, path: disabledPath, body: tc.body})
			if denied.Code != http.StatusNotFound {
				t.Fatalf("disabled operation = %d %s", denied.Code, denied.Body.String())
			}
			page = serveMatrixWeb(f.app.Handler, f.actor, matrixRequest{method: http.MethodGet, path: base + "/context"})
			if page.Code != http.StatusOK || json.Unmarshal(page.Body.Bytes(), &context) != nil {
				t.Fatalf("populated scheduling context = %d %s", page.Code, page.Body.String())
			}
			resources, ok := context["resources"].([]any)
			if !ok || len(resources) != 1 {
				t.Fatalf("populated scheduling context = %s", page.Body.String())
			}
		})
	}
}

func TestRestrictedCatalogOwnerRecoveryRespectsExposure(t *testing.T) {
	for _, disabled := range []bool{false, true} {
		t.Run(fmt.Sprintf("disabled=%t", disabled), func(t *testing.T) {
			if disabled {
				t.Setenv("USECASE_EXPOSURE_JSON", `{"disabledUseCases":["catalog_delete"]}`)
			}
			f := newClientAuthorizationFixture(t, identity.Owner, false)
			ctx := context.Background()
			audit := identity.AuditContext{}
			var ownerID identity.UserID
			if err := f.app.DB.QueryRowContext(ctx, `SELECT user_id FROM workspace_members WHERE workspace_id = ? AND role = 'owner'`, f.a.id).Scan(&ownerID); err != nil {
				t.Fatal(err)
			}
			owner, err := f.app.Identity.Authorize(ctx, ownerID, f.a.id, identity.WorkspaceUpdate)
			if err != nil {
				t.Fatal(err)
			}
			viewerID := matrixInvite(t, f.app.Identity, ownerID, f.a.id, "catalog-viewer@example.com", identity.Viewer)
			viewer := matrixSignIn(t, f.app.Identity, viewerID, f.a.id)
			token, err := f.app.Identity.CreateAPIToken(ctx, owner, "without catalog deletion", []identity.Permission{identity.ResourcesWrite}, nil, audit)
			if err != nil {
				t.Fatal(err)
			}
			base := fmt.Sprintf("/_internal/ui/v1/workspaces/%d/catalog", f.a.id)
			created := serveMatrixWeb(f.app.Handler, f.actor, matrixRequest{method: http.MethodPost, path: base, body: `{"name":"Recovery","price":{"currency":"USD"}}`})
			var entry struct {
				ID string `json:"id"`
			}
			if created.Code != http.StatusCreated || json.Unmarshal(created.Body.Bytes(), &entry) != nil || entry.ID == "" {
				t.Fatalf("create catalog = %d %s", created.Code, created.Body.String())
			}
			managerID, err := f.app.Identity.CreateWorkspace(ctx, owner, identity.WorkspaceCreateInput{Name: "Manager"}, audit)
			if err != nil {
				t.Fatal(err)
			}
			manager, err := f.app.Identity.Authorize(ctx, ownerID, managerID, identity.WorkspaceUpdate)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.app.DB.ExecContext(ctx, `INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, f.a.id, managerID, time.Now().UTC().Format(time.RFC3339Nano), `{"features":{"exercise":true}}`); err != nil {
				t.Fatal(err)
			}
			f.app.Identity.SetWorkspaceMode(config.WorkspaceModeSingle)
			if err := f.app.Identity.SetManagedFeatureRestriction(ctx, manager, f.a.id, "catalog", true, audit); err != nil {
				t.Fatal(err)
			}
			target := base + "/" + entry.ID + "/delete"
			if !disabled {
				rest := serveMatrixREST(f.app.Handler, matrixActor{token: token.Secret}, matrixRequest{method: http.MethodDelete, path: restBase(f.a) + "/catalog/" + entry.ID})
				if rest.Code != http.StatusForbidden {
					t.Fatalf("token without delete scope = %d %s", rest.Code, rest.Body.String())
				}
				noCSRF := httptest.NewRequest(http.MethodPost, target, strings.NewReader(`{"confirm":true}`))
				noCSRF.Header.Set("Authorization", "Bearer matrix-service-secret")
				noCSRF.Header.Set("Origin", "https://matrix.example")
				noCSRF.AddCookie(&http.Cookie{Name: "session", Value: f.actor.cookies[0].Value})
				noCSRFResponse := httptest.NewRecorder()
				f.app.Handler.ServeHTTP(noCSRFResponse, noCSRF)
				if noCSRFResponse.Code != http.StatusForbidden {
					t.Fatalf("owner deletion without CSRF = %d %s", noCSRFResponse.Code, noCSRFResponse.Body.String())
				}
			}
			denied := serveMatrixWeb(f.app.Handler, viewer, matrixRequest{method: http.MethodPost, path: target, body: `{"confirm":true}`})
			if denied.Code != http.StatusForbidden && !(disabled && denied.Code == http.StatusNotFound) {
				t.Fatalf("viewer deletion = %d %s", denied.Code, denied.Body.String())
			}
			response := serveMatrixWeb(f.app.Handler, f.actor, matrixRequest{method: http.MethodPost, path: target, body: `{"confirm":true}`})
			want := http.StatusOK
			if disabled {
				want = http.StatusNotFound
			}
			if response.Code != want {
				t.Fatalf("owner deletion = %d %s, want %d", response.Code, response.Body.String(), want)
			}
			var count int
			if err := f.app.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM catalog_entries WHERE workspace_id = ? AND name = 'Recovery'`, f.a.id).Scan(&count); err != nil {
				t.Fatal(err)
			}
			if (count == 0) == disabled {
				t.Fatalf("entry count after deletion = %d, disabled=%t", count, disabled)
			}
		})
	}
}
