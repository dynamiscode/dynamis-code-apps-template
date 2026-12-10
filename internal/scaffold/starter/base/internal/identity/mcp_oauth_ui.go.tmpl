package identity

import (
	"context"
	"encoding/base64"
	"net/url"
	"slices"
	"strings"
)

// OAuthAuthorizeParams is a validated OAuth authorization request. Every
// field is produced by ValidateOAuthAuthorizeRequest; redirect targets must
// never be built from unvalidated values.
type OAuthAuthorizeParams struct {
	ClientID      string
	RedirectURI   string
	CodeChallenge string
	Resource      string
	Scope         string
	State         string
}

// ValidateOAuthAuthorizeRequest checks an OAuth authorization request against
// the configured MCP resource and the registered client. Errors are shown on
// the page rather than redirected, because the redirect target is untrusted
// until the client and redirect URI have been matched.
func (s *Service) ValidateOAuthAuthorizeRequest(ctx context.Context, resourceURL string, values url.Values) (OAuthAuthorizeParams, OAuthClient, []Permission, error) {
	for _, key := range []string{"response_type", "client_id", "redirect_uri", "code_challenge", "code_challenge_method", "resource", "scope", "state", "decision", "workspace_id", "csrf"} {
		if len(values[key]) > 1 {
			return OAuthAuthorizeParams{}, OAuthClient{}, nil, ErrOAuthInvalidRequest
		}
	}
	challenge := values.Get("code_challenge")
	decodedChallenge, challengeErr := base64.RawURLEncoding.DecodeString(challenge)
	if resourceURL == "" || values.Get("response_type") != "code" ||
		values.Get("code_challenge_method") != "S256" || challengeErr != nil || len(decodedChallenge) != 32 || base64.RawURLEncoding.EncodeToString(decodedChallenge) != challenge ||
		values.Get("resource") != resourceURL || len(values.Get("state")) > 512 {
		return OAuthAuthorizeParams{}, OAuthClient{}, nil, ErrOAuthInvalidRequest
	}
	client, err := s.OAuthClientByID(ctx, values.Get("client_id"))
	if err != nil || !slices.Contains(client.RedirectURIs, values.Get("redirect_uri")) {
		return OAuthAuthorizeParams{}, OAuthClient{}, nil, ErrOAuthInvalidRequest
	}
	scopes, err := ParseMCPScopes(values.Get("scope"))
	if err != nil {
		return OAuthAuthorizeParams{}, OAuthClient{}, nil, ErrOAuthInvalidRequest
	}
	params := OAuthAuthorizeParams{
		ClientID: client.ClientID, RedirectURI: values.Get("redirect_uri"),
		CodeChallenge: values.Get("code_challenge"), Resource: values.Get("resource"),
		Scope: strings.Join(OAuthScopeNames(scopes), " "), State: values.Get("state"),
	}
	return params, client, scopes, nil
}

// ParseMCPScopes parses a space-separated OAuth scope string. Empty means the
// default read scope, matching the legacy consent page. The allowlist is
// mcpScopesOnly, the same check approve and token paths enforce.
func ParseMCPScopes(value string) ([]Permission, error) {
	if strings.TrimSpace(value) == "" {
		return []Permission{ResourcesRead}, nil
	}
	var scopes []Permission
	for _, field := range strings.Fields(value) {
		scope := Permission(field)
		if !mcpScopesOnly([]Permission{scope}) {
			return nil, ErrOAuthInvalidRequest
		}
		if !slices.Contains(scopes, scope) {
			scopes = append(scopes, scope)
		}
	}
	return scopes, nil
}

// OAuthScopeNames returns scope permission values in order.
func OAuthScopeNames(scopes []Permission) []string {
	names := make([]string, len(scopes))
	for index, scope := range scopes {
		names[index] = string(scope)
	}
	return names
}

// BuildOAuthRedirect builds the client redirect for a consent result. The
// target must be one of the client's registered redirect URIs; this is
// re-checked here so the guard is local to the redirect, not only in
// validation.
func BuildOAuthRedirect(client OAuthClient, redirectURI string, values url.Values) (string, error) {
	registered := ""
	for _, candidate := range client.RedirectURIs {
		if candidate == redirectURI {
			registered = candidate
			break
		}
	}
	if registered == "" {
		return "", ErrOAuthInvalidRequest
	}
	target, err := url.Parse(registered)
	if err != nil {
		return "", ErrOAuthInvalidRequest
	}
	query := target.Query()
	query.Del("code")
	query.Del("error")
	query.Del("state")
	for key, value := range values {
		if len(value) > 0 && value[0] != "" {
			query.Set(key, value[0])
		}
	}
	target.RawQuery = query.Encode()
	return target.String(), nil
}
