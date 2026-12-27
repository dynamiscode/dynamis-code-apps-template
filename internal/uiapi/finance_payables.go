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

type payableService interface {
	ListPayables(context.Context, identity.Principal, identity.WorkspaceID) ([]finance.Payable, error)
	GetPayable(context.Context, identity.Principal, identity.WorkspaceID, int64) (finance.Payable, []finance.PayablePayment, error)
	PayableHistory(context.Context, identity.Principal, identity.WorkspaceID, int64) ([]finance.PayableRevision, error)
	PayableCredits(context.Context, identity.Principal, identity.WorkspaceID, int64) ([]finance.PayableCredit, error)
	CardPurchaseCredits(context.Context, identity.Principal, identity.WorkspaceID, int64) ([]finance.CardPurchaseCredit, error)
	CreditPayable(context.Context, identity.Principal, identity.WorkspaceID, int64, finance.PayableCreditInput) (finance.Payable, error)
	CorrectPayableCredit(context.Context, identity.Principal, identity.WorkspaceID, int64, int64, finance.PayableCreditCorrection) (finance.Payable, error)
	CanCorrectReceivable(context.Context, identity.Principal, identity.WorkspaceID) (bool, error)
	CreatePayable(context.Context, identity.Principal, identity.WorkspaceID, finance.PayableInput) (finance.Payable, error)
	PayPayable(context.Context, identity.Principal, identity.WorkspaceID, finance.PayablePaymentInput) (finance.Payable, error)
	CorrectPayablePayment(context.Context, identity.Principal, identity.WorkspaceID, int64, int64, finance.PayablePaymentCorrection) (finance.Payable, error)
	CorrectPayable(context.Context, identity.Principal, identity.WorkspaceID, int64, finance.PayableCorrection) (finance.Payable, error)
	ResolvePayableCorrectionDate(context.Context, identity.Principal, identity.WorkspaceID, int64, int64, string, string, string) error
}

func WithPayables(s payableService) Option { return func(h *Handler) { h.payables = s } }

type payableView struct {
	ID               string `json:"id"`
	SupplierID       string `json:"supplierId"`
	CategoryID       string `json:"categoryId"`
	Amount           string `json:"amount"`
	Outstanding      string `json:"outstanding"`
	OutstandingMinor string `json:"outstandingMinor"`
	Currency         string `json:"currency"`
	EffectiveOn      string `json:"effectiveOn"`
	DueOn            string `json:"dueOn"`
	DocumentNumber   string `json:"documentNumber"`
	Classification   string `json:"classification"`
	Status           string `json:"status"`
	Revision         int64  `json:"revision"`
}

