package identity

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"net"
	"net/url"
	"slices"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/id"
)

// OAuth lifetimes for MCP grants. Codes are single-use; access tokens are short
// and refresh tokens rotate on every use.
const (
	oauthCodeLifetime    = 60 * time.Second
	oauthRefreshLifetime = 30 * 24 * time.Hour
	oauthMaxRedirectURIs = 5

	// OAuthAccessLifetime is the MCP access-token lifetime advertised as expires_in.
	OAuthAccessLifetime = 15 * time.Minute
)

var (
	ErrOAuthInvalidRequest = errors.New("oauth request is invalid")
	ErrOAuthInvalidClient  = errors.New("oauth client is invalid")
	ErrOAuthInvalidGrant   = errors.New("oauth grant is invalid or expired")
	ErrOAuthClientLimit    = errors.New("oauth client registration limit reached")
)

// defaultOAuthClientLimit bounds dynamically registered clients per instance.
const defaultOAuthClientLimit = 1000

// OAuthClient is a dynamically registered MCP client. Clients are public and
// authenticate with PKCE rather than a client secret.
type OAuthClient struct {
	ID           int64
	ClientID     string
	Name         string
	RedirectURIs []string
}

// OAuthTokenSet is returned once per exchange or refresh. The raw secrets are
// never stored; only their SHA-256 hashes are persisted.
type OAuthTokenSet struct {
	AccessToken     string
	RefreshToken    string
	AccessExpiresAt time.Time
	Scopes          []Permission
}

func (s *Service) RegisterOAuthClient(
	ctx context.Context,
	name string,
	redirectURIs []string,
	audit AuditContext,
) (OAuthClient, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 100 {
		return OAuthClient{}, ErrOAuthInvalidRequest
	}
	if len(redirectURIs) == 0 || len(redirectURIs) > oauthMaxRedirectURIs {
		return OAuthClient{}, ErrOAuthInvalidRequest
	}
	for _, redirect := range redirectURIs {
		if !validOAuthRedirectURI(redirect) {
			return OAuthClient{}, ErrOAuthInvalidRequest
		}
	}
	clientID, err := id.New()
	if err != nil {
		return OAuthClient{}, err
	}
	now := s.now().UTC()
	encoded := strings.Join(redirectURIs, "\n")
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return OAuthClient{}, err
	}
	defer tx.Rollback()
	var registered int
	if err := s.queryRow(ctx, tx, `
		SELECT COUNT(*) FROM oauth_clients WHERE deleted_at IS NULL
	`).Scan(&registered); err != nil {
		return OAuthClient{}, err
	}
	if registered >= s.oauthClientLimit {
		return OAuthClient{}, ErrOAuthClientLimit
	}
	var rowID int64
	if err := s.queryRow(ctx, tx, `
		INSERT INTO oauth_clients (client_id, name, redirect_uris, created_at)
		VALUES (?, ?, ?, ?)
		RETURNING id
	`, clientID, name, encoded, timestamp(now)).Scan(&rowID); err != nil {
		return OAuthClient{}, err
	}
	if err := s.audit(ctx, tx, AuditEvent{
		EventType: "oauth.client.registered", AuthMethod: "oauth",
		TargetType: "oauth_client", TargetKey: int64(rowID), Action: "oauth.client.register",
		Outcome: "success", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress,
		Metadata: "{}", CreatedAt: now,
	}); err != nil {
		return OAuthClient{}, err
	}
	if err := tx.Commit(); err != nil {
		return OAuthClient{}, err
	}
	return OAuthClient{ID: rowID, ClientID: clientID, Name: name, RedirectURIs: redirectURIs}, nil
}

