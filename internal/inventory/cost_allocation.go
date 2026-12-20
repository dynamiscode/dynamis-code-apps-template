package inventory

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
)

// CostMovementInput describes a stock movement authorized by the application caller.
type CostMovementInput struct {
	Quantity         int64
	EffectiveOn      string
	Reason           string
	OperationKey     string
	ExpectedRevision int64
	ActorID          identity.UserID
}

type CostAllocation struct {
	ID, SourceMovementID, LotID, Quantity, UnitCostMinor int64
	LotSource, Currency, EffectiveOn                     string
	recordedOrder                                        int64
}

type CostReturnInput struct {
	AllocationID int64
	Quantity     int64
}

// ErrBackdatedCostConflict means the dated operation would require an unproven
// ordering or a change to an existing allocation; review the history first.
var ErrBackdatedCostConflict = fmt.Errorf("dated inventory history has ambiguous ordering or changed later allocations; choose a later date or reconcile inventory history: %w", ErrConflict)

// ConsumeFIFOInTx requires prior application authorization. On error it rolls back
// its changes to a savepoint; the caller owns the surrounding transaction.
func ConsumeFIFOInTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, entry catalog.EntryID, in CostMovementInput) (movementID int64, allocations []CostAllocation, err error) {
	in.Reason = strings.TrimSpace(in.Reason)
	in.OperationKey = strings.TrimSpace(in.OperationKey)
	if err = costMovementInputValid(in); err != nil {
		return
	}
	if _, err = tx.ExecContext(ctx, `SAVEPOINT inventory_cost_movement`); err != nil {
		return
	}
	defer finishCostMovement(ctx, tx, &err)
	var day string
	day, err = lockCostMovement(ctx, tx, workspace, entry, in)
	if err != nil {
		return
	}
	if in.EffectiveOn < day {
		if err = checkCostMovementDay(ctx, tx, workspace, entry, in.EffectiveOn); err != nil {
			return
		}
	}
	var lots []FIFOLot
	lots, err = FIFOCostLotsInTx(ctx, tx, workspace, entry, in.EffectiveOn)
	if err != nil {
		return
	}
	remaining := in.Quantity
	for _, lot := range lots {
		if remaining == 0 {
			break
		}
		if in.EffectiveOn < day {
			var sourceDay string
			err = tx.QueryRowContext(ctx, `SELECT effective_on FROM inventory_movements WHERE workspace_id=$1 AND entry_id=$2 AND id=$3`, workspace, entry, lot.SourceMovementID).Scan(&sourceDay)
			if err != nil {
				return
			}
			if lot.AcquiredOn == in.EffectiveOn || sourceDay == in.EffectiveOn {
				err = ErrBackdatedCostConflict
				return
			}
		}
		quantity := lot.Quantity
		if quantity > remaining {
			quantity = remaining
		}
		allocations = append(allocations, CostAllocation{SourceMovementID: lot.SourceMovementID, LotID: lot.ID, LotSource: lot.Source, Quantity: quantity, UnitCostMinor: lot.UnitCostMinor, Currency: lot.Currency, EffectiveOn: in.EffectiveOn, recordedOrder: lot.RecordedOrder})
		remaining -= quantity
	}
	if remaining != 0 {
		err = ErrConflict
		return
	}
	movementID, err = insertCostMovement(ctx, tx, workspace, entry, in, -in.Quantity, day)
	if err != nil {
		if in.EffectiveOn < day && errors.Is(err, ErrConflict) {
			err = ErrBackdatedCostConflict
		}
		return
	}
	for i := range allocations {
		a := &allocations[i]
		err = tx.QueryRowContext(ctx, `INSERT INTO inventory_cost_allocations(workspace_id,entry_id,movement_id,lot_source,lot_id,source_movement_id,quantity,unit_cost_minor,currency,effective_on,recorded_order) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING id`, workspace, entry, movementID, a.LotSource, a.LotID, a.SourceMovementID, a.Quantity, a.UnitCostMinor, a.Currency, a.EffectiveOn, a.recordedOrder).Scan(&a.ID)
		if err != nil {
			return
		}
		err = changeConsumed(ctx, tx, workspace, entry, a.LotSource, a.LotID, a.Quantity)
		if err != nil {
			if in.EffectiveOn < day && errors.Is(err, ErrConflict) {
				err = ErrBackdatedCostConflict
			}
			return
		}
	}
	err = verifyLaterCostHistory(ctx, tx, workspace, entry, in.EffectiveOn, day)
	return
}

