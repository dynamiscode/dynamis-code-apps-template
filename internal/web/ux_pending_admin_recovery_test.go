package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestAdminEmailProviderFailureIsRedacted(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("private provider failure"))
	}))
	defer provider.Close()
	handler, db, auth, email, workspace, owner := emailWebTest(t)
	email.SetResendBaseURL(provider.URL)
	cookies, csrf := noJSSession(t, auth, owner.UserID)
	path := "/workspaces/" + workspace.String() + "/settings/email"
	response := request(handler, http.MethodPost, path, url.Values{
		"csrf": {csrf}, "provider": {"resend"}, "sender_name": {"Draft sender"},
		"sender_address": {"sender@example.com"}, "api_key": {"private-api-key"},
	}, cookies, nil)
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), "Resend check failed") || !strings.Contains(response.Body.String(), "sender@example.com") {
		t.Fatalf("provider failure status = %d or missing recovery", response.Code)
	}
	if strings.Contains(response.Body.String(), "private-api-key") || strings.Contains(response.Body.String(), "private provider failure") {
		t.Fatal("provider failure exposed private data")
	}
	if countWorkspaceEmail(t, db) != 0 {
		t.Fatal("failed provider check saved settings")
	}
}

func TestAdminAuditFailureAndRetry(t *testing.T) {
	raw, auth, workspace, owner, db := testWebWithMFARawDB(t, 10, false)
	routes := raw.Routes()
	cookies, _ := noJSSession(t, auth, owner.UserID)
	path := "/workspaces/" + workspace.String() + "/settings/audit?part=table"
	if _, err := db.Exec("ALTER TABLE audit_events RENAME TO unavailable_audit_events"); err != nil {
		t.Fatal(err)
	}
	failed := request(routes, http.MethodGet, path, nil, cookies, map[string]string{"HX-Request": "true"})
	if failed.Code != http.StatusInternalServerError || strings.Contains(failed.Body.String(), "unavailable_audit_events") {
		t.Fatalf("audit failure status = %d or leaked storage detail", failed.Code)
	}
	if _, err := db.Exec("ALTER TABLE unavailable_audit_events RENAME TO audit_events"); err != nil {
		t.Fatal(err)
	}
	retry := request(routes, http.MethodGet, path, nil, cookies, map[string]string{"HX-Request": "true"})
	if retry.Code != http.StatusOK {
		t.Fatalf("audit retry status = %d", retry.Code)
	}
}

func TestAdminManagedConnectionRejectsUnmanagedTarget(t *testing.T) {
	handler, _, auth, _, workspace, owner := emailWebTest(t)
	ctx := context.Background()
	principal := mustPrincipal(t, auth, owner.UserID, workspace, identity.WorkspaceRead)
	other, err := auth.CreateWorkspace(ctx, principal, identity.WorkspaceCreateInput{Name: "Unmanaged connection"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies, csrf := noJSSession(t, auth, owner.UserID)
	path := "/workspaces/" + workspace.String() + "/settings/managed-workspaces/" + other.String() + "/connections"
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		response := request(handler, method, path, url.Values{"csrf": {csrf}, "action": {"apply"}}, cookies, nil)
		if response.Code != http.StatusForbidden {
			t.Fatalf("%s unmanaged connection status = %d", method, response.Code)
		}
	}
}
