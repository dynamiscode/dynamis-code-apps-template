package inventory

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"sort"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type LotSourceInput struct {
	MovementID int64 `json:"movementId"`
	Quantity   int64 `json:"quantity"`
}

type CostSource struct {
	MovementID        int64  `json:"movementId"`
	Kind              string `json:"kind"`
	EffectiveOn       string `json:"effectiveOn"`
	Reason            string `json:"reason"`
	Quantity          int64  `json:"quantity"`
	AvailableQuantity int64  `json:"availableQuantity"`
}

type CostLotInput struct {
	Quantity                                                                int64
	UnitCost, Currency, Locale, AcquiredOn, Reason, Reference, OperationKey string
	EvidenceFileID                                                          int64
	Attested                                                                bool
	ExpectedRevision                                                        int64
	Sources                                                                 []LotSourceInput
}

type CostLotCorrectionInput struct {
	Quantity                                                                int64
	UnitCost, Currency, Locale, AcquiredOn, Reason, Reference, OperationKey string
	EvidenceFileID                                                          int64
	Attested                                                                bool
	ExpectedRevision                                                        int64
	EffectiveOn                                                             string
	Sources                                                                 []LotSourceInput
}

type CostLot struct {
	ID                int64            `json:"id"`
	EntryID           catalog.EntryID  `json:"entryId"`
	Quantity          int64            `json:"quantity"`
	UnitCostMinor     int64            `json:"unitCostMinor,string"`
	Currency          string           `json:"currency"`
	AcquiredOn        string           `json:"acquiredOn"`
	Reference         string           `json:"reference"`
	Reason            string           `json:"reason"`
	CreatedAt         string           `json:"createdAt"`
	EvidenceFileID    int64            `json:"evidenceFileId"`
	EvidenceAvailable *bool            `json:"evidenceAvailable,omitempty"`
	Sources           []LotSourceInput `json:"sources"`
}

type CostLots struct {
	UncostedQuantity int64               `json:"uncostedQuantity"`
	Stock            Stock               `json:"stock"`
	Lots             []CostLot           `json:"lots"`
	Sources          []CostSource        `json:"sources"`
	Currencies       []currency.Currency `json:"-"`
}

type costLotSnapshot struct {
	*costLotSnapshotFields
	EntryID int64 `json:"entryId"`
}

type costLotSnapshotFields CostLot