// ReturnCostAllocationsInTx requires prior application authorization. Each return
// identifies its original allocation; no acquisition or cost is inferred.
func ReturnCostAllocationsInTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, entry catalog.EntryID, in CostMovementInput, returns []CostReturnInput) (movementID int64, err error) {
	in.Reason = strings.TrimSpace(in.Reason)
	in.OperationKey = strings.TrimSpace(in.OperationKey)
	if err = costMovementInputValid(in); err != nil {
		return
	}
	if len(returns) == 0 {
		err = ErrInvalidInput
		return
	}
	var total int64
	seen := make(map[int64]bool, len(returns))
	for _, r := range returns {
		if r.AllocationID <= 0 || r.Quantity <= 0 || seen[r.AllocationID] || r.Quantity > math.MaxInt64-total {
			err = ErrInvalidInput
			return
		}
		seen[r.AllocationID] = true
		total += r.Quantity
	}
	if total != in.Quantity {
		err = ErrInvalidInput
		return
	}
	if _, err = tx.ExecContext(ctx, `SAVEPOINT inventory_cost_movement`); err != nil {
		return
	}
	defer finishCostMovement(ctx, tx, &err)
	var day string
	day, err = lockCostMovement(ctx, tx, workspace, entry, in)
	if err != nil {
		return
	}
	if in.EffectiveOn < day {
		if err = checkCostReturnDay(ctx, tx, workspace, entry, in.EffectiveOn, returns); err != nil {
			return
		}
	}
	if _, err = FIFOCostLotsInTx(ctx, tx, workspace, entry, in.EffectiveOn); err != nil {
		if !errors.Is(err, ErrUncostedStock) {
			return
		}
		var surplus bool
		surplus, err = hasUncostedSurplus(ctx, tx, workspace, entry, in.EffectiveOn)
		if err != nil {
			return
		}
		if !surplus {
			err = ErrBackdatedCostConflict
			return
		}
	}
	movementID, err = insertCostMovement(ctx, tx, workspace, entry, in, in.Quantity, day)
	if err != nil {
		return
	}
	for _, r := range returns {
		var source, currency, effective string
		var lotID, quantity, returned, unitCost int64
		err = tx.QueryRowContext(ctx, `SELECT a.lot_source,a.lot_id,a.quantity,a.unit_cost_minor,a.currency,a.effective_on,COALESCE((SELECT SUM(r.quantity) FROM inventory_cost_returns r WHERE r.workspace_id=a.workspace_id AND r.allocation_id=a.id),0) FROM inventory_cost_allocations a WHERE a.workspace_id=$1 AND a.entry_id=$2 AND a.id=$3`, workspace, entry, r.AllocationID).Scan(&source, &lotID, &quantity, &unitCost, &currency, &effective, &returned)
		if errors.Is(err, sql.ErrNoRows) {
			err = ErrInvalidInput
			return
		}
		if err != nil {
			return
		}
		if effective > in.EffectiveOn || returned > quantity || r.Quantity > quantity-returned {
			err = ErrConflict
			return
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO inventory_cost_returns(workspace_id,entry_id,movement_id,allocation_id,quantity,unit_cost_minor,currency,effective_on) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, workspace, entry, movementID, r.AllocationID, r.Quantity, unitCost, currency, in.EffectiveOn)
		if err != nil {
			return
		}
		err = changeConsumed(ctx, tx, workspace, entry, source, lotID, -r.Quantity)
		if err != nil {
			return
		}
	}
	err = verifyLaterCostHistory(ctx, tx, workspace, entry, in.EffectiveOn, day)
	return
}

