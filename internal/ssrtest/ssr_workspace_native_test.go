//go:build browser

package ssrtest

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/scaffold"
	"github.com/mxschmitt/playwright-go"
)

func startSSRWorkspaceApp(t *testing.T, app, caFile string) (string, int64) {
	t.Helper()
	origin, workspace, _ := startSSRWorkspaceAppWithDB(t, app, caFile)
	return origin, workspace
}

func startSSRWorkspaceAppWithDB(t *testing.T, app, caFile string, options ...any) (string, int64, string) {
	t.Helper()
	dir := t.TempDir()
	appDir := repoRoot
	serverBinary := filepath.Join(dir, "server")
	if app == "generated" || app == "generated-full" || app == "generated-finance" {
		appDir = filepath.Join(dir, "app")
		capabilities := []scaffold.CapabilityID{scaffold.CapabilityCore, scaffold.CapabilityIdentity}
		if app == "generated-full" || app == "generated-finance" {
			capabilities = []scaffold.CapabilityID{scaffold.CapabilityCore, scaffold.CapabilityIdentity, scaffold.CapabilityAgent, scaffold.CapabilityClients, scaffold.CapabilityCatalog, scaffold.CapabilityTransactions, scaffold.CapabilityFiles}
			if app == "generated-finance" {
				capabilities = append(capabilities, scaffold.CapabilityFinance)
			}
		}
		if err := scaffold.Generate(context.Background(), scaffold.Input{Destination: appDir, Name: "Browser fixture", Module: "example.com/browser/fixture", RepositoryURL: "https://example.com/browser/fixture", SecurityURL: "https://example.com/security", Maintainer: "@browser", SourceURL: "https://example.com/template", Version: "0.1.0", Commit: strings.Repeat("a", 40), Capabilities: capabilities}); err != nil {
			t.Fatal(err)
		}
		viteConfig := filepath.Join(appDir, "frontend", "vite.config.ts")
		config, err := os.ReadFile(viteConfig)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(viteConfig, []byte(strings.Replace(string(config), "export default defineConfig({", "export default defineConfig({\n  server: { watch: null },", 1)), 0600); err != nil {
			t.Fatal(err)
		}
		install := exec.Command("npm", "ci", "--no-audit", "--no-fund")
		install.Dir = filepath.Join(appDir, "frontend")
		if out, err := install.CombinedOutput(); err != nil {
			t.Fatalf("install generated frontend: %v\n%s", err, out)
		}
	}
	rootsFile := filepath.Join(dir, "roots.go")
	if err := os.WriteFile(rootsFile, []byte("package main\nimport (\"crypto/x509\"; \"os\")\nfunc init() { pem, err := os.ReadFile(os.Getenv(\"BROWSER_TEST_CA\")); if err != nil { panic(err) }; roots := x509.NewCertPool(); if !roots.AppendCertsFromPEM(pem) { panic(\"invalid test CA\") }; x509.SetFallbackRoots(roots) }\n"), 0600); err != nil {
		t.Fatal(err)
	}
	replacements := map[string]string{filepath.Join(appDir, "cmd/server/browserfixture_roots.go"): rootsFile}
	var wrapBackend func(string) string
	for _, option := range options {
		switch prepare := option.(type) {
		case func(string) map[string]string:
			for source, replacement := range prepare(appDir) {
				replacements[source] = replacement
			}
		case func(string) string:
			wrapBackend = prepare
		default:
			t.Fatalf("unsupported workspace fixture option %T", option)
		}
	}
	overlay, err := json.Marshal(map[string]any{"Replace": replacements})
	if err != nil {
		t.Fatal(err)
	}
	overlayFile := filepath.Join(dir, "overlay.json")
	if err := os.WriteFile(overlayFile, overlay, 0600); err != nil {
		t.Fatal(err)
	}
	build := exec.Command("go", "build", "-overlay", overlayFile, "-o", serverBinary, "./cmd/server")
	build.Dir = appDir
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build test server: %v\n%s", err, out)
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
	dbPath := filepath.Join(dir, "app.db")
	const credential = "browser-fixture-service-secret"
	server := exec.Command(serverBinary)
	server.Env = append(os.Environ(), "DATABASE_DRIVER=sqlite", "SQLITE_PATH="+dbPath, "STORAGE_DRIVER=local", "STORAGE_LOCAL_PATH="+filepath.Join(dir, "files"), "HTTP_ADDRESS=127.0.0.1:"+fmt.Sprint(backendPort), "HTTP_SECURE=false", "HTTP_REQUESTS_PER_MINUTE=10000", "HTTP_AUTH_REQUESTS_PER_MINUTE=1000", "MULTI_WORKSPACE_ENABLED=true", "APP_PUBLIC_URL="+origin, "BOOTSTRAP_ADMIN_EMAIL="+fixtureOwnerEmail, "BOOTSTRAP_ADMIN_PASSWORD="+fixturePassword, "BOOTSTRAP_ADMIN_WORKSPACE=Browser fixture", "BROWSER_TEST_CA="+caFile, "GODEBUG=x509usefallbackroots=1", "ENCRYPTION_KEY=AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=", "PRIVATE_UI_SERVICE_CREDENTIAL="+credential, "GO_UI_SERVICE_TOKEN="+credential)
	startSSRProcess(t, server, backend+"/health/ready")
	db, err := database.Open(context.Background(), config.Database{Driver: config.SQLite, SQLitePath: dbPath, MaxOpenConns: 1, MaxIdleConns: 1})
	if err != nil {
		t.Fatal(err)
	}
	var workspace int64
	if err := db.QueryRow(`SELECT wm.workspace_id FROM workspace_members wm JOIN users u ON u.id=wm.user_id WHERE u.email=?`, fixtureOwnerEmail).Scan(&workspace); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var user int64
	if err := db.QueryRow(`INSERT INTO users (email, password_hash, email_verified_at, created_at) SELECT ?, password_hash, email_verified_at, ? FROM users WHERE email = ? RETURNING id`, fixtureMemberEmail, now, fixtureOwnerEmail).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, 'member', ?)`, workspace, user, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_roles (workspace_id, id, version, name, parents, grants) VALUES (?, 'browser-member', 1, 'Browser member', '[]', '[{"Permission":"workspace:read"}]')`, workspace); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) SELECT workspace_id, id, 'browser-member' FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, workspace, user); err != nil {
		t.Fatal(err)
	}
	db.Close()
	frontend := exec.Command(filepath.Join(appDir, "frontend", "node_modules", ".bin", "vite"), "--host", "127.0.0.1", "--port", fmt.Sprint(frontendPort), "--strictPort", "--bypass-lock")
	frontend.Dir = filepath.Join(appDir, "frontend")
	if wrapBackend != nil {
		backend = wrapBackend(backend)
	}
	frontend.Env = append(os.Environ(), "PRIVATE_UI_API_URL="+backend, "PRIVATE_UI_SERVICE_CREDENTIAL="+credential, "GO_UI_API_URL="+backend, "GO_UI_SERVICE_TOKEN="+credential, "PUBLIC_ORIGIN="+origin)
	startSSRProcess(t, frontend, origin+"/login")
	return origin, workspace, dbPath
}

