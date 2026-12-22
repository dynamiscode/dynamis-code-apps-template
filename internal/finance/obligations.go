package finance

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"sort"
	"strconv"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type ObligationLaterPayment struct {
	EffectiveOn string `json:"effectiveOn"`
	AmountMinor int64  `json:"amountMinor,string"`
	Kind        string `json:"kind"`
}

type ObligationBill struct {
	ID                 string                   `json:"id"`
	SupplierName       string                   `json:"supplierName"`
	DocumentNumber     string                   `json:"documentNumber"`
	EffectiveOn        string                   `json:"effectiveOn"`
	DueOn              string                   `json:"dueOn"`
	AmountMinor        int64                    `json:"amountMinor,string"`
	Status             string                   `json:"status"`
	SettledAfterCutoff bool                     `json:"settledAfterCutoff"`
	SettledOn          string                   `json:"settledOn,omitempty"`
	LaterPayments      []ObligationLaterPayment `json:"laterPayments"`
}

type ObligationBillGroup struct {
	Currency    string           `json:"currency"`
	Decimals    int              `json:"decimals"`
	AmountMinor int64            `json:"amountMinor,string"`
	Items       []ObligationBill `json:"items"`
}

type ObligationCard struct {
	ID            string                   `json:"id"`
	Name          string                   `json:"name"`
	EffectiveOn   string                   `json:"effectiveOn"`
	AmountMinor   int64                    `json:"amountMinor,string"`
	Status        string                   `json:"status"`
	LaterPayments []ObligationLaterPayment `json:"laterPayments"`
}

type ObligationCardGroup struct {
	Currency    string           `json:"currency"`
	Decimals    int              `json:"decimals"`
	AmountMinor int64            `json:"amountMinor,string"`
	Items       []ObligationCard `json:"items"`
}

type ObligationLoan struct {
	ID            string                   `json:"id"`
	Counterparty  string                   `json:"counterparty"`
	EffectiveOn   string                   `json:"effectiveOn"`
	AmountMinor   int64                    `json:"amountMinor,string"`
	Status        string                   `json:"status"`
	LaterPayments []ObligationLaterPayment `json:"laterPayments"`
}

type ObligationLoanGroup struct {
	Currency    string           `json:"currency"`
	Decimals    int              `json:"decimals"`
	AmountMinor int64            `json:"amountMinor,string"`
	Items       []ObligationLoan `json:"items"`
}

type ObligationUpcoming struct {
	Kind           string `json:"kind"`
	SourceID       string `json:"sourceId"`
	InstallmentID  string `json:"installmentId,omitempty"`
	Name           string `json:"name"`
	DocumentNumber string `json:"documentNumber,omitempty"`
	Reference      string `json:"reference,omitempty"`
	DueOn          string `json:"dueOn"`
	ScheduledMinor int64  `json:"scheduledMinor,string"`
	PrincipalMinor int64  `json:"principalMinor,string"`
}

type ObligationUpcomingGroup struct {
	Currency       string               `json:"currency"`
	Decimals       int                  `json:"decimals"`
	ScheduledMinor int64                `json:"scheduledMinor,string"`
	Items          []ObligationUpcoming `json:"items"`
}

type ObligationsReport struct {
	Status          string                    `json:"status"`
	Cutoff          string                    `json:"cutoff"`
	UpcomingThrough string                    `json:"upcomingThrough"`
	SupplierBills   []ObligationBillGroup     `json:"supplierBills"`
	CardDebt        []ObligationCardGroup     `json:"cardDebt"`
	Loans           []ObligationLoanGroup     `json:"loans"`
	Upcoming        []ObligationUpcomingGroup `json:"upcoming"`
}

