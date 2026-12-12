package uiapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func seedManagedTarget(t *testing.T, db *sql.DB, manager identity.WorkspaceID, name string) identity.WorkspaceID {
	t.Helper()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	grants := `{"limits":{"exercise":true,"delegate":false},"features":{"exercise":true,"delegate":false},"connections":{"exercise":true,"delegate":false}}`
	var target identity.WorkspaceID
	if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, name, now).Scan(&target); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, target, manager, now, grants); err != nil {
		t.Fatal(err)
	}
	return target
}

type presetApplyFixture struct {
	handler http.Handler
	service *identity.Service
	db      *sql.DB
	owner   identity.BootstrapResult
	manager identity.Principal
	target  identity.WorkspaceID
	secret  string
	csrf    string
}

func newPresetApplyFixture(t *testing.T) presetApplyFixture {
	t.Helper()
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
	manager, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	target := seedManagedTarget(t, db, owner.WorkspaceID, "Managed WS")
	return presetApplyFixture{
		handler: New(service, "service-secret", "https://app.example"),
		service: service, db: db, owner: owner, manager: manager, target: target,
		secret: session.Secret, csrf: session.CSRFSecret,
	}
}

func (f presetApplyFixture) request(method, path, body, secret, csrf string) *httptest.ResponseRecorder {
	var reader *strings.Reader
	if body != "" {
		reader = strings.NewReader(body)
	} else {
		reader = strings.NewReader("")
	}
	request := httptest.NewRequest(method, prefix+path, reader)
	request.Header.Set("Authorization", "Bearer service-secret")
	if method != http.MethodGet {
		request.Header.Set("Origin", "https://app.example")
	}
	if csrf != "" {
		request.Header.Set("X-CSRF-Token", csrf)
	}
	if secret != "" {
		request.AddCookie(&http.Cookie{Name: "session", Value: secret})
	}
	response := httptest.NewRecorder()
	f.handler.ServeHTTP(response, request)
	return response
}

func (f presetApplyFixture) applyPath() string {
	return fmt.Sprintf("/workspaces/%d/settings/managed-workspaces/presets/apply/%d", f.owner.WorkspaceID, f.target)
}

