package uiapi

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

// seedDeletedWorkspace inserts one deleted workspace whose former owner is
func seedDeletedWorkspace(t *testing.T, db *sql.DB, userID identity.UserID, managerID identity.WorkspaceID, name string, deadline time.Time) identity.WorkspaceID {
	t.Helper()
	now := time.Now().UTC()
	stamp := func(v time.Time) string { return v.UTC().Format("2006-01-02T15:04:05.000000000Z") }
	grants := `{"limits":{"exercise":true,"delegate":true},"features":{"exercise":true,"delegate":true},"connections":{"exercise":true,"delegate":true}}`
	var workspace identity.WorkspaceID
	if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, name, stamp(now)).Scan(&workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`, workspace, userID, identity.Owner, stamp(now)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, workspace, managerID, stamp(now), grants); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_deletions (workspace_id, original_manager_id, original_grants, deleted_at, recovery_deadline) VALUES (?, ?, ?, ?, ?)`, workspace, managerID, grants, stamp(now), stamp(deadline)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_deletion_owners (workspace_id, user_id) VALUES (?, ?)`, workspace, userID); err != nil {
		t.Fatal(err)
	}
	return workspace
}

func TestRecoverableWorkspacesListRestoreAndConcealment(t *testing.T) {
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
	deadline := time.Now().UTC().Add(30 * 24 * time.Hour)
	deleted := seedDeletedWorkspace(t, db, identity.UserID(owner.UserID), owner.WorkspaceID, "Deleted WS", deadline)

	// Signed out: 401.
	if response := f.request(http.MethodGet, "/workspaces/recoverable", "", "", false); response.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out list status = %d, want 401", response.Code)
	}

	// Owner lists the recoverable workspace with its deadline and reason.
	response := f.request(http.MethodGet, "/workspaces/recoverable", "", "", true)
	if response.Code != http.StatusOK {
		t.Fatalf("list status = %d, want 200: %s", response.Code, response.Body.String())
	}
	body := decodeJSON(t, response)
	workspaces, _ := body["workspaces"].([]any)
	if len(workspaces) != 1 {
		t.Fatalf("workspaces = %v, want exactly the deleted workspace", workspaces)
	}
	item, _ := workspaces[0].(map[string]any)
	if item["workspaceName"] != "Deleted WS" || item["unavailableReason"] != "" {
		t.Fatalf("item = %v, want Deleted WS available for recovery", item)
	}
	if item["workspaceId"] != float64(deleted) {
		t.Fatalf("workspaceId = %v, want %d", item["workspaceId"], deleted)
	}

	restorePath := fmt.Sprintf("/workspaces/recoverable/%d/restore", deleted)
	// No CSRF: 403.
	if response := f.request(http.MethodPost, restorePath, `{"confirm":true}`, "", true); response.Code != http.StatusForbidden {
		t.Fatalf("no-CSRF restore status = %d, want 403", response.Code)
	}
	// CSRF but no confirmation: 422.
	if response := f.request(http.MethodPost, restorePath, `{"confirm":false}`, f.session.CSRFSecret, true); response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unconfirmed restore status = %d, want 422: %s", response.Code, response.Body.String())
	}
	// Confirmed restore succeeds.
	response = f.request(http.MethodPost, restorePath, `{"confirm":true}`, f.session.CSRFSecret, true)
	if response.Code != http.StatusOK {
		t.Fatalf("restore status = %d, want 200: %s", response.Code, response.Body.String())
	}
	restored, _ := decodeJSON(t, response)["workspaceId"].(float64)
	if restored != float64(deleted) {
		t.Fatalf("restored workspaceId = %v, want %d", restored, deleted)
	}

	// Restored workspace is a live membership again and no longer listed.
	summaries, err := service.ListWorkspaces(ctx, owner.UserID)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, summary := range summaries {
		if summary.ID == deleted {
			found = true
		}
	}
	if !found {
		t.Fatal("restored workspace missing from ListWorkspaces")
	}
	response = f.request(http.MethodGet, "/workspaces/recoverable", "", "", true)
	if body := decodeJSON(t, response); len(body["workspaces"].([]any)) != 0 {
		t.Fatalf("after restore workspaces = %v, want empty", body["workspaces"])
	}
}

func TestRecoverableWorkspacesForeignUserSeesNothingAndCannotRestore(t *testing.T) {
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
	deleted := seedDeletedWorkspace(t, db, identity.UserID(owner.UserID), owner.WorkspaceID, "Deleted WS", time.Now().UTC().Add(30*24*time.Hour))

	// A second user with no deletion ownership.
	stamp := time.Now().UTC().Format("2006-01-02T15:04:05.000000000Z")
	var foreign identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email, password_hash, created_at) VALUES (?, ?, ?) RETURNING id`, "foreign@example.com", "unused-hash", stamp).Scan(&foreign); err != nil {
		t.Fatal(err)
	}
	foreignSession, err := service.CreateSession(ctx, foreign, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	f := accountFixture{handler: New(service, "service-secret", "https://app.example"), service: service, owner: owner, session: foreignSession}

	response := f.request(http.MethodGet, "/workspaces/recoverable", "", "", true)
	if response.Code != http.StatusOK {
		t.Fatalf("foreign list status = %d, want 200: %s", response.Code, response.Body.String())
	}
	if body := decodeJSON(t, response); len(body["workspaces"].([]any)) != 0 {
		t.Fatalf("foreign workspaces = %v, want empty", body["workspaces"])
	}
	restorePath := fmt.Sprintf("/workspaces/recoverable/%d/restore", deleted)
	response = f.request(http.MethodPost, restorePath, `{"confirm":true}`, foreignSession.CSRFSecret, true)
	if response.Code != http.StatusNotFound {
		t.Fatalf("foreign restore status = %d, want concealed 404: %s", response.Code, response.Body.String())
	}
	_ = session
}
