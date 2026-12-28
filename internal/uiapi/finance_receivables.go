package uiapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

type receivableService interface {
	ListReceivablesByAge(context.Context, identity.Principal, identity.WorkspaceID, string, int, int64, int64, string, string) ([]finance.Receivable, error)
	GetReceivable(context.Context, identity.Principal, identity.WorkspaceID, finance.ReceivableID, string) (finance.Receivable, []finance.ReceivableRevision, error)
	CreateReceivable(context.Context, identity.Principal, identity.WorkspaceID, finance.ReceivableInput) (finance.Receivable, error)
	CorrectReceivable(context.Context, identity.Principal, identity.WorkspaceID, finance.ReceivableID, finance.ReceivableCorrection) (finance.Receivable, error)
	ResolveReceivableCorrectionDate(context.Context, identity.Principal, identity.WorkspaceID, finance.ReceivableID, int64, string, string) error
	CanCorrectReceivable(context.Context, identity.Principal, identity.WorkspaceID) (bool, error)
	GetCollectionSchedule(context.Context, identity.Principal, identity.WorkspaceID, finance.ReceivableID) (finance.CollectionSchedule, error)
	ScheduleCollection(context.Context, identity.Principal, identity.WorkspaceID, finance.ReceivableID, string, int64, string) error
	GetReceivableReminder(context.Context, identity.Principal, identity.WorkspaceID, finance.ReceivableID) (finance.ReceivableReminderView, error)
	ListClientReceivableReminders(context.Context, identity.Principal, identity.WorkspaceID, int64) ([]finance.ReceivableReminderView, error)
	ReceivableReminderSettings(context.Context, identity.Principal, identity.WorkspaceID) (finance.ReceivableReminderSettingsView, error)
	SaveReceivableReminderSettings(context.Context, identity.Principal, identity.WorkspaceID, finance.ReceivableReminderSettingsInput, identity.AuditContext) (finance.ReceivableReminderSettingsView, error)
	ReconcileReceivableReminder(context.Context, identity.Principal, identity.WorkspaceID, finance.ReceivableID, finance.ReceivableReminderReconcileInput, identity.AuditContext) (finance.ReceivableReminderView, error)
}

func WithReceivables(s receivableService) Option { return func(h *Handler) { h.receivables = s } }

type receivableView struct {
	ID                     string `json:"id"`
	ClientID               int64  `json:"clientId"`
	ClientName             string `json:"clientName,omitempty"`
	EngagementID           *int64 `json:"engagementId"`
	Amount                 string `json:"amount"`
	Outstanding            string `json:"outstanding,omitempty"`
	Currency               string `json:"currency"`
	IssueOn                string `json:"issueOn"`
	DueOn                  string `json:"dueOn"`
	Status                 string `json:"status"`
	AsOf                   string `json:"asOf"`
	Revision               int64  `json:"revision"`
	ReconciliationRequired bool   `json:"reconciliationRequired"`
}

func receivableJSON(v finance.Receivable, locale string) receivableView {
	var outstanding string
	if !v.ReconciliationRequired {
		outstanding = transactions.FormatAmount(v.OutstandingMinor, v.Currency, locale)
	}
	return receivableView{v.ID.String(), v.ClientID, v.ClientName, v.EngagementID, transactions.FormatAmount(v.AmountMinor, v.Currency, locale), outstanding, v.Currency, v.IssueOn, v.DueOn, v.Status, v.AsOf, v.Revision, v.ReconciliationRequired}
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
	case errors.Is(err, finance.ErrReceivableReminderUnavailable):
		writeProblem(w, 503, "receivable-reminder-unavailable", "Receivable reminder dispatch is unavailable.", requestID(r))
	default:
		writeProblem(w, 500, "receivable-unavailable", "Receivables are unavailable. Try again.", requestID(r))
	}
}

// Decimal filters predate short keys. New links tag all-digit short keys explicitly.
func receivableFilterID[T ~int64](raw string, parse func(string) T) int64 {
	if n, err := strconv.ParseInt(raw, 10, 64); err == nil {
		return n
	}
	return int64(parse(strings.TrimPrefix(raw, "key:")))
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
		clientID := receivableFilterID(q.Get("clientId"), clients.ParseClientIDOrZero)
		if q.Get("clientId") != "" && clientID <= 0 {
			h.receivableError(w, r, finance.ErrInvalidInput)
			return
		}
		engagementID := receivableFilterID(q.Get("engagementId"), engagement.ParseID)
		if q.Get("engagementId") != "" && engagementID <= 0 {
			h.receivableError(w, r, finance.ErrInvalidInput)
			return
		}
		list, err := h.receivables.ListReceivablesByAge(r.Context(), reader, workspace, q.Get("asOf"), page, clientID, engagementID, q.Get("status"), q.Get("age"))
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
	reminder, err := h.receivables.GetReceivableReminder(r.Context(), actor, workspace, id)
	if err != nil {
		h.receivableError(w, r, err)
		return
	}
	locale := txnLocale(h, r, session, workspace)
	type revisionView struct {
		finance.ReceivableRevision
		Amount      string `json:"amount"`
		AmountMinor string `json:"amountMinor"`
	}
	revisions := make([]revisionView, 0, len(history))
	for _, revision := range history {
		revisions = append(revisions, revisionView{ReceivableRevision: revision, Amount: transactions.FormatAmount(revision.AmountMinor, revision.Currency, locale), AmountMinor: strconv.FormatInt(revision.AmountMinor, 10)})
	}
	writeJSON(w, 200, map[string]any{"receivable": receivableJSON(v, locale), "history": revisions, "canUpdate": canUpdate && !v.ReconciliationRequired, "locale": locale, "reminder": reminder})
}