func payableJSON(p finance.Payable, locale string) payableView {
	return payableView{strconv.FormatInt(p.ID, 10), p.SupplierID.String(), p.CategoryID.String(), strings.TrimPrefix(transactions.FormatAmount(p.AmountMinor, p.Currency, locale), p.Currency+" "), strings.TrimPrefix(transactions.FormatAmount(p.OutstandingMinor, p.Currency, locale), p.Currency+" "), strconv.FormatInt(p.OutstandingMinor, 10), p.Currency, p.EffectiveOn, p.DueOn, p.DocumentNumber, p.Classification, p.Status, p.Revision}
}
func payableID(raw string) (int64, error) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, identity.ErrNotFound
	}
	return id, nil
}
func (h *Handler) payablesList(w http.ResponseWriter, r *http.Request) {
	workspace, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	actor, readErr := h.identity.Authorize(r.Context(), session.UserID, workspace, "payables:read")
	_, createErr := h.identity.Authorize(r.Context(), session.UserID, workspace, "payables:create")
	if readErr != nil {
		h.financeError(w, r, identity.ErrForbidden)
		return
	}
	items, err := h.payables.ListPayables(r.Context(), actor, workspace)
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	locale := txnLocale(h, r, session, workspace)
	views := make([]payableView, 0, len(items))
	for _, p := range items {
		views = append(views, payableJSON(p, locale))
	}
	writeJSON(w, 200, map[string]any{"payables": views, "canCreate": createErr == nil, "locale": locale})
}
func (h *Handler) payableDetail(w http.ResponseWriter, r *http.Request) {
	workspace, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	session, actor, ok := h.txnActor(w, r, workspace, "payables:read")
	if !ok {
		return
	}
	id, err := payableID(r.PathValue("payableId"))
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	p, payments, err := h.payables.GetPayable(r.Context(), actor, workspace, id)
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	revisions, err := h.payables.PayableHistory(r.Context(), actor, workspace, id)
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	credits, err := h.payables.PayableCredits(r.Context(), actor, workspace, id)
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	locale := txnLocale(h, r, session, workspace)
	type revisionView struct {
		finance.PayableRevision
		Amount string `json:"amount"`
	}
	revisionHistory := make([]revisionView, 0, len(revisions))
	for _, revision := range revisions {
		revisionHistory = append(revisionHistory, revisionView{revision, transactions.FormatAmount(revision.AmountMinor, revision.Currency, locale)})
	}
	type creditView struct {
		ID               string `json:"id"`
		Reference        string `json:"reference"`
		Amount           string `json:"amount"`
		Currency         string `json:"currency"`
		EffectiveOn      string `json:"effectiveOn"`
		Status           string `json:"status"`
		CreatedAt        string `json:"createdAt"`
		Corrected        bool   `json:"corrected"`
		CorrectionOn     string `json:"correctionOn,omitempty"`
		CorrectionReason string `json:"correctionReason,omitempty"`
	}
	creditHistory := make([]creditView, 0, len(credits))
	for _, v := range credits {
		creditHistory = append(creditHistory, creditView{strconv.FormatInt(v.ID, 10), v.Reference, strings.TrimPrefix(transactions.FormatAmount(v.AmountMinor, v.Currency, locale), v.Currency+" "), v.Currency, v.EffectiveOn, v.Status, v.CreatedAt, v.Corrected, v.CorrectionOn, v.CorrectionReason})
	}
	type paymentView struct {
		ID            string `json:"id"`
		AccountID     string `json:"accountId"`
		TransactionID string `json:"transactionId,omitempty"`
		MovementID    string `json:"movementId,omitempty"`
		Amount        string `json:"amount"`
		EffectiveOn   string `json:"effectiveOn"`
		AccountName   string `json:"accountName"`
		CorrectionOn  string `json:"correctionOn,omitempty"`
		ReversalID    string `json:"reversalId,omitempty"`
		Corrected     bool   `json:"corrected"`
		Reason        string `json:"reason"`
		CreatedAt     string `json:"createdAt"`
	}
	history := make([]paymentView, 0, len(payments))
	for _, v := range payments {
		view := paymentView{ID: strconv.FormatInt(v.ID, 10), AccountID: v.AccountID.String(), AccountName: v.AccountName, CorrectionOn: v.CorrectionOn, Amount: strings.TrimPrefix(transactions.FormatAmount(v.AmountMinor, p.Currency, locale), p.Currency+" "), EffectiveOn: v.EffectiveOn, Corrected: v.Corrected, Reason: v.Reason, CreatedAt: v.CreatedAt}
		if v.TransactionID != 0 {
			view.TransactionID = v.TransactionID.String()
		}
		if v.ReversalID != 0 {
			view.ReversalID = v.ReversalID.String()
		}
		if v.MovementID != 0 {
			view.MovementID = v.MovementID.String()
		}
		history = append(history, view)
	}
	_, payErr := h.identity.Authorize(r.Context(), session.UserID, workspace, "payables:create")
	_, accountErr := h.identity.Authorize(r.Context(), session.UserID, workspace, "finance_accounts:update")
	_, correctionErr := h.identity.Authorize(r.Context(), session.UserID, workspace, "payables:update")
	_, inventoryReadErr := h.identity.Authorize(r.Context(), session.UserID, workspace, "inventory:read")
	_, catalogReadErr := h.identity.Authorize(r.Context(), session.UserID, workspace, "catalog_entries:read")
	inventoryAuthorized := inventoryReadErr == nil && catalogReadErr == nil
	canCorrect, err := h.payables.CanCorrectReceivable(r.Context(), actor, workspace)
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	cardPurchases := []cardPayablePurchaseView{}
	cardCredits := []cardPurchaseCreditView{}
	_, cardReadErr := h.identity.Authorize(r.Context(), session.UserID, workspace, "finance_accounts:read")
	cardService, hasCardService := h.payables.(cardPayableService)
	if hasCardService && cardReadErr == nil {
		items, listErr := cardService.ListPayableCardPurchases(r.Context(), actor, workspace, id)
		if listErr != nil {
			h.financeError(w, r, listErr)
			return
		}
		for _, item := range items {
			cardPurchases = append(cardPurchases, cardPayablePurchaseJSON(item, locale))
		}
	}
	if cardReadErr == nil {
		items, listErr := h.payables.CardPurchaseCredits(r.Context(), actor, workspace, id)
		if listErr != nil {
			h.financeError(w, r, listErr)
			return
		}
		for _, item := range items {
			cardCredits = append(cardCredits, cardPurchaseCreditJSON(item, locale))
		}
	}
	writeJSON(w, 200, map[string]any{"payable": payableJSON(p, locale), "payments": history, "credits": creditHistory, "cardPurchases": cardPurchases, "cardCredits": cardCredits, "revisions": revisionHistory, "inventoryPurchase": p.InventoryPurchase && inventoryAuthorized, "canPay": payErr == nil && accountErr == nil, "canCardPurchase": hasCardService && cardReadErr == nil && payErr == nil && accountErr == nil, "canCredit": payErr == nil && (!p.InventoryPurchase || inventoryAuthorized), "canCorrect": canCorrect && correctionErr == nil, "locale": locale})
}

