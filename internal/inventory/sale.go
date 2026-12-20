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
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/catalog"
	workspacecurrency "example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type SaleInput struct {
	PriceID, Quantity, ExpectedRevision, ExpectedPriceRevision       int64
	AgreedPrice, Currency, Locale, EffectiveOn, Reason, OperationKey string
	RecordReceipt                                                    bool
	AccountID                                                        finance.AccountID
	PaymentMethod, SupportReference                                  string
}

type Sale struct {
	ID, MovementID, CorrectionOf, PriceID, Quantity int64
	EntryID                                         catalog.EntryID
	ListedPriceMinor                                *int64
	AgreedPriceMinor, TotalMinor                    int64
	MarginMinor                                     *int64
	Currency, EffectiveOn, Reason                   string
	SupportReference                                string
	CostAmounts                                     []SaleCost
	Receipt                                         *SaleReceipt
	HasReceipt                                      bool
	Stock                                           Stock
}

type saleSnapshot struct {
	ID, MovementID, CorrectionOf, PriceID, Quantity, EntryID, AgreedPriceMinor, TotalMinor int64
	ListedPriceMinor                                                                       *int64
	MarginMinor                                                                            *int64
	Currency, EffectiveOn, Reason, SupportReference, StockUnit                             string
	StockQuantity, StockRevision                                                           int64
	StockThreshold                                                                         *int64
	CostAmounts                                                                            []SaleCost
	Receipt                                                                                *saleReceiptSnapshot
}

func (s Sale) snapshot() saleSnapshot {
	var receipt *saleReceiptSnapshot
	if s.Receipt != nil {
		snapshot := s.Receipt.snapshot()
		receipt = &snapshot
	}
	return saleSnapshot{ID: s.ID, MovementID: s.MovementID, CorrectionOf: s.CorrectionOf, PriceID: s.PriceID, Quantity: s.Quantity, EntryID: int64(s.EntryID), AgreedPriceMinor: s.AgreedPriceMinor, TotalMinor: s.TotalMinor, ListedPriceMinor: s.ListedPriceMinor, MarginMinor: s.MarginMinor, Currency: s.Currency, EffectiveOn: s.EffectiveOn, Reason: s.Reason, SupportReference: s.SupportReference, StockUnit: s.Stock.Unit, StockQuantity: s.Stock.Quantity, StockRevision: s.Stock.Revision, StockThreshold: s.Stock.Threshold, CostAmounts: s.CostAmounts, Receipt: receipt}
}

func (s saleSnapshot) sale() Sale {
	v := Sale{ID: s.ID, MovementID: s.MovementID, CorrectionOf: s.CorrectionOf, PriceID: s.PriceID, Quantity: s.Quantity, EntryID: catalog.EntryID(s.EntryID), ListedPriceMinor: s.ListedPriceMinor, AgreedPriceMinor: s.AgreedPriceMinor, TotalMinor: s.TotalMinor, MarginMinor: s.MarginMinor, Currency: s.Currency, EffectiveOn: s.EffectiveOn, Reason: s.Reason, SupportReference: s.SupportReference, CostAmounts: s.CostAmounts, HasReceipt: s.Receipt != nil, Stock: Stock{EntryID: catalog.EntryID(s.EntryID), Unit: s.StockUnit, Quantity: s.StockQuantity, Revision: s.StockRevision, Threshold: s.StockThreshold}}
	if v.TotalMinor == 0 && v.AgreedPriceMinor > 0 && v.Quantity > 0 {
		if total, err := saleTotal(v.AgreedPriceMinor, v.Quantity); err == nil {
			v.TotalMinor = total
		}
	}
	if s.Receipt != nil {
		receipt := s.Receipt.receipt()
		v.Receipt = &receipt
	}
	if v.CostAmounts == nil {
		v.CostAmounts = []SaleCost{}
	}
	if v.MarginMinor == nil {
		v.MarginMinor = saleMargin(v.TotalMinor, v.Currency, v.CostAmounts)
	}
	return v
}

