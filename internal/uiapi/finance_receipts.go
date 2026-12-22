package uiapi

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type receiptService interface {
	ListReceipts(context.Context, identity.Principal, identity.WorkspaceID, finance.ReceivableID) ([]finance.Receipt, error)
	RecordReceipt(context.Context, identity.Principal, identity.WorkspaceID, finance.ReceiptInput) (finance.Receipt, error)
	CorrectReceipt(context.Context, identity.Principal, identity.WorkspaceID, finance.ReceiptCorrection) (finance.Receipt, error)
}

type receiptView struct {
	ID            string  `json:"id"`
	AccountID     string  `json:"accountId"`
	TransactionID string  `json:"transactionId,omitempty"`
	MovementID    string  `json:"movementId,omitempty"`
	Amount        string  `json:"amount"`
	AmountMinor   string  `json:"amountMinor"`
	Currency      string  `json:"currency"`
	EffectiveOn   string  `json:"effectiveOn"`
	PaymentMethod string  `json:"paymentMethod"`
	Reference     string  `json:"reference"`
	CorrectionOf  *string `json:"correctionOf"`
	Reason        string  `json:"reason"`
	CreatedAt     string  `json:"createdAt"`
}

func (h *Handler) receiptsContext(w http.ResponseWriter, r *http.Request) {
	workspace, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	session, actor, ok := h.txnActor(w, r, workspace, "finance_accounts:read")
	if !ok {
		return
	}
	id, err := finance.ParseReceivableID(r.PathValue("receivableId"))
	if err != nil {
		h.receivableError(w, r, identity.ErrNotFound)
		return
	}
	service, ok := h.receivables.(receiptService)
	if !ok {
		h.receivableError(w, r, identity.ErrNotFound)
		return
	}
	receivable, _, err := h.receivables.GetReceivable(r.Context(), actor, workspace, id, r.URL.Query().Get("asOf"))
	if err != nil {
		h.receivableError(w, r, err)
		return
	}
	receipts, err := service.ListReceipts(r.Context(), actor, workspace, id)
	if err != nil {
		h.receivableError(w, r, err)
		return
	}
	locale := txnLocale(h, r, session, workspace)
	views := make([]receiptView, 0, len(receipts))
	outstanding := receivable.OutstandingMinor
	for _, v := range receipts {
		var correctionOf *string
		if v.CorrectionOf != nil {
			value := strconv.FormatInt(*v.CorrectionOf, 10)
			correctionOf = &value
		}
		view := receiptView{ID: strconv.FormatInt(v.ID, 10), AccountID: v.AccountID.String(), Amount: transactions.FormatAmount(v.AmountMinor, v.Currency, locale), AmountMinor: strconv.FormatInt(v.AmountMinor, 10), Currency: v.Currency, EffectiveOn: v.EffectiveOn, PaymentMethod: v.PaymentMethod, Reference: v.Reference, CorrectionOf: correctionOf, Reason: v.Reason, CreatedAt: v.CreatedAt}
		if v.TransactionID != 0 {
			view.TransactionID = v.TransactionID.String()
		}
		if v.MovementID != 0 {
			view.MovementID = v.MovementID.String()
		}
		views = append(views, view)
	}
	_, updateErr := h.identity.Authorize(r.Context(), session.UserID, workspace, "finance_accounts:update")
	_, createErr := h.identity.Authorize(r.Context(), session.UserID, workspace, "transactions:create")
	_, readErr := h.identity.Authorize(r.Context(), session.UserID, workspace, "transactions:read")
	_, voidErr := h.identity.Authorize(r.Context(), session.UserID, workspace, "transactions:void")
	_, methodErr := h.identity.Authorize(r.Context(), session.UserID, workspace, "payment_methods:read")
	_, currencyErr := h.identity.Authorize(r.Context(), session.UserID, workspace, "currencies:read")
	result := map[string]any{"receipts": views, "outstandingMinor": nil, "outstanding": nil, "currency": receivable.Currency, "reconciliationRequired": receivable.ReconciliationRequired, "canRecord": !receivable.ReconciliationRequired && updateErr == nil && createErr == nil && readErr == nil && methodErr == nil && currencyErr == nil && receivable.Status != "canceled", "canCorrect": !receivable.ReconciliationRequired && updateErr == nil && voidErr == nil && readErr == nil && (actor.Role == identity.Owner || actor.Role == identity.Admin)}
	if receivable.ReconciliationRequired {
		if r.URL.Query().Get("preview") != "" {
			h.receivableError(w, r, finance.ErrConflict)
			return
		}
	} else {
		result["outstandingMinor"] = strconv.FormatInt(outstanding, 10)
		result["outstanding"] = transactions.FormatAmount(outstanding, receivable.Currency, locale)
	}
	if raw := r.URL.Query().Get("accountId"); raw != "" {
		accountID, err := finance.ParseAccountID(raw)
		if err != nil || h.financeAccounts == nil {
			h.financeError(w, r, finance.ErrInvalidInput)
			return
		}
		account, _, err := h.financeAccounts.Get(r.Context(), actor, workspace, accountID)
		if err != nil {
			h.financeError(w, r, err)
			return
		}
		result["account"] = financeView(account, locale)
	}
	if action := r.URL.Query().Get("preview"); action != "" {
		effectiveOn := r.URL.Query().Get("effectiveOn")
		parsed, err := time.Parse("2006-01-02", effectiveOn)
		if err != nil || parsed.Format("2006-01-02") != effectiveOn || effectiveOn < receivable.IssueOn {
			h.receivableError(w, r, finance.ErrInvalidInput)
			return
		}
		resulting := outstanding
		if action == "record" {
			amount, err := transactions.ParseAmount(r.URL.Query().Get("amount"), receivable.Currency, locale)
			if err != nil || amount <= 0 || amount > outstanding {
				h.receivableError(w, r, finance.ErrInvalidInput)
				return
			}
			if r.URL.Query().Get("effectiveOn") <= receivable.AsOf {
				resulting -= amount
			}
		} else if action == "correct" {
			originalID, err := strconv.ParseInt(r.URL.Query().Get("receiptId"), 10, 64)
			if err != nil || originalID <= 0 {
				h.receivableError(w, r, finance.ErrInvalidInput)
				return
			}
			found := false
			for _, v := range receipts {
				if v.CorrectionOf != nil && *v.CorrectionOf == originalID {
					h.receivableError(w, r, finance.ErrConflict)
					return
				}
				if v.ID == originalID && v.CorrectionOf == nil && v.AccountID.String() == r.URL.Query().Get("accountId") {
					if effectiveOn < v.EffectiveOn {
						h.receivableError(w, r, finance.ErrInvalidInput)
						return
					}
					if effectiveOn <= receivable.AsOf {
						resulting += v.AmountMinor
					}
					found = true
				}
			}
			if !found {
				h.receivableError(w, r, identity.ErrNotFound)
				return
			}
		} else {
			h.receivableError(w, r, finance.ErrInvalidInput)
			return
		}
		result["resultingOutstanding"] = transactions.FormatAmount(resulting, receivable.Currency, locale)
	}
	writeJSON(w, http.StatusOK, result)
}