// linkCostMovementSource links new allocations or returns to their authoritative source record.
func linkCostMovementSource(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, entry catalog.EntryID, movementID int64, sourceType string, sourceID int64) error {
	if movementID <= 0 || sourceID <= 0 || (sourceType != "sale" && sourceType != "consumption") {
		return ErrInvalidInput
	}
	if _, err := tx.ExecContext(ctx, `UPDATE inventory_cost_allocations SET source_type=$1,source_id=$2 WHERE workspace_id=$3 AND entry_id=$4 AND movement_id=$5 AND source_type IS NULL AND source_id IS NULL`, sourceType, sourceID, workspace, entry, movementID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE inventory_cost_returns SET source_type=$1,source_id=$2 WHERE workspace_id=$3 AND entry_id=$4 AND movement_id=$5 AND source_type IS NULL AND source_id IS NULL`, sourceType, sourceID, workspace, entry, movementID); err != nil {
		return err
	}
	return nil
}

func checkCostMovementDay(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, entry catalog.EntryID, effective string) error {
	var ambiguous bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(
		SELECT 1 FROM inventory_movements m WHERE m.workspace_id=$1 AND m.entry_id=$2 AND m.effective_on=$3
		AND (m.quantity<0 OR EXISTS(SELECT 1 FROM inventory_cost_returns r WHERE r.workspace_id=m.workspace_id AND r.movement_id=m.id)))
		OR EXISTS(SELECT 1 FROM inventory_cost_lot_revisions r JOIN inventory_cost_lots l ON l.workspace_id=r.workspace_id AND l.id=r.lot_id
		WHERE l.workspace_id=$1 AND l.entry_id=$2 AND r.revision>1 AND r.effective_on=$3)`,
		workspace, entry, effective).Scan(&ambiguous)
	if err != nil {
		return err
	}
	if ambiguous {
		return ErrBackdatedCostConflict
	}
	return nil
}

func hasUncostedSurplus(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, entry catalog.EntryID, day string) (bool, error) {
	var surplus bool
	err := tx.QueryRowContext(ctx, `SELECT
		COALESCE((SELECT SUM(quantity) FROM inventory_movements WHERE workspace_id=$1 AND entry_id=$2 AND effective_on<=$3),0)>
		COALESCE((SELECT SUM(base.quantity-COALESCE((
			SELECT SUM(a.quantity-COALESCE((SELECT SUM(r.quantity) FROM inventory_cost_returns r
				WHERE r.workspace_id=a.workspace_id AND r.allocation_id=a.id AND r.effective_on<=$3),0))
			FROM inventory_cost_allocations a WHERE a.workspace_id=$1 AND a.entry_id=$2 AND a.lot_source=base.source
				AND a.lot_id=base.id AND a.source_movement_id=base.movement_id AND a.effective_on<=$3),0))
		FROM (
			SELECT 'purchase' AS source,p.purchase_id AS id,pur.movement_id,p.quantity
			FROM inventory_purchase_lots p JOIN inventory_purchases pur ON pur.workspace_id=p.workspace_id AND pur.id=p.purchase_id
			WHERE p.workspace_id=$1 AND p.entry_id=$2 AND p.effective_on<=$3
			UNION ALL
			SELECT 'explicit',l.id,s.movement_id,s.quantity
			FROM inventory_cost_lots l JOIN inventory_cost_lot_revisions r ON r.workspace_id=l.workspace_id AND r.lot_id=l.id
				AND r.revision=(SELECT MAX(r2.revision) FROM inventory_cost_lot_revisions r2 WHERE r2.workspace_id=l.workspace_id AND r2.lot_id=l.id
					AND ((r2.revision=1 AND r2.acquired_on<=$3) OR (r2.revision>1 AND r2.effective_on<=$3)))
			JOIN inventory_cost_lot_sources s ON s.workspace_id=r.workspace_id AND s.lot_id=r.lot_id AND s.revision=r.revision
			JOIN inventory_movements m ON m.workspace_id=s.workspace_id AND m.id=s.movement_id AND m.entry_id=l.entry_id
			WHERE l.workspace_id=$1 AND l.entry_id=$2 AND r.acquired_on<=$3 AND m.effective_on<=$3
		) base),0)`, workspace, entry, day).Scan(&surplus)
	return surplus, err
}

