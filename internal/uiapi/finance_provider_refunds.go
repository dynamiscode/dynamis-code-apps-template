package uiapi

import (
	"context"
	"net/http"
	"strconv"

	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type providerRefundService interface {
	ListProviderRefunds(context.Context, identity.Principal, identity.WorkspaceID, int64) ([]finance.ProviderRefund, error)
	RecordProviderRefund(context.Context, identity.Principal, identity.WorkspaceID, finance.ProviderRefundInput) (finance.ProviderRefund, error)
}

func (h *Handler) providerRefunds(w http.ResponseWriter, r *http.Request) {
	workspace, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	session, actor, ok := h.txnActor(w, r, workspace, "finance_accounts:read")
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("collectionId"), 10, 64)
	if err != nil || id <= 0 {
		h.receivableError(w, r, identity.ErrNotFound)
		return
	}
	service, ok := h.receivables.(providerRefundService)
	if !ok {
		h.receivableError(w, r, identity.ErrNotFound)
		return
	}
	refunds, err := service.ListProviderRefunds(r.Context(), actor, workspace, id)
	if err != nil {
		h.receivableError(w, r, err)
		return
	}
	locale := txnLocale(h, r, session, workspace)
	collections, ok := h.receivables.(providerCollectionService)
	if !ok {
		h.receivableError(w, r, identity.ErrNotFound)
		return
	}
	collection, err := collections.GetProviderCollection(r.Context(), actor, workspace, id)
	if err != nil {
		h.receivableError(w, r, err)
		return
	}
	remaining := collection.AmountMinor
	rows := make([]map[string]any, 0, len(refunds))
	for _, refund := range refunds {
		if refund.AmountMinor < 0 || refund.AmountMinor > remaining || refund.Currency != collection.Currency {
			h.receivableError(w, r, finance.ErrConflict)
			return
		}
		remaining -= refund.AmountMinor
		account, movement := "", ""
		if refund.AccountID != nil {
			account = refund.AccountID.String()
		}
		if refund.MovementID != nil {
			movement = refund.MovementID.String()
		}
		rows = append(rows, map[string]any{"id": strconv.FormatInt(refund.ID, 10), "amount": transactions.FormatAmount(refund.AmountMinor, refund.Currency, locale), "currency": refund.Currency, "effectiveOn": refund.EffectiveOn, "reference": refund.Reference, "reason": refund.Reason, "accountId": account, "movementId": movement, "createdAt": refund.CreatedAt})
	}
	writeJSON(w, http.StatusOK, map[string]any{"refunds": rows, "remaining": transactions.FormatAmount(remaining, collection.Currency, locale)})
}

func (h *Handler) validateProviderRefundAmount(w http.ResponseWriter, r *http.Request) {
	session, actor, workspace, ok := h.txnMutationActor(w, r, "finance_accounts:update")
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("collectionId"), 10, 64)
	if err != nil || id <= 0 {
		h.receivableError(w, r, identity.ErrNotFound)
		return
	}
	var b struct {
		Amount string `json:"amount"`
	}
	if !decodeTxnBody(w, r, &b) {
		return
	}
	collections, ok := h.receivables.(providerCollectionService)
	if !ok {
		h.receivableError(w, r, identity.ErrNotFound)
		return
	}
	collection, err := collections.GetProviderCollection(r.Context(), actor, workspace, id)
	if err != nil {
		h.receivableError(w, r, err)
		return
	}
	amount, err := transactions.ParseAmount(b.Amount, collection.Currency, txnLocale(h, r, session, workspace))
	writeJSON(w, http.StatusOK, map[string]any{"valid": err == nil && amount > 0})
}

func (h *Handler) recordProviderRefund(w http.ResponseWriter, r *http.Request) {
	session, actor, workspace, ok := h.txnMutationActor(w, r, "finance_accounts:update")
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("collectionId"), 10, 64)
	if err != nil || id <= 0 {
		h.receivableError(w, r, finance.ErrInvalidInput)
		return
	}
	var b struct {
		AccountID        string `json:"accountId"`
		ExpectedRevision string `json:"expectedRevision"`
		Amount           string `json:"amount"`
		Currency         string `json:"currency"`
		EffectiveOn      string `json:"effectiveOn"`
		Reference        string `json:"reference"`
		Reason           string `json:"reason"`
		OperationKey     string `json:"operationKey"`
	}
	if !decodeTxnBody(w, r, &b) {
		return
	}
	var account finance.AccountID
	if b.AccountID != "" {
		account, err = finance.ParseAccountID(b.AccountID)
		if err != nil {
			h.receivableError(w, r, finance.ErrInvalidInput)
			return
		}
	}
	var revision int64
	if b.ExpectedRevision != "" {
		revision, err = strconv.ParseInt(b.ExpectedRevision, 10, 64)
		if err != nil || revision < 0 {
			h.receivableError(w, r, finance.ErrInvalidInput)
			return
		}
	}
	service, ok := h.receivables.(providerRefundService)
	if !ok {
		h.receivableError(w, r, identity.ErrNotFound)
		return
	}
	result, err := service.RecordProviderRefund(r.Context(), actor, workspace, finance.ProviderRefundInput{CollectionID: id, AccountID: account, ExpectedRevision: revision, Amount: b.Amount, Currency: b.Currency, Locale: txnLocale(h, r, session, workspace), EffectiveOn: b.EffectiveOn, Reference: b.Reference, Reason: b.Reason, OperationKey: b.OperationKey})
	if err != nil {
		h.receivableError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": strconv.FormatInt(result.ID, 10)})
}
