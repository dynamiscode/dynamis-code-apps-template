package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func TestAdminDirectAccessRequiresPermission(t *testing.T) {
	handler, auth, workspace, owner := testWeb(t, 10)
	member := writeOnlySession(t, auth, owner, identity.WorkspaceRead)
	cookies := []*http.Cookie{{Name: "session", Value: member.Secret}, {Name: "csrf", Value: member.CSRFSecret}}
	base := "/workspaces/" + workspace.String() + "/settings"

	general := request(handler, http.MethodGet, base+"/general", nil, cookies, nil)
	if general.Code != http.StatusOK || strings.Contains(general.Body.String(), `href="`+base+`/email"`) {
		t.Fatalf("restricted general settings status = %d or email link visible", general.Code)
	}
	for _, tc := range []struct {
		name, method, path string
		form               url.Values
	}{
		{"general update", http.MethodPost, base + "/general", url.Values{"csrf": {member.CSRFSecret}, "locale": {"es"}}},
		{"currency page", http.MethodGet, base + "/currencies", nil},
		{"currency update", http.MethodPost, base + "/currencies", url.Values{"csrf": {member.CSRFSecret}, "default": {"USD"}}},
		{"deletion page", http.MethodGet, base + "/deletion", nil},
		{"deletion action", http.MethodPost, base + "/deletion", url.Values{"csrf": {member.CSRFSecret}, "action": {"delete"}, "confirm": {"yes"}}},
		{"creator allowances", http.MethodGet, "/instance/workspace-allowances", nil},
		{"creator allowance update", http.MethodPost, "/instance/workspace-allowances", url.Values{"csrf": {member.CSRFSecret}, "user_id": {member.UserID.String()}, "limit": {"10"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response := request(handler, tc.method, tc.path, tc.form, cookies, nil)
			if response.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want forbidden", response.Code)
			}
		})
	}
}

func TestAdminPresetRejectsUnmanagedWorkspace(t *testing.T) {
	handler, auth, workspace, owner := testWeb(t, 10)
	ctx := context.Background()
	principal := mustPrincipal(t, auth, owner.UserID, workspace, identity.WorkspaceRead)
	other, err := auth.CreateWorkspace(ctx, principal, identity.WorkspaceCreateInput{Name: "Unmanaged target"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	cookies, csrf := noJSSession(t, auth, owner.UserID)
	path := "/workspaces/" + workspace.String() + "/settings/managed-workspaces/presets/apply/" + other.String()
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		response := request(handler, method, path, url.Values{"csrf": {csrf}, "action": {"review"}}, cookies, nil)
		if response.Code != http.StatusForbidden {
			t.Fatalf("%s unmanaged target status = %d", method, response.Code)
		}
	}
}