func checkCostReturnDay(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, entry catalog.EntryID, effective string, returns []CostReturnInput) error {
	var events, revision bool
	err := tx.QueryRowContext(ctx, `SELECT
		EXISTS(SELECT 1 FROM inventory_movements m WHERE m.workspace_id=$1 AND m.entry_id=$2 AND m.effective_on=$3
		AND (m.quantity<0 OR EXISTS(SELECT 1 FROM inventory_cost_returns r WHERE r.workspace_id=m.workspace_id AND r.movement_id=m.id))),
		EXISTS(SELECT 1 FROM inventory_cost_lot_revisions r JOIN inventory_cost_lots l ON l.workspace_id=r.workspace_id AND l.id=r.lot_id
		WHERE l.workspace_id=$1 AND l.entry_id=$2 AND r.revision>1 AND r.effective_on=$3)`,
		workspace, entry, effective).Scan(&events, &revision)
	if err != nil {
		return err
	}
	if revision {
		return ErrBackdatedCostConflict
	}
	if !events {
		return nil
	}
	var original int64
	for _, r := range returns {
		var movement int64
		err = tx.QueryRowContext(ctx, `SELECT movement_id FROM inventory_cost_allocations WHERE workspace_id=$1 AND entry_id=$2 AND id=$3`, workspace, entry, r.AllocationID).Scan(&movement)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrInvalidInput
		}
		if err != nil {
			return err
		}
		if original != 0 && original != movement {
			return ErrBackdatedCostConflict
		}
		original = movement
	}
	var ambiguous bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM inventory_movements m
		WHERE m.workspace_id=$1 AND m.entry_id=$2 AND m.effective_on=$3
		AND ((m.quantity<0 AND m.id<>$4) OR (m.quantity>0 AND NOT EXISTS(
			SELECT 1 FROM inventory_cost_returns r WHERE r.workspace_id=m.workspace_id AND r.movement_id=m.id))))
		OR EXISTS(SELECT 1 FROM inventory_cost_returns r JOIN inventory_cost_allocations a ON a.workspace_id=r.workspace_id AND a.id=r.allocation_id
		WHERE r.workspace_id=$1 AND r.entry_id=$2 AND r.effective_on=$3 AND a.movement_id<>$4)`,
		workspace, entry, effective, original).Scan(&ambiguous)
	if err != nil {
		return err
	}
	if ambiguous {
		return ErrBackdatedCostConflict
	}
	return nil
}

type costHistoryDay struct {
	day                  string
	movementID, quantity int64
}

// verifyLaterCostHistory checks unchanged allocation snapshots without rewriting financial records.
func verifyLaterCostHistory(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, entry catalog.EntryID, effective, today string) error {
	var invalid bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS(
		SELECT 1 FROM inventory_cost_returns r JOIN inventory_cost_allocations a ON a.workspace_id=r.workspace_id AND a.id=r.allocation_id
		JOIN inventory_movements m ON m.workspace_id=r.workspace_id AND m.id=r.movement_id
		WHERE r.workspace_id=$1 AND r.entry_id=$2 AND (r.effective_on<a.effective_on OR r.effective_on<>m.effective_on))
		OR EXISTS(SELECT 1 FROM inventory_cost_allocations a JOIN inventory_movements m ON m.workspace_id=a.workspace_id AND m.id=a.movement_id
		WHERE a.workspace_id=$1 AND a.entry_id=$2 AND (a.effective_on<>m.effective_on OR m.quantity>=0))
		OR EXISTS(SELECT 1 FROM inventory_cost_allocations a WHERE a.workspace_id=$1 AND a.entry_id=$2
		AND a.quantity<(SELECT COALESCE(SUM(r.quantity),0) FROM inventory_cost_returns r WHERE r.workspace_id=a.workspace_id AND r.allocation_id=a.id))
		OR EXISTS(SELECT 1 FROM inventory_movements m WHERE m.workspace_id=$1 AND m.entry_id=$2 AND m.effective_on>$3 AND m.quantity>0
		AND EXISTS(SELECT 1 FROM inventory_cost_returns r WHERE r.workspace_id=m.workspace_id AND r.movement_id=m.id)
		AND m.quantity<>(SELECT COALESCE(SUM(r.quantity),0) FROM inventory_cost_returns r WHERE r.workspace_id=m.workspace_id AND r.movement_id=m.id))`,
		workspace, entry, effective).Scan(&invalid)
	if err != nil {
		return err
	}
	if invalid {
		return ErrBackdatedCostConflict
	}
	rows, err := tx.QueryContext(ctx, `SELECT d.day,
		COALESCE((SELECT MIN(m.id) FROM inventory_movements m WHERE m.workspace_id=$1 AND m.entry_id=$2 AND m.effective_on=d.day AND m.quantity<0),0),
		COALESCE((SELECT SUM(-m.quantity) FROM inventory_movements m WHERE m.workspace_id=$1 AND m.entry_id=$2 AND m.effective_on=d.day AND m.quantity<0),0)
		FROM (SELECT effective_on AS day FROM inventory_movements WHERE workspace_id=$1 AND entry_id=$2 AND effective_on>$3
		UNION SELECT CASE WHEN r.revision=1 THEN r.acquired_on ELSE r.effective_on END
		FROM inventory_cost_lot_revisions r JOIN inventory_cost_lots l ON l.workspace_id=r.workspace_id AND l.id=r.lot_id
		WHERE l.workspace_id=$1 AND l.entry_id=$2 AND (CASE WHEN r.revision=1 THEN r.acquired_on ELSE r.effective_on END)>$3) d ORDER BY d.day`,
		workspace, entry, effective)
	if err != nil {
		return err
	}
	var days []costHistoryDay
	for rows.Next() {
		var d costHistoryDay
		if err = rows.Scan(&d.day, &d.movementID, &d.quantity); err != nil {
			rows.Close()
			return err
		}
		days = append(days, d)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, d := range days {
		var balance int64
		var revision bool
		err = tx.QueryRowContext(ctx, `SELECT
			COALESCE((SELECT SUM(quantity) FROM inventory_movements WHERE workspace_id=$1 AND entry_id=$2 AND effective_on<=$3),0),
			EXISTS(SELECT 1 FROM inventory_cost_lot_revisions r JOIN inventory_cost_lots l ON l.workspace_id=r.workspace_id AND l.id=r.lot_id
			WHERE l.workspace_id=$1 AND l.entry_id=$2 AND (CASE WHEN r.revision=1 THEN r.acquired_on ELSE r.effective_on END)=$3)`,
			workspace, entry, d.day).Scan(&balance, &revision)
		if err != nil {
			return err
		}
		if balance < 0 {
			return ErrBackdatedCostConflict
		}
		if d.day > today {
			if d.movementID != 0 || revision {
				return ErrBackdatedCostConflict
			}
			continue
		}
		if d.movementID != 0 {
			var ambiguous bool
			err = tx.QueryRowContext(ctx, `SELECT
				EXISTS(SELECT 1 FROM inventory_movements m WHERE m.workspace_id=$1 AND m.entry_id=$2 AND m.effective_on=$3
					AND ((m.quantity<0 AND m.id<>$4) OR (m.quantity>0 AND
						(NOT EXISTS(SELECT 1 FROM inventory_cost_returns r WHERE r.workspace_id=m.workspace_id AND r.movement_id=m.id)
						OR EXISTS(SELECT 1 FROM inventory_cost_returns r JOIN inventory_cost_allocations a ON a.workspace_id=r.workspace_id AND a.id=r.allocation_id
							WHERE r.workspace_id=m.workspace_id AND r.movement_id=m.id AND a.movement_id<>$4)))))
				OR EXISTS(SELECT 1 FROM inventory_cost_lot_revisions r JOIN inventory_cost_lots l ON l.workspace_id=r.workspace_id AND l.id=r.lot_id
				WHERE l.workspace_id=$1 AND l.entry_id=$2 AND (CASE WHEN r.revision=1 THEN r.acquired_on ELSE r.effective_on END)=$3)`,
				workspace, entry, d.day, d.movementID).Scan(&ambiguous)
			if err != nil {
				return err
			}
			if ambiguous {
				return ErrBackdatedCostConflict
			}
			date, parseErr := time.Parse("2006-01-02", d.day)
			if parseErr != nil {
				return ErrBackdatedCostConflict
			}
			lots, e := FIFOCostLotsInTx(ctx, tx, workspace, entry, date.AddDate(0, 0, -1).Format("2006-01-02"))
			if e != nil {
				if errors.Is(e, ErrConflict) || errors.Is(e, ErrUncostedStock) {
					return errors.Join(ErrBackdatedCostConflict, e)
				}
				return e
			}
			if e = verifyCostAllocation(ctx, tx, workspace, entry, d.movementID, d.quantity, lots); e != nil {
				return e
			}
		}
		if _, err = FIFOCostLotsInTx(ctx, tx, workspace, entry, d.day); err != nil {
			if errors.Is(err, ErrUncostedStock) && d.movementID == 0 && !revision {
				continue
			}
			if errors.Is(err, ErrConflict) || errors.Is(err, ErrUncostedStock) {
				return errors.Join(ErrBackdatedCostConflict, err)
			}
			return err
		}
	}
	return nil
}

