package uiapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type receivableService interface {
	ListReceivablesFiltered(context.Context, identity.Principal, identity.WorkspaceID, string, int, int64, int64, string) ([]finance.Receivable, error)
	GetReceivable(context.Context, identity.Principal, identity.WorkspaceID, finance.ReceivableID, string) (finance.Receivable, []finance.ReceivableRevision, error)
	CreateReceivable(context.Context, identity.Principal, identity.WorkspaceID, finance.ReceivableInput) (finance.Receivable, error)
	CorrectReceivable(context.Context, identity.Principal, identity.WorkspaceID, finance.ReceivableID, finance.ReceivableCorrection) (finance.Receivable, error)
	ResolveReceivableCorrectionDate(context.Context, identity.Principal, identity.WorkspaceID, finance.ReceivableID, int64, string, string) error
	CanCorrectReceivable(context.Context, identity.Principal, identity.WorkspaceID) (bool, error)
	GetCollectionSchedule(context.Context, identity.Principal, identity.WorkspaceID, finance.ReceivableID) (finance.CollectionSchedule, error)
	ScheduleCollection(context.Context, identity.Principal, identity.WorkspaceID, finance.ReceivableID, string, int64, string) error
}

func WithReceivables(s receivableService) Option { return func(h *Handler) { h.receivables = s } }

type receivableView struct {
	ID                     string `json:"id"`
	ClientID               int64  `json:"clientId"`
	EngagementID           *int64 `json:"engagementId"`
	Amount                 string `json:"amount"`
	Currency               string `json:"currency"`
	IssueOn                string `json:"issueOn"`
	DueOn                  string `json:"dueOn"`
	Status                 string `json:"status"`
	AsOf                   string `json:"asOf"`
	Revision               int64  `json:"revision"`
	ReconciliationRequired bool   `json:"reconciliationRequired"`
}

func receivableJSON(v finance.Receivable, locale string) receivableView {
	return receivableView{v.ID.String(), v.ClientID, v.EngagementID, transactions.FormatAmount(v.AmountMinor, v.Currency, locale), v.Currency, v.IssueOn, v.DueOn, v.Status, v.AsOf, v.Revision, v.ReconciliationRequired}
}
func (h *Handler) receivableError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, 403, "receivable-denied", "You do not have permission to access this receivable.", requestID(r))
	case errors.Is(err, identity.ErrNotFound):
		writeProblem(w, 404, "receivable-not-found", "The receivable was not found.", requestID(r))
	case errors.Is(err, finance.ErrConflict):
		writeProblem(w, 409, "receivable-conflict", "The receivable changed. Review the current record and try again.", requestID(r))
	case errors.Is(err, finance.ErrInvalidInput):
		writeProblem(w, 422, "receivable-invalid", "Check the receivable details and try again.", requestID(r))
	default:
		writeProblem(w, 500, "receivable-unavailable", "Receivables are unavailable. Try again.", requestID(r))
	}
}
func (h *Handler) receivablesList(w http.ResponseWriter, r *http.Request) {
	workspace, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	reader, re := h.identity.Authorize(r.Context(), session.UserID, workspace, "finance_accounts:read")
	_, ce := h.identity.Authorize(r.Context(), session.UserID, workspace, "finance_accounts:create")
	if re != nil && ce != nil {
		h.receivableError(w, r, identity.ErrForbidden)
		return
	}
	page := 1
	if s := r.URL.Query().Get("page"); s != "" {
		var err error
		page, err = strconv.Atoi(s)
		if err != nil || page < 1 || page > 10000 {
			h.receivableError(w, r, finance.ErrInvalidInput)
			return
		}
	}
	locale := txnLocale(h, r, session, workspace)
	items := []receivableView{}
	next := false
	if re == nil {
		q := r.URL.Query()
		clientID, err := strconv.ParseInt(q.Get("clientId"), 10, 64)
		if q.Get("clientId") != "" && (err != nil || clientID <= 0) {
			h.receivableError(w, r, finance.ErrInvalidInput)
			return
		}
		engagementID, err := strconv.ParseInt(q.Get("engagementId"), 10, 64)
		if q.Get("engagementId") != "" && (err != nil || engagementID <= 0) {
			h.receivableError(w, r, finance.ErrInvalidInput)
			return
		}
		list, err := h.receivables.ListReceivablesFiltered(r.Context(), reader, workspace, q.Get("asOf"), page, clientID, engagementID, q.Get("status"))
		if err != nil {
			h.receivableError(w, r, err)
			return
		}
		next = len(list) > 50
		if next {
			list = list[:50]
		}
		for _, v := range list {
			items = append(items, receivableJSON(v, locale))
		}
	}
	writeJSON(w, 200, map[string]any{"receivables": items, "canRead": re == nil, "canCreate": re == nil && ce == nil, "locale": locale, "page": page, "hasNext": next})
}
func (h *Handler) receivableDetail(w http.ResponseWriter, r *http.Request) {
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
	v, history, err := h.receivables.GetReceivable(r.Context(), actor, workspace, id, r.URL.Query().Get("asOf"))
	if err != nil {
		h.receivableError(w, r, err)
		return
	}
	canUpdate, err := h.receivables.CanCorrectReceivable(r.Context(), actor, workspace)
	if err != nil {
		h.receivableError(w, r, err)
		return
	}
	type revisionView struct {
		finance.ReceivableRevision
		AmountMinor string `json:"amountMinor"`
	}
	revisions := make([]revisionView, 0, len(history))
	for _, revision := range history {
		revisions = append(revisions, revisionView{ReceivableRevision: revision, AmountMinor: strconv.FormatInt(revision.AmountMinor, 10)})
	}
	writeJSON(w, 200, map[string]any{"receivable": receivableJSON(v, txnLocale(h, r, session, workspace)), "history": revisions, "canUpdate": canUpdate && !v.ReconciliationRequired, "locale": txnLocale(h, r, session, workspace)})
}

