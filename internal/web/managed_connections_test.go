package web

import (
	"bytes"
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/i18n"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
	"example.com/dynamis-code/apps-template/internal/workspaceemail"
)

func TestManagedConnectionReviewShowsEffectiveAndFallback(t *testing.T) {
	catalog, err := i18n.New()
	if err != nil {
		t.Fatal(err)
	}
	data := managedConnectionsPageData{
		Page: viewmodel.PageData{Catalog: catalog, Locale: "en", CSRF: "csrf"},
		View: workspaceemail.ManagedView{
			TargetName:   "Child",
			Effective:    workspaceemail.ConnectionSummary{Configured: true, Provider: "smtp", SenderAddress: "effective@example.com", ManagerName: "Parent", Locked: true},
			AfterRemoval: workspaceemail.ConnectionSummary{Configured: true, Provider: "resend", SenderAddress: "fallback@example.com"},
			ReviewToken:  "review-token",
		},
		Review: "review_remove", Path: "/connections",
	}
	var body bytes.Buffer
	if err := managedConnectionsPage(data).Render(context.Background(), &body); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"Child", "effective@example.com", "Parent", "Locked", "fallback@example.com", `value="review-token"`, `value="remove"`} {
		if !strings.Contains(body.String(), text) {
			t.Errorf("review missing %q", text)
		}
	}
	data.View.AfterRemoval = workspaceemail.ConnectionSummary{}
	body.Reset()
	if err := managedConnectionsPage(data).Render(context.Background(), &body); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body.String(), "No valid source or fallback connection") || !strings.Contains(body.String(), `value="remove" disabled`) {
		t.Fatalf("missing fallback must block removal: %s", body.String())
	}
}

func TestManagedConnectionPageDistinguishesPermissionAndLoadFailure(t *testing.T) {
	handler, db, auth, _, workspace, owner := emailWebTest(t)
	var target identity.WorkspaceID
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err := db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES (?, ?) RETURNING id`, "Child", now).Scan(&target); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, target, workspace, now, `{}`); err != nil {
		t.Fatal(err)
	}
	cookies, csrf := noJSSession(t, auth, owner.UserID)
	path := "/workspaces/" + workspace.String() + "/settings/managed-workspaces/" + target.String() + "/connections"
	denied := request(handler, http.MethodGet, path, nil, cookies, nil)
	if denied.Code != http.StatusForbidden {
		t.Fatalf("missing management authority: status %d", denied.Code)
	}
	if _, err := db.Exec(`UPDATE managed_workspace_relationships SET grants = ? WHERE workspace_id = ?`, `{"connections":{"exercise":true}}`, target); err != nil {
		t.Fatal(err)
	}
	stale := request(handler, http.MethodPost, path, url.Values{"csrf": {csrf}, "action": {"apply"}, "review_token": {"old-token"}}, cookies, nil)
	if stale.Code != http.StatusOK || !strings.Contains(stale.Body.String(), "The connection or authority changed.") {
		t.Fatalf("stale connection review: status %d, body %s", stale.Code, stale.Body.String())
	}
	invalidCSRF := request(handler, http.MethodPost, path, url.Values{"csrf": {"invalid"}, "action": {"remove"}, "review_token": {"old-token"}}, cookies, nil)
	if invalidCSRF.Code != http.StatusForbidden {
		t.Fatalf("invalid CSRF token: status %d", invalidCSRF.Code)
	}
	if _, err := db.Exec(`DROP TABLE managed_email_connections`); err != nil {
		t.Fatal(err)
	}
	failed := request(handler, http.MethodGet, path, nil, cookies, nil)
	if failed.Code != http.StatusInternalServerError || strings.Contains(failed.Body.String(), "managed_email_connections") {
		t.Fatalf("connection load failure: status %d, body %s", failed.Code, failed.Body.String())
	}
}
