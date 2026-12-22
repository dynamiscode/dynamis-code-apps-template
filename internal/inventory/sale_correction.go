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
	"example.com/dynamis-code/apps-template/internal/finance"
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
		var snap saleSnapshot
		if err = json.Unmarshal([]byte(body), &snap); err != nil {
			return Sale{}, err
		}
		result := snap.sale()
		if len(result.CostAmounts) == 0 {
			costs, e := loadSaleCosts(ctx, tx, workspace, result.ID)
			if e != nil {
				return Sale{}, e
			}
			result.CostAmounts = costs
			result.MarginMinor = saleMargin(result.TotalMinor, result.Currency, costs)
		}
		if result.HasReceipt && result.Receipt == nil {
			receipt, e := loadSaleReceipt(ctx, tx, workspace, result.ID)
			if e != nil {
				return Sale{}, e
			}
			result.Receipt = receipt
		}
		if result.Receipt != nil {
			readable, e := finance.NewService(s.db, s.auth).InventorySaleReceiptReadableInTx(ctx, tx, actor, workspace, result.Receipt.DirectID)
			if e != nil {
				return Sale{}, e
			}
			if !readable {
				return Sale{}, identity.ErrForbidden
			}
		}
		return result, tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Sale{}, err
	}
	var original Sale
	var listed sql.NullInt64
	var supportReference string
	err = tx.QueryRowContext(ctx, `SELECT movement_id,price_id,quantity,listed_price_minor,agreed_price_minor,currency,effective_on,support_reference FROM inventory_sales WHERE workspace_id=$1 AND entry_id=$2 AND id=$3 AND correction_of IS NULL`, workspace, entry, saleID).Scan(&original.MovementID, &original.PriceID, &original.Quantity, &listed, &original.AgreedPriceMinor, &original.Currency, &original.EffectiveOn, &supportReference)
	if errors.Is(err, sql.ErrNoRows) {
		return Sale{}, ErrInvalidInput
	}
	if err != nil {
		return Sale{}, err
	}
	if in.EffectiveOn < original.EffectiveOn {
		return Sale{}, ErrInvalidInput
	}
	if listed.Valid {
		original.ListedPriceMinor = &listed.Int64
	}
	var corrected bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM inventory_sales WHERE workspace_id=$1 AND correction_of=$2)`, workspace, saleID).Scan(&corrected); err != nil {
		return Sale{}, err
	}
	if corrected {
		return Sale{}, ErrConflict
	}
	allocations := []CostAllocation{}
	rows, err := tx.QueryContext(ctx, `SELECT id,quantity,unit_cost_minor,currency FROM inventory_cost_allocations WHERE workspace_id=$1 AND entry_id=$2 AND movement_id=$3 ORDER BY id`, workspace, entry, original.MovementID)
	if err != nil {
		return Sale{}, err
	}
	returns := []CostReturnInput{}
	for rows.Next() {
		var allocation CostAllocation
		if err = rows.Scan(&allocation.ID, &allocation.Quantity, &allocation.UnitCostMinor, &allocation.Currency); err != nil {
			rows.Close()
			return Sale{}, err
		}
		allocations = append(allocations, allocation)
		returns = append(returns, CostReturnInput{AllocationID: allocation.ID, Quantity: allocation.Quantity})
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return Sale{}, err
	}
	costs, err := saleCostAmounts(allocations)
	if err != nil {
		return Sale{}, err
	}
	total, err := saleTotal(original.AgreedPriceMinor, original.Quantity)
	if err != nil {
		return Sale{}, err
	}
	var originalReceipt *SaleReceipt
	var receiptExists bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM inventory_sale_receipts WHERE workspace_id=$1 AND sale_id=$2)`, workspace, saleID).Scan(&receiptExists); err != nil {
		return Sale{}, err
	}
	if receiptExists {
		originalReceipt, err = loadSaleReceipt(ctx, tx, workspace, saleID)
		if err != nil {
			return Sale{}, err
		}
		if originalReceipt == nil || originalReceipt.CorrectionOf != 0 || originalReceipt.AmountMinor <= 0 || originalReceipt.Currency != original.Currency || originalReceipt.AmountMinor != total {
			return Sale{}, ErrConflict
		}
	}
	movement, err := ReturnCostAllocationsInTx(ctx, tx, workspace, entry, CostMovementInput{Quantity: original.Quantity, EffectiveOn: in.EffectiveOn, Reason: in.Reason, OperationKey: in.OperationKey, ExpectedRevision: in.ExpectedRevision, ActorID: actor.UserID}, returns)
	if err != nil {
		return Sale{}, err
	}
	v, err := stock(ctx, tx, workspace, entry)
	if err != nil {
		return Sale{}, err
	}
	now := time.Now().UTC()
	created := now.Format(time.RFC3339Nano)
	result := Sale{MovementID: movement, CorrectionOf: saleID, PriceID: original.PriceID, Quantity: original.Quantity, EntryID: entry, ListedPriceMinor: original.ListedPriceMinor, AgreedPriceMinor: original.AgreedPriceMinor, TotalMinor: total, MarginMinor: saleMargin(total, original.Currency, costs), Currency: original.Currency, EffectiveOn: in.EffectiveOn, Reason: in.Reason, SupportReference: supportReference, CostAmounts: costs, HasReceipt: receiptExists, Stock: v}
	err = tx.QueryRowContext(ctx, `INSERT INTO inventory_sales(workspace_id,entry_id,movement_id,correction_of,price_id,listed_price_minor,agreed_price_minor,currency,quantity,effective_on,reason,support_reference,created_by,created_at,operation_key,request_hash,result_json) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,'') RETURNING id`, workspace, entry, movement, saleID, result.PriceID, result.ListedPriceMinor, result.AgreedPriceMinor, result.Currency, result.Quantity, result.EffectiveOn, result.Reason, supportReference, actor.UserID, created, in.OperationKey, hash).Scan(&result.ID)
	if err != nil {
		return Sale{}, err
	}
	if err = linkCostMovementSource(ctx, tx, workspace, entry, movement, "sale", result.ID); err != nil {
		return Sale{}, err
	}
	for _, cost := range costs {
		if _, err = tx.ExecContext(ctx, `INSERT INTO inventory_sale_costs(workspace_id,sale_id,currency,amount_minor) VALUES($1,$2,$3,$4)`, workspace, result.ID, cost.Currency, cost.AmountMinor); err != nil {
			return Sale{}, err
		}
	}
	if originalReceipt != nil {
		reversal, e := finance.NewService(s.db, s.auth).CorrectInventorySaleReceiptInTx(ctx, tx, actor, workspace, finance.InventorySaleReceiptCorrectionInput{OriginalDirectID: originalReceipt.DirectID, AmountMinor: originalReceipt.AmountMinor, Currency: originalReceipt.Currency, EffectiveOn: in.EffectiveOn, Reason: in.Reason, OperationKey: in.OperationKey})
		if e != nil {
			return Sale{}, e
		}
		var receiptID int64
		err = tx.QueryRowContext(ctx, `INSERT INTO inventory_sale_receipts(workspace_id,sale_id,account_id,direct_id,movement_id,amount_minor,currency,effective_on,payment_method,support_reference,correction_of,created_by,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13) RETURNING id`, workspace, result.ID, reversal.AccountID, reversal.DirectID, reversal.MovementID, reversal.AmountMinor, reversal.Currency, reversal.EffectiveOn, originalReceipt.PaymentMethod, originalReceipt.SupportReference, originalReceipt.ID, reversal.CreatedBy, reversal.CreatedAt).Scan(&receiptID)
		if err != nil {
			return Sale{}, err
		}
		result.Receipt = &SaleReceipt{ID: receiptID, AccountID: reversal.AccountID, AccountName: reversal.AccountName, DirectID: reversal.DirectID, MovementID: reversal.MovementID, TransactionID: reversal.TransactionID, AmountMinor: reversal.AmountMinor, Currency: reversal.Currency, EffectiveOn: reversal.EffectiveOn, PaymentMethod: originalReceipt.PaymentMethod, SupportReference: originalReceipt.SupportReference, CorrectionOf: originalReceipt.ID, CreatedBy: reversal.CreatedBy, CreatedAt: reversal.CreatedAt}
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
