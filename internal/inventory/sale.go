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
	workspacecurrency "example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type SaleInput struct {
	PriceID, Quantity, ExpectedRevision, ExpectedPriceRevision       int64
	AgreedPrice, Currency, Locale, EffectiveOn, Reason, OperationKey string
}

type Sale struct {
	ID, MovementID, CorrectionOf, PriceID, Quantity int64
	EntryID                                         catalog.EntryID
	ListedPriceMinor                                *int64
	AgreedPriceMinor                                int64
	Currency, EffectiveOn, Reason                   string
	Stock                                           Stock
}

type saleSnapshot struct {
	ID, MovementID, CorrectionOf, PriceID, Quantity, EntryID, AgreedPriceMinor int64
	ListedPriceMinor                                                           *int64
	Currency, EffectiveOn, Reason, StockUnit                                   string
	StockQuantity, StockRevision                                               int64
	StockThreshold                                                             *int64
}

func (s Sale) snapshot() saleSnapshot {
	return saleSnapshot{s.ID, s.MovementID, s.CorrectionOf, s.PriceID, s.Quantity, int64(s.EntryID), s.AgreedPriceMinor, s.ListedPriceMinor, s.Currency, s.EffectiveOn, s.Reason, s.Stock.Unit, s.Stock.Quantity, s.Stock.Revision, s.Stock.Threshold}
}

func (s saleSnapshot) sale() Sale {
	return Sale{ID: s.ID, MovementID: s.MovementID, CorrectionOf: s.CorrectionOf, PriceID: s.PriceID, Quantity: s.Quantity, EntryID: catalog.EntryID(s.EntryID), ListedPriceMinor: s.ListedPriceMinor, AgreedPriceMinor: s.AgreedPriceMinor, Currency: s.Currency, EffectiveOn: s.EffectiveOn, Reason: s.Reason, Stock: Stock{EntryID: catalog.EntryID(s.EntryID), Unit: s.StockUnit, Quantity: s.StockQuantity, Revision: s.StockRevision, Threshold: s.StockThreshold}}
}

// RecordSale records stock and its immutable sale source in the same transaction.
func (s *Service) RecordSale(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, entry catalog.EntryID, in SaleInput) (Sale, error) {
	in.Currency = strings.ToUpper(strings.TrimSpace(in.Currency))
	in.OperationKey = strings.TrimSpace(in.OperationKey)
	in.Reason = strings.TrimSpace(in.Reason)
	amount, err := transactions.ParseAmount(in.AgreedPrice, in.Currency, in.Locale)
	if err != nil || amount < 0 || in.Quantity <= 0 || (amount > 0 && in.Quantity > math.MaxInt64/amount) || in.PriceID <= 0 || in.ExpectedRevision <= 0 || in.ExpectedPriceRevision <= 0 || !validDate(in.EffectiveOn) || !validText(in.OperationKey, 200) || (in.Reason != "" && !validText(in.Reason, 1000)) {
		return Sale{}, ErrInvalidInput
	}
	in.AgreedPrice, in.Locale = "", ""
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
		var result saleSnapshot
		if err = json.Unmarshal([]byte(body), &result); err != nil {
			return Sale{}, err
		}
		return result.sale(), tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Sale{}, err
	}
	if err = entryExists(ctx, tx, workspace, entry, true); err != nil {
		return Sale{}, err
	}
	day, err := today(ctx, tx, workspace)
	if err != nil {
		return Sale{}, err
	}
	if in.EffectiveOn < day && !validText(in.Reason, 1000) {
		return Sale{}, ErrInvalidInput
	}
	var mode, currency string
	var listed sql.NullString
	var priceRevision int64
	err = tx.QueryRowContext(ctx, `SELECT p.mode,p.amount,p.currency,r.revision FROM catalog_prices p JOIN catalog_entries e ON e.id=p.entry_id JOIN catalog_price_revision_seeds r ON r.price_id=p.id WHERE e.workspace_id=$1 AND e.id=$2 AND p.id=$3`, workspace, entry, in.PriceID).Scan(&mode, &listed, &currency, &priceRevision)
	if errors.Is(err, sql.ErrNoRows) {
		return Sale{}, ErrInvalidInput
	}
	if err != nil {
		return Sale{}, err
	}
	if currency != in.Currency {
		return Sale{}, ErrInvalidInput
	}
	if priceRevision != in.ExpectedPriceRevision {
		return Sale{}, ErrConflict
	}
	currencies, err := workspacecurrency.List(ctx, tx, workspace)
	if err != nil {
		return Sale{}, err
	}
	enabled := false
	for _, c := range currencies {
		if c.Code == currency {
			enabled = true
			break
		}
	}
	if !enabled {
		return Sale{}, ErrInvalidInput
	}
	var snapshot *int64
	if mode == "fixed" && listed.Valid {
		value, e := transactions.ParseAmount(listed.String, currency, "en")
		if e != nil || value < 0 {
			return Sale{}, ErrConflict
		}
		snapshot = &value
		if value != amount {
			if !validText(in.Reason, 1000) {
				return Sale{}, ErrInvalidInput
			}
			if err = s.adjustmentAccess(ctx, tx, actor, workspace); err != nil {
				return Sale{}, err
			}
		}
	} else if mode != "manual" || listed.Valid {
		return Sale{}, ErrConflict
	}
	reason := in.Reason
	if reason == "" {
		reason = "Inventory sale"
	}
	movement, _, err := ConsumeFIFOInTx(ctx, tx, workspace, entry, CostMovementInput{Quantity: in.Quantity, EffectiveOn: in.EffectiveOn, Reason: reason, OperationKey: in.OperationKey, ExpectedRevision: in.ExpectedRevision, ActorID: actor.UserID})
	if err != nil {
		return Sale{}, err
	}
	v, err := stock(ctx, tx, workspace, entry)
	if err != nil {
		return Sale{}, err
	}
	now := time.Now().UTC()
	result := Sale{MovementID: movement, PriceID: in.PriceID, Quantity: in.Quantity, EntryID: entry, ListedPriceMinor: snapshot, AgreedPriceMinor: amount, Currency: currency, EffectiveOn: in.EffectiveOn, Reason: in.Reason, Stock: v}
	err = tx.QueryRowContext(ctx, `INSERT INTO inventory_sales(workspace_id,entry_id,movement_id,price_id,listed_price_minor,agreed_price_minor,currency,quantity,effective_on,reason,created_by,created_at,operation_key,request_hash,result_json) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,'') RETURNING id`, workspace, entry, movement, in.PriceID, snapshot, amount, currency, in.Quantity, in.EffectiveOn, in.Reason, actor.UserID, now.Format(time.RFC3339Nano), in.OperationKey, hash).Scan(&result.ID)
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
	if err = s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{EventType: "inventory.sale.created", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: workspace, TargetType: "inventory_sale", TargetKey: result.ID, Action: "inventory.sale.create", Outcome: "success", Metadata: "{}", CreatedAt: now}); err != nil {
		return Sale{}, err
	}
	return result, tx.Commit()
}
