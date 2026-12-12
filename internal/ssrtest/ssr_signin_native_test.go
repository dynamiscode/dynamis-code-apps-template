//go:build browser

package ssrtest

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"example.com/dynamis-code/apps-template/internal/scaffold"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

// TestSSRSignInNative submits the real SSR form with scripts disabled and with
// scripts enabled but client bundles blocked before they can hydrate the page.
func TestSSRSignInNative(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	for _, app := range []string{"root", "generated"} {
		t.Run(app, func(t *testing.T) {
			origin := startSSRSignInApp(t, app)
			for _, mode := range []string{"no-javascript", "before-hydration"} {
				t.Run(mode, func(t *testing.T) {
					tab := fixture.newTab(t, 1280, 900, "")
					call(t, tab, network.Enable, network.EnableParams{})
					var mu sync.Mutex
					var requests []string
					var postCount int
					_ = chromedp.Listen(tab, func(event any) {
						if request, ok := event.(*network.EventRequestWillBeSent); ok {
							mu.Lock()
							requests = append(requests, request.Request.URL)
							if request.Type == network.ResourceTypeDocument && request.Request.Method == "POST" {
								postCount++
							}
							mu.Unlock()
						}
					})
					if mode == "no-javascript" {
						call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
					} else {
						call(t, tab, network.SetCacheDisabled, network.SetCacheDisabledParams{CacheDisabled: true})
						call(t, tab, network.SetBlockedURLs, network.SetBlockedURLsParams{URLPatterns: []*network.BlockPattern{
							{URLPattern: origin + "/@vite/*", Block: true},
							{URLPattern: origin + "/@react-refresh", Block: true},
							{URLPattern: origin + "/src/*", Block: true},
							{URLPattern: origin + "/node_modules/*", Block: true},
						}})
					}
					run(t, tab, chromedp.Navigate(origin+"/login"))
					waitVisible(t, tab, "#email")
					if mode == "before-hydration" && eval[bool](t, tab, `Object.keys(document.querySelector('form')).some(key => key.startsWith('__reactProps'))`) {
						t.Fatal("sign-in form hydrated before submission")
					}
					fill(t, tab, "#email", fixtureOwnerEmail)
					fill(t, tab, "#password", "incorrect-password-unique-123")
					click(t, tab, `form button[type="submit"]`)
					waitVisible(t, tab, `[role="alert"]`)
					if !strings.Contains(eval[string](t, tab, `document.querySelector('[role="alert"]').textContent`), "invalid") {
						t.Fatal("invalid credentials did not produce a sign-in error")
					}
					fill(t, tab, "#email", fixtureOwnerEmail)
					fill(t, tab, "#password", fixturePassword)
					click(t, tab, `form button[type="submit"]`)
					eventually(t, tab, `location.pathname !== '/login' && !document.querySelector('form input[type="password"]')`, "valid sign-in did not leave the sign-in page")
					// PUBLIC_ORIGIN=http contract (root + generated): plain name + no
					// Secure. Unfiltered GetCookies: an http URL filter hides
					// Secure cookies.
					sessionName, secure := "session", false
					cookies := call(t, tab, network.GetCookies, network.GetCookiesParams{})
					session := false
					for _, cookie := range cookies.Cookies {
						if cookie.Name == sessionName && cookie.Value != "" && cookie.HTTPOnly && cookie.Secure == secure && cookie.SameSite == network.CookieSameSiteLax {
							session = true
						}
					}
					if !session {
						t.Fatal("successful sign-in did not set an HttpOnly SameSite=Lax session cookie")
					}
					run(t, tab, chromedp.Navigate(origin+"/account"))
					eventually(t, tab, `location.pathname.startsWith('/account') && document.body.textContent.includes('Profile and preferences')`, "session did not open the protected account page")
					mu.Lock()
					defer mu.Unlock()
					if postCount < 2 {
						t.Errorf("saw %d document POSTs, want invalid and valid native submissions", postCount)
					}
					for _, address := range requests {
						decoded, _ := url.QueryUnescape(address)
						for _, secret := range []string{fixtureOwnerEmail, fixturePassword, "incorrect-password-unique-123"} {
							if strings.Contains(address, secret) || strings.Contains(decoded, secret) {
								t.Error("credential appeared in a browser request URL")
							}
						}
					}
				})
			}
		})
	}
}

func startSSRSignInApp(t *testing.T, app string) string {
	origin, _ := startSSRSignInAppWithDB(t, app)
	return origin
}

func startSSRSignInAppWithDB(t *testing.T, app string) (string, string) {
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
			Commit: strings.Repeat("a", 40), Capabilities: []scaffold.CapabilityID{scaffold.CapabilityCore, scaffold.CapabilityIdentity, scaffold.CapabilityAgent, scaffold.CapabilityClients, scaffold.CapabilityFiles},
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
	db := filepath.Join(dir, "app.db")
	const credential = "browser-fixture-service-secret"
	server := exec.Command(serverBinary)
	server.Env = append(os.Environ(), "DATABASE_DRIVER=sqlite", "SQLITE_PATH="+db,
		"STORAGE_DRIVER=local", "STORAGE_LOCAL_PATH="+filepath.Join(dir, "files"),
		"HTTP_ADDRESS=127.0.0.1:"+fmt.Sprint(backendPort), "HTTP_SECURE=false",
		"HTTP_REQUESTS_PER_MINUTE=10000", "HTTP_AUTH_REQUESTS_PER_MINUTE=1000",
		"MULTI_WORKSPACE_ENABLED=true", "APP_PUBLIC_URL="+origin,
		"BOOTSTRAP_ADMIN_EMAIL="+fixtureOwnerEmail, "BOOTSTRAP_ADMIN_PASSWORD="+fixturePassword,
		"BOOTSTRAP_ADMIN_WORKSPACE=Browser fixture",
		"PRIVATE_UI_SERVICE_CREDENTIAL="+credential, "GO_UI_SERVICE_TOKEN="+credential)
	startSSRProcess(t, server, backend+"/health/ready")
	frontend := exec.Command(filepath.Join(appDir, "frontend", "node_modules", ".bin", "vite"), "--host", "127.0.0.1", "--port", fmt.Sprint(frontendPort), "--strictPort", "--bypass-lock")
	frontend.Dir = filepath.Join(appDir, "frontend")
	frontend.Env = append(os.Environ(), "PRIVATE_UI_API_URL="+backend, "PRIVATE_UI_SERVICE_CREDENTIAL="+credential,
		"GO_UI_API_URL="+backend, "GO_UI_SERVICE_TOKEN="+credential, "PUBLIC_ORIGIN="+origin)
	startSSRProcess(t, frontend, origin+"/login")
	return origin, db
}

func startSSRProcess(t *testing.T, cmd *exec.Cmd, ready string) {
	t.Helper()
	var output bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &output
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		if t.Failed() {
			t.Logf("%s output:\n%s", cmd.Path, output.String())
		}
	})
	if err := waitReady(ready); err != nil {
		t.Fatalf("%v: %s", err, output.String())
	}
}
