package inventory

import (
	"context"
	"database/sql"
	"errors"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

type costLotExport struct {
	ID               int64           `json:"id"`
	EntryID          catalog.EntryID `json:"entryId"`
	Quantity         int64           `json:"quantity"`
	UnitCostMinor    int64           `json:"unitCostMinor,string"`
	Currency         string          `json:"currency"`
	AcquiredOn       string          `json:"acquiredOn"`
	ConsumedQuantity int64           `json:"consumedQuantity"`
	RecordedOrder    int64           `json:"recordedOrder"`
	CreatedAt        string          `json:"createdAt"`
	CreatedBy        identity.UserID `json:"createdBy"`
}

type costLotSourceExport struct {
	LotID      int64 `json:"lotId"`
	Revision   int64 `json:"revision"`
	MovementID int64 `json:"movementId"`
	Quantity   int64 `json:"quantity"`
}

type costLotRevisionExport struct {
	ID                int64  `json:"id"`
	LotID             int64  `json:"lotId"`
	Revision          int64  `json:"revision"`
	Quantity          int64  `json:"quantity"`
	UnitCostMinor     int64  `json:"unitCostMinor,string"`
	Currency          string `json:"currency"`
	AcquiredOn        string `json:"acquiredOn"`
	EffectiveOn       string `json:"effectiveOn"`
	Reference         string `json:"reference"`
	Reason            string `json:"reason"`
	EvidenceFileID    string `json:"evidenceFileId,omitempty"`
	EvidenceAvailable *bool  `json:"evidenceAvailable,omitempty"`
	evidenceKey       int64
	Attested          bool            `json:"attested"`
	CreatedAt         string          `json:"createdAt"`
	CreatedBy         identity.UserID `json:"createdBy"`
}

func (s *Service) exportCostLots(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, sections map[string]any, count, limit int) (map[string]any, int, error) {
	if err := s.adjustmentAccess(ctx, tx, actor, workspace); errors.Is(err, identity.ErrForbidden) {
		return sections, count, nil
	} else if err != nil {
		return nil, 0, err
	}
	lots := []costLotExport{}
	rows, err := tx.QueryContext(ctx, `SELECT l.id,l.entry_id,l.quantity,l.unit_cost_minor,l.currency,l.acquired_on,l.consumed_quantity,o.id,l.created_at,l.created_by FROM inventory_cost_lots l JOIN inventory_cost_lot_order o ON o.workspace_id=l.workspace_id AND o.entry_id=l.entry_id AND o.source='explicit' AND o.source_id=l.id WHERE l.workspace_id=$1 ORDER BY l.id LIMIT $2`, workspace, limit-count)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var lot costLotExport
		if err = rows.Scan(&lot.ID, &lot.EntryID, &lot.Quantity, &lot.UnitCostMinor, &lot.Currency, &lot.AcquiredOn, &lot.ConsumedQuantity, &lot.RecordedOrder, &lot.CreatedAt, &lot.CreatedBy); err != nil {
			rows.Close()
			return nil, 0, err
		}
		lots = append(lots, lot)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	if err = rows.Close(); err != nil {
		return nil, 0, err
	}
	if len(lots) > 0 {
		if err = s.authorize(ctx, tx, actor, workspace, "currencies:read", "members:read"); err != nil {
			return nil, 0, err
		}
	}
	count += len(lots)
	if count >= limit {
		return nil, count, nil
	}
	revisions := []costLotRevisionExport{}
	rows, err = tx.QueryContext(ctx, `SELECT id,lot_id,revision,quantity,unit_cost_minor,currency,acquired_on,effective_on,reference,reason,evidence_file_id,attested,created_at,created_by FROM inventory_cost_lot_revisions WHERE workspace_id=$1 ORDER BY id LIMIT $2`, workspace, limit-count)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var revision costLotRevisionExport
		var evidence sql.NullInt64
		if err = rows.Scan(&revision.ID, &revision.LotID, &revision.Revision, &revision.Quantity, &revision.UnitCostMinor, &revision.Currency, &revision.AcquiredOn, &revision.EffectiveOn, &revision.Reference, &revision.Reason, &evidence, &revision.Attested, &revision.CreatedAt, &revision.CreatedBy); err != nil {
			rows.Close()
			return nil, 0, err
		}
		if evidence.Valid {
			revision.evidenceKey = evidence.Int64
		}
		revisions = append(revisions, revision)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	if err = rows.Close(); err != nil {
		return nil, 0, err
	}
	count += len(revisions)
	if count >= limit {
		return nil, count, nil
	}
	for i := range revisions {
		if revisions[i].evidenceKey != 0 {
			available, err := s.costEvidenceStatus(ctx, tx, actor, workspace, revisions[i].evidenceKey)
			if err != nil {
				return nil, 0, err
			}
			revisions[i].EvidenceAvailable = &available
			if available {
				revisions[i].EvidenceFileID = id.EncodeKey(id.TypeFile, revisions[i].evidenceKey)
			}
		}
	}
	sources := []costLotSourceExport{}
	rows, err = tx.QueryContext(ctx, `SELECT lot_id,revision,movement_id,quantity FROM inventory_cost_lot_sources WHERE workspace_id=$1 ORDER BY lot_id,revision,movement_id LIMIT $2`, workspace, limit-count)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var source costLotSourceExport
		if err = rows.Scan(&source.LotID, &source.Revision, &source.MovementID, &source.Quantity); err != nil {
			rows.Close()
			return nil, 0, err
		}
		sources = append(sources, source)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	if err = rows.Close(); err != nil {
		return nil, 0, err
	}
	count += len(sources)
	if count >= limit {
		return nil, count, nil
	}
	sections["inventoryCostLots"] = lots
	sections["inventoryCostLotRevisions"] = revisions
	sections["inventoryCostLotSources"] = sources
	return sections, count, nil
}
