package inventory

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type PurchaseInput struct {
	Quantity                                                                        int64
	UnitCost, Currency, Locale, EffectiveOn, DueOn, Reason, Reference, OperationKey string
	SupplierID                                                                      finance.SupplierID
	AccountID                                                                       finance.AccountID
	CategoryID, PaymentMethod                                                       string
	ExpectedRevision                                                                int64
}

type Purchase struct {
	ID                                      int64              `json:"id"`
	EntryID                                 catalog.EntryID    `json:"entryId"`
	SupplierID                              finance.SupplierID `json:"supplierId"`
	SupplierName                            string             `json:"supplierName,omitempty"`
	AccountID                               finance.AccountID  `json:"accountId,omitempty"`
	Quantity                                int64              `json:"quantity"`
	UnitCostMinor                           int64              `json:"unitCostMinor,string"`
	TotalMinor                              int64              `json:"totalMinor,string"`
	Currency, EffectiveOn, DueOn, Reference string
	PayableID                               int64 `json:"payableId"`
	AccountMovementID                       int64 `json:"accountMovementId,omitempty"`
	Stock                                   Stock `json:"stock"`
}

type purchaseSnapshot struct {
	ID, EntryID, SupplierID, Quantity, UnitCostMinor, TotalMinor int64
	Currency, EffectiveOn, DueOn, Reference                      string
	PayableID, AccountMovementID                                 int64
	StockUnit                                                    string
	StockQuantity, StockRevision                                 int64
	StockThreshold                                               *int64
}

func (p Purchase) snapshot() purchaseSnapshot {
	return purchaseSnapshot{p.ID, int64(p.EntryID), int64(p.SupplierID), p.Quantity, p.UnitCostMinor, p.TotalMinor, p.Currency, p.EffectiveOn, p.DueOn, p.Reference, p.PayableID, p.AccountMovementID, p.Stock.Unit, p.Stock.Quantity, p.Stock.Revision, p.Stock.Threshold}
}
func (p purchaseSnapshot) purchase() Purchase {
	return Purchase{ID: p.ID, EntryID: catalog.EntryID(p.EntryID), SupplierID: finance.SupplierID(p.SupplierID), Quantity: p.Quantity, UnitCostMinor: p.UnitCostMinor, TotalMinor: p.TotalMinor, Currency: p.Currency, EffectiveOn: p.EffectiveOn, DueOn: p.DueOn, Reference: p.Reference, PayableID: p.PayableID, AccountMovementID: p.AccountMovementID, Stock: Stock{EntryID: catalog.EntryID(p.EntryID), Unit: p.StockUnit, Quantity: p.StockQuantity, Revision: p.StockRevision, Threshold: p.StockThreshold}}
}

func (s *Service) Purchase(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, entry catalog.EntryID, in PurchaseInput) (Purchase, error) {
	in.Currency = strings.ToUpper(strings.TrimSpace(in.Currency))
	in.Reason = strings.TrimSpace(in.Reason)
	in.Reference = strings.TrimSpace(in.Reference)
	in.OperationKey = strings.TrimSpace(in.OperationKey)
	unitCost, err := transactions.ParseAmount(in.UnitCost, in.Currency, in.Locale)
	if err != nil || unitCost <= 0 || in.Quantity <= 0 || unitCost > math.MaxInt64/in.Quantity || in.SupplierID <= 0 || in.ExpectedRevision < 1 || !validDate(in.EffectiveOn) || (in.Reference != "" && !validText(in.Reference, 1000)) || !validText(in.OperationKey, 200) || (in.Reason != "" && !validText(in.Reason, 1000)) || (in.AccountID == 0 && (!validDate(in.DueOn) || in.DueOn < in.EffectiveOn)) || (in.AccountID != 0 && (in.AccountID < 0 || in.DueOn != "")) {
		return Purchase{}, ErrInvalidInput
	}
	in.UnitCost = ""
	in.Locale = ""
	raw, err := json.Marshal(struct {
		Entry    int64
		Input    PurchaseInput
		UnitCost int64
	}{int64(entry), in, unitCost})
	if err != nil {
		return Purchase{}, err
	}
	digest := sha256.Sum256(raw)
	hash := hex.EncodeToString(digest[:])
	for attempt := 0; ; attempt++ {
		p, e := s.purchase(ctx, actor, workspace, entry, in, unitCost, hash)
		var state interface{ SQLState() string }
		if attempt >= 2 || !errors.As(e, &state) || (state.SQLState() != "40001" && state.SQLState() != "23505" && state.SQLState() != "40P01") {
			return p, e
		}
		if err := ctx.Err(); err != nil {
			return Purchase{}, err
		}
	}
}

