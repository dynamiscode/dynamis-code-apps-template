package uiapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func selectionSession(t *testing.T, service *identity.Service) identity.NewSession {
	t.Helper()
	owner, err := service.BootstrapFirstOwner(context.Background(), identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "First",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	session, err := service.CreateSession(context.Background(), owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	return session
}

func selectionRequest(handler http.Handler, method, path string, session identity.NewSession, csrf, body string) *httptest.ResponseRecorder {
	var reader *strings.Reader
	if body != "" {
		reader = strings.NewReader(body)
	} else {
		reader = strings.NewReader("")
	}
	request := httptest.NewRequest(method, prefix+path, reader)
	request.Header.Set("Authorization", "Bearer service-secret")
	request.Header.Set("Origin", "https://app.example")
	if csrf != "" {
		request.Header.Set("X-CSRF-Token", csrf)
	}
	if session.Secret != "" {
		request.AddCookie(&http.Cookie{Name: "session", Value: session.Secret})
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func TestShellContextReportsWorkspaceCreationFact(t *testing.T) {
	service, _ := testIdentity(t)
	session := selectionSession(t, service)
	handler := New(service, "service-secret", "https://app.example")

	response := selectionRequest(handler, http.MethodGet, "/shell-context", session, "", "")
	if response.Code != http.StatusOK {
		t.Fatalf("shell-context status = %d, want 200", response.Code)
	}
	var shell struct {
		CanCreateWorkspace    bool `json:"canCreateWorkspace"`
		MultiWorkspaceEnabled bool `json:"multiWorkspaceEnabled"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &shell); err != nil {
		t.Fatal(err)
	}
	if !shell.CanCreateWorkspace {
		t.Fatal("canCreateWorkspace = false, want true for an unrestricted creator")
	}
	if !shell.MultiWorkspaceEnabled {
		t.Fatal("multiWorkspaceEnabled = false, want true in multi-workspace mode")
	}

	service.SetWorkspaceMode(config.WorkspaceModeSingle)
	response = selectionRequest(handler, http.MethodGet, "/shell-context", session, "", "")
	if response.Code != http.StatusOK {
		t.Fatalf("shell-context (single mode) status = %d, want 200", response.Code)
	}
	if err := json.Unmarshal(response.Body.Bytes(), &shell); err != nil {
		t.Fatal(err)
	}
	if shell.CanCreateWorkspace {
		t.Fatal("canCreateWorkspace = true, want false in single-workspace mode")
	}
	if shell.MultiWorkspaceEnabled {
		t.Fatal("multiWorkspaceEnabled = true, want false in single-workspace mode")
	}
}

func TestCreateWorkspaceRequiresSessionAndCSRFThenCreatesMemberWorkspace(t *testing.T) {
	service, _ := testIdentity(t)
	session := selectionSession(t, service)
	handler := New(service, "service-secret", "https://app.example")
	body := `{"name":"Second studio","locale":"en"}`

	if response := selectionRequest(handler, http.MethodPost, "/workspaces", identity.NewSession{}, session.CSRFSecret, body); response.Code != http.StatusUnauthorized {
		t.Fatalf("no-session status = %d, want 401", response.Code)
	}
	if response := selectionRequest(handler, http.MethodPost, "/workspaces", session, "", body); response.Code != http.StatusForbidden {
		t.Fatalf("no-csrf status = %d, want 403", response.Code)
	}

	response := selectionRequest(handler, http.MethodPost, "/workspaces", session, session.CSRFSecret, body)
	if response.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s, want 201", response.Code, response.Body.String())
	}
	var created struct {
		WorkspaceID int64 `json:"workspaceId"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.WorkspaceID <= 0 {
		t.Fatalf("workspaceId = %d, want positive", created.WorkspaceID)
	}
	summaries, err := service.ListWorkspaces(context.Background(), session.UserID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, summary := range summaries {
		if int64(summary.ID) == created.WorkspaceID && summary.Name == "Second studio" {
			found = true
		}
	}
	if !found {
		t.Fatalf("created workspace not in member list: %+v", summaries)
	}
}

func TestCreateWorkspaceRefusesInSingleWorkspaceMode(t *testing.T) {
	service, _ := testIdentity(t)
	session := selectionSession(t, service)
	service.SetWorkspaceMode(config.WorkspaceModeSingle)
	handler := New(service, "service-secret", "https://app.example")

	response := selectionRequest(handler, http.MethodPost, "/workspaces", session, session.CSRFSecret, `{"name":"Nope","locale":"en"}`)
	if response.Code != http.StatusForbidden {
		t.Fatalf("status = %d, body = %s, want 403", response.Code, response.Body.String())
	}
}
