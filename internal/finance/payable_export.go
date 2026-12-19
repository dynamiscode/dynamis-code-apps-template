package finance

import (
	"context"
	"database/sql"
	"errors"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type payableExportRevision struct {
	PayableID    int64                   `json:"payableId"`
	Revision     int64                   `json:"revision"`
	CategoryID   transactions.CategoryID `json:"categoryId"`
	AmountMinor  int64                   `json:"amountMinor,string"`
	Currency     string                  `json:"currency"`
	EffectiveOn  string                  `json:"effectiveOn"`
	CorrectionOn *string                 `json:"correctionOn"`
	DueOn        string                  `json:"dueOn"`
	Canceled     bool                    `json:"canceled"`
	Reason       string                  `json:"reason"`
	CreatedBy    identity.UserID         `json:"createdBy"`
	CreatedAt    string                  `json:"createdAt"`
}
type payableExportPayment struct {
	ID            int64                `json:"id"`
	PayableID     int64                `json:"payableId"`
	AccountID     AccountID            `json:"accountId"`
	TransactionID transactions.EntryID `json:"transactionId"`
	MovementID    MovementID           `json:"movementId"`
	AmountMinor   int64                `json:"amountMinor,string"`
	EffectiveOn   string               `json:"effectiveOn"`
	CorrectionOf  *int64               `json:"correctionOf,omitempty"`
	Reason        string               `json:"reason"`
	CreatedBy     identity.UserID      `json:"createdBy"`
	CreatedAt     string               `json:"createdAt"`
}

func (s *Service) exportPayables(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, sections map[string]any, count, limit int) (map[string]any, int, error) {
	if err := s.payableAccess(ctx, tx, actor, workspace, "payables:read"); errors.Is(err, identity.ErrForbidden) {
		return sections, count, nil
	} else if err != nil {
		return nil, 0, err
	}
	today, err := workspaceToday(ctx, tx, workspace)
	if err != nil {
		return nil, 0, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id FROM finance_payables WHERE workspace_id=$1 ORDER BY id`, workspace)
	if err != nil {
		return nil, 0, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return nil, 0, err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, 0, err
	}
	bills := []Payable{}
	revisions := []payableExportRevision{}
	payments := []payableExportPayment{}
	for _, id := range ids {
		if err = s.payableRelatedAccess(ctx, tx, actor, workspace, id); errors.Is(err, identity.ErrForbidden) {
			continue
		} else if err != nil {
			return nil, 0, err
		}
		bill, e := payableRead(ctx, tx, workspace, id, today)
		if e != nil {
			return nil, 0, e
		}
		bills = append(bills, bill)
		count++
		if count >= limit {
			return nil, count, nil
		}
		rows, e = tx.QueryContext(ctx, `SELECT payable_id,revision,category_id,amount_minor,currency,effective_on,due_on,canceled,reason,created_by,created_at,correction_on FROM finance_payable_revisions WHERE workspace_id=$1 AND payable_id=$2 ORDER BY revision LIMIT $3`, workspace, id, limit-count)
		if e != nil {
			return nil, 0, e
		}
		for rows.Next() {
			var r payableExportRevision
			if e = rows.Scan(&r.PayableID, &r.Revision, &r.CategoryID, &r.AmountMinor, &r.Currency, &r.EffectiveOn, &r.DueOn, &r.Canceled, &r.Reason, &r.CreatedBy, &r.CreatedAt, &r.CorrectionOn); e != nil {
				rows.Close()
				return nil, 0, e
			}
			revisions = append(revisions, r)
			count++
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return nil, 0, e
		}
		if count >= limit {
			return nil, count, nil
		}
		rows, e = tx.QueryContext(ctx, `SELECT id,payable_id,account_id,transaction_id,movement_id,amount_minor,effective_on,correction_of,reason,created_by,created_at FROM finance_payable_payments WHERE workspace_id=$1 AND payable_id=$2 ORDER BY id LIMIT $3`, workspace, id, limit-count)
		if e != nil {
			return nil, 0, e
		}
		for rows.Next() {
			var p payableExportPayment
			var correction sql.NullInt64
			if e = rows.Scan(&p.ID, &p.PayableID, &p.AccountID, &p.TransactionID, &p.MovementID, &p.AmountMinor, &p.EffectiveOn, &correction, &p.Reason, &p.CreatedBy, &p.CreatedAt); e != nil {
				rows.Close()
				return nil, 0, e
			}
			if correction.Valid {
				p.CorrectionOf = &correction.Int64
			}
			payments = append(payments, p)
			count++
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return nil, 0, e
		}
		if count >= limit {
			return nil, count, nil
		}
	}
	sections["financePayables"] = bills
	sections["financePayableRevisions"] = revisions
	sections["financePayablePayments"] = payments
	return sections, count, nil
}