func (s *Service) costEvidenceStatus(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, fileID int64) (bool, error) {
	if fileID <= 0 {
		return false, nil
	}
	if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspace, "files:read"); err != nil {
		if errors.Is(err, identity.ErrForbidden) || errors.Is(err, identity.ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	var exists bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM files WHERE workspace_id=$1 AND id=$2 AND status='ready')`, workspace, fileID).Scan(&exists)
	return exists, err
}

// costCapacity returns the smallest uncosted balance from today through all scheduled movements.
func costCapacity(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, entry catalog.EntryID, day string) (int64, error) {
	var capacity int64
	err := tx.QueryRowContext(ctx, `SELECT MIN(
		COALESCE((SELECT SUM(m.quantity) FROM inventory_movements m WHERE m.workspace_id=$1 AND m.entry_id=$2 AND m.effective_on<=dates.day),0)
		- COALESCE((SELECT SUM(p.quantity-p.consumed_quantity) FROM inventory_purchase_lots p WHERE p.workspace_id=$1 AND p.entry_id=$2 AND p.effective_on<=dates.day),0)
		- COALESCE((SELECT SUM(l.quantity-l.consumed_quantity) FROM inventory_cost_lots l WHERE l.workspace_id=$1 AND l.entry_id=$2),0))
		FROM (SELECT $3 AS day UNION SELECT effective_on FROM inventory_movements WHERE workspace_id=$1 AND entry_id=$2 AND effective_on>$3) dates`, workspace, entry, day).Scan(&capacity)
	return capacity, err
}

func (s *Service) GetCostLots(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, entry catalog.EntryID) (CostLots, error) {
	var result CostLots
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	if err = s.adjustmentAccess(ctx, tx, actor, workspace); err != nil {
		return result, err
	}
	if err = s.authorize(ctx, tx, actor, workspace, "currencies:read"); err != nil {
		return result, err
	}
	if err = entryExists(ctx, tx, workspace, entry, false); err != nil {
		return result, err
	}
	var lockedRevision int64
	err = tx.QueryRowContext(ctx, `UPDATE inventory_stock SET revision=revision WHERE workspace_id=$1 AND entry_id=$2 RETURNING revision`, workspace, entry).Scan(&lockedRevision)
	if errors.Is(err, sql.ErrNoRows) {
		return result, ErrNotTracked
	}
	if err != nil {
		return result, err
	}
	if result.Stock, err = stock(ctx, tx, workspace, entry); err != nil {
		return result, err
	}
	if result.Currencies, err = currency.List(ctx, tx, workspace); err != nil {
		return CostLots{}, err
	}
	validCurrencies := result.Currencies[:0]
	for _, configured := range result.Currencies {
		if transactions.CurrencyAvailable(configured) {
			validCurrencies = append(validCurrencies, configured)
		}
	}
	result.Currencies = validCurrencies
	day, err := today(ctx, tx, workspace)
	if err != nil {
		return result, err
	}
	var valued int64
	if err = tx.QueryRowContext(ctx, `SELECT COALESCE((SELECT SUM(quantity-consumed_quantity) FROM inventory_purchase_lots WHERE workspace_id=$1 AND entry_id=$2 AND effective_on<=$3),0)+COALESCE((SELECT SUM(l.quantity-l.consumed_quantity) FROM inventory_cost_lots l WHERE l.workspace_id=$1 AND l.entry_id=$2 AND l.quantity=(SELECT COALESCE(SUM(s.quantity),0) FROM inventory_cost_lot_sources s WHERE s.workspace_id=l.workspace_id AND s.lot_id=l.id AND s.revision=(SELECT MAX(r.revision) FROM inventory_cost_lot_revisions r WHERE r.workspace_id=l.workspace_id AND r.lot_id=l.id))),0)`, workspace, entry, day).Scan(&valued); err != nil {
		return result, err
	}
	result.UncostedQuantity = result.Stock.Quantity - valued
	if result.UncostedQuantity < 0 {
		return CostLots{}, ErrConflict
	}
	rows, err := tx.QueryContext(ctx, `SELECT l.id,l.entry_id,l.quantity,l.unit_cost_minor,l.currency,l.acquired_on,r.reference,r.reason,l.created_at,COALESCE(r.evidence_file_id,0) FROM inventory_cost_lots l JOIN inventory_cost_lot_revisions r ON r.workspace_id=l.workspace_id AND r.lot_id=l.id AND r.revision=(SELECT MAX(r2.revision) FROM inventory_cost_lot_revisions r2 WHERE r2.workspace_id=l.workspace_id AND r2.lot_id=l.id) WHERE l.workspace_id=$1 AND l.entry_id=$2 ORDER BY l.acquired_on,l.created_at,l.id`, workspace, entry)
	if err != nil {
		return result, err
	}
	result.Lots = []CostLot{}
	for rows.Next() {
		var lot CostLot
		if err = rows.Scan(&lot.ID, &lot.EntryID, &lot.Quantity, &lot.UnitCostMinor, &lot.Currency, &lot.AcquiredOn, &lot.Reference, &lot.Reason, &lot.CreatedAt, &lot.EvidenceFileID); err != nil {
			rows.Close()
			return CostLots{}, err
		}
		result.Lots = append(result.Lots, lot)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return CostLots{}, err
	}
	for i := range result.Lots {
		result.Lots[i].Sources = []LotSourceInput{}
		sourceRows, e := tx.QueryContext(ctx, `SELECT movement_id,quantity FROM inventory_cost_lot_sources WHERE workspace_id=$1 AND lot_id=$2 AND revision=(SELECT MAX(revision) FROM inventory_cost_lot_revisions WHERE workspace_id=$1 AND lot_id=$2) ORDER BY movement_id`, workspace, result.Lots[i].ID)
		if e != nil {
			return CostLots{}, e
		}
		for sourceRows.Next() {
			var source LotSourceInput
			if e = sourceRows.Scan(&source.MovementID, &source.Quantity); e != nil {
				sourceRows.Close()
				return CostLots{}, e
			}
			result.Lots[i].Sources = append(result.Lots[i].Sources, source)
		}
		e = sourceRows.Err()
		sourceRows.Close()
		if e != nil {
			return CostLots{}, e
		}
		if result.Lots[i].EvidenceFileID != 0 {
			ok, e := s.costEvidenceStatus(ctx, tx, actor, workspace, result.Lots[i].EvidenceFileID)
			if e != nil {
				return CostLots{}, e
			}
			result.Lots[i].EvidenceAvailable = &ok
			if !ok {
				result.Lots[i].EvidenceFileID = 0
			}
		}
	}
	result.Sources = []CostSource{}
	sourceRows, err := tx.QueryContext(ctx, `SELECT m.id,m.kind,m.effective_on,m.reason,m.quantity,m.quantity-COALESCE((
		SELECT SUM(s.quantity) FROM inventory_cost_lot_sources s
		JOIN inventory_cost_lots l ON l.workspace_id=s.workspace_id AND l.id=s.lot_id
		WHERE s.workspace_id=m.workspace_id AND s.movement_id=m.id
		AND s.revision=(SELECT MAX(r.revision) FROM inventory_cost_lot_revisions r WHERE r.workspace_id=s.workspace_id AND r.lot_id=s.lot_id)),0)
		FROM inventory_movements m WHERE m.workspace_id=$1 AND m.entry_id=$2 AND m.quantity>0 AND m.effective_on<=$3
		AND NOT EXISTS(SELECT 1 FROM inventory_purchases p WHERE p.workspace_id=m.workspace_id AND p.movement_id=m.id)
		AND NOT EXISTS(SELECT 1 FROM inventory_cost_returns ret WHERE ret.workspace_id=m.workspace_id AND ret.movement_id=m.id)
		ORDER BY m.effective_on,m.id`, workspace, entry, day)
	if err != nil {
		return CostLots{}, err
	}
	for sourceRows.Next() {
		var source CostSource
		if err = sourceRows.Scan(&source.MovementID, &source.Kind, &source.EffectiveOn, &source.Reason, &source.Quantity, &source.AvailableQuantity); err != nil {
			sourceRows.Close()
			return CostLots{}, err
		}
		result.Sources = append(result.Sources, source)
	}
	err = sourceRows.Err()
	sourceRows.Close()
	if err != nil {
		return CostLots{}, err
	}
	return result, tx.Commit()
}

func (s *Service) RecordCostLot(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, entry catalog.EntryID, in CostLotInput) (CostLot, error) {
	return s.writeCostLot(ctx, actor, workspace, entry, 0, CostLotCorrectionInput{Quantity: in.Quantity, UnitCost: in.UnitCost, Currency: in.Currency, Locale: in.Locale, AcquiredOn: in.AcquiredOn, Reason: in.Reason, Reference: in.Reference, OperationKey: in.OperationKey, EvidenceFileID: in.EvidenceFileID, Attested: in.Attested, ExpectedRevision: in.ExpectedRevision, Sources: in.Sources})
}

func (s *Service) CorrectCostLot(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, entry catalog.EntryID, lotID int64, in CostLotCorrectionInput) (CostLot, error) {
	if lotID <= 0 || !validDate(in.EffectiveOn) || in.EffectiveOn < in.AcquiredOn {
		return CostLot{}, ErrInvalidInput
	}
	return s.writeCostLot(ctx, actor, workspace, entry, lotID, in)
}

func (s *Service) writeCostLot(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, entry catalog.EntryID, lotID int64, in CostLotCorrectionInput) (CostLot, error) {
	in.Currency = strings.ToUpper(strings.TrimSpace(in.Currency))
	in.Reference = strings.TrimSpace(in.Reference)
	in.Reason = strings.TrimSpace(in.Reason)
	in.OperationKey = strings.TrimSpace(in.OperationKey)
	amount, err := transactions.ParseAmount(in.UnitCost, in.Currency, in.Locale)
	if err != nil || amount <= 0 || in.Quantity <= 0 || amount > math.MaxInt64/in.Quantity || in.ExpectedRevision < 1 || in.EvidenceFileID < 0 || !in.Attested || !validDate(in.AcquiredOn) || !validText(in.Reference, 1000) || !validText(in.Reason, 1000) || !validText(in.OperationKey, 200) {
		return CostLot{}, ErrInvalidInput
	}
	in.Sources = append([]LotSourceInput(nil), in.Sources...)
	sort.Slice(in.Sources, func(i, j int) bool { return in.Sources[i].MovementID < in.Sources[j].MovementID })
	var sourceTotal int64
	for i, source := range in.Sources {
		if source.MovementID <= 0 || source.Quantity <= 0 || source.Quantity > in.Quantity-sourceTotal || (i > 0 && in.Sources[i-1].MovementID == source.MovementID) {
			return CostLot{}, ErrInvalidInput
		}
		sourceTotal += source.Quantity
	}
	if sourceTotal != in.Quantity {
		return CostLot{}, ErrInvalidInput
	}
	in.UnitCost = ""
	in.Locale = ""
	raw, err := json.Marshal(struct {
		Entry  catalog.EntryID
		LotID  int64
		Input  CostLotCorrectionInput
		Amount int64
	}{entry, lotID, in, amount})
	if err != nil {
		return CostLot{}, err
	}
	digest := sha256.Sum256(raw)
	hash := hex.EncodeToString(digest[:])
	for attempt := 0; ; attempt++ {
		lot, e := s.writeCostLotTx(ctx, actor, workspace, entry, lotID, in, amount, hash)
		var state interface{ SQLState() string }
		if attempt >= 2 || !errors.As(e, &state) || (state.SQLState() != "40001" && state.SQLState() != "23505" && state.SQLState() != "40P01") {
			return lot, e
		}
		if err = ctx.Err(); err != nil {
			return CostLot{}, err
		}
	}
}

func (s *Service) writeCostLotTx(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, entry catalog.EntryID, lotID int64, in CostLotCorrectionInput, amount int64, hash string) (CostLot, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return CostLot{}, err
	}
	defer tx.Rollback()
	if err = s.adjustmentAccess(ctx, tx, actor, workspace); err != nil {
		return CostLot{}, err
	}
	if err = s.authorize(ctx, tx, actor, workspace, "currencies:read"); err != nil {
		return CostLot{}, err
	}
	var oldHash, body string
	var creator identity.UserID
	err = tx.QueryRowContext(ctx, `SELECT request_hash,result_json,created_by FROM inventory_cost_lot_revisions WHERE workspace_id=$1 AND operation_key=$2`, workspace, in.OperationKey).Scan(&oldHash, &body, &creator)
	if err == nil {
		if oldHash != hash || creator != actor.UserID {
			return CostLot{}, ErrConflict
		}
		var lot CostLot
		snapshot := costLotSnapshot{costLotSnapshotFields: (*costLotSnapshotFields)(&lot)}
		if err = json.Unmarshal([]byte(body), &snapshot); err != nil {
			return CostLot{}, err
		}
		lot.EntryID = catalog.EntryID(snapshot.EntryID)
		if lot.EvidenceFileID != 0 {
			ok, e := s.costEvidenceStatus(ctx, tx, actor, workspace, lot.EvidenceFileID)
			if e != nil {
				return CostLot{}, e
			}
			if !ok {
				return CostLot{}, identity.ErrForbidden
			}
			lot.EvidenceAvailable = &ok
		}
		return lot, tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return CostLot{}, err
	}
	if err = entryExists(ctx, tx, workspace, entry, true); err != nil {
		return CostLot{}, err
	}
	if in.EvidenceFileID != 0 {
		ok, e := s.costEvidenceStatus(ctx, tx, actor, workspace, in.EvidenceFileID)
		if e != nil {
			return CostLot{}, e
		}
		if !ok {
			return CostLot{}, identity.ErrNotFound
		}
	}
	currencies, err := currency.List(ctx, tx, workspace)
	if err != nil {
		return CostLot{}, err
	}
	enabled := false
	for _, c := range currencies {
		if c.Code == in.Currency && transactions.CurrencyAvailable(c) {
			enabled = true
			break
		}
	}
	if !enabled {
		return CostLot{}, ErrInvalidInput
	}
	day, err := today(ctx, tx, workspace)
	if err != nil {
		return CostLot{}, err
	}
	if in.AcquiredOn > day || (lotID != 0 && in.EffectiveOn > day) {
		return CostLot{}, ErrInvalidInput
	}
	var revision int64
	err = tx.QueryRowContext(ctx, `UPDATE inventory_stock SET revision=revision WHERE workspace_id=$1 AND entry_id=$2 RETURNING revision`, workspace, entry).Scan(&revision)
	if errors.Is(err, sql.ErrNoRows) {
		return CostLot{}, ErrNotTracked
	}
	if err != nil {
		return CostLot{}, err
	}
	if revision != in.ExpectedRevision {
		return CostLot{}, ErrConflict
	}
	var used bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM inventory_movements WHERE workspace_id=$1 AND operation_key=$2)`, workspace, in.OperationKey).Scan(&used); err != nil {
		return CostLot{}, err
	}
	if used {
		return CostLot{}, ErrConflict
	}
	var oldQuantity, consumed, lotRevision int64
	var created string
	if lotID != 0 {
		err = tx.QueryRowContext(ctx, `SELECT quantity,consumed_quantity,created_at FROM inventory_cost_lots WHERE workspace_id=$1 AND entry_id=$2 AND id=$3`, workspace, entry, lotID).Scan(&oldQuantity, &consumed, &created)
		if errors.Is(err, sql.ErrNoRows) {
			return CostLot{}, identity.ErrNotFound
		}
		if err != nil {
			return CostLot{}, err
		}
		if consumed != 0 {
			return CostLot{}, ErrConflict
		}
		var originalAcquiredOn string
		if err = tx.QueryRowContext(ctx, `SELECT acquired_on FROM inventory_cost_lot_revisions WHERE workspace_id=$1 AND lot_id=$2 AND revision=1`, workspace, lotID).Scan(&originalAcquiredOn); err != nil {
			return CostLot{}, err
		}
		if in.EffectiveOn < originalAcquiredOn {
			return CostLot{}, ErrInvalidInput
		}
		var uncertain bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM inventory_movements WHERE workspace_id=$1 AND entry_id=$2 AND quantity<0 AND (effective_on>=$3 OR effective_on>=$4))`, workspace, entry, originalAcquiredOn, in.AcquiredOn).Scan(&uncertain); err != nil {
			return CostLot{}, err
		}
		if uncertain {
			return CostLot{}, ErrConflict
		}
		if err = tx.QueryRowContext(ctx, `SELECT MAX(revision) FROM inventory_cost_lot_revisions WHERE workspace_id=$1 AND lot_id=$2`, workspace, lotID).Scan(&lotRevision); err != nil {
			return CostLot{}, err
		}
	}
	firstClaimOn := in.AcquiredOn
	if lotID != 0 {
		firstClaimOn = in.EffectiveOn
	}
	for _, source := range in.Sources {
		var available int64
		// The new revision wins from its first eligible date. Existing claims can
		// increase only when a revision attributing this source becomes eligible.
		err = tx.QueryRowContext(ctx, `WITH movement AS (
			SELECT m.quantity, CASE WHEN m.effective_on>$6 THEN m.effective_on ELSE $6 END AS first_day
			FROM inventory_movements m WHERE m.workspace_id=$1 AND m.entry_id=$2 AND m.id=$3 AND m.quantity>0 AND m.effective_on<=$5
			AND NOT EXISTS(SELECT 1 FROM inventory_purchases p WHERE p.workspace_id=m.workspace_id AND p.movement_id=m.id)
			AND NOT EXISTS(SELECT 1 FROM inventory_cost_returns ret WHERE ret.workspace_id=m.workspace_id AND ret.movement_id=m.id)
		), claims AS (
			SELECT s.lot_id,s.revision,s.quantity,CASE WHEN r.revision=1 THEN r.acquired_on ELSE r.effective_on END AS starts_on
			FROM inventory_cost_lot_sources s JOIN inventory_cost_lot_revisions r
			ON r.workspace_id=s.workspace_id AND r.lot_id=s.lot_id AND r.revision=s.revision
			WHERE s.workspace_id=$1 AND s.entry_id=$2 AND s.movement_id=$3 AND s.lot_id<>$4
		), dates AS (
			SELECT first_day AS day FROM movement
			UNION SELECT starts_on FROM claims,movement WHERE starts_on>first_day
		)
		SELECT m.quantity-(SELECT MAX(COALESCE((
			SELECT SUM(c.quantity) FROM claims c WHERE c.revision=(
				SELECT MAX(r.revision) FROM inventory_cost_lot_revisions r WHERE r.workspace_id=$1 AND r.lot_id=c.lot_id
				AND ((r.revision=1 AND r.acquired_on<=dates.day) OR (r.revision>1 AND r.effective_on<=dates.day)))
		),0)) FROM dates) FROM movement m`,
			workspace, entry, source.MovementID, lotID, day, firstClaimOn).Scan(&available)
		if errors.Is(err, sql.ErrNoRows) {
			return CostLot{}, ErrInvalidInput
		}
		if err != nil {
			return CostLot{}, err
		}
		if source.Quantity > available {
			return CostLot{}, ErrConflict
		}
	}
	capacity, err := costCapacity(ctx, tx, workspace, entry, day)
	if err != nil {
		return CostLot{}, err
	}
	if capacity < 0 || (in.Quantity > oldQuantity && in.Quantity-oldQuantity > capacity) {
		return CostLot{}, ErrConflict
	}
	now := time.Now().UTC()
	if lotID == 0 {
		created = now.Format(time.RFC3339Nano)
		err = tx.QueryRowContext(ctx, `INSERT INTO inventory_cost_lots(workspace_id,entry_id,quantity,unit_cost_minor,currency,acquired_on,created_at,created_by) VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`, workspace, entry, in.Quantity, amount, in.Currency, in.AcquiredOn, created, actor.UserID).Scan(&lotID)
	} else {
		_, err = tx.ExecContext(ctx, `UPDATE inventory_cost_lots SET quantity=$1,unit_cost_minor=$2,currency=$3,acquired_on=$4 WHERE workspace_id=$5 AND entry_id=$6 AND id=$7`, in.Quantity, amount, in.Currency, in.AcquiredOn, workspace, entry, lotID)
	}
	if err != nil {
		return CostLot{}, err
	}
	if lotRevision == 0 {
		if _, err = tx.ExecContext(ctx, `INSERT INTO inventory_cost_lot_order(workspace_id,entry_id,source,source_id) VALUES($1,$2,'explicit',$3)`, workspace, entry, lotID); err != nil {
			return CostLot{}, err
		}
	}
	lot := CostLot{ID: lotID, EntryID: entry, Quantity: in.Quantity, UnitCostMinor: amount, Currency: in.Currency, AcquiredOn: in.AcquiredOn, Reference: in.Reference, Reason: in.Reason, CreatedAt: created, EvidenceFileID: in.EvidenceFileID, Sources: in.Sources}
	if in.EvidenceFileID != 0 {
		available := true
		lot.EvidenceAvailable = &available
	}
	encoded, err := json.Marshal(costLotSnapshot{costLotSnapshotFields: (*costLotSnapshotFields)(&lot), EntryID: int64(entry)})
	if err != nil {
		return CostLot{}, err
	}
	var evidence any
	if in.EvidenceFileID != 0 {
		evidence = in.EvidenceFileID
	}
	effective := in.EffectiveOn
	if effective == "" {
		effective = day
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO inventory_cost_lot_revisions(workspace_id,lot_id,revision,quantity,unit_cost_minor,currency,acquired_on,effective_on,reference,reason,evidence_file_id,attested,created_at,created_by,operation_key,request_hash,result_json) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)`, workspace, lotID, lotRevision+1, in.Quantity, amount, in.Currency, in.AcquiredOn, effective, in.Reference, in.Reason, evidence, in.Attested, now.Format(time.RFC3339Nano), actor.UserID, in.OperationKey, hash, string(encoded))
	if err != nil {
		return CostLot{}, err
	}
	for _, source := range in.Sources {
		if _, err = tx.ExecContext(ctx, `INSERT INTO inventory_cost_lot_sources(workspace_id,entry_id,lot_id,revision,movement_id,quantity) VALUES($1,$2,$3,$4,$5,$6)`, workspace, entry, lotID, lotRevision+1, source.MovementID, source.Quantity); err != nil {
			return CostLot{}, err
		}
	}
	if _, err = tx.ExecContext(ctx, `UPDATE inventory_stock SET revision=revision+1 WHERE workspace_id=$1 AND entry_id=$2`, workspace, entry); err != nil {
		return CostLot{}, err
	}
	action := "inventory.cost_lot.create"
	if lotRevision != 0 {
		action = "inventory.cost_lot.correct"
	}
	if err = s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: action, ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "inventory_cost_lot", TargetKey: lotID, Action: action, Outcome: "success", Metadata: "{}", CreatedAt: now}); err != nil {
		return CostLot{}, err
	}
	return lot, tx.Commit()
}