type payableRequest struct {
	Reference                   string `json:"reference"`
	Attested                    bool   `json:"attested"`
	SupplierID                  string `json:"supplierId"`
	AccountID                   string `json:"accountId"`
	Amount                      string `json:"amount"`
	Currency                    string `json:"currency"`
	EffectiveOn                 string `json:"effectiveOn"`
	CorrectionOn                string `json:"correctionOn"`
	DueOn                       string `json:"dueOn"`
	Reason                      string `json:"reason"`
	CategoryID                  string `json:"categoryId"`
	DocumentNumber              string `json:"documentNumber"`
	Classification              string `json:"classification"`
	MethodID                    string `json:"methodId"`
	OperationKey                string `json:"operationKey"`
	ExpectedOutstandingMinor    string `json:"expectedOutstandingMinor"`
	ExpectedAccountBalanceMinor string `json:"expectedAccountBalanceMinor"`
	ExpectedAccountRevision     string `json:"expectedAccountRevision"`
	Revision                    int64  `json:"revision"`
	Cancel                      bool   `json:"cancel"`
}

func (h *Handler) createPayable(w http.ResponseWriter, r *http.Request) {
	session, actor, workspace, ok := h.txnMutationActor(w, r, "payables:create")
	if !ok {
		return
	}
	var b payableRequest
	if !decodeTxnBody(w, r, &b) {
		return
	}
	supplier, err := finance.ParseSupplierID(b.SupplierID)
	if err != nil {
		h.financeError(w, r, finance.ErrInvalidInput)
		return
	}
	p, err := h.payables.CreatePayable(r.Context(), actor, workspace, finance.PayableInput{SupplierID: supplier, Amount: b.Amount, Currency: b.Currency, Locale: txnLocale(h, r, session, workspace), EffectiveOn: b.EffectiveOn, DueOn: b.DueOn, Reason: b.Reason, CategoryID: b.CategoryID, Classification: b.Classification, DocumentNumber: b.DocumentNumber, OperationKey: b.OperationKey})
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	writeJSON(w, 201, map[string]any{"id": strconv.FormatInt(p.ID, 10)})
}
func (h *Handler) payPayable(w http.ResponseWriter, r *http.Request) {
	session, actor, workspace, ok := h.txnMutationActor(w, r, "payables:create")
	if !ok {
		return
	}
	id, err := payableID(r.PathValue("payableId"))
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	var b payableRequest
	if !decodeTxnBody(w, r, &b) {
		return
	}
	account, err := finance.ParseAccountID(b.AccountID)
	if err != nil {
		h.financeError(w, r, finance.ErrInvalidInput)
		return
	}
	p, err := h.payables.PayPayable(r.Context(), actor, workspace, finance.PayablePaymentInput{PayableID: id, AccountID: account, Amount: b.Amount, Currency: b.Currency, Locale: txnLocale(h, r, session, workspace), EffectiveOn: b.EffectiveOn, CategoryID: b.CategoryID, MethodID: b.MethodID, Reason: b.Reason, OperationKey: b.OperationKey, ExpectedOutstandingMinor: b.ExpectedOutstandingMinor, ExpectedAccountBalanceMinor: b.ExpectedAccountBalanceMinor, ExpectedAccountRevision: b.ExpectedAccountRevision})
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	writeJSON(w, 201, map[string]any{"id": strconv.FormatInt(p.ID, 10)})
}
func (h *Handler) creditPayable(w http.ResponseWriter, r *http.Request) {
	session, actor, workspace, ok := h.txnMutationActor(w, r, "payables:create")
	if !ok {
		return
	}
	id, err := payableID(r.PathValue("payableId"))
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	var b payableRequest
	if !decodeTxnBody(w, r, &b) {
		return
	}
	locale := txnLocale(h, r, session, workspace)
	p, err := h.payables.CreditPayable(r.Context(), actor, workspace, id, finance.PayableCreditInput{Reference: b.Reference, Amount: b.Amount, Currency: b.Currency, Locale: locale, EffectiveOn: b.EffectiveOn, Reason: b.Reason, Attested: b.Attested, OperationKey: b.OperationKey, ExpectedOutstandingMinor: b.ExpectedOutstandingMinor, ExpectedRevision: b.Revision})
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	writeJSON(w, 201, payableJSON(p, locale))
}

