package uiapi

import (
	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"net/http"
)

type financeTransferRequest struct {
	DestinationAccountID            string `json:"destinationAccountId"`
	Amount                          string `json:"amount"`
	EffectiveOn                     string `json:"effectiveOn"`
	Reason                          string `json:"reason"`
	OperationKey                    string `json:"operationKey"`
	ExpectedBalanceMinor            string `json:"expectedBalanceMinor"`
	ExpectedRevision                string `json:"expectedRevision"`
	ExpectedDestinationBalanceMinor string `json:"expectedDestinationBalanceMinor"`
	ExpectedDestinationRevision     string `json:"expectedDestinationRevision"`
}

func (h *Handler) createFinanceTransfer(w http.ResponseWriter, r *http.Request) {
	h.financeTransfer(w, r, false)
}
func (h *Handler) correctFinanceTransfer(w http.ResponseWriter, r *http.Request) {
	h.financeTransfer(w, r, true)
}
func (h *Handler) financeTransfer(w http.ResponseWriter, r *http.Request, correction bool) {
	session, actor, workspace, ok := h.txnMutationActor(w, r, "finance_accounts:update")
	if !ok {
		return
	}
	account, err := finance.ParseAccountID(r.PathValue("accountId"))
	if err != nil {
		h.financeError(w, r, identity.ErrNotFound)
		return
	}
	var body financeTransferRequest
	if !decodeTxnBody(w, r, &body) {
		return
	}
	input := finance.TransferInput{AccountID: account, Amount: body.Amount, Locale: txnLocale(h, r, session, workspace), EffectiveOn: body.EffectiveOn, Reason: body.Reason, OperationKey: body.OperationKey, ExpectedBalanceMinor: body.ExpectedBalanceMinor, ExpectedRevision: body.ExpectedRevision, ExpectedDestinationBalanceMinor: body.ExpectedDestinationBalanceMinor, ExpectedDestinationRevision: body.ExpectedDestinationRevision}
	if correction {
		input.TransferID, err = finance.ParseMovementID(r.PathValue("transferId"))
	} else {
		input.DestinationAccountID, err = finance.ParseAccountID(body.DestinationAccountID)
	}
	if err != nil {
		h.financeError(w, r, finance.ErrInvalidInput)
		return
	}
	result, err := h.financeAccounts.Transfer(r.Context(), actor, workspace, input)
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, result)
}
