package rootweb

import (
	"net/http"

	"example.com/dynamis-code/apps-template/internal/appmodules/base"
	"example.com/dynamis-code/apps-template/internal/appmodules/catalog"
	clientmodule "example.com/dynamis-code/apps-template/internal/appmodules/clients"
	"example.com/dynamis-code/apps-template/internal/appmodules/core"
	"example.com/dynamis-code/apps-template/internal/appmodules/files"
	transactionmodule "example.com/dynamis-code/apps-template/internal/appmodules/transactions"
	catalogclients "example.com/dynamis-code/apps-template/internal/scheduling/catalog/clients"
	"example.com/dynamis-code/apps-template/internal/web"
)

func Handler(shared *base.Services, coreServices *core.Services, fileServices *files.Services, clientServices *clientmodule.Services, catalogServices *catalog.Services, catalogClientScheduling *catalogclients.Service, transactionServices *transactionmodule.Services) (http.Handler, error) {
	webHandler, err := web.NewHandlerWithServicesAndFilesAndSharing(
		shared.Identity, coreServices.Portability, shared.OIDC, shared.Config.HTTP,
		fileServices.Files, shared.Config.Bootstrap.SetupToken, shared.Config.PublicURL, coreServices.Mailer, coreServices.Webhooks,
	)
	if err != nil {
		return nil, err
	}
	webHandler.SetCurrencyService(coreServices.Currency)
	webHandler.EnableCatalog(catalogServices.Catalog)
	webHandler.EnableTransactions(transactionServices.Transactions)
	webHandler.EnableScheduling(coreServices.Scheduling)
	configureSchedulingUI(webHandler, catalogServices.Scheduling, catalogClientScheduling)
	webHandler.SetWorkspaceMode(shared.Config.WorkspaceMode)
	webHandler.EnableListPreferences(coreServices.ListPreferences)
	webHandler.EnableClients(clientServices.Clients, coreServices.ListPreferences)
	webHandler.EnableEngagement(clientServices.Engagement)
	webHandler.EnableIntake(clientServices.Intake)
	webHandler.EnableFilesPreferences(coreServices.ListPreferences)
	webHandler.EnableListViews(coreServices.ListViews)
	if shared.Config.MCP.OAuthBuiltIn {
		webHandler.EnableMCPOAuth(shared.Config.MCP.OAuthResourceURL)
	}
	routes := webHandler.Routes()
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		routes.ServeHTTP(writer, request)
	}), nil
}
