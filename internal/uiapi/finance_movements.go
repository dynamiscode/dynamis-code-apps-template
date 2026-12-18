package uiapi

import (
	"net/http"

	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type financeMovementRequest struct {
	Direction            string `json:"direction"`
	Amount               string `json:"amount"`
	EffectiveOn          string `json:"effectiveOn"`
	Description          string `json:"description"`
	CategoryID           string `json:"categoryId"`
	ReceiptCategory      string `json:"receiptCategory"`
	Counterparty         string `json:"counterparty"`
	Reference            string `json:"reference"`
	PaymentMethod        string `json:"paymentMethod"`
	OperationKey         string `json:"operationKey"`
	ExpectedBalanceMinor string `json:"expectedBalanceMinor"`
	ExpectedRevision     string `json:"expectedRevision"`
}

type financeCorrectionRequest struct {
	EffectiveOn          string `json:"effectiveOn"`
	Reason               string `json:"reason"`
	OperationKey         string `json:"operationKey"`
	ExpectedBalanceMinor string `json:"expectedBalanceMinor"`
	ExpectedRevision     string `json:"expectedRevision"`
}

func (h *Handler) createFinanceMovement(w http.ResponseWriter, r *http.Request) {
	session, actor, workspace, ok := h.txnMutationActor(w, r, "finance_accounts:update")
	if !ok {
		return
	}
	account, err := finance.ParseAccountID(r.PathValue("accountId"))
	if err != nil {
		h.financeError(w, r, identity.ErrNotFound)
		return
	}
	var body financeMovementRequest
	if !decodeTxnBody(w, r, &body) {
		return
	}
	var category *transactions.CategoryID
	if body.CategoryID != "" {
		value, err := transactions.ParseCategoryID(body.CategoryID)
		if err != nil {
			h.financeError(w, r, finance.ErrInvalidInput)
			return
		}
		category = &value
	}
	result, err := h.financeAccounts.RecordDirect(r.Context(), actor, workspace, finance.DirectInput{AccountID: account, Direction: body.Direction, Amount: body.Amount, Locale: txnLocale(h, r, session, workspace), EffectiveOn: body.EffectiveOn, Description: body.Description, CategoryID: category, ReceiptCategory: body.ReceiptCategory, Counterparty: body.Counterparty, Reference: body.Reference, PaymentMethod: body.PaymentMethod, OperationKey: body.OperationKey, ExpectedBalanceMinor: body.ExpectedBalanceMinor, ExpectedRevision: body.ExpectedRevision})
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}

func (h *Handler) correctFinanceMovement(w http.ResponseWriter, r *http.Request) {
	_, actor, workspace, ok := h.txnMutationActor(w, r, "finance_accounts:update")
	if !ok {
		return
	}
	account, err := finance.ParseAccountID(r.PathValue("accountId"))
	if err != nil {
		h.financeError(w, r, identity.ErrNotFound)
		return
	}
	movement, err := finance.ParseMovementID(r.PathValue("movementId"))
	if err != nil {
		h.financeError(w, r, identity.ErrNotFound)
		return
	}
	var body financeCorrectionRequest
	if !decodeTxnBody(w, r, &body) {
		return
	}
	result, err := h.financeAccounts.CorrectDirect(r.Context(), actor, workspace, finance.CorrectionInput{AccountID: account, MovementID: movement, EffectiveOn: body.EffectiveOn, Reason: body.Reason, OperationKey: body.OperationKey, ExpectedBalanceMinor: body.ExpectedBalanceMinor, ExpectedRevision: body.ExpectedRevision})
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}
