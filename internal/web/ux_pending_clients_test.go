package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/scheduling"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

func TestUXPendingClientPermissionRevocation(t *testing.T) {
	env := newClientsTestEnv(t)
	env.seedClient(t, "Synthetic Private Client")
	before := request(env.routes, http.MethodGet, env.listPath()+"?q=Synthetic", nil, env.viewerCookies, nil)
	if before.Code != http.StatusOK || !strings.Contains(before.Body.String(), "Synthetic Private Client") {
		t.Fatalf("initial client access = %d: %s", before.Code, before.Body.String())
	}
	if _, err := env.db.Exec(`UPDATE workspace_roles SET grants = '[{"Permission":"workspace:read"}]' WHERE workspace_id = ? AND id = 'client-reader'`, env.workspaceID); err != nil {
		t.Fatal(err)
	}
	for _, headers := range []map[string]string{nil, {"HX-Request": "true"}} {
		after := request(env.routes, http.MethodGet, env.listPath()+"?q=Synthetic", nil, env.viewerCookies, headers)
		if after.Code != http.StatusForbidden || strings.Contains(after.Body.String(), "Synthetic Private Client") {
			t.Errorf("revoked client access = %d: %s", after.Code, after.Body.String())
		}
	}
}

func TestUXPendingWorkspaceWithoutMembership(t *testing.T) {
	env := newClientsTestEnv(t)
	var user identity.UserID
	if err := env.db.QueryRow(`INSERT INTO users (email, created_at) VALUES ('unassigned@example.com', 'now') RETURNING id`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	cookies, _ := noJSSession(t, env.auth, user)
	page := request(env.routes, http.MethodGet, "/", nil, cookies, nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "No workspace memberships.") || !strings.Contains(page.Body.String(), `href="/recoverable-workspaces"`) || strings.Contains(page.Body.String(), `href="/workspaces/`+env.workspaceID.String()+`"`) {
		t.Fatalf("unassigned home = %d: %s", page.Code, page.Body.String())
	}
	denied := request(env.routes, http.MethodGet, "/workspaces/"+env.workspaceID.String(), nil, cookies, nil)
	if denied.Code != http.StatusNotFound {
		t.Fatalf("unassigned workspace access = %d", denied.Code)
	}
}

func TestUXPendingDashboardHidesRevokedClientCard(t *testing.T) {
	env := newClientsTestEnv(t)
	path := "/workspaces/" + env.workspaceID.String()
	before := request(env.routes, http.MethodGet, path, nil, env.viewerCookies, nil)
	if before.Code != http.StatusOK || !strings.Contains(before.Body.String(), `href="`+env.listPath()+`"`) {
		t.Fatalf("dashboard before revocation = %d", before.Code)
	}
	if _, err := env.db.Exec(`UPDATE workspace_roles SET grants = '[{"Permission":"workspace:read"}]' WHERE workspace_id = ? AND id = 'client-reader'`, env.workspaceID); err != nil {
		t.Fatal(err)
	}
	after := request(env.routes, http.MethodGet, path, nil, env.viewerCookies, nil)
	if after.Code != http.StatusOK || strings.Contains(after.Body.String(), `href="`+env.listPath()+`"`) || strings.Contains(after.Body.String(), "No actions match these filters.") {
		t.Fatalf("dashboard after revocation = %d", after.Code)
	}
}

func TestUXPendingClientDuplicateAndLongNotes(t *testing.T) {
	env := newClientsTestEnv(t)
	notes := strings.Repeat("synthetic long note ", 200) + "end"
	for _, name := range []string{"First synthetic", "Second synthetic"} {
		created := request(env.routes, http.MethodPost, env.listPath()+"/new", url.Values{
			"csrf": {env.csrf}, "display_name": {name}, "email": {"same@example.com"}, "notes": {notes},
		}, env.cookies, nil)
		if created.Code != http.StatusSeeOther {
			t.Fatalf("create %s = %d: %s", name, created.Code, created.Body.String())
		}
		detail := request(env.routes, http.MethodGet, created.Header().Get("Location"), nil, env.cookies, nil)
		if detail.Code != http.StatusOK || !strings.Contains(detail.Body.String(), notes) {
			t.Fatalf("detail for %s lost long notes: %d", name, detail.Code)
		}
		if strings.Contains(detail.Body.String(), "Possible duplicate client.") {
			t.Errorf("manual creation should not show an intake duplicate warning for %s", name)
		}
	}
}

func TestUXPendingFieldDeletionRequiresConfirmation(t *testing.T) {
	env := newClientsTestEnv(t)
	created := request(env.routes, http.MethodPost, env.fieldsPath(), url.Values{"csrf": {env.csrf}, "label": {"Synthetic field"}, "type": {"text"}}, env.cookies, nil)
	if created.Code != http.StatusSeeOther {
		t.Fatalf("create field = %d", created.Code)
	}
	var id clients.FieldID
	if err := env.db.QueryRow(`SELECT id FROM client_fields WHERE label = 'Synthetic field'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	path := env.fieldsPath() + "/" + id.String()
	archived := request(env.routes, http.MethodPost, path+"/archive", url.Values{"csrf": {env.csrf}}, env.cookies, nil)
	if archived.Code != http.StatusSeeOther {
		t.Fatalf("archive field = %d", archived.Code)
	}
	viewer := request(env.routes, http.MethodPost, path+"/delete", url.Values{"csrf": {env.viewerCSRF}}, env.viewerCookies, nil)
	if viewer.Code != http.StatusForbidden {
		t.Fatalf("viewer unconfirmed delete = %d", viewer.Code)
	}
	if _, err := env.db.Exec(`UPDATE workspace_roles SET grants = '[{"Permission":"workspace:read"},{"Permission":"client_fields:delete"}]' WHERE workspace_id = ? AND id = 'client-reader'`, env.workspaceID); err != nil {
		t.Fatal(err)
	}
	partial := request(env.routes, http.MethodPost, path+"/delete", url.Values{"csrf": {env.viewerCSRF}}, env.viewerCookies, nil)
	if partial.Code != http.StatusForbidden {
		t.Fatalf("delete without client update permission = %d", partial.Code)
	}
	if _, err := env.db.Exec(`UPDATE workspace_roles SET grants = '[{"Permission":"workspace:read"},{"Permission":"client_fields:delete"},{"Permission":"clients:update"}]' WHERE workspace_id = ? AND id = 'client-reader'`, env.workspaceID); err != nil {
		t.Fatal(err)
	}
	writeOnly := request(env.routes, http.MethodPost, path+"/delete", url.Values{"csrf": {env.viewerCSRF}}, env.viewerCookies, nil)
	if writeOnly.Code != http.StatusUnprocessableEntity || strings.Contains(writeOnly.Body.String(), "Synthetic field") {
		t.Fatalf("write-only unconfirmed delete = %d", writeOnly.Code)
	}
	refused := request(env.routes, http.MethodPost, path+"/delete", url.Values{"csrf": {env.csrf}}, env.cookies, nil)
	if refused.Code != http.StatusUnprocessableEntity || !strings.Contains(refused.Body.String(), "Permanently delete this field?") {
		t.Fatalf("unconfirmed delete = %d", refused.Code)
	}
	var count int
	if err := env.db.QueryRow(`SELECT COUNT(*) FROM client_fields WHERE id = ?`, id).Scan(&count); err != nil || count != 1 {
		t.Fatalf("field after unconfirmed delete = %d, %v", count, err)
	}
	deleted := request(env.routes, http.MethodPost, path+"/delete", url.Values{"csrf": {env.csrf}, "confirm_delete": {"yes"}}, env.cookies, nil)
	if deleted.Code != http.StatusSeeOther {
		t.Fatalf("confirmed delete = %d", deleted.Code)
	}
}

func TestUXPendingDashboardHidesRestrictedFeature(t *testing.T) {
	env := newClientsTestEnv(t)
	env.seedClient(t, "Restricted synthetic client")
	var parent identity.WorkspaceID
	if err := env.db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES ('Synthetic manager', 'now') RETURNING id`).Scan(&parent); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, 'now')`, env.workspaceID, parent); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.Exec(`INSERT INTO managed_feature_restrictions (workspace_id, feature) VALUES (?, 'clients')`, env.workspaceID); err != nil {
		t.Fatal(err)
	}
	workspacePath := "/workspaces/" + env.workspaceID.String()
	page := request(env.routes, http.MethodGet, workspacePath, nil, env.cookies, nil)
	if page.Code != http.StatusOK || strings.Contains(page.Body.String(), `href="`+env.listPath()+`"`) || strings.Contains(page.Body.String(), "Restricted synthetic client") || !strings.Contains(page.Body.String(), `href="`+workspacePath+`/settings`) {
		t.Fatalf("restricted dashboard = %d; clients link=%t, client data=%t, settings link=%t", page.Code, strings.Contains(page.Body.String(), `href="`+env.listPath()+`"`), strings.Contains(page.Body.String(), "Restricted synthetic client"), strings.Contains(page.Body.String(), `href="`+workspacePath+`/settings`))
	}
	for _, restricted := range []string{"/clients", "/client-fields", "/engagements", "/engagement-stages", "/intake"} {
		if strings.Contains(page.Body.String(), `href="`+workspacePath+restricted) {
			t.Errorf("restricted navigation still links to %s", restricted)
		}
	}
	settings := request(env.routes, http.MethodGet, workspacePath+"/settings", nil, env.cookies, nil)
	if settings.Code != http.StatusSeeOther || !strings.HasPrefix(settings.Header().Get("Location"), workspacePath+"/settings/") {
		t.Fatalf("settings redirect after client restriction = %d", settings.Code)
	}
	settings = request(env.routes, http.MethodGet, settings.Header().Get("Location"), nil, env.cookies, nil)
	if settings.Code != http.StatusOK {
		t.Fatalf("settings page after client restriction = %d", settings.Code)
	}
	list := request(env.routes, http.MethodGet, env.listPath(), nil, env.cookies, nil)
	if list.Code == http.StatusOK {
		t.Fatal("restricted client list remained accessible")
	}
}

