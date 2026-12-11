package root

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/telemetry"
)

func TestNewBuildsSQLiteApplication(t *testing.T) {
	t.Parallel()

	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatalf("LoadFrom() error = %v", err)
	}
	cfg.Database.SQLitePath = ":memory:"
	cfg.Database.MaxOpenConns = 1
	cfg.Database.MaxIdleConns = 1
	app, err := New(context.Background(), cfg)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	t.Cleanup(func() { app.Close() })

	if err := app.DB.PingContext(context.Background()); err != nil {
		t.Fatalf("PingContext() error = %v", err)
	}
}

func TestCookieSecurityAtHTTPBoundary(t *testing.T) {
	for _, tc := range []struct {
		name, secure, publicURL, host string
		status                        int
	}{
		{"default without URL", "", "", "app.example.com", http.StatusOK},
		{"misleading local URL", "", "http://localhost:8080", "app.example.com", http.StatusOK},
		{"public HTTPS", "", "https://app.example.com", "app.example.com", http.StatusOK},
		{"local HTTP", "false", "", "localhost:8080", http.StatusOK},
		{"local IPv6 HTTP", "false", "", "[::1]:8080", http.StatusOK},
		{"local mode rejects public host", "false", "http://localhost:8080", "app.example.com", http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			values := map[string]string{"APP_PUBLIC_URL": tc.publicURL, "PRIVATE_UI_SERVICE_CREDENTIAL": "service-secret"}
			if tc.secure != "" {
				values["HTTP_SECURE"] = tc.secure
			}
			cfg, err := config.LoadFrom(func(key string) (string, bool) {
				value, ok := values[key]
				return value, ok
			})
			if err != nil {
				t.Fatal(err)
			}
			cfg.Database.SQLitePath = ":memory:"
			cfg.Database.MaxOpenConns = 1
			cfg.Database.MaxIdleConns = 1
			app, err := New(context.Background(), cfg)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { app.Close() })
			url := "http://" + tc.host + "/_internal/ui/v1/setup"
			request := httptest.NewRequest(http.MethodGet, url, nil)
			request.Header.Set("Authorization", "Bearer service-secret")
			response := httptest.NewRecorder()
			app.Handler.ServeHTTP(response, request)
			if response.Code != tc.status {
				t.Fatalf("status = %d, want %d", response.Code, tc.status)
			}
			if len(response.Result().Cookies()) != 0 {
				t.Fatal("private setup API must not set browser cookies")
			}
			if tc.status != http.StatusOK {
				return
			}
			if response.Header().Get("Cache-Control") != "private, no-store" {
				t.Fatalf("Cache-Control = %q", response.Header().Get("Cache-Control"))
			}
			var setup struct {
				Available bool   `json:"available"`
				CSRFToken string `json:"csrfToken"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &setup); err != nil || !setup.Available || setup.CSRFToken == "" {
				t.Fatalf("setup status = %+v, error = %v", setup, err)
			}
			unauthorized := httptest.NewRecorder()
			app.Handler.ServeHTTP(unauthorized, httptest.NewRequest(http.MethodGet, url, nil))
			if unauthorized.Code != http.StatusUnauthorized || len(unauthorized.Result().Cookies()) != 0 {
				t.Fatalf("unauthorized setup status = %d, cookies = %v", unauthorized.Code, unauthorized.Result().Cookies())
			}
			badOrigin := httptest.NewRequest(http.MethodPost, url, strings.NewReader("{}"))
			badOrigin.Header.Set("Authorization", "Bearer service-secret")
			badOrigin.Header.Set("Origin", "https://attacker.example")
			badOriginResponse := httptest.NewRecorder()
			app.Handler.ServeHTTP(badOriginResponse, badOrigin)
			if badOriginResponse.Code != http.StatusForbidden || len(badOriginResponse.Result().Cookies()) != 0 {
				t.Fatalf("bad-origin setup status = %d, cookies = %v", badOriginResponse.Code, badOriginResponse.Result().Cookies())
			}
			if _, err := app.Identity.BootstrapFirstOwner(context.Background(), identity.BootstrapInput{
				Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Example",
			}, identity.AuditContext{}); err != nil {
				t.Fatal(err)
			}
			login := httptest.NewRequest(http.MethodPost, "http://"+tc.host+"/api/v1/auth/login",
				strings.NewReader(`{"email":"owner@example.com","password":"long-enough-password"}`))
			login.Header.Set("Content-Type", "application/json")
			loginResponse := httptest.NewRecorder()
			app.Handler.ServeHTTP(loginResponse, login)
			if loginResponse.Code != http.StatusOK {
				t.Fatalf("login status = %d, body = %s", loginResponse.Code, loginResponse.Body.String())
			}
			cookies := make(map[string]*http.Cookie)
			for _, cookie := range loginResponse.Result().Cookies() {
				cookies[cookie.Name] = cookie
			}
			for _, name := range []string{"session", "csrf"} {
				cookie := cookies[name]
				if cookie == nil || cookie.Value == "" || !cookie.Secure || !cookie.HttpOnly ||
					cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" || cookie.Domain != "" {
					t.Fatalf("%s cookie = %+v", name, cookie)
				}
			}
		})
	}
}

func TestNewBootstrapsFirstOwnerFromEnvironment(t *testing.T) {
	t.Parallel()

	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.SQLitePath = ":memory:"
	cfg.Database.MaxOpenConns = 1
	cfg.Database.MaxIdleConns = 1
	cfg.Bootstrap = config.Bootstrap{
		AdminEmail: "owner@example.com", AdminPassword: "long-enough-password",
		AdminWorkspace: "Example",
	}
	app, err := New(context.Background(), cfg)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	t.Cleanup(func() { app.Close() })

	bootstrapped, err := app.Identity.IsBootstrapped(context.Background())
	if err != nil || !bootstrapped {
		t.Fatalf("bootstrap state = %t, %v", bootstrapped, err)
	}
	userID, err := app.Identity.AuthenticateLocal(context.Background(), "owner@example.com", "long-enough-password")
	if err != nil || !app.Identity.IsInstanceAdmin(context.Background(), userID) {
		t.Fatalf("first instance admin = %q, %v", userID, err)
	}
}

func TestNewRejectsPartialBootstrapOnEmptyDatabase(t *testing.T) {
	t.Parallel()

	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.SQLitePath = ":memory:"
	cfg.Database.MaxOpenConns = 1
	cfg.Database.MaxIdleConns = 1
	cfg.Bootstrap.AdminEmail = "owner@example.com"
	cfg.Bootstrap.AdminPassword = "partial-password"
	_, err = New(context.Background(), cfg)
	if err == nil || !strings.Contains(err.Error(), "must be set together") {
		t.Fatalf("partial bootstrap error = %v", err)
	}
	if strings.Contains(err.Error(), "partial-password") {
		t.Fatalf("partial bootstrap error leaked password: %v", err)
	}
}

func TestNewIgnoresBootstrapEnvironmentAfterCompletion(t *testing.T) {
	t.Parallel()

	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "app.db")
	cfg.Database.MaxOpenConns = 1
	cfg.Database.MaxIdleConns = 1
	first, err := New(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := first.Identity.BootstrapFirstOwner(context.Background(), identity.BootstrapInput{
		Email: "owner@example.com", Password: "long-enough-password", WorkspaceName: "Example",
	}, identity.AuditContext{}); err != nil {
		first.Close()
		t.Fatal(err)
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	cfg.Bootstrap.AdminEmail = "stale@example.com"
	cfg.Bootstrap.AdminPassword = "stale-password"
	second, err := New(context.Background(), cfg)
	if err != nil {
		t.Fatalf("New() with stale bootstrap environment = %v", err)
	}
	if err := second.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestCloseWaitsForSQLiteConnection(t *testing.T) {
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.SQLitePath = filepath.Join(t.TempDir(), "app.db")
	db, err := database.Open(context.Background(), cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	provider, err := telemetry.New(context.Background(), cfg.Telemetry)
	if err != nil {
		db.Close()
		t.Fatal(err)
	}
	conn, err := db.Conn(context.Background())
	if err != nil {
		db.Close()
		provider.Shutdown(context.Background())
		t.Fatal(err)
	}
	defer conn.Close()

	app := &App{DB: db, Telemetry: provider}
	done := make(chan error, 1)
	go func() { done <- app.Close() }()
	select {
	case err := <-done:
		t.Fatalf("Close returned while SQLite connection was in use: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("Close did not return after the connection was released")
	}
}

type blockingRollbackDriver struct {
	started  chan struct{}
	release  chan struct{}
	finished chan struct{}
}

func (d *blockingRollbackDriver) Open(string) (driver.Conn, error)             { return d, nil }
func (d *blockingRollbackDriver) Connect(context.Context) (driver.Conn, error) { return d, nil }
func (d *blockingRollbackDriver) Driver() driver.Driver                        { return d }
func (d *blockingRollbackDriver) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("prepare not supported")
}
func (d *blockingRollbackDriver) Close() error              { return nil }
func (d *blockingRollbackDriver) Begin() (driver.Tx, error) { return d, nil }
func (d *blockingRollbackDriver) Commit() error             { return nil }
func (d *blockingRollbackDriver) Rollback() error {
	close(d.started)
	<-d.release
	close(d.finished)
	return nil
}

func TestCloseWaitsForCanceledTransactionRollback(t *testing.T) {
	cfg, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	provider, err := telemetry.New(context.Background(), cfg.Telemetry)
	if err != nil {
		t.Fatal(err)
	}
	driver := &blockingRollbackDriver{
		started:  make(chan struct{}),
		release:  make(chan struct{}),
		finished: make(chan struct{}),
	}
	db := sql.OpenDB(driver)
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithCancel(context.Background())
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(driver.release) }) }
	closeFinished := make(chan struct{})
	closeStarted := false
	t.Cleanup(func() {
		cancel()
		release()
		if closeStarted {
			select {
			case <-closeFinished:
			case <-time.After(6 * time.Second):
				t.Error("Close did not finish during cleanup")
			}
		} else {
			db.Close()
			provider.Shutdown(context.Background())
		}
	})
	if _, err := db.BeginTx(ctx, nil); err != nil {
		t.Fatal(err)
	}
	cancel()
	select {
	case <-driver.started:
	case <-time.After(time.Second):
		t.Fatal("canceled transaction did not start rollback")
	}

	app := &App{DB: db, Telemetry: provider}
	done := make(chan error, 1)
	closeStarted = true
	go func() {
		defer close(closeFinished)
		done <- app.Close()
	}()
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	timeout := time.NewTimer(time.Second)
	defer timeout.Stop()
	for db.Stats().WaitCount == 0 {
		select {
		case err := <-done:
			t.Fatalf("Close returned before rollback completed: %v", err)
		case <-ticker.C:
		case <-timeout.C:
			t.Fatal("Close did not wait for the transaction connection")
		}
	}
	select {
	case err := <-done:
		t.Fatalf("Close returned before rollback completed: %v", err)
	default:
	}
	release()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Close() error = %v", err)
		}
		select {
		case <-driver.finished:
		default:
			t.Fatal("Close returned before rollback completed")
		}
	case <-time.After(time.Second):
		t.Fatal("Close did not return after rollback completed")
	}
}
