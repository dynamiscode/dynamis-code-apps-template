//go:build browser

package browsertest

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/web"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestManagedWorkspaceGrantJourney(t *testing.T) {
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "grants.db")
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Manager"}, identity.AuditContext{})
	if err != nil {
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
	signInAs(t, tab, fixtureOwnerEmail, fixturePassword)
	managerPath := "/workspaces/" + owner.WorkspaceID.String() + "/settings/managed-workspaces"
	navigate(t, tab, managerPath)
	fill(t, tab, "#managed-email", fixtureOwnerEmail)
	click(t, tab, `input[name="limits_exercise"]`)
	click(t, tab, `input[name="limits_delegate"]`)
	click(t, tab, `button[value="review"]`)
	eventually(t, tab, `document.body.textContent.includes("delegation allowed")`, "offer review omitted selected grants")
	click(t, tab, `button[value="send"]`)
	waitVisible(t, tab, "#managed-invitation-link")
	link := eval[string](t, tab, `document.querySelector('#managed-invitation-link').value`)
	navigate(t, tab, link)
	waitVisible(t, tab, "#managed-name")
	if !eval[bool](t, tab, `document.body.textContent.includes("delegation allowed") && document.body.textContent.includes("management not allowed")`) {
		t.Fatal("recipient did not see exact offer")
	}
	fill(t, tab, "#managed-name", "Managed child")
	click(t, tab, `button[value="accept"]`)
	eventually(t, tab, `!location.pathname.startsWith('/managed-invitations')`, "acceptance did not navigate to workspace")
	childPath := eval[string](t, tab, `location.pathname`)
	navigate(t, tab, managerPath)
	click(t, tab, `a[href$="/grants"]`)
	click(t, tab, `input[name="features_exercise"]`)
	click(t, tab, `button[value="preview"]`)
	eventually(t, tab, `document.body.textContent.includes("Expansions take effect only after")`, "grant change was not reviewed")
	click(t, tab, `button[value="apply"]`)
	eventually(t, tab, `document.body.textContent.includes("owner has been asked")`, "approval request was not submitted")
	navigate(t, tab, childPath+"/settings/management")
	waitVisible(t, tab, `button[value="approve"]`)
	if !eval[bool](t, tab, `document.body.textContent.includes("Approval requested") && document.documentElement.scrollWidth <= innerWidth`) {
		t.Fatal("approval review is missing or overflows at 320px")
	}
	run(t, tab, chromedp.Focus("h1"), chromedp.KeyEvent(kb.Tab))
	if !eval[bool](t, tab, `document.activeElement && document.activeElement !== document.body`) {
		t.Fatal("keyboard focus did not reach a control")
	}
	click(t, tab, `button[value="approve"]`)
	eventually(t, tab, `document.body.textContent.includes("requested grants were approved")`, "approval outcome was not shown")
}
