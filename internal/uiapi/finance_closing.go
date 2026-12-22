package uiapi

import (
	"errors"
	"net/http"
	"strconv"

	"example.com/dynamis-code/apps-template/internal/finance"
)

func (h *Handler) financeClosingReport(w http.ResponseWriter, r *http.Request) {
	workspace, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	session, actor, ok := h.txnActor(w, r, workspace, "finance_accounts:read")
	if !ok {
		return
	}
	query := r.URL.Query()
	if query.Get("choices") == "1" {
		page := 1
		if raw := query.Get("page"); raw != "" {
			var err error
			page, err = strconv.Atoi(raw)
			if err != nil || page < 1 || page > 10000 {
				h.financeError(w, r, finance.ErrInvalidInput)
				return
			}
		}
		accounts, err := h.financePosition.ClosingAccountChoices(r.Context(), actor, workspace, query.Get("archived") == "1", page)
		if err != nil {
			h.financeError(w, r, err)
			return
		}
		hasNext := len(accounts) > 50
		if hasNext {
			accounts = accounts[:50]
		}
		writeJSON(w, http.StatusOK, map[string]any{"accounts": accounts, "hasNext": hasNext, "locale": txnLocale(h, r, session, workspace)})
		return
	}
	account, err := finance.ParseAccountID(query.Get("accountId"))
	if err != nil {
		h.financeError(w, r, finance.ErrInvalidInput)
		return
	}
	report, err := h.financePosition.Closing(r.Context(), actor, workspace, account, query.Get("period"), query.Get("start"), query.Get("end"))
	if errors.Is(err, finance.ErrPositionUnresolved) {
		writeProblem(w, http.StatusConflict, "closing-unresolved", "Historical closing is unavailable until source dates are resolved.", requestID(r))
		return
	}
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		finance.ClosingReport
		Locale string `json:"locale"`
	}{ClosingReport: report, Locale: txnLocale(h, r, session, workspace)})
}
