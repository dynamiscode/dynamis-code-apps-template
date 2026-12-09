package web

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestDashboardFragmentRevalidation(t *testing.T) {
	env := newClientsTestEnv(t)
	ctx := context.Background()
	path := "/workspaces/" + env.workspaceID.String()
	headers := map[string]string{"X-Dashboard-Fragment": "1"}
	first := request(env.routes, http.MethodGet, path, nil, env.viewerCookies, headers)
	etag := first.Header().Get("ETag")
	body := first.Body.String()
	if first.Code != http.StatusOK || first.Header().Get("Cache-Control") != "private, no-cache" || etag == "" || !strings.HasPrefix(etag, "\"") || !strings.Contains(body, `<main id="main"`) || strings.Contains(strings.ToLower(body), "<!doctype") {
		t.Fatalf("fragment status=%d cache=%q etag=%q", first.Code, first.Header().Get("Cache-Control"), etag)
	}
	if len(first.Result().Cookies()) != 0 {
		t.Fatal("cacheable fragment set a cookie")
	}
	for _, cookie := range env.viewerCookies {
		if strings.Contains(body, cookie.Value) || strings.Contains(etag, cookie.Value) {
			t.Fatal("fragment or validator contains a credential")
		}
	}
	vary := strings.Join(first.Header().Values("Vary"), ",")
	if !strings.Contains(vary, "X-Dashboard-Fragment") || !strings.Contains(vary, "Accept-Language") || strings.Contains(vary, "Cookie") {
		t.Fatalf("unexpected Vary: %s", vary)
	}
	conditional := map[string]string{"X-Dashboard-Fragment": "1", "If-None-Match": etag}
	notModified := request(env.routes, http.MethodGet, path, nil, env.viewerCookies, conditional)
	if notModified.Code != http.StatusNotModified || notModified.Body.Len() != 0 || notModified.Header().Get("Cache-Control") != "private, no-cache" {
		t.Fatalf("matching validator: %d", notModified.Code)
	}
	stale := request(env.routes, http.MethodGet, path, nil, env.viewerCookies, map[string]string{"X-Dashboard-Fragment": "1", "If-None-Match": `"stale"`})
	if stale.Code != http.StatusOK || stale.Header().Get("ETag") != etag || stale.Body.String() != body {
		t.Fatalf("stale validator: %d", stale.Code)
	}
	full := request(env.routes, http.MethodGet, path, nil, env.viewerCookies, map[string]string{"If-None-Match": etag})
	if full.Code != http.StatusOK || full.Header().Get("Cache-Control") != "no-store" || !strings.Contains(strings.ToLower(full.Body.String()), "<!doctype") {
		t.Fatalf("full page: %d cache=%q", full.Code, full.Header().Get("Cache-Control"))
	}
	invalidVariant := request(env.routes, http.MethodGet, path, nil, env.viewerCookies, map[string]string{"X-Dashboard-Fragment": "invalid", "If-None-Match": etag})
	if invalidVariant.Code != http.StatusOK || invalidVariant.Header().Get("Cache-Control") != "no-store" || !strings.Contains(strings.ToLower(invalidVariant.Body.String()), "<!doctype") {
		t.Fatalf("invalid variant: %d", invalidVariant.Code)
	}
	badPage := request(env.routes, http.MethodGet, path+"?page=bad", nil, env.viewerCookies, conditional)
	if badPage.Code != http.StatusBadRequest || badPage.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("invalid page: %d", badPage.Code)
	}
	anonymous := request(env.routes, http.MethodGet, path, nil, nil, conditional)
	if anonymous.Code == http.StatusNotModified || anonymous.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("anonymous: %d", anonymous.Code)
	}

	manager, err := env.auth.Authorize(ctx, env.ownerID, env.workspaceID, identity.MembersManage)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.ExecContext(ctx, `INSERT INTO users (email, created_at) VALUES ('other-reader@example.com', 'now')`); err != nil {
		t.Fatal(err)
	}
	var otherID identity.UserID
	if err := env.db.QueryRowContext(ctx, `SELECT id FROM users WHERE email = 'other-reader@example.com'`).Scan(&otherID); err != nil {
		t.Fatal(err)
	}
	if err := env.auth.AddMember(ctx, manager, otherID, identity.Member, identity.AuditContext{}, "client-reader"); err != nil {
		t.Fatal(err)
	}
	otherSession, err := env.auth.CreateSession(ctx, otherID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	otherCookies := []*http.Cookie{{Name: "session", Value: otherSession.Secret}, {Name: "csrf", Value: otherSession.CSRFSecret}}
	other := request(env.routes, http.MethodGet, path, nil, otherCookies, conditional)
	if other.Code != http.StatusOK || other.Header().Get("ETag") == etag || other.Body.String() != body {
		t.Fatalf("cross-user validator: status=%d same-body=%v", other.Code, other.Body.String() == body)
	}

	writer, err := env.auth.Authorize(ctx, env.ownerID, env.workspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engagement.NewService(env.db, config.SQLite, env.auth).CreateStage(ctx, writer, env.workspaceID, engagement.StageInput{Name: "New stage", Kind: "open"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	updated := request(env.routes, http.MethodGet, path, nil, env.viewerCookies, conditional)
	if updated.Code != http.StatusOK || updated.Header().Get("ETag") == etag || !strings.Contains(updated.Body.String(), "New stage") {
		t.Fatalf("changed content: %d", updated.Code)
	}

	owner, err := env.auth.Authorize(ctx, env.ownerID, env.workspaceID, identity.WorkspaceUpdate)
	if err != nil {
		t.Fatal(err)
	}
	if err := env.auth.UpdateWorkspaceLocale(ctx, owner, "es", identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	localized := request(env.routes, http.MethodGet, path, nil, env.viewerCookies, conditional)
	if localized.Code != http.StatusOK || localized.Header().Get("Content-Language") != "es" || localized.Header().Get("ETag") == etag || localized.Body.String() == body {
		t.Fatalf("changed locale: %d language=%q", localized.Code, localized.Header().Get("Content-Language"))
	}
	members, err := env.auth.ListMembers(ctx, manager)
	if err != nil {
		t.Fatal(err)
	}
	var memberID identity.MemberID
	for _, member := range members {
		if member.UserID == otherID {
			memberID = member.ID
		}
	}
	if memberID == 0 {
		t.Fatal("reader not found")
	}
	otherSpanish := request(env.routes, http.MethodGet, path, nil, otherCookies, headers)
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{
		Name: "Limited reader", Grants: []identity.RoleGrant{{Permission: identity.WorkspaceRead}},
	}}
	preview, err := env.auth.PreviewWorkspaceRoleChange(ctx, manager, change, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := env.auth.ApplyWorkspaceRoleChange(ctx, manager, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	roles, err := env.auth.ListWorkspaceRoles(ctx, manager)
	if err != nil {
		t.Fatal(err)
	}
	var limitedRole identity.WorkspaceRoleID
	for _, role := range roles {
		if role.Name == "Limited reader" {
			limitedRole = role.ID
		}
	}
	if limitedRole == "" {
		t.Fatal("limited reader role missing")
	}
	if err := env.auth.SetMemberWorkspaceRoles(ctx, manager, memberID, []identity.WorkspaceRoleID{limitedRole}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	changed := request(env.routes, http.MethodGet, path, nil, otherCookies, map[string]string{"X-Dashboard-Fragment": "1", "If-None-Match": otherSpanish.Header().Get("ETag")})
	if changed.Code != http.StatusOK || changed.Header().Get("ETag") == otherSpanish.Header().Get("ETag") {
		t.Fatalf("changed role: %d", changed.Code)
	}
	if err := env.auth.RemoveMember(ctx, manager, memberID, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	revoked := request(env.routes, http.MethodGet, path, nil, otherCookies, map[string]string{"X-Dashboard-Fragment": "1", "If-None-Match": changed.Header().Get("ETag")})
	if revoked.Code == http.StatusNotModified || revoked.Code == http.StatusOK || revoked.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("revoked: %d", revoked.Code)
	}
}

func TestDashboardFragmentDoesNotStartMFAChallenge(t *testing.T) {
	handler, auth, workspaceID, owner, db := testWebWithMFARawDB(t, 10, true)
	ctx := context.Background()
	session, err := auth.CreateSession(ctx, owner.UserID, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	enrollment, err := auth.BeginTOTPEnrollment(ctx, owner.UserID, session.ID, "long-enough-password", identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := auth.CompleteTOTPEnrollment(ctx, session.ID, enrollment.Challenge, webTOTPCode(enrollment.Secret, time.Now()), identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	path := "/workspaces/" + workspaceID.String()
	var before int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM mfa_challenges WHERE purpose = 'login'`).Scan(&before); err != nil {
		t.Fatal(err)
	}
	fragment := request(handler.Routes(), http.MethodGet, path, nil, cookies, map[string]string{"X-Dashboard-Fragment": "1"})
	if fragment.Code != http.StatusUnauthorized || fragment.Header().Get("Cache-Control") != "no-store" || len(fragment.Result().Cookies()) != 0 {
		var names []string
		for _, cookie := range fragment.Result().Cookies() {
			names = append(names, cookie.Name)
		}
		t.Fatalf("fragment MFA response: status=%d cache=%q cookies=%v", fragment.Code, fragment.Header().Get("Cache-Control"), names)
	}
	var after int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM mfa_challenges WHERE purpose = 'login'`).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Fatal("speculative fragment created an MFA challenge")
	}
	full := request(handler.Routes(), http.MethodGet, path, nil, cookies, nil)
	if full.Code != http.StatusSeeOther || full.Header().Get("Location") != "/mfa" || responseCookie(full, "mfa_challenge").Value == "" {
		t.Fatalf("ordinary navigation did not start MFA: status=%d", full.Code)
	}
}