func verifyCostAllocation(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, entry catalog.EntryID, movement, quantity int64, lots []FIFOLot) error {
	type lotKey struct {
		source       string
		id, movement int64
	}
	expected := make(map[lotKey]FIFOLot)
	for _, lot := range lots {
		if quantity == 0 {
			break
		}
		if lot.Quantity > quantity {
			lot.Quantity = quantity
		}
		expected[lotKey{lot.Source, lot.ID, lot.SourceMovementID}] = lot
		quantity -= lot.Quantity
	}
	if quantity != 0 {
		return ErrBackdatedCostConflict
	}
	rows, err := tx.QueryContext(ctx, `SELECT lot_source,lot_id,source_movement_id,quantity,unit_cost_minor,currency,recorded_order
		FROM inventory_cost_allocations WHERE workspace_id=$1 AND entry_id=$2 AND movement_id=$3`, workspace, entry, movement)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var source, currency string
		var id, sourceMovement, amount, cost, order int64
		if err = rows.Scan(&source, &id, &sourceMovement, &amount, &cost, &currency, &order); err != nil {
			return err
		}
		key := lotKey{source, id, sourceMovement}
		lot, ok := expected[key]
		if !ok || amount != lot.Quantity || cost != lot.UnitCostMinor || currency != lot.Currency || order != lot.RecordedOrder {
			return ErrBackdatedCostConflict
		}
		delete(expected, key)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	if len(expected) != 0 {
		return ErrBackdatedCostConflict
	}
	return nil
}

