package identity

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// memberTokenTarget checks current credential authority and privileged membership
// inside the same transaction as the operation.
func (s *Service) memberTokenTarget(ctx context.Context, tx *sql.Tx, actor Principal, memberID MemberID) (UserID, error) {
	manager, err := s.authorizePrincipal(ctx, tx, actor, actor.WorkspaceID, "member_tokens:manage_others")
	if err != nil {
		return 0, ErrForbidden
	}
	var userID UserID
	var role Role
	if err := s.queryRow(ctx, tx, `SELECT user_id, role FROM workspace_members WHERE workspace_id = ? AND id = ?`, actor.WorkspaceID, memberID).Scan(&userID, &role); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, ErrNotFound
		}
		return 0, err
	}
	if userID == actor.UserID || role == Owner || (role == Admin && manager.Role != Owner) {
		return 0, ErrForbidden
	}
	return userID, nil
}

func (s *Service) memberTokenReadAccess(ctx context.Context, tx *sql.Tx, actor Principal) (bool, error) {
	if _, err := s.authorizePrincipal(ctx, tx, actor, actor.WorkspaceID, "member_tokens:manage_others"); err != nil {
		return false, ErrForbidden
	}
	_, err := s.authorizePrincipal(ctx, tx, actor, actor.WorkspaceID, MembersRead)
	return err == nil, nil
}

// memberTokenScopes permits delegation only where the manager's current
// credential covers the entire scope and the recipient currently holds it.
func (s *Service) memberTokenScopes(ctx context.Context, tx *sql.Tx, actor Principal, recipient UserID, scopes []Permission) bool {
	if len(scopes) == 0 {
		return false
	}
	target := Principal{UserID: recipient, WorkspaceID: actor.WorkspaceID}
	seen := make(map[Permission]bool, len(scopes))
	for _, scope := range scopes {
		if seen[scope] {
			return false
		}
		seen[scope] = true
		managerPlan, err := s.planResourceAccess(ctx, tx, actor, actor.WorkspaceID, scope)
		if err != nil || !managerPlan.Allows(ResourceAttributes{}) {
			return false
		}
		if _, err := s.planResourceAccess(ctx, tx, target, actor.WorkspaceID, scope); err != nil {
			return false
		}
	}
	return true
}

