package agent

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"example.com/dynamis-code/apps-template/internal/appmodules/base"
	"example.com/dynamis-code/apps-template/internal/appmodules/core"
	"example.com/dynamis-code/apps-template/internal/httpapi"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

func TestRegisterAgentRoutesAndOptInMetadata(t *testing.T) {
	loaded, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.MCP{
		OAuthAuthorizationServer: "https://auth.example.test",
		OAuthResourceURL:         "https://app.example.test/mcp",
		OAuthBuiltIn:             true,
	}
	loaded.AgentConfig.MCP = cfg
	shared := &base.Services{
		Config: loaded.Config,
		Router: httpapi.NewRouter(httpapi.Core{Config: loaded.HTTP}),
	}
	services, err := Compose(shared, &core.Services{}, loaded.AgentConfig)
	if err != nil {
		t.Fatal(err)
	}
	if err := Register(shared, services); err != nil {
		t.Fatal(err)
	}

	server := httptest.NewServer(shared.Router.Handler())
	defer server.Close()
	for _, path := range []string{
		"/mcp",
		"/.well-known/oauth-protected-resource/mcp",
		"/.well-known/oauth-authorization-server",
	} {
		t.Run(path, func(t *testing.T) {
			response, err := http.Get(server.URL + path)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			if response.StatusCode == http.StatusNotFound {
				t.Fatalf("GET %s returned 404", path)
			}
		})
	}
}

func TestRegisterAgentOmitsOAuthRoutesWhenDisabled(t *testing.T) {
	loaded, err := config.LoadFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	loaded.AgentConfig.MCP = config.MCP{
		OAuthAuthorizationServer: "https://auth.example.test",
		OAuthResourceURL:         "https://app.example.test/mcp",
	}
	shared := &base.Services{
		Config: loaded.Config,
		Router: httpapi.NewRouter(httpapi.Core{Config: loaded.HTTP}),
	}
	services, err := Compose(shared, &core.Services{}, loaded.AgentConfig)
	if err != nil {
		t.Fatal(err)
	}
	if err := Register(shared, services); err != nil {
		t.Fatal(err)
	}

	server := httptest.NewServer(shared.Router.Handler())
	defer server.Close()
	response, err := http.Get(server.URL + "/.well-known/oauth-authorization-server")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("OAuth metadata status = %d, want %d", response.StatusCode, http.StatusNotFound)
	}
}
