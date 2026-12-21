package uiapi

import (
	"errors"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/finance"
)

func (h *Handler) financeComparisonReport(w http.ResponseWriter, r *http.Request) {
	workspace, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	session, actor, ok := h.txnActor(w, r, workspace, "finance_accounts:read")
	if !ok {
		return
	}
	query := r.URL.Query()
	report, err := h.financePosition.Comparison(r.Context(), actor, workspace, query.Get("period"), query.Get("start"), query.Get("end"), query.Get("currency"))
	if errors.Is(err, finance.ErrPositionUnresolved) {
		writeProblem(w, http.StatusConflict, "comparison-unresolved", "Historical comparison is unavailable until source records are resolved.", requestID(r))
		return
	}
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		finance.ComparisonReport
		Locale string `json:"locale"`
	}{ComparisonReport: report, Locale: txnLocale(h, r, session, workspace)})
}
