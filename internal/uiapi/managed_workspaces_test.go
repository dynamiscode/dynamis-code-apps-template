package uiapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

type managedWorkspaceJSON struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Locale string `json:"locale"`
}

type managedInvitationJSON struct {
	ID              int64     `json:"id"`
	Email           string    `json:"email"`
	Status          string    `json:"status"`
	ExpiresAt       time.Time `json:"expiresAt"`
	DeliveryFailed  bool      `json:"deliveryFailed"`
	DeliveryUnknown bool      `json:"deliveryUnknown"`
}

func TestManagedWorkspacesOverviewGateAndLists(t *testing.T) {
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
	stamp := func(v time.Time) string { return v.UTC().Format("2006-01-02T15:04:05.000000000Z") }
	now := time.Now().UTC()
	insertWorkspace := func(name string, manager identity.WorkspaceID) identity.WorkspaceID {
		t.Helper()
		var id identity.WorkspaceID
		if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, name, stamp(now)).Scan(&id); err != nil {
			t.Fatal(err)
		}
		grants := `{"limits":{"exercise":true,"delegate":true},"features":{"exercise":true,"delegate":true},"connections":{"exercise":true,"delegate":true}}`
		if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, id, manager, stamp(now), grants); err != nil {
			t.Fatal(err)
		}
		return id
	}
	middle := insertWorkspace("Middle", owner.WorkspaceID)
	leaf := insertWorkspace("Leaf", middle)
	if _, err := db.Exec(`INSERT INTO managed_workspace_invitations (managing_workspace_id, invited_by_user_id, email, created_at, expires_at, delivery_status) VALUES (?, ?, ?, ?, ?, ?)`,
		owner.WorkspaceID, owner.UserID, "pending@example.com", stamp(now), stamp(now.Add(72*time.Hour)), "unknown"); err != nil {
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
	path := "/workspaces/" + strconv.FormatInt(int64(owner.WorkspaceID), 10) + "/managed-workspaces"

	response := get(session.Secret, path)
	if response.Code != http.StatusOK {
		t.Fatalf("owner overview status = %d: %s", response.Code, response.Body.String())
	}
	var overview struct {
		WorkspaceID int64                   `json:"workspaceId"`
		Role        string                  `json:"role"`
		ModeEnabled bool                    `json:"modeEnabled"`
		Workspaces  []managedWorkspaceJSON  `json:"workspaces"`
		Descendants []managedWorkspaceJSON  `json:"descendants"`
		Invitations []managedInvitationJSON `json:"invitations"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &overview); err != nil {
		t.Fatal(err)
	}
	if overview.WorkspaceID != int64(owner.WorkspaceID) || overview.Role != string(identity.Owner) || !overview.ModeEnabled {
		t.Fatalf("overview facts: %+v", overview)
	}
	if len(overview.Workspaces) != 1 || overview.Workspaces[0].ID != int64(middle) || overview.Workspaces[0].Name != "Middle" {
		t.Fatalf("direct managed workspaces: %+v", overview.Workspaces)
	}
	if len(overview.Descendants) != 1 || overview.Descendants[0].ID != int64(leaf) {
		t.Fatalf("descendants: %+v", overview.Descendants)
	}
	if len(overview.Invitations) != 1 || overview.Invitations[0].Email != "pending@example.com" || overview.Invitations[0].Status != "pending" || !overview.Invitations[0].DeliveryUnknown {
		t.Fatalf("invitations: %+v", overview.Invitations)
	}

	// Single-workspace mode flips only the mode fact.
	service.SetWorkspaceMode(config.WorkspaceModeSingle)
	response = get(session.Secret, path)
	if response.Code != http.StatusOK {
		t.Fatalf("single-mode status = %d: %s", response.Code, response.Body.String())
	}
	if err := json.Unmarshal(response.Body.Bytes(), &overview); err != nil {
		t.Fatal(err)
	}
	if overview.ModeEnabled {
		t.Fatal("modeEnabled = true in single-workspace mode, want false")
	}
	service.SetWorkspaceMode(config.WorkspaceModeMulti)

	// A workspace reader is not a managing owner/admin: denied.
	viewerID := insertHomeViewer(t, db, owner.WorkspaceID, "viewer@example.com", []identity.Permission{identity.WorkspaceRead})
	viewerSession, err := service.CreateSession(ctx, viewerID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if response := get(viewerSession.Secret, path); response.Code != http.StatusForbidden {
		t.Fatalf("viewer status = %d, want 403", response.Code)
	}
	if response := get(session.Secret, "/workspaces/999999/managed-workspaces"); response.Code != http.StatusForbidden {
		t.Fatalf("non-member status = %d, want 403", response.Code)
	}
	if response := get("", path); response.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out status = %d, want 401", response.Code)
	}
	if response := get(session.Secret, "/workspaces/0/managed-workspaces"); response.Code != http.StatusBadRequest {
		t.Fatalf("invalid workspace status = %d, want 400", response.Code)
	}
}

func TestManagedWorkspacesOverviewEmptyState(t *testing.T) {
	service, _ := testIdentity(t)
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
	request := httptest.NewRequest(http.MethodGet, prefix+"/workspaces/"+strconv.FormatInt(int64(owner.WorkspaceID), 10)+"/managed-workspaces", nil)
	request.Header.Set("Authorization", "Bearer service-secret")
	request.AddCookie(&http.Cookie{Name: "session", Value: session.Secret})
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("empty overview status = %d: %s", response.Code, response.Body.String())
	}
	var overview struct {
		Workspaces  []managedWorkspaceJSON  `json:"workspaces"`
		Descendants []managedWorkspaceJSON  `json:"descendants"`
		Invitations []managedInvitationJSON `json:"invitations"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &overview); err != nil {
		t.Fatal(err)
	}
	if len(overview.Workspaces) != 0 || len(overview.Descendants) != 0 || len(overview.Invitations) != 0 {
		t.Fatalf("empty overview lists: %+v", overview)
	}
	if body := response.Body.String(); !strings.Contains(body, `"workspaces":[]`) {
		t.Fatalf("empty lists must serialize as [], got: %s", body)
	}
}
