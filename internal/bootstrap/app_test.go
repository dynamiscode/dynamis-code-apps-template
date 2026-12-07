package bootstrap

import (
	"context"
	"database/sql"
	"database/sql/driver"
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
		cookieSecure                  bool
	}{
		{"default without URL", "", "", "app.example.com", http.StatusOK, true},
		{"misleading local URL", "", "http://localhost:8080", "app.example.com", http.StatusOK, true},
		{"public HTTPS", "", "https://app.example.com", "app.example.com", http.StatusOK, true},
		{"local HTTP", "false", "", "localhost:8080", http.StatusOK, true},
		{"local IPv6 HTTP", "false", "", "[::1]:8080", http.StatusOK, true},
		{"local mode rejects public host", "false", "http://localhost:8080", "app.example.com", http.StatusBadRequest, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			values := map[string]string{"APP_PUBLIC_URL": tc.publicURL}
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
			request := httptest.NewRequest(http.MethodGet, "http://"+tc.host+"/setup", nil)
			response := httptest.NewRecorder()
			app.Handler.ServeHTTP(response, request)
			if response.Code != tc.status {
				t.Fatalf("status = %d, want %d", response.Code, tc.status)
			}
			if tc.status != http.StatusOK {
				if len(response.Result().Cookies()) != 0 {
					t.Fatal("rejected host received cookies")
				}
				return
			}
			for _, cookie := range response.Result().Cookies() {
				if cookie.Name == "setup_csrf" {
					if cookie.Secure != tc.cookieSecure || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode {
						t.Fatalf("setup cookie = %+v", cookie)
					}
					return
				}
			}
			t.Fatal("missing setup CSRF cookie")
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