func normalizeSaleInput(in *SaleInput) (int64, error) {
	in.Currency = strings.ToUpper(strings.TrimSpace(in.Currency))
	in.OperationKey = strings.TrimSpace(in.OperationKey)
	in.Reason = strings.TrimSpace(in.Reason)
	in.PaymentMethod = strings.TrimSpace(in.PaymentMethod)
	in.SupportReference = strings.TrimSpace(in.SupportReference)
	amount, err := transactions.ParseAmount(in.AgreedPrice, in.Currency, in.Locale)
	if err != nil || amount < 0 || in.Quantity <= 0 || (amount > 0 && in.Quantity > math.MaxInt64/amount) || in.PriceID <= 0 || in.ExpectedRevision <= 0 || in.ExpectedPriceRevision <= 0 || !validDate(in.EffectiveOn) || !validText(in.OperationKey, 200) || (in.Reason != "" && !validText(in.Reason, 1000)) || (in.SupportReference != "" && !validText(in.SupportReference, 1000)) {
		return 0, ErrInvalidInput
	}
	if amount == 0 {
		in.RecordReceipt = false
	}
	if in.RecordReceipt {
		if in.AccountID <= 0 || !validText(in.PaymentMethod, 64) {
			return 0, ErrInvalidInput
		}
	} else {
		in.AccountID = 0
		in.PaymentMethod = ""
	}
	in.AgreedPrice, in.Locale = "", ""
	return amount, nil
}

func previewOperationKey() string {
	var key [16]byte
	if _, err := rand.Read(key[:]); err != nil {
		return "preview-" + hex.EncodeToString([]byte(time.Now().UTC().Format(time.RFC3339Nano)))
	}
	return hex.EncodeToString(key[:])
}

// PreviewSale validates a sale and computes FIFO cost and margin without recording changes.
func (s *Service) PreviewSale(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, entry catalog.EntryID, in SaleInput) (Sale, error) {
	if in.OperationKey == "" {
		in.OperationKey = previewOperationKey()
	}
	amount, err := normalizeSaleInput(&in)
	if err != nil {
		return Sale{}, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Sale{}, err
	}
	defer tx.Rollback()
	if err = s.authorize(ctx, tx, actor, workspace, "inventory:read", "inventory:update", "catalog_entries:read", "prices:read", "currencies:read"); err != nil {
		return Sale{}, err
	}
	if err = entryExists(ctx, tx, workspace, entry, true); err != nil {
		return Sale{}, err
	}
	currency, listed, err := s.validateSalePrice(ctx, tx, actor, workspace, entry, in, amount)
	if err != nil {
		return Sale{}, err
	}
	fs := finance.NewService(s.db, s.auth)
	if in.RecordReceipt {
		if err = fs.AuthorizeInventorySaleReceiptInTx(ctx, tx, actor, workspace, in.AccountID); err != nil {
			return Sale{}, err
		}
	}
	reason := in.Reason
	if reason == "" {
		reason = "Inventory sale"
	}
	previewKey := previewOperationKey()
	_, allocations, err := ConsumeFIFOInTx(ctx, tx, workspace, entry, CostMovementInput{Quantity: in.Quantity, EffectiveOn: in.EffectiveOn, Reason: reason, OperationKey: previewKey, ExpectedRevision: in.ExpectedRevision, ActorID: actor.UserID})
	if err != nil {
		return Sale{}, err
	}
	costs, err := saleCostAmounts(allocations)
	if err != nil {
		return Sale{}, err
	}
	total, err := saleTotal(amount, in.Quantity)
	if err != nil {
		return Sale{}, err
	}
	accountName := ""
	if in.RecordReceipt {
		var e error
		accountName, e = fs.ValidateInventorySaleReceiptInTx(ctx, tx, actor, workspace, in.AccountID, currency, in.EffectiveOn)
		if e != nil {
			return Sale{}, e
		}
	}
	v, err := stock(ctx, tx, workspace, entry)
	if err != nil {
		return Sale{}, err
	}
	result := Sale{PriceID: in.PriceID, Quantity: in.Quantity, EntryID: entry, ListedPriceMinor: listed, AgreedPriceMinor: amount, TotalMinor: total, MarginMinor: saleMargin(total, currency, costs), Currency: currency, EffectiveOn: in.EffectiveOn, Reason: in.Reason, SupportReference: in.SupportReference, CostAmounts: costs, Stock: v}
	if in.RecordReceipt {
		result.HasReceipt = true
		result.Receipt = &SaleReceipt{AccountID: in.AccountID, AccountName: accountName, AmountMinor: total, Currency: currency, EffectiveOn: in.EffectiveOn, PaymentMethod: in.PaymentMethod, SupportReference: in.SupportReference}
	}
	return result, nil
}

