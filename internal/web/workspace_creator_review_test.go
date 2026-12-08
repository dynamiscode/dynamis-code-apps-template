package web

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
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

func TestWorkspaceCreationAllowanceErrorPreservesHomeNavigation(t *testing.T) {
	h, _, workspaceID, owner, db := testWebWithMFARawDB(t, 10, false)
	routes := h.Routes()
	ownerCookies, ownerCSRF := loginWorkspaceUser(t, routes, "owner@example.com", "long-enough-password")
	var targetID identity.UserID
	if err := db.QueryRow(`INSERT INTO users (email, password_hash, email_verified_at, created_at)
		SELECT ?, password_hash, created_at, created_at FROM users WHERE id = ? RETURNING id`, "target@example.com", owner.UserID).Scan(&targetID); err != nil {
		t.Fatal(err)
	}
	var memberID identity.MemberID
	if err := db.QueryRow(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at)
		VALUES (?, ?, ?, ?) RETURNING id`, workspaceID, targetID, identity.Member, time.Now().UTC().Format(time.RFC3339Nano)).Scan(&memberID); err != nil {
		t.Fatal(err)
	}
	ownership := "/workspaces/" + workspaceID.String() + "/ownership"
	proposal := request(routes, http.MethodPost, ownership, url.Values{
		"csrf": {ownerCSRF}, "action": {"propose"}, "member_id": {memberID.String()},
		"confirm": {"yes"}, "password": {"long-enough-password"},
	}, ownerCookies, nil)
	if proposal.Code != http.StatusSeeOther {
		t.Fatalf("ownership proposal = %d: %s", proposal.Code, proposal.Body.String())
	}
	if _, err := db.Exec(`INSERT INTO workspace_creation_allowances (user_id, workspace_limit) VALUES (?, 0), (?, 0)`, owner.UserID, targetID); err != nil {
		t.Fatal(err)
	}
	targetCookies, targetCSRF := loginWorkspaceUser(t, routes, "target@example.com", "long-enough-password")
	for _, tc := range []struct {
		name    string
		cookies []*http.Cookie
		csrf    string
		admin   bool
	}{
		{"owner", ownerCookies, ownerCSRF, true},
		{"recipient", targetCookies, targetCSRF, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response := request(routes, http.MethodPost, "/workspaces", url.Values{
				"csrf": {tc.csrf}, "name": {"Retained workspace"}, "locale": {"es"},
			}, tc.cookies, nil)
			body := response.Body.String()
			for _, want := range []string{
				"workspace creation allowance has been reached", `value="Retained workspace"`,
				`selected value="es"`,
				`href="` + ownership + `"`,
			} {
				if !strings.Contains(body, want) {
					t.Errorf("response missing %q: %s", want, body)
				}
			}
			if tc.admin && !strings.Contains(body, `href="/workspaces/`+workspaceID.String()+`"`) {
				t.Errorf("owner workspace navigation missing: %s", body)
			}
			if response.Code != http.StatusUnprocessableEntity {
				t.Errorf("status = %d, want 422", response.Code)
			}
			if got := strings.Contains(body, `href="/instance/workspace-allowances"`); got != tc.admin {
				t.Errorf("instance admin link present = %t, want %t", got, tc.admin)
			}
		})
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

func TestCreatorAllowanceConfirmationAndStaleReview(t *testing.T) {
	h, _, _, owner, db := testWebWithMFARawDB(t, 10, false)
	handler := h.Routes()
	cookies, csrf := loginWorkspaceUser(t, handler, "owner@example.com", "long-enough-password")
	if _, err := db.Exec(`INSERT INTO workspaces (name, locale, created_at) VALUES ('Unknown creator', 'en', '2026')`); err != nil {
		t.Fatal(err)
	}
	form := url.Values{"csrf": {csrf}, "user_id": {owner.UserID.String()}, "limit": {"2"}}
	response := request(handler, http.MethodPost, "/instance/workspace-allowances", form, cookies, nil)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "Review this allowance") {
		t.Fatalf("review = %d: %s", response.Code, response.Body.String())
	}
	var known int64
	if err := db.QueryRow(`SELECT COUNT(*) FROM workspace_creator_attributions WHERE creator_user_id = ?`, owner.UserID).Scan(&known); err != nil {
		t.Fatal(err)
	}
	form.Set("action", "confirm_allowance")
	form.Set("review_count", "-1")
	form.Set("review_incomplete", "true")
	response = request(handler, http.MethodPost, "/instance/workspace-allowances", form, cookies, nil)
	if !strings.Contains(response.Body.String(), "Review this allowance") {
		t.Fatalf("stale review = %d: %s", response.Code, response.Body.String())
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM workspace_creation_allowances WHERE user_id = ?`, owner.UserID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("stale review changed allowance: count=%d err=%v", count, err)
	}
	var added int64
	if err := db.QueryRow(`INSERT INTO workspaces (name, locale, created_at) VALUES ('New workspace', 'en', '2026') RETURNING id`).Scan(&added); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_creator_attributions (workspace_id, creator_user_id) VALUES (?, ?)`, added, owner.UserID); err != nil {
		t.Fatal(err)
	}
	form.Set("review_count", strconv.FormatInt(known, 10))
	response = request(handler, http.MethodPost, "/instance/workspace-allowances", form, cookies, nil)
	if !strings.Contains(response.Body.String(), "Review this allowance") {
		t.Fatalf("changed count skipped review = %d: %s", response.Code, response.Body.String())
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM workspace_creation_allowances WHERE user_id = ?`, owner.UserID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("changed count saved allowance: count=%d err=%v", count, err)
	}
	known++
	form.Set("review_count", strconv.FormatInt(known, 10))
	response = request(handler, http.MethodPost, "/instance/workspace-allowances", form, cookies, nil)
	var limit int64
	if err := db.QueryRow(`SELECT workspace_limit FROM workspace_creation_allowances WHERE user_id = ?`, owner.UserID).Scan(&limit); response.Code != http.StatusOK || err != nil || limit != 2 {
		t.Fatalf("confirmed allowance = %d, limit=%d err=%v", response.Code, limit, err)
	}
}

