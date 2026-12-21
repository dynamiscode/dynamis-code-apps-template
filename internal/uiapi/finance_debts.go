package uiapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type debtService interface {
	ListDebts(context.Context, identity.Principal, identity.WorkspaceID) ([]finance.Debt, error)
	GetDebt(context.Context, identity.Principal, identity.WorkspaceID, int64) (finance.Debt, []finance.DebtRepayment, error)
	CreateDebt(context.Context, identity.Principal, identity.WorkspaceID, finance.DebtInput) (finance.Debt, error)
	RepayDebt(context.Context, identity.Principal, identity.WorkspaceID, int64, finance.DebtRepaymentInput) (finance.Debt, error)
	PreviewDebtRepayment(context.Context, identity.Principal, identity.WorkspaceID, int64, finance.DebtRepaymentInput) (finance.DebtRepaymentPreview, error)
	RecordPrincipal(context.Context, identity.Principal, identity.WorkspaceID, finance.PrincipalInput) (finance.MovementID, error)
	ListDebtInstallments(context.Context, identity.Principal, identity.WorkspaceID, int64) ([]finance.DebtInstallment, error)
	SaveDebtInstallment(context.Context, identity.Principal, identity.WorkspaceID, int64, int64, finance.DebtInstallmentInput) (finance.DebtInstallment, error)
	CorrectDebtAllocations(context.Context, identity.Principal, identity.WorkspaceID, int64, int64, finance.DebtAllocationCorrectionInput) (finance.Debt, error)
}

func WithDebts(s debtService) Option { return func(h *Handler) { h.debts = s } }

type principalMovementView struct {
	MovementID  string `json:"movementId"`
	AccountID   string `json:"accountId"`
	Amount      string `json:"amount"`
	AmountMinor int64  `json:"-"`
	Currency    string `json:"currency"`
	EffectiveOn string `json:"effectiveOn"`
	Direction   string `json:"direction"`
}

func (h *Handler) principalMovements(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, locale string) ([]principalMovementView, error) {
	result := []principalMovementView{}
	for _, archived := range []bool{false, true} {
		for page := 1; page <= 10000; page++ {
			accounts, err := h.financeAccounts.List(ctx, actor, workspace, archived, page)
			if err != nil {
				return nil, err
			}
			more := len(accounts) > 50
			if more {
				accounts = accounts[:50]
			}
			for _, entry := range accounts {
				account, movements, err := h.financeAccounts.Get(ctx, actor, workspace, entry.ID)
				if err != nil {
					return nil, err
				}
				for _, m := range movements {
					if m.SourceType != "principal" || m.Corrected {
						continue
					}
					direction := "in"
					amount := m.AmountMinor
					if amount < 0 {
						direction = "out"
						amount = -amount
					}
					result = append(result, principalMovementView{MovementID: m.ID.String(), AccountID: account.ID.String(), Amount: transactions.FormatAmount(amount, account.Currency, locale), AmountMinor: m.AmountMinor, Currency: account.Currency, EffectiveOn: m.EffectiveOn, Direction: direction})
				}
			}
			if !more {
				break
			}
			if page == 10000 {
				return nil, finance.ErrInvalidInput
			}
		}
	}
	return result, nil
}

type debtView struct {
	ID               int64               `json:"id"`
	Counterparty     string              `json:"counterparty"`
	ClientID         *int64              `json:"clientId"`
	SupplierID       *finance.SupplierID `json:"supplierId"`
	Direction        string              `json:"direction"`
	Principal        string              `json:"principal"`
	Outstanding      string              `json:"outstanding"`
	OutstandingMinor string              `json:"outstandingMinor"`
	Currency         string              `json:"currency"`
	StartOn          string              `json:"startOn"`
	MovementID       *finance.MovementID `json:"movementId"`
	Revision         int64               `json:"revision"`
}