func (s *Service) validateSalePrice(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, entry catalog.EntryID, in SaleInput, amount int64) (string, *int64, error) {
	day, err := today(ctx, tx, workspace)
	if err != nil {
		return "", nil, err
	}
	if in.EffectiveOn < day && !validText(in.Reason, 1000) {
		return "", nil, ErrInvalidInput
	}
	var mode, currency string
	var listed sql.NullString
	var priceRevision int64
	err = tx.QueryRowContext(ctx, `SELECT p.mode,p.amount,p.currency,r.revision FROM catalog_prices p JOIN catalog_entries e ON e.id=p.entry_id JOIN catalog_price_revision_seeds r ON r.price_id=p.id WHERE e.workspace_id=$1 AND e.id=$2 AND p.id=$3`, workspace, entry, in.PriceID).Scan(&mode, &listed, &currency, &priceRevision)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, ErrInvalidInput
	}
	if err != nil {
		return "", nil, err
	}
	if currency != in.Currency {
		return "", nil, ErrInvalidInput
	}
	if priceRevision != in.ExpectedPriceRevision {
		return "", nil, ErrConflict
	}
	currencies, err := workspacecurrency.List(ctx, tx, workspace)
	if err != nil {
		return "", nil, err
	}
	enabled := false
	for _, c := range currencies {
		if c.Code == currency {
			enabled = true
			break
		}
	}
	if !enabled {
		return "", nil, ErrInvalidInput
	}
	var snapshot *int64
	if mode == "fixed" && listed.Valid {
		value, e := transactions.ParseAmount(listed.String, currency, "en")
		if e != nil || value < 0 {
			return "", nil, ErrConflict
		}
		snapshot = &value
		if value != amount {
			if !validText(in.Reason, 1000) {
				return "", nil, ErrInvalidInput
			}
			if err = s.adjustmentAccess(ctx, tx, actor, workspace); err != nil {
				return "", nil, err
			}
		}
	} else if mode != "manual" || listed.Valid {
		return "", nil, ErrConflict
	}
	return currency, snapshot, nil
}

// RecordSale records stock, its immutable sale source, FIFO cost and an optional receipt atomically.
func (s *Service) RecordSale(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, entry catalog.EntryID, in SaleInput) (Sale, error) {
	amount, err := normalizeSaleInput(&in)
	if err != nil {
		return Sale{}, err
	}
	raw, err := json.Marshal(struct {
		Entry  catalog.EntryID
		Input  SaleInput
		Amount int64
	}{entry, in, amount})
	if err != nil {
		return Sale{}, err
	}
	digest := sha256.Sum256(raw)
	hash := hex.EncodeToString(digest[:])
	for attempt := 0; ; attempt++ {
		result, e := s.recordSale(ctx, actor, workspace, entry, in, amount, hash)
		var state interface{ SQLState() string }
		if attempt >= 2 || !errors.As(e, &state) || (state.SQLState() != "40001" && state.SQLState() != "23505" && state.SQLState() != "40P01") {
			return result, e
		}
		if err := ctx.Err(); err != nil {
			return Sale{}, err
		}
	}
}

