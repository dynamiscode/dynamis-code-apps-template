package uiapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

type generalSettingsJSON struct {
	WorkspaceID             int64                        `json:"workspaceId"`
	WorkspaceName           string                       `json:"workspaceName"`
	Role                    string                       `json:"role"`
	Locale                  string                       `json:"locale"`
	CanRead                 bool                         `json:"canRead"`
	CanManage               bool                         `json:"canManage"`
	CatalogEnabled          bool                         `json:"catalogEnabled"`
	NotificationPreferences []notificationPreferenceJSON `json:"notificationPreferences"`
	WorkItemLabelsAvailable bool                         `json:"workItemLabelsAvailable"`
	WorkItemLabelSingular   string                       `json:"workItemLabelSingular"`
	WorkItemLabelPlural     string                       `json:"workItemLabelPlural"`
}

// insertGeneralUser adds a viewer-role member whose sole workspace role grants
// exactly the given permissions (mirrors insertHomeViewer with a unique role).
func insertGeneralUser(t *testing.T, db *sql.DB, workspaceID identity.WorkspaceID, email, roleID string, permissions []identity.Permission) identity.UserID {
	t.Helper()
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var userID identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email, password_hash, created_at) VALUES (?, ?, ?) RETURNING id`, email, "x", now).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`, workspaceID, userID, identity.Viewer, now); err != nil {
		t.Fatal(err)
	}
	grants := make([]identity.RoleGrant, 0, len(permissions))
	for _, permission := range permissions {
		grants = append(grants, identity.RoleGrant{Permission: permission})
	}
	encoded, err := json.Marshal(grants)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, ?, 1, ?, '[]', ?)`, workspaceID, roleID, roleID, string(encoded)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) SELECT workspace_id, id, ? FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, roleID, workspaceID, userID); err != nil {
		t.Fatal(err)
	}
	return userID
}

func TestWorkspaceGeneralSettingsEditorReadWriteAndConcealment(t *testing.T) {
	service, db := testIdentity(t)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	wsID := strconv.FormatInt(int64(owner.WorkspaceID), 10)
	path := "/workspaces/" + wsID + "/settings/general"
	eng := engagement.NewService(db, config.SQLite, service)
	handler := NewWithEngagement(service, eng, "service-secret", "https://app.example")

	ownerSession, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	do := func(method, target string, sess identity.NewSession, csrf string, body string) *httptest.ResponseRecorder {
		var req *http.Request
		if body != "" {
			req = httptest.NewRequest(method, prefix+target, strings.NewReader(body))
		} else {
			req = httptest.NewRequest(method, prefix+target, nil)
		}
		req.Header.Set("Authorization", "Bearer service-secret")
		if sess.Secret != "" {
			req.AddCookie(&http.Cookie{Name: "session", Value: sess.Secret})
		}
		if method != http.MethodGet {
			req.Header.Set("Origin", "https://app.example")
		}
		if csrf != "" {
			req.Header.Set("X-CSRF-Token", csrf)
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, req)
		return recorder
	}
	getGeneral := func(sess identity.NewSession, target string) generalSettingsJSON {
		t.Helper()
		response := do(http.MethodGet, target, sess, "", "")
		if response.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d: %s", target, response.Code, response.Body.String())
		}
		var out generalSettingsJSON
		if err := json.Unmarshal(response.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	// Owner (editor): reads facts, saves locale, reload persists.
	general := getGeneral(ownerSession, path)
	if general.WorkspaceID != int64(owner.WorkspaceID) || general.WorkspaceName != "Alpha" || general.Role != string(identity.Owner) || !general.CanRead || !general.CanManage {
		t.Fatalf("owner general facts: %+v", general)
	}
	response := do(http.MethodPatch, path, ownerSession, ownerSession.CSRFSecret, `{"locale":"es"}`)
	if response.Code != http.StatusOK {
		t.Fatalf("owner PATCH locale status = %d: %s", response.Code, response.Body.String())
	}
	var patched generalSettingsJSON
	if err := json.Unmarshal(response.Body.Bytes(), &patched); err != nil {
		t.Fatal(err)
	}
	if patched.Locale != "es" {
		t.Fatalf("patched locale = %q, want es", patched.Locale)
	}
	if reloaded := getGeneral(ownerSession, path); reloaded.Locale != "es" {
		t.Fatalf("reloaded locale = %q, want es (persisted)", reloaded.Locale)
	}
	if stored, err := service.GetWorkspaceLocale(ctx, owner.WorkspaceID); err != nil || stored != "es" {
		t.Fatalf("stored workspace locale = %q, %v", stored, err)
	}
	if !general.WorkItemLabelsAvailable || general.WorkItemLabelSingular != "" || general.WorkItemLabelPlural != "" {
		t.Fatalf("default terminology facts: %+v", general)
	}
	response = do(http.MethodPatch, path+"/terminology", ownerSession, ownerSession.CSRFSecret, `{"singularLabel":"Deal","pluralLabel":"Deals"}`)
	if response.Code != http.StatusOK {
		t.Fatalf("owner PATCH terminology status = %d: %s", response.Code, response.Body.String())
	}
	if err := json.Unmarshal(response.Body.Bytes(), &patched); err != nil {
		t.Fatal(err)
	}
	if patched.WorkItemLabelSingular != "Deal" || patched.WorkItemLabelPlural != "Deals" {
		t.Fatalf("patched terminology = %+v", patched)
	}
	if reloaded := getGeneral(ownerSession, path); reloaded.WorkItemLabelSingular != "Deal" || reloaded.WorkItemLabelPlural != "Deals" {
		t.Fatalf("reloaded terminology = %+v", reloaded)
	}
	response = do(http.MethodPatch, path+"/terminology", ownerSession, ownerSession.CSRFSecret, `{"singularLabel":"Deal","pluralLabel":""}`)
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"code":"work-item-label-invalid"`) {
		t.Fatalf("partial terminology status = %d body=%s, want 422 work-item-label-invalid", response.Code, response.Body.String())
	}
	response = do(http.MethodPatch, path+"/terminology", ownerSession, ownerSession.CSRFSecret, `{"singularLabel":"","pluralLabel":""}`)
	if response.Code != http.StatusOK {
		t.Fatalf("reset terminology status = %d: %s", response.Code, response.Body.String())
	}
	if reloaded := getGeneral(ownerSession, path); reloaded.WorkItemLabelSingular != "" || reloaded.WorkItemLabelPlural != "" {
		t.Fatalf("reset terminology = %+v", reloaded)
	}

	// Validation: invalid locale is a field-level 422 from Go.
	response = do(http.MethodPatch, path, ownerSession, ownerSession.CSRFSecret, `{"locale":"fr"}`)
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"code":"invalid-locale"`) {
		t.Fatalf("invalid locale status = %d body=%s, want 422 invalid-locale", response.Code, response.Body.String())
	}
	// CSRF is required on the mutation.
	response = do(http.MethodPatch, path, ownerSession, "", `{"locale":"en"}`)
	if response.Code != http.StatusForbidden {
		t.Fatalf("PATCH without CSRF status = %d, want 403", response.Code)
	}

	// Notification preference: read-gated set, visible on reload, bad type is 422.
	response = do(http.MethodPatch, path+"/notification-preferences", ownerSession, ownerSession.CSRFSecret, `{"notificationType":"security","enabled":false}`)
	if response.Code != http.StatusOK {
		t.Fatalf("owner PATCH notification status = %d: %s", response.Code, response.Body.String())
	}
	found := false
	for _, pref := range getGeneral(ownerSession, path).NotificationPreferences {
		if pref.NotificationType == "security" && pref.Scope == "workspace" && !pref.Enabled {
			found = true
		}
	}
	if !found {
		t.Fatalf("saved workspace notification preference not reloaded: %+v", getGeneral(ownerSession, path).NotificationPreferences)
	}
	response = do(http.MethodPatch, path+"/notification-preferences", ownerSession, ownerSession.CSRFSecret, `{"notificationType":"bogus","enabled":true}`)
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"code":"notification-preference-invalid"`) {
		t.Fatalf("invalid notification type status = %d body=%s, want 422", response.Code, response.Body.String())
	}

	// Read-only viewer: sees facts incl. locale, cannot save locale.
	viewerID := insertGeneralUser(t, db, owner.WorkspaceID, "reader@example.com", "general-reader", []identity.Permission{identity.WorkspaceRead})
	viewerSession, err := service.CreateSession(ctx, viewerID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	general = getGeneral(viewerSession, path)
	if !general.CanRead || general.CanManage || general.Locale != "es" {
		t.Fatalf("read-only general facts: %+v", general)
	}
	if response := do(http.MethodPatch, path, viewerSession, viewerSession.CSRFSecret, `{"locale":"en"}`); response.Code != http.StatusForbidden {
		t.Fatalf("read-only PATCH locale status = %d, want 403", response.Code)
	}
	if response := do(http.MethodPatch, path+"/terminology", viewerSession, viewerSession.CSRFSecret, `{"singularLabel":"Deal","pluralLabel":"Deals"}`); response.Code != http.StatusForbidden {
		t.Fatalf("read-only PATCH terminology status = %d, want 403", response.Code)
	}

	// Write-only editor: no read fact — existing locale and preferences are
	// concealed (legacy write-only semantics), but the save still lands.
	writerID := insertGeneralUser(t, db, owner.WorkspaceID, "writer@example.com", "general-writer", []identity.Permission{identity.WorkspaceUpdate})
	writerSession, err := service.CreateSession(ctx, writerID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	general = getGeneral(writerSession, path)
	if general.CanRead || !general.CanManage || general.Locale != "" || len(general.NotificationPreferences) != 0 || general.WorkItemLabelSingular != "" || general.WorkItemLabelPlural != "" {
		t.Fatalf("write-only general facts must conceal values: %+v", general)
	}
	response = do(http.MethodPatch, path, writerSession, writerSession.CSRFSecret, `{"locale":"en"}`)
	if response.Code != http.StatusOK {
		t.Fatalf("write-only PATCH locale status = %d: %s", response.Code, response.Body.String())
	}
	var writePatched generalSettingsJSON
	if err := json.Unmarshal(response.Body.Bytes(), &writePatched); err != nil {
		t.Fatal(err)
	}
	if writePatched.Locale != "" {
		t.Fatalf("write-only PATCH response locale = %q, want concealed empty", writePatched.Locale)
	}
	if reloaded := getGeneral(ownerSession, path); reloaded.Locale != "en" {
		t.Fatalf("owner reloaded locale after write-only save = %q, want en", reloaded.Locale)
	}
	// Write-only cannot set notification preferences (no workspace:read).
	if response := do(http.MethodPatch, path+"/notification-preferences", writerSession, writerSession.CSRFSecret, `{"notificationType":"system","enabled":true}`); response.Code != http.StatusForbidden {
		t.Fatalf("write-only PATCH notification status = %d, want 403", response.Code)
	}

	// Neither read nor update: denied. Signed-out: 401. Bad id: 400.
	deniedID := insertGeneralUser(t, db, owner.WorkspaceID, "denied@example.com", "general-denied", []identity.Permission{"members:read"})
	deniedSession, err := service.CreateSession(ctx, deniedID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if response := do(http.MethodGet, path, deniedSession, "", ""); response.Code != http.StatusForbidden {
		t.Fatalf("denied GET status = %d, want 403", response.Code)
	}
	if response := do(http.MethodPatch, path, deniedSession, deniedSession.CSRFSecret, `{"locale":"es"}`); response.Code != http.StatusForbidden {
		t.Fatalf("denied PATCH status = %d, want 403", response.Code)
	}
	if response := do(http.MethodGet, path, identity.NewSession{}, "", ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out GET status = %d, want 401", response.Code)
	}
	if response := do(http.MethodGet, "/workspaces/0/settings/general", ownerSession, "", ""); response.Code != http.StatusBadRequest {
		t.Fatalf("invalid workspace GET status = %d, want 400", response.Code)
	}
	if response := do(http.MethodGet, "/workspaces/999999/settings/general", ownerSession, "", ""); response.Code != http.StatusForbidden {
		t.Fatalf("non-member GET status = %d, want 403", response.Code)
	}
}
