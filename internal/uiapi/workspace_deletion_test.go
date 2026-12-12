package uiapi

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

// seedManagedParent turns the bootstrapped root workspace into a managed
// workspace of a new manager workspace, mirroring the legacy lifecycle
// fixture, so deletion is not blocked as an unmanaged root.
func seedManagedParent(t *testing.T, db *sql.DB, workspace identity.WorkspaceID) identity.WorkspaceID {
	t.Helper()
	var manager identity.WorkspaceID
	if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES ('Manager', 'now') RETURNING id`).Scan(&manager); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, 'now')`, workspace, manager); err != nil {
		t.Fatal(err)
	}
	return manager
}

func TestWorkspaceDeletionPreviewBlockersAndMutations(t *testing.T) {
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
	f := accountFixture{handler: New(service, "service-secret", "https://app.example"), service: service, owner: owner, session: session}
	base := fmt.Sprintf("/workspaces/%d/settings/deletion", owner.WorkspaceID)

	// Signed out: 401.
	if response := f.request(http.MethodGet, base, "", "", false); response.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out preview status = %d, want 401", response.Code)
	}
	// Unmanaged root: blocked with the Go reason.
	response := f.request(http.MethodGet, base, "", "", true)
	if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), "workspace-deletion-root") {
		t.Fatalf("root preview = %d: %s, want 409 workspace-deletion-root", response.Code, response.Body.String())
	}

	manager := seedManagedParent(t, db, owner.WorkspaceID)
	_ = manager

	// Viewer member: denied on preview and delete.
	viewerID := insertHomeViewer(t, db, owner.WorkspaceID, "viewer@example.com", []identity.Permission{identity.WorkspaceRead})
	viewerSession, err := service.CreateSession(ctx, viewerID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	signedRequest := func(method, path, body, csrf, secret string) int {
		request := httptest.NewRequest(method, prefix+path, strings.NewReader(body))
		request.Header.Set("Authorization", "Bearer service-secret")
		if method != http.MethodGet {
			request.Header.Set("Origin", "https://app.example")
		}
		if csrf != "" {
			request.Header.Set("X-CSRF-Token", csrf)
		}
		request.AddCookie(&http.Cookie{Name: "session", Value: secret})
		response := httptest.NewRecorder()
		f.handler.ServeHTTP(response, request)
		return response.Code
	}
	if code := signedRequest(http.MethodGet, base, "", "", viewerSession.Secret); code != http.StatusForbidden {
		t.Fatalf("viewer preview status = %d, want 403", code)
	}
	if code := signedRequest(http.MethodPost, base+"/delete", `{"confirm":true,"consequenceToken":"x"}`, viewerSession.CSRFSecret, viewerSession.Secret); code != http.StatusForbidden {
		t.Fatalf("viewer delete status = %d, want 403", code)
	}

	// Owner preview succeeds with the reviewed consequences.
	response = f.request(http.MethodGet, base, "", "", true)
	if response.Code != http.StatusOK {
		t.Fatalf("owner preview status = %d: %s", response.Code, response.Body.String())
	}
	preview := decodeJSON(t, response)
	token, _ := preview["consequenceToken"].(string)
	if token == "" || preview["workspaceName"] != "Alpha" || preview["managerName"] != "Manager" {
		t.Fatalf("preview = %v, want token and manager facts", preview)
	}
	if preview["scheduledAt"] != nil {
		t.Fatalf("preview scheduledAt = %v, want null initially", preview["scheduledAt"])
	}

	// Delete guards: no CSRF 403, no confirmation 422, stale token 409.
	if response := f.request(http.MethodPost, base+"/delete", `{"confirm":true,"consequenceToken":"`+token+`"}`, "", true); response.Code != http.StatusForbidden {
		t.Fatalf("delete without CSRF = %d, want 403", response.Code)
	}
	if response := f.request(http.MethodPost, base+"/delete", `{"confirm":false,"consequenceToken":"`+token+`"}`, f.session.CSRFSecret, true); response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unconfirmed delete = %d, want 422: %s", response.Code, response.Body.String())
	}
	if response := f.request(http.MethodPost, base+"/delete", `{"confirm":true,"consequenceToken":"stale"}`, f.session.CSRFSecret, true); response.Code != http.StatusConflict {
		t.Fatalf("stale-token delete = %d, want 409: %s", response.Code, response.Body.String())
	}
	// Workspace intact after every refused attempt.
	if response := f.request(http.MethodGet, base, "", "", true); response.Code != http.StatusOK {
		t.Fatalf("preview after refused deletes = %d, want workspace intact", response.Code)
	}

	// Schedule in the past: 422. Valid schedule, then cancel.
	past := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	if response := f.request(http.MethodPost, base+"/schedule", `{"confirm":true,"consequenceToken":"`+token+`","at":"`+past+`"}`, f.session.CSRFSecret, true); response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("past schedule = %d, want 422: %s", response.Code, response.Body.String())
	}
	future := time.Now().UTC().Add(48 * time.Hour).Format(time.RFC3339)
	response = f.request(http.MethodPost, base+"/schedule", `{"confirm":true,"consequenceToken":"`+token+`","at":"`+future+`"}`, f.session.CSRFSecret, true)
	if response.Code != http.StatusOK {
		t.Fatalf("schedule = %d: %s", response.Code, response.Body.String())
	}
	preview = decodeJSON(t, f.request(http.MethodGet, base, "", "", true))
	if preview["scheduledAt"] == nil {
		t.Fatalf("preview after schedule = %v, want scheduledAt set", preview)
	}
	if response := f.request(http.MethodPost, base+"/cancel", `{}`, f.session.CSRFSecret, true); response.Code != http.StatusOK {
		t.Fatalf("cancel schedule = %d: %s", response.Code, response.Body.String())
	}
	preview = decodeJSON(t, f.request(http.MethodGet, base, "", "", true))
	if preview["scheduledAt"] != nil {
		t.Fatalf("preview after cancel = %v, want scheduledAt null", preview)
	}
	token, _ = preview["consequenceToken"].(string)

	// Confirmed delete succeeds; the workspace then leaves selection.
	response = f.request(http.MethodPost, base+"/delete", `{"confirm":true,"consequenceToken":"`+token+`"}`, f.session.CSRFSecret, true)
	if response.Code != http.StatusOK {
		t.Fatalf("confirmed delete = %d: %s", response.Code, response.Body.String())
	}
	if response := f.request(http.MethodGet, base, "", "", true); response.Code != http.StatusForbidden {
		t.Fatalf("preview after delete = %d, want 403 (workspace gone)", response.Code)
	}
	summaries, err := service.ListWorkspaces(ctx, owner.UserID)
	if err != nil {
		t.Fatal(err)
	}
	for _, summary := range summaries {
		if summary.ID == owner.WorkspaceID {
			t.Fatalf("deleted workspace still listed: %+v", summaries)
		}
	}
}
