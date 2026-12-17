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
	"example.com/dynamis-code/apps-template/internal/appmodules/rootweb"
	"example.com/dynamis-code/apps-template/internal/appmodules/transactions"
	transactionmigrations "example.com/dynamis-code/apps-template/internal/appmodules/transactions/migrations"
	"example.com/dynamis-code/apps-template/internal/assistant"
	"example.com/dynamis-code/apps-template/internal/assistantrefs"
	"example.com/dynamis-code/apps-template/internal/bootstrap"
	"example.com/dynamis-code/apps-template/internal/i18n"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/mcpserver"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
	"example.com/dynamis-code/apps-template/internal/realtime"
	"example.com/dynamis-code/apps-template/internal/uiapi"
	"example.com/dynamis-code/apps-template/internal/usecases"
	"example.com/dynamis-code/apps-template/internal/usecases/assistantadapter"
	"example.com/dynamis-code/apps-template/internal/usecases/mcpadapter"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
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
			catalogclientmigrations.Migrations(), transactionmigrations.Migrations(), aimigrations.Migrations(),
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
	catalogServices, err := catalog.Compose(shared)
	if err != nil {
		return err
	}
	catalogClientScheduling, err := catalogclients.Compose(shared, coreServices, catalogServices, clientServices)
	if err != nil {
		return err
	}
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
	aiServices, err := ai.Compose(shared, cfg.AIConfig)
	if err != nil {
		return fmt.Errorf("compose AI: %w", err)
	}
	useCaseRegistry := usecases.NewRegistry()
	transactionAssistantUseCases, err := transactionServices.Transactions.AssistantUseCases()
	if err != nil {
		return fmt.Errorf("register transaction assistant use cases: %w", err)
	}
	for _, descriptor := range transactionAssistantUseCases {
		if err := useCaseRegistry.Register(descriptor); err != nil {
			return err
		}
	}
	registerAssistantTools := func(tools ...workspacetools.Tool) error {
		for _, tool := range tools {
			descriptor, err := assistantadapter.FromWorkspaceTool(tool)
			if err != nil {
				return fmt.Errorf("register assistant tool %q: %w", tool.Name, err)
			}
			if err := useCaseRegistry.Register(descriptor); err != nil {
				return err
			}
		}
		return nil
	}
	for _, group := range [][]workspacetools.Tool{
		clientServices.Clients.AssistantTools(),
		clientServices.Engagement.AssistantTools(),
		fileServices.Files.AssistantTools(),
		transactionServices.Transactions.AssistantTools(),
	} {
		if err := registerAssistantTools(group...); err != nil {
			return err
		}
	}
	fileUseCases, err := fileServices.Files.UseCases()
	if err != nil {
		return fmt.Errorf("register file use cases: %w", err)
	}
	for _, descriptor := range fileUseCases {
		if err := useCaseRegistry.Register(descriptor); err != nil {
			return err
		}
	}
	bulkUseCases, err := clientServices.Clients.BulkUseCases()
	if err != nil {
		return fmt.Errorf("register client bulk use cases: %w", err)
	}
	for _, descriptor := range bulkUseCases {
		if err := useCaseRegistry.Register(descriptor); err != nil {
			return err
		}
	}
	clientAssistantUseCases, err := clientServices.Clients.AssistantUseCases()
	if err != nil {
		return fmt.Errorf("register client assistant use cases: %w", err)
	}
	for _, descriptor := range clientAssistantUseCases {
		if err := useCaseRegistry.Register(descriptor); err != nil {
			return err
		}
	}
	engagementUseCases, err := clientServices.Engagement.UseCases()
	if err != nil {
		return fmt.Errorf("register engagement use cases: %w", err)
	}
	for _, descriptor := range engagementUseCases {
		if err := useCaseRegistry.Register(descriptor); err != nil {
			return err
		}
	}
	engagementAdditionalUseCases, err := clientServices.Engagement.AdditionalUseCases()
	if err != nil {
		return fmt.Errorf("register additional engagement use cases: %w", err)
	}
	for _, descriptor := range engagementAdditionalUseCases {
		if err := useCaseRegistry.Register(descriptor); err != nil {
			return err
		}
	}
	engagementActionUseCases, err := clientServices.Engagement.ActionUseCases()
	if err != nil {
		return fmt.Errorf("register engagement action use cases: %w", err)
	}
	for _, descriptor := range engagementActionUseCases {
		if err := useCaseRegistry.Register(descriptor); err != nil {
			return err
		}
	}
	for _, descriptor := range useCaseRegistry.All() {
		for _, permission := range descriptor.Permissions {
			if !identity.KnownPermission(permission) {
				return fmt.Errorf("use case %q declares unknown permission %q", descriptor.ID, permission)
			}
		}
	}
	exposure, err := usecases.LoadExposureFromEnv(os.LookupEnv)
	if err != nil {
		return fmt.Errorf("load use-case exposure: %w", err)
	}
	useCaseKernel, err := usecases.NewKernel(useCaseRegistry, shared.Identity, usecases.WithExposure(exposure))
	if err != nil {
		return fmt.Errorf("compose use-case kernel: %w", err)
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
	mux.Handle("/_internal/ui/v1/", uiapi.NewWithEngagement(shared.Identity, clientServices.Engagement, cfg.PrivateUIServiceCredential, cfg.PublicURL, uiapi.WithRealtime(streams.Notifications, streams.Clients(clientServices.Clients)), uiapi.WithSetupToken(cfg.Bootstrap.SetupToken), uiapi.WithOIDC(shared.OIDC), uiapi.WithPasswordResetDelivery(shared.Mailer, resetCatalog, cfg.PublicURL), uiapi.WithPresetInvitationDelivery(shared.Mailer, resetCatalog, cfg.PublicURL, appmail.Enabled(shared.Mailer)), uiapi.WithIntake(clientServices.Intake), uiapi.WithMCPOAuth(mcpOAuthResource), uiapi.WithFiles(fileServices.Files), uiapi.WithManagedConnections(coreServices.Mailer), uiapi.WithInvitationDelivery(shared.Mailer, resetCatalog, cfg.PublicURL), uiapi.WithWebhooks(coreServices.Webhooks), uiapi.WithReminderAuthority(catalogClientScheduling), uiapi.WithProvisioningPublicURL(cfg.PublicURL), uiapi.WithWorkspaceExport(coreServices.Portability), uiapi.WithWorkspaceEmail(coreServices.Mailer), uiapi.WithAI(aiServices.Settings), uiapi.WithAIManagement(aiServices.Catalog, aiServices.Providers), uiapi.WithAssistant(aiServices.Assistant, cfg.AIConfig.WorkerServiceCredential), uiapi.WithPaymentMethods(transactionServices.Transactions), uiapi.WithTransactionSettings(transactionServices.Transactions), uiapi.WithExpenseCategories(transactionServices.Transactions), uiapi.WithCatalog(catalogServices.Catalog, coreServices.Currency), uiapi.WithTransactions(transactionServices.Transactions, clientServices.Clients), uiapi.WithCurrencySettings(coreServices.Currency), uiapi.WithNewClient(clientServices.Clients), uiapi.WithClientsList(clientServices.Clients), uiapi.WithClientDetail(clientServices.Clients), uiapi.WithScheduling(coreServices.Scheduling, catalogServices.Scheduling, catalogClientScheduling, catalogServices.Catalog), uiapi.WithClientFields(clientServices.Clients), uiapi.WithNewEngagement(clientServices.Engagement, clientServices.Clients), uiapi.WithEngagementsList(clientServices.Engagement), uiapi.WithEngagementDetail(clientServices.Engagement, clientServices.Clients, fileServices.Files), uiapi.WithListViews(coreServices.ListViews, coreServices.ListPreferences), uiapi.WithRoleDetail(shared.Identity)))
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