func debtJSON(d finance.Debt, locale string) debtView {
	return debtView{d.ID, d.CounterpartyName, d.ClientID, d.SupplierID, d.Direction, transactions.FormatAmount(d.PrincipalMinor, d.Currency, locale), transactions.FormatAmount(d.OutstandingMinor, d.Currency, locale), strconv.FormatInt(d.OutstandingMinor, 10), d.Currency, d.StartOn, d.MovementID, d.Revision}
}
func (h *Handler) debtError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, 403, "debt-denied", "You do not have permission to access this debt or its related records.", requestID(r))
	case errors.Is(err, identity.ErrNotFound):
		writeProblem(w, 404, "debt-not-found", "The debt or related record was not found.", requestID(r))
	case errors.Is(err, finance.ErrConflict):
		writeProblem(w, 409, "debt-conflict", "The debt or movement changed. Review the current records before trying again.", requestID(r))
	case errors.Is(err, finance.ErrInvalidInput), errors.Is(err, transactions.ErrInvalidInput):
		writeProblem(w, 422, "debt-invalid", "Check the debt, movement, amount, currency and date.", requestID(r))
	default:
		writeProblem(w, 500, "debt-unavailable", "Debt information is unavailable.", requestID(r))
	}
}
func (h *Handler) debtsContext(w http.ResponseWriter, r *http.Request) {
	workspace, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	actor, re := h.identity.Authorize(r.Context(), session.UserID, workspace, "finance_accounts:read")
	_, ce := h.identity.Authorize(r.Context(), session.UserID, workspace, "finance_accounts:create")
	if re != nil && ce != nil {
		h.debtError(w, r, identity.ErrForbidden)
		return
	}
	locale := txnLocale(h, r, session, workspace)
	items := []debtView{}
	movements := []principalMovementView{}
	if re == nil {
		debts, err := h.debts.ListDebts(r.Context(), actor, workspace)
		if err != nil {
			h.debtError(w, r, err)
			return
		}
		for _, d := range debts {
			items = append(items, debtJSON(d, locale))
		}
		if ce == nil && r.URL.Query().Get("movements") == "1" {
			movements, err = h.principalMovements(r.Context(), actor, workspace, locale)
			if err != nil {
				h.debtError(w, r, err)
				return
			}
		}
	}
	writeJSON(w, 200, map[string]any{"debts": items, "movements": movements, "canRead": re == nil, "canCreate": re == nil && ce == nil, "locale": locale})
}
func debtID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("debtId"), 10, 64)
	if err != nil || id <= 0 {
		return 0, identity.ErrNotFound
	}
	return id, nil
}
func (h *Handler) debtDetail(w http.ResponseWriter, r *http.Request) {
	workspace, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	session, actor, ok := h.txnActor(w, r, workspace, "finance_accounts:read")
	if !ok {
		return
	}
	id, err := debtID(r)
	if err != nil {
		h.debtError(w, r, err)
		return
	}
	d, history, err := h.debts.GetDebt(r.Context(), actor, workspace, id)
	if err != nil {
		h.debtError(w, r, err)
		return
	}
	installments, err := h.debts.ListDebtInstallments(r.Context(), actor, workspace, id)
	if err != nil {
		h.debtError(w, r, err)
		return
	}
	_, ce := h.identity.Authorize(r.Context(), session.UserID, workspace, "finance_accounts:create")
	movements := []principalMovementView{}
	locale := txnLocale(h, r, session, workspace)
	if ce == nil {
		movements, err = h.principalMovements(r.Context(), actor, workspace, locale)
		if err != nil {
			h.debtError(w, r, err)
			return
		}
	}
	type payment struct {
		ID                int64              `json:"id"`
		MovementID        finance.MovementID `json:"movementId"`
		Amount            string             `json:"amount"`
		EffectiveOn       string             `json:"effectiveOn"`
		Reversed          bool               `json:"reversed"`
		AllocationHistory []map[string]any   `json:"allocationHistory"`
	}
	payments := []payment{}
	for _, p := range history {
		changes := make([]map[string]any, 0, len(p.AllocationHistory))
		for _, change := range p.AllocationHistory {
			allocations := make([]map[string]any, 0, len(change.Allocations))
			for _, allocation := range change.Allocations {
				allocations = append(allocations, map[string]any{"installmentId": allocation.InstallmentID, "amountMinor": strconv.FormatInt(allocation.AmountMinor, 10), "amount": transactions.FormatAmount(allocation.AmountMinor, d.Currency, locale)})
			}
			changes = append(changes, map[string]any{"id": change.ID, "reason": change.Reason, "createdBy": change.CreatedBy, "createdAt": change.CreatedAt, "allocations": allocations})
		}
		payments = append(payments, payment{p.ID, p.MovementID, transactions.FormatAmount(p.AmountMinor, d.Currency, locale), p.EffectiveOn, p.Reversed, changes})
	}
	installmentViews := make([]map[string]any, 0, len(installments))
	for _, installment := range installments {
		installmentViews = append(installmentViews, map[string]any{
			"id": installment.ID, "debtId": installment.DebtID, "dueOn": installment.DueOn,
			"principalMinor": strconv.FormatInt(installment.PrincipalMinor, 10), "paidMinor": strconv.FormatInt(installment.PaidMinor, 10),
			"principal": transactions.FormatAmount(installment.PrincipalMinor, d.Currency, locale), "paid": transactions.FormatAmount(installment.PaidMinor, d.Currency, locale),
			"status": installment.Status, "revision": installment.Revision,
		})
	}
	writeJSON(w, 200, map[string]any{"debt": debtJSON(d, locale), "history": payments, "installments": installmentViews, "movements": movements, "canRepay": ce == nil, "locale": locale})
}

