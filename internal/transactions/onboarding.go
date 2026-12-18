package transactions

import (
	"context"
	"database/sql"
	"errors"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
)

// OnboardingPaymentEvidence validates a receipt and its current revision without changing it.
func (s *Service) OnboardingPaymentEvidence(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspaceID identity.WorkspaceID, clientID clients.ClientID, reference string, expectedRevision int64) (clients.OnboardingPaymentEvidence, error) {
	result := clients.OnboardingPaymentEvidence{}
	entryID, err := ParseEntryID(reference)
	if err != nil {
		return result, nil
	}
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, "transactions:read")
	if err != nil || !plan.Allows(identity.ResourceAttributes{}) {
		return result, nil
	}
	var creator identity.UserID
	var direction string
	var revision int64
	var voided sql.NullString
	var refunded bool
	err = tx.QueryRowContext(ctx, `SELECT created_by, direction, revision, voided_at, EXISTS (SELECT 1 FROM transactions_entries r WHERE r.workspace_id = e.workspace_id AND r.refund_of_entry_id = e.id AND r.voided_at IS NULL) FROM transactions_entries e WHERE e.workspace_id = $1 AND e.client_id = $2 AND e.id = $3`, workspaceID, clientID, entryID).Scan(&creator, &direction, &revision, &voided, &refunded)
	if errors.Is(err, sql.ErrNoRows) {
		return result, nil
	}
	if err != nil {
		return result, err
	}
	result.Visible = plan.Allows(identity.ResourceAttributes{CreatedBy: creator})
	result.Revision = revision
	result.Valid = result.Visible && direction == "in" && !voided.Valid && !refunded && (expectedRevision == 0 || revision == expectedRevision)
	return result, nil
}
