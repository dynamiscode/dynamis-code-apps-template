package config

import (
	"fmt"
	"net/url"
	"strings"
)

type AgentConfig struct{ MCP MCP }
type MCP struct {
	AllowedOrigins []string
	// OAuthAuthorizationServer is the RFC 9728 authorization server advertised
	// by protected-resource metadata. Empty keeps OAuth discovery disabled.
	OAuthAuthorizationServer string
	// OAuthResourceURL is the MCP resource identifier derived from APP_PUBLIC_URL
	// when OAuth discovery is enabled.
	OAuthResourceURL string
	// OAuthBuiltIn is true when this server is the authorization server
	// (MCP_OAUTH_ENABLED), so /oauth/* endpoints are mounted.
	OAuthBuiltIn bool
}

func LoadAgentFrom(lookup LookupEnv, publicURL string) (AgentConfig, error) {
	mcp, err := loadMCP(lookup, publicURL)
	if err != nil {
		return AgentConfig{}, err
	}
	return AgentConfig{MCP: mcp}, nil
}
func loadMCP(lookup LookupEnv, publicURL string) (MCP, error) {
	authorizationServer, resourceURL, builtIn, err := loadMCPOAuth(lookup, publicURL)
	if err != nil {
		return MCP{}, err
	}
	raw := strings.TrimSpace(valueOrDefault(lookup, "MCP_ALLOWED_ORIGINS", ""))
	if raw == "" {
		return MCP{
			OAuthAuthorizationServer: authorizationServer, OAuthResourceURL: resourceURL, OAuthBuiltIn: builtIn,
		}, nil
	}
	origins := make([]string, 0)
	seen := make(map[string]bool)
	for _, value := range strings.Split(raw, ",") {
		value = strings.TrimSpace(value)
		origin, err := url.Parse(value)
		if err != nil || (origin.Scheme != "http" && origin.Scheme != "https") ||
			origin.Host == "" || origin.User != nil || origin.Path != "" ||
			origin.RawQuery != "" || origin.Fragment != "" {
			return MCP{}, fmt.Errorf("MCP_ALLOWED_ORIGINS must contain exact HTTP origins")
		}
		if !seen[value] {
			origins = append(origins, value)
			seen[value] = true
		}
	}
	return MCP{
		AllowedOrigins: origins, OAuthAuthorizationServer: authorizationServer, OAuthResourceURL: resourceURL,
		OAuthBuiltIn: builtIn,
	}, nil
}

// loadMCPOAuth returns the authorization server and MCP resource identifier
// for RFC 9728 discovery. The resource is derived only from APP_PUBLIC_URL, never
// from request headers, so metadata cannot be redirected by Host manipulation.
func loadMCPOAuth(lookup LookupEnv, publicURL string) (string, string, bool, error) {
	builtIn, err := boolValue(lookup, "MCP_OAUTH_ENABLED", false)
	if err != nil {
		return "", "", false, err
	}
	authorizationServer := strings.TrimSpace(valueOrDefault(lookup, "MCP_OAUTH_AUTHORIZATION_SERVER", ""))
	if builtIn && authorizationServer != "" {
		return "", "", false, fmt.Errorf("MCP_OAUTH_ENABLED conflicts with MCP_OAUTH_AUTHORIZATION_SERVER")
	}
	if builtIn {
		if publicURL == "" {
			return "", "", false, fmt.Errorf("MCP_OAUTH_ENABLED requires APP_PUBLIC_URL")
		}
		if parsed, err := url.Parse(publicURL); err != nil || parsed.Path != "" {
			return "", "", false, fmt.Errorf("APP_PUBLIC_URL must be an origin when MCP_OAUTH_ENABLED is set")
		}
		return publicURL, publicURL + "/mcp", true, nil
	}
	if authorizationServer == "" {
		return "", "", false, nil
	}
	if publicURL == "" {
		return "", "", false, fmt.Errorf("MCP_OAUTH_AUTHORIZATION_SERVER requires APP_PUBLIC_URL")
	}
	public, err := url.Parse(publicURL)
	if err != nil || public.Path != "" {
		return "", "", false, fmt.Errorf("APP_PUBLIC_URL must be an origin when MCP_OAUTH_AUTHORIZATION_SERVER is set")
	}
	issuer, err := url.Parse(authorizationServer)
	if err != nil || issuer.Host == "" || issuer.User != nil || issuer.RawQuery != "" || issuer.Fragment != "" ||
		(issuer.Scheme != "https" && !(issuer.Scheme == "http" && isLoopbackHost(issuer.Hostname()))) ||
		strings.ContainsFunc(authorizationServer, func(r rune) bool {
			return r <= ' ' || r > '~' || r == '"' || r == '\\'
		}) {
		return "", "", false, fmt.Errorf("MCP_OAUTH_AUTHORIZATION_SERVER must use HTTPS or loopback HTTP without credentials, query, or fragment")
	}
	return authorizationServer, publicURL + "/mcp", false, nil
}
