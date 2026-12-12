package uiapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestWorkspaceSettingsLandingReturnsGoPermissionFacts(t *testing.T) {
	service, db := testIdentity(t)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	handler := New(service, "service-secret", "https://app.example")
	get := func(userSession, target string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(http.MethodGet, prefix+target, nil)
		request.Header.Set("Authorization", "Bearer service-secret")
		if userSession != "" {
			request.AddCookie(&http.Cookie{Name: "session", Value: userSession})
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		return response
	}
	path := "/workspaces/" + strconv.FormatInt(int64(owner.WorkspaceID), 10) + "/settings"

	response := get(session.Secret, path)
	if response.Code != http.StatusOK {
		t.Fatalf("owner settings status = %d: %s", response.Code, response.Body.String())
	}
	var landing struct {
		WorkspaceID   int64    `json:"workspaceId"`
		WorkspaceName string   `json:"workspaceName"`
		Role          string   `json:"role"`
		Permissions   []string `json:"permissions"`
		Features      struct {
			Clients      bool `json:"clients"`
			Transactions bool `json:"transactions"`
			Files        bool `json:"files"`
		} `json:"features"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &landing); err != nil {
		t.Fatal(err)
	}
	if landing.WorkspaceID != int64(owner.WorkspaceID) || landing.WorkspaceName != "Alpha" || landing.Role != string(identity.Owner) {
		t.Fatalf("landing identity: %+v", landing)
	}
	permissions := map[string]bool{}
	for _, permission := range landing.Permissions {
		permissions[permission] = true
	}
	for _, want := range []string{"workspace:read", "members:read", "audit:read", "roles:read"} {
		if !permissions[want] {
			t.Fatalf("owner permissions missing %q: %v", want, landing.Permissions)
		}
	}
	if !landing.Features.Clients || !landing.Features.Transactions || !landing.Features.Files {
		t.Fatalf("unmanaged workspace features should be available: %+v", landing.Features)
	}

	if response := get(session.Secret, "/workspaces/999999/settings"); response.Code != http.StatusForbidden {
		t.Fatalf("non-member status = %d, want 403", response.Code)
	}
	if response := get("", path); response.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out status = %d, want 401", response.Code)
	}
	if response := get(session.Secret, "/workspaces/0/settings"); response.Code != http.StatusBadRequest {
		t.Fatalf("invalid workspace status = %d, want 400", response.Code)
	}

	viewerID := insertHomeViewer(t, db, owner.WorkspaceID, "viewer@example.com", []identity.Permission{identity.WorkspaceRead})
	viewerSession, err := service.CreateSession(ctx, viewerID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	response = get(viewerSession.Secret, path)
	if response.Code != http.StatusOK {
		t.Fatalf("viewer settings status = %d: %s", response.Code, response.Body.String())
	}
	if err := json.Unmarshal(response.Body.Bytes(), &landing); err != nil {
		t.Fatal(err)
	}
	for _, permission := range landing.Permissions {
		if permission == "members:read" || permission == "audit:read" {
			t.Fatalf("viewer permissions leaked %q: %v", permission, landing.Permissions)
		}
	}
}
