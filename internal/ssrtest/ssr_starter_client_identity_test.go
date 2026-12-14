//go:build browser

package ssrtest

import (
	"context"
	"fmt"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
)

func TestSSRGeneratedClientIdentityWithHiddenName(t *testing.T) {
	_, caFile := workspaceSMTP(t)
	origin, workspace, dbPath := startSSRWorkspaceAppWithDB(t, "generated-full", caFile)
	db, err := database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: dbPath, MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := db.Exec(`INSERT INTO clients (workspace_id, display_name, version, created_at, updated_at) VALUES (?, 'Recognizable client', 1, ?, ?)`, workspace, now, now); err != nil {
		t.Fatal(err)
	}
	db.Close()

	tab := newFixture(t, fixtureNone).newTab(t, 320, 800, "")
	run(t, tab, chromedp.Navigate(origin+"/login"))
	waitVisible(t, tab, "#email")
	fill(t, tab, "#email", fixtureOwnerEmail)
	fill(t, tab, "#password", fixturePassword)
	run(t, tab, chromedp.Click(`form:has(#email) button[type="submit"]`))
	eventually(t, tab, `location.pathname !== '/login'`, "sign-in failed")
	path := fmt.Sprintf("/workspaces/%d/clients", workspace)
	call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
	navigation, cancel := context.WithTimeout(tab, 60*time.Second)
	defer cancel()
	if err := chromedp.Do(navigation, chromedp.Navigate(origin+path)); err != nil {
		t.Fatalf("navigate to generated clients: %v", err)
	}
	click(t, tab, `details:has(form input[name="action"][value="columns"]) > summary`)
	click(t, tab, `form:has(input[name="action"][value="columns"]) input[name="visible"][value="displayName"]`)
	click(t, tab, `form:has(input[name="action"][value="columns"]) button[type="submit"]:not([name])`)
	eventually(t, tab, `document.querySelector('tbody a')?.textContent.trim() === 'Recognizable client' && document.querySelector('tbody a')?.getAttribute('href').includes('/clients/')`, "native rendering lost the client link")
	click(t, tab, `details:has(form input[name="action"][value="columns"]) > summary`)
	if eval[bool](t, tab, `document.querySelector('form:has(input[name="action"][value="columns"]) input[name="visible"][value="displayName"]').checked`) {
		t.Fatal("display name preference was not saved")
	}
	click(t, tab, `details:has(form input[name="action"][value="columns"]) > summary`)
	if eval[bool](t, tab, `document.documentElement.scrollWidth > innerWidth`) {
		t.Fatal("client page overflows at 320px")
	}
}