// ApproveOAuthConsent records the user's consent to one workspace and a set of
// MCP scopes, then returns a single-use authorization code. The caller must have
// already authenticated the browser session and verified CSRF.
func (s *Service) ApproveOAuthConsent(
	ctx context.Context,
	session Session,
	workspaceID WorkspaceID,
	clientID string,
	scopes []Permission,
	redirectURI string,
	codeChallenge string,
	resource string,
	audit AuditContext,
) (string, error) {
	now := s.now().UTC()
	if session.RevokedAt != nil || !now.Before(session.ExpiresAt) || session.UserID == 0 {
		return "", ErrForbidden
	}
	if len(scopes) == 0 || !mcpScopesOnly(scopes) || codeChallenge == "" || !validOAuthResource(resource) {
		return "", ErrOAuthInvalidRequest
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var clientRowID int64
	var redirectsEncoded string
	if err := s.queryRow(ctx, tx, `
		SELECT id, redirect_uris FROM oauth_clients
		WHERE client_id = ? AND deleted_at IS NULL
	`, clientID).Scan(&clientRowID, &redirectsEncoded); err != nil {
		return "", ErrOAuthInvalidClient
	}
	if !containsLine(redirectsEncoded, redirectURI) {
		return "", ErrOAuthInvalidRequest
	}
	for _, scope := range scopes {
		actor := Principal{UserID: session.UserID, WorkspaceID: workspaceID, AuthMethod: session.AuthMethod, sessionID: session.ID}
		if _, err := s.planResourceAccess(ctx, tx, actor, workspaceID, scope); err != nil {
			return "", ErrForbidden
		}
	}
	if _, err := s.exec(ctx, tx, `
		INSERT INTO oauth_grants (user_id, workspace_id, client_id, session_id, scopes, auth_level, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (user_id, workspace_id, client_id) DO UPDATE SET
			session_id = excluded.session_id,
			scopes = excluded.scopes,
			auth_level = excluded.auth_level,
			created_at = excluded.created_at,
			revoked_at = NULL
	`, session.UserID, workspaceID, clientRowID, session.ID,
		encodeScopes(scopes), int(session.AuthLevel), timestamp(now)); err != nil {
		return "", err
	}
	var storedGrantID int64
	if err := s.queryRow(ctx, tx, `
		SELECT id FROM oauth_grants WHERE user_id = ? AND workspace_id = ? AND client_id = ?
	`, session.UserID, workspaceID, clientRowID).Scan(&storedGrantID); err != nil {
		return "", err
	}
	// Re-consent replaces any earlier tokens for the same grant.
	if _, err := s.exec(ctx, tx, `
		UPDATE oauth_tokens SET revoked_at = ? WHERE grant_id = ? AND revoked_at IS NULL
	`, timestamp(now), storedGrantID); err != nil {
		return "", err
	}
	code, err := newSecret()
	if err != nil {
		return "", err
	}
	codeID, err := id.New()
	if err != nil {
		return "", err
	}
	if _, err := s.exec(ctx, tx, `
		INSERT INTO oauth_tokens (
			id, grant_id, kind, secret_hash, client_id, redirect_uri, code_challenge, resource,
			created_at, expires_at
		) VALUES (?, ?, 'code', ?, ?, ?, ?, ?, ?, ?)
	`, codeID, storedGrantID, hashSecret(code), clientRowID, redirectURI, codeChallenge, resource,
		timestamp(now), timestamp(now.Add(oauthCodeLifetime))); err != nil {
		return "", err
	}
	if err := s.audit(ctx, tx, AuditEvent{
		EventType: "oauth.grant.created", ActorUserID: session.UserID, AuthMethod: "oauth",
		WorkspaceID: workspaceID, TargetType: "oauth_grant", TargetKey: int64(storedGrantID),
		Action: "oauth.grant.create", Outcome: "success", RequestID: audit.RequestID,
		SourceAddress: audit.SourceAddress, Metadata: "{}", CreatedAt: now,
	}); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return code, nil
}

// ExchangeOAuthCode redeems an authorization code. A failed binding check leaves
// the code unused; a second redemption of a consumed code revokes its grant.
func (s *Service) ExchangeOAuthCode(
	ctx context.Context,
	code string,
	clientID string,
	redirectURI string,
	codeVerifier string,
	resource string,
	audit AuditContext,
) (OAuthTokenSet, error) {
	now := s.now().UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return OAuthTokenSet{}, err
	}
	defer tx.Rollback()
	row, err := s.loadOAuthSecret(ctx, tx, code, "code")
	if err != nil {
		return OAuthTokenSet{}, ErrOAuthInvalidGrant
	}
	if row.clientPublicID != clientID {
		return OAuthTokenSet{}, ErrOAuthInvalidClient
	}
	if row.consumed.Valid {
		if err := s.revokeOAuthGrant(ctx, tx, row.grantID, now, audit, "oauth.code.reuse"); err != nil {
			return OAuthTokenSet{}, err
		}
		if err := tx.Commit(); err != nil {
			return OAuthTokenSet{}, err
		}
		return OAuthTokenSet{}, ErrOAuthInvalidGrant
	}
	if !row.usable(now) || row.redirectURI != redirectURI || row.resource != resource ||
		!pkceMatches(codeVerifier, row.codeChallenge) {
		return OAuthTokenSet{}, ErrOAuthInvalidGrant
	}
	if !s.oauthScopesHeld(ctx, tx, row) {
		return OAuthTokenSet{}, ErrOAuthInvalidGrant
	}
	if err := s.consumeOAuthSecret(ctx, tx, row.tokenID, now); err != nil {
		return OAuthTokenSet{}, err
	}
	tokens, err := s.issueOAuthTokens(ctx, tx, row.grantID, row.clientRowID, "", row.scopes, now)
	if err != nil {
		return OAuthTokenSet{}, err
	}
	if err := tx.Commit(); err != nil {
		return OAuthTokenSet{}, err
	}
	return tokens, nil
}