func TestPresetApplyLoadPreviewApplyAndStale(t *testing.T) {
	f := newPresetApplyFixture(t)
	ctx := context.Background()
	if _, err := f.service.SaveManagementPreset(ctx, f.manager, identity.ManagementPreset{
		Name: "Monthly cap", Controls: identity.ManagementPresetControls{
			Memberships: &identity.PresetLimit{Action: identity.PresetSet, Value: 3},
		},
	}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}

	path := f.applyPath()
	response := f.request(http.MethodGet, path, "", f.secret, "")
	if response.Code != http.StatusOK {
		t.Fatalf("load status = %d: %s", response.Code, response.Body.String())
	}
	body := decodeJSON(t, response)
	if body["targetId"] != float64(f.target) || body["targetName"] != "Managed WS" || body["workspaceId"] != float64(f.owner.WorkspaceID) {
		t.Fatalf("load target: %v", body)
	}
	presets, _ := body["presets"].([]any)
	if len(presets) != 1 {
		t.Fatalf("presets = %v, want 1 saved preset", body["presets"])
	}
	preset, _ := presets[0].(map[string]any)
	if preset["name"] != "Monthly cap" || preset["key"] == nil || preset["key"] == "" {
		t.Fatalf("preset entry: %v", preset)
	}
	if features, _ := body["features"].([]any); len(features) == 0 {
		t.Fatalf("features empty: %v", body)
	}

	controls := `{"memberships":{"action":"set","value":3}}`
	// Mutation without CSRF is denied and changes nothing.
	response = f.request(http.MethodPost, path+"/preview", `{"controls":`+controls+`}`, f.secret, "")
	if response.Code != http.StatusForbidden {
		t.Fatalf("preview without CSRF status = %d: %s", response.Code, response.Body.String())
	}
	response = f.request(http.MethodPost, path+"/preview", `{"controls":`+controls+`}`, f.secret, f.csrf)
	if response.Code != http.StatusOK {
		t.Fatalf("preview status = %d: %s", response.Code, response.Body.String())
	}
	preview := decodeJSON(t, response)
	token, _ := preview["reviewToken"].(string)
	if token == "" || preview["requiresApproval"] != false {
		t.Fatalf("preview: %v", preview)
	}

	// Wrong token: stale, no partial apply.
	response = f.request(http.MethodPost, path+"/apply", `{"controls":`+controls+`,"reviewToken":"bogus"}`, f.secret, f.csrf)
	if response.Code != http.StatusConflict {
		t.Fatalf("apply wrong token status = %d: %s", response.Code, response.Body.String())
	}
	var count int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM managed_workspace_limits WHERE workspace_id = ?`, f.target).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("stale apply partially applied: %d limit rows", count)
	}

	response = f.request(http.MethodPost, path+"/apply", `{"controls":`+controls+`,"reviewToken":"`+token+`"}`, f.secret, f.csrf)
	if response.Code != http.StatusOK {
		t.Fatalf("apply status = %d: %s", response.Code, response.Body.String())
	}
	if applied := decodeJSON(t, response); applied["status"] != "applied" {
		t.Fatalf("apply result: %v", applied)
	}
	var memberships int64
	if err := f.db.QueryRow(`SELECT membership_limit FROM managed_workspace_limits WHERE workspace_id = ?`, f.target).Scan(&memberships); err != nil {
		t.Fatal(err)
	}
	if memberships != 3 {
		t.Fatalf("membership limit = %d, want 3", memberships)
	}

	// Token is single-use: replay is stale.
	response = f.request(http.MethodPost, path+"/apply", `{"controls":`+controls+`,"reviewToken":"`+token+`"}`, f.secret, f.csrf)
	if response.Code != http.StatusConflict {
		t.Fatalf("replay apply status = %d: %s", response.Code, response.Body.String())
	}

	// Invalid controls are rejected at preview.
	response = f.request(http.MethodPost, path+"/preview", `{"controls":{"memberships":{"action":"set","value":-1}}}`, f.secret, f.csrf)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("invalid preview status = %d: %s", response.Code, response.Body.String())
	}
	var decoded struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &decoded); err != nil || decoded.Code != "invalid-controls" {
		t.Fatalf("invalid preview problem: %s %v", response.Body.String(), err)
	}
}

func TestPresetApplyInvalidTargetAndDeniedStates(t *testing.T) {
	f := newPresetApplyFixture(t)
	ctx := context.Background()
	base := fmt.Sprintf("/workspaces/%d/settings/managed-workspaces/presets/apply", f.owner.WorkspaceID)

	for path, want := range map[string]int{
		base + "/999999": http.StatusForbidden,
		base + "/abc":    http.StatusBadRequest,
		base + "/0":      http.StatusBadRequest,
		f.applyPath():    http.StatusUnauthorized, // replaced below for signed-out
	} {
		secret := f.secret
		if want == http.StatusUnauthorized {
			secret = ""
		}
		response := f.request(http.MethodGet, path, "", secret, "")
		if response.Code != want {
			t.Fatalf("GET %s status = %d, want %d: %s", path, response.Code, want, response.Body.String())
		}
		if want == http.StatusForbidden {
			var problem struct {
				Code string `json:"code"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &problem); err != nil || problem.Code != "target-invalid" {
				t.Fatalf("GET %s problem = %s, want code target-invalid", path, response.Body.String())
			}
		}
	}

	// Non-manager viewer in the managing workspace is denied.
	viewerID := insertHomeViewer(t, f.db, f.owner.WorkspaceID, "viewer@example.com", []identity.Permission{identity.WorkspaceRead})
	viewerSession, err := f.service.CreateSession(ctx, viewerID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	response := f.request(http.MethodGet, f.applyPath(), "", viewerSession.Secret, "")
	if response.Code != http.StatusForbidden {
		t.Fatalf("viewer status = %d: %s", response.Code, response.Body.String())
	}
	var problem struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &problem); err != nil || problem.Code != "preset-apply-denied" {
		t.Fatalf("viewer problem = %s, want code preset-apply-denied", response.Body.String())
	}
}
