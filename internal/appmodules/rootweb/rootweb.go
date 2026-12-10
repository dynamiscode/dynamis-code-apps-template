package rootweb

import (
	"net/http"

	"example.com/dynamis-code/apps-template/internal/appmodules/base"
	"example.com/dynamis-code/apps-template/internal/appmodules/catalog"
	clientmodule "example.com/dynamis-code/apps-template/internal/appmodules/clients"
	"example.com/dynamis-code/apps-template/internal/appmodules/core"
	"example.com/dynamis-code/apps-template/internal/appmodules/files"
	transactionmodule "example.com/dynamis-code/apps-template/internal/appmodules/transactions"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	catalogclients "example.com/dynamis-code/apps-template/internal/scheduling/catalog/clients"
	"example.com/dynamis-code/apps-template/internal/web"
)

func Handler(shared *base.Services, rootConfig config.RootConfig, coreServices *core.Services, fileServices *files.Services, clientServices *clientmodule.Services, catalogServices *catalog.Services, catalogClientScheduling *catalogclients.Service, transactionServices *transactionmodule.Services) (http.Handler, error) {
	webHandler, err := web.NewHandlerWithServicesAndFilesAndSharing(
		shared.Identity, coreServices.Portability, shared.OIDC, rootConfig.HTTP,
		fileServices.Files, rootConfig.Bootstrap.SetupToken, rootConfig.PublicURL, coreServices.Mailer, coreServices.Webhooks,
	)
	if err != nil {
		return nil, err
	}
	webHandler.SetFileMaxBodyBytes(rootConfig.Storage.MaxObjectBytes)
	webHandler.SetCurrencyService(coreServices.Currency)
	webHandler.EnableCatalog(catalogServices.Catalog)
	webHandler.EnableTransactions(transactionServices.Transactions)
	webHandler.EnableScheduling(coreServices.Scheduling)
	configureSchedulingUI(webHandler, catalogServices.Scheduling, catalogClientScheduling)
	webHandler.SetWorkspaceMode(rootConfig.WorkspaceMode)
	webHandler.EnableListPreferences(coreServices.ListPreferences)
	webHandler.EnableClients(clientServices.Clients, coreServices.ListPreferences)
	webHandler.EnableEngagement(clientServices.Engagement)
	webHandler.EnableIntake(clientServices.Intake)
	webHandler.EnableFilesPreferences(coreServices.ListPreferences)
	webHandler.EnableListViews(coreServices.ListViews)
	if rootConfig.MCP.OAuthBuiltIn {
		webHandler.EnableMCPOAuth(rootConfig.MCP.OAuthResourceURL)
	}
	routes := webHandler.Routes()
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		routes.ServeHTTP(writer, request)
	}), nil
}