func (s *Service) ListMemberAPITokens(ctx context.Context, actor Principal, memberID MemberID) ([]APIToken, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	readable, err := s.memberTokenReadAccess(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	if !readable {
		return nil, ErrNotFound
	}
	userID, err := s.memberTokenTarget(ctx, tx, actor, memberID)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, s.bind(`SELECT id, user_id, workspace_id, name, scopes, created_at, expires_at, last_used_at, revoked_at FROM api_tokens WHERE user_id = ? AND workspace_id = ? ORDER BY created_at DESC, id DESC`), userID, actor.WorkspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tokens := []APIToken{}
	for rows.Next() {
		var token APIToken
		var scopes, created string
		var expires, lastUsed, revoked sql.NullString
		if err := rows.Scan(&token.ID, &token.UserID, &token.WorkspaceID, &token.Name, &scopes, &created, &expires, &lastUsed, &revoked); err != nil {
			return nil, err
		}
		token.Scopes = decodeScopes(scopes)
		if token.CreatedAt, err = parseTimestamp(created); err != nil {
			return nil, err
		}
		if token.ExpiresAt, err = optionalTimestamp(expires); err != nil {
			return nil, err
		}
		if token.LastUsedAt, err = optionalTimestamp(lastUsed); err != nil {
			return nil, err
		}
		if token.RevokedAt, err = optionalTimestamp(revoked); err != nil {
			return nil, err
		}
		tokens = append(tokens, token)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return tokens, nil
}

func (s *Service) CreateMemberAPIToken(ctx context.Context, actor Principal, memberID MemberID, name string, scopes []Permission, expiresAt *time.Time, audit AuditContext) (NewAPIToken, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 100 {
		return NewAPIToken{}, errors.New("token name must be 1 to 100 characters")
	}
	now := s.now().UTC()
	if expiresAt != nil {
		value := expiresAt.UTC()
		if !value.After(now) {
			return NewAPIToken{}, errors.New("token expiration must be in the future")
		}
		expiresAt = &value
	}
	secret, err := newSecret()
	if err != nil {
		return NewAPIToken{}, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return NewAPIToken{}, err
	}
	defer tx.Rollback()
	readable, err := s.memberTokenReadAccess(ctx, tx, actor)
	if err != nil {
		return NewAPIToken{}, err
	}
	userID, err := s.memberTokenTarget(ctx, tx, actor, memberID)
	if err != nil {
		if !readable && (errors.Is(err, ErrNotFound) || errors.Is(err, ErrForbidden)) {
			return NewAPIToken{}, nil
		}
		return NewAPIToken{}, err
	}
	if !s.memberTokenScopes(ctx, tx, actor, userID, scopes) {
		if !readable {
			return NewAPIToken{}, nil
		}
		return NewAPIToken{}, ErrForbidden
	}
	scopes = normalizeScopes(scopes)
	token := NewAPIToken{APIToken: APIToken{UserID: userID, WorkspaceID: actor.WorkspaceID, Name: name, Scopes: scopes, CreatedAt: now, ExpiresAt: expiresAt}, Secret: secret}
	if err := s.queryRow(ctx, tx, `INSERT INTO api_tokens (user_id, workspace_id, name, secret_hash, scopes, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?) RETURNING id`, userID, actor.WorkspaceID, name, hashSecret(secret), encodeScopes(scopes), timestamp(now), nullableTime(expiresAt)).Scan(&token.ID); err != nil {
		return NewAPIToken{}, fmt.Errorf("create API token: %w", err)
	}
	if err := s.auditToken(ctx, tx, actor, token.ID, "created", scopes, audit, now); err != nil {
		return NewAPIToken{}, err
	}
	if err := tx.Commit(); err != nil {
		return NewAPIToken{}, err
	}
	if !readable {
		return NewAPIToken{}, nil
	}
	return token, nil
}

func (s *Service) UpdateMemberAPITokenScopes(ctx context.Context, actor Principal, memberID MemberID, tokenID APITokenID, scopes []Permission, audit AuditContext) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	readable, err := s.memberTokenReadAccess(ctx, tx, actor)
	if err != nil {
		return err
	}
	userID, err := s.memberTokenTarget(ctx, tx, actor, memberID)
	if err != nil {
		if !readable && (errors.Is(err, ErrNotFound) || errors.Is(err, ErrForbidden)) {
			return nil
		}
		return err
	}
	if !s.memberTokenScopes(ctx, tx, actor, userID, scopes) {
		if !readable {
			return nil
		}
		return ErrForbidden
	}
	now := s.now().UTC()
	scopes = normalizeScopes(scopes)
	result, err := s.exec(ctx, tx, `UPDATE api_tokens SET scopes = ? WHERE id = ? AND user_id = ? AND workspace_id = ? AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > ?)`, encodeScopes(scopes), tokenID, userID, actor.WorkspaceID, timestamp(now))
	if err != nil {
		return err
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		if !readable {
			return nil
		}
		return ErrNotFound
	}
	if err := s.auditToken(ctx, tx, actor, tokenID, "scopes_changed", scopes, audit, now); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) RevokeMemberAPIToken(ctx context.Context, actor Principal, memberID MemberID, tokenID APITokenID, audit AuditContext) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	readable, err := s.memberTokenReadAccess(ctx, tx, actor)
	if err != nil {
		return err
	}
	userID, err := s.memberTokenTarget(ctx, tx, actor, memberID)
	if err != nil {
		if !readable && (errors.Is(err, ErrNotFound) || errors.Is(err, ErrForbidden)) {
			return nil
		}
		return err
	}
	now := s.now().UTC()
	result, err := s.exec(ctx, tx, `UPDATE api_tokens SET revoked_at = ? WHERE id = ? AND user_id = ? AND workspace_id = ? AND revoked_at IS NULL`, timestamp(now), tokenID, userID, actor.WorkspaceID)
	if err != nil {
		return err
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		if !readable {
			return nil
		}
		return ErrNotFound
	}
	if err := s.auditToken(ctx, tx, actor, tokenID, "revoked", nil, audit, now); err != nil {
		return err
	}
	return tx.Commit()
}
