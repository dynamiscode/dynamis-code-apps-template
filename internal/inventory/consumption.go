package inventory

import (
	"context"
	"crypto/rand"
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
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type ConsumptionInput struct {
	Quantity         int64  `json:"quantity"`
	EffectiveOn      string `json:"effectiveOn"`
	Reason           string `json:"reason"`
	CategoryID       string `json:"categoryId"`
	Classification   string `json:"classification"`
	ExpectedRevision int64  `json:"expectedRevision"`
	OperationKey     string `json:"operationKey"`
}
type ConsumptionAmount struct {
	Currency    string `json:"currency"`
	AmountMinor int64  `json:"amountMinor,string"`
}
type ConsumptionStock struct {
	Unit      string `json:"unit"`
	Quantity  int64  `json:"quantity"`
	Threshold *int64 `json:"threshold"`
	Revision  int64  `json:"revision"`
}

func consumptionStock(s Stock) ConsumptionStock {
	return ConsumptionStock{Unit: s.Unit, Quantity: s.Quantity, Threshold: s.Threshold, Revision: s.Revision}
}

type Consumption struct {
	ID             int64               `json:"id"`
	EntryID        int64               `json:"entryId"`
	MovementID     int64               `json:"movementId"`
	CorrectionOf   int64               `json:"correctionOf,omitempty"`
	Quantity       int64               `json:"quantity"`
	EffectiveOn    string              `json:"effectiveOn"`
	Reason         string              `json:"reason"`
	CategoryID     string              `json:"categoryId"`
	Classification string              `json:"classification"`
	Amounts        []ConsumptionAmount `json:"amounts"`
	Stock          ConsumptionStock    `json:"stock"`
}

func (s *Service) CanConsume(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) (bool, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	err = s.consumptionAccess(ctx, tx, actor, workspace, true, false)
	if errors.Is(err, identity.ErrForbidden) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, tx.Commit()
}

func (s *Service) consumptionAccess(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, write, correction bool) error {
	permissions := []identity.Permission{"inventory:read", "catalog_entries:read", "transactions:read", "expense_categories:read", "currencies:read"}
	if write {
		permissions = append(permissions, "inventory:update", "transactions:create")
	}
	if err := s.authorize(ctx, tx, actor, workspace, permissions...); err != nil {
		return err
	}
	if correction {
		return s.adjustmentAccess(ctx, tx, actor, workspace)
	}
	return nil
}

func consumptionAmounts(allocations []CostAllocation) ([]ConsumptionAmount, error) {
	totals := map[string]int64{}
	for _, a := range allocations {
		if a.Quantity <= 0 || a.UnitCostMinor <= 0 || a.UnitCostMinor > math.MaxInt64/a.Quantity {
			return nil, ErrInvalidInput
		}
		v := a.Quantity * a.UnitCostMinor
		if totals[a.Currency] > math.MaxInt64-v {
			return nil, ErrInvalidInput
		}
		totals[a.Currency] += v
	}
	result := make([]ConsumptionAmount, 0, len(totals))
	for c, v := range totals {
		result = append(result, ConsumptionAmount{Currency: c, AmountMinor: v})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Currency < result[j].Currency })
	return result, nil
}

