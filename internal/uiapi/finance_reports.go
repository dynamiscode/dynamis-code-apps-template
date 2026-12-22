package uiapi

import (
	"context"
	"errors"
	"mime"
	"net/http"
	"strconv"

	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/reporting"
)

type financeReportService interface {
	ReportView(context.Context, identity.Principal, identity.WorkspaceID, string, finance.ReportRequest) (reporting.Table, error)
}

type inventoryReportService interface {
	CurrentInventoryReport(context.Context, identity.Principal, identity.WorkspaceID, string) (reporting.Table, error)
}

func WithFinanceReports(service financeReportService) Option {
	return func(h *Handler) { h.financeReports = service }
}

func financeReportPermissions(report string) []identity.Permission {
	switch report {
	case finance.ReportCurrentInventory:
		return []identity.Permission{"inventory:read", "catalog_entries:read", "prices:read", "currencies:read"}
	case finance.ReportPayments:
		return []identity.Permission{"finance_accounts:read", "currencies:read"}
	case finance.ReportExpenses, finance.ReportSupplierBills:
		return []identity.Permission{"payables:read", "suppliers:read", "currencies:read", "expense_categories:read"}
	case finance.ReportUpcomingObligations:
		return []identity.Permission{"finance_accounts:read", "payables:read", "suppliers:read", "currencies:read", "expense_categories:read"}
	case finance.ReportLedgerMovements, finance.ReportCashClosing:
		return []identity.Permission{"finance_accounts:read"}
	default:
		return []identity.Permission{"finance_accounts:read"}
	}
}

func (h *Handler) financeReportActor(w http.ResponseWriter, r *http.Request, workspace identity.WorkspaceID, report string) (identity.Session, identity.Principal, bool) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return identity.Session{}, identity.Principal{}, false
	}
	var actor identity.Principal
	for _, permission := range financeReportPermissions(report) {
		next, err := h.identity.Authorize(r.Context(), session.UserID, workspace, permission)
		if err != nil {
			writeProblem(w, http.StatusForbidden, "report-denied", "The requested report or export is not available with current access.", requestID(r))
			return identity.Session{}, identity.Principal{}, false
		}
		actor = next
	}
	return session, actor, true
}

func (h *Handler) financeReportLoad(w http.ResponseWriter, r *http.Request, workspace identity.WorkspaceID, report string) (identity.Session, identity.Principal, reporting.Table, bool) {
	if report == finance.ReportCurrentInventory && h.inventoryReports == nil {
		writeProblem(w, http.StatusNotFound, "report-not-found", "The requested report is not available.", requestID(r))
		return identity.Session{}, identity.Principal{}, reporting.Table{}, false
	}
	session, actor, ok := h.financeReportActor(w, r, workspace, report)
	if !ok {
		return identity.Session{}, identity.Principal{}, reporting.Table{}, false
	}
	query := r.URL.Query()
	if report == finance.ReportCurrentInventory {
		table, err := h.inventoryReports.CurrentInventoryReport(r.Context(), actor, workspace, query.Get("order"))
		if err != nil {
			h.reportError(w, r, err)
			return identity.Session{}, identity.Principal{}, reporting.Table{}, false
		}
		return session, actor, table, true
	}
	if h.financeReports == nil {
		writeProblem(w, http.StatusNotFound, "report-not-found", "The requested report is not available.", requestID(r))
		return identity.Session{}, identity.Principal{}, reporting.Table{}, false
	}
	request := finance.ReportRequest{
		From:    query.Get("from"),
		To:      query.Get("to"),
		Cutoff:  query.Get("cutoff"),
		Period:  query.Get("period"),
		Start:   query.Get("start"),
		End:     query.Get("end"),
		Support: query.Get("support"),
		Order:   query.Get("order"),
	}
	if raw := query.Get("accountId"); raw != "" {
		account, err := finance.ParseAccountID(raw)
		if err != nil {
			h.reportError(w, r, finance.ErrInvalidInput)
			return identity.Session{}, identity.Principal{}, reporting.Table{}, false
		}
		request.AccountID = account
	}
	table, err := h.financeReports.ReportView(r.Context(), actor, workspace, report, request)
	if err != nil {
		h.reportError(w, r, err)
		return identity.Session{}, identity.Principal{}, reporting.Table{}, false
	}
	return session, actor, table, true
}

func (h *Handler) financeReport(w http.ResponseWriter, r *http.Request) {
	workspace, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	report := r.PathValue("report")
	session, _, table, ok := h.financeReportLoad(w, r, workspace, report)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"report":      table.Report,
		"title":       table.Title,
		"scope":       table.Scope,
		"role":        table.Role,
		"generatedAt": table.GeneratedAt,
		"columns":     table.Columns,
		"rows":        table.Rows,
		"totalRows":   len(table.Rows),
		"locale":      txnLocale(h, r, session, workspace),
	})
}

func (h *Handler) financeReportExport(w http.ResponseWriter, r *http.Request) {
	workspace, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	report := r.PathValue("report")
	_, _, table, ok := h.financeReportLoad(w, r, workspace, report)
	if !ok {
		return
	}
	encoded, err := reporting.CSV(table)
	if err != nil {
		h.reportError(w, r, err)
		return
	}
	filename := table.Report + ".csv"
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filename}))
	w.Header().Set("Content-Length", strconv.Itoa(len(encoded)))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Report-Role", table.Role)
	w.Header().Set("X-Report-Report", table.Report)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(encoded)
}

func (h *Handler) reportError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, identity.ErrForbidden), errors.Is(err, identity.ErrInvalidToken):
		writeProblem(w, http.StatusForbidden, "report-denied", "The requested report or export is not available with current access.", requestID(r))
	case errors.Is(err, identity.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "report-not-found", "The requested report or export filter is not available.", requestID(r))
	case errors.Is(err, finance.ErrInvalidInput), errors.Is(err, reporting.ErrInvalid):
		writeProblem(w, http.StatusUnprocessableEntity, "report-invalid", "Check the report filters and ordering.", requestID(r))
	case errors.Is(err, reporting.ErrTooManyRows):
		writeProblem(w, http.StatusConflict, "report-limit", "The report exceeds the 10,000 row limit. Narrow the filters.", requestID(r))
	case errors.Is(err, reporting.ErrTooLarge):
		writeProblem(w, http.StatusConflict, "report-limit", "The CSV export exceeds the 10 MiB limit. Narrow the filters.", requestID(r))
	case errors.Is(err, finance.ErrPositionUnresolved), errors.Is(err, finance.ErrConflict), errors.Is(err, reporting.ErrUnresolved):
		writeProblem(w, http.StatusConflict, "report-unresolved", "The report is unavailable until its sources can be resolved safely.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "report-failed", "The requested report or export is unavailable.", requestID(r))
	}
}
