package uiapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type apiTokenItem struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Scopes    []string `json:"scopes"`
	Status    string   `json:"status"`
	CreatedAt string   `json:"createdAt"`
	ExpiresAt *string  `json:"expiresAt"`
	RevokedAt *string  `json:"revokedAt"`
	LastUsed  *string  `json:"lastUsedAt"`
}

type apiTokensContext struct {
	WorkspaceID   int64          `json:"workspaceId"`
	WorkspaceName string         `json:"workspaceName"`
	Role          string         `json:"role"`
	Tokens        []apiTokenItem `json:"tokens"`
	Scopes        []struct {
		Permission string `json:"permission"`
		Group      string `json:"group"`
		Action     string `json:"action"`
	} `json:"scopes"`
}

func TestWorkspaceAPITokensListCreateRevoke(t *testing.T) {
	service, db := testIdentity(t)
	ctx := context.Background()
	owner, err := service.BootstrapFirstOwner(ctx, identity.BootstrapInput{
		Email: "owner@example.com", Password: "owner-long-password", WorkspaceName: "Alpha",
	}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	wsID := strconv.FormatInt(int64(owner.WorkspaceID), 10)
	base := "/workspaces/" + wsID + "/settings/tokens"
	handler := New(service, "service-secret", "https://app.example")

	ownerPrincipal, err := service.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.WorkspaceRead)
	if err != nil {
		t.Fatal(err)
	}
	expired, err := service.CreateAPIToken(ctx, ownerPrincipal, "expired token", []identity.Permission{identity.WorkspaceRead}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE api_tokens SET expires_at = ? WHERE id = ?`, time.Now().UTC().Add(-time.Hour).Format(time.RFC3339Nano), expired.ID); err != nil {
		t.Fatal(err)
	}
	active, err := service.CreateAPIToken(ctx, ownerPrincipal, "active token", []identity.Permission{identity.WorkspaceRead}, nil, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}

	ownerSession, err := service.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	do := func(method, target string, sess identity.NewSession, csrf, body string) *httptest.ResponseRecorder {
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
	load := func() apiTokensContext {
		t.Helper()
		response := do(http.MethodGet, base, ownerSession, "", "")
		if response.Code != http.StatusOK {
			t.Fatalf("GET tokens status = %d: %s", response.Code, response.Body.String())
		}
		if strings.Contains(response.Body.String(), expired.Secret) || strings.Contains(response.Body.String(), active.Secret) {
			t.Fatal("list leaked a token secret")
		}
		var out apiTokensContext
		if err := json.Unmarshal(response.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	byName := func() map[string]apiTokenItem {
		out := map[string]apiTokenItem{}
		for _, item := range load().Tokens {
			out[item.Name] = item
		}
		return out
	}

	if response := do(http.MethodGet, base, identity.NewSession{}, "", ""); response.Code != http.StatusUnauthorized {
		t.Fatalf("signed-out list status = %d, want 401", response.Code)
	}
	otherID := insertGeneralUser(t, db, owner.WorkspaceID, "other@example.com", "tokens-other", []identity.Permission{identity.WorkspaceRead})
	otherSession, err := service.CreateSession(ctx, otherID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	// Another member sees only their own (empty) list, never the owner's tokens.
	if response := do(http.MethodGet, base, otherSession, "", ""); response.Code != http.StatusOK || strings.Contains(response.Body.String(), "active token") {
		t.Fatalf("other member list status = %d body %s, want 200 without owner tokens", response.Code, response.Body.String())
	}
	// Non-member workspace is denied.
	if response := do(http.MethodGet, "/workspaces/999999/settings/tokens", ownerSession, "", ""); response.Code != http.StatusForbidden {
		t.Fatalf("non-member list status = %d, want 403", response.Code)
	}

	context := load()
	if context.WorkspaceName != "Alpha" || context.Role != string(identity.Owner) || len(context.Scopes) == 0 {
		t.Fatalf("context facts: %+v", context)
	}
	statuses := byName()
	if statuses["expired token"].Status != "expired" || statuses["active token"].Status != "active" {
		t.Fatalf("statuses = %+v, want expired+active", statuses)
	}
	if statuses["active token"].ID != active.ID.String() {
		t.Fatalf("token ID = %q", statuses["active token"].ID)
	}
	if len(statuses["active token"].Scopes) != 1 || statuses["active token"].Scopes[0] != string(identity.WorkspaceRead) {
		t.Fatalf("active token scopes = %v", statuses["active token"].Scopes)
	}

	// Create guards: CSRF, empty scopes, bad/past expiry, scope the actor lacks.
	create := func(csrf, body string) *httptest.ResponseRecorder {
		return do(http.MethodPost, base+"/create", ownerSession, csrf, body)
	}
	if response := create("", `{"name":"x","scopes":["workspace:read"]}`); response.Code != http.StatusForbidden {
		t.Fatalf("create without CSRF status = %d, want 403", response.Code)
	}
	if response := create(ownerSession.CSRFSecret, `{"name":"x","scopes":[]}`); response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"scopes"`) {
		t.Fatalf("create without scopes status = %d body %s, want 422 scopes field", response.Code, response.Body.String())
	}
	if response := create(ownerSession.CSRFSecret, `{"name":"x","scopes":["workspace:read"],"expiresAt":"not-a-date"}`); response.Code != http.StatusUnprocessableEntity || !strings.Contains(response.Body.String(), `"expiresAt"`) {
		t.Fatalf("create bad expiry status = %d body %s, want 422 expiresAt field", response.Code, response.Body.String())
	}
	past := time.Now().UTC().AddDate(0, 0, -1).Format("2006-01-02")
	if response := create(ownerSession.CSRFSecret, fmt.Sprintf(`{"name":"x","scopes":["workspace:read"],"expiresAt":%q}`, past)); response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("create past expiry status = %d, want 422", response.Code)
	}
	// Other member lacks clients:create; creating with it must be refused and persist nothing.
	if response := do(http.MethodPost, base+"/create", otherSession, otherSession.CSRFSecret, `{"name":"escalated","scopes":["clients:create"]}`); response.Code != http.StatusForbidden {
		t.Fatalf("create with unavailable scope status = %d body %s, want 403", response.Code, response.Body.String())
	}
	var count int
	if err := db.QueryRow(`SELECT count(*) FROM api_tokens WHERE name = 'escalated'`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("escalated tokens persisted = %d err %v", count, err)
	}

	// Create succeeds: secret returned once, token listed active without the secret.
	future := time.Now().UTC().AddDate(0, 0, 30).Format("2006-01-02")
	response := create(ownerSession.CSRFSecret, fmt.Sprintf(`{"name":"created token","scopes":["workspace:read"],"expiresAt":%q}`, future))
	if response.Code != http.StatusOK {
		t.Fatalf("create status = %d: %s", response.Code, response.Body.String())
	}
	created := decodeJSON(t, response)
	secret, _ := created["secret"].(string)
	if secret == "" || created["name"] != "created token" {
		t.Fatalf("create result = %v", created)
	}
	if _, err := service.AuthenticateAPIToken(ctx, secret, identity.WorkspaceRead, identity.AuditContext{}); err != nil {
		t.Fatalf("created secret does not authenticate: %v", err)
	}
	createdItem := byName()["created token"]
	if createdItem.Status != "active" || createdItem.ID != fmt.Sprint(created["tokenId"]) {
		t.Fatalf("created item = %+v result %v", createdItem, created)
	}
	if strings.Contains(fmt.Sprint(load()), secret) {
		t.Fatal("list after create leaked the secret")
	}

	// Revoke guards: confirmation, unknown id, another user's token.
	revoke := func(sess identity.NewSession, body string) *httptest.ResponseRecorder {
		return do(http.MethodPost, base+"/revoke", sess, sess.CSRFSecret, body)
	}
	if response := revoke(ownerSession, fmt.Sprintf(`{"tokenId":%q,"confirm":false}`, active.ID.String())); response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unconfirmed revoke status = %d, want 422", response.Code)
	}
	if byName()["active token"].Status != "active" {
		t.Fatalf("unconfirmed revoke changed state: %+v", byName()["active token"])
	}
	if response := revoke(ownerSession, `{"tokenId":"nope","confirm":true}`); response.Code != http.StatusNotFound {
		t.Fatalf("unknown revoke status = %d, want 404", response.Code)
	}
	if response := revoke(otherSession, fmt.Sprintf(`{"tokenId":%q,"confirm":true}`, active.ID.String())); response.Code != http.StatusNotFound {
		t.Fatalf("other-user revoke status = %d, want 404", response.Code)
	}
	if byName()["active token"].Status != "active" {
		t.Fatalf("other-user revoke changed state: %+v", byName()["active token"])
	}
	// Confirmed revoke persists; repeat revoke is an honest 404 and the secret dies.
	if response := revoke(ownerSession, fmt.Sprintf(`{"tokenId":%q,"confirm":true}`, active.ID.String())); response.Code != http.StatusOK {
		t.Fatalf("revoke status = %d: %s", response.Code, response.Body.String())
	}
	revokedItem := byName()["active token"]
	if revokedItem.Status != "revoked" || revokedItem.RevokedAt == nil {
		t.Fatalf("revoked item = %+v", revokedItem)
	}
	if _, err := service.AuthenticateAPIToken(ctx, active.Secret, identity.WorkspaceRead, identity.AuditContext{}); err == nil {
		t.Fatal("revoked token secret still authenticates")
	}
	if response := revoke(ownerSession, fmt.Sprintf(`{"tokenId":%q,"confirm":true}`, active.ID.String())); response.Code != http.StatusNotFound {
		t.Fatalf("repeat revoke status = %d, want 404", response.Code)
	}
}