func (h *Handler) correctPayableCredit(w http.ResponseWriter, r *http.Request) {
	_, actor, workspace, ok := h.txnMutationActor(w, r, "payables:update")
	if !ok {
		return
	}
	id, err := payableID(r.PathValue("payableId"))
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	creditID, err := payableID(r.PathValue("creditId"))
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	var b payableRequest
	if !decodeTxnBody(w, r, &b) {
		return
	}
	p, err := h.payables.CorrectPayableCredit(r.Context(), actor, workspace, id, creditID, finance.PayableCreditCorrection{EffectiveOn: b.EffectiveOn, Reason: b.Reason, OperationKey: b.OperationKey, ExpectedOutstandingMinor: b.ExpectedOutstandingMinor, ExpectedRevision: b.Revision})
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]any{"id": strconv.FormatInt(p.ID, 10)})
}

func (h *Handler) correctPayable(w http.ResponseWriter, r *http.Request) {
	session, actor, workspace, ok := h.txnMutationActor(w, r, "payables:update")
	if !ok {
		return
	}
	id, err := payableID(r.PathValue("payableId"))
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	var b payableRequest
	if !decodeTxnBody(w, r, &b) {
		return
	}
	p, err := h.payables.CorrectPayable(r.Context(), actor, workspace, id, finance.PayableCorrection{Amount: b.Amount, Currency: b.Currency, Locale: txnLocale(h, r, session, workspace), EffectiveOn: b.EffectiveOn, CorrectionOn: b.CorrectionOn, DueOn: b.DueOn, Reason: b.Reason, CategoryID: b.CategoryID, OperationKey: b.OperationKey, Cancel: b.Cancel, ExpectedRevision: b.Revision})
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]any{"id": strconv.FormatInt(p.ID, 10)})
}
func (h *Handler) resolvePayableCorrectionDate(w http.ResponseWriter, r *http.Request) {
	_, actor, workspace, ok := h.txnMutationActor(w, r, "payables:update")
	if !ok {
		return
	}
	id, err := payableID(r.PathValue("payableId"))
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	revision, err := payableID(r.PathValue("revision"))
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	var b payableRequest
	if !decodeTxnBody(w, r, &b) {
		return
	}
	if err = h.payables.ResolvePayableCorrectionDate(r.Context(), actor, workspace, id, revision, b.CorrectionOn, b.Reason, b.OperationKey); err != nil {
		h.financeError(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]any{"id": strconv.FormatInt(id, 10)})
}

func (h *Handler) correctPayablePayment(w http.ResponseWriter, r *http.Request) {
	_, actor, workspace, ok := h.txnMutationActor(w, r, "payables:update")
	if !ok {
		return
	}
	id, err := payableID(r.PathValue("payableId"))
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	payment, err := payableID(r.PathValue("paymentId"))
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	var b payableRequest
	if !decodeTxnBody(w, r, &b) {
		return
	}
	p, err := h.payables.CorrectPayablePayment(r.Context(), actor, workspace, id, payment, finance.PayablePaymentCorrection{EffectiveOn: b.EffectiveOn, Reason: b.Reason, OperationKey: b.OperationKey, ExpectedOutstandingMinor: b.ExpectedOutstandingMinor, ExpectedAccountBalanceMinor: b.ExpectedAccountBalanceMinor, ExpectedAccountRevision: b.ExpectedAccountRevision})
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]any{"id": strconv.FormatInt(p.ID, 10)})
}