func (s *Service) recordSale(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, entry catalog.EntryID, in SaleInput, amount int64, hash string) (Sale, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Sale{}, err
	}
	defer tx.Rollback()
	if err = s.authorize(ctx, tx, actor, workspace, "inventory:read", "inventory:update", "catalog_entries:read", "prices:read", "currencies:read"); err != nil {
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
			fs := finance.NewService(s.db, s.auth)
			readable, e := fs.InventorySaleReceiptReadableInTx(ctx, tx, actor, workspace, result.Receipt.DirectID)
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
	if err = entryExists(ctx, tx, workspace, entry, true); err != nil {
		return Sale{}, err
	}
	currency, listed, err := s.validateSalePrice(ctx, tx, actor, workspace, entry, in, amount)
	if err != nil {
		return Sale{}, err
	}
	fs := finance.NewService(s.db, s.auth)
	if in.RecordReceipt {
		if err = fs.AuthorizeInventorySaleReceiptInTx(ctx, tx, actor, workspace, in.AccountID); err != nil {
			return Sale{}, err
		}
	}
	reason := in.Reason
	if reason == "" {
		reason = "Inventory sale"
	}
	movement, allocations, err := ConsumeFIFOInTx(ctx, tx, workspace, entry, CostMovementInput{Quantity: in.Quantity, EffectiveOn: in.EffectiveOn, Reason: reason, OperationKey: in.OperationKey, ExpectedRevision: in.ExpectedRevision, ActorID: actor.UserID})
	if err != nil {
		return Sale{}, err
	}
	costs, err := saleCostAmounts(allocations)
	if err != nil {
		return Sale{}, err
	}
	total, err := saleTotal(amount, in.Quantity)
	if err != nil {
		return Sale{}, err
	}
	v, err := stock(ctx, tx, workspace, entry)
	if err != nil {
		return Sale{}, err
	}
	now := time.Now().UTC()
	created := now.Format(time.RFC3339Nano)
	result := Sale{MovementID: movement, PriceID: in.PriceID, Quantity: in.Quantity, EntryID: entry, ListedPriceMinor: listed, AgreedPriceMinor: amount, TotalMinor: total, MarginMinor: saleMargin(total, currency, costs), Currency: currency, EffectiveOn: in.EffectiveOn, Reason: in.Reason, SupportReference: in.SupportReference, CostAmounts: costs, Stock: v}
	err = tx.QueryRowContext(ctx, `INSERT INTO inventory_sales(workspace_id,entry_id,movement_id,price_id,listed_price_minor,agreed_price_minor,currency,quantity,effective_on,reason,support_reference,created_by,created_at,operation_key,request_hash,result_json) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,'') RETURNING id`, workspace, entry, movement, in.PriceID, listed, amount, currency, in.Quantity, in.EffectiveOn, in.Reason, in.SupportReference, actor.UserID, created, in.OperationKey, hash).Scan(&result.ID)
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
	if in.RecordReceipt {
		receipt, e := fs.CreateInventorySaleReceiptInTx(ctx, tx, actor, workspace, finance.InventorySaleReceiptInput{AccountID: in.AccountID, AmountMinor: total, Currency: currency, EffectiveOn: in.EffectiveOn, PaymentMethod: in.PaymentMethod, SupportReference: in.SupportReference, Reason: in.Reason, OperationKey: in.OperationKey})
		if e != nil {
			return Sale{}, e
		}
		var receiptID int64
		err = tx.QueryRowContext(ctx, `INSERT INTO inventory_sale_receipts(workspace_id,sale_id,account_id,direct_id,movement_id,amount_minor,currency,effective_on,payment_method,support_reference,created_by,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) RETURNING id`, workspace, result.ID, receipt.AccountID, receipt.DirectID, receipt.MovementID, receipt.AmountMinor, receipt.Currency, receipt.EffectiveOn, receipt.PaymentMethod, receipt.SupportReference, receipt.CreatedBy, receipt.CreatedAt).Scan(&receiptID)
		if err != nil {
			return Sale{}, err
		}
		result.HasReceipt = true
		result.Receipt = &SaleReceipt{ID: receiptID, AccountID: receipt.AccountID, AccountName: receipt.AccountName, DirectID: receipt.DirectID, MovementID: receipt.MovementID, TransactionID: receipt.TransactionID, AmountMinor: receipt.AmountMinor, Currency: receipt.Currency, EffectiveOn: receipt.EffectiveOn, PaymentMethod: receipt.PaymentMethod, SupportReference: receipt.SupportReference, CreatedBy: receipt.CreatedBy, CreatedAt: receipt.CreatedAt}
	}
	encoded, err := json.Marshal(result.snapshot())
	if err != nil {
		return Sale{}, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE inventory_sales SET result_json=$1 WHERE workspace_id=$2 AND id=$3`, string(encoded), workspace, result.ID); err != nil {
		return Sale{}, err
	}
	if err = s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "inventory.sale.created", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "inventory_sale", TargetKey: result.ID, Action: "inventory.sale.create", Outcome: "success", Metadata: "{}", CreatedAt: now}); err != nil {
		return Sale{}, err
	}
	return result, tx.Commit()
}