// Obligations returns authorized obligations at an inclusive workspace-local cutoff and
// the amounts due from that cutoff through seven calendar days later.
func (s *Service) Obligations(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, cutoff string) (ObligationsReport, error) {
	ctx = withReadFeatureAccess(ctx)
	report := ObligationsReport{
		SupplierBills: []ObligationBillGroup{},
		CardDebt:      []ObligationCardGroup{},
		Loans:         []ObligationLoanGroup{},
		Upcoming:      []ObligationUpcomingGroup{},
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return report, err
	}
	defer tx.Rollback()
	if err = s.authorize(ctx, tx, actor, workspace, "finance_accounts:read"); err != nil {
		return report, err
	}
	if cutoff == "" {
		cutoff, err = workspaceToday(ctx, tx, workspace)
		if err != nil {
			return report, err
		}
	}
	if !validReceivableDate(cutoff) {
		return report, ErrInvalidInput
	}
	cutoffDate, err := time.Parse("2006-01-02", cutoff)
	if err != nil {
		return report, ErrInvalidInput
	}
	through := cutoffDate.AddDate(0, 0, 7).Format("2006-01-02")
	report.Cutoff, report.UpcomingThrough = cutoff, through
	position, err := s.reportInTx(ctx, tx, actor, workspace, cutoff)
	switch {
	case errors.Is(err, identity.ErrForbidden):
		report.Status = "restricted"
		return report, nil
	case errors.Is(err, ErrPositionUnresolved), errors.Is(err, ErrConflict):
		report.Status = "unresolved"
		return report, nil
	case err != nil:
		return report, err
	}
	report.Status = "available"
	upcomingByCurrency := map[string]*ObligationUpcomingGroup{}
	addUpcoming := func(code string, decimals int, item ObligationUpcoming) error {
		group := upcomingByCurrency[code]
		if group == nil {
			group = &ObligationUpcomingGroup{Currency: code, Decimals: decimals, Items: []ObligationUpcoming{}}
			upcomingByCurrency[code] = group
		}
		var e error
		group.ScheduledMinor, e = positionAdd(group.ScheduledMinor, item.ScheduledMinor)
		if e != nil {
			return e
		}
		group.Items = append(group.Items, item)
		return nil
	}
	for _, group := range position.Currencies {
		if len(group.Payables.Sources) > 0 {
			bills := ObligationBillGroup{Currency: group.Currency, Decimals: group.Decimals, AmountMinor: group.Payables.AmountMinor, Items: []ObligationBill{}}
			for _, source := range group.Payables.Sources {
				if source.AmountMinor <= 0 {
					continue
				}
				id, e := strconv.ParseInt(source.ID, 10, 64)
				if e != nil {
					return ObligationsReport{}, ErrPositionUnresolved
				}
				var dueOn string
				if e = tx.QueryRowContext(ctx, `SELECT v.due_on FROM finance_payables p JOIN finance_payable_revisions v ON v.workspace_id=p.workspace_id AND v.payable_id=p.id AND v.revision=(SELECT x.revision FROM finance_payable_revisions x WHERE x.workspace_id=p.workspace_id AND x.payable_id=p.id AND (x.revision=1 OR x.correction_on<=$3) ORDER BY CASE WHEN x.revision=1 THEN '' ELSE x.correction_on END DESC,x.revision DESC LIMIT 1) WHERE p.workspace_id=$1 AND p.id=$2`, workspace, id, cutoff).Scan(&dueOn); e != nil {
					return ObligationsReport{}, e
				}
				status := "open"
				if dueOn < cutoff {
					status = "overdue"
				}
				later, settledOn, settled, e := payableLaterPayments(ctx, tx, workspace, id, cutoff, source.AmountMinor)
				if e != nil {
					return ObligationsReport{}, e
				}
				bills.Items = append(bills.Items, ObligationBill{ID: source.ID, SupplierName: source.Name, DocumentNumber: source.DocumentNumber, EffectiveOn: source.Date, DueOn: dueOn, AmountMinor: source.AmountMinor, Status: status, SettledAfterCutoff: settled, SettledOn: settledOn, LaterPayments: later})
				if dueOn >= cutoff && dueOn <= through {
					if e = addUpcoming(group.Currency, group.Decimals, ObligationUpcoming{Kind: "supplier_bill", SourceID: source.ID, Name: source.Name, DocumentNumber: source.DocumentNumber, DueOn: dueOn, ScheduledMinor: source.AmountMinor, PrincipalMinor: source.AmountMinor}); e != nil {
						return ObligationsReport{}, e
					}
				}
			}
			if len(bills.Items) > 0 {
				report.SupplierBills = append(report.SupplierBills, bills)
			}
		}
		if len(group.Cards.Sources) > 0 {
			cards := ObligationCardGroup{Currency: group.Currency, Decimals: group.Decimals, Items: []ObligationCard{}}
			var cardTotal int64
			for _, source := range group.Cards.Sources {
				if source.AmountMinor <= 0 {
					continue
				}
				id, e := strconv.ParseInt(source.ID, 10, 64)
				if e != nil {
					return ObligationsReport{}, ErrPositionUnresolved
				}
				if cardTotal, e = positionAdd(cardTotal, source.AmountMinor); e != nil {
					return ObligationsReport{}, ErrPositionUnresolved
				}
				later, e := cardLaterPayments(ctx, tx, workspace, id, cutoff)
				if e != nil {
					return ObligationsReport{}, e
				}
				cards.Items = append(cards.Items, ObligationCard{ID: source.ID, Name: source.Name, EffectiveOn: source.Date, AmountMinor: source.AmountMinor, Status: "outstanding", LaterPayments: later})
				var dueOn, reference string
				var minimum int64
				e = tx.QueryRowContext(ctx, `SELECT due_on,COALESCE(minimum_payment_minor,0),reference FROM finance_card_statements WHERE workspace_id=$1 AND card_id=$2 AND statement_on<=$3 ORDER BY statement_on DESC,id DESC LIMIT 1`, workspace, id, cutoff).Scan(&dueOn, &minimum, &reference)
				if e != nil && !errors.Is(e, sql.ErrNoRows) {
					return ObligationsReport{}, e
				}
				if e == nil && minimum > 0 && dueOn >= cutoff && dueOn <= through {
					if e = addUpcoming(group.Currency, group.Decimals, ObligationUpcoming{Kind: "card_statement", SourceID: source.ID, Name: source.Name, Reference: reference, DueOn: dueOn, ScheduledMinor: minimum, PrincipalMinor: source.AmountMinor}); e != nil {
						return ObligationsReport{}, e
					}
				}
			}
			cards.AmountMinor = cardTotal
			if len(cards.Items) > 0 {
				report.CardDebt = append(report.CardDebt, cards)
			}
		}
		if len(group.Debts.Sources) > 0 {
			loans := ObligationLoanGroup{Currency: group.Currency, Decimals: group.Decimals, Items: []ObligationLoan{}}
			var loanTotal int64
			for _, source := range group.Debts.Sources {
				if source.Direction != "owe" || source.AmountMinor >= 0 {
					continue
				}
				if source.AmountMinor == math.MinInt64 {
					return ObligationsReport{}, ErrPositionUnresolved
				}
				outstanding := -source.AmountMinor
				id, e := strconv.ParseInt(source.ID, 10, 64)
				if e != nil {
					return ObligationsReport{}, ErrPositionUnresolved
				}
				if loanTotal, e = positionAdd(loanTotal, outstanding); e != nil {
					return ObligationsReport{}, ErrPositionUnresolved
				}
				later, e := debtLaterPayments(ctx, tx, workspace, id, cutoff)
				if e != nil {
					return ObligationsReport{}, e
				}
				loans.Items = append(loans.Items, ObligationLoan{ID: source.ID, Counterparty: source.Name, EffectiveOn: source.Date, AmountMinor: outstanding, Status: "outstanding", LaterPayments: later})
				// DCS-482 installment save records an audit row but no effective date or correction date.
				// Historical cutoffs therefore use the current explicit installment schedule.
				rows, e := tx.QueryContext(ctx, `SELECT id,due_on,principal_minor FROM finance_debt_installments WHERE workspace_id=$1 AND debt_id=$2 AND due_on>=$3 AND due_on<=$4 ORDER BY due_on,id`, workspace, id, cutoff, through)
				if e != nil {
					return ObligationsReport{}, e
				}
				type installment struct {
					id, principal int64
					dueOn         string
				}
				var installments []installment
				for rows.Next() {
					var item installment
					if e = rows.Scan(&item.id, &item.dueOn, &item.principal); e != nil {
						rows.Close()
						return ObligationsReport{}, e
					}
					installments = append(installments, item)
				}
				if e = rows.Err(); e != nil {
					rows.Close()
					return ObligationsReport{}, e
				}
				if e = rows.Close(); e != nil {
					return ObligationsReport{}, e
				}
				for _, item := range installments {
					paid, e := activeInstallmentPaid(ctx, tx, workspace, item.id, cutoff, 0)
					if e != nil {
						return ObligationsReport{}, e
					}
					scheduled := item.principal - paid
					if scheduled <= 0 {
						continue
					}
					if e = addUpcoming(group.Currency, group.Decimals, ObligationUpcoming{Kind: "debt_installment", SourceID: source.ID, InstallmentID: strconv.FormatInt(item.id, 10), Name: source.Name, DueOn: item.dueOn, ScheduledMinor: scheduled, PrincipalMinor: outstanding}); e != nil {
						return ObligationsReport{}, e
					}
				}
			}
			loans.AmountMinor = loanTotal
			if len(loans.Items) > 0 {
				report.Loans = append(report.Loans, loans)
			}
		}
	}
	currencies := make([]string, 0, len(upcomingByCurrency))
	for code, group := range upcomingByCurrency {
		currencies = append(currencies, code)
		sort.Slice(group.Items, func(i, j int) bool {
			if group.Items[i].DueOn != group.Items[j].DueOn {
				return group.Items[i].DueOn < group.Items[j].DueOn
			}
			if group.Items[i].Kind != group.Items[j].Kind {
				return group.Items[i].Kind < group.Items[j].Kind
			}
			if group.Items[i].SourceID != group.Items[j].SourceID {
				return group.Items[i].SourceID < group.Items[j].SourceID
			}
			return group.Items[i].InstallmentID < group.Items[j].InstallmentID
		})
	}
	sort.Strings(currencies)
	for _, code := range currencies {
		report.Upcoming = append(report.Upcoming, *upcomingByCurrency[code])
	}
	return report, tx.Commit()
}

