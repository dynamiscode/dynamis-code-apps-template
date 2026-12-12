//go:build browser

package ssrtest

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/scaffold"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

func TestSSRInvitationProofNative(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	for _, app := range []string{"root", "generated"} {
		t.Run(app, func(t *testing.T) {
			origin, auth, actor := startInvitationProofApp(t, app)
			for _, managed := range []bool{false, true} {
				for _, mode := range []string{"no-javascript", "before-hydration"} {
					name := fmt.Sprintf("managed=%t/%s", managed, mode)
					t.Run(name, func(t *testing.T) {
						ctx := context.Background()
						email := fmt.Sprintf("recipient-%t-%s@example.com", managed, mode)
						var token, path string
						if managed {
							invite, err := auth.CreateManagedWorkspaceInvitation(ctx, actor, email, identity.ManagementGrants{}, identity.AuditContext{})
							if err != nil {
								t.Fatal(err)
							}
							handoff, err := auth.BeginManagedWorkspaceInvitationReturn(ctx, invite.Secret)
							if err != nil {
								t.Fatal(err)
							}
							proof, err := auth.BeginManagedWorkspaceEmailVerification(ctx, handoff.Token, handoff.Binding)
							if err != nil {
								t.Fatal(err)
							}
							token = proof.Secret
							path = "/managed-invitations/verify/" + token
						} else {
							invite, err := auth.CreateInvitation(ctx, actor, email, identity.Admin, time.Hour, identity.AuditContext{})
							if err != nil {
								t.Fatal(err)
							}
							proof, err := auth.BeginInvitationEmailVerification(ctx, invite.Secret)
							if err != nil {
								t.Fatal(err)
							}
							token = proof.Secret
							path = "/invitations/" + token + "/verify"
						}
						page, err := http.Get(origin + path)
						if err != nil {
							t.Fatal(err)
						}
						page.Body.Close()
						if page.Header.Get("Referrer-Policy") != "strict-origin" {
							t.Fatalf("proof referrer policy = %q", page.Header.Get("Referrer-Policy"))
						}
						for _, originHeader := range []string{"https://evil.example", "null", ""} {
							req, err := http.NewRequest("POST", origin+path, strings.NewReader(url.Values{"password": {"cross-origin-password-123"}}.Encode()))
							if err != nil {
								t.Fatal(err)
							}
							if originHeader != "" {
								req.Header.Set("Origin", originHeader)
							}
							req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
							response, err := http.DefaultClient.Do(req)
							if err != nil {
								t.Fatal(err)
							}
							response.Body.Close()
							if response.StatusCode != http.StatusForbidden {
								t.Fatalf("origin %q status = %d", originHeader, response.StatusCode)
							}
						}
						tab := fixture.newTab(t, 1280, 900, "")
						call(t, tab, network.Enable, network.EnableParams{})
						var mu sync.Mutex
						var addresses, referrers []string
						var posts int
						_ = chromedp.Listen(tab, func(event any) {
							if req, ok := event.(*network.EventRequestWillBeSent); ok {
								mu.Lock()
								addresses = append(addresses, req.Request.URL)
								if ref, ok := req.Request.Headers["Referer"].(string); ok {
									referrers = append(referrers, ref)
								}
								if req.Type == network.ResourceTypeDocument && req.Request.Method == "POST" {
									posts++
								}
								mu.Unlock()
							}
						})
						if mode == "no-javascript" {
							call(t, tab, emulation.SetScriptExecutionDisabled, emulation.SetScriptExecutionDisabledParams{Value: true})
						} else {
							call(t, tab, network.SetCacheDisabled, network.SetCacheDisabledParams{CacheDisabled: true})
							call(t, tab, network.SetBlockedURLs, network.SetBlockedURLsParams{URLPatterns: []*network.BlockPattern{{URLPattern: origin + "/@vite/*", Block: true}, {URLPattern: origin + "/@react-refresh", Block: true}, {URLPattern: origin + "/src/*", Block: true}, {URLPattern: origin + "/node_modules/*", Block: true}}})
						}
						run(t, tab, chromedp.Navigate(origin+path))
						waitVisible(t, tab, `input[name="password"]`)
						if mode == "before-hydration" && eval[bool](t, tab, `Object.keys(document.querySelector('form')).some(key => key.startsWith('__reactProps'))`) {
							t.Fatal("form hydrated")
						}
						// The form limits characters, while the server limits UTF-8 bytes.
						fill(t, tab, `input[name="password"]`, strings.Repeat("é", 600))
						click(t, tab, `form button[type="submit"]`)
						waitVisible(t, tab, `[role="alert"]`)
						waitVisible(t, tab, `input[name="password"]`)
						fill(t, tab, `input[name="password"]`, "valid-recipient-password-123")
						click(t, tab, `form button[type="submit"]`)
						eventually(t, tab, `!document.querySelector('input[name="password"]')`, "successful registration did not leave proof form")
						sessionName, secure := "session", false
						cookies := call(t, tab, network.GetCookies, network.GetCookiesParams{})
						session := false
						for _, c := range cookies.Cookies {
							if c.Name == sessionName && c.Value != "" && c.HTTPOnly && c.Secure == secure && c.SameSite == network.CookieSameSiteLax {
								session = true
							}
						}
						if !session {
							t.Fatal("session cookie missing")
						}
						mu.Lock()
						defer mu.Unlock()
						if posts < 2 {
							t.Fatalf("document POSTs = %d", posts)
						}
						for _, address := range addresses {
							decoded, _ := url.QueryUnescape(address)
							for _, secret := range []string{strings.Repeat("é", 600), "valid-recipient-password-123"} {
								if strings.Contains(decoded, secret) {
									t.Fatal("password leaked into request URL")
								}
							}
						}
						for _, ref := range referrers {
							if strings.Contains(ref, token) {
								t.Error("proof leaked in request referrer")
							}
						}
					})
				}
			}
		})
	}
}