func (s *Service) purchase(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, entry catalog.EntryID, in PurchaseInput, unitCost int64, hash string) (Purchase, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Purchase{}, err
	}
	defer tx.Rollback()
	if err = s.authorize(ctx, tx, actor, workspace, "inventory:read", "inventory:update", "catalog_entries:read"); err != nil {
		return Purchase{}, err
	}
	fs := finance.NewService(s.db, s.auth)
	if err = fs.AuthorizeInventoryPurchaseInTx(ctx, tx, actor, workspace, in.AccountID, 0); err != nil {
		return Purchase{}, err
	}
	var oldHash, body string
	var creator identity.UserID
	var payableID int64
	err = tx.QueryRowContext(ctx, `SELECT request_hash,result_json,created_by,payable_id FROM inventory_purchases WHERE workspace_id=$1 AND operation_key=$2`, workspace, in.OperationKey).Scan(&oldHash, &body, &creator, &payableID)
	if err == nil {
		if oldHash != hash || creator != actor.UserID {
			return Purchase{}, ErrConflict
		}
		if err = fs.AuthorizeInventoryPurchaseInTx(ctx, tx, actor, workspace, in.AccountID, payableID); err != nil {
			return Purchase{}, err
		}
		var snapshot purchaseSnapshot
		if err = json.Unmarshal([]byte(body), &snapshot); err != nil {
			return Purchase{}, err
		}
		p := snapshot.purchase()
		p.AccountID = in.AccountID
		return p, tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Purchase{}, err
	}
	if err = entryExists(ctx, tx, workspace, entry, true); err != nil {
		return Purchase{}, err
	}
	var opening string
	var revision int64
	err = tx.QueryRowContext(ctx, `UPDATE inventory_stock SET revision=revision WHERE workspace_id=$1 AND entry_id=$2 RETURNING opening_on,revision`, workspace, entry).Scan(&opening, &revision)
	if errors.Is(err, sql.ErrNoRows) {
		return Purchase{}, ErrNotTracked
	}
	if err != nil {
		return Purchase{}, err
	}
	if in.EffectiveOn < opening {
		return Purchase{}, ErrInvalidInput
	}
	if revision != in.ExpectedRevision {
		return Purchase{}, ErrConflict
	}
	var laterConsumption bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM inventory_movements WHERE workspace_id=$1 AND entry_id=$2 AND quantity<0 AND effective_on>=$3)`, workspace, entry, in.EffectiveOn).Scan(&laterConsumption); err != nil {
		return Purchase{}, err
	}
	if laterConsumption {
		return Purchase{}, ErrConflict
	}
	var used bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM inventory_movements WHERE workspace_id=$1 AND operation_key=$2) OR EXISTS(SELECT 1 FROM finance_account_movements WHERE workspace_id=$1 AND operation_key=$2) OR EXISTS(SELECT 1 FROM inventory_cost_lot_revisions WHERE workspace_id=$1 AND operation_key=$2)`, workspace, in.OperationKey).Scan(&used); err != nil {
		return Purchase{}, err
	}
	if used {
		return Purchase{}, ErrConflict
	}
	due := in.DueOn
	if in.AccountID != 0 {
		due = in.EffectiveOn
	}
	payableID, accountMovementID, err := fs.CreateInventoryPayableInTx(ctx, tx, actor, workspace, finance.InventoryPurchaseInput{SupplierID: in.SupplierID, AccountID: in.AccountID, CategoryID: in.CategoryID, PaymentMethod: in.PaymentMethod, Currency: in.Currency, AmountMinor: unitCost * in.Quantity, EffectiveOn: in.EffectiveOn, DueOn: due, Reason: in.Reason, OperationKey: in.OperationKey})
	if err != nil {
		return Purchase{}, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE inventory_stock SET revision=revision+1 WHERE workspace_id=$1 AND entry_id=$2`, workspace, entry); err != nil {
		return Purchase{}, err
	}
	now := time.Now().UTC()
	created := now.Format(time.RFC3339Nano)
	var movementID int64
	err = tx.QueryRowContext(ctx, `INSERT INTO inventory_movements(workspace_id,entry_id,quantity,effective_on,reason,kind,created_by,created_at,operation_key,expected_revision,result_quantity,result_revision) VALUES($1,$2,$3,$4,'Inventory purchase','adjustment',$5,$6,$7,$8,0,$9) RETURNING id`, workspace, entry, in.Quantity, in.EffectiveOn, actor.UserID, created, in.OperationKey, revision, revision+1).Scan(&movementID)
	if err != nil {
		return Purchase{}, err
	}
	v, err := stock(ctx, tx, workspace, entry)
	if err != nil {
		return Purchase{}, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE inventory_movements SET result_quantity=$1 WHERE id=$2 AND workspace_id=$3`, v.Quantity, movementID, workspace); err != nil {
		return Purchase{}, err
	}
	var purchaseID int64
	var account any
	if accountMovementID != 0 {
		account = accountMovementID
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO inventory_purchases(workspace_id,entry_id,supplier_id,quantity,unit_cost_minor,currency,effective_on,due_on,reference,payable_id,account_movement_id,movement_id,created_by,created_at,operation_key,request_hash,result_json) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,'') RETURNING id`, workspace, entry, in.SupplierID, in.Quantity, unitCost, in.Currency, in.EffectiveOn, in.DueOn, in.Reference, payableID, account, movementID, actor.UserID, created, in.OperationKey, hash).Scan(&purchaseID)
	if err != nil {
		return Purchase{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO inventory_purchase_lots(workspace_id,purchase_id,entry_id,quantity,unit_cost_minor,currency,effective_on) VALUES($1,$2,$3,$4,$5,$6,$7)`, workspace, purchaseID, entry, in.Quantity, unitCost, in.Currency, in.EffectiveOn); err != nil {
		return Purchase{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO inventory_cost_lot_order(workspace_id,entry_id,source,source_id) VALUES($1,$2,'purchase',$3)`, workspace, entry, purchaseID); err != nil {
		return Purchase{}, err
	}
	p := Purchase{ID: purchaseID, EntryID: entry, SupplierID: in.SupplierID, AccountID: in.AccountID, Quantity: in.Quantity, UnitCostMinor: unitCost, TotalMinor: unitCost * in.Quantity, Currency: in.Currency, EffectiveOn: in.EffectiveOn, DueOn: in.DueOn, Reference: in.Reference, PayableID: payableID, AccountMovementID: accountMovementID, Stock: v}
	encoded, err := json.Marshal(p.snapshot())
	if err != nil {
		return Purchase{}, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE inventory_purchases SET result_json=$1 WHERE workspace_id=$2 AND id=$3`, string(encoded), workspace, purchaseID); err != nil {
		return Purchase{}, err
	}
	if err = s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "inventory.purchase.created", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "inventory_purchase", TargetKey: purchaseID, Action: "inventory.purchase.create", Outcome: "success", Metadata: "{}", CreatedAt: now}); err != nil {
		return Purchase{}, err
	}
	return p, tx.Commit()
}
