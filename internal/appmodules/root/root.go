package root

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"time"

	"example.com/dynamis-code/apps-template/internal/appmodules/agent"
	"example.com/dynamis-code/apps-template/internal/appmodules/ai"
	aimigrations "example.com/dynamis-code/apps-template/internal/appmodules/ai/migrations"
	"example.com/dynamis-code/apps-template/internal/appmodules/base"
	"example.com/dynamis-code/apps-template/internal/appmodules/catalog"
	catalogclients "example.com/dynamis-code/apps-template/internal/appmodules/catalog/clients"
	catalogclientmigrations "example.com/dynamis-code/apps-template/internal/appmodules/catalog/clients/migrations"
	catalogmigrations "example.com/dynamis-code/apps-template/internal/appmodules/catalog/migrations"
	clientmodule "example.com/dynamis-code/apps-template/internal/appmodules/clients"
	clientmigrations "example.com/dynamis-code/apps-template/internal/appmodules/clients/migrations"
	"example.com/dynamis-code/apps-template/internal/appmodules/core"
	coremigrations "example.com/dynamis-code/apps-template/internal/appmodules/core/migrations"
	"example.com/dynamis-code/apps-template/internal/appmodules/files"
	filemigrations "example.com/dynamis-code/apps-template/internal/appmodules/files/migrations"
	"example.com/dynamis-code/apps-template/internal/appmodules/finance"
	financemigrations "example.com/dynamis-code/apps-template/internal/appmodules/finance/migrations"
	groupsessionmigrations "example.com/dynamis-code/apps-template/internal/appmodules/groupsessions/migrations"
	inventorymigrations "example.com/dynamis-code/apps-template/internal/appmodules/inventory/migrations"
	"example.com/dynamis-code/apps-template/internal/appmodules/rootweb"
	"example.com/dynamis-code/apps-template/internal/appmodules/transactions"
	transactionmigrations "example.com/dynamis-code/apps-template/internal/appmodules/transactions/migrations"
	"example.com/dynamis-code/apps-template/internal/assistant"
	"example.com/dynamis-code/apps-template/internal/assistantrefs"
	"example.com/dynamis-code/apps-template/internal/bootstrap"
	domaincatalog "example.com/dynamis-code/apps-template/internal/catalog"
	domainclients "example.com/dynamis-code/apps-template/internal/clients"
	domainengagement "example.com/dynamis-code/apps-template/internal/engagement"
	domainfiles "example.com/dynamis-code/apps-template/internal/files"
	domainfinance "example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/i18n"
	"example.com/dynamis-code/apps-template/internal/identity"
	identityusecases "example.com/dynamis-code/apps-template/internal/identity/usecases"
	"example.com/dynamis-code/apps-template/internal/inventory"
	domainlistviews "example.com/dynamis-code/apps-template/internal/listviews"
	"example.com/dynamis-code/apps-template/internal/managementinput"
	"example.com/dynamis-code/apps-template/internal/mcpserver"
	"example.com/dynamis-code/apps-template/internal/notifications"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
	"example.com/dynamis-code/apps-template/internal/platform/publiclimits"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/realtime"
	domainscheduling "example.com/dynamis-code/apps-template/internal/scheduling"
	groupcatalog "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
	domainbookings "example.com/dynamis-code/apps-template/internal/scheduling/catalog/clients"
	domaintransactions "example.com/dynamis-code/apps-template/internal/transactions"
	"example.com/dynamis-code/apps-template/internal/uiapi"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/usecases/assistantadapter"
	"example.com/dynamis-code/apps-template/internal/usecases/mcpadapter"
	domainwebhooks "example.com/dynamis-code/apps-template/internal/webhooks"
	domainworkspaceai "example.com/dynamis-code/apps-template/internal/workspaceai"
	"example.com/dynamis-code/apps-template/internal/workspacesettings"
)

type handlerSlot struct{ handler http.Handler }

func (slot *handlerSlot) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	slot.handler.ServeHTTP(writer, request)
}