func (s *Service) PreviewConsumption(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, entry catalog.EntryID, in ConsumptionInput) (Consumption, error) {
	category, err := transactions.ParseCategoryID(in.CategoryID)
	if err != nil || in.Quantity <= 0 || !validText(strings.TrimSpace(in.Reason), 1000) || (in.Classification != "fixed" && in.Classification != "variable") {
		return Consumption{}, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Consumption{}, err
	}
	defer tx.Rollback()
	if err = s.consumptionAccess(ctx, tx, actor, workspace, true, false); err != nil {
		return Consumption{}, err
	}
	if err = entryExists(ctx, tx, workspace, entry, true); err != nil {
		return Consumption{}, err
	}
	var exists bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM transactions_expense_categories WHERE workspace_id=$1 AND id=$2 AND archived=FALSE)`, workspace, category).Scan(&exists); err != nil {
		return Consumption{}, err
	}
	if !exists {
		return Consumption{}, ErrInvalidInput
	}
	var key [16]byte
	if _, err = rand.Read(key[:]); err != nil {
		return Consumption{}, err
	}
	_, allocations, err := ConsumeFIFOInTx(ctx, tx, workspace, entry, CostMovementInput{Quantity: in.Quantity, EffectiveOn: in.EffectiveOn, Reason: "Consumption preview", OperationKey: hex.EncodeToString(key[:]), ExpectedRevision: in.ExpectedRevision, ActorID: actor.UserID})
	if err != nil {
		return Consumption{}, err
	}
	amounts, err := consumptionAmounts(allocations)
	if err != nil {
		return Consumption{}, err
	}
	value, err := stock(ctx, tx, workspace, entry)
	if err != nil {
		return Consumption{}, err
	}
	return Consumption{Amounts: amounts, Stock: consumptionStock(value)}, nil
}

func (s *Service) Consume(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, entry catalog.EntryID, in ConsumptionInput, correctionID int64) (Consumption, error) {
	in.Reason = strings.TrimSpace(in.Reason)
	in.OperationKey = strings.TrimSpace(in.OperationKey)
	if !validDate(in.EffectiveOn) || !validText(in.Reason, 1000) || !validText(in.OperationKey, 200) || in.ExpectedRevision < 1 || correctionID < 0 {
		return Consumption{}, ErrInvalidInput
	}
	var category transactions.CategoryID
	var err error
	if correctionID == 0 {
		category, err = transactions.ParseCategoryID(in.CategoryID)
		if err != nil || in.Quantity <= 0 || (in.Classification != "fixed" && in.Classification != "variable") {
			return Consumption{}, ErrInvalidInput
		}
	}
	raw, err := json.Marshal(struct {
		Entry, Correction int64
		Input             ConsumptionInput
	}{int64(entry), correctionID, in})
	if err != nil {
		return Consumption{}, err
	}
	digest := sha256.Sum256(raw)
	hash := hex.EncodeToString(digest[:])
	for attempt := 0; ; attempt++ {
		result, e := s.consume(ctx, actor, workspace, entry, in, category, correctionID, hash)
		var state interface{ SQLState() string }
		if attempt >= 2 || !errors.As(e, &state) || (state.SQLState() != "40001" && state.SQLState() != "23505" && state.SQLState() != "40P01") {
			return result, e
		}
		if err := ctx.Err(); err != nil {
			return Consumption{}, err
		}
	}
}

func (s *Service) consume(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, entry catalog.EntryID, in ConsumptionInput, category transactions.CategoryID, correctionID int64, hash string) (Consumption, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Consumption{}, err
	}
	defer tx.Rollback()
	if err = s.consumptionAccess(ctx, tx, actor, workspace, true, correctionID != 0); err != nil {
		return Consumption{}, err
	}
	var oldHash, body string
	var creator identity.UserID
	err = tx.QueryRowContext(ctx, `SELECT request_hash,result_json,created_by FROM inventory_consumptions WHERE workspace_id=$1 AND operation_key=$2`, workspace, in.OperationKey).Scan(&oldHash, &body, &creator)
	if err == nil {
		if oldHash != hash || creator != actor.UserID {
			return Consumption{}, ErrConflict
		}
		var result Consumption
		if err = json.Unmarshal([]byte(body), &result); err != nil {
			return Consumption{}, err
		}
		return result, tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Consumption{}, err
	}
	if err = entryExists(ctx, tx, workspace, entry, true); err != nil {
		return Consumption{}, err
	}
	var original Consumption
	var allocations []CostAllocation
	var movement int64
	if correctionID == 0 {
		var exists bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM transactions_expense_categories WHERE workspace_id=$1 AND id=$2 AND archived=FALSE)`, workspace, category).Scan(&exists); err != nil {
			return Consumption{}, err
		}
		if !exists {
			return Consumption{}, ErrInvalidInput
		}
		movement, allocations, err = ConsumeFIFOInTx(ctx, tx, workspace, entry, CostMovementInput{Quantity: in.Quantity, EffectiveOn: in.EffectiveOn, Reason: in.Reason, OperationKey: in.OperationKey, ExpectedRevision: in.ExpectedRevision, ActorID: actor.UserID})
	} else {
		var oldCorrection sql.NullInt64
		err = tx.QueryRowContext(ctx, `SELECT result_json,correction_of FROM inventory_consumptions WHERE workspace_id=$1 AND entry_id=$2 AND id=$3`, workspace, entry, correctionID).Scan(&body, &oldCorrection)
		if errors.Is(err, sql.ErrNoRows) {
			return Consumption{}, ErrInvalidInput
		}
		if err != nil {
			return Consumption{}, err
		}
		if oldCorrection.Valid {
			return Consumption{}, ErrInvalidInput
		}
		if err = json.Unmarshal([]byte(body), &original); err != nil {
			return Consumption{}, err
		}
		if in.EffectiveOn < original.EffectiveOn {
			return Consumption{}, ErrInvalidInput
		}
		var corrected bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM inventory_consumptions WHERE workspace_id=$1 AND correction_of=$2)`, workspace, correctionID).Scan(&corrected); err != nil {
			return Consumption{}, err
		}
		if corrected {
			return Consumption{}, ErrConflict
		}
		rows, e := tx.QueryContext(ctx, `SELECT id,quantity,unit_cost_minor,currency FROM inventory_cost_allocations WHERE workspace_id=$1 AND entry_id=$2 AND movement_id=$3 ORDER BY id`, workspace, entry, original.MovementID)
		if e != nil {
			return Consumption{}, e
		}
		returns := []CostReturnInput{}
		for rows.Next() {
			var a CostAllocation
			if e = rows.Scan(&a.ID, &a.Quantity, &a.UnitCostMinor, &a.Currency); e != nil {
				rows.Close()
				return Consumption{}, e
			}
			allocations = append(allocations, a)
			returns = append(returns, CostReturnInput{AllocationID: a.ID, Quantity: a.Quantity})
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return Consumption{}, e
		}
		in.Quantity = original.Quantity
		in.CategoryID = original.CategoryID
		in.Classification = original.Classification
		category, err = transactions.ParseCategoryID(in.CategoryID)
		if err != nil {
			return Consumption{}, err
		}
		movement, err = ReturnCostAllocationsInTx(ctx, tx, workspace, entry, CostMovementInput{Quantity: in.Quantity, EffectiveOn: in.EffectiveOn, Reason: in.Reason, OperationKey: in.OperationKey, ExpectedRevision: in.ExpectedRevision, ActorID: actor.UserID}, returns)
	}
	if err != nil {
		return Consumption{}, err
	}
	amounts, err := consumptionAmounts(allocations)
	if err != nil {
		return Consumption{}, err
	}
	if correctionID != 0 {
		a, _ := json.Marshal(amounts)
		b, _ := json.Marshal(original.Amounts)
		if string(a) != string(b) {
			return Consumption{}, ErrConflict
		}
	}
	value, err := stock(ctx, tx, workspace, entry)
	if err != nil {
		return Consumption{}, err
	}
	result := Consumption{EntryID: int64(entry), MovementID: movement, CorrectionOf: correctionID, Quantity: in.Quantity, EffectiveOn: in.EffectiveOn, Reason: in.Reason, CategoryID: in.CategoryID, Classification: in.Classification, Amounts: amounts, Stock: consumptionStock(value)}
	var correction any
	if correctionID != 0 {
		correction = correctionID
	}
	now := time.Now().UTC()
	err = tx.QueryRowContext(ctx, `INSERT INTO inventory_consumptions(workspace_id,entry_id,movement_id,correction_of,quantity,effective_on,reason,category_id,classification,created_by,created_at,operation_key,request_hash,result_json) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,'') RETURNING id`, workspace, entry, movement, correction, in.Quantity, in.EffectiveOn, in.Reason, category, in.Classification, actor.UserID, now.Format(time.RFC3339Nano), in.OperationKey, hash).Scan(&result.ID)
	if err != nil {
		return Consumption{}, err
	}
	if err = linkCostMovementSource(ctx, tx, workspace, entry, movement, "consumption", result.ID); err != nil {
		return Consumption{}, err
	}
	for _, a := range amounts {
		if _, err = tx.ExecContext(ctx, `INSERT INTO inventory_consumption_amounts(workspace_id,consumption_id,currency,amount_minor) VALUES($1,$2,$3,$4)`, workspace, result.ID, a.Currency, a.AmountMinor); err != nil {
			return Consumption{}, err
		}
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		return Consumption{}, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE inventory_consumptions SET result_json=$1 WHERE workspace_id=$2 AND id=$3`, string(encoded), workspace, result.ID); err != nil {
		return Consumption{}, err
	}
	if err = s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "inventory.consumption.created", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "inventory_consumption", TargetKey: result.ID, Action: "inventory.consumption.create", Outcome: "success", Metadata: "{}", CreatedAt: now}); err != nil {
		return Consumption{}, err
	}
	return result, tx.Commit()
}

func (s *Service) ConsumptionHistory(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, entry catalog.EntryID) ([]Consumption, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = s.consumptionAccess(ctx, tx, actor, workspace, false, false); err != nil {
		return nil, err
	}
	if err = entryExists(ctx, tx, workspace, entry, false); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT result_json FROM inventory_consumptions WHERE workspace_id=$1 AND entry_id=$2 ORDER BY effective_on DESC,id DESC`, workspace, entry)
	if err != nil {
		return nil, err
	}
	result := []Consumption{}
	for rows.Next() {
		var body string
		var item Consumption
		if err = rows.Scan(&body); err != nil {
			rows.Close()
			return nil, err
		}
		if err = json.Unmarshal([]byte(body), &item); err != nil {
			rows.Close()
			return nil, err
		}
		result = append(result, item)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	return result, tx.Commit()
}
