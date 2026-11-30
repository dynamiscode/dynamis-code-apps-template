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
