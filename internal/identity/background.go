package identity

import (
	"context"
	"database/sql"
	"errors"

	"example.com/dynamis-code/apps-template/internal/platform/id"
)

// BackgroundPrincipalInTx restores a designated member-owned token without its secret.
// Authorization methods must still be called for every protected operation.
func (s *Service) BackgroundPrincipalInTx(ctx context.Context, tx *sql.Tx, workspace WorkspaceID, user UserID, token APITokenID) (Principal, error) {
	var scopes string
	var expires, revoked sql.NullString
	if user == 0 || token == 0 {
		return Principal{}, ErrForbidden
	}
	err := s.queryRow(ctx, tx, `SELECT scopes, expires_at, revoked_at FROM api_tokens WHERE id = ? AND user_id = ? AND workspace_id = ?`, token, user, workspace).Scan(&scopes, &expires, &revoked)
	if errors.Is(err, sql.ErrNoRows) || revoked.Valid || isExpired(s.now().UTC(), expires) {
		return Principal{}, ErrForbidden
	}
	if err != nil {
		return Principal{}, err
	}
	current, err := s.authorize(ctx, tx, user, workspace, "")
	if err != nil {
		return Principal{}, err
	}
	current.AuthMethod = "api_token"
	current.TokenKind = string(id.TypeToken)
	current.TokenKey = int64(token)
	current.credentialScopes = make(map[Permission]bool)
	for _, scope := range decodeScopes(scopes) {
		current.credentialScopes[scope] = true
	}
	return current, nil
}

// BackgroundTokenScopesInTx captures the designated credential's current scope ceiling.
func (s *Service) BackgroundTokenScopesInTx(ctx context.Context, tx *sql.Tx, workspace WorkspaceID, user UserID, token APITokenID) (string, error) {
	if _, err := s.BackgroundPrincipalInTx(ctx, tx, workspace, user, token); err != nil {
		return "", err
	}
	var scopes string
	if err := s.queryRow(ctx, tx, `SELECT scopes FROM api_tokens WHERE id = ? AND user_id = ? AND workspace_id = ?`, token, user, workspace).Scan(&scopes); err != nil {
		return "", err
	}
	return scopes, nil
}

// BackgroundPrincipalWithCeilingInTx intersects captured and current token scopes.
func (s *Service) BackgroundPrincipalWithCeilingInTx(ctx context.Context, tx *sql.Tx, workspace WorkspaceID, user UserID, token APITokenID, ceiling string) (Principal, error) {
	actor, err := s.BackgroundPrincipalInTx(ctx, tx, workspace, user, token)
	if err != nil {
		return Principal{}, err
	}
	allowed := make(map[Permission]bool)
	for _, scope := range decodeScopes(ceiling) {
		allowed[scope] = true
	}
	for scope := range actor.credentialScopes {
		if !allowed[scope] {
			delete(actor.credentialScopes, scope)
		}
	}
	return actor, nil
}
