package web

import (
	"bytes"
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/i18n"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
)

func TestRoleEditorShowsSupportedConditionsAndPreservesDraft(t *testing.T) {
	catalog, err := i18n.New()
	if err != nil {
		t.Fatal(err)
	}
	data := roleSettingsData{
		Page:      viewmodel.PageData{Catalog: catalog, Locale: "en"},
		CanCreate: true,
		Change: identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{
			Name: "Dispatch", Grants: []identity.RoleGrant{{Permission: "clients:update", Conditions: []identity.RoleCondition{identity.RoleConditionCreatedByCurrentMember}}},
		}},
		Catalog: []identity.RoleCatalogEntry{{Permission: "clients:update", Group: "clients", Action: "update", SupportedConditions: []identity.RoleCondition{identity.RoleConditionCreatedByCurrentMember}}},
		Message: "roles.forbidden",
	}
	var output bytes.Buffer
	if err := roleSettingsPage(data).Render(context.Background(), &output); err != nil {
		t.Fatal(err)
	}
	page := output.String()
	for _, want := range []string{"Dispatch", "Clients", "Update", "Created by current member", "clients:update|created_by_current_member", "You no longer have authority", "Some grants lack read access"} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(page, "Assigned to current member") {
		t.Error("unsupported condition shown")
	}
	data.Page.Locale = "es"
	output.Reset()
	if err := roleSettingsPage(data).Render(context.Background(), &output); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Clientes", "Actualizar", "Creado por el miembro actual"} {
		if !strings.Contains(output.String(), want) {
			t.Errorf("Spanish role editor missing %q", want)
		}
	}
}

func TestRoleImpactShowsVisibleRowsAndConfirmation(t *testing.T) {
	catalog, err := i18n.New()
	if err != nil {
		t.Fatal(err)
	}
	data := roleSettingsData{Page: viewmodel.PageData{Catalog: catalog, Locale: "en"}, Change: identity.RoleChange{Kind: identity.RoleChangeDelete}, PageNumber: 1,
		Impact: &identity.RoleImpact{PreviewToken: "opaque", MemberCount: 1, Members: []identity.RoleImpactMember{{Email: "visible@example.test", BecomesRoleless: true, BecomesPermissionless: true, Losses: []identity.Permission{"clients:read"}}}},
	}
	var output bytes.Buffer
	if err := roleSettingsPage(data).Render(context.Background(), &output); err != nil {
		t.Fatal(err)
	}
	page := output.String()
	for _, want := range []string{"Visible affected members: 1. Visible dependent roles: 0.", "visible@example.test", "This member will have no assigned roles", "This member will have no effective permissions", "clients:read", "opaque", "name=\"confirm\""} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %q", want)
		}
	}
	data.Page.Locale = "es"
	output.Reset()
	if err := roleSettingsPage(data).Render(context.Background(), &output); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "Miembros afectados visibles: 1. Roles dependientes visibles: 0.") {
		t.Error("Spanish impact counts are not rendered")
	}
}

func TestRoleDraftRecoveryKeepsOnlySubmittedDraft(t *testing.T) {
	catalog, err := i18n.New()
	if err != nil {
		t.Fatal(err)
	}
	values := url.Values{"csrf": {"csrf"}, "name": {"Draft <name>"}, "parent": {"selected-parent"}, "grant": {"clients:read"}, "preview_token": {"old-token"}}
	var output bytes.Buffer
	if err := roleDraftDeniedPage(viewmodel.PageData{Catalog: catalog, Locale: "en"}, values, "Draft <name>").Render(context.Background(), &output); err != nil {
		t.Fatal(err)
	}
	page := output.String()
	for _, want := range []string{"Draft &lt;name&gt;", "selected-parent", "clients:read", `value="preview"`} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(page, "old-token") {
		t.Error("stale preview token must not be reused")
	}
}

func TestRoleNavigationFollowsAuthority(t *testing.T) {
	ctx := context.Background()
	handler, db, auth, _, workspaceID, owner := emailWebTest(t)
	principal := mustPrincipal(t, auth, owner.UserID, workspaceID, identity.MembersCreate)
	roleID := fixtureWorkspaceRole(t, auth, principal, identity.WorkspaceRead)
	var member identity.UserID
	if err := db.QueryRowContext(ctx, `INSERT INTO users (email, created_at) VALUES ('role-nav@example.com', 'now') RETURNING id`).Scan(&member); err != nil {
		t.Fatal(err)
	}
	if err := auth.AddMember(ctx, principal, member, identity.Member, identity.AuditContext{}, roleID); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		userID  identity.UserID
		allowed bool
	}{{owner.UserID, true}, {member, false}} {
		session, err := auth.CreateSession(ctx, tc.userID, "local", "", time.Hour, identity.AuditContext{})
		if err != nil {
			t.Fatal(err)
		}
		page := request(handler, http.MethodGet, "/workspaces/"+workspaceID.String()+"/settings/general", nil, []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}, nil)
		if page.Code != http.StatusOK || strings.Contains(page.Body.String(), "/settings/roles") != tc.allowed {
			t.Errorf("role navigation visibility for authority %v: status %d", tc.allowed, page.Code)
		}
	}
}

