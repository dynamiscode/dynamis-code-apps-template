package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestWorkspaceCreationDistinguishesFailures(t *testing.T) {
	h, _, _, _, db := testWebWithMFARawDB(t, 10, false)
	handler := h.Routes()
	cookies, csrf := loginWorkspaceUser(t, handler, "owner@example.com", "long-enough-password")
	if _, err := db.Exec(`CREATE TRIGGER fail_workspace_insert BEFORE INSERT ON workspaces BEGIN SELECT RAISE(ABORT, 'storage unavailable'); END`); err != nil {
		t.Fatal(err)
	}
	form := url.Values{"csrf": {csrf}, "name": {"Retained name"}, "locale": {"es"}}
	response := request(handler, http.MethodPost, "/workspaces", form, cookies, nil)
	if response.Code != http.StatusServiceUnavailable || !strings.Contains(response.Body.String(), "The workspace could not be created") || !strings.Contains(response.Body.String(), "Retained name") || strings.Contains(response.Body.String(), "Enter a workspace name between") {
		t.Fatalf("operational failure = %d: %s", response.Code, response.Body.String())
	}
	h.SetWorkspaceMode(config.WorkspaceModeSingle)
	response = request(handler, http.MethodPost, "/workspaces", form, cookies, nil)
	if response.Code != http.StatusForbidden || !strings.Contains(response.Body.String(), "unavailable in single-workspace mode") || strings.Contains(response.Body.String(), "Enter a workspace name between") {
		t.Fatalf("disabled failure = %d: %s", response.Code, response.Body.String())
	}
}

func TestCreatorCountsFlagUnknownWithoutWorkspaceNames(t *testing.T) {
	h, _, _, owner, db := testWebWithMFARawDB(t, 10, false)
	handler := h.Routes()
	cookies, csrf := loginWorkspaceUser(t, handler, "owner@example.com", "long-enough-password")
	if _, err := db.Exec(`INSERT INTO workspaces (name, locale, created_at) VALUES ('Private unrelated workspace', 'en', '2026')`); err != nil {
		t.Fatal(err)
	}
	response := request(handler, http.MethodGet, "/instance/workspace-allowances", nil, cookies, nil)
	body := response.Body.String()
	if response.Code != http.StatusOK || !strings.Contains(body, "Counts may be incomplete") || !strings.Contains(body, "Known created workspaces:") || strings.Contains(body, "Private unrelated workspace") {
		t.Fatalf("creator count privacy = %d: %s", response.Code, body)
	}
	response = request(handler, http.MethodPost, "/instance/workspace-allowances", url.Values{"csrf": {csrf}, "user_id": {owner.UserID.String()}, "limit": {"10"}}, cookies, nil)
	body = response.Body.String()
	if !strings.Contains(body, "Review this allowance") || !strings.Contains(body, "total may be higher") || strings.Contains(body, "Private unrelated workspace") {
		t.Fatalf("uncertain allowance review = %d: %s", response.Code, body)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM workspace_creation_allowances WHERE user_id = ?`, owner.UserID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("review unexpectedly saved allowance: count=%d err=%v", count, err)
	}
}
