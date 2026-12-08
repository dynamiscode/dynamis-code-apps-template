package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/intake"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
)

func TestIntakeSecurityRevocationAndPrivacy(t *testing.T) {
	env := newClientsTestEnv(t)
	ctx := context.Background()
	owner, err := env.auth.Authorize(ctx, env.ownerID, env.workspaceID, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engagement.NewService(env.db, config.SQLite, env.auth).CreateStage(ctx, owner, env.workspaceID, engagement.StageInput{Name: "Open", Kind: "open"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	svc := intake.NewService(env.db, config.SQLite, env.auth)
	svc.ConfigureEncryption(secretbox.New(map[int][]byte{1: []byte("01234567890123456789012345678901")}, 1))
	oldToken, err := svc.Create(ctx, owner, env.workspaceID, "Saved consent", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	path := "/workspaces/" + env.workspaceID.String() + "/intake"
	checkPublic := func(token string, want int) {
		t.Helper()
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			values := url.Values{"name": {"Visitor"}, "email": {"visitor@example.invalid"}, "consent": {"on"}}
			response := request(env.routes, method, "/intake/"+token, values, nil, nil)
			if response.Code != want || response.Header().Get("Cache-Control") != "no-store" || response.Header().Get("Referrer-Policy") != "no-referrer" {
				t.Errorf("public %s: status %d, cache %q, referrer %q", method, response.Code, response.Header().Get("Cache-Control"), response.Header().Get("Referrer-Policy"))
			}
			if strings.Contains(response.Body.String(), token) {
				t.Errorf("public %s response exposed the token", method)
			}
		}
	}
	denied := request(env.routes, http.MethodGet, path, nil, env.viewerCookies, nil)
	if denied.Code != http.StatusForbidden || strings.Contains(denied.Body.String(), oldToken) {
		t.Fatal("unauthorized settings response exposed the intake link or allowed access")
	}
	confirmation := request(env.routes, http.MethodPost, path, url.Values{"csrf": {env.csrf}, "action": {"rotate"}, "consent": {"Draft consent"}}, env.cookies, nil)
	if confirmation.Code != http.StatusOK || confirmation.Header().Get("Cache-Control") != "no-store" || strings.Contains(confirmation.Body.String(), oldToken) {
		t.Fatal("rotation confirmation exposed the link or omitted no-store")
	}
	rotated := request(env.routes, http.MethodPost, path, url.Values{"csrf": {env.csrf}, "action": {"rotate"}, "confirmed": {"1"}, "consent": {"Draft consent"}}, env.cookies, nil)
	if rotated.Code != http.StatusOK || rotated.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("rotation response failed or omitted no-store")
	}
	newToken, err := svc.GetToken(ctx, owner, env.workspaceID)
	if err != nil || newToken == "" || newToken == oldToken {
		t.Fatal("rotation did not replace the token")
	}
	checkPublic(oldToken, http.StatusNotFound)
	checkPublic(newToken, http.StatusOK)
	disabled := request(env.routes, http.MethodPost, path, url.Values{"csrf": {env.csrf}, "action": {"disable"}, "confirmed": {"1"}}, env.cookies, nil)
	if disabled.Code != http.StatusSeeOther {
		t.Fatalf("disable status = %d", disabled.Code)
	}
	checkPublic(newToken, http.StatusNotFound)
	var remaining int
	if err := env.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM public_intake_links WHERE workspace_id = ? AND (token_hash IS NOT NULL OR encrypted_token IS NOT NULL OR token_key_version IS NOT NULL)`, env.workspaceID).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("disabled link retained token material: count %d, error %v", remaining, err)
	}
}
