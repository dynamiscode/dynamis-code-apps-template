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

type cardPurchaseCreditService interface {
	PreviewCardPurchaseCredit(context.Context, identity.Principal, identity.WorkspaceID, int64, int64, finance.CardPurchaseCreditInput) (finance.CardPurchaseCreditPreview, error)
	CreditCardPurchase(context.Context, identity.Principal, identity.WorkspaceID, int64, int64, finance.CardPurchaseCreditInput) (finance.CardPurchaseCredit, error)
}

type cardPurchaseCreditRequest struct {
	Amount                  string `json:"amount"`
	EffectiveOn             string `json:"effectiveOn"`
	Reference               string `json:"reference"`
	Reason                  string `json:"reason"`
	OperationKey            string `json:"operationKey"`
	ExpectedCreditableMinor string `json:"expectedCreditableMinor"`
	ExpectedCardRevision    int64  `json:"expectedCardRevision"`
}

type cardPurchaseCreditView struct {
	ID          string `json:"id"`
	CardID      string `json:"cardId"`
	PurchaseID  string `json:"purchaseId"`
	PayableID   string `json:"payableId"`
	SupplierID  string `json:"supplierId"`
	Amount      string `json:"amount"`
	AmountMinor string `json:"amountMinor"`
	Currency    string `json:"currency"`
	EffectiveOn string `json:"effectiveOn"`
	Reference   string `json:"reference"`
	Reason      string `json:"reason"`
	Status      string `json:"status"`
	CreatedAt   string `json:"createdAt"`
}

func cardPurchaseCreditJSON(credit finance.CardPurchaseCredit, locale string) cardPurchaseCreditView {
	return cardPurchaseCreditView{
		ID:          strconv.FormatInt(credit.ID, 10),
		CardID:      strconv.FormatInt(credit.CardID, 10),
		PurchaseID:  strconv.FormatInt(credit.PurchaseID, 10),
		PayableID:   strconv.FormatInt(credit.PayableID, 10),
		SupplierID:  strconv.FormatInt(credit.SupplierID, 10),
		Amount:      strings.TrimPrefix(transactions.FormatAmount(credit.AmountMinor, credit.Currency, locale), credit.Currency+" "),
		AmountMinor: strconv.FormatInt(credit.AmountMinor, 10),
		Currency:    credit.Currency,
		EffectiveOn: credit.EffectiveOn,
		Reference:   credit.Reference,
		Reason:      credit.Reason,
		Status:      credit.Status,
		CreatedAt:   credit.CreatedAt,
	}
}

type cardPurchaseCreditPreviewView struct {
	Amount                string `json:"amount"`
	AmountMinor           string `json:"amountMinor"`
	Currency              string `json:"currency"`
	EffectiveOn           string `json:"effectiveOn"`
	Reference             string `json:"reference"`
	Reason                string `json:"reason"`
	Status                string `json:"status"`
	CreditableBefore      string `json:"creditableBefore"`
	CreditableBeforeMinor string `json:"creditableBeforeMinor"`
	CreditableAfter       string `json:"creditableAfter"`
	CreditableAfterMinor  string `json:"creditableAfterMinor"`
	CardBefore            string `json:"cardBefore"`
	CardBeforeMinor       string `json:"cardBeforeMinor"`
	CardAfter             string `json:"cardAfter"`
	CardAfterMinor        string `json:"cardAfterMinor"`
	ExpenseReduction      string `json:"expenseReduction"`
	ExpenseReductionMinor string `json:"expenseReductionMinor"`
}

func cardPurchaseCreditPreviewJSON(preview finance.CardPurchaseCreditPreview, locale string) cardPurchaseCreditPreviewView {
	format := func(amount int64) string {
		return strings.TrimPrefix(transactions.FormatAmount(amount, preview.Currency, locale), preview.Currency+" ")
	}
	return cardPurchaseCreditPreviewView{
		Amount:                format(preview.AmountMinor),
		AmountMinor:           strconv.FormatInt(preview.AmountMinor, 10),
		Currency:              preview.Currency,
		EffectiveOn:           preview.EffectiveOn,
		Reference:             preview.Reference,
		Reason:                preview.Reason,
		Status:                preview.Status,
		CreditableBefore:      format(preview.CreditableBeforeMinor),
		CreditableBeforeMinor: strconv.FormatInt(preview.CreditableBeforeMinor, 10),
		CreditableAfter:       format(preview.CreditableAfterMinor),
		CreditableAfterMinor:  strconv.FormatInt(preview.CreditableAfterMinor, 10),
		CardBefore:            format(preview.CardBeforeMinor),
		CardBeforeMinor:       strconv.FormatInt(preview.CardBeforeMinor, 10),
		CardAfter:             format(preview.CardAfterMinor),
		CardAfterMinor:        strconv.FormatInt(preview.CardAfterMinor, 10),
		ExpenseReduction:      format(preview.ExpenseReductionMinor),
		ExpenseReductionMinor: strconv.FormatInt(preview.ExpenseReductionMinor, 10),
	}
}

func (h *Handler) previewCardPurchaseCredit(w http.ResponseWriter, r *http.Request) {
	session, actor, workspace, ok := h.txnMutationActor(w, r, "payables:create")
	if !ok {
		return
	}
	payableIDValue, err := payableID(r.PathValue("payableId"))
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	purchaseIDValue, err := payableID(r.PathValue("purchaseId"))
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	service, ok := h.payables.(cardPurchaseCreditService)
	if !ok {
		h.financeError(w, r, identity.ErrNotFound)
		return
	}
	var body cardPurchaseCreditRequest
	if !decodeTxnBody(w, r, &body) {
		return
	}
	preview, err := service.PreviewCardPurchaseCredit(r.Context(), actor, workspace, payableIDValue, purchaseIDValue, finance.CardPurchaseCreditInput{Amount: body.Amount, Locale: txnLocale(h, r, session, workspace), EffectiveOn: body.EffectiveOn, Reference: body.Reference, Reason: body.Reason, OperationKey: body.OperationKey, ExpectedCreditableMinor: body.ExpectedCreditableMinor, ExpectedCardRevision: body.ExpectedCardRevision})
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, cardPurchaseCreditPreviewJSON(preview, txnLocale(h, r, session, workspace)))
}

func (h *Handler) creditCardPurchase(w http.ResponseWriter, r *http.Request) {
	session, actor, workspace, ok := h.txnMutationActor(w, r, "payables:create")
	if !ok {
		return
	}
	payableIDValue, err := payableID(r.PathValue("payableId"))
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	purchaseIDValue, err := payableID(r.PathValue("purchaseId"))
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	service, ok := h.payables.(cardPurchaseCreditService)
	if !ok {
		h.financeError(w, r, identity.ErrNotFound)
		return
	}
	var body cardPurchaseCreditRequest
	if !decodeTxnBody(w, r, &body) {
		return
	}
	credit, err := service.CreditCardPurchase(r.Context(), actor, workspace, payableIDValue, purchaseIDValue, finance.CardPurchaseCreditInput{Amount: body.Amount, Locale: txnLocale(h, r, session, workspace), EffectiveOn: body.EffectiveOn, Reference: body.Reference, Reason: body.Reason, OperationKey: body.OperationKey, ExpectedCreditableMinor: body.ExpectedCreditableMinor, ExpectedCardRevision: body.ExpectedCardRevision})
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, cardPurchaseCreditJSON(credit, txnLocale(h, r, session, workspace)))
}
