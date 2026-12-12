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
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

type presetListEntry struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Controls    struct {
		Memberships *struct {
			Action string `json:"action"`
			Value  *int64 `json:"value"`
		} `json:"memberships"`
	} `json:"controls"`
}

type presetListBody struct {
	WorkspaceID       int64             `json:"workspaceId"`
	WorkspaceName     string            `json:"workspaceName"`
	Role              string            `json:"role"`
	Presets           []presetListEntry `json:"presets"`
	SelectedPresetKey *string           `json:"selectedPresetKey"`
	PresetUnavailable bool              `json:"presetUnavailable"`
}

func TestManagementPresetsListManagerGateAndUnavailable(t *testing.T) {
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
	path := "/workspaces/" + strconv.FormatInt(int64(owner.WorkspaceID), 10) + "/settings/managed-workspaces/presets"

	// Empty state: owner sees an empty (non-null) list before any preset exists.
	response := get(session.Secret, path)
	if response.Code != http.StatusOK {
		t.Fatalf("owner empty presets status = %d: %s", response.Code, response.Body.String())
	}
	var body presetListBody
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.WorkspaceID != int64(owner.WorkspaceID) || body.WorkspaceName != "Alpha" || body.Role != string(identity.Owner) {
		t.Fatalf("presets identity: %+v", body)
	}
	if body.Presets == nil || len(body.Presets) != 0 || body.PresetUnavailable || body.SelectedPresetKey != nil {
		t.Fatalf("empty presets body: %+v", body)
	}

	principal, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, "invitations:create")
	if err != nil {
		t.Fatal(err)
	}
	limit := identity.PresetSet
	saved, err := service.SaveManagementPreset(ctx, principal, identity.ManagementPreset{
		Name:        "Small",
		Description: "Three members",
		Controls: identity.ManagementPresetControls{
			Memberships: &identity.PresetLimit{Action: limit, Value: 3},
		},
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	wantKey := id.EncodeKey(id.TypeManagementPreset, saved.ID)

	response = get(session.Secret, path)
	if response.Code != http.StatusOK {
		t.Fatalf("owner presets status = %d: %s", response.Code, response.Body.String())
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Presets) != 1 || body.Presets[0].Key != wantKey || body.Presets[0].Name != "Small" || body.Presets[0].Description != "Three members" {
		t.Fatalf("presets list: %+v", body.Presets)
	}
	if body.Presets[0].Controls.Memberships == nil || body.Presets[0].Controls.Memberships.Action != "set" || body.Presets[0].Controls.Memberships.Value == nil || *body.Presets[0].Controls.Memberships.Value != 3 {
		t.Fatalf("preset controls: %+v", body.Presets[0].Controls.Memberships)
	}

	// A live preset reference selects it without an unavailable flag.
	response = get(session.Secret, path+"?preset="+wantKey)
	if response.Code != http.StatusOK {
		t.Fatalf("selected preset status = %d: %s", response.Code, response.Body.String())
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.PresetUnavailable || body.SelectedPresetKey == nil || *body.SelectedPresetKey != wantKey {
		t.Fatalf("selected preset body: %+v", body)
	}

	// Unknown and malformed references are the unavailable-preset state, not a crash.
	for _, ref := range []string{id.EncodeKey(id.TypeManagementPreset, 999999), "invalid"} {
		response = get(session.Secret, path+"?preset="+ref)
		if response.Code != http.StatusOK {
			t.Fatalf("unavailable preset %q status = %d: %s", ref, response.Code, response.Body.String())
		}
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if !body.PresetUnavailable || body.SelectedPresetKey != nil || len(body.Presets) != 1 {
			t.Fatalf("unavailable preset %q body: %+v", ref, body)
		}
	}

	viewerID := insertHomeViewer(t, db, owner.WorkspaceID, "viewer@example.com", []identity.Permission{"invitations:read"})
	viewerSession, err := service.CreateSession(ctx, viewerID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if response := get(viewerSession.Secret, path); response.Code != http.StatusForbidden {
		t.Fatalf("non-manager with invitations:read status = %d, want 403: %s", response.Code, response.Body.String())
	}
	if response := get(session.Secret, "/workspaces/999999/settings/managed-workspaces/presets"); response.Code != http.StatusForbidden {
		t.Fatalf("non-member status = %d, want 403", response.Code)
	}
	if response := get("", path); response.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out status = %d, want 401", response.Code)
	}
	if response := get(session.Secret, "/workspaces/0/settings/managed-workspaces/presets"); response.Code != http.StatusBadRequest {
		t.Fatalf("invalid workspace status = %d, want 400", response.Code)
	}
}
