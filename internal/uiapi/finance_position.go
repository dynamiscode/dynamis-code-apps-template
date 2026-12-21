package uiapi

import (
	"context"
	"errors"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type financePositionService interface {
	Report(context.Context, identity.Principal, identity.WorkspaceID, string) (finance.PositionReport, error)
	Closing(context.Context, identity.Principal, identity.WorkspaceID, finance.AccountID, string, string, string) (finance.ClosingReport, error)
	ClosingAccountChoices(context.Context, identity.Principal, identity.WorkspaceID, bool, int) ([]finance.ClosingAccountChoice, error)
	Comparison(context.Context, identity.Principal, identity.WorkspaceID, string, string, string, string) (finance.ComparisonReport, error)
	Obligations(context.Context, identity.Principal, identity.WorkspaceID, string) (finance.ObligationsReport, error)
}

func WithFinancePosition(service financePositionService) Option {
	return func(h *Handler) {
		h.financePosition = service
		if reports, ok := service.(financeReportService); ok {
			h.financeReports = reports
		}
	}
}

func (h *Handler) financePositionReport(w http.ResponseWriter, r *http.Request) {
	workspace, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	session, actor, ok := h.txnActor(w, r, workspace, "finance_accounts:read")
	if !ok {
		return
	}
	report, err := h.financePosition.Report(r.Context(), actor, workspace, r.URL.Query().Get("asOf"))
	if errors.Is(err, finance.ErrPositionUnresolved) {
		writeProblem(w, http.StatusConflict, "position-unresolved", "Historical position is unavailable until missing correction dates are resolved.", requestID(r))
		return
	}
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	locale := txnLocale(h, r, session, workspace)
	type source struct {
		ID             string `json:"id"`
		Name           string `json:"name"`
		Date           string `json:"date,omitempty"`
		DocumentNumber string `json:"documentNumber,omitempty"`
		Amount         string `json:"amount"`
		Direction      string `json:"direction,omitempty"`
	}
	type row struct {
		Amount  string   `json:"amount"`
		Sources []source `json:"sources"`
	}
	type currency struct {
		Currency     string                        `json:"currency"`
		Decimals     int                           `json:"decimals"`
		Accounts     row                           `json:"accounts"`
		Receivables  row                           `json:"receivables"`
		Payables     row                           `json:"payables"`
		Cards        row                           `json:"cards"`
		Debts        row                           `json:"debts"`
		Expenses     []finance.PositionExpense     `json:"expenses"`
		CardExpenses []finance.PositionCardExpense `json:"cardExpenses"`
	}
	format := func(value finance.PositionRow, code string) row {
		result := row{Amount: transactions.FormatAmount(value.AmountMinor, code, locale), Sources: make([]source, 0, len(value.Sources))}
		for _, item := range value.Sources {
			result.Sources = append(result.Sources, source{ID: item.ID, Name: item.Name, Date: item.Date, DocumentNumber: item.DocumentNumber, Amount: transactions.FormatAmount(item.AmountMinor, code, locale), Direction: item.Direction})
		}
		return result
	}
	currencies := make([]currency, 0, len(report.Currencies))
	for _, item := range report.Currencies {
		expenses := item.Expenses
		if expenses == nil {
			expenses = []finance.PositionExpense{}
		}
		cardExpenses := item.CardExpenses
		if cardExpenses == nil {
			cardExpenses = []finance.PositionCardExpense{}
		}
		currencies = append(currencies, currency{Currency: item.Currency, Decimals: item.Decimals, Accounts: format(item.Accounts, item.Currency), Receivables: format(item.Receivables, item.Currency), Payables: format(item.Payables, item.Currency), Cards: format(item.Cards, item.Currency), Debts: format(item.Debts, item.Currency), Expenses: expenses, CardExpenses: cardExpenses})
	}
	writeJSON(w, http.StatusOK, map[string]any{"asOf": report.AsOf, "currencies": currencies, "locale": locale})
}