type debtRequest struct {
	Counterparty string                        `json:"counterparty"`
	ClientID     string                        `json:"clientId"`
	SupplierID   string                        `json:"supplierId"`
	Direction    string                        `json:"direction"`
	Principal    string                        `json:"principal"`
	Currency     string                        `json:"currency"`
	StartOn      string                        `json:"startOn"`
	Reason       string                        `json:"reason"`
	MovementID   string                        `json:"movementId"`
	Amount       string                        `json:"amount"`
	Revision     int64                         `json:"revision"`
	OperationKey string                        `json:"operationKey"`
	Allocations  []finance.DebtAllocationInput `json:"allocations"`
}

func (h *Handler) createDebt(w http.ResponseWriter, r *http.Request) {
	session, actor, workspace, ok := h.txnMutationActor(w, r, "finance_accounts:create")
	if !ok {
		return
	}
	var b debtRequest
	if !decodeTxnBody(w, r, &b) {
		return
	}
	input := finance.DebtInput{Counterparty: b.Counterparty, Direction: b.Direction, Principal: b.Principal, Currency: b.Currency, Locale: txnLocale(h, r, session, workspace), StartOn: b.StartOn, Reason: b.Reason, OperationKey: b.OperationKey}
	if b.ClientID != "" {
		id, err := clients.ParseClientID(b.ClientID)
		if err != nil {
			h.debtError(w, r, finance.ErrInvalidInput)
			return
		}
		value := int64(id)
		input.ClientID = &value
	}
	if b.SupplierID != "" {
		id, err := finance.ParseSupplierID(b.SupplierID)
		if err != nil {
			h.debtError(w, r, finance.ErrInvalidInput)
			return
		}
		input.SupplierID = &id
	}
	if b.MovementID != "" {
		id, err := finance.ParseMovementID(b.MovementID)
		if err != nil {
			h.debtError(w, r, finance.ErrInvalidInput)
			return
		}
		input.MovementID = &id
	}
	d, err := h.debts.CreateDebt(r.Context(), actor, workspace, input)
	if err != nil {
		h.debtError(w, r, err)
		return
	}
	writeJSON(w, 201, map[string]any{"id": d.ID})
}
func (h *Handler) repayDebt(w http.ResponseWriter, r *http.Request) {
	session, actor, workspace, ok := h.txnMutationActor(w, r, "finance_accounts:create")
	if !ok {
		return
	}
	id, err := debtID(r)
	if err != nil {
		h.debtError(w, r, err)
		return
	}
	var b debtRequest
	if !decodeTxnBody(w, r, &b) {
		return
	}
	movement, err := finance.ParseMovementID(b.MovementID)
	if err != nil {
		h.debtError(w, r, finance.ErrInvalidInput)
		return
	}
	d, err := h.debts.RepayDebt(r.Context(), actor, workspace, id, finance.DebtRepaymentInput{MovementID: movement, Amount: b.Amount, Locale: txnLocale(h, r, session, workspace), OperationKey: b.OperationKey, ExpectedRevision: b.Revision, Allocations: b.Allocations})
	if err != nil {
		h.debtError(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]any{"id": d.ID})
}

type installmentRequest struct {
	DueOn        string                        `json:"dueOn"`
	Principal    string                        `json:"principal"`
	Revision     int64                         `json:"revision"`
	OperationKey string                        `json:"operationKey"`
	Reason       string                        `json:"reason"`
	Allocations  []finance.DebtAllocationInput `json:"allocations"`
}

func (h *Handler) saveDebtInstallment(w http.ResponseWriter, r *http.Request) {
	session, actor, workspace, ok := h.txnMutationActor(w, r, "finance_accounts:create")
	if !ok {
		return
	}
	debt, err := debtID(r)
	if err != nil {
		h.debtError(w, r, err)
		return
	}
	var installment int64
	if value := r.PathValue("installmentId"); value != "" {
		installment, err = strconv.ParseInt(value, 10, 64)
		if err != nil || installment <= 0 {
			h.debtError(w, r, identity.ErrNotFound)
			return
		}
	}
	var b installmentRequest
	if !decodeTxnBody(w, r, &b) {
		return
	}
	result, err := h.debts.SaveDebtInstallment(r.Context(), actor, workspace, debt, installment, finance.DebtInstallmentInput{
		DueOn: b.DueOn, Principal: b.Principal, Locale: txnLocale(h, r, session, workspace), OperationKey: b.OperationKey, ExpectedRevision: b.Revision,
	})
	if err != nil {
		h.debtError(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]any{"id": result.ID})
}

