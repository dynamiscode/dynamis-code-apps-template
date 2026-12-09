//go:build browser

package browsertest

import (
	"context"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/web"
	"github.com/chromedp/chromedp/kb"
)

func TestAuditLongValuesAndRedactedActorOnNarrowScreen(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "audit.db")
	cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns = 1, 1
	cfg.HTTP.Secure = false
	db, err := database.Open(ctx, cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, cfg.Database.Driver); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, cfg.Database.Driver)
	if err != nil {
		t.Fatal(err)
	}
	ownerEmail := strings.Repeat("actor", 12) + "@example.test"
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: ownerEmail, Password: fixturePassword, WorkspaceName: "Audit fixture"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.ResourcesWrite)
	if err != nil {
		t.Fatal(err)
	}
	change := identity.RoleChange{Kind: identity.RoleChangeCreate, Draft: identity.WorkspaceRoleDraft{Name: "Audit reader", Grants: []identity.RoleGrant{{Permission: identity.WorkspaceRead}, {Permission: identity.AuditRead}}}}
	preview, err := auth.PreviewWorkspaceRoleChange(ctx, actor, change, identity.RoleImpactQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.ApplyWorkspaceRoleChange(ctx, actor, change, preview.PreviewToken, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	roles, err := auth.ListWorkspaceRoles(ctx, actor)
	if err != nil {
		t.Fatal(err)
	}
	var readerRole identity.WorkspaceRoleID
	for _, role := range roles {
		if role.Name == "Audit reader" {
			readerRole = role.ID
		}
	}
	if readerRole == "" {
		t.Fatal("audit reader role not created")
	}
	const readerEmail = "audit-reader@example.test"
	invitation, err := auth.CreateInvitation(ctx, actor, readerEmail, identity.Member, time.Hour, identity.AuditContext{}, readerRole)
	if err != nil {
		t.Fatal(err)
	}
	proof, err := auth.BeginInvitationEmailVerification(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := auth.CreateInvitedLocalUser(ctx, proof.Secret, fixturePassword, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	longEvent := strings.Repeat("event", 100) + "<event-end>"
	longTarget := strings.Repeat("target", 100) + "<target-end>"
	longAction := strings.Repeat("action", 100) + "<action-end>"
	if err := auth.RecordAudit(ctx, identity.AuditEvent{EventType: longEvent, ActorUserID: owner.UserID, AuthMethod: "local", WorkspaceID: owner.WorkspaceID, TargetType: longTarget, Action: longAction, Outcome: "success", CreatedAt: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	handler, err := web.NewHandler(auth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler.Routes())
	t.Cleanup(server.Close)

	fixture.baseURL = server.URL
	path := "/workspaces/" + owner.WorkspaceID.String() + "/settings/audit?all=1"

	for _, tc := range []struct {
		name, email, actorLabel string
	}{
		{"owner", ownerEmail, ownerEmail},
		{"reader", readerEmail, "Unknown actor"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tab := fixture.newTab(t, 320, 800, "")
			signInAs(t, tab, tc.email, fixturePassword)
			navigate(t, tab, path)
			expectNoOverflow(t, tab, 320)
			rowExpr := fmt.Sprintf(`[...document.querySelectorAll('#audit-table tbody tr')].find(r => r.textContent.includes(%s))`, jsString(longEvent))
			if !eval[bool](t, tab, fmt.Sprintf(`(() => { const row = %s; return !!row && row.textContent.includes(%s) && row.textContent.includes(%s) && row.cells[2].textContent.trim() === %s && [...row.cells].slice(1).every(c => c.getBoundingClientRect().width <= 280); })()`, rowExpr, jsString(longTarget), jsString(longAction), jsString(tc.actorLabel))) {
				t.Fatal("audit row lost a long value, failed to wrap, or displayed the wrong actor")
			}
			if tc.name == "reader" && eval[bool](t, tab, fmt.Sprintf(`(() => { const row = %s; return row.textContent.includes(%s) || row.cells[2].textContent.includes(%s); })()`, rowExpr, jsString(ownerEmail), jsString(fmt.Sprint(owner.UserID)))) {
				t.Fatal("redacted audit row exposed the actor identity")
			}
			if !eval[bool](t, tab, `(() => { const region = document.querySelector('#audit-table [role=region]'), help = document.querySelector('#audit-table-scroll-help'); return !!region && !!help && help.getClientRects().length > 0 && help.textContent.trim() !== '' && region.getAttribute('aria-describedby') === help.id && region.scrollWidth > region.clientWidth; })()`) {
				t.Fatal("audit table lacks visible scroll guidance or horizontal overflow")
			}
			found := false
			for range 100 {
				press(t, tab, kb.Tab)
				if eval[bool](t, tab, `document.activeElement === document.querySelector('#audit-table [role=region]')`) {
					found = true
					break
				}
			}
			if !found {
				t.Fatal("keyboard navigation did not reach the audit table")
			}
			press(t, tab, kb.ArrowRight)
			eventually(t, tab, `document.querySelector('#audit-table [role=region]').scrollLeft > 0`, "keyboard did not scroll the audit table")
		})
	}
}