func TestRoleDeleteRequiresConfirmationAndCanPreviewAgain(t *testing.T) {
	ctx := context.Background()
	handler, auth, workspace, owner := testWeb(t, 10)
	principal := mustPrincipal(t, auth, owner.UserID, workspace, identity.RolesDelete)
	roleID := fixtureWorkspaceRole(t, auth, principal, identity.WorkspaceRead)
	role, err := auth.GetWorkspaceRole(ctx, principal, roleID)
	if err != nil {
		t.Fatal(err)
	}
	cookies, csrf := noJSSession(t, auth, owner.UserID)
	path := "/workspaces/" + workspace.String() + "/settings/roles/" + string(roleID)
	form := url.Values{"csrf": {csrf}, "kind": {"delete"}, "role_id": {string(roleID)}, "version": {strconv.FormatInt(role.Version, 10)}, "action": {"preview"}}
	response := request(handler, http.MethodPost, path, form, cookies, nil)
	token := regexp.MustCompile(`name="preview_token" value="([^"]+)"`).FindStringSubmatch(response.Body.String())
	if response.Code != http.StatusOK || len(token) != 2 {
		t.Fatalf("delete preview failed: status %d", response.Code)
	}
	form.Set("preview_token", token[1])
	form.Set("action", "apply")
	response = request(handler, http.MethodPost, path, form, cookies, nil)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "Review and confirm the impact") || !strings.Contains(response.Body.String(), `value="preview"`) {
		t.Fatalf("unconfirmed deletion did not offer another preview: status %d, body %s", response.Code, response.Body.String())
	}
	if _, err := auth.GetWorkspaceRole(ctx, principal, roleID); err != nil {
		t.Fatalf("unconfirmed deletion changed role: %v", err)
	}
	form.Set("action", "preview")
	response = request(handler, http.MethodPost, path, form, cookies, nil)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `name="confirm"`) {
		t.Fatalf("retry did not show confirmation: status %d", response.Code)
	}
	form.Set("action", "apply")
	form.Set("confirm", "yes")
	response = request(handler, http.MethodPost, path, form, cookies, nil)
	if response.Code != http.StatusSeeOther {
		t.Fatalf("confirmed deletion status = %d", response.Code)
	}
	if _, err := auth.GetWorkspaceRole(ctx, principal, roleID); err == nil {
		t.Fatal("confirmed deletion left role present")
	}
}

func TestRoleChangedDraftCannotUseOldPreview(t *testing.T) {
	ctx := context.Background()
	handler, auth, workspace, owner := testWeb(t, 10)
	principal := mustPrincipal(t, auth, owner.UserID, workspace, identity.RolesUpdate)
	roleID := fixtureWorkspaceRole(t, auth, principal, identity.WorkspaceRead)
	role, err := auth.GetWorkspaceRole(ctx, principal, roleID)
	if err != nil {
		t.Fatal(err)
	}
	cookies, csrf := noJSSession(t, auth, owner.UserID)
	path := "/workspaces/" + workspace.String() + "/settings/roles/" + string(roleID)
	form := url.Values{
		"csrf": {csrf}, "kind": {"update"}, "role_id": {string(roleID)}, "version": {strconv.FormatInt(role.Version, 10)},
		"name": {role.Name}, "grant": {"workspace:read"}, "action": {"preview"},
	}
	response := request(handler, http.MethodPost, path, form, cookies, nil)
	token := regexp.MustCompile(`name="preview_token" value="([^"]+)"`).FindStringSubmatch(response.Body.String())
	if response.Code != http.StatusOK || len(token) != 2 {
		t.Fatalf("update preview failed: status %d", response.Code)
	}
	form.Set("name", "Changed after preview")
	form.Set("action", "apply")
	form.Set("confirm", "yes")
	form.Set("preview_token", token[1])
	response = request(handler, http.MethodPost, path, form, cookies, nil)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "This preview is out of date") || !strings.Contains(response.Body.String(), "Changed after preview") {
		t.Fatalf("changed draft was not retained as stale: status %d", response.Code)
	}
	current, err := auth.GetWorkspaceRole(ctx, principal, roleID)
	if err != nil || current.Name != role.Name {
		t.Fatalf("stale draft changed role: %+v, %v", current, err)
	}
}

func TestRoleDraftDeniedWithoutAuthorityPreservesInput(t *testing.T) {
	handler, auth, workspace, owner := testWeb(t, 10)
	session := writeOnlySession(t, auth, owner, identity.WorkspaceRead)
	cookies := []*http.Cookie{{Name: "session", Value: session.Secret}, {Name: "csrf", Value: session.CSRFSecret}}
	path := "/workspaces/" + workspace.String() + "/settings/roles/new"
	form := url.Values{"csrf": {session.CSRFSecret}, "kind": {"create"}, "name": {"Retained <draft>"}, "grant": {"clients:read"}, "action": {"apply"}, "confirm": {"yes"}, "preview_token": {"old-token"}}
	response := request(handler, http.MethodPost, path, form, cookies, nil)
	body := response.Body.String()
	if response.Code != http.StatusForbidden || !strings.Contains(body, "Retained &lt;draft&gt;") || !strings.Contains(body, "clients:read") || !strings.Contains(body, `value="preview"`) || strings.Contains(body, "old-token") {
		t.Fatalf("denied draft was not safely retained: status %d", response.Code)
	}
	form.Set("csrf", "invalid")
	response = request(handler, http.MethodPost, path, form, cookies, nil)
	if response.Code != http.StatusForbidden || strings.Contains(response.Body.String(), "Retained") {
		t.Fatalf("invalid CSRF exposed draft recovery: status %d", response.Code)
	}
}