func costMovementInputValid(in CostMovementInput) error {
	if in.Quantity <= 0 || !validDate(in.EffectiveOn) || !validText(in.Reason, 1000) || !validText(in.OperationKey, 200) || in.ExpectedRevision <= 0 || in.ExpectedRevision == math.MaxInt64 || in.ActorID <= 0 {
		return ErrInvalidInput
	}
	return nil
}

func finishCostMovement(ctx context.Context, tx *sql.Tx, err *error) {
	if *err != nil {
		if _, rollbackErr := tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT inventory_cost_movement`); rollbackErr != nil {
			*err = errors.Join(*err, rollbackErr)
			return
		}
	}
	if _, releaseErr := tx.ExecContext(ctx, `RELEASE SAVEPOINT inventory_cost_movement`); releaseErr != nil {
		*err = errors.Join(*err, releaseErr)
	}
}

func lockCostMovement(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, entry catalog.EntryID, in CostMovementInput) (string, error) {
	var revision int64
	var opening string
	err := tx.QueryRowContext(ctx, `UPDATE inventory_stock SET revision=revision WHERE workspace_id=$1 AND entry_id=$2 RETURNING revision,opening_on`, workspace, entry).Scan(&revision, &opening)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotTracked
	}
	if err != nil {
		return "", err
	}
	day, err := today(ctx, tx, workspace)
	if err != nil {
		return "", err
	}
	if in.EffectiveOn < opening || in.EffectiveOn > day {
		return "", ErrInvalidInput
	}
	if revision != in.ExpectedRevision {
		return "", ErrConflict
	}
	var conflict bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM inventory_movements WHERE workspace_id=$1 AND operation_key=$2) OR EXISTS(SELECT 1 FROM inventory_cost_lot_revisions WHERE workspace_id=$1 AND operation_key=$2)`, workspace, in.OperationKey).Scan(&conflict)
	if err != nil {
		return "", err
	}
	if conflict {
		return "", ErrConflict
	}
	return day, nil
}

