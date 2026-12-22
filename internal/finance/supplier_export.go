package finance

import (
	"context"
	"database/sql"
	"errors"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
)

type supplierExportLink struct {
	SupplierID SupplierID       `json:"supplierId"`
	ClientID   clients.ClientID `json:"clientId"`
}

func (s *Service) ExportSection(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, limit int) (map[string]any, int, error) {
	ctx = withReadFeatureAccess(ctx)
	sections, count, err := s.exportAccounts(ctx, tx, actor, workspace, limit)
	if err != nil || count >= limit {
		return sections, count, err
	}
	sections, count, err = s.exportDebts(ctx, tx, actor, workspace, sections, count, limit)
	if err != nil || count >= limit {
		return sections, count, err
	}
	sections, count, err = s.exportCards(ctx, tx, actor, workspace, sections, count, limit)
	if err != nil || count >= limit {
		return sections, count, err
	}
	if err := s.authorize(ctx, tx, actor, workspace, "suppliers:read"); errors.Is(err, identity.ErrForbidden) {
		return sections, count, nil
	} else if err != nil {
		return nil, 0, err
	}
	if sections == nil {
		sections = map[string]any{}
	}
	suppliers := []Supplier{}
	rows, err := tx.QueryContext(ctx, `SELECT `+supplierFields+` FROM suppliers WHERE workspace_id=$1 ORDER BY id LIMIT $2`, workspace, limit-count)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		v, err := scanSupplier(rows)
		if err != nil {
			rows.Close()
			return nil, 0, err
		}
		suppliers = append(suppliers, v)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	count += len(suppliers)
	if count >= limit {
		return nil, count, nil
	}
	links := []supplierExportLink{}
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, "clients:read")
	if err != nil && !errors.Is(err, identity.ErrForbidden) {
		return nil, 0, err
	}
	if err == nil {
		rows, err = tx.QueryContext(ctx, `SELECT l.supplier_id, l.client_id, c.created_by_user_id FROM supplier_client_links l JOIN clients c ON c.id=l.client_id AND c.workspace_id=l.workspace_id WHERE l.workspace_id=$1 ORDER BY l.supplier_id,l.client_id`, workspace)
		if err != nil {
			return nil, 0, err
		}
		for rows.Next() {
			var link supplierExportLink
			var creator sql.NullInt64
			if err := rows.Scan(&link.SupplierID, &link.ClientID, &creator); err != nil {
				rows.Close()
				return nil, 0, err
			}
			if plan.Allows(identity.ResourceAttributes{CreatedBy: identity.UserID(creator.Int64)}) {
				links = append(links, link)
				count++
				if count >= limit {
					break
				}
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, 0, err
		}
		if err := rows.Close(); err != nil {
			return nil, 0, err
		}
		if count >= limit {
			return nil, count, nil
		}
	}
	sections["suppliers"] = suppliers
	sections["supplierClientLinks"] = links
	return s.exportPayables(ctx, tx, actor, workspace, sections, count, limit)
}