func TestUXPendingDashboardReportsUnexpectedServiceFailure(t *testing.T) {
	env := newClientsTestEnv(t)
	path := "/workspaces/" + env.workspaceID.String()
	before := request(env.routes, http.MethodGet, path, nil, env.cookies, nil)
	if before.Code != http.StatusOK {
		t.Fatalf("dashboard before failure = %d", before.Code)
	}
	if _, err := env.db.Exec(`ALTER TABLE engagement_next_actions RENAME TO synthetic_unavailable_actions`); err != nil {
		t.Fatal(err)
	}
	after := request(env.routes, http.MethodGet, path, nil, env.cookies, nil)
	if after.Code != http.StatusInternalServerError {
		t.Fatalf("dashboard with unavailable action table = %d", after.Code)
	}
}

func TestUXPendingWorkspaceHidesOtherRestrictedFeatures(t *testing.T) {
	env := newClientsTestEnv(t)
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	handler, err := NewHandler(env.auth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	handler.EnableCatalog(catalog.NewService(env.db, env.auth, nil))
	handler.EnableScheduling(scheduling.NewService(env.db, env.auth))
	handler.EnableTransactions(transactions.NewService(env.db, env.auth))
	routes := handler.Routes()
	path := "/workspaces/" + env.workspaceID.String()
	before := request(routes, http.MethodGet, path, nil, env.cookies, nil)
	for _, suffix := range []string{"/catalog", "/scheduling", "/transactions"} {
		if before.Code != http.StatusOK || !strings.Contains(before.Body.String(), `href="`+path+suffix+`"`) {
			t.Fatalf("initial %s navigation unavailable: %d", suffix, before.Code)
		}
	}
	var parent identity.WorkspaceID
	if err := env.db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES ('Synthetic manager', 'now') RETURNING id`).Scan(&parent); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, 'now')`, env.workspaceID, parent); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		feature string
		hidden  []string
		visible string
	}{
		{"catalog", []string{"/catalog", "/scheduling"}, "/transactions"},
		{"transactions", []string{"/transactions", "/settings/transactions/methods", "/settings/transactions/categories"}, "/catalog"},
	} {
		t.Run(tc.feature, func(t *testing.T) {
			if _, err := env.db.Exec(`DELETE FROM managed_feature_restrictions WHERE workspace_id = ?`, env.workspaceID); err != nil {
				t.Fatal(err)
			}
			if _, err := env.db.Exec(`INSERT INTO managed_feature_restrictions (workspace_id, feature) VALUES (?, ?)`, env.workspaceID, tc.feature); err != nil {
				t.Fatal(err)
			}
			page := request(routes, http.MethodGet, path, nil, env.cookies, nil)
			if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), `href="`+path+tc.visible+`"`) {
				t.Fatalf("unrelated navigation unavailable: %d", page.Code)
			}
			for _, suffix := range tc.hidden {
				if strings.Contains(page.Body.String(), `href="`+path+suffix) {
					t.Errorf("restricted navigation still links to %s", suffix)
				}
			}
		})
	}
}

func TestUXPendingWorkspaceHidesRestrictedFileFeature(t *testing.T) {
	env := newFilesTestEnv(t, 1024, 4096)
	path := "/workspaces/" + env.workspaceID.String()
	before := request(env.routes, http.MethodGet, path, nil, env.cookies, nil)
	if before.Code != http.StatusOK || !strings.Contains(before.Body.String(), `href="`+env.filesPath()+`"`) {
		t.Fatalf("initial file navigation unavailable: %d", before.Code)
	}
	var parent identity.WorkspaceID
	if err := env.db.QueryRow(`INSERT INTO workspaces (name, created_at) VALUES ('Synthetic manager', 'now') RETURNING id`).Scan(&parent); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.Exec(`INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at) VALUES (?, ?, 'now')`, env.workspaceID, parent); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.Exec(`INSERT INTO managed_feature_restrictions (workspace_id, feature) VALUES (?, 'files')`, env.workspaceID); err != nil {
		t.Fatal(err)
	}
	after := request(env.routes, http.MethodGet, path, nil, env.cookies, nil)
	if after.Code != http.StatusOK || strings.Contains(after.Body.String(), `href="`+env.filesPath()+`"`) {
		t.Fatalf("restricted file navigation = %d", after.Code)
	}
}
