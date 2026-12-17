package agent

import (
	"fmt"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/appmodules/base"
	"example.com/dynamis-code/apps-template/internal/appmodules/core"
	"example.com/dynamis-code/apps-template/internal/mcpserver"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

type Services struct {
	options []mcpserver.Option
	config  config.AgentConfig
}

func Compose(shared *base.Services, coreServices *core.Services, cfg config.AgentConfig) (*Services, error) {
	if shared == nil {
		return nil, fmt.Errorf("compose agent: nil base services")
	}
	if coreServices == nil {
		return nil, fmt.Errorf("compose agent: nil core services")
	}

	return &Services{config: cfg, options: []mcpserver.Option{
		mcpserver.WithManagement(),
		mcpserver.WithManagedConnections(coreServices.Mailer),
	}}, nil
}

func AddMCPOptions(services *Services, options ...mcpserver.Option) error {
	if services == nil {
		return fmt.Errorf("compose Agent MCP options: nil services")
	}
	services.options = append(services.options, options...)
	return nil
}

func Register(shared *base.Services, services *Services) error {
	if shared == nil {
		return fmt.Errorf("register agent: nil base services")
	}
	if services == nil {
		return fmt.Errorf("register agent: nil services")
	}

	cfg := services.config.MCP
	router := shared.Router
	if router == nil {
		return fmt.Errorf("register agent: nil HTTP router")
	}

	if err := router.Handle("/mcp", mcpserver.NewHandler(shared.Identity, cfg, shared.Logger, services.options...)); err != nil {
		return fmt.Errorf("register Agent MCP route: %w", err)
	}
	if metadata := mcpserver.NewProtectedResourceMetadataHandler(cfg); metadata != nil {
		if err := router.Handle(mcpserver.ProtectedResourceMetadataPath, metadata); err != nil {
			return fmt.Errorf("register Agent protected resource metadata route: %w", err)
		}
	}
	if cfg.OAuthBuiltIn {
		for _, route := range []struct {
			path    string
			handler http.Handler
		}{
			{path: "/oauth/token", handler: mcpserver.NewOAuthTokenEndpoint(shared.Identity)},
			{path: "/oauth/revoke", handler: mcpserver.NewOAuthRevocationEndpoint(shared.Identity)},
			{path: "/oauth/register", handler: mcpserver.NewOAuthRegistrationEndpoint(shared.Identity)},
		} {
			if err := router.Handle(route.path, route.handler); err != nil {
				return fmt.Errorf("register Agent OAuth route %s: %w", route.path, err)
			}
		}
		if metadata := mcpserver.NewAuthorizationServerMetadataHandler(cfg); metadata != nil {
			if err := router.Handle("/.well-known/oauth-authorization-server", metadata); err != nil {
				return fmt.Errorf("register Agent authorization server metadata route: %w", err)
			}
		}
	}
	return nil
}