func TestCreatorAllowanceStorageFailureIsNotValidationError(t *testing.T) {
	h, _, _, owner, db := testWebWithMFARawDB(t, 10, false)
	handler := h.Routes()
	cookies, csrf := loginWorkspaceUser(t, handler, "owner@example.com", "long-enough-password")
	if _, err := db.Exec(`CREATE TRIGGER fail_allowance_insert BEFORE INSERT ON workspace_creation_allowances BEGIN SELECT RAISE(ABORT, 'storage unavailable'); END`); err != nil {
		t.Fatal(err)
	}
	response := request(handler, http.MethodPost, "/instance/workspace-allowances", url.Values{
		"csrf": {csrf}, "user_id": {owner.UserID.String()}, "limit": {"100"},
	}, cookies, nil)
	body := response.Body.String()
	if response.Code != http.StatusOK || !strings.Contains(body, "Something went wrong. Try again.") || !strings.Contains(body, `name="limit" type="number" min="0" step="1" value="100"`) || strings.Contains(body, "Enter a non-negative whole number") {
		t.Fatalf("storage failure = %d: %s", response.Code, body)
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM workspace_creation_allowances WHERE user_id = ?`, owner.UserID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("failed write changed allowance: count=%d err=%v", count, err)
	}
}

func TestCreatorAllowanceValidationAndUnlimited(t *testing.T) {
	h, _, _, owner, db := testWebWithMFARawDB(t, 10, false)
	handler := h.Routes()
	cookies, csrf := loginWorkspaceUser(t, handler, "owner@example.com", "long-enough-password")
	if _, err := db.Exec(`INSERT INTO workspace_creation_allowances (user_id, workspace_limit) VALUES (?, 3)`, owner.UserID); err != nil {
		t.Fatal(err)
	}
	form := url.Values{"csrf": {csrf}, "user_id": {owner.UserID.String()}, "limit": {"-1"}}
	response := request(handler, http.MethodPost, "/instance/workspace-allowances", form, cookies, nil)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "Enter a non-negative whole number") || !strings.Contains(response.Body.String(), `name="limit" type="number" min="0" step="1" value="-1"`) {
		t.Fatalf("invalid allowance = %d: %s", response.Code, response.Body.String())
	}
	var limit int64
	if err := db.QueryRow(`SELECT workspace_limit FROM workspace_creation_allowances WHERE user_id = ?`, owner.UserID).Scan(&limit); err != nil || limit != 3 {
		t.Fatalf("invalid input changed allowance: limit=%d err=%v", limit, err)
	}
	form.Set("limit", "")
	form.Set("csrf", "invalid")
	response = request(handler, http.MethodPost, "/instance/workspace-allowances", form, cookies, nil)
	if response.Code != http.StatusForbidden {
		t.Fatalf("invalid CSRF = %d", response.Code)
	}
	form.Set("csrf", csrf)
	response = request(handler, http.MethodPost, "/instance/workspace-allowances", form, cookies, nil)
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM workspace_creation_allowances WHERE user_id = ?`, owner.UserID).Scan(&count); response.Code != http.StatusOK || err != nil || count != 0 {
		t.Fatalf("unlimited allowance = %d, count=%d err=%v", response.Code, count, err)
	}
}
