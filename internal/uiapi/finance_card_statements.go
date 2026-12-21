package uiapi

import (
	"net/http"
	"strconv"

	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type financeCardPaymentRequest struct {
	AccountID                   string `json:"accountId"`
	ExpectedAccountBalanceMinor string `json:"expectedAccountBalanceMinor"`
	ExpectedAccountRevision     string `json:"expectedAccountRevision"`
	Amount                      string `json:"amount"`
	Locale                      string `json:"locale"`
	EffectiveOn                 string `json:"effectiveOn"`
	Reference                   string `json:"reference"`
	Reason                      string `json:"reason"`
	OperationKey                string `json:"operationKey"`
	Revision                    int64  `json:"revision"`
}

type financeCardStatementRequest struct {
	StatementOn     string `json:"statementOn"`
	IssuerBalance   string `json:"issuerBalance"`
	AvailableCredit string `json:"availableCredit"`
	AnnualRate      string `json:"annualRate"`
	MinimumPayment  string `json:"minimumPayment"`
	DueOn           string `json:"dueOn"`
	Reference       string `json:"reference"`
	AdjustmentType  string `json:"adjustmentType"`
	CategoryID      string `json:"categoryId"`
	Classification  string `json:"classification"`
	Reason          string `json:"reason"`
	OperationKey    string `json:"operationKey"`
	Locale          string `json:"locale"`
	Revision        int64  `json:"revision"`
}

func (h *Handler) previewFinanceCardPayment(w http.ResponseWriter, r *http.Request) {
	h.financeCardPayment(w, r, true)
}
func (h *Handler) payFinanceCard(w http.ResponseWriter, r *http.Request) {
	h.financeCardPayment(w, r, false)
}

func (h *Handler) financeCardPayment(w http.ResponseWriter, r *http.Request, previewOnly bool) {
	session, actor, workspace, ok := h.txnMutationActor(w, r, "finance_accounts:update")
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("cardId"), 10, 64)
	if err != nil || id <= 0 {
		h.financeError(w, r, identity.ErrNotFound)
		return
	}
	var body financeCardPaymentRequest
	if !decodeTxnBody(w, r, &body) {
		return
	}
	accountID, err := finance.ParseAccountID(body.AccountID)
	if err != nil {
		h.financeError(w, r, finance.ErrInvalidInput)
		return
	}
	locale := txnLocale(h, r, session, workspace)
	input := finance.CardPaymentInput{AccountID: int64(accountID), ExpectedAccountBalanceMinor: body.ExpectedAccountBalanceMinor, ExpectedAccountRevision: body.ExpectedAccountRevision, Amount: body.Amount, Locale: locale, EffectiveOn: body.EffectiveOn, Reference: body.Reference, Reason: body.Reason, OperationKey: body.OperationKey, Revision: body.Revision}
	var result finance.CardPaymentPreview
	if previewOnly {
		result, err = h.financeCards.PreviewCardPayment(r.Context(), actor, workspace, id, input)
	} else {
		result, err = h.financeCards.PayCard(r.Context(), actor, workspace, id, input)
	}
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	format := func(amount int64) string { return transactions.FormatAmount(amount, result.Currency, locale) }
	writeJSON(w, http.StatusOK, map[string]any{"currency": result.Currency, "effectiveOn": result.EffectiveOn, "amount": format(result.Amount), "accountBefore": format(result.AccountBefore), "accountBeforeMinor": strconv.FormatInt(result.AccountBefore, 10), "accountRevision": result.AccountRevision, "accountAfter": format(result.AccountAfter), "cardBefore": format(result.CardBefore), "cardAfter": format(result.CardAfter), "revision": result.Revision})
}

func (h *Handler) previewFinanceCardStatement(w http.ResponseWriter, r *http.Request) {
	h.financeCardStatement(w, r, true)
}
func (h *Handler) confirmFinanceCardStatement(w http.ResponseWriter, r *http.Request) {
	h.financeCardStatement(w, r, false)
}

func (h *Handler) financeCardStatement(w http.ResponseWriter, r *http.Request, previewOnly bool) {
	session, actor, workspace, ok := h.txnMutationActor(w, r, "finance_accounts:update")
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("cardId"), 10, 64)
	if err != nil || id <= 0 {
		h.financeError(w, r, identity.ErrNotFound)
		return
	}
	var body financeCardStatementRequest
	if !decodeTxnBody(w, r, &body) {
		return
	}
	var categoryID transactions.CategoryID
	if body.CategoryID != "" {
		categoryID, err = transactions.ParseCategoryID(body.CategoryID)
		if err != nil {
			h.financeError(w, r, finance.ErrInvalidInput)
			return
		}
	}
	locale := txnLocale(h, r, session, workspace)
	input := finance.CardStatementInput{StatementOn: body.StatementOn, IssuerBalance: body.IssuerBalance, AvailableCredit: body.AvailableCredit, AnnualRate: body.AnnualRate, MinimumPayment: body.MinimumPayment, DueOn: body.DueOn, Reference: body.Reference, AdjustmentType: body.AdjustmentType, CategoryID: int64(categoryID), Classification: body.Classification, Reason: body.Reason, OperationKey: body.OperationKey, Locale: locale, Revision: body.Revision}
	var result finance.CardStatementPreview
	if previewOnly {
		result, err = h.financeCards.PreviewCardStatement(r.Context(), actor, workspace, id, input)
	} else {
		result, err = h.financeCards.ConfirmCardStatement(r.Context(), actor, workspace, id, input)
	}
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	format := func(amount int64) string { return transactions.FormatAmount(amount, result.Currency, locale) }
	minimumPayment := ""
	if result.MinimumPayment != nil {
		minimumPayment = format(*result.MinimumPayment)
	}
	category := ""
	if result.CategoryID != 0 {
		category = transactions.CategoryID(result.CategoryID).String()
	}
	writeJSON(w, http.StatusOK, map[string]any{"currency": result.Currency, "statementOn": result.StatementOn, "calculatedBalance": format(result.CalculatedBalance), "issuerBalance": format(result.IssuerBalance), "difference": format(result.Difference), "mismatch": result.Difference != 0, "availableCredit": format(result.AvailableCredit), "annualRate": result.AnnualRate, "minimumPayment": minimumPayment, "dueOn": result.DueOn, "reference": result.Reference, "adjustmentType": result.AdjustmentType, "categoryId": category, "classification": result.Classification, "reason": result.Reason, "revision": result.Revision})
}
