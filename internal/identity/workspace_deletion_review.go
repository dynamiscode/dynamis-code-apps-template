package identity

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

func (s *Service) createDeletionReview(ctx context.Context, tx *sql.Tx, actor Principal, snapshot deletionSnapshot) (string, error) {
	secret, err := newSecret()
	if err != nil {
		return "", err
	}
	now := s.now().UTC()
	if _, err := s.exec(ctx, tx, `DELETE FROM workspace_deletion_reviews WHERE expires_at <= ?`, timestamp(now)); err != nil {
		return "", err
	}
	_, err = s.exec(ctx, tx, `INSERT INTO workspace_deletion_reviews (secret_hash, workspace_id, actor_user_id, state_hash, expires_at) VALUES (?, ?, ?, ?, ?)`, hashSecret(secret), actor.WorkspaceID, actor.UserID, deletionToken(snapshot), timestamp(now.Add(15*time.Minute)))
	return secret, err
}

func (s *Service) checkDeletionReview(ctx context.Context, tx *sql.Tx, actor Principal, secret string, snapshot deletionSnapshot) error {
	var state string
	err := s.queryRow(ctx, tx, `SELECT state_hash FROM workspace_deletion_reviews WHERE secret_hash = ? AND workspace_id = ? AND actor_user_id = ? AND expires_at > ?`, hashSecret(secret), actor.WorkspaceID, actor.UserID, timestamp(s.now().UTC())).Scan(&state)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrWorkspaceDeletionChanged
	}
	if err != nil {
		return err
	}
	if state != deletionToken(snapshot) {
		return ErrWorkspaceDeletionChanged
	}
	_, err = s.exec(ctx, tx, `DELETE FROM workspace_deletion_reviews WHERE secret_hash = ?`, hashSecret(secret))
	return err
}
