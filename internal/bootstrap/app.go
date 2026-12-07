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
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/engagement"
	appfiles "example.com/dynamis-code/apps-template/internal/files"
	"example.com/dynamis-code/apps-template/internal/httpapi"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/intake"
	"example.com/dynamis-code/apps-template/internal/jobs"
	"example.com/dynamis-code/apps-template/internal/listprefs"
	"example.com/dynamis-code/apps-template/internal/listviews"
	"example.com/dynamis-code/apps-template/internal/notifications"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/platform/telemetry"
	"example.com/dynamis-code/apps-template/internal/portability"
	"example.com/dynamis-code/apps-template/internal/scheduling"
	"example.com/dynamis-code/apps-template/internal/transactions"
	"example.com/dynamis-code/apps-template/internal/web"
	"example.com/dynamis-code/apps-template/internal/webhooks"
	"example.com/dynamis-code/apps-template/internal/workspaceemail"
)

type App struct {
	DB                           *sql.DB
	Identity                     *identity.Service
	OIDC                         *identity.OIDCRegistry
	Portability                  *portability.Service
	Webhooks                     *webhooks.Service
	Files                        *appfiles.Service
	Jobs                         *jobs.Queue
	Handler                      http.Handler
	Telemetry                    *telemetry.Provider
	stopManagedInvitationCleanup func()
	stopFileCleanup              func()
	stopWorkspaceLifecycle       func()
}