func workspaceSMTP(t *testing.T) (string, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "localhost"}, NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	private, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	certificate, err := tls.X509KeyPair(certPEM, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: private}))
	if err != nil {
		t.Fatal(err)
	}
	caFile := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(caFile, certPEM, 0600); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
				fmt.Fprint(conn, "220 localhost SMTP\r\n")
				reader := bufio.NewReader(conn)
				if _, err := reader.ReadString('\n'); err != nil {
					return
				}
				fmt.Fprint(conn, "250-localhost\r\n250 STARTTLS\r\n")
				if _, err := reader.ReadString('\n'); err != nil {
					return
				}
				fmt.Fprint(conn, "220 begin TLS\r\n")
				secured := tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS12})
				if err := secured.Handshake(); err != nil {
					return
				}
				reader = bufio.NewReader(secured)
				for {
					line, err := reader.ReadString('\n')
					if err != nil {
						return
					}
					if strings.HasPrefix(line, "QUIT") {
						fmt.Fprint(secured, "221 bye\r\n")
						return
					}
					fmt.Fprint(secured, "250 OK\r\n")
				}
			}()
		}
	}()
	return listener.Addr().String(), caFile
}

func TestSSRWorkspaceSettingsNative(t *testing.T) {
	fixture := newFixture(t, fixtureNone)
	for _, app := range []string{"root", "generated"} {
		t.Run(app, func(t *testing.T) {
			for _, mode := range []string{"no-javascript", "before-hydration"} {
				t.Run(mode, func(t *testing.T) {
					address, caFile := workspaceSMTP(t)
					origin, workspace := startSSRWorkspaceApp(t, app, caFile)
					host, port, err := net.SplitHostPort(address)
					if err != nil {
						t.Fatal(err)
					}
					base := fmt.Sprintf("/workspaces/%d/settings/", workspace)
					tab := fixture.newTab(t, 1280, 900, "")
					var mu sync.Mutex
					var addresses []string
					tab.OnRequest(func(req playwright.Request) {
						mu.Lock()
						addresses = append(addresses, req.URL())
						mu.Unlock()
					})
					if mode == "no-javascript" {
						disableJS(t, tab)
					} else {
						session, err := tab.Context().NewCDPSession(tab)
						must(t, err)
						_, err = session.Send("Network.enable", map[string]interface{}{})
						must(t, err)
						_, err = session.Send("Network.setCacheDisabled", map[string]interface{}{"cacheDisabled": true})
						must(t, err)
						_, err = session.Send("Network.setBlockedURLs", map[string]interface{}{"urlPatterns": []map[string]interface{}{{"urlPattern": origin + "/@vite/*", "block": true}, {"urlPattern": origin + "/@react-refresh", "block": true}, {"urlPattern": origin + "/src/*", "block": true}, {"urlPattern": origin + "/node_modules/*", "block": true}}})
						must(t, err)
					}
					navigate(t, tab, origin+"/login")
					waitVisible(t, tab, "#email")
					fill(t, tab, "#email", fixtureOwnerEmail)
					fill(t, tab, "#password", fixturePassword)
					click(t, tab, `form:has(#email) button[type="submit"]`)
					eventually(t, tab, `location.pathname !== '/login'`, "sign-in failed")
					navigate(t, tab, origin+base+"email")
					waitVisible(t, tab, "#email-sender-address")
					if eval[bool](t, tab, `!!document.querySelector('form form') || document.querySelector('#email-sender-address')?.closest('form')?.action === document.querySelector('nav[aria-label="Account navigation"] form')?.action`) {
						t.Fatal("email and account navigation forms must be separate")
					}
					if mode == "before-hydration" && eval[bool](t, tab, `Object.keys(document.querySelector('form:has(#email-sender-address)')).some(key => key.startsWith('__reactProps'))`) {
						t.Fatal("email form hydrated")
					}
					sessionName, csrfName, secure := "session", "csrf", false
					cookies, err := tab.Context().Cookies(tab.URL())
					must(t, err)
					var session, csrf string
					for _, c := range cookies {
						if c.Name == sessionName && c.HttpOnly && c.Secure == secure && c.SameSite != nil && *c.SameSite == *playwright.SameSiteAttributeLax {
							session = c.Value
						}
						if c.Name == csrfName && c.HttpOnly && c.Secure == secure && c.SameSite != nil && *c.SameSite == *playwright.SameSiteAttributeLax {
							csrf = c.Value
						}
					}
					if session == "" || csrf == "" {
						t.Fatal("missing session or CSRF cookie")
					}
					for _, path := range []string{"email", "ownership"} {
						for _, bad := range []string{"origin", "csrf"} {
							values := url.Values{"csrf": {csrf}, "action": {"cancel"}, "confirm": {"yes"}}
							if bad == "csrf" {
								values.Set("csrf", "bad-csrf")
							}
							req, err := http.NewRequest("POST", origin+base+path, strings.NewReader(values.Encode()))
							if err != nil {
								t.Fatal(err)
							}
							req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
							req.Header.Set("Origin", origin)
							if bad == "origin" {
								req.Header.Set("Origin", "https://attacker.example")
							}
							req.AddCookie(&http.Cookie{Name: sessionName, Value: session})
							req.AddCookie(&http.Cookie{Name: csrfName, Value: csrf})
							resp, err := http.DefaultClient.Do(req)
							if err != nil {
								t.Fatal(err)
							}
							resp.Body.Close()
							if resp.StatusCode != http.StatusForbidden {
								t.Fatalf("%s %s: got %d, want 403", path, bad, resp.StatusCode)
							}
						}
					}
					fill(t, tab, "#email-sender-address", "sender@example.com")
					fill(t, tab, "#email-host", "")
					fill(t, tab, "#email-password", "smtp-secret-unique-987")
					click(t, tab, `form:has(#email-sender-address) button[type="submit"]`)
					waitVisible(t, tab, `[role="alert"]`)
					fill(t, tab, "#email-sender-address", "sender@example.com")
					fill(t, tab, "#email-host", host)
					fill(t, tab, "#email-port", port)
					click(t, tab, `form:has(#email-sender-address) button[type="submit"]`)
					waitVisible(t, tab, `[role="status"]`)
					navigate(t, tab, origin+base+"ownership")
					waitVisible(t, tab, "#ownership-password")
					if mode == "before-hydration" && eval[bool](t, tab, `Object.keys(document.querySelector('form:has(#ownership-password)')).some(key => key.startsWith('__reactProps'))`) {
						t.Fatal("ownership form hydrated")
					}
					fill(t, tab, "#ownership-password", "wrong-ownership-password-unique")
					click(t, tab, "#confirm-ownership-propose")
					click(t, tab, `form:has(#confirm-ownership-propose) button[type="submit"]`)
					waitVisible(t, tab, `[role="alert"]`)
					fill(t, tab, "#ownership-password", fixturePassword)
					click(t, tab, "#confirm-ownership-propose")
					click(t, tab, `form:has(#confirm-ownership-propose) button[type="submit"]`)
					waitVisible(t, tab, "#confirm-cancel-transfer")
					click(t, tab, "#confirm-cancel-transfer")
					click(t, tab, `form:has(#confirm-cancel-transfer) button[type="submit"]`)
					waitVisible(t, tab, "#ownership-password")
					fill(t, tab, "#ownership-password", fixturePassword)
					click(t, tab, "#confirm-ownership-propose")
					click(t, tab, `form:has(#confirm-ownership-propose) button[type="submit"]`)
					waitVisible(t, tab, "#confirm-cancel-transfer")
					target := fixture.newTab(t, 1280, 900, "")
					target.OnRequest(func(req playwright.Request) {
						mu.Lock()
						addresses = append(addresses, req.URL())
						mu.Unlock()
					})
					if mode == "no-javascript" {
						disableJS(t, target)
					} else {
						session, err := target.Context().NewCDPSession(target)
						must(t, err)
						_, err = session.Send("Network.enable", map[string]interface{}{})
						must(t, err)
						_, err = session.Send("Network.setCacheDisabled", map[string]interface{}{"cacheDisabled": true})
						must(t, err)
						_, err = session.Send("Network.setBlockedURLs", map[string]interface{}{"urlPatterns": []map[string]interface{}{{"urlPattern": origin + "/@vite/*", "block": true}, {"urlPattern": origin + "/@react-refresh", "block": true}, {"urlPattern": origin + "/src/*", "block": true}, {"urlPattern": origin + "/node_modules/*", "block": true}}})
						must(t, err)
					}
					navigate(t, target, origin+"/login")
					waitVisible(t, target, "#email")
					fill(t, target, "#email", fixtureMemberEmail)
					fill(t, target, "#password", fixturePassword)
					click(t, target, `form:has(#email) button[type="submit"]`)
					eventually(t, target, `location.pathname !== '/login'`, "target sign-in failed")
					navigate(t, target, origin+base+"ownership")
					waitVisible(t, target, "#ownership-password")
					fill(t, target, "#ownership-password", "wrong-ownership-password-unique")
					click(t, target, "#confirm-ownership-accept")
					click(t, target, `form:has(#confirm-ownership-accept) button[type="submit"]`)
					waitVisible(t, target, `[role="alert"]`)
					fill(t, target, "#ownership-password", fixturePassword)
					click(t, target, "#confirm-ownership-accept")
					click(t, target, `form:has(#confirm-ownership-accept) button[type="submit"]`)
					eventually(t, target, `!location.pathname.endsWith('/settings/ownership')`, "ownership acceptance did not finish")
					navigate(t, target, origin+base+"ownership")
					waitVisible(t, target, "#confirm-ownership-propose")
					mu.Lock()
					defer mu.Unlock()
					for _, address := range addresses {
						decoded, _ := url.QueryUnescape(address)
						for _, secret := range []string{fixtureOwnerEmail, fixturePassword, "smtp-secret-unique-987", "wrong-ownership-password-unique"} {
							if strings.Contains(address, secret) || strings.Contains(decoded, secret) {
								t.Error("secret appeared in browser URL")
							}
						}
					}
				})
			}
		})
	}
}
