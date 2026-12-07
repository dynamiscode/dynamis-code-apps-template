//go:build browser

package browsertest

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/web"
	"github.com/chromedp/chromedp"
)

type managedBrowserMailer struct {
	mu   sync.Mutex
	body string
}

func (m *managedBrowserMailer) Send(_ context.Context, _, _, body string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.body = body
	return nil
}

func TestManagedWorkspaceNewAccountBrowserJourney(t *testing.T) {
	isolateFixtures(t, fixtureNone)
	ctx := context.Background()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "registration.db")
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
	owner, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Registration manager"}, identity.AuditContext{})
	if err != nil {
		t.Fatal(err)
	}
	mailer := &managedBrowserMailer{}
	server := httptest.NewUnstartedServer(nil)
	publicURL := "http://" + server.Listener.Addr().String()
	handler, err := web.NewHandlerWithServices(auth, nil, nil, cfg.HTTP, "", publicURL, mailer)
	if err != nil {
		t.Fatal(err)
	}
	server.Config.Handler = handler.Routes()
	server.Start()
	defer server.Close()
	previousURL := baseURL
	baseURL = server.URL
	defer func() { baseURL = previousURL }()
	manager := newTab(t, 320, 800, "")
	signInAs(t, manager, fixtureOwnerEmail, fixturePassword)
	navigate(t, manager, "/workspaces/"+owner.WorkspaceID.String()+"/settings/managed-workspaces")
	fill(t, manager, "#managed-email", "new-recipient@example.com")
	click(t, manager, `button[value="review"]`)
	click(t, manager, `button[value="send"]`)
	waitVisible(t, manager, `input[aria-label="Invitation link"]`)
	link := eval[string](t, manager, `document.querySelector('input[aria-label="Invitation link"]').value`)
	if strings.HasPrefix(link, "/") {
		link = baseURL + link
	}
	recipient := newTab(t, 320, 800, "")
	run(t, recipient, chromedp.Navigate(link))
	click(t, recipient, `button[value="register"]`)
	eventually(t, recipient, `document.body.textContent.includes("verification link was sent")`, "verification was not sent")
	mailer.mu.Lock()
	verification := regexp.MustCompile(`/managed-invitations/verify/[A-Za-z0-9_-]+`).FindString(mailer.body)
	mailer.mu.Unlock()
	if verification == "" {
		t.Fatal("verification email contained no link")
	}
	navigate(t, recipient, verification)
	expectFocused(t, recipient, "h1")
	fill(t, recipient, "#managed-password", "new-recipient-password")
	click(t, recipient, `button[type="submit"]`)
	waitVisible(t, recipient, "#managed-name")
	fill(t, recipient, "#managed-name", "New account workspace")
	click(t, recipient, `button[value="accept"]`)
	eventually(t, recipient, `document.body.textContent.includes("New account workspace")`, "new recipient did not enter the workspace")
	navigate(t, recipient, verification)
	fill(t, recipient, "#managed-password", "new-recipient-password")
	click(t, recipient, `button[type="submit"]`)
	expectFocused(t, recipient, "div[autofocus]")
}
