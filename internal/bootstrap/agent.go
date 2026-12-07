package bootstrap

import (
	"log/slog"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/httpapi"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/mcpserver"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/transactions"
	"example.com/dynamis-code/apps-template/internal/workspaceemail"
)

func registerAgent(
	mux *http.ServeMux,
	identityService *identity.Service,
	clientService *clients.Service,
	transactionsService *transactions.Service,
	mailer *workspaceemail.Service,
	cfg config.Config,
) {
	mux.Handle("/mcp", httpapi.Wrap(
		mcpserver.NewHandler(identityService, cfg.MCP, slog.Default(), mcpserver.WithManagement(), mcpserver.WithManagedConnections(mailer), mcpserver.WithClients(clientService), mcpserver.WithTransactions(transactionsService)),
		cfg.HTTP, slog.Default(),
	))
	if metadata := mcpserver.NewProtectedResourceMetadataHandler(cfg.MCP); metadata != nil {
		mux.Handle(mcpserver.ProtectedResourceMetadataPath, httpapi.Wrap(metadata, cfg.HTTP, slog.Default()))
	}
	if cfg.MCP.OAuthBuiltIn {
		mux.Handle("/oauth/token", httpapi.Wrap(
			mcpserver.NewOAuthTokenEndpoint(identityService), cfg.HTTP, slog.Default(),
		))
		mux.Handle("/oauth/revoke", httpapi.Wrap(
			mcpserver.NewOAuthRevocationEndpoint(identityService), cfg.HTTP, slog.Default(),
		))
		mux.Handle("/oauth/register", httpapi.Wrap(
			mcpserver.NewOAuthRegistrationEndpoint(identityService), cfg.HTTP, slog.Default(),
		))
		if metadata := mcpserver.NewAuthorizationServerMetadataHandler(cfg.MCP); metadata != nil {
			mux.Handle("/.well-known/oauth-authorization-server", httpapi.Wrap(metadata, cfg.HTTP, slog.Default()))
		}
	}
}
