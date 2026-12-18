//go:build browser

package ssrtest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func TestSSRWorkspaceExportLimitNoJavaScript(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	_, caFile := workspaceSMTP(t)
	origin, workspace, dbPath := startSSRWorkspaceAppWithDB(t, "root", caFile)
	db, err := database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: dbPath, MaxOpenConns: 1, MaxIdleConns: 1})
	must(t, err)
	_, err = db.Exec(`WITH RECURSIVE n(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM n WHERE x<1001)
		INSERT INTO audit_events (event_type, auth_method, workspace_id, target_type, action, outcome, metadata, created_at)
		SELECT 'fixture.limit', 'test', ?, 'workspace', 'fixture', 'success', '{}', '2026-01-01T00:00:00Z' FROM n`, workspace)
	must(t, err)
	must(t, db.Close())

	tab := fixture.newTab(t, 375, 812, "")
	disableJS(t, tab)
	navigate(t, tab, origin+"/login")
	fill(t, tab, "#email", fixtureOwnerEmail)
	fill(t, tab, "#password", fixturePassword)
	click(t, tab, `form:has(#email) button[type="submit"]`)
	eventually(t, tab, `location.pathname !== '/login'`, "sign-in failed")
	path := fmt.Sprintf("/workspaces/%d/settings/export", workspace)
	navigate(t, tab, origin+path)
	click(t, tab, `a[data-webmcp-tool="workspace-export-v1"]`)
	waitVisible(t, tab, `[role="alert"]`)
	message := eval[string](t, tab, `document.querySelector('[role="alert"]').textContent`)
	if !strings.Contains(message, "exceeds the export limit") || !strings.Contains(message, "Contact your administrator for a separate backup") {
		t.Fatalf("export recovery message = %q", message)
	}
	if !strings.HasPrefix(tab.URL(), origin+path+"?") {
		t.Fatalf("export recovery URL = %s", tab.URL())
	}
	waitVisible(t, tab, `a[data-webmcp-tool="workspace-export-v1"]`)
	if eval[bool](t, tab, `document.documentElement.scrollWidth > window.innerWidth`) {
		t.Fatal("export recovery overflows the narrow viewport")
	}

	cookies, err := tab.Context().Cookies()
	must(t, err)
	request, err := http.NewRequest(http.MethodGet, origin+path+"/download", nil)
	must(t, err)
	for _, cookie := range cookies {
		if cookie.Name == "session" {
			request.AddCookie(&http.Cookie{Name: cookie.Name, Value: cookie.Value})
		}
	}
	response, err := http.DefaultClient.Do(request)
	must(t, err)
	defer response.Body.Close()
	var problem map[string]any
	if err := json.NewDecoder(response.Body).Decode(&problem); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusConflict || problem["code"] != "export-limit" || problem["transactions"] != nil || problem["workspace"] != nil {
		t.Fatalf("programmatic export = %d %#v", response.StatusCode, problem)
	}
}
