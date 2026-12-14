//go:build browser

package ssrtest

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"example.com/dynamis-code/apps-template/internal/scaffold"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
)

func startSSRSetupApp(t *testing.T, app string) string {
	t.Helper()
	dir := t.TempDir()
	appDir := repoRoot
	serverBinary := filepath.Join(binaryDir, "server")
	if app == "generated" {
		appDir = filepath.Join(dir, "app")
		if err := scaffold.Generate(context.Background(), scaffold.Input{
			Destination: appDir, Name: "Browser fixture", Module: "example.com/browser/fixture",
			RepositoryURL: "https://example.com/browser/fixture", SecurityURL: "https://example.com/security",
			Maintainer: "@browser", SourceURL: "https://example.com/template", Version: "0.1.0",
			Commit: strings.Repeat("a", 40), Capabilities: []scaffold.CapabilityID{scaffold.CapabilityCore, scaffold.CapabilityIdentity},
		}); err != nil {
			t.Fatal(err)
		}
		serverBinary = filepath.Join(dir, "server")
		build := exec.Command("go", "build", "-o", serverBinary, "./cmd/server")
		build.Dir = appDir
		if out, err := build.CombinedOutput(); err != nil {
			t.Fatalf("build generated server: %v\n%s", err, out)
		}
		install := exec.Command("npm", "ci", "--no-audit", "--no-fund")
		install.Dir = filepath.Join(appDir, "frontend")
		if out, err := install.CombinedOutput(); err != nil {
			t.Fatalf("install generated frontend: %v\n%s", err, out)
		}
	}
	frontendPort, err := freePort()
	if err != nil {
		t.Fatal(err)
	}
	backendPort, err := freePort()
	if err != nil {
		t.Fatal(err)
	}
	origin := fmt.Sprintf("http://127.0.0.1:%d", frontendPort)
	backend := fmt.Sprintf("http://127.0.0.1:%d", backendPort)
	const credential = "browser-fixture-service-secret"
	server := exec.Command(serverBinary)
	server.Env = append(os.Environ(), "DATABASE_DRIVER=sqlite", "SQLITE_PATH="+filepath.Join(dir, "app.db"),
		"STORAGE_DRIVER=local", "STORAGE_LOCAL_PATH="+filepath.Join(dir, "files"),
		"HTTP_ADDRESS=127.0.0.1:"+fmt.Sprint(backendPort), "HTTP_SECURE=false",
		"HTTP_REQUESTS_PER_MINUTE=10000", "HTTP_AUTH_REQUESTS_PER_MINUTE=1000",
		"MULTI_WORKSPACE_ENABLED=true", "APP_PUBLIC_URL="+origin, "BOOTSTRAP_SETUP_TOKEN=setup-test-token",
		"BOOTSTRAP_ADMIN_EMAIL=", "BOOTSTRAP_ADMIN_PASSWORD=", "BOOTSTRAP_ADMIN_WORKSPACE=",
		"PRIVATE_UI_SERVICE_CREDENTIAL="+credential, "GO_UI_SERVICE_TOKEN="+credential)
	startSSRProcess(t, server, backend+"/health/ready")
	frontend := exec.Command(filepath.Join(appDir, "frontend", "node_modules", ".bin", "vite"), "--host", "127.0.0.1", "--port", fmt.Sprint(frontendPort), "--strictPort", "--bypass-lock")
	frontend.Dir = filepath.Join(appDir, "frontend")
	frontend.Env = append(os.Environ(), "PRIVATE_UI_API_URL="+backend, "PRIVATE_UI_SERVICE_CREDENTIAL="+credential,
		"GO_UI_API_URL="+backend, "GO_UI_SERVICE_TOKEN="+credential, "PUBLIC_ORIGIN="+origin)
	startSSRProcess(t, frontend, origin+"/setup")
	return origin
}