func payableLaterPayments(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, payableID int64, cutoff string, cutoffAmount int64) ([]ObligationLaterPayment, string, bool, error) {
	rows, err := tx.QueryContext(ctx, `SELECT effective_on,kind,delta FROM (
		SELECT effective_on,'payment' AS kind,CASE WHEN correction_of IS NULL THEN amount_minor ELSE -amount_minor END AS delta,id FROM finance_payable_payments WHERE workspace_id=$1 AND payable_id=$2 AND effective_on>$3
		UNION ALL
		SELECT effective_on,'credit',CASE WHEN correction_of IS NULL THEN amount_minor ELSE -amount_minor END,id FROM finance_payable_credits WHERE workspace_id=$1 AND payable_id=$2 AND status='applied' AND effective_on>$3
		UNION ALL
		SELECT effective_on,'card_purchase',CASE WHEN correction_of IS NULL THEN amount_minor ELSE -amount_minor END,id FROM finance_card_payable_purchases WHERE workspace_id=$1 AND payable_id=$2 AND effective_on>$3
	) events ORDER BY effective_on,kind,id`, workspace, payableID, cutoff)
	if err != nil {
		return nil, "", false, err
	}
	defer rows.Close()
	later := []ObligationLaterPayment{}
	remaining := cutoffAmount
	settledOn := ""
	for rows.Next() {
		var date, kind string
		var delta int64
		if err := rows.Scan(&date, &kind, &delta); err != nil {
			return nil, "", false, err
		}
		if delta == 0 {
			continue
		}
		if delta > 0 {
			later = append(later, ObligationLaterPayment{EffectiveOn: date, AmountMinor: delta, Kind: kind})
		}
		if delta == math.MinInt64 {
			return nil, "", false, ErrPositionUnresolved
		}
		remaining, err = positionAdd(remaining, -delta)
		if err != nil {
			return nil, "", false, ErrPositionUnresolved
		}
		if remaining == 0 && settledOn == "" {
			settledOn = date
		}
	}
	if err := rows.Err(); err != nil {
		return nil, "", false, err
	}
	return later, settledOn, remaining == 0 && settledOn != "", nil
}