type receiptRequest struct {
	AccountID                string `json:"accountId"`
	Amount                   string `json:"amount"`
	EffectiveOn              string `json:"effectiveOn"`
	PaymentMethod            string `json:"paymentMethod"`
	Reference                string `json:"reference"`
	Reason                   string `json:"reason"`
	OperationKey             string `json:"operationKey"`
	ExpectedOutstandingMinor string `json:"expectedOutstandingMinor"`
	ExpectedBalanceMinor     string `json:"expectedBalanceMinor"`
	ExpectedRevision         string `json:"expectedRevision"`
}

func (h *Handler) recordReceipt(w http.ResponseWriter, r *http.Request) {
	session, actor, workspace, ok := h.txnMutationActor(w, r, "finance_accounts:update")
	if !ok {
		return
	}
	id, err := finance.ParseReceivableID(r.PathValue("receivableId"))
	if err != nil {
		h.receivableError(w, r, identity.ErrNotFound)
		return
	}
	var b receiptRequest
	if !decodeTxnBody(w, r, &b) {
		return
	}
	accountID, err := finance.ParseAccountID(b.AccountID)
	if err != nil {
		h.financeError(w, r, finance.ErrInvalidInput)
		return
	}
	service, ok := h.receivables.(receiptService)
	if !ok {
		h.receivableError(w, r, identity.ErrNotFound)
		return
	}
	_, err = service.RecordReceipt(r.Context(), actor, workspace, finance.ReceiptInput{ReceivableID: id, AccountID: accountID, Amount: b.Amount, Locale: txnLocale(h, r, session, workspace), EffectiveOn: b.EffectiveOn, PaymentMethod: b.PaymentMethod, Reference: b.Reference, Reason: b.Reason, OperationKey: b.OperationKey, ExpectedOutstandingMinor: b.ExpectedOutstandingMinor, ExpectedBalanceMinor: b.ExpectedBalanceMinor, ExpectedRevision: b.ExpectedRevision})
	if err != nil {
		h.receivableError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id.String()})
}

func (h *Handler) correctReceipt(w http.ResponseWriter, r *http.Request) {
	_, actor, workspace, ok := h.txnMutationActor(w, r, "finance_accounts:update")
	if !ok {
		return
	}
	id, err := finance.ParseReceivableID(r.PathValue("receivableId"))
	if err != nil {
		h.receivableError(w, r, identity.ErrNotFound)
		return
	}
	receiptID, err := strconv.ParseInt(r.PathValue("receiptId"), 10, 64)
	if err != nil || receiptID <= 0 {
		h.receivableError(w, r, identity.ErrNotFound)
		return
	}
	var b receiptRequest
	if !decodeTxnBody(w, r, &b) {
		return
	}
	service, ok := h.receivables.(receiptService)
	if !ok {
		h.receivableError(w, r, identity.ErrNotFound)
		return
	}
	receipts, err := service.ListReceipts(r.Context(), actor, workspace, id)
	if err != nil {
		h.receivableError(w, r, err)
		return
	}
	found := false
	for _, receipt := range receipts {
		if receipt.ID == receiptID {
			found = true
			break
		}
	}
	if !found {
		h.receivableError(w, r, identity.ErrNotFound)
		return
	}
	_, err = service.CorrectReceipt(r.Context(), actor, workspace, finance.ReceiptCorrection{ReceiptID: receiptID, EffectiveOn: b.EffectiveOn, Reason: b.Reason, OperationKey: b.OperationKey, ExpectedOutstandingMinor: b.ExpectedOutstandingMinor, ExpectedBalanceMinor: b.ExpectedBalanceMinor, ExpectedRevision: b.ExpectedRevision})
	if err != nil {
		h.receivableError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id.String()})
}
