package inventory

import (
	"context"
	"database/sql"
	"errors"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
)

func (s *Service) CanSell(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) (bool, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	err = s.authorize(ctx, tx, actor, workspace, "inventory:read", "inventory:update", "catalog_entries:read", "prices:read", "currencies:read")
	if errors.Is(err, identity.ErrForbidden) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, tx.Commit()
}

func (s *Service) SaleHistory(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, entry catalog.EntryID) ([]Sale, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = s.authorize(ctx, tx, actor, workspace, "inventory:read", "catalog_entries:read", "prices:read", "currencies:read"); err != nil {
		return nil, err
	}
	if err = entryExists(ctx, tx, workspace, entry, false); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id,movement_id,correction_of,price_id,quantity,listed_price_minor,agreed_price_minor,currency,effective_on,reason FROM inventory_sales WHERE workspace_id=$1 AND entry_id=$2 ORDER BY id DESC`, workspace, entry)
	if err != nil {
		return nil, err
	}
	result := []Sale{}
	for rows.Next() {
		var v Sale
		var correction, listed sql.NullInt64
		if err = rows.Scan(&v.ID, &v.MovementID, &correction, &v.PriceID, &v.Quantity, &listed, &v.AgreedPriceMinor, &v.Currency, &v.EffectiveOn, &v.Reason); err != nil {
			rows.Close()
			return nil, err
		}
		v.EntryID = entry
		if correction.Valid {
			v.CorrectionOf = correction.Int64
		}
		if listed.Valid {
			v.ListedPriceMinor = &listed.Int64
		}
		result = append(result, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	return result, tx.Commit()
}
