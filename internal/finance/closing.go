package finance

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"time"

	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/identity"
)

type ClosingRow struct {
	AmountMinor int64      `json:"amountMinor,string"`
	Sources     []Movement `json:"sources"`
}

type ClosingAccount struct {
	ID                 AccountID       `json:"id"`
	Name               string          `json:"name"`
	Currency           string          `json:"currency"`
	OpeningAmountMinor int64           `json:"openingAmountMinor,string"`
	OpeningOn          string          `json:"openingOn"`
	OpeningReference   string          `json:"openingReference"`
	CreatedBy          identity.UserID `json:"createdBy"`
	CreatedAt          string          `json:"createdAt"`
	Archived           bool            `json:"archived"`
	Revision           int64           `json:"revision"`
}

type ClosingObligationCurrency struct {
	Currency    string      `json:"currency"`
	Decimals    int         `json:"decimals"`
	Receivables PositionRow `json:"receivables"`
	Payables    PositionRow `json:"payables"`
}

type ClosingObligations struct {
	Status     string                      `json:"status"`
	Currencies []ClosingObligationCurrency `json:"currencies"`
}

type ClosingReport struct {
	Account     ClosingAccount     `json:"account"`
	Period      string             `json:"period"`
	Start       string             `json:"start"`
	End         string             `json:"end"`
	Decimals    int                `json:"decimals"`
	Opening     ClosingRow         `json:"opening"`
	Receipts    ClosingRow         `json:"receipts"`
	Payments    ClosingRow         `json:"payments"`
	Transfers   ClosingRow         `json:"transfers"`
	Closing     ClosingRow         `json:"closing"`
	Obligations ClosingObligations `json:"obligations"`
}

type ClosingAccountChoice struct {
	ID       AccountID `json:"id"`
	Name     string    `json:"name"`
	Currency string    `json:"currency"`
	Archived bool      `json:"archived"`
}

