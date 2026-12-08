//go:build browser

package browsertest

import (
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/web"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/kb"
)

func TestUXSessionStatusAndKeyboardRevocationWithoutJavaScript(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	ctx := t.Context()
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "sessions.db")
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
	if _, err := auth.BootstrapFirstOwner(ctx, identity.BootstrapInput{Email: fixtureOwnerEmail, Password: fixturePassword, WorkspaceName: "Session status"}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	handler, err := web.NewHandler(auth, cfg.HTTP, "")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler.Routes())
	defer server.Close()

	fixture.baseURL = server.URL

	current := fixture.newTab(t, 320, 800, "")
	signInAs(t, current, fixtureOwnerEmail, fixturePassword)
	other := fixture.newTab(t, 320, 800, "")
	signInAs(t, other, fixtureOwnerEmail, fixturePassword)
	call(t, current, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	navigate(t, current, "/sessions")
	waitVisible(t, current, ".session-card")
	if !eval[bool](t, current, `(() => {
		const cards = [...document.querySelectorAll('.session-card')];
		const labels = card => [...card.querySelectorAll('.session-status')].map(badge => badge.textContent.trim());
		return cards.length === 2 && cards.filter(card => labels(card).includes('This session') && labels(card).includes('Active') && card.querySelector('button[type="submit"]')).length === 1 && cards.filter(card => !labels(card).includes('This session') && labels(card).includes('Active') && card.querySelector('button[type="submit"]')).length === 1;
	})()`) {
		t.Fatal("current and other sessions were not separately marked active with revoke controls")
	}
	expectNoOverflow(t, current, 320)

	otherRow := eval[int](t, current, `[...document.querySelectorAll('.session-card')].findIndex(card => ![...card.querySelectorAll('.session-status')].some(badge => badge.textContent.trim() === 'This session')) + 1`)
	selector := fmt.Sprintf(".session-card:nth-child(%d) button[type=submit]", otherRow)
	run(t, current, chromedp.Focus(selector), chromedp.KeyEvent(kb.Enter))
	eventually(t, current, `location.pathname === '/sessions' && location.search.includes('revoked=1')`, "keyboard revocation did not return to sessions")
	if !eval[bool](t, current, `(() => {
		const cards = [...document.querySelectorAll('.session-card')];
		const labels = card => [...card.querySelectorAll('.session-status')].map(badge => badge.textContent.trim());
		return document.querySelector('[role="status"]')?.textContent.includes('Session revoked') && cards.length === 2 && cards.filter(card => labels(card).includes('This session') && labels(card).includes('Active') && card.querySelector('button[type="submit"]')).length === 1 && cards.filter(card => labels(card).includes('Revoked') && !labels(card).includes('Active') && !card.querySelector('form[action^="/sessions/"]')).length === 1;
	})()`) {
		t.Fatal("revocation feedback or current and revoked session statuses were incorrect")
	}
	expectNoOverflow(t, current, 320)
	navigate(t, other, "/account")
	eventually(t, other, `/\/login(\?|$)/.test(location.pathname + location.search)`, "revoked session remained signed in")
}
