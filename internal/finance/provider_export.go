package finance

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type providerCollectionExport struct {
	ID                     int64           `json:"id,string"`
	ReceivableID           ReceivableID    `json:"receivableId"`
	AmountMinor            int64           `json:"amountMinor,string"`
	Currency               string          `json:"currency"`
	CollectedOn            string          `json:"collectedOn"`
	Provider               string          `json:"provider"`
	ProviderAccount        string          `json:"providerAccount"`
	ProviderEnvironment    string          `json:"providerEnvironment"`
	ProviderObjectType     string          `json:"providerObjectType"`
	ProviderReference      string          `json:"providerReference"`
	Reason                 string          `json:"reason"`
	SettlementID           *int64          `json:"settlementId,string,omitempty"`
	CreatedBy              identity.UserID `json:"createdBy"`
	CreatedAt              string          `json:"createdAt"`
	ReconciliationRequired bool            `json:"reconciliationRequired"`
}

type providerSettlementExport struct {
	ID                     int64           `json:"id,string"`
	AccountID              AccountID       `json:"accountId"`
	MovementID             MovementID      `json:"movementId"`
	GrossMinor             int64           `json:"grossMinor,string"`
	FeeMinor               int64           `json:"feeMinor,string"`
	AdjustmentMinor        int64           `json:"adjustmentMinor,string"`
	NetMinor               int64           `json:"netMinor,string"`
	Currency               string          `json:"currency"`
	SettledOn              string          `json:"settledOn"`
	Reference              string          `json:"reference"`
	Reason                 string          `json:"reason"`
	CreatedBy              identity.UserID `json:"createdBy"`
	CreatedAt              string          `json:"createdAt"`
	ReconciliationRequired bool            `json:"reconciliationRequired"`
}

func (s providerSettlementExport) MarshalJSON() ([]byte, error) {
	type settlement providerSettlementExport
	var gross, fee, adjustment, net *int64
	if !s.ReconciliationRequired {
		gross, fee, adjustment, net = &s.GrossMinor, &s.FeeMinor, &s.AdjustmentMinor, &s.NetMinor
	}
	return json.Marshal(struct {
		settlement
		GrossMinor      *int64 `json:"grossMinor,string,omitempty"`
		FeeMinor        *int64 `json:"feeMinor,string,omitempty"`
		AdjustmentMinor *int64 `json:"adjustmentMinor,string,omitempty"`
		NetMinor        *int64 `json:"netMinor,string,omitempty"`
	}{settlement(s), gross, fee, adjustment, net})
}

type providerSettlementLineExport struct {
	ID             int64                    `json:"id,string"`
	SettlementID   int64                    `json:"settlementId,string"`
	Kind           string                   `json:"kind"`
	AmountMinor    int64                    `json:"amountMinor,string"`
	Category       string                   `json:"category"`
	CategoryID     *transactions.CategoryID `json:"categoryId,omitempty"`
	Classification string                   `json:"classification"`
	Reference      string                   `json:"reference"`
}

type providerRefundExport struct {
	ID                     int64           `json:"id,string"`
	CollectionID           int64           `json:"collectionId,string"`
	AccountID              *AccountID      `json:"accountId,string,omitempty"`
	MovementID             *MovementID     `json:"movementId,string,omitempty"`
	AmountMinor            int64           `json:"amountMinor,string"`
	Currency               string          `json:"currency"`
	EffectiveOn            string          `json:"effectiveOn"`
	Reference              string          `json:"reference"`
	Reason                 string          `json:"reason"`
	CreatedBy              identity.UserID `json:"createdBy"`
	CreatedAt              string          `json:"createdAt"`
	ReconciliationRequired bool            `json:"reconciliationRequired"`
}

type stripeEvidenceFileExport struct {
	ID           int64   `json:"id,string"`
	OriginalName string  `json:"originalName"`
	DetectedMIME *string `json:"detectedMime,omitempty"`
	Size         int64   `json:"size"`
}