func (s *Service) ClosingAccountChoices(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, archived bool, page int) ([]ClosingAccountChoice, error) {
	ctx = withReadFeatureAccess(ctx)
	if page < 1 || page > 10000 {
		return nil, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = s.authorize(ctx, tx, actor, workspace, "finance_accounts:read"); err != nil {
		return nil, err
	}
	if err = s.requireKnownSources(ctx, tx, actor, workspace, 0); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id,name,currency,archived FROM finance_accounts WHERE workspace_id=$1 AND archived=$2 ORDER BY name,id LIMIT 51 OFFSET $3`, workspace, archived, (page-1)*50)
	if err != nil {
		return nil, err
	}
	choices := []ClosingAccountChoice{}
	for rows.Next() {
		var choice ClosingAccountChoice
		if err = rows.Scan(&choice.ID, &choice.Name, &choice.Currency, &choice.Archived); err != nil {
			rows.Close()
			return nil, err
		}
		choices = append(choices, choice)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err = rows.Close(); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return choices, nil
}

// Closing reconciles an account at inclusive workspace-local calendar cutoffs.
func (s *Service) Closing(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, accountID AccountID, period, start, end string) (ClosingReport, error) {
	ctx = withReadFeatureAccess(ctx)
	var report ClosingReport
	if accountID <= 0 {
		return report, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return report, err
	}
	defer tx.Rollback()
	if err = s.authorize(ctx, tx, actor, workspace, "finance_accounts:read"); err != nil {
		return report, err
	}
	if end == "" {
		end, err = workspaceToday(ctx, tx, workspace)
		if err != nil {
			return report, err
		}
	}
	endDate, err := time.Parse("2006-01-02", end)
	if err != nil || endDate.Format("2006-01-02") != end {
		return report, ErrInvalidInput
	}
	switch period {
	case "day":
		start = end
	case "seven":
		start = endDate.AddDate(0, 0, -6).Format("2006-01-02")
	case "fifteen":
		start = endDate.AddDate(0, 0, -14).Format("2006-01-02")
	case "month":
		start = endDate.Format("2006-01") + "-01"
	case "custom":
	default:
		return report, ErrInvalidInput
	}
	startDate, err := time.Parse("2006-01-02", start)
	if err != nil || startDate.Format("2006-01-02") != start || start > end {
		return report, ErrInvalidInput
	}
	if err = s.requireKnownSources(ctx, tx, actor, workspace, int64(accountID)); err != nil {
		return report, err
	}
	if err = requireAccountStripeEvidence(ctx, tx, workspace, int64(accountID)); err != nil {
		return ClosingReport{}, err
	}
	a := &report.Account
	err = tx.QueryRowContext(ctx, `SELECT a.id,a.name,a.currency,a.opening_amount_minor,a.opening_on,a.opening_reference,a.created_by,a.created_at,a.archived,a.revision FROM finance_accounts a WHERE a.workspace_id=$1 AND a.id=$2`, workspace, accountID).Scan(&a.ID, &a.Name, &a.Currency, &a.OpeningAmountMinor, &a.OpeningOn, &a.OpeningReference, &a.CreatedBy, &a.CreatedAt, &a.Archived, &a.Revision)
	if errors.Is(err, sql.ErrNoRows) {
		return ClosingReport{}, identity.ErrNotFound
	}
	if err != nil {
		return ClosingReport{}, err
	}
	if start < report.Account.OpeningOn {
		return ClosingReport{}, ErrInvalidInput
	}
	currencies, err := currency.List(ctx, tx, workspace)
	if err != nil {
		return ClosingReport{}, err
	}
	found := false
	for _, c := range currencies {
		if c.Code == report.Account.Currency {
			report.Decimals, found = c.Decimals, true
			break
		}
	}
	if !found {
		return ClosingReport{}, ErrPositionUnresolved
	}
	report.Period, report.Start, report.End = period, start, end
	report.Opening.Sources = []Movement{}
	report.Receipts.Sources = []Movement{}
	report.Payments.Sources = []Movement{}
	report.Transfers.Sources = []Movement{}
	report.Closing.Sources = []Movement{}
	rows, err := tx.QueryContext(ctx, `SELECT m.id,m.account_id,m.amount_minor,m.effective_on,m.source_type,m.source_id,m.created_by,m.created_at,COALESCE(e.id,0),COALESCE(e.description,''),COALESCE(d.reason,p.reason,''),COALESCE((SELECT original.movement_id FROM finance_direct_movements original WHERE original.workspace_id=d.workspace_id AND original.id=d.correction_of),(SELECT original.movement_id FROM finance_principal_movements original WHERE original.workspace_id=p.workspace_id AND original.id=p.correction_of),0),(EXISTS(SELECT 1 FROM finance_direct_movements c WHERE c.workspace_id=d.workspace_id AND c.correction_of=d.id) OR EXISTS(SELECT 1 FROM finance_principal_movements c WHERE c.workspace_id=p.workspace_id AND c.correction_of=p.id)) FROM finance_account_movements m LEFT JOIN finance_direct_movements d ON d.workspace_id=m.workspace_id AND d.movement_id=m.id LEFT JOIN finance_principal_movements p ON p.workspace_id=m.workspace_id AND p.movement_id=m.id LEFT JOIN transactions_entries e ON e.workspace_id=d.workspace_id AND e.id=d.transaction_id WHERE m.workspace_id=$1 AND m.account_id=$2 AND m.effective_on<=$3 ORDER BY m.effective_on,m.id`, workspace, accountID, end)
	if err != nil {
		return ClosingReport{}, err
	}
	var movements []Movement
	for rows.Next() {
		var m Movement
		if err = rows.Scan(&m.ID, &m.AccountID, &m.AmountMinor, &m.EffectiveOn, &m.SourceType, &m.SourceID, &m.CreatedBy, &m.CreatedAt, &m.TransactionID, &m.Description, &m.Reason, &m.OriginalMovementID, &m.Corrected); err != nil {
			rows.Close()
			return ClosingReport{}, err
		}
		movements = append(movements, m)
	}
	if err = rows.Err(); err != nil {
		rows.Close()
		return ClosingReport{}, err
	}
	if err = rows.Close(); err != nil {
		return ClosingReport{}, err
	}
	openingCount := 0
	for _, m := range movements {
		if m.SourceType == "opening" {
			openingCount++
			if m.EffectiveOn != report.Account.OpeningOn || m.AmountMinor != report.Account.OpeningAmountMinor {
				return ClosingReport{}, ErrPositionUnresolved
			}
		}
		if m.SourceType == "provider_settlement" {
			settlementID, e := strconv.ParseInt(m.SourceID, 10, 64)
			if e != nil {
				return ClosingReport{}, ErrPositionUnresolved
			}
			m.SettlementID = &settlementID
		}
		if m.SourceType == "transfer" || m.SourceType == "transfer_correction" {
			var sourceAccount AccountID
			var sourceMovement, destinationMovement, originalSource, originalDestination MovementID
			err = tx.QueryRowContext(ctx, `SELECT t.source_account_id,t.source_movement_id,t.destination_movement_id,CASE WHEN t.source_account_id=$3 THEN t.destination_account_id ELSE t.source_account_id END,t.reason,COALESCE(o.source_movement_id,0),COALESCE(o.destination_movement_id,0),EXISTS(SELECT 1 FROM finance_transfers c WHERE c.workspace_id=t.workspace_id AND c.correction_of=t.id) FROM finance_transfers t LEFT JOIN finance_transfers o ON o.workspace_id=t.workspace_id AND o.id=t.correction_of WHERE t.workspace_id=$1 AND CAST(t.id AS TEXT)=$2`, workspace, m.SourceID, accountID).Scan(&sourceAccount, &sourceMovement, &destinationMovement, &m.CounterpartAccountID, &m.Reason, &originalSource, &originalDestination, &m.Corrected)
			if err != nil {
				return ClosingReport{}, err
			}
			m.TransferID = sourceMovement
			if accountID == sourceAccount {
				m.CounterpartMovementID, m.OriginalMovementID = destinationMovement, originalSource
			} else {
				m.CounterpartMovementID, m.OriginalMovementID = sourceMovement, originalDestination
			}
		}
		add := func(row *ClosingRow) error {
			var e error
			row.AmountMinor, e = positionAdd(row.AmountMinor, m.AmountMinor)
			if e == nil {
				row.Sources = append(row.Sources, m)
			}
			return e
		}
		if err = add(&report.Closing); err != nil {
			return ClosingReport{}, err
		}
		if m.EffectiveOn < start || m.SourceType == "opening" {
			if err = add(&report.Opening); err != nil {
				return ClosingReport{}, err
			}
			continue
		}
		row := &report.Receipts
		switch m.SourceType {
		case "transfer", "transfer_correction":
			row = &report.Transfers
		case "payable_payment", "payable_payment_correction":
			row = &report.Payments
		case "direct_correction", "principal_correction":
			if m.AmountMinor > 0 {
				row = &report.Payments
			}
		default:
			if m.AmountMinor < 0 {
				row = &report.Payments
			}
		}
		if err = add(row); err != nil {
			return ClosingReport{}, err
		}
	}
	if openingCount != 1 {
		return ClosingReport{}, ErrPositionUnresolved
	}
	position, err := s.reportInTx(ctx, tx, actor, workspace, end)
	report.Obligations.Currencies = []ClosingObligationCurrency{}
	switch {
	case errors.Is(err, identity.ErrForbidden):
		report.Obligations.Status = "restricted"
	case errors.Is(err, ErrPositionUnresolved), errors.Is(err, ErrConflict):
		report.Obligations.Status = "unresolved"
	case err != nil:
		return ClosingReport{}, err
	default:
		report.Obligations.Status = "available"
		for _, group := range position.Currencies {
			if group.Receivables.Sources == nil {
				group.Receivables.Sources = []PositionSource{}
			}
			if group.Payables.Sources == nil {
				group.Payables.Sources = []PositionSource{}
			}
			report.Obligations.Currencies = append(report.Obligations.Currencies, ClosingObligationCurrency{Currency: group.Currency, Decimals: group.Decimals, Receivables: group.Receivables, Payables: group.Payables})
		}
	}
	if err = tx.Commit(); err != nil {
		return ClosingReport{}, err
	}
	return report, nil
}