// RefreshOAuthToken rotates a refresh token. Presenting an already-rotated
// refresh token revokes the whole grant.
func (s *Service) RefreshOAuthToken(
	ctx context.Context,
	refresh string,
	clientID string,
	audit AuditContext,
) (OAuthTokenSet, error) {
	now := s.now().UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return OAuthTokenSet{}, err
	}
	defer tx.Rollback()
	row, err := s.loadOAuthSecret(ctx, tx, refresh, "refresh")
	if err != nil {
		return OAuthTokenSet{}, ErrOAuthInvalidGrant
	}
	if row.clientPublicID != clientID {
		return OAuthTokenSet{}, ErrOAuthInvalidClient
	}
	if row.consumed.Valid {
		if err := s.revokeOAuthGrant(ctx, tx, row.grantID, now, audit, "oauth.refresh.reuse"); err != nil {
			return OAuthTokenSet{}, err
		}
		if err := tx.Commit(); err != nil {
			return OAuthTokenSet{}, err
		}
		return OAuthTokenSet{}, ErrOAuthInvalidGrant
	}
	if !row.usable(now) {
		return OAuthTokenSet{}, ErrOAuthInvalidGrant
	}
	if !s.oauthScopesHeld(ctx, tx, row) {
		return OAuthTokenSet{}, ErrOAuthInvalidGrant
	}
	if err := s.consumeOAuthSecret(ctx, tx, row.tokenID, now); err != nil {
		return OAuthTokenSet{}, err
	}
	tokens, err := s.issueOAuthTokens(ctx, tx, row.grantID, row.clientRowID, row.tokenID, row.scopes, now)
	if err != nil {
		return OAuthTokenSet{}, err
	}
	if err := tx.Commit(); err != nil {
		return OAuthTokenSet{}, err
	}
	return tokens, nil
}

