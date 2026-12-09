//go:build browser

package browsertest

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/web"
)

func TestOwnershipTransferRecoveryJourney(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "ownership.db")
	cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns = 1, 1
	cfg.HTTP.Secure = false
	db, err := database.Open(ctx, cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db, cfg.Database.Driver); err != nil {
		t.Fatal(err)
	}
	auth, err := identity.NewService(db, cfg.Database.Driver)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Ownership recovery"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	const recipientEmail = "ownership-recipient@example.com"
	invitation, err := auth.CreateInvitation(ctx, actor, recipientEmail, identity.Admin, time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	proof, err := auth.BeginInvitationEmailVerification(ctx, invitation.Secret)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := auth.CreateInvitedLocalUser(ctx, proof.Secret, memberFixturePassword, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	handler, err := web.NewHandler(auth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler.Routes())
	defer server.Close()

	fixture.baseURL = server.URL

	ownerTab := fixture.newTab(t, 1280, 900, "")
	recipientTab := fixture.newTab(t, 1280, 900, "")
	signInAs(t, ownerTab, fixtureOwnerEmail, fixturePassword)
	signInAs(t, recipientTab, recipientEmail, memberFixturePassword)
	workspacePath := "/workspaces/" + owner.WorkspaceID.String()
	membersPath := workspacePath + "/settings/members"
	ownershipPath := workspacePath + "/ownership"

	openOffer := func() {
		navigate(t, ownerTab, membersPath)
		eventually(t, ownerTab, rowTextCheck(recipientEmail, "Admin"), "recipient membership missing")
		click(t, ownerTab, `.list-view-table tbody tr:has(form[data-webmcp-actions="ownership-transfer"]) summary`)
		click(t, ownerTab, `.list-view-table form[data-webmcp-actions="ownership-transfer"] button`)
		waitVisible(t, ownerTab, `#ownership-password`)
		eventually(t, ownerTab, `document.body.textContent.includes('ownership-recipient@example.com')`, "offer lost its recipient")
	}
	openOffer()
	fill(t, ownerTab, "#ownership-password", "incorrect-password")
	click(t, ownerTab, "#confirm-ownership-propose")
	click(t, ownerTab, `button[name="action"][value="propose"]`)
	eventually(t, ownerTab, `document.body.textContent.includes('Reauthentication failed') && document.body.textContent.includes('ownership-recipient@example.com')`, "failed reauthentication did not retain the offer recipient")
	fill(t, ownerTab, "#ownership-password", fixturePassword)
	click(t, ownerTab, "#confirm-ownership-propose")
	click(t, ownerTab, `button[name="action"][value="propose"]`)
	eventually(t, ownerTab, `document.body.textContent.includes('ownership-recipient@example.com') && document.body.textContent.includes('remain the owner')`, "corrected offer did not become pending")
	click(t, ownerTab, "#confirm-cancel-transfer")
	click(t, ownerTab, `button[name="action"][value="cancel"]`)
	eventually(t, ownerTab, `document.body.textContent.includes('ownership offer was canceled')`, "offer cancellation was not confirmed")
	navigate(t, recipientTab, ownershipPath)
	eventually(t, recipientTab, `document.body.textContent.includes('This transfer is no longer available')`, "recipient can still accept canceled offer")
	navigate(t, ownerTab, membersPath)
	eventually(t, ownerTab, rowTextCheck(fixtureOwnerEmail, "Owner"), "cancellation changed the owner")
	eventually(t, ownerTab, rowTextCheck(recipientEmail, "Admin"), "cancellation changed the recipient membership")

	openOffer()
	fill(t, ownerTab, "#ownership-password", fixturePassword)
	click(t, ownerTab, "#confirm-ownership-propose")
	click(t, ownerTab, `button[name="action"][value="propose"]`)
	eventually(t, ownerTab, `document.body.textContent.includes('remain the owner')`, "new offer did not become pending")
	navigate(t, recipientTab, ownershipPath)
	fill(t, recipientTab, "#ownership-password", memberFixturePassword)
	click(t, recipientTab, "#confirm-ownership-accept")
	click(t, recipientTab, `button[name="action"][value="accept"]`)
	navigate(t, recipientTab, membersPath)
	eventually(t, recipientTab, rowTextCheck(recipientEmail, "Owner"), "recipient did not become owner after accepting the new offer")
	eventually(t, recipientTab, rowTextCheck(fixtureOwnerEmail, "Admin"), "former owner did not become admin")
}
