package web

import (
	"html"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestClientListPastLastPageKeepsRecoveryLink(t *testing.T) {
	env := newClientsTestEnv(t)
	env.seedClient(t, "Ada")
	for _, query := range []string{"?all=1&page=2", "?all=1&page=2&filter=displayName:contains:Ada"} {
		response := request(env.routes, http.MethodGet, env.listPath()+query, nil, env.viewerCookies, nil)
		body := html.UnescapeString(response.Body.String())
		if response.Code != http.StatusOK || !strings.Contains(body, "This page is empty. 1 rows match in total.") ||
			strings.Contains(body, "No clients match") || strings.Contains(body, "Add your first client") ||
			!strings.Contains(body, "page=1") {
			t.Fatalf("past-end list = %d: %s", response.Code, body)
		}
	}
}

func TestClientListReflectsConflictAndDeniedEdit(t *testing.T) {
	env := newClientsTestEnv(t)
	created := request(env.routes, http.MethodPost, env.listPath(), url.Values{"csrf": {env.csrf}, "display_name": {"Before"}}, env.cookies, nil)
	if created.Code != http.StatusSeeOther {
		t.Fatalf("create = %d: %s", created.Code, created.Body.String())
	}
	path := created.Header().Get("Location")
	updated := request(env.routes, http.MethodPost, path, url.Values{"csrf": {env.csrf}, "version": {"1"}, "display_name": {"Current"}}, env.cookies, nil)
	if updated.Code != http.StatusSeeOther {
		t.Fatalf("update = %d: %s", updated.Code, updated.Body.String())
	}
	stale := request(env.routes, http.MethodPost, path, url.Values{"csrf": {env.csrf}, "version": {"1"}, "display_name": {"Stale"}}, env.cookies, nil)
	denied := request(env.routes, http.MethodPost, path, url.Values{"csrf": {env.viewerCSRF}, "version": {"2"}, "display_name": {"Unauthorized"}}, env.viewerCookies, nil)
	if stale.Code != http.StatusPreconditionFailed || denied.Code != http.StatusForbidden {
		t.Fatalf("stale = %d, denied = %d", stale.Code, denied.Code)
	}
	list := request(env.routes, http.MethodGet, env.listPath()+"?all=1", nil, env.viewerCookies, nil)
	body := list.Body.String()
	if list.Code != http.StatusOK || !strings.Contains(body, ">Current<") || strings.Contains(body, ">Stale<") || strings.Contains(body, ">Unauthorized<") {
		t.Fatalf("list after rejected edits = %d: %s", list.Code, body)
	}
}

func TestClientSavedViewUpdateChangesAppliedFilter(t *testing.T) {
	env := newClientsTestEnv(t)
	env.seedClient(t, "Ada")
	env.seedClient(t, "Bea")
	viewsPath := "/workspaces/" + env.workspaceID.String() + "/lists/clients/views"
	created := request(env.routes, http.MethodPost, viewsPath, url.Values{"csrf": {env.csrf}, "name": {"Selection"}, "query": {"filter=displayName:contains:Ada"}}, env.cookies, nil)
	if created.Code != http.StatusSeeOther {
		t.Fatalf("create view = %d: %s", created.Code, created.Body.String())
	}
	body := request(env.routes, http.MethodGet, env.listPath()+"?all=1", nil, env.cookies, nil).Body.String()
	match := clientViewApplyLink.FindStringSubmatch(body)
	if match == nil {
		t.Fatal("saved view is missing")
	}
	updated := request(env.routes, http.MethodPost, viewsPath+"/"+match[1]+"/update", url.Values{"csrf": {env.csrf}, "query": {"filter=displayName:contains:Bea"}}, env.cookies, nil)
	if updated.Code != http.StatusSeeOther {
		t.Fatalf("update view = %d: %s", updated.Code, updated.Body.String())
	}
	applied := request(env.routes, http.MethodPost, viewsPath+"/"+match[1]+"/apply", url.Values{"csrf": {env.csrf}}, env.cookies, nil)
	if applied.Code != http.StatusSeeOther {
		t.Fatalf("apply view = %d: %s", applied.Code, applied.Body.String())
	}
	list := request(env.routes, http.MethodGet, applied.Header().Get("Location"), nil, env.cookies, nil)
	parts := strings.SplitN(list.Body.String(), `id="list-results"`, 2)
	if list.Code != http.StatusOK || len(parts) != 2 || !strings.Contains(parts[1], ">Bea<") || strings.Contains(parts[1], ">Ada<") {
		t.Fatalf("updated view results = %d: %s", list.Code, list.Body.String())
	}
}