type receivableRequest struct {
	ClientID     int64  `json:"clientId"`
	EngagementID *int64 `json:"engagementId"`
	Amount       string `json:"amount"`
	Currency     string `json:"currency"`
	IssueOn      string `json:"issueOn"`
	DueOn        string `json:"dueOn"`
	CorrectionOn string `json:"correctionOn"`
	Reason       string `json:"reason"`
	Cancel       bool   `json:"cancel"`
	Revision     int64  `json:"revision"`
	OperationKey string `json:"operationKey"`
}

func (h *Handler) createReceivable(w http.ResponseWriter, r *http.Request) {
	session, actor, workspace, ok := h.txnMutationActor(w, r, "finance_accounts:create")
	if !ok {
		return
	}
	var b receivableRequest
	if !decodeTxnBody(w, r, &b) {
		return
	}
	v, err := h.receivables.CreateReceivable(r.Context(), actor, workspace, finance.ReceivableInput{ClientID: b.ClientID, EngagementID: b.EngagementID, Amount: b.Amount, Currency: b.Currency, Locale: txnLocale(h, r, session, workspace), IssueOn: b.IssueOn, DueOn: b.DueOn, Reason: b.Reason, OperationKey: b.OperationKey})
	if err != nil {
		h.receivableError(w, r, err)
		return
	}
	writeJSON(w, 201, map[string]any{"id": v.ID.String()})
}
func (h *Handler) resolveReceivableCorrectionDate(w http.ResponseWriter, r *http.Request) {
	_, actor, workspace, ok := h.txnMutationActor(w, r, "finance_accounts:update")
	if !ok {
		return
	}
	id, err := finance.ParseReceivableID(r.PathValue("receivableId"))
	if err != nil {
		h.receivableError(w, r, identity.ErrNotFound)
		return
	}
	revision, err := strconv.ParseInt(r.PathValue("revision"), 10, 64)
	if err != nil || revision <= 1 {
		h.receivableError(w, r, finance.ErrInvalidInput)
		return
	}
	var b receivableRequest
	if !decodeTxnBody(w, r, &b) {
		return
	}
	if err := h.receivables.ResolveReceivableCorrectionDate(r.Context(), actor, workspace, id, revision, b.CorrectionOn, b.Reason); err != nil {
		h.receivableError(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]any{"id": id.String()})
}

func (h *Handler) correctReceivable(w http.ResponseWriter, r *http.Request) {
	session, actor, workspace, ok := h.txnMutationActor(w, r, "finance_accounts:update")
	if !ok {
		return
	}
	id, err := finance.ParseReceivableID(r.PathValue("receivableId"))
	if err != nil {
		h.receivableError(w, r, identity.ErrNotFound)
		return
	}
	var b receivableRequest
	if !decodeTxnBody(w, r, &b) {
		return
	}
	v, err := h.receivables.CorrectReceivable(r.Context(), actor, workspace, id, finance.ReceivableCorrection{Amount: b.Amount, Currency: b.Currency, Locale: txnLocale(h, r, session, workspace), IssueOn: b.IssueOn, DueOn: b.DueOn, CorrectionOn: b.CorrectionOn, Reason: b.Reason, Cancel: b.Cancel, ExpectedRevision: b.Revision, OperationKey: b.OperationKey})
	if err != nil {
		h.receivableError(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]any{"id": v.ID.String()})
}
