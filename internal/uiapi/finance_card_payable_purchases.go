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

type cardPayableService interface {
	PurchasePayableWithCard(context.Context, identity.Principal, identity.WorkspaceID, finance.CardPayablePurchaseInput) (finance.Payable, error)
	CorrectCardPayablePurchase(context.Context, identity.Principal, identity.WorkspaceID, int64, finance.CardPayablePurchaseCorrection) (finance.Payable, error)
	ListPayableCardPurchases(context.Context, identity.Principal, identity.WorkspaceID, int64) ([]finance.CardPayablePurchase, error)
}

type cardPayablePurchaseView struct {
	ID               string `json:"id"`
	CardID           string `json:"cardId"`
	PayableID        string `json:"payableId"`
	Amount           string `json:"amount"`
	AmountMinor      string `json:"amountMinor"`
	CreditableMinor  string `json:"creditableMinor"`
	Creditable       string `json:"creditable"`
	Currency         string `json:"currency"`
	EffectiveOn      string `json:"effectiveOn"`
	Reference        string `json:"reference"`
	Reason           string `json:"reason"`
	CreatedAt        string `json:"createdAt"`
	Corrected        bool   `json:"corrected"`
	HasCredits       bool   `json:"hasCredits"`
	CorrectionOn     string `json:"correctionOn,omitempty"`
	CorrectionReason string `json:"correctionReason,omitempty"`
}

func cardPayablePurchaseJSON(p finance.CardPayablePurchase, locale string) cardPayablePurchaseView {
	return cardPayablePurchaseView{ID: strconv.FormatInt(p.ID, 10), CardID: strconv.FormatInt(p.CardID, 10), PayableID: strconv.FormatInt(p.PayableID, 10), Amount: strings.TrimPrefix(transactions.FormatAmount(p.AmountMinor, p.Currency, locale), p.Currency+" "), AmountMinor: strconv.FormatInt(p.AmountMinor, 10), CreditableMinor: strconv.FormatInt(p.CreditableMinor, 10), Creditable: strings.TrimPrefix(transactions.FormatAmount(p.CreditableMinor, p.Currency, locale), p.Currency+" "), Currency: p.Currency, EffectiveOn: p.EffectiveOn, Reference: p.Reference, Reason: p.Reason, CreatedAt: p.CreatedAt, Corrected: p.Corrected, HasCredits: p.HasCredits, CorrectionOn: p.CorrectionOn, CorrectionReason: p.CorrectionReason}
}

type cardPayableRequest struct {
	CardID                   string `json:"cardId"`
	Amount                   string `json:"amount"`
	Currency                 string `json:"currency"`
	EffectiveOn              string `json:"effectiveOn"`
	Reference                string `json:"reference"`
	Reason                   string `json:"reason"`
	OperationKey             string `json:"operationKey"`
	ExpectedOutstandingMinor string `json:"expectedOutstandingMinor"`
	ExpectedCardRevision     int64  `json:"expectedCardRevision"`
}

func (h *Handler) purchasePayableWithCard(w http.ResponseWriter, r *http.Request) {
	session, actor, workspace, ok := h.txnMutationActor(w, r, "payables:create")
	if !ok {
		return
	}
	service, ok := h.payables.(cardPayableService)
	if !ok {
		h.financeError(w, r, identity.ErrNotFound)
		return
	}
	id, err := payableID(r.PathValue("payableId"))
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	var b cardPayableRequest
	if !decodeTxnBody(w, r, &b) {
		return
	}
	card, err := payableID(b.CardID)
	if err != nil {
		h.financeError(w, r, finance.ErrInvalidInput)
		return
	}
	p, err := service.PurchasePayableWithCard(r.Context(), actor, workspace, finance.CardPayablePurchaseInput{PayableID: id, CardID: card, Amount: b.Amount, Currency: b.Currency, Locale: txnLocale(h, r, session, workspace), EffectiveOn: b.EffectiveOn, Reference: b.Reference, Reason: b.Reason, OperationKey: b.OperationKey, ExpectedOutstandingMinor: b.ExpectedOutstandingMinor, ExpectedCardRevision: b.ExpectedCardRevision})
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": strconv.FormatInt(p.ID, 10)})
}
func (h *Handler) correctCardPayablePurchase(w http.ResponseWriter, r *http.Request) {
	_, actor, workspace, ok := h.txnMutationActor(w, r, "payables:update")
	if !ok {
		return
	}
	service, ok := h.payables.(cardPayableService)
	if !ok {
		h.financeError(w, r, identity.ErrNotFound)
		return
	}
	id, err := payableID(r.PathValue("payableId"))
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	purchase, err := payableID(r.PathValue("purchaseId"))
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	var b cardPayableRequest
	if !decodeTxnBody(w, r, &b) {
		return
	}
	items, err := service.ListPayableCardPurchases(r.Context(), actor, workspace, id)
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	found := false
	for _, item := range items {
		if item.ID == purchase {
			found = true
			break
		}
	}
	if !found {
		h.financeError(w, r, identity.ErrNotFound)
		return
	}
	p, err := service.CorrectCardPayablePurchase(r.Context(), actor, workspace, purchase, finance.CardPayablePurchaseCorrection{EffectiveOn: b.EffectiveOn, Reason: b.Reason, OperationKey: b.OperationKey, ExpectedOutstandingMinor: b.ExpectedOutstandingMinor, ExpectedCardRevision: b.ExpectedCardRevision})
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": strconv.FormatInt(p.ID, 10)})
}
