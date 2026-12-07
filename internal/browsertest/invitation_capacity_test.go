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
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

func TestInvitationCapacityRetryJourney(t *testing.T) {
	isolateFixtures(t, fixtureNone)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "invitation.db")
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
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: "owner@example.com", Password: fixturePassword, WorkspaceName: "Manager"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, owner.UserID, owner.WorkspaceID, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	invitation, err := auth.CreateInvitation(ctx, actor, "recipient@example.com", identity.Admin, time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	var recipient identity.UserID
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err := db.QueryRow(`INSERT INTO users (email, email_verified_at, created_at) VALUES (?, ?, ?) RETURNING id`, "recipient@example.com", now, now).Scan(&recipient); err != nil {
		t.Fatal(err)
	}
	session, err := auth.CreateSession(ctx, recipient, "local", "", time.Hour, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO managed_workspace_limits (workspace_id, membership_limit) VALUES (?, 1)`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	handler, err := web.NewHandler(auth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler.Routes())
	defer server.Close()
	previousURL := baseURL
	baseURL = server.URL
	defer func() { baseURL = previousURL }()
	tab := newTab(t, 320, 800, "")
	call(t, tab, network.SetCookie, network.SetCookieParams{Name: "session", Value: session.Secret, URL: baseURL, Path: "/"})
	call(t, tab, network.SetCookie, network.SetCookieParams{Name: "csrf", Value: session.CSRFSecret, URL: baseURL, Path: "/"})
	navigate(t, tab, "/invitations/"+invitation.Secret)
	waitVisible(t, tab, `button[value="accept"]`)
	expectNoOverflow(t, tab, 320)
	expectNoCriticalOrSeriousAxe(t, tab)
	click(t, tab, `button[value="accept"]`)
	eventually(t, tab, `document.body.textContent.includes('Membership capacity has been reached')`, "membership capacity feedback missing")
	if eval[bool](t, tab, `document.body.textContent.includes('remaining')`) {
		t.Fatal("shared remaining capacity disclosed")
	}
	if _, err := db.Exec(`DELETE FROM managed_workspace_capacity_revision WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	click(t, tab, `button[value="accept"]`)
	eventually(t, tab, `document.body.textContent.includes('Capacity cannot be verified')`, "accounting uncertainty feedback missing")
	if _, err := db.Exec(`INSERT INTO managed_workspace_capacity_revision (id, revision) VALUES (1, 0)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE managed_workspace_limits SET membership_limit = 2 WHERE workspace_id = ?`, owner.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	run(t, tab, chromedp.Click(`button[value="accept"]`))
	eventually(t, tab, `location.pathname.startsWith('/workspaces/')`, "invitation could not be retried")
}
