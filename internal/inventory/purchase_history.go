package inventory

import (
	"context"
	"database/sql"
	"encoding/json"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
)

func (s *Service) PurchaseHistory(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, entry catalog.EntryID) ([]Purchase, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = s.authorize(ctx, tx, actor, workspace, "inventory:read", "catalog_entries:read"); err != nil {
		return nil, err
	}
	fs := finance.NewService(s.db, s.auth)
	if err = fs.AuthorizeInventoryHistoryInTx(ctx, tx, actor, workspace, 0); err != nil {
		return nil, err
	}
	if err = entryExists(ctx, tx, workspace, entry, false); err != nil {
		return nil, err
	}
	if _, err = stock(ctx, tx, workspace, entry); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT p.result_json,s.name,COALESCE(m.account_id,0),p.payable_id FROM inventory_purchases p JOIN suppliers s ON s.workspace_id=p.workspace_id AND s.id=p.supplier_id LEFT JOIN finance_account_movements m ON m.workspace_id=p.workspace_id AND m.id=p.account_movement_id WHERE p.workspace_id=$1 AND p.entry_id=$2 ORDER BY p.effective_on DESC,p.id DESC`, workspace, entry)
	if err != nil {
		return nil, err
	}
	purchases := []Purchase{}
	for rows.Next() {
		var body, supplier string
		var account, payable int64
		if err = rows.Scan(&body, &supplier, &account, &payable); err != nil {
			rows.Close()
			return nil, err
		}
		var snapshot purchaseSnapshot
		if err = json.Unmarshal([]byte(body), &snapshot); err != nil {
			rows.Close()
			return nil, err
		}
		p := snapshot.purchase()
		p.SupplierName = supplier
		p.AccountID = finance.AccountID(account)
		p.PayableID = payable
		purchases = append(purchases, p)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	for _, p := range purchases {
		if err = fs.AuthorizeInventoryHistoryInTx(ctx, tx, actor, workspace, p.PayableID); err != nil {
			return nil, err
		}
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return purchases, nil
}