func cardLaterPayments(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, cardID int64, cutoff string) ([]ObligationLaterPayment, error) {
	rows, err := tx.QueryContext(ctx, `SELECT effective_on,amount_minor FROM finance_card_payments WHERE workspace_id=$1 AND card_id=$2 AND effective_on>$3 ORDER BY effective_on,id`, workspace, cardID, cutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	later := []ObligationLaterPayment{}
	for rows.Next() {
		var date string
		var amount int64
		if err := rows.Scan(&date, &amount); err != nil {
			return nil, err
		}
		later = append(later, ObligationLaterPayment{EffectiveOn: date, AmountMinor: amount, Kind: "card_payment"})
	}
	return later, rows.Err()
}

func debtLaterPayments(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, debtID int64, cutoff string) ([]ObligationLaterPayment, error) {
	rows, err := tx.QueryContext(ctx, `SELECT r.effective_on,r.amount_minor FROM finance_debt_repayments r WHERE r.workspace_id=$1 AND r.debt_id=$2 AND r.effective_on>$3 AND NOT EXISTS (SELECT 1 FROM finance_debt_repayment_reversals x WHERE x.workspace_id=r.workspace_id AND x.repayment_id=r.id) ORDER BY r.effective_on,r.id`, workspace, debtID, cutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	later := []ObligationLaterPayment{}
	for rows.Next() {
		var date string
		var amount int64
		if err := rows.Scan(&date, &amount); err != nil {
			return nil, err
		}
		later = append(later, ObligationLaterPayment{EffectiveOn: date, AmountMinor: amount, Kind: "principal_repayment"})
	}
	return later, rows.Err()
}
