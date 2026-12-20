package uiapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type financeAccountService interface {
	List(context.Context, identity.Principal, identity.WorkspaceID, bool, int) ([]finance.Account, error)
	Get(context.Context, identity.Principal, identity.WorkspaceID, finance.AccountID) (finance.Account, []finance.Movement, error)
	Create(context.Context, identity.Principal, identity.WorkspaceID, finance.CreateInput) (finance.Account, error)
	Update(context.Context, identity.Principal, identity.WorkspaceID, finance.AccountID, int64, string, bool, string) error
	Currencies(context.Context, identity.Principal, identity.WorkspaceID) ([]currency.Currency, error)
	RecordDirect(context.Context, identity.Principal, identity.WorkspaceID, finance.DirectInput) (finance.DirectResult, error)
	CorrectDirect(context.Context, identity.Principal, identity.WorkspaceID, finance.CorrectionInput) (finance.DirectResult, error)
	Transfer(context.Context, identity.Principal, identity.WorkspaceID, finance.TransferInput) (finance.TransferResult, error)
}

func WithFinanceAccounts(service financeAccountService) Option {
	return func(h *Handler) {
		h.financeAccounts = service
		h.financeCards, _ = service.(financeCardService)
	}
}

type financeAccountView struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Currency         string `json:"currency"`
	Balance          string `json:"balance"`
	BalanceMinor     string `json:"balanceMinor"`
	MovementVersion  string `json:"movementVersion"`
	OpeningAmount    string `json:"openingAmount"`
	OpeningOn        string `json:"openingOn"`
	OpeningReference string `json:"openingReference"`
	Archived         bool   `json:"archived"`
	Revision         int64  `json:"revision"`
}

func financeView(a finance.Account, locale string) financeAccountView {
	return financeAccountView{ID: a.ID.String(), Name: a.Name, Currency: a.Currency, Balance: transactions.FormatAmount(a.BalanceMinor, a.Currency, locale), BalanceMinor: strconv.FormatInt(a.BalanceMinor, 10), MovementVersion: strconv.FormatInt(a.Revision, 10), OpeningAmount: transactions.FormatAmount(a.OpeningAmountMinor, a.Currency, locale), OpeningOn: a.OpeningOn, OpeningReference: a.OpeningReference, Archived: a.Archived, Revision: a.Revision}
}

func (h *Handler) financeError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "finance-denied", "The requested finance information is not available.", requestID(r))
	case errors.Is(err, identity.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "finance-not-found", "The account was not found.", requestID(r))
	case errors.Is(err, finance.ErrConflict):
		writeProblem(w, http.StatusConflict, "finance-conflict", "The account changed. Review it and try again.", requestID(r))
	case errors.Is(err, finance.ErrInvalidInput), errors.Is(err, transactions.ErrInvalidInput):
		writeProblem(w, http.StatusUnprocessableEntity, "finance-invalid", "Check the account details and try again.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "finance-unavailable", "Accounts are unavailable. Try again.", requestID(r))
	}
}

