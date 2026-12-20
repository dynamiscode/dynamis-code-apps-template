package finance

import (
	"context"
	"database/sql"
	"errors"

	"example.com/dynamis-code/apps-template/internal/identity"
)

func (s *Service) exportCards(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, sections map[string]any, count, limit int) (map[string]any, int, error) {
	if err := s.cardAccess(ctx, tx, actor, workspace, "finance_accounts:read"); errors.Is(err, identity.ErrForbidden) {
		return sections, count, nil
	} else if err != nil {
		return nil, 0, err
	}
	type cardExport struct {
		ID                 int64           `json:"id"`
		Name               string          `json:"name"`
		Currency           string          `json:"currency"`
		OpeningAmountMinor int64           `json:"openingAmountMinor,string"`
		OpeningOn          string          `json:"openingOn"`
		OpeningReference   string          `json:"openingReference"`
		OpeningReason      string          `json:"openingReason"`
		EvidenceFileID     string          `json:"evidenceFileId,omitempty"`
		EvidenceAvailable  *bool           `json:"evidenceAvailable,omitempty"`
		EvidenceFile       *EvidenceFile   `json:"evidenceFile,omitempty"`
		CreatedBy          identity.UserID `json:"createdBy"`
		CreatedAt          string          `json:"createdAt"`
		Revision           int64           `json:"revision"`
		evidenceKey        int64
	}
	type correctionExport struct {
		ID          int64           `json:"id"`
		CardID      int64           `json:"cardId"`
		AmountMinor int64           `json:"amountMinor,string"`
		EffectiveOn string          `json:"effectiveOn"`
		Reason      string          `json:"reason"`
		CreatedBy   identity.UserID `json:"createdBy"`
		CreatedAt   string          `json:"createdAt"`
	}
	cards := []cardExport{}
	rows, err := tx.QueryContext(ctx, `SELECT id,name,currency,opening_amount_minor,opening_on,opening_reference,opening_reason,evidence_file_id,created_by,created_at,revision FROM finance_cards WHERE workspace_id=$1 ORDER BY id LIMIT $2`, workspace, limit-count)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var card cardExport
		var evidence sql.NullInt64
		if err := rows.Scan(&card.ID, &card.Name, &card.Currency, &card.OpeningAmountMinor, &card.OpeningOn, &card.OpeningReference, &card.OpeningReason, &evidence, &card.CreatedBy, &card.CreatedAt, &card.Revision); err != nil {
			rows.Close()
			return nil, 0, err
		}
		if evidence.Valid {
			card.evidenceKey = evidence.Int64
		}
		cards = append(cards, card)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	count += len(cards)
	if count >= limit {
		return nil, count, nil
	}
	for i := range cards {
		if cards[i].evidenceKey == 0 {
			continue
		}
		available, err := s.cardEvidenceStatus(ctx, tx, actor, workspace, cards[i].evidenceKey)
		if err != nil {
			return nil, 0, err
		}
		cards[i].EvidenceAvailable = &available
		if available {
			file, err := evidenceFileDetails(ctx, tx, workspace, cards[i].evidenceKey)
			if err != nil {
				return nil, 0, err
			}
			if file != nil {
				cards[i].EvidenceFileID = file.ID
				cards[i].EvidenceFile = file
			} else {
				unavailable := false
				cards[i].EvidenceAvailable = &unavailable
			}
		}
	}
	corrections := []correctionExport{}
	rows, err = tx.QueryContext(ctx, `SELECT id,card_id,amount_minor,effective_on,reason,created_by,created_at FROM finance_card_corrections WHERE workspace_id=$1 ORDER BY id LIMIT $2`, workspace, limit-count)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var correction correctionExport
		if err := rows.Scan(&correction.ID, &correction.CardID, &correction.AmountMinor, &correction.EffectiveOn, &correction.Reason, &correction.CreatedBy, &correction.CreatedAt); err != nil {
			rows.Close()
			return nil, 0, err
		}
		corrections = append(corrections, correction)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	count += len(corrections)
	if count >= limit {
		return nil, count, nil
	}
	if sections == nil {
		sections = map[string]any{}
	}
	sections["financeCards"] = cards
	sections["financeCardCorrections"] = corrections
	count, err = s.exportCardStatements(ctx, tx, actor, workspace, sections, count, limit)
	if err != nil {
		return nil, 0, err
	}
	if count >= limit {
		return nil, count, nil
	}
	if err := s.payableAccess(ctx, tx, actor, workspace, "payables:read"); errors.Is(err, identity.ErrForbidden) {
		return sections, count, nil
	} else if err != nil {
		return nil, 0, err
	}
	type purchaseExport struct {
		ID           int64           `json:"id"`
		CardID       int64           `json:"cardId"`
		PayableID    int64           `json:"payableId"`
		AmountMinor  int64           `json:"amountMinor,string"`
		Currency     string          `json:"currency"`
		EffectiveOn  string          `json:"effectiveOn"`
		Reference    string          `json:"reference"`
		Reason       string          `json:"reason"`
		CreatedAt    string          `json:"createdAt"`
		CorrectionOf *int64          `json:"correctionOf,omitempty"`
		CreatedBy    identity.UserID `json:"createdBy"`
	}
	purchases := []purchaseExport{}
	rows, err = tx.QueryContext(ctx, `SELECT id,card_id,payable_id,amount_minor,currency,effective_on,reference,correction_of,reason,created_by,created_at FROM finance_card_payable_purchases WHERE workspace_id=$1 ORDER BY id LIMIT $2`, workspace, limit-count)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var purchase purchaseExport
		var correction sql.NullInt64
		if err = rows.Scan(&purchase.ID, &purchase.CardID, &purchase.PayableID, &purchase.AmountMinor, &purchase.Currency, &purchase.EffectiveOn, &purchase.Reference, &correction, &purchase.Reason, &purchase.CreatedBy, &purchase.CreatedAt); err != nil {
			rows.Close()
			return nil, 0, err
		}
		if correction.Valid {
			purchase.CorrectionOf = &correction.Int64
		}
		purchases = append(purchases, purchase)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	if err = rows.Close(); err != nil {
		return nil, 0, err
	}
	count += len(purchases)
	if count >= limit {
		return nil, count, nil
	}
	for _, purchase := range purchases {
		if err = s.payableRelatedAccess(ctx, tx, actor, workspace, purchase.PayableID); err != nil {
			return nil, 0, err
		}
	}
	type creditExport struct {
		ID          int64           `json:"id"`
		CardID      int64           `json:"cardId"`
		PurchaseID  int64           `json:"purchaseId"`
		PayableID   int64           `json:"payableId"`
		SupplierID  int64           `json:"supplierId"`
		Reference   string          `json:"reference"`
		AmountMinor int64           `json:"amountMinor,string"`
		Currency    string          `json:"currency"`
		EffectiveOn string          `json:"effectiveOn"`
		Status      string          `json:"status"`
		Reason      string          `json:"reason"`
		CreatedBy   identity.UserID `json:"createdBy"`
		CreatedAt   string          `json:"createdAt"`
	}
	credits := []creditExport{}
	rows, err = tx.QueryContext(ctx, `SELECT id,card_id,purchase_id,payable_id,supplier_id,reference,amount_minor,currency,effective_on,status,reason,created_by,created_at FROM finance_card_payable_credits WHERE workspace_id=$1 ORDER BY id LIMIT $2`, workspace, limit-count)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var credit creditExport
		if err = rows.Scan(&credit.ID, &credit.CardID, &credit.PurchaseID, &credit.PayableID, &credit.SupplierID, &credit.Reference, &credit.AmountMinor, &credit.Currency, &credit.EffectiveOn, &credit.Status, &credit.Reason, &credit.CreatedBy, &credit.CreatedAt); err != nil {
			rows.Close()
			return nil, 0, err
		}
		credits = append(credits, credit)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	if err = rows.Close(); err != nil {
		return nil, 0, err
	}
	count += len(credits)
	if count >= limit {
		return nil, count, nil
	}
	for _, credit := range credits {
		if err = s.payableRelatedAccess(ctx, tx, actor, workspace, credit.PayableID); err != nil {
			return nil, 0, err
		}
	}
	sections["financeCardPayablePurchases"] = purchases
	sections["financeCardPayableCredits"] = credits
	return sections, count, nil
}
