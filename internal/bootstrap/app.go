package bootstrap

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"example.com/dynamis-code/apps-template/internal/appmodules/base"
	"example.com/dynamis-code/apps-template/internal/httpapi"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/jobs"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
	"example.com/dynamis-code/apps-template/internal/platform/telemetry"
)

type Plan struct {
	Migrations  []database.MigrationSource
	Compose     func(*base.Services) error
	RootHandler http.Handler
}

type App struct {
	DB        *sql.DB
	Identity  *identity.Service
	OIDC      *identity.OIDCRegistry
	Jobs      *jobs.Queue
	Handler   http.Handler
	Telemetry *telemetry.Provider

	cancel   context.CancelFunc
	workers  sync.WaitGroup
	cleanups []base.Cleanup
}

func New(ctx context.Context, cfg config.Config, plan Plan) (*App, error) {
	if ctx == nil {
		return nil, errors.New("bootstrap: nil context")
	}
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("bootstrap: context canceled: %w", err)
	}
	telemetryProvider, err := telemetry.New(ctx, cfg.Telemetry)
	if err != nil {
		return nil, fmt.Errorf("initialize telemetry: %w", err)
	}
	shutdownTelemetry := func() { _ = telemetryProvider.Shutdown(context.Background()) }
	db, err := database.Open(ctx, cfg.Database)
	if err != nil {
		shutdownTelemetry()
		return nil, fmt.Errorf("open database: %w", err)
	}
	fail := func(err error) (*App, error) {
		_ = db.Close()
		shutdownTelemetry()
		return nil, err
	}
	if err := database.MigrateFrom(ctx, db, cfg.Database.Driver, plan.Migrations...); err != nil {
		return fail(fmt.Errorf("migrate database: %w", err))
	}
	identityService, err := identity.NewServiceWithMFA(db, cfg.Database.Driver, identity.MFAConfig{
		Enabled: cfg.MFA.Enabled, EncryptionKey: cfg.MFA.EncryptionKey,
		RelyingPartyID: cfg.MFA.RelyingPartyID, Origins: cfg.MFA.Origins,
		DisplayName: cfg.MFA.DisplayName, RequireForAdmins: cfg.MFA.RequireForAdmins,
	})
	if err != nil {
		return fail(fmt.Errorf("initialize identity: %w", err))
	}
	bootstrapped, err := identityService.IsBootstrapped(ctx)
	if err != nil {
		return fail(fmt.Errorf("check bootstrap state: %w", err))
	}
	adminConfigured := cfg.Bootstrap.AdminEmail != "" || cfg.Bootstrap.AdminWorkspace != "" || cfg.Bootstrap.AdminPassword != ""
	if !bootstrapped && adminConfigured && (cfg.Bootstrap.AdminEmail == "" || cfg.Bootstrap.AdminWorkspace == "" || cfg.Bootstrap.AdminPassword == "") {
		return fail(fmt.Errorf("BOOTSTRAP_ADMIN_EMAIL, BOOTSTRAP_ADMIN_WORKSPACE, and BOOTSTRAP_ADMIN_PASSWORD must be set together"))
	}
	if !bootstrapped && cfg.Bootstrap.AdminEmail != "" {
		if _, err := identityService.BootstrapFirstOwner(ctx, identity.BootstrapInput{
			Email: cfg.Bootstrap.AdminEmail, Password: cfg.Bootstrap.AdminPassword,
			WorkspaceName: cfg.Bootstrap.AdminWorkspace, WorkspaceLocale: cfg.Bootstrap.AdminWorkspaceLocale,
		}, identity.AuditContext{}); err != nil {
			return fail(fmt.Errorf("bootstrap first owner: %w", err))
		}
	}
	switch {
	case bootstrapped:
		slog.Info("bootstrap already complete; browser setup disabled")
	case cfg.Bootstrap.AdminEmail != "":
		slog.Info("environment bootstrap completed; browser setup disabled")
	case cfg.Bootstrap.SetupToken != "":
		slog.Info("remote browser setup enabled", "path", "/setup")
	default:
		slog.Info("browser setup enabled without a token; first visitor may claim initial administrator", "path", "/setup")
	}
	oidcRegistry, err := identity.NewOIDCRegistry(ctx, cfg.OIDC)
	if err != nil {
		return fail(fmt.Errorf("initialize OIDC: %w", err))
	}
	jobQueue := jobs.NewQueue(db, cfg.Database.Driver, slog.Default())
	mailer, err := appmail.NewSender(cfg.Mail, cfg.Cloudflare)
	if err != nil {
		return fail(fmt.Errorf("initialize invitation mail: %w", err))
	}
	if cfg.Storage.Driver == config.StorageLocal {
		cfg.Storage.S3Prefix = ""
	}
	shared := base.NewServices(db, slog.Default(), cfg, identityService, oidcRegistry, jobQueue, mailer)
	shared.Context = ctx
	if err := ctx.Err(); err != nil {
		return fail(fmt.Errorf("compose application: %w", err))
	}
	if plan.Compose != nil {
		if err := plan.Compose(shared); err != nil {
			return fail(fmt.Errorf("compose application: %w", err))
		}
	}
	if plan.RootHandler != nil {
		if err := shared.Router.Handle("/", plan.RootHandler); err != nil {
			return fail(fmt.Errorf("register root handler: %w", err))
		}
	}
	handler := shared.Router.Handler()
	appCtx, cancel := context.WithCancel(ctx)
	app := &App{
		DB: db, Identity: identityService, OIDC: oidcRegistry, Jobs: jobQueue,
		Handler:   telemetry.HTTPHandler(localHTTPOnly(httpapi.LimitPublicIntake(handler, cfg.HTTP.RequestsPerMinute), cfg.HTTP.Secure)),
		Telemetry: telemetryProvider, cancel: cancel, cleanups: shared.Cleanups(),
	}
	jobQueue.Start(appCtx)
	for _, worker := range shared.Workers() {
		app.workers.Add(1)
		go func(worker base.Worker) {
			defer app.workers.Done()
			worker(appCtx)
		}(worker)
	}
	return app, nil
}

