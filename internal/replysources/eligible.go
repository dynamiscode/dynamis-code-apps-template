package replysources

import (
	"context"
	"database/sql"

	"example.com/dynamis-code/apps-template/internal/identity"
)

// EligibleInTx returns only currently approved source content. Callers must
// separately authorize the client record and consume it within this transaction.
func (s *Service) EligibleInTx(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, sourceID int64) (string, error) {
	if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspace, "clients:read"); err != nil {
		return "", err
	}
	source, err := s.replySourceInTx(ctx, tx, actor, workspace, sourceID)
	if err != nil {
		return "", err
	}
	if source.Status != "Approved" {
		return "", ErrReplySourceConflict
	}
	return source.Content, nil
}