// AuthenticateOAuthAccessToken resolves an MCP access token to a principal. It
// checks the live session, membership, role, and MFA policy on every use, so
// session revocation, password change, or membership removal ends access
// without separate revocation hooks.
func (s *Service) AuthenticateOAuthAccessToken(ctx context.Context, token string) (Principal, error) {
	now := s.now().UTC()
	var grantKey int64
	var accessTokenID string
	var userID UserID
	var encodedScopes string
	var workspaceID WorkspaceID
	var tokenExpires, tokenRevoked, grantRevoked, sessionRevoked, sessionExpires sql.NullString
	var authLevel int
	if err := s.queryRow(ctx, s.db, `
		SELECT g.id, t.id, g.user_id, g.workspace_id, g.scopes, g.auth_level,
			t.expires_at, t.revoked_at, g.revoked_at, s.revoked_at, s.expires_at
		FROM oauth_tokens t
		JOIN oauth_grants g ON g.id = t.grant_id
		JOIN sessions s ON s.id = g.session_id
		WHERE t.secret_hash = ? AND t.kind = 'access'
	`, hashSecret(token)).Scan(
		&grantKey, &accessTokenID, &userID, &workspaceID, &encodedScopes, &authLevel,
		&tokenExpires, &tokenRevoked, &grantRevoked, &sessionRevoked, &sessionExpires,
	); err != nil {
		return Principal{}, ErrInvalidToken
	}
	if tokenRevoked.Valid || grantRevoked.Valid || sessionRevoked.Valid ||
		isExpired(now, tokenExpires) || isExpired(now, sessionExpires) {
		return Principal{}, ErrInvalidToken
	}
	var role Role
	if err := s.queryRow(ctx, s.db, `
		SELECT role FROM workspace_members WHERE workspace_id = ? AND user_id = ?
	`, workspaceID, userID).Scan(&role); err != nil {
		return Principal{}, ErrInvalidToken
	}
	if required, err := s.mfaRequiredForRoleQuery(ctx, s.db, userID, role); err != nil {
		return Principal{}, err
	} else if required {
		return Principal{}, ErrMFARequired
	}
	current, err := s.authorize(ctx, s.db, userID, workspaceID, "")
	if err != nil {
		return Principal{}, ErrInvalidToken
	}
	permissions := make(map[Permission]bool)
	credentialScopes := make(map[Permission]bool)
	for _, scope := range decodeScopes(encodedScopes) {
		credentialScopes[scope] = true
		if current.Permissions[scope] {
			permissions[scope] = true
		}
	}
	return Principal{
		UserID: userID, WorkspaceID: workspaceID, Role: role,
		Permissions: permissions, AuthMethod: "mcp_oauth", TokenKind: string(id.TypeOAuthGrant), TokenKey: grantKey,
		AuthLevel:    AuthLevel(authLevel),
		oauthTokenID: accessTokenID, credentialScopes: credentialScopes,
	}, nil
}

// RevokeOAuthToken revokes the grant that owns a token (RFC 7009). Unknown tokens
// succeed silently so callers cannot probe for valid secrets.
func (s *Service) RevokeOAuthToken(ctx context.Context, token string, audit AuditContext) error {
	now := s.now().UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var grantID int64
	if err := s.queryRow(ctx, tx, `
		SELECT grant_id FROM oauth_tokens WHERE secret_hash = ? AND kind IN ('access', 'refresh')
	`, hashSecret(token)).Scan(&grantID); err != nil {
		return nil
	}
	if err := s.revokeOAuthGrant(ctx, tx, grantID, now, audit, "oauth.grant.revoke"); err != nil {
		return err
	}
	return tx.Commit()
}

type oauthSecretRow struct {
	tokenID        string
	grantID        int64
	clientRowID    int64
	clientPublicID string
	redirectURI    string
	codeChallenge  string
	resource       string
	userID         UserID
	workspaceID    WorkspaceID
	scopes         []Permission
	expiresAt      sql.NullString
	consumed       sql.NullString
	revoked        sql.NullString
	grantRevoked   sql.NullString
	sessionRevoked sql.NullString
	sessionExpires sql.NullString
}

func (row oauthSecretRow) usable(now time.Time) bool {
	return !row.revoked.Valid && !row.grantRevoked.Valid && !row.sessionRevoked.Valid &&
		!isExpired(now, row.expiresAt) && !isExpired(now, row.sessionExpires)
}

func (s *Service) oauthScopesHeld(ctx context.Context, tx *sql.Tx, row oauthSecretRow) bool {
	actor := Principal{UserID: row.userID, WorkspaceID: row.workspaceID, AuthMethod: "session"}
	for _, scope := range row.scopes {
		if _, err := s.planResourceAccess(ctx, tx, actor, row.workspaceID, scope); err != nil {
			return false
		}
	}
	return len(row.scopes) > 0
}