type stripeCollectionAttestationExport struct {
	ID                 int64                     `json:"id,string"`
	CollectionID       int64                     `json:"collectionId,string"`
	ReceivableID       ReceivableID              `json:"receivableId"`
	AmountMinor        int64                     `json:"amountMinor,string"`
	EvidenceReference  string                    `json:"evidenceReference"`
	Reason             string                    `json:"reason"`
	FileID             *int64                    `json:"fileId,string,omitempty"`
	EvidenceAvailable  *bool                     `json:"evidenceAvailable,omitempty"`
	File               *stripeEvidenceFileExport `json:"file,omitempty"`
	ActorID            identity.UserID           `json:"actorId"`
	CreatedAt          string                    `json:"createdAt"`
	EvidenceEventRowID *int64                    `json:"evidenceEventRowId,string,omitempty"`
	EvidenceEventID    *string                   `json:"evidenceEventId,omitempty"`
}

func (s *Service) exportProviderSettlements(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, limit int) (map[string]any, int, error) {
	scope, err := s.receivableScope(ctx, tx, actor, workspace)
	if err != nil {
		return nil, 0, err
	}
	all, own, err := s.receivableTransactionScope(ctx, tx, actor, workspace)
	if err != nil {
		return nil, 0, err
	}
	collections := []providerCollectionExport{}
	settlements := []providerSettlementExport{}
	lines := []providerSettlementLineExport{}
	args := append(scope, all, own, limit)
	rows, err := tx.QueryContext(ctx, `SELECT c.id,c.receivable_id,c.amount_minor,c.currency,c.collected_on,c.provider,c.provider_account,c.provider_environment,c.provider_object_type,c.provider_reference,c.reason,c.settlement_id,c.created_by,c.created_at FROM finance_provider_collections c JOIN finance_receivables r ON r.workspace_id=c.workspace_id AND r.id=c.receivable_id WHERE c.workspace_id=$1 AND `+receivableVisible+` AND ($7 OR ($8 AND c.created_by=$2)) ORDER BY c.id LIMIT $9`, args...)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var value providerCollectionExport
		var settlement sql.NullInt64
		if err := rows.Scan(&value.ID, &value.ReceivableID, &value.AmountMinor, &value.Currency, &value.CollectedOn, &value.Provider, &value.ProviderAccount, &value.ProviderEnvironment, &value.ProviderObjectType, &value.ProviderReference, &value.Reason, &settlement, &value.CreatedBy, &value.CreatedAt); err != nil {
			rows.Close()
			return nil, 0, err
		}
		if settlement.Valid {
			value.SettlementID = &settlement.Int64
		}
		collections = append(collections, value)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	for i := range collections {
		err := requireStripeCollectionEvidence(ctx, tx, workspace, collections[i].ReceivableID)
		if err != nil && !errors.Is(err, ErrConflict) {
			return nil, 0, err
		}
		collections[i].ReconciliationRequired = errors.Is(err, ErrConflict)
	}
	total := len(collections)
	if total >= limit {
		return nil, total, nil
	}
	rows, err = tx.QueryContext(ctx, `SELECT id,account_id,movement_id,gross_minor,fee_minor,adjustment_minor,net_minor,currency,settled_on,reference,reason,created_by,created_at FROM finance_provider_settlements WHERE workspace_id=$1 ORDER BY id LIMIT $2`, workspace, limit-total)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var value providerSettlementExport
		if err := rows.Scan(&value.ID, &value.AccountID, &value.MovementID, &value.GrossMinor, &value.FeeMinor, &value.AdjustmentMinor, &value.NetMinor, &value.Currency, &value.SettledOn, &value.Reference, &value.Reason, &value.CreatedBy, &value.CreatedAt); err != nil {
			rows.Close()
			return nil, 0, err
		}
		settlements = append(settlements, value)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	for i := range settlements {
		rows, err = tx.QueryContext(ctx, `SELECT DISTINCT receivable_id FROM finance_provider_collections WHERE workspace_id=$1 AND settlement_id=$2`, workspace, settlements[i].ID)
		if err != nil {
			return nil, 0, err
		}
		var receivableIDs []ReceivableID
		for rows.Next() {
			var id ReceivableID
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return nil, 0, err
			}
			receivableIDs = append(receivableIDs, id)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, 0, err
		}
		if err := rows.Close(); err != nil {
			return nil, 0, err
		}
		for _, id := range receivableIDs {
			err := requireStripeCollectionEvidence(ctx, tx, workspace, id)
			if err != nil && !errors.Is(err, ErrConflict) {
				return nil, 0, err
			}
			settlements[i].ReconciliationRequired = settlements[i].ReconciliationRequired || errors.Is(err, ErrConflict)
		}
	}
	total += len(settlements)
	if total >= limit {
		return nil, total, nil
	}
	rows, err = tx.QueryContext(ctx, `SELECT id,settlement_id,kind,amount_minor,category,category_id,classification,reference FROM finance_provider_settlement_lines WHERE workspace_id=$1 ORDER BY id LIMIT $2`, workspace, limit-total)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var value providerSettlementLineExport
		var categoryID sql.NullInt64
		if err := rows.Scan(&value.ID, &value.SettlementID, &value.Kind, &value.AmountMinor, &value.Category, &categoryID, &value.Classification, &value.Reference); err != nil {
			rows.Close()
			return nil, 0, err
		}
		if categoryID.Valid {
			id := transactions.CategoryID(categoryID.Int64)
			value.CategoryID = &id
		}
		lines = append(lines, value)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	total += len(lines)
	if total >= limit {
		return nil, total, nil
	}
	attestations := []stripeCollectionAttestationExport{}
	rows, err = tx.QueryContext(ctx, `SELECT a.id,a.collection_id,c.receivable_id,a.amount_minor,a.evidence_reference,a.reason,a.file_id,a.actor_id,a.created_at,a.evidence_event_row_id,e.event_id
		FROM finance_stripe_collection_attestations a
		JOIN finance_provider_collections c ON c.workspace_id=a.workspace_id AND c.id=a.collection_id
		JOIN finance_receivables r ON r.workspace_id=c.workspace_id AND r.id=c.receivable_id
		LEFT JOIN finance_stripe_events e ON e.workspace_id=a.workspace_id AND e.id=a.evidence_event_row_id
		WHERE a.workspace_id=$1 AND `+receivableVisible+` AND ($7 OR ($8 AND c.created_by=$2))
		ORDER BY a.id LIMIT $9`, append(scope, all, own, limit-total)...)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var value stripeCollectionAttestationExport
		var file, watermark sql.NullInt64
		var event sql.NullString
		if err := rows.Scan(&value.ID, &value.CollectionID, &value.ReceivableID, &value.AmountMinor, &value.EvidenceReference, &value.Reason, &file, &value.ActorID, &value.CreatedAt, &watermark, &event); err != nil {
			rows.Close()
			return nil, 0, err
		}
		if file.Valid {
			value.FileID = &file.Int64
		}
		if watermark.Valid {
			value.EvidenceEventRowID = &watermark.Int64
		}
		if event.Valid {
			value.EvidenceEventID = &event.String
		}
		attestations = append(attestations, value)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	total += len(attestations)
	if total >= limit {
		return nil, total, nil
	}
	for i := range attestations {
		if _, err := s.providerReceivable(ctx, tx, actor, workspace, attestations[i].ReceivableID); err != nil {
			return nil, 0, err
		}
		if attestations[i].FileID != nil {
			available, err := s.cardEvidenceStatus(ctx, tx, actor, workspace, *attestations[i].FileID)
			if err != nil {
				return nil, 0, err
			}
			attestations[i].EvidenceAvailable = &available
			if !available {
				attestations[i].FileID = nil
			} else {
				file := stripeEvidenceFileExport{ID: *attestations[i].FileID}
				var mime sql.NullString
				if err := tx.QueryRowContext(ctx, `SELECT original_name,detected_mime,size FROM files WHERE workspace_id=$1 AND id=$2 AND status='ready'`, workspace, file.ID).Scan(&file.OriginalName, &mime, &file.Size); err != nil {
					return nil, 0, err
				}
				if mime.Valid {
					file.DetectedMIME = &mime.String
				}
				attestations[i].File = &file
			}
		}
	}
	refunds := []providerRefundExport{}
	type refundSource struct {
		receivableID ReceivableID
		settlementID sql.NullInt64
	}
	sources := []refundSource{}
	rows, err = tx.QueryContext(ctx, `SELECT f.id,f.collection_id,f.account_id,f.movement_id,f.amount_minor,f.currency,f.effective_on,f.reference,f.reason,f.created_by,f.created_at,c.receivable_id,c.settlement_id
		FROM finance_provider_refunds f
		JOIN finance_provider_collections c ON c.workspace_id=f.workspace_id AND c.id=f.collection_id
		JOIN finance_receivables r ON r.workspace_id=c.workspace_id AND r.id=c.receivable_id
		WHERE f.workspace_id=$1 AND `+receivableVisible+` AND ($7 OR ($8 AND c.created_by=$2 AND f.created_by=$2))
		ORDER BY f.id LIMIT $9`, append(scope, all, own, limit-total)...)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var value providerRefundExport
		var source refundSource
		var account, movement sql.NullInt64
		if err := rows.Scan(&value.ID, &value.CollectionID, &account, &movement, &value.AmountMinor, &value.Currency, &value.EffectiveOn, &value.Reference, &value.Reason, &value.CreatedBy, &value.CreatedAt, &source.receivableID, &source.settlementID); err != nil {
			rows.Close()
			return nil, 0, err
		}
		if account.Valid {
			id := AccountID(account.Int64)
			value.AccountID = &id
		}
		if movement.Valid {
			id := MovementID(movement.Int64)
			value.MovementID = &id
		}
		refunds = append(refunds, value)
		sources = append(sources, source)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	total += len(refunds)
	if total >= limit {
		return nil, total, nil
	}
	for i, source := range sources {
		if _, err := s.providerReceivable(ctx, tx, actor, workspace, source.receivableID); err != nil {
			return nil, 0, err
		}
		err := requireStripeCollectionEvidence(ctx, tx, workspace, source.receivableID)
		if err != nil && !errors.Is(err, ErrConflict) {
			return nil, 0, err
		}
		refunds[i].ReconciliationRequired = errors.Is(err, ErrConflict)
		checkAccount := func(accountID int64) error {
			if err := s.requireKnownSources(ctx, tx, actor, workspace, accountID); err != nil {
				return err
			}
			err := requireAccountStripeEvidence(ctx, tx, workspace, accountID)
			if err != nil && !errors.Is(err, ErrConflict) {
				return err
			}
			refunds[i].ReconciliationRequired = refunds[i].ReconciliationRequired || errors.Is(err, ErrConflict)
			return nil
		}
		var checkedAccount int64
		if refunds[i].AccountID != nil {
			checkedAccount = int64(*refunds[i].AccountID)
			if err := checkAccount(checkedAccount); err != nil {
				return nil, 0, err
			}
		}
		if source.settlementID.Valid {
			var accountID int64
			if err := tx.QueryRowContext(ctx, `SELECT account_id FROM finance_provider_settlements WHERE workspace_id=$1 AND id=$2`, workspace, source.settlementID.Int64).Scan(&accountID); err != nil {
				return nil, 0, err
			}
			if accountID != checkedAccount {
				if err := checkAccount(accountID); err != nil {
					return nil, 0, err
				}
			}
		}
		if refunds[i].ReconciliationRequired {
			refunds[i].AccountID, refunds[i].MovementID = nil, nil
		}
	}
	return map[string]any{"financeProviderCollections": collections, "financeProviderSettlements": settlements, "financeProviderSettlementLines": lines, "financeStripeCollectionAttestations": attestations, "financeProviderRefunds": refunds}, total, nil
}