func (h *Handler) financeAccountsContext(w http.ResponseWriter, r *http.Request) {
	workspace, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	reader, readErr := h.identity.Authorize(r.Context(), session.UserID, workspace, "finance_accounts:read")
	writer, writeErr := h.identity.Authorize(r.Context(), session.UserID, workspace, "finance_accounts:create")
	if readErr != nil && writeErr != nil {
		h.financeError(w, r, identity.ErrForbidden)
		return
	}
	locale := txnLocale(h, r, session, workspace)
	accounts := []financeAccountView{}
	currencies := []currency.Currency{}
	page := 1
	if raw := r.URL.Query().Get("page"); raw != "" {
		var err error
		page, err = strconv.Atoi(raw)
		if err != nil || page < 1 || page > 10000 {
			h.financeError(w, r, finance.ErrInvalidInput)
			return
		}
	}
	hasNext := false
	if readErr == nil {
		list, err := h.financeAccounts.List(r.Context(), reader, workspace, r.URL.Query().Get("archived") == "1", page)
		if err != nil {
			h.financeError(w, r, err)
			return
		}
		hasNext = len(list) > 50
		if hasNext {
			list = list[:50]
		}
		for _, account := range list {
			accounts = append(accounts, financeView(account, locale))
		}
	}
	if writeErr == nil {
		var err error
		currencies, err = h.financeAccounts.Currencies(r.Context(), writer, workspace)
		if err != nil {
			if errors.Is(err, identity.ErrForbidden) && readErr == nil {
				writeErr = err
			} else {
				h.financeError(w, r, err)
				return
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"accounts": accounts, "currencies": currencies, "canRead": readErr == nil, "canCreate": writeErr == nil, "locale": locale, "page": page, "hasNext": hasNext})
}

func (h *Handler) financeAccountDetail(w http.ResponseWriter, r *http.Request) {
	workspace, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	session, actor, ok := h.txnActor(w, r, workspace, "finance_accounts:read")
	if !ok {
		return
	}
	id, err := finance.ParseAccountID(r.PathValue("accountId"))
	if err != nil {
		h.financeError(w, r, identity.ErrNotFound)
		return
	}
	account, movements, err := h.financeAccounts.Get(r.Context(), actor, workspace, id)
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	locale := txnLocale(h, r, session, workspace)
	type movementView struct {
		ID                    string `json:"id"`
		Date                  string `json:"date"`
		Amount                string `json:"amount"`
		SourceType            string `json:"sourceType"`
		Direction             string `json:"direction"`
		TransactionID         string `json:"transactionId"`
		Description           string `json:"description"`
		Counterparty          string `json:"counterparty,omitempty"`
		Reference             string `json:"reference,omitempty"`
		CategoryID            string `json:"categoryId"`
		Category              string `json:"category"`
		Corrected             bool   `json:"corrected"`
		Reason                string `json:"reason"`
		OriginalMovementID    string `json:"originalMovementId"`
		TransferID            string `json:"transferId"`
		CounterpartAccountID  string `json:"counterpartAccountId"`
		CounterpartMovementID string `json:"counterpartMovementId"`
		SettlementID          string `json:"settlementId"`
	}
	history := make([]movementView, 0, len(movements))
	for _, m := range movements {
		transactionID, categoryID, originalMovementID := "", "", ""
		if m.OriginalMovementID != 0 {
			originalMovementID = m.OriginalMovementID.String()
		}
		if m.TransactionID != 0 {
			transactionID = m.TransactionID.String()
		}
		if m.CategoryID != nil {
			categoryID = m.CategoryID.String()
		}
		direction := "in"
		if m.AmountMinor < 0 {
			direction = "out"
		}
		transferID, counterpartAccountID, counterpartMovementID := "", "", ""
		if m.TransferID != 0 {
			transferID = m.TransferID.String()
		}
		if m.CounterpartAccountID != 0 {
			counterpartAccountID = m.CounterpartAccountID.String()
		}
		if m.CounterpartMovementID != 0 {
			counterpartMovementID = m.CounterpartMovementID.String()
		}
		settlementID := ""
		if m.SettlementID != nil {
			settlementID = strconv.FormatInt(*m.SettlementID, 10)
		}
		history = append(history, movementView{ID: m.ID.String(), Date: m.EffectiveOn, Amount: transactions.FormatAmount(m.AmountMinor, account.Currency, locale), SourceType: m.SourceType, Direction: direction, TransactionID: transactionID, Description: m.Description, Counterparty: m.Counterparty, Reference: m.Reference, CategoryID: categoryID, Category: m.Category, Corrected: m.Corrected, Reason: m.Reason, OriginalMovementID: originalMovementID, TransferID: transferID, CounterpartAccountID: counterpartAccountID, CounterpartMovementID: counterpartMovementID, SettlementID: settlementID})
	}
	_, updateErr := h.identity.Authorize(r.Context(), session.UserID, workspace, "finance_accounts:update")
	_, createErr := h.identity.Authorize(r.Context(), session.UserID, workspace, "transactions:create")
	_, transactionReadErr := h.identity.Authorize(r.Context(), session.UserID, workspace, "transactions:read")
	_, voidErr := h.identity.Authorize(r.Context(), session.UserID, workspace, "transactions:void")
	canRecord := updateErr == nil && createErr == nil && transactionReadErr == nil && !account.Archived
	canCorrect := updateErr == nil && voidErr == nil && transactionReadErr == nil && !account.Archived && (actor.Role == identity.Owner || actor.Role == identity.Admin)
	writeJSON(w, http.StatusOK, map[string]any{"account": financeView(account, locale), "movements": history, "canUpdate": updateErr == nil, "canRecord": canRecord, "canCorrect": canCorrect, "canTransfer": updateErr == nil && !account.Archived, "canCorrectTransfer": updateErr == nil && !account.Archived && (actor.Role == identity.Owner || actor.Role == identity.Admin), "locale": locale})
}

type financeCreateRequest struct {
	Name         string `json:"name"`
	Currency     string `json:"currency"`
	Amount       string `json:"amount"`
	EffectiveOn  string `json:"effectiveOn"`
	Reference    string `json:"reference"`
	OperationKey string `json:"operationKey"`
}

func (h *Handler) createFinanceAccount(w http.ResponseWriter, r *http.Request) {
	session, actor, workspace, ok := h.txnMutationActor(w, r, "finance_accounts:create")
	if !ok {
		return
	}
	var body financeCreateRequest
	if !decodeTxnBody(w, r, &body) {
		return
	}
	account, err := h.financeAccounts.Create(r.Context(), actor, workspace, finance.CreateInput{Name: body.Name, Currency: body.Currency, OpeningAmount: body.Amount, Locale: txnLocale(h, r, session, workspace), OpeningOn: body.EffectiveOn, OpeningReference: body.Reference, OperationKey: body.OperationKey})
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "id": account.ID.String()})
}

type financeUpdateRequest struct {
	Name         string `json:"name"`
	Archived     bool   `json:"archived"`
	Revision     int64  `json:"revision"`
	OperationKey string `json:"operationKey"`
}

func (h *Handler) updateFinanceAccount(w http.ResponseWriter, r *http.Request) {
	_, actor, workspace, ok := h.txnMutationActor(w, r, "finance_accounts:update")
	if !ok {
		return
	}
	id, err := finance.ParseAccountID(r.PathValue("accountId"))
	if err != nil {
		h.financeError(w, r, identity.ErrNotFound)
		return
	}
	var body financeUpdateRequest
	if !decodeTxnBody(w, r, &body) {
		return
	}
	if err := h.financeAccounts.Update(r.Context(), actor, workspace, id, body.Revision, body.Name, body.Archived, body.OperationKey); err != nil {
		h.financeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