func (s *Service) loadOAuthSecret(
	ctx context.Context,
	queryer rowQueryer,
	secret string,
	kind string,
) (oauthSecretRow, error) {
	var row oauthSecretRow
	var redirect, challenge, resource sql.NullString
	var encodedScopes string
	if err := s.queryRow(ctx, queryer, `
		SELECT t.id, t.grant_id, t.client_id, c.client_id, t.redirect_uri, t.code_challenge, t.resource,
			g.user_id, g.workspace_id, g.scopes, t.expires_at, t.consumed_at, t.revoked_at,
			g.revoked_at, s.revoked_at, s.expires_at
		FROM oauth_tokens t
		JOIN oauth_grants g ON g.id = t.grant_id
		JOIN oauth_clients c ON c.id = t.client_id
		JOIN sessions s ON s.id = g.session_id
		WHERE t.secret_hash = ? AND t.kind = ?
	`, hashSecret(secret), kind).Scan(
		&row.tokenID, &row.grantID, &row.clientRowID, &row.clientPublicID, &redirect, &challenge, &resource,
		&row.userID, &row.workspaceID, &encodedScopes, &row.expiresAt, &row.consumed, &row.revoked,
		&row.grantRevoked, &row.sessionRevoked, &row.sessionExpires,
	); err != nil {
		return oauthSecretRow{}, err
	}
	row.redirectURI = redirect.String
	row.codeChallenge = challenge.String
	row.resource = resource.String
	row.scopes = decodeScopes(encodedScopes)
	return row, nil
}

func (s *Service) consumeOAuthSecret(ctx context.Context, tx *sql.Tx, tokenID string, now time.Time) error {
	result, err := s.exec(ctx, tx, `
		UPDATE oauth_tokens SET consumed_at = ? WHERE id = ? AND consumed_at IS NULL
	`, timestamp(now), tokenID)
	if err != nil {
		return err
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		return ErrOAuthInvalidGrant
	}
	return nil
}

func (s *Service) issueOAuthTokens(
	ctx context.Context,
	tx *sql.Tx,
	grantID int64,
	clientRowID int64,
	parentID string,
	scopes []Permission,
	now time.Time,
) (OAuthTokenSet, error) {
	access, err := newSecret()
	if err != nil {
		return OAuthTokenSet{}, err
	}
	refresh, err := newSecret()
	if err != nil {
		return OAuthTokenSet{}, err
	}
	accessID, err := id.New()
	if err != nil {
		return OAuthTokenSet{}, err
	}
	refreshID, err := id.New()
	if err != nil {
		return OAuthTokenSet{}, err
	}
	var parent any
	if parentID != "" {
		parent = parentID
	}
	accessExpires := now.Add(OAuthAccessLifetime)
	if _, err := s.exec(ctx, tx, `
		INSERT INTO oauth_tokens (id, grant_id, kind, secret_hash, client_id, parent_id, created_at, expires_at)
		VALUES (?, ?, 'access', ?, ?, ?, ?, ?)
	`, accessID, grantID, hashSecret(access), clientRowID, parent, timestamp(now), timestamp(accessExpires)); err != nil {
		return OAuthTokenSet{}, err
	}
	if _, err := s.exec(ctx, tx, `
		INSERT INTO oauth_tokens (id, grant_id, kind, secret_hash, client_id, parent_id, created_at, expires_at)
		VALUES (?, ?, 'refresh', ?, ?, ?, ?, ?)
	`, refreshID, grantID, hashSecret(refresh), clientRowID, parent, timestamp(now),
		timestamp(now.Add(oauthRefreshLifetime))); err != nil {
		return OAuthTokenSet{}, err
	}
	return OAuthTokenSet{
		AccessToken: access, RefreshToken: refresh, AccessExpiresAt: accessExpires, Scopes: scopes,
	}, nil
}

