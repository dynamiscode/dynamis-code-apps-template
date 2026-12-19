package uiapi

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type expectedExpenseService interface {
	ListExpectedExpenses(context.Context, identity.Principal, identity.WorkspaceID) ([]finance.ExpectedExpense, error)
	GetExpectedExpense(context.Context, identity.Principal, identity.WorkspaceID, int64) (finance.ExpectedExpense, error)
	CreateExpectedExpense(context.Context, identity.Principal, identity.WorkspaceID, finance.ExpectedExpenseInput) (finance.ExpectedExpense, error)
	ReviewExpectedExpense(context.Context, identity.Principal, identity.WorkspaceID, int64, finance.ExpectedExpenseConversion) (string, error)
	ConvertExpectedExpense(context.Context, identity.Principal, identity.WorkspaceID, int64, finance.ExpectedExpenseConversion) (finance.Payable, error)
}

func WithExpectedExpenses(s expectedExpenseService) Option {
	return func(h *Handler) { h.expectedExpenses = s }
}

type expectedExpenseView struct {
	ID         string  `json:"id"`
	SupplierID string  `json:"supplierId"`
	Concept    string  `json:"concept"`
	Amount     string  `json:"amount"`
	Currency   string  `json:"currency"`
	DueOn      string  `json:"dueOn"`
	PayableID  *string `json:"payableId"`
	Status     string  `json:"status"`
	CreatedAt  string  `json:"createdAt"`
}

func expectedExpenseJSON(e finance.ExpectedExpense, locale string) expectedExpenseView {
	var payableID *string
	if e.PayableID != nil {
		id := strconv.FormatInt(*e.PayableID, 10)
		payableID = &id
	}
	return expectedExpenseView{
		ID: strconv.FormatInt(e.ID, 10), SupplierID: e.SupplierID.String(), Concept: e.Concept,
		Amount:   strings.TrimPrefix(transactions.FormatAmount(e.AmountMinor, e.Currency, locale), e.Currency+" "),
		Currency: e.Currency, DueOn: e.DueOn, PayableID: payableID, Status: e.Status, CreatedAt: e.CreatedAt,
	}
}

func (h *Handler) expectedExpensesList(w http.ResponseWriter, r *http.Request) {
	workspace, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	session, actor, ok := h.txnActor(w, r, workspace, "payables:read")
	if !ok {
		return
	}
	items, err := h.expectedExpenses.ListExpectedExpenses(r.Context(), actor, workspace)
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	_, createErr := h.identity.Authorize(r.Context(), session.UserID, workspace, "payables:create")
	locale := txnLocale(h, r, session, workspace)
	views := make([]expectedExpenseView, 0, len(items))
	for _, item := range items {
		views = append(views, expectedExpenseJSON(item, locale))
	}
	writeJSON(w, http.StatusOK, map[string]any{"expectedExpenses": views, "canCreate": createErr == nil, "locale": locale})
}

func (h *Handler) expectedExpenseDetail(w http.ResponseWriter, r *http.Request) {
	workspace, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	session, actor, ok := h.txnActor(w, r, workspace, "payables:read")
	if !ok {
		return
	}
	id, err := payableID(r.PathValue("expectedExpenseId"))
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	item, err := h.expectedExpenses.GetExpectedExpense(r.Context(), actor, workspace, id)
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	_, createErr := h.identity.Authorize(r.Context(), session.UserID, workspace, "payables:create")
	locale := txnLocale(h, r, session, workspace)
	writeJSON(w, http.StatusOK, map[string]any{"expectedExpense": expectedExpenseJSON(item, locale), "canConvert": createErr == nil && item.PayableID == nil, "locale": locale})
}

type expectedExpenseRequest struct {
	SupplierID     string `json:"supplierId"`
	Concept        string `json:"concept"`
	Amount         string `json:"amount"`
	Currency       string `json:"currency"`
	EffectiveOn    string `json:"effectiveOn"`
	DueOn          string `json:"dueOn"`
	DocumentNumber string `json:"documentNumber"`
	CategoryID     string `json:"categoryId"`
	Classification string `json:"classification"`
	Reason         string `json:"reason"`
	OperationKey   string `json:"operationKey"`
	ReviewOnly     bool   `json:"reviewOnly"`
	ReviewToken    string `json:"reviewToken"`
}

func (h *Handler) createExpectedExpense(w http.ResponseWriter, r *http.Request) {
	session, actor, workspace, ok := h.txnMutationActor(w, r, "payables:create")
	if !ok {
		return
	}
	var b expectedExpenseRequest
	if !decodeTxnBody(w, r, &b) {
		return
	}
	supplier, err := finance.ParseSupplierID(b.SupplierID)
	if err != nil {
		h.financeError(w, r, finance.ErrInvalidInput)
		return
	}
	locale := txnLocale(h, r, session, workspace)
	item, err := h.expectedExpenses.CreateExpectedExpense(r.Context(), actor, workspace, finance.ExpectedExpenseInput{SupplierID: supplier, Concept: b.Concept, Amount: b.Amount, Currency: b.Currency, Locale: locale, DueOn: b.DueOn, OperationKey: b.OperationKey})
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"expectedExpense": expectedExpenseJSON(item, locale)})
}

func (h *Handler) convertExpectedExpense(w http.ResponseWriter, r *http.Request) {
	session, actor, workspace, ok := h.txnMutationActor(w, r, "payables:create")
	if !ok {
		return
	}
	id, err := payableID(r.PathValue("expectedExpenseId"))
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	var b expectedExpenseRequest
	if !decodeTxnBody(w, r, &b) {
		return
	}
	input := finance.ExpectedExpenseConversion{Amount: b.Amount, Currency: b.Currency, Locale: txnLocale(h, r, session, workspace), EffectiveOn: b.EffectiveOn, DueOn: b.DueOn, DocumentNumber: b.DocumentNumber, CategoryID: b.CategoryID, Classification: b.Classification, Reason: b.Reason, OperationKey: b.OperationKey, ReviewToken: b.ReviewToken}
	if b.ReviewOnly {
		token, err := h.expectedExpenses.ReviewExpectedExpense(r.Context(), actor, workspace, id, input)
		if err != nil {
			h.financeError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"reviewToken": token})
		return
	}
	payable, err := h.expectedExpenses.ConvertExpectedExpense(r.Context(), actor, workspace, id, input)
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"payableId": strconv.FormatInt(payable.ID, 10)})
}
