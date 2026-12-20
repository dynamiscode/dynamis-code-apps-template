package finance

import (
	"context"
	"database/sql"
	"errors"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type CardPurchaseTarget struct {
	ID                 int64
	Currency           string
	OpeningOn          string
	OpeningAmountMinor int64
	Revision           int64
}

// CardForPurchaseInTx exposes only the card fields needed to validate a future purchase.
func (s *Service) CardForPurchaseInTx(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, id int64) (CardPurchaseTarget, error) {
	var plans [2]identity.ResourceAccessPlan
	for i, permission := range []identity.Permission{"finance_accounts:read", "finance_accounts:update"} {
		plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, permission)
		if err != nil {
			return CardPurchaseTarget{}, err
		}
		plans[i] = plan
	}
	for _, feature := range []string{"transactions", "finance"} {
		available, err := s.auth.FeatureAvailableInTx(ctx, tx, workspace, feature)
		if err != nil {
			return CardPurchaseTarget{}, err
		}
		if !available {
			return CardPurchaseTarget{}, identity.ErrForbidden
		}
	}
	var target CardPurchaseTarget
	var createdBy identity.UserID
	err := tx.QueryRowContext(ctx, `SELECT id,currency,opening_on,opening_amount_minor,revision,created_by FROM finance_cards WHERE workspace_id=$1 AND id=$2`, workspace, id).Scan(&target.ID, &target.Currency, &target.OpeningOn, &target.OpeningAmountMinor, &target.Revision, &createdBy)
	if errors.Is(err, sql.ErrNoRows) {
		return CardPurchaseTarget{}, identity.ErrNotFound
	}
	if err != nil {
		return CardPurchaseTarget{}, err
	}
	for _, plan := range plans {
		if !plan.Allows(identity.ResourceAttributes{CreatedBy: createdBy}) {
			return CardPurchaseTarget{}, identity.ErrNotFound
		}
	}
	return target, nil
}