func (s *Service) revokeOAuthGrant(
	ctx context.Context,
	tx *sql.Tx,
	grantID int64,
	now time.Time,
	audit AuditContext,
	action string,
) error {
	if _, err := s.exec(ctx, tx, `
		UPDATE oauth_grants SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL
	`, timestamp(now), grantID); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `
		UPDATE oauth_tokens SET revoked_at = ? WHERE grant_id = ? AND revoked_at IS NULL
	`, timestamp(now), grantID); err != nil {
		return err
	}
	return s.audit(ctx, tx, AuditEvent{
		EventType: action, AuthMethod: "oauth", TargetType: "oauth_grant", TargetKey: int64(grantID),
		Action: action, Outcome: "success", RequestID: audit.RequestID,
		SourceAddress: audit.SourceAddress, Metadata: "{}", CreatedAt: now,
	})
}

func pkceMatches(verifier, challenge string) bool {
	if verifier == "" || challenge == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(pkceChallenge(verifier)), []byte(challenge)) == 1
}

// MCPSupportedScopes returns the single ordered list of permissions the MCP
// OAuth protocol accepts as scopes. It is a protocol allowlist, not the
// permission catalog: it includes non-grantable legacy scopes
// (resources:read/write) and omits most declared permissions. Consumers
// (authorization checks here, discovery metadata in mcpserver) must derive
// from this list rather than keeping a second copy.
func MCPSupportedScopes() []Permission {
	return []Permission{
		ResourcesRead, ResourcesWrite, WorkspaceRead, WorkspaceUpdate, WorkspaceDelete, "invitations:read", "invitations:create",
		"clients:read", "clients:create", "clients:update",
		"clients:archive", "clients:restore", "clients:delete", "engagements:delete",
		"client_fields:read", "client_fields:create", "client_fields:archive", "client_fields:restore", "client_fields:delete",
		"transactions:read", "transactions:create", "transactions:update", "transactions:void", "transaction_totals:read",
		"payment_methods:read", "payment_methods:create", "payment_methods:update",
		"expense_categories:read", "expense_categories:create", "expense_categories:update", "expense_categories:archive",
		"currencies:read",
	}
}

func mcpScopesOnly(scopes []Permission) bool {
	supported := make(map[Permission]bool, len(MCPSupportedScopes()))
	for _, scope := range MCPSupportedScopes() {
		supported[scope] = true
	}
	for _, scope := range scopes {
		if !supported[scope] {
			return false
		}
	}
	return true
}

func containsLine(encoded, value string) bool {
	for _, line := range strings.Split(encoded, "\n") {
		if line == value {
			return true
		}
	}
	return false
}

func validOAuthResource(value string) bool {
	parsed, err := url.Parse(value)
	return err == nil && (parsed.Scheme == "https" || parsed.Scheme == "http") && parsed.Host != "" &&
		parsed.User == nil && parsed.Fragment == ""
}

func validOAuthRedirectURI(value string) bool {
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.Fragment != "" ||
		strings.ContainsAny(value, "\n\r\t ") {
		return false
	}
	if parsed.Scheme == "https" {
		return true
	}
	ip := net.ParseIP(parsed.Hostname())
	return parsed.Scheme == "http" && (parsed.Hostname() == "localhost" || (ip != nil && ip.IsLoopback()))
}

// OAuthClientByID returns an active registered client for the consent page and
// token exchange checks. Unknown or deleted clients return ErrOAuthInvalidClient.
func (s *Service) OAuthClientByID(ctx context.Context, clientID string) (OAuthClient, error) {
	var client OAuthClient
	var encoded string
	if err := s.queryRow(ctx, s.db, `
		SELECT id, client_id, name, redirect_uris FROM oauth_clients
		WHERE client_id = ? AND deleted_at IS NULL
	`, clientID).Scan(&client.ID, &client.ClientID, &client.Name, &encoded); err != nil {
		return OAuthClient{}, ErrOAuthInvalidClient
	}
	client.RedirectURIs = strings.Split(encoded, "\n")
	return client, nil
}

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