type receivableReminderSettingsRequest struct {
	Action      string `json:"action"`
	Subject     string `json:"subject"`
	Body        string `json:"body"`
	LawfulBasis string `json:"lawfulBasis"`
	Revision    int64  `json:"revision"`
}

type reconcileReceivableReminderRequest struct {
	Note      string `json:"note"`
	Confirmed bool   `json:"confirmed"`
}

func (h *Handler) receivableReminderSettings(w http.ResponseWriter, r *http.Request) {
	workspace, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	_, actor, ok := h.txnActor(w, r, workspace, "finance_accounts:read")
	if !ok {
		return
	}
	view, err := h.receivables.ReceivableReminderSettings(r.Context(), actor, workspace)
	if err != nil {
		h.receivableError(w, r, err)
		return
	}
	writeJSON(w, 200, view)
}

func (h *Handler) saveReceivableReminderSettings(w http.ResponseWriter, r *http.Request) {
	_, actor, workspace, ok := h.txnMutationActor(w, r, "finance_accounts:read")
	if !ok {
		return
	}
	var b receivableReminderSettingsRequest
	if !decodeTxnBody(w, r, &b) {
		return
	}
	view, err := h.receivables.SaveReceivableReminderSettings(r.Context(), actor, workspace, finance.ReceivableReminderSettingsInput{
		Action: b.Action, Subject: b.Subject, Body: b.Body, LawfulBasis: b.LawfulBasis, ExpectedRevision: b.Revision,
	}, identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr})
	if err != nil {
		h.receivableError(w, r, err)
		return
	}
	writeJSON(w, 200, view)
}

func (h *Handler) reconcileReceivableReminder(w http.ResponseWriter, r *http.Request) {
	_, actor, workspace, ok := h.txnMutationActor(w, r, "finance_accounts:update")
	if !ok {
		return
	}
	id, err := finance.ParseReceivableID(r.PathValue("receivableId"))
	if err != nil {
		h.receivableError(w, r, identity.ErrNotFound)
		return
	}
	var b reconcileReceivableReminderRequest
	if !decodeTxnBody(w, r, &b) {
		return
	}
	view, err := h.receivables.ReconcileReceivableReminder(r.Context(), actor, workspace, id, finance.ReceivableReminderReconcileInput{Note: b.Note, Confirmed: b.Confirmed}, identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr})
	if err != nil {
		h.receivableError(w, r, err)
		return
	}
	writeJSON(w, 200, view)
}

func (h *Handler) clientReceivableReminders(w http.ResponseWriter, r *http.Request) {
	workspace, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	_, actor, ok := h.txnActor(w, r, workspace, "finance_accounts:read")
	if !ok {
		return
	}
	clientID := clientDetailID(r)
	if clientID == 0 {
		writeProblem(w, http.StatusNotFound, "client-not-found", "The requested client is not available.", requestID(r))
		return
	}
	reminders, err := h.receivables.ListClientReceivableReminders(r.Context(), actor, workspace, int64(clientID))
	if err != nil {
		h.receivableError(w, r, err)
		return
	}
	writeJSON(w, 200, map[string]any{"reminders": reminders})
}

type receivableRequest struct {
	ClientKey     string `json:"clientKey"`
	EngagementKey string `json:"engagementKey"`
	ClientID      int64  `json:"clientId"`
	EngagementID  *int64 `json:"engagementId"`
	Amount        string `json:"amount"`
	Currency      string `json:"currency"`
	IssueOn       string `json:"issueOn"`
	DueOn         string `json:"dueOn"`
	CorrectionOn  string `json:"correctionOn"`
	Reason        string `json:"reason"`
	Cancel        bool   `json:"cancel"`
	Revision      int64  `json:"revision"`
	OperationKey  string `json:"operationKey"`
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
	if b.ClientKey != "" {
		b.ClientID = receivableFilterID(b.ClientKey, clients.ParseClientIDOrZero)
	}
	if b.EngagementKey != "" {
		key := receivableFilterID(b.EngagementKey, engagement.ParseID)
		if key <= 0 {
			h.receivableError(w, r, finance.ErrInvalidInput)
			return
		}
		b.EngagementID = &key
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