func Plan(cfg config.RootConfig) bootstrap.Plan {
	slot := &handlerSlot{}
	return bootstrap.Plan{
		Migrations: []database.MigrationSource{
			coremigrations.Migrations(), filemigrations.Migrations(), clientmigrations.Migrations(), catalogmigrations.Migrations(),
			catalogclientmigrations.Migrations(), groupsessionmigrations.Migrations(), transactionmigrations.Migrations(), financemigrations.Migrations(), inventorymigrations.Migrations(), aimigrations.Migrations(),
		},
		Compose:     func(shared *base.Services) error { return compose(shared, slot, cfg) },
		RootHandler: slot,
	}
}

func compose(shared *base.Services, slot *handlerSlot, cfg config.RootConfig) error {
	coreServices, err := core.Compose(shared)
	if err != nil {
		return err
	}
	fileServices, err := files.Compose(shared, cfg.FilesConfig)
	if err != nil {
		return err
	}
	clientServices, err := clientmodule.Compose(shared, coreServices, cfg.ClientsConfig)
	if err != nil {
		return err
	}
	files.AttachEngagement(clientServices.Engagement, fileServices.Files)
	coreServices.Portability.AddSource(coreServices.Scheduling)
	coreServices.Portability.AddSource(fileServices.Files)
	catalogServices, err := catalog.Compose(shared)
	if err != nil {
		return err
	}
	catalog.AttachPortability(catalogServices, coreServices.Portability)
	coreServices.Portability.AddSource(catalogServices.Scheduling)
	coreServices.Portability.AddSource(groupcatalog.GroupExportSource{Service: catalogServices.Scheduling})
	catalogClientScheduling, err := catalogclients.Compose(shared, coreServices, catalogServices, clientServices)
	if err != nil {
		return err
	}
	coreServices.Portability.AddSource(catalogClientScheduling)
	coreServices.Portability.AddSource(clientServices.Intake)
	scheduleList := catalog.NewScheduleListAdapter(catalogServices.Scheduling)
	if catalogClientScheduling != nil {
		scheduleList = catalogclients.NewScheduleListAdapter(catalogClientScheduling)
	}
	if err := catalog.Register(shared, catalogServices, scheduleList); err != nil {
		return fmt.Errorf("compose Catalog HTTP: %w", err)
	}
	transactionServices, err := transactions.Compose(shared)
	if err != nil {
		return err
	}
	coreServices.Portability.AddSource(transactionServices.Transactions)
	clientServices.Clients.SetOnboardingPaymentSource(transactionServices.Transactions)
	financeService := finance.Compose(shared)
	if err := financeService.ConfigureReceivableReminders(shared.Jobs, clientServices.Clients); err != nil {
		return fmt.Errorf("configure receivable reminders: %w", err)
	}
	if err := shared.Jobs.Register(domainfinance.ReceivableReminderJobKind, financeService.ReceivableReminderHandler()); err != nil {
		return fmt.Errorf("register receivable reminder handler: %w", err)
	}
	coreServices.Portability.AddSource(financeService)
	inventoryService := inventory.NewService(shared.DB, shared.Identity)
	coreServices.Portability.AddSource(inventoryService)
	stripeKeys := secretbox.New(shared.Config.Encryption.Keys, shared.Config.Encryption.Primary)
	stripeService := domainfinance.NewStripeService(shared.DB, shared.Identity, &stripeKeys)
	coreServices.Portability.AddSource(stripeService)
	aiServices, err := ai.Compose(shared, cfg.AIConfig)
	if err != nil {
		return fmt.Errorf("compose AI: %w", err)
	}
	useCaseRegistry := usecases.NewRegistry()
	for _, declaration := range identity.PermissionDeclarations() {
		if err := useCaseRegistry.DeclarePermission(declaration); err != nil {
			return fmt.Errorf("declare permission %q: %w", declaration.Permission, err)
		}
	}
	workspaceSettings := workspacesettings.NewService(shared.Identity, clientServices.Engagement, catalogClientScheduling)
	groups := []struct {
		name string
		load func() ([]*usecases.Descriptor, error)
	}{
		{"transaction assistant use cases", transactionServices.Transactions.AssistantUseCases},
		{"currency assistant use cases", coreServices.Currency.AssistantUseCases},
		{"client use cases", clientServices.Clients.UseCases},
		{"reply source use cases", clientServices.ReplySources.UseCases},
		{"engagement use cases", clientServices.Engagement.UseCases},
		{"additional engagement use cases", clientServices.Engagement.AdditionalUseCases},
		{"engagement action use cases", clientServices.Engagement.ActionUseCases},
		{"file use cases", fileServices.Files.UseCases},
		{"catalog use cases", catalogServices.Catalog.UseCases},
		{"scheduling use cases", coreServices.Scheduling.UseCases},
		{"clients catalog scheduling use cases", catalogClientScheduling.UseCases},
		{"workspace AI use cases", aiServices.Settings.UseCases},
		{"workspace AI management use cases", func() ([]*usecases.Descriptor, error) {
			return aiServices.Settings.ManagementUseCases(aiServices.Providers, aiServices.Catalog)
		}},
		{"assistant use cases", aiServices.Assistant.UseCases},
		{"identity use cases", func() ([]*usecases.Descriptor, error) {
			return identityusecases.UseCases(shared.Identity)
		}},
		{"account use cases", func() ([]*usecases.Descriptor, error) {
			return identityusecases.AccountUseCases(shared.Identity)
		}},
		{"invitation token use cases", func() ([]*usecases.Descriptor, error) {
			return identityusecases.InvitationTokenUseCases(shared.Identity)
		}},
		{"workspace email use cases", coreServices.Mailer.UseCases},
		{"intake use cases", clientServices.Intake.UseCases},
		{"list view use cases", func() ([]*usecases.Descriptor, error) {
			return coreServices.ListViews.UseCases(coreServices.ListPreferences, clientServices.Clients)
		}},
		{"webhook use cases", coreServices.Webhooks.UseCases},
		{"workspace settings use cases", workspaceSettings.UseCases},
		{"workspace lifecycle use cases", func() ([]*usecases.Descriptor, error) {
			return managementinput.WorkspaceLifecycleUseCases(shared.Identity)
		}},
		{"managed workspace use cases", func() ([]*usecases.Descriptor, error) {
			return managementinput.ManagedWorkspaceUseCases(shared.Identity)
		}},
		{"managed connection use cases", func() ([]*usecases.Descriptor, error) {
			return managementinput.ManagedConnectionUseCases(coreServices.Mailer)
		}},
		{"portability use cases", coreServices.Portability.UseCases},
		{"notification use cases", func() ([]*usecases.Descriptor, error) {
			return notifications.UseCases(shared.Identity)
		}},
	}
	registered := make(map[string][]*usecases.Descriptor, len(groups))
	for _, group := range groups {
		descriptors, err := group.load()
		if err != nil {
			return fmt.Errorf("register %s: %w", group.name, err)
		}
		registered[group.name] = descriptors
		for _, descriptor := range descriptors {
			if err := useCaseRegistry.Register(descriptor); err != nil {
				return fmt.Errorf("register %s: %w", group.name, err)
			}
		}
	}
	batchGroups := []struct {
		name    string
		parents []*usecases.Descriptor
		load    func([]*usecases.Descriptor) ([]*usecases.Descriptor, error)
	}{
		{"client batch use cases", registered["client use cases"], domainclients.BatchUseCases},
		{"engagement batch use cases", append(append(append([]*usecases.Descriptor(nil), registered["engagement use cases"]...), registered["additional engagement use cases"]...), registered["engagement action use cases"]...), domainengagement.BatchUseCases},
		{"catalog batch use cases", registered["catalog use cases"], domaincatalog.BatchUseCases},
		{"scheduling batch use cases", registered["scheduling use cases"], domainscheduling.BatchUseCases},
		{"bookings batch use cases", registered["clients catalog scheduling use cases"], domainbookings.BatchUseCases},
		{"transaction batch use cases", registered["transaction assistant use cases"], domaintransactions.BatchUseCases},
		{"file batch use cases", registered["file use cases"], domainfiles.BatchUseCases},
		{"identity batch use cases", registered["identity use cases"], identityusecases.BatchUseCases},
		{"management batch use cases", append(append(append([]*usecases.Descriptor(nil), registered["workspace lifecycle use cases"]...), registered["managed workspace use cases"]...), registered["managed connection use cases"]...), managementinput.BatchUseCases},
		{"workspace AI batch use cases", append(append([]*usecases.Descriptor(nil), registered["workspace AI use cases"]...), registered["workspace AI management use cases"]...), domainworkspaceai.BatchUseCases},
		{"webhook batch use cases", registered["webhook use cases"], domainwebhooks.BatchUseCases},
		{"list view batch use cases", registered["list view use cases"], domainlistviews.BatchUseCases},
		{"notification batch use cases", registered["notification use cases"], notifications.BatchUseCases},
	}
	for _, group := range batchGroups {
		descriptors, err := group.load(group.parents)
		if err != nil {
			return fmt.Errorf("register %s: %w", group.name, err)
		}
		for _, descriptor := range descriptors {
			if err := useCaseRegistry.Register(descriptor); err != nil {
				return fmt.Errorf("register %s: %w", group.name, err)
			}
		}
	}
	shared.Identity.SetPermissionCatalog(useCaseRegistry.RoleCatalog())
	exposure, err := usecases.LoadExposureFromEnv(os.LookupEnv)
	if err != nil {
		return fmt.Errorf("load use-case exposure: %w", err)
	}
	idempotencyStore, err := usecases.NewSQLIdempotencyStore(shared.DB, shared.Config.Database.Driver, nil)
	if err != nil {
		return fmt.Errorf("compose use-case idempotency store: %w", err)
	}
	auditSink, err := usecases.NewSQLAuditSink(shared.DB, shared.Config.Database.Driver, nil)
	if err != nil {
		return fmt.Errorf("compose use-case audit sink: %w", err)
	}
	useCaseKernel, err := usecases.NewKernel(useCaseRegistry, shared.Identity,
		usecases.WithExposure(exposure),
		usecases.WithIdempotencyStore(idempotencyStore, 24*time.Hour),
		usecases.WithAuditSink(auditSink),
	)
	if err != nil {
		return fmt.Errorf("compose use-case kernel: %w", err)
	}
	if capture, ok := shared.Context.Value(composedUseCaseCaptureKey{}).(*composedUseCaseCapture); ok {
		capture.Registry = useCaseRegistry
		capture.Exposure = exposure
	}
	assistantToolsAdapter, err := assistantadapter.New(useCaseRegistry, useCaseKernel, exposure)
	if err != nil {
		return fmt.Errorf("compose assistant use-case adapter: %w", err)
	}
	aiServices.Assistant.RegisterTools(assistantToolsAdapter.Tools()...)
	if err := mountUseCaseAPIRoutes(shared, useCaseRegistry, useCaseKernel, exposure); err != nil {
		return err
	}
	mcpUseCaseAdapter, err := mcpadapter.New(useCaseRegistry, useCaseKernel, exposure, nil)
	if err != nil {
		return fmt.Errorf("compose MCP use-case adapter: %w", err)
	}
	aiServices.Settings.SetUnrestrictedCatalog(aiServices.Assistant.RegisteredTools)
	aiServices.Settings.SetUnrestrictedCatalogFixture(unrestrictedActivationFixture())
	referenceResolver := assistantrefs.NewResolver()
	clientServices.Clients.RegisterAssistantReferences(referenceResolver)
	clientServices.Engagement.RegisterAssistantReferences(referenceResolver)
	fileServices.Files.RegisterAssistantReferences(referenceResolver)
	transactionServices.Transactions.RegisterAssistantReferences(referenceResolver)
	aiServices.Assistant.SetReferenceResolver(assistant.NewReferenceResolver(referenceResolver))
	agentServices, err := agent.Compose(shared, coreServices, cfg.AgentConfig)
	if err != nil {
		return err
	}
	if err := agent.ComposeClients(agentServices, clientServices.Clients); err != nil {
		return err
	}
	if err := agent.ComposeTransactions(agentServices, transactionServices.Transactions); err != nil {
		return err
	}
	if err := agent.AddMCPOptions(agentServices, mcpserver.WithUseCases(mcpUseCaseAdapter)); err != nil {
		return err
	}
	if err := agent.Register(shared, agentServices); err != nil {
		return err
	}
	streams := realtime.New(shared.Identity, cfg.HTTP)
	handler, err := rootweb.Handler(shared, cfg, coreServices, fileServices, clientServices, streams)
	if err != nil {
		return fmt.Errorf("compose root web: %w", err)
	}
	resetCatalog, err := i18n.New()
	if err != nil {
		return fmt.Errorf("compose password-reset catalog: %w", err)
	}
	mcpOAuthResource := ""
	if cfg.MCP.OAuthBuiltIn {
		mcpOAuthResource = cfg.MCP.OAuthResourceURL
	}
	mux := http.NewServeMux()
	if os.Getenv("STRIPE_INTAKE_ENABLED") == "1" {
		stripeUI := uiapi.NewWithEngagement(shared.Identity, clientServices.Engagement, cfg.PrivateUIServiceCredential, cfg.PublicURL, uiapi.WithStripe(stripeService), uiapi.WithReceivables(financeService), uiapi.WithSettingsRoutes(uiapi.FinanceSettingsRoutes), uiapi.WithLogger(shared.Logger))
		for _, pattern := range []string{
			"GET /_internal/ui/v1/workspaces/{workspaceId}/finance/provider-collections/{collectionId}/review",
			"GET /_internal/ui/v1/workspaces/{workspaceId}/stripe",
			"POST /_internal/ui/v1/workspaces/{workspaceId}/stripe",
			"POST /_internal/ui/v1/workspaces/{workspaceId}/stripe/disconnect",
			"POST /_internal/ui/v1/workspaces/{workspaceId}/stripe/reviews/{reviewId}/reconcile",
			"POST /_internal/ui/v1/workspaces/{workspaceId}/stripe/reviews/{reviewId}/match",
			"POST /_internal/ui/v1/workspaces/{workspaceId}/stripe/review-evidence",
		} {
			mux.Handle(pattern, stripeUI)
		}
		mux.Handle("POST /webhooks/stripe/{endpointToken}", stripeWebhook(stripeService))
	}
	mux.Handle("/_internal/ui/v1/", uiapi.NewWithEngagement(shared.Identity, clientServices.Engagement, cfg.PrivateUIServiceCredential, cfg.PublicURL, uiapi.WithLogger(shared.Logger), uiapi.WithSettingsRoutes(uiapi.ClientsSettingsRoutes, uiapi.GroupSessionsSettingsRoutes, uiapi.TransactionsSettingsRoutes, uiapi.FinanceSettingsRoutes, uiapi.FilesSettingsRoutes, uiapi.AISettingsRoutes, uiapi.ClientsCatalogSettingsRoutes), uiapi.WithGroupScheduling(catalogServices.Scheduling), uiapi.WithFollowUps(catalogClientScheduling), uiapi.WithExpectedExpenses(financeService), uiapi.WithUseCaseExposure(func(id string) bool {
		descriptor, ok := useCaseRegistry.Get(id)
		return ok && exposure.Allows(useCaseRegistry, descriptor, usecases.SurfacePrivateUI)
	}), uiapi.WithRealtime(streams.Notifications, streams.Clients(clientServices.Clients)), uiapi.WithPublicLimits(publiclimits.New(shared.DB, shared.Config.Database.Driver)), uiapi.WithSetupToken(cfg.Bootstrap.SetupToken), uiapi.WithOIDC(shared.OIDC), uiapi.WithPasswordResetDelivery(shared.Mailer, resetCatalog, cfg.PublicURL), uiapi.WithPresetInvitationDelivery(shared.Mailer, resetCatalog, cfg.PublicURL, appmail.Enabled(shared.Mailer)), uiapi.WithIntake(clientServices.Intake), uiapi.WithMCPOAuth(mcpOAuthResource), uiapi.WithFiles(fileServices.Files), uiapi.WithManagedConnections(coreServices.Mailer), uiapi.WithInvitationDelivery(shared.Mailer, resetCatalog, cfg.PublicURL), uiapi.WithWebhooks(coreServices.Webhooks), uiapi.WithReminderAuthority(catalogClientScheduling), uiapi.WithProvisioningPublicURL(cfg.PublicURL), uiapi.WithWorkspaceExport(coreServices.Portability), uiapi.WithWorkspaceEmail(coreServices.Mailer), uiapi.WithAI(aiServices.Settings), uiapi.WithAIManagement(aiServices.Catalog, aiServices.Providers), uiapi.WithAssistant(aiServices.Assistant, cfg.AIConfig.WorkerServiceCredential), uiapi.WithPaymentMethods(transactionServices.Transactions), uiapi.WithTransactionSettings(transactionServices.Transactions), uiapi.WithExpenseCategories(transactionServices.Transactions), uiapi.WithCatalog(catalogServices.Catalog, coreServices.Currency), uiapi.WithInventory(inventoryService), uiapi.WithTransactions(transactionServices.Transactions, clientServices.Clients), uiapi.WithFinanceAccounts(financeService), uiapi.WithFinancePosition(financeService), uiapi.WithSuppliers(financeService), uiapi.WithReceivables(financeService), uiapi.WithPayables(financeService), uiapi.WithDebts(financeService), uiapi.WithCurrencySettings(coreServices.Currency), uiapi.WithNewClient(clientServices.Clients), uiapi.WithClientsList(clientServices.Clients), uiapi.WithClientDetail(clientServices.Clients), uiapi.WithScheduling(coreServices.Scheduling, catalogServices.Scheduling, catalogClientScheduling, catalogServices.Catalog), uiapi.WithClientFields(clientServices.Clients), uiapi.WithNewEngagement(clientServices.Engagement, clientServices.Clients), uiapi.WithEngagementsList(clientServices.Engagement), uiapi.WithEngagementDetail(clientServices.Engagement, clientServices.Clients, fileServices.Files), uiapi.WithListViews(coreServices.ListViews, coreServices.ListPreferences), uiapi.WithRoleDetail(shared.Identity)))
	if err := mountUseCasePrivateUIRoutes(shared, cfg, useCaseRegistry, useCaseKernel, exposure, mux); err != nil {
		return err
	}
	mux.Handle("/", handler)
	slot.handler = mux
	return shared.RegisterWorker(workspaceLifecycleWorker(shared, fileServices.Files))
}
func workspaceLifecycleWorker(shared *base.Services, fileService interface {
	CleanupExpiredWorkspaces(context.Context) error
}) base.Worker {
	return func(ctx context.Context) {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			for _, task := range []struct {
				name string
				run  func(context.Context) error
			}{
				{"process scheduled workspace deletions", shared.Identity.ProcessScheduledWorkspaceDeletions},
				{"warn expiring workspace recoveries", shared.Identity.WarnExpiringWorkspaceRecoveries},
				{"begin expired workspace cleanup", shared.Identity.BeginExpiredWorkspaceCleanup},
				{"clean deleted workspaces", fileService.CleanupExpiredWorkspaces},
				{"finalize expired workspace cleanup", shared.Identity.FinalizeExpiredWorkspaceCleanup},
			} {
				if ctx.Err() != nil {
					return
				}
				if err := task.run(ctx); err != nil && ctx.Err() == nil {
					shared.Logger.ErrorContext(ctx, task.name, "error", err)
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}
}