func New(ctx context.Context, cfg config.Config) (*App, error) {
	telemetryProvider, err := telemetry.New(ctx, cfg.Telemetry)
	if err != nil {
		return nil, fmt.Errorf("initialize telemetry: %w", err)
	}
	db, err := database.Open(ctx, cfg.Database)
	if err != nil {
		telemetryProvider.Shutdown(context.Background())
		return nil, fmt.Errorf("open database: %w", err)
	}

	if err := database.Migrate(ctx, db, cfg.Database.Driver); err != nil {
		db.Close()
		telemetryProvider.Shutdown(context.Background())
		return nil, fmt.Errorf("migrate database: %w", err)
	}
	identityService, err := identity.NewServiceWithMFA(db, cfg.Database.Driver, identity.MFAConfig{
		Enabled: cfg.MFA.Enabled, EncryptionKey: cfg.MFA.EncryptionKey,
		RelyingPartyID: cfg.MFA.RelyingPartyID, Origins: cfg.MFA.Origins,
		DisplayName: cfg.MFA.DisplayName, RequireForAdmins: cfg.MFA.RequireForAdmins,
	})
	if err != nil {
		db.Close()
		telemetryProvider.Shutdown(context.Background())
		return nil, fmt.Errorf("initialize identity: %w", err)
	}
	bootstrapped, err := identityService.IsBootstrapped(ctx)
	if err != nil {
		db.Close()
		telemetryProvider.Shutdown(context.Background())
		return nil, fmt.Errorf("check bootstrap state: %w", err)
	}
	adminConfigured := cfg.Bootstrap.AdminEmail != "" ||
		cfg.Bootstrap.AdminWorkspace != "" || cfg.Bootstrap.AdminPassword != ""
	if !bootstrapped && adminConfigured && (cfg.Bootstrap.AdminEmail == "" ||
		cfg.Bootstrap.AdminWorkspace == "" || cfg.Bootstrap.AdminPassword == "") {
		db.Close()
		telemetryProvider.Shutdown(context.Background())
		return nil, fmt.Errorf(
			"BOOTSTRAP_ADMIN_EMAIL, BOOTSTRAP_ADMIN_WORKSPACE, and BOOTSTRAP_ADMIN_PASSWORD must be set together",
		)
	}
	if !bootstrapped && cfg.Bootstrap.AdminEmail != "" {
		if _, err := identityService.BootstrapFirstOwner(ctx, identity.BootstrapInput{
			Email: cfg.Bootstrap.AdminEmail, Password: cfg.Bootstrap.AdminPassword,
			WorkspaceName: cfg.Bootstrap.AdminWorkspace, WorkspaceLocale: cfg.Bootstrap.AdminWorkspaceLocale,
		}, identity.AuditContext{}); err != nil {
			db.Close()
			telemetryProvider.Shutdown(context.Background())
			return nil, fmt.Errorf("bootstrap first owner: %w", err)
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
		slog.Info(
			"browser setup enabled without a token; first visitor may claim initial administrator",
			"path", "/setup",
		)
	}
	oidcRegistry, err := identity.NewOIDCRegistry(ctx, cfg.OIDC)
	if err != nil {
		db.Close()
		telemetryProvider.Shutdown(context.Background())
		return nil, fmt.Errorf("initialize OIDC: %w", err)
	}
	jobQueue := jobs.NewQueue(db, cfg.Database.Driver, slog.Default())
	webhookService := webhooks.NewService(
		db, cfg.Database.Driver, identityService, secretbox.New(cfg.Encryption.Keys, cfg.Encryption.Primary), jobQueue,
	)
	storageConfig := cfg.Storage
	if storageConfig.Driver == config.StorageLocal {
		storageConfig.S3Prefix = ""
	}
	objectStore, err := appfiles.NewStore(ctx, storageConfig, slog.Default())
	if err != nil {
		db.Close()
		telemetryProvider.Shutdown(context.Background())
		return nil, fmt.Errorf("initialize file storage: %w", err)
	}
	fileService := appfiles.NewService(
		db, cfg.Database.Driver, identityService, objectStore,
		storageConfig.MaxObjectBytes, storageConfig.MaxWorkspaceBytes,
		storageConfig.SignedURLTTL, storageConfig.S3Prefix,
	)
	if err := jobQueue.Register(webhooks.JobKind, webhookService.HandleJob); err != nil {
		db.Close()
		telemetryProvider.Shutdown(context.Background())
		return nil, fmt.Errorf("register webhook job handler: %w", err)
	}
	if err := jobQueue.RegisterExhausted(webhooks.JobKind, webhookService.HandleExhaustedJob); err != nil {
		db.Close()
		telemetryProvider.Shutdown(context.Background())
		return nil, fmt.Errorf("register exhausted webhook job handler: %w", err)
	}
	clientService := clients.NewService(db, cfg.Database.Driver, identityService, cfg.Data.ClientFieldsMaxPerWorkspace, webhookService)
	engagementService := engagement.NewService(db, cfg.Database.Driver, identityService)
	intakeService := intake.NewService(db, cfg.Database.Driver, identityService, clientService)
	intakeService.ConfigureEncryption(secretbox.New(cfg.Encryption.Keys, cfg.Encryption.Primary))
	intakeService.ConfigureNotifications(jobQueue, cfg.PublicURL)
	portabilityService := portability.NewService(
		db, cfg.Database.Driver, identityService,
		cfg.Data.ExportMaxRecords, cfg.Data.ExportMaxBytes,
		clientService,
	)
	instanceMailer, err := appmail.NewSender(cfg.Mail, cfg.Cloudflare)
	if err != nil {
		db.Close()
		telemetryProvider.Shutdown(context.Background())
		return nil, fmt.Errorf("initialize invitation mail: %w", err)
	}
	// Routes invitations through each workspace's SMTP and account email through the instance sender.
	mailer := workspaceemail.NewService(
		db, cfg.Database.Driver, identityService,
		secretbox.New(cfg.Encryption.Keys, cfg.Encryption.Primary), instanceMailer, slog.Default(),
	)
	if err := jobQueue.Register(jobs.EmailJobKind, jobs.EmailHandler(jobQueue, mailer, identityService)); err != nil {
		db.Close()
		telemetryProvider.Shutdown(context.Background())
		return nil, fmt.Errorf("register email job handler: %w", err)
	}
	schedulingService := scheduling.NewService(db, identityService)
	clientService.SetEmailChangeHook(schedulingService.RefreshClientRemindersTx)
	if err := schedulingService.ReconcileReminders(ctx); err != nil {
		db.Close()
		telemetryProvider.Shutdown(context.Background())
		return nil, fmt.Errorf("reconcile booking reminders: %w", err)
	}
	if err := jobQueue.Register(notifications.BookingReminderKind, schedulingService.ReminderHandler(mailer)); err != nil {
		db.Close()
		telemetryProvider.Shutdown(context.Background())
		return nil, fmt.Errorf("register booking reminder handler: %w", err)
	}
	catalogService := catalog.NewService(db, identityService, scheduling.CatalogEntryInUse)
	transactionsService := transactions.NewService(db, identityService)
	handler, err := httpapi.NewHandlerWithCatalogAndEngagement(
		db, identityService, portabilityService, oidcRegistry, cfg.HTTP, slog.Default(),
		webhookService, fileService, cfg.PublicURL, mailer, catalogService, engagementService, intakeService, clientService,
	)
	if err != nil {
		db.Close()
		telemetryProvider.Shutdown(context.Background())
		return nil, fmt.Errorf("initialize HTTP handler: %w", err)
	}
	webHandler, err := web.NewHandlerWithServicesAndFilesAndSharing(
		identityService, portabilityService, oidcRegistry, cfg.HTTP,
		fileService, cfg.Bootstrap.SetupToken, cfg.PublicURL, mailer, webhookService,
	)
	if err != nil {
		db.Close()
		telemetryProvider.Shutdown(context.Background())
		return nil, fmt.Errorf("initialize web handler: %w", err)
	}
	webHandler.SetCurrencyService(currency.NewService(db, identityService))
	webHandler.EnableCatalog(catalogService)
	webHandler.EnableTransactions(transactionsService)
	webHandler.EnableScheduling(schedulingService)
	webHandler.SetWorkspaceMode(cfg.WorkspaceMode)
	listPreferences := listprefs.NewService(db, cfg.Database.Driver, identityService)
	webHandler.EnableListPreferences(listPreferences)
	webHandler.EnableClients(clientService, listPreferences)
	webHandler.EnableEngagement(engagementService)
	webHandler.EnableIntake(intakeService)
	webHandler.EnableFilesPreferences(listPreferences)
	webHandler.EnableListViews(listviews.NewService(db, cfg.Database.Driver, identityService))
	jobQueue.Start(ctx)
	mux := http.NewServeMux()
	mux.Handle("/api/", handler)
	mux.Handle("/health/", handler)
	registerAgent(mux, identityService, clientService, transactionsService, mailer, cfg)
	if cfg.MCP.OAuthBuiltIn {
		webHandler.EnableMCPOAuth(cfg.MCP.OAuthResourceURL)
	}
	mux.Handle("/", httpapi.Wrap(webHandler.Routes(), cfg.HTTP, slog.Default()))
	stopCleanup := startManagedInvitationCleanup(ctx, identityService)
	stopFiles := startFileCleanup(ctx, fileService)
	stopLifecycle := startWorkspaceLifecycle(ctx, identityService.ProcessScheduledWorkspaceDeletions, identityService.WarnExpiringWorkspaceRecoveries, identityService.BeginExpiredWorkspaceCleanup, fileService.CleanupExpiredWorkspaces, identityService.FinalizeExpiredWorkspaceCleanup, time.Minute)

	return &App{
		DB: db, Identity: identityService, OIDC: oidcRegistry,
		Portability: portabilityService, Webhooks: webhookService,
		Files: fileService, Jobs: jobQueue,
		stopManagedInvitationCleanup: stopCleanup,
		stopFileCleanup:              stopFiles,
		stopWorkspaceLifecycle:       stopLifecycle,
		Handler:                      telemetry.HTTPHandler(localHTTPOnly(httpapi.LimitPublicIntake(mux, cfg.HTTP.RequestsPerMinute), cfg.HTTP.Secure)), Telemetry: telemetryProvider,
	}, nil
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

func Run(ctx context.Context, cfg config.Config) error {
	app, err := New(ctx, cfg)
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
		shutdownCtx, cancel := context.WithTimeout(
			context.Background(), cfg.HTTP.ShutdownTimeout,
		)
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
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if a.stopManagedInvitationCleanup != nil {
		a.stopManagedInvitationCleanup()
	}
	if a.stopFileCleanup != nil {
		a.stopFileCleanup()
	}
	if a.stopWorkspaceLifecycle != nil {
		a.stopWorkspaceLifecycle()
	}
	if a.Jobs != nil {
		a.Jobs.Close()
	}
	var drainErr error
	if a.DB.Stats().MaxOpenConnections == 1 {
		// Canceled SQL transactions can release connections after their workers exit.
		conn, err := a.DB.Conn(ctx)
		if err != nil {
			drainErr = err
		} else {
			drainErr = conn.Close()
		}
	}
	return errors.Join(drainErr, a.DB.Close(), a.Telemetry.Shutdown(ctx))
}
