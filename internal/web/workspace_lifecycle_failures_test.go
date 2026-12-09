package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestWorkspaceLifecycleMFAReturnPaths(t *testing.T) {
	h, auth, workspaceID, owner, db := testWebWithMFARawDB(t, 10, true)
	ctx := context.Background()
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	enrollment, err := auth.BeginTOTPEnrollment(ctx, owner.UserID, session.ID, "long-enough-password", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := auth.CompleteTOTPEnrollment(ctx, session.ID, enrollment.Challenge, webTOTPCode(enrollment.Secret, time.Now()), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	deletionPath := "/workspaces/" + workspaceID.String() + "/settings/deletion"
	for _, tc := range []struct {
		name, method, path, returnTo string
	}{
		{"deletion page", http.MethodGet, deletionPath + "?source=settings", deletionPath + "?source=settings"},
		{"deletion submission", http.MethodPost, deletionPath, "/"},
		{"recovery page", http.MethodGet, "/recoverable-workspaces", "/recoverable-workspaces"},
		{"recovery submission", http.MethodPost, "/recoverable-workspaces/" + workspaceID.String(), "/recoverable-workspaces"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response := request(h.Routes(), tc.method, tc.path, url.Values{"csrf": {session.CSRFSecret}, "action": {"delete"}, "confirm": {"yes"}}, cookies, nil)
			if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/mfa" {
				t.Fatalf("MFA redirect = %d, location %q", response.Code, response.Header().Get("Location"))
			}
			if responseCookie(response, "mfa_challenge").Value == "" || responseCookie(response, "mfa_return_to").Value != tc.returnTo {
				t.Fatalf("MFA challenge or return path missing: got %q, want %q", responseCookie(response, "mfa_return_to").Value, tc.returnTo)
			}
		})
	}
	var deleted int
	if err := db.QueryRow(`SELECT COUNT(*) FROM managed_workspace_deletions WHERE workspace_id = ?`, workspaceID).Scan(&deleted); err != nil || deleted != 0 {
		t.Fatalf("workspace deletion after MFA challenge = %d, error %v", deleted, err)
	}
}

func TestWorkspaceLifecycleStorageFailuresPreserveState(t *testing.T) {
	env := newClientsTestEnv(t)
	lifecycleManagedWorkspace(t, env)
	path := "/workspaces/" + env.workspaceID.String() + "/settings/deletion"
	form := url.Values{"csrf": {env.csrf}, "action": {"delete"}, "confirm": {"yes"}, "consequence_token": {lifecycleReview(t, env)}}
	if _, err := env.db.Exec(`CREATE TRIGGER fail_lifecycle_delete BEFORE INSERT ON managed_workspace_deletion_owners BEGIN SELECT RAISE(ABORT, 'storage unavailable'); END`); err != nil {
		t.Fatal(err)
	}
	response := request(env.routes, http.MethodPost, path, form, env.cookies, nil)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "The request could not be completed") {
		t.Fatalf("failed deletion = %d: %s", response.Code, response.Body.String())
	}
	if _, err := env.auth.Authorize(context.Background(), env.ownerID, env.workspaceID, identity.WorkspaceRead); err != nil {
		t.Fatalf("failed deletion removed workspace access: %v", err)
	}
	var deleted int
	if err := env.db.QueryRow(`SELECT COUNT(*) FROM managed_workspace_deletions WHERE workspace_id = ?`, env.workspaceID).Scan(&deleted); err != nil || deleted != 0 {
		t.Fatalf("failed deletion left deletion record = %d, error %v", deleted, err)
	}
	if _, err := env.db.Exec(`DROP TRIGGER fail_lifecycle_delete`); err != nil {
		t.Fatal(err)
	}
	form.Set("consequence_token", lifecycleReview(t, env))
	response = request(env.routes, http.MethodPost, path, form, env.cookies, nil)
	if response.Code != http.StatusSeeOther || response.Header().Get("Location") != "/recoverable-workspaces" {
		t.Fatalf("delete before recovery = %d, location %q", response.Code, response.Header().Get("Location"))
	}
	var revision int
	if err := env.db.QueryRow(`SELECT grants_revision FROM managed_workspace_relationships WHERE workspace_id = ?`, env.workspaceID).Scan(&revision); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.Exec(`CREATE TRIGGER fail_lifecycle_restore BEFORE DELETE ON managed_workspace_deletions BEGIN SELECT RAISE(ABORT, 'storage unavailable'); END`); err != nil {
		t.Fatal(err)
	}
	response = request(env.routes, http.MethodPost, "/recoverable-workspaces/"+env.workspaceID.String(), url.Values{"csrf": {env.csrf}}, env.cookies, nil)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "The request could not be completed") || !strings.Contains(response.Body.String(), "Clients") {
		t.Fatalf("failed recovery = %d: %s", response.Code, response.Body.String())
	}
	if _, err := env.auth.Authorize(context.Background(), env.ownerID, env.workspaceID, identity.WorkspaceRead); err == nil {
		t.Fatal("failed recovery granted workspace access")
	}
	var afterRevision int
	if err := env.db.QueryRow(`SELECT grants_revision FROM managed_workspace_relationships WHERE workspace_id = ?`, env.workspaceID).Scan(&afterRevision); err != nil || afterRevision != revision {
		t.Fatalf("failed recovery changed relationship revision from %d to %d, error %v", revision, afterRevision, err)
	}
	if err := env.db.QueryRow(`SELECT COUNT(*) FROM managed_workspace_deletions WHERE workspace_id = ?`, env.workspaceID).Scan(&deleted); err != nil || deleted != 1 {
		t.Fatalf("failed recovery left deletion record = %d, error %v", deleted, err)
	}
}