func (h *Handler) correctDebtAllocations(w http.ResponseWriter, r *http.Request) {
	session, actor, workspace, ok := h.txnMutationActor(w, r, "finance_accounts:create")
	if !ok {
		return
	}
	debt, err := debtID(r)
	if err != nil {
		h.debtError(w, r, err)
		return
	}
	repayment, err := strconv.ParseInt(r.PathValue("repaymentId"), 10, 64)
	if err != nil || repayment <= 0 {
		h.debtError(w, r, identity.ErrNotFound)
		return
	}
	var b installmentRequest
	if !decodeTxnBody(w, r, &b) {
		return
	}
	result, err := h.debts.CorrectDebtAllocations(r.Context(), actor, workspace, debt, repayment, finance.DebtAllocationCorrectionInput{
		Allocations: b.Allocations, Locale: txnLocale(h, r, session, workspace), Reason: b.Reason, OperationKey: b.OperationKey, ExpectedRevision: b.Revision,
	})
	if err != nil {
		h.debtError(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]any{"id": result.ID})
}

type principalRequest struct {
	AccountID            string `json:"accountId"`
	Direction            string `json:"direction"`
	Amount               string `json:"amount"`
	EffectiveOn          string `json:"effectiveOn"`
	Reference            string `json:"reference"`
	Reason               string `json:"reason"`
	OperationKey         string `json:"operationKey"`
	ExpectedBalanceMinor string `json:"expectedBalanceMinor"`
	ExpectedRevision     string `json:"expectedRevision"`
}

func (h *Handler) createDebtMovement(w http.ResponseWriter, r *http.Request) {
	session, actor, workspace, ok := h.txnMutationActor(w, r, "finance_accounts:update")
	if !ok {
		return
	}
	var b principalRequest
	if !decodeTxnBody(w, r, &b) {
		return
	}
	account, err := finance.ParseAccountID(b.AccountID)
	if err != nil {
		h.debtError(w, r, finance.ErrInvalidInput)
		return
	}
	id, err := h.debts.RecordPrincipal(r.Context(), actor, workspace, finance.PrincipalInput{AccountID: account, Direction: b.Direction, Amount: b.Amount, Locale: txnLocale(h, r, session, workspace), EffectiveOn: b.EffectiveOn, Reference: b.Reference, Reason: b.Reason, OperationKey: b.OperationKey, ExpectedBalanceMinor: b.ExpectedBalanceMinor, ExpectedRevision: b.ExpectedRevision})
	if err != nil {
		h.debtError(w, r, err)
		return
	}
	writeJSON(w, 201, map[string]any{"id": id.String()})
}
func (h *Handler) reviewDebtRepayment(w http.ResponseWriter, r *http.Request) {
	session, actor, workspace, ok := h.txnMutationActor(w, r, "finance_accounts:create")
	if !ok {
		return
	}
	id, err := debtID(r)
	if err != nil {
		h.debtError(w, r, err)
		return
	}
	var b debtRequest
	if !decodeTxnBody(w, r, &b) {
		return
	}
	d, _, err := h.debts.GetDebt(r.Context(), actor, workspace, id)
	if err != nil {
		h.debtError(w, r, err)
		return
	}
	movement, err := finance.ParseMovementID(b.MovementID)
	if err != nil {
		h.debtError(w, r, finance.ErrInvalidInput)
		return
	}
	locale := txnLocale(h, r, session, workspace)
	preview, err := h.debts.PreviewDebtRepayment(r.Context(), actor, workspace, id, finance.DebtRepaymentInput{MovementID: movement, Amount: b.Amount, Locale: locale, OperationKey: b.OperationKey, ExpectedRevision: b.Revision, Allocations: b.Allocations})
	if err != nil {
		h.debtError(w, r, err)
		return
	}
	amount, err := transactions.ParseAmount(b.Amount, d.Currency, locale)
	if err != nil {
		h.debtError(w, r, finance.ErrInvalidInput)
		return
	}
	writeJSON(w, 200, map[string]any{"outstanding": transactions.FormatAmount(preview.OutstandingBeforeMinor, d.Currency, locale), "amount": transactions.FormatAmount(amount, d.Currency, locale), "remaining": transactions.FormatAmount(preview.OutstandingAfterMinor, d.Currency, locale), "currency": d.Currency, "movement": map[string]string{"movementId": movement.String(), "effectiveOn": preview.EffectiveOn}})
}