func insertCostMovement(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, entry catalog.EntryID, in CostMovementInput, quantity int64, day string) (int64, error) {
	if _, err := tx.ExecContext(ctx, `UPDATE inventory_stock SET revision=revision+1 WHERE workspace_id=$1 AND entry_id=$2`, workspace, entry); err != nil {
		return 0, err
	}
	var id int64
	err := tx.QueryRowContext(ctx, `INSERT INTO inventory_movements(workspace_id,entry_id,quantity,effective_on,reason,kind,created_by,created_at,operation_key,expected_revision,result_quantity,result_revision) VALUES($1,$2,$3,$4,$5,'adjustment',$6,$7,$8,$9,0,$10) RETURNING id`, workspace, entry, quantity, in.EffectiveOn, in.Reason, in.ActorID, time.Now().UTC().Format(time.RFC3339Nano), in.OperationKey, in.ExpectedRevision, in.ExpectedRevision+1).Scan(&id)
	if err != nil {
		return 0, err
	}
	var balance int64
	if err = tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(quantity),0) FROM inventory_movements WHERE workspace_id=$1 AND entry_id=$2 AND effective_on<=$3`, workspace, entry, day).Scan(&balance); err != nil {
		return 0, err
	}
	if balance < 0 {
		return 0, ErrConflict
	}
	_, err = tx.ExecContext(ctx, `UPDATE inventory_movements SET result_quantity=$1 WHERE workspace_id=$2 AND id=$3`, balance, workspace, id)
	return id, err
}

func changeConsumed(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, entry catalog.EntryID, source string, lotID, delta int64) error {
	var query string
	switch source {
	case "purchase":
		query = `UPDATE inventory_purchase_lots SET consumed_quantity=consumed_quantity+$1 WHERE workspace_id=$2 AND entry_id=$3 AND purchase_id=$4 AND consumed_quantity+$1 BETWEEN 0 AND quantity`
	case "explicit":
		query = `UPDATE inventory_cost_lots SET consumed_quantity=consumed_quantity+$1 WHERE workspace_id=$2 AND entry_id=$3 AND id=$4 AND consumed_quantity+$1 BETWEEN 0 AND quantity`
	default:
		return ErrConflict
	}
	result, err := tx.ExecContext(ctx, query, delta, workspace, entry, lotID)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrConflict
	}
	return nil
}