func TestSSRSetupWizard(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	for _, app := range []string{"root", "generated"} {
		for _, mode := range []string{"interactive", "no-javascript"} {
			t.Run(app+"/"+mode, func(t *testing.T) {
				origin := startSSRSetupApp(t, app)
				tab := fixture.newTab(t, 1280, 900, "")
				if mode == "no-javascript" {
					call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
				}
				run(t, tab, chromedp.Navigate(origin+"/setup"))
				waitVisible(t, tab, "#setup-token")
				if mode == "interactive" {
					// Cold dev-compile of the full root route tree can exceed actionWait
					// before hydration flips hidden/noValidate, and a click before
					// hydration is lost to native validation. Expectations unchanged;
					// wait navigationWait. (Generated apps compile within actionWait.)
					eventuallyWithin(t, tab, `document.querySelector('#workspace-name').closest('fieldset').hidden`, "workspace step was not hidden", navigationWait)
					eventuallyWithin(t, tab, `document.querySelector('form').noValidate === true`, "setup form did not hydrate", navigationWait)
					click(t, tab, `form button[type="submit"]`)
					eventually(t, tab, `document.querySelector('#setup-token').getAttribute('aria-invalid') === 'true'`, "empty account advanced")
				}
				fill(t, tab, "#setup-token", "setup-test-token")
				fill(t, tab, "#email", "owner@example.com")
				fill(t, tab, "#password", "short")
				fill(t, tab, "#password-confirmation", "short")
				if mode == "interactive" {
					click(t, tab, `form button[type="submit"]`)
					eventually(t, tab, `document.querySelector('#password').getAttribute('aria-invalid') === 'true' && document.querySelector('#workspace-name').closest('fieldset').hidden`, "short password advanced")
					fill(t, tab, "#password", "éééééé")
					fill(t, tab, "#password-confirmation", "different-password")
					click(t, tab, `form button[type="submit"]`)
					eventually(t, tab, `document.querySelector('#password-confirmation').getAttribute('aria-invalid') === 'true'`, "mismatched passwords advanced")
					fill(t, tab, "#password-confirmation", "éééééé")
					run(t, tab, chromedp.Focus("#password-confirmation"), chromedp.KeyEvent("\r"))
					eventually(t, tab, `!document.querySelector('#workspace-name').closest('fieldset').hidden && document.activeElement.tagName === 'LEGEND'`, "Enter did not advance and focus workspace")
					click(t, tab, `//button[@type="button" and normalize-space()="Back"]`)
					eventually(t, tab, `!document.querySelector('#email').closest('fieldset').hidden && document.querySelector('#email').value === 'owner@example.com'`, "Back lost account values")
					click(t, tab, `form button[type="submit"]`)
					waitVisible(t, tab, "#workspace-name")
					fill(t, tab, "#workspace-name", "Test workspace")
					// Controlled TanStack fields ignore raw DOM assignment; clear via the
					// native setter + input event, as a user edit would.
					eval[any](t, tab, `(() => { const el = document.querySelector('#email'); Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set.call(el, ''); el.dispatchEvent(new Event('input', { bubbles: true })); })()`)
					click(t, tab, `form button[type="submit"]`)
					eventually(t, tab, `!document.querySelector('#email').closest('fieldset').hidden && document.querySelector('#email').getAttribute('aria-invalid') === 'true'`, "submit did not return to invalid account")
					fill(t, tab, "#email", "owner@example.com")
					click(t, tab, `form button[type="submit"]`)
					waitVisible(t, tab, "#workspace-name")
				} else {
					waitVisible(t, tab, "#workspace-name")
					fill(t, tab, "#workspace-name", "Test workspace")
					click(t, tab, `form button[type="submit"]`)
					eventually(t, tab, `location.pathname === '/setup' && new URLSearchParams(location.search).has('error')`, "server accepted short password")
					fill(t, tab, "#setup-token", "setup-test-token")
					fill(t, tab, "#email", "owner@example.com")
					fill(t, tab, "#password", "éééééé")
					fill(t, tab, "#password-confirmation", "éééééé")
				}
				fill(t, tab, "#workspace-name", "Test workspace")
				click(t, tab, `form button[type="submit"]`)
				eventuallyWithin(t, tab, `location.pathname !== '/setup'`, "setup did not complete", navigationWait)
			})
		}
	}
}