func startInvitationProofApp(t *testing.T, app string) (string, *identity.Service, identity.Principal) {
	t.Helper()
	dir := t.TempDir()
	appDir := repoRoot
	binary := filepath.Join(binaryDir, "server")
	if app == "generated" {
		appDir = filepath.Join(dir, "app")
		if err := scaffold.Generate(context.Background(), scaffold.Input{Destination: appDir, Name: "Browser fixture", Module: "example.com/browser/fixture", RepositoryURL: "https://example.com/browser/fixture", SecurityURL: "https://example.com/security", Maintainer: "@browser", SourceURL: "https://example.com/template", Version: "0.1.0", Commit: strings.Repeat("a", 40), Capabilities: []scaffold.CapabilityID{scaffold.CapabilityCore, scaffold.CapabilityIdentity}}); err != nil {
			t.Fatal(err)
		}
		binary = filepath.Join(dir, "server")
		build := exec.Command("go", "build", "-o", binary, "./cmd/server")
		build.Dir = appDir
		if out, err := build.CombinedOutput(); err != nil {
			t.Fatalf("build: %v\n%s", err, out)
		}
		install := exec.Command("npm", "ci", "--no-audit", "--no-fund")
		install.Dir = filepath.Join(appDir, "frontend")
		if out, err := install.CombinedOutput(); err != nil {
			t.Fatalf("install: %v\n%s", err, out)
		}
	}
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.Driver = config.SQLite
	cfg.Database.SQLitePath = filepath.Join(dir, "app.db")
	cfg.Database.MaxOpenConns = 1
	cfg.Database.MaxIdleConns = 1
	frontPort, err := freePort()
	if err != nil {
		t.Fatal(err)
	}
	backPort, err := freePort()
	if err != nil {
		t.Fatal(err)
	}
	origin := fmt.Sprintf("http://127.0.0.1:%d", frontPort)
	backend := fmt.Sprintf("http://127.0.0.1:%d", backPort)
	const credential = "browser-fixture-service-secret"
	server := exec.Command(binary)
	server.Env = append(os.Environ(), "DATABASE_DRIVER=sqlite", "SQLITE_PATH="+cfg.Database.SQLitePath, "STORAGE_DRIVER=local", "STORAGE_LOCAL_PATH="+filepath.Join(dir, "files"), fmt.Sprintf("HTTP_ADDRESS=127.0.0.1:%d", backPort), "HTTP_SECURE=false", "HTTP_REQUESTS_PER_MINUTE=10000", "HTTP_AUTH_REQUESTS_PER_MINUTE=1000", "MULTI_WORKSPACE_ENABLED=true", "APP_PUBLIC_URL="+origin, "BOOTSTRAP_ADMIN_EMAIL="+fixtureOwnerEmail, "BOOTSTRAP_ADMIN_PASSWORD="+fixturePassword, "BOOTSTRAP_ADMIN_WORKSPACE=Browser fixture", "PRIVATE_UI_SERVICE_CREDENTIAL="+credential, "GO_UI_SERVICE_TOKEN="+credential)
	startSSRProcess(t, server, backend+"/health/ready")
	ctx := context.Background()
	db, err := database.Open(ctx, cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	auth, err := identity.NewService(db, config.SQLite)
	if err != nil {
		t.Fatal(err)
	}
	var user identity.UserID
	var workspace identity.WorkspaceID
	if err := db.QueryRow(`SELECT u.id, wm.workspace_id FROM users u JOIN workspace_members wm ON wm.user_id=u.id WHERE u.email=?`, fixtureOwnerEmail).Scan(&user, &workspace); err != nil {
		t.Fatal(err)
	}
	actor, err := auth.Authorize(ctx, user, workspace, identity.InvitationsManage)
	if err != nil {
		t.Fatal(err)
	}
	front := exec.Command(filepath.Join(appDir, "frontend", "node_modules", ".bin", "vite"), "--host", "127.0.0.1", "--port", fmt.Sprint(frontPort), "--strictPort", "--bypass-lock")
	front.Dir = filepath.Join(appDir, "frontend")
	front.Env = append(os.Environ(), "PRIVATE_UI_API_URL="+backend, "PRIVATE_UI_SERVICE_CREDENTIAL="+credential, "GO_UI_API_URL="+backend, "GO_UI_SERVICE_TOKEN="+credential, "PUBLIC_ORIGIN="+origin)
	startSSRProcess(t, front, origin+"/login")
	return origin, auth, actor
}