func localHTTPOnly(next http.Handler, secure bool) http.Handler {
	if secure {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if parsed, _, err := net.SplitHostPort(host); err == nil {
			host = parsed
		} else {
			host = strings.TrimPrefix(strings.TrimSuffix(host, "]"), "[")
		}
		ip := net.ParseIP(host)
		if !strings.EqualFold(host, "localhost") && (ip == nil || !ip.IsLoopback()) {
			http.Error(w, "local HTTP requires a loopback host", http.StatusBadRequest)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func Run(ctx context.Context, cfg config.Config, plan Plan) error {
	app, err := New(ctx, cfg, plan)
	if err != nil {
		return err
	}
	defer app.Close()
	server := httpapi.NewServer(cfg.HTTP, app.Handler)
	listener, err := net.Listen("tcp", cfg.HTTP.Address)
	if err != nil {
		return fmt.Errorf("listen HTTP: %w", err)
	}
	slog.Info("HTTP server listening", "address", listener.Addr().String())
	serveDone := make(chan error, 1)
	go func() { serveDone <- server.Serve(listener) }()
	select {
	case err := <-serveDone:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("serve HTTP: %w", err)
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.HTTP.ShutdownTimeout)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutdown HTTP: %w", err)
		}
		err := <-serveDone
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("serve HTTP: %w", err)
		}
		return nil
	}
}

func (a *App) Close() error {
	if a.cancel != nil {
		a.cancel()
	}
	if a.Jobs != nil {
		a.Jobs.Close()
	}
	a.workers.Wait()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var drainErr error
	if a.DB.Stats().MaxOpenConnections == 1 {
		conn, err := a.DB.Conn(ctx)
		if err != nil {
			drainErr = err
		} else {
			drainErr = conn.Close()
		}
	}
	for i := len(a.cleanups) - 1; i >= 0; i-- {
		a.cleanups[i]()
	}
	return errors.Join(drainErr, a.DB.Close(), a.Telemetry.Shutdown(ctx))
}
