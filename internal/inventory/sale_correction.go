package inventory

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
)

type SaleCorrectionInput struct {
	EffectiveOn, Reason, OperationKey string
	ExpectedRevision                  int64
}

func (s *Service) CorrectSale(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, entry catalog.EntryID, saleID int64, in SaleCorrectionInput) (Sale, error) {
	in.Reason, in.OperationKey = strings.TrimSpace(in.Reason), strings.TrimSpace(in.OperationKey)
	if saleID <= 0 || in.ExpectedRevision <= 0 || !validDate(in.EffectiveOn) || !validText(in.Reason, 1000) || !validText(in.OperationKey, 200) {
		return Sale{}, ErrInvalidInput
	}
	raw, err := json.Marshal(struct {
		Entry catalog.EntryID
		Sale  int64
		Input SaleCorrectionInput
	}{entry, saleID, in})
	if err != nil {
		return Sale{}, err
	}
	digest := sha256.Sum256(raw)
	hash := hex.EncodeToString(digest[:])
	for attempt := 0; ; attempt++ {
		v, e := s.correctSale(ctx, actor, workspace, entry, saleID, in, hash)
		var state interface{ SQLState() string }
		if attempt >= 2 || !errors.As(e, &state) || (state.SQLState() != "40001" && state.SQLState() != "23505" && state.SQLState() != "40P01") {
			return v, e
		}
		if err := ctx.Err(); err != nil {
			return Sale{}, err
		}
	}
}

func (s *Service) correctSale(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, entry catalog.EntryID, saleID int64, in SaleCorrectionInput, hash string) (Sale, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Sale{}, err
	}
	defer tx.Rollback()
	if err = s.adjustmentAccess(ctx, tx, actor, workspace); err != nil {
		return Sale{}, err
	}
	if err = s.authorize(ctx, tx, actor, workspace, "prices:read", "currencies:read"); err != nil {
		return Sale{}, err
	}
	var oldHash, body string
	var creator identity.UserID
	err = tx.QueryRowContext(ctx, `SELECT request_hash,result_json,created_by FROM inventory_sales WHERE workspace_id=$1 AND operation_key=$2`, workspace, in.OperationKey).Scan(&oldHash, &body, &creator)
	if err == nil {
		if oldHash != hash || creator != actor.UserID {
			return Sale{}, ErrConflict
		}
		var result saleSnapshot
		if err = json.Unmarshal([]byte(body), &result); err != nil {
			return Sale{}, err
		}
		return result.sale(), tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Sale{}, err
	}
	var original Sale
	var listed sql.NullInt64
	err = tx.QueryRowContext(ctx, `SELECT movement_id,price_id,quantity,listed_price_minor,agreed_price_minor,currency,effective_on FROM inventory_sales WHERE workspace_id=$1 AND entry_id=$2 AND id=$3 AND correction_of IS NULL`, workspace, entry, saleID).Scan(&original.MovementID, &original.PriceID, &original.Quantity, &listed, &original.AgreedPriceMinor, &original.Currency, &original.EffectiveOn)
	if errors.Is(err, sql.ErrNoRows) {
		return Sale{}, ErrInvalidInput
	}
	if err != nil {
		return Sale{}, err
	}
	if in.EffectiveOn < original.EffectiveOn {
		return Sale{}, ErrInvalidInput
	}
	var corrected bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM inventory_sales WHERE workspace_id=$1 AND correction_of=$2)`, workspace, saleID).Scan(&corrected); err != nil {
		return Sale{}, err
	}
	if corrected {
		return Sale{}, ErrConflict
	}
	rows, err := tx.QueryContext(ctx, `SELECT id,quantity FROM inventory_cost_allocations WHERE workspace_id=$1 AND entry_id=$2 AND movement_id=$3 ORDER BY id`, workspace, entry, original.MovementID)
	if err != nil {
		return Sale{}, err
	}
	var returns []CostReturnInput
	for rows.Next() {
		var r CostReturnInput
		if err = rows.Scan(&r.AllocationID, &r.Quantity); err != nil {
			rows.Close()
			return Sale{}, err
		}
		returns = append(returns, r)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return Sale{}, err
	}
	movement, err := ReturnCostAllocationsInTx(ctx, tx, workspace, entry, CostMovementInput{Quantity: original.Quantity, EffectiveOn: in.EffectiveOn, Reason: in.Reason, OperationKey: in.OperationKey, ExpectedRevision: in.ExpectedRevision, ActorID: actor.UserID}, returns)
	if err != nil {
		return Sale{}, err
	}
	v, err := stock(ctx, tx, workspace, entry)
	if err != nil {
		return Sale{}, err
	}
	if listed.Valid {
		original.ListedPriceMinor = &listed.Int64
	}
	now := time.Now().UTC()
	result := Sale{MovementID: movement, CorrectionOf: saleID, PriceID: original.PriceID, Quantity: original.Quantity, EntryID: entry, ListedPriceMinor: original.ListedPriceMinor, AgreedPriceMinor: original.AgreedPriceMinor, Currency: original.Currency, EffectiveOn: in.EffectiveOn, Reason: in.Reason, Stock: v}
	err = tx.QueryRowContext(ctx, `INSERT INTO inventory_sales(workspace_id,entry_id,movement_id,correction_of,price_id,listed_price_minor,agreed_price_minor,currency,quantity,effective_on,reason,created_by,created_at,operation_key,request_hash,result_json) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,'') RETURNING id`, workspace, entry, movement, saleID, result.PriceID, result.ListedPriceMinor, result.AgreedPriceMinor, result.Currency, result.Quantity, result.EffectiveOn, result.Reason, actor.UserID, now.Format(time.RFC3339Nano), in.OperationKey, hash).Scan(&result.ID)
	if err != nil {
		return Sale{}, err
	}
	encoded, err := json.Marshal(result.snapshot())
	if err != nil {
		return Sale{}, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE inventory_sales SET result_json=$1 WHERE workspace_id=$2 AND id=$3`, string(encoded), workspace, result.ID); err != nil {
		return Sale{}, err
	}
	if err = s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "inventory.sale.corrected", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "inventory_sale", TargetKey: result.ID, Action: "inventory.sale.correct", Outcome: "success", Metadata: "{}", CreatedAt: now}); err != nil {
		return Sale{}, err
	}
	return result, tx.Commit()
}
