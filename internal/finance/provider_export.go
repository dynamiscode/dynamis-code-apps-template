package finance

import (
	"context"
	"database/sql"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type providerCollectionExport struct {
	ID                  int64           `json:"id,string"`
	ReceivableID        ReceivableID    `json:"receivableId"`
	AmountMinor         int64           `json:"amountMinor,string"`
	Currency            string          `json:"currency"`
	CollectedOn         string          `json:"collectedOn"`
	Provider            string          `json:"provider"`
	ProviderAccount     string          `json:"providerAccount"`
	ProviderEnvironment string          `json:"providerEnvironment"`
	ProviderObjectType  string          `json:"providerObjectType"`
	ProviderReference   string          `json:"providerReference"`
	Reason              string          `json:"reason"`
	SettlementID        *int64          `json:"settlementId,string,omitempty"`
	CreatedBy           identity.UserID `json:"createdBy"`
	CreatedAt           string          `json:"createdAt"`
}

type providerSettlementExport struct {
	ID              int64           `json:"id,string"`
	AccountID       AccountID       `json:"accountId"`
	MovementID      MovementID      `json:"movementId"`
	GrossMinor      int64           `json:"grossMinor,string"`
	FeeMinor        int64           `json:"feeMinor,string"`
	AdjustmentMinor int64           `json:"adjustmentMinor,string"`
	NetMinor        int64           `json:"netMinor,string"`
	Currency        string          `json:"currency"`
	SettledOn       string          `json:"settledOn"`
	Reference       string          `json:"reference"`
	Reason          string          `json:"reason"`
	CreatedBy       identity.UserID `json:"createdBy"`
	CreatedAt       string          `json:"createdAt"`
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
	return map[string]any{"financeProviderCollections": collections, "financeProviderSettlements": settlements, "financeProviderSettlementLines": lines}, total, nil
}
