package uiapi

import (
	"errors"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/finance"
)

func (h *Handler) financeObligationsReport(w http.ResponseWriter, r *http.Request) {
	workspace, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	session, actor, ok := h.txnActor(w, r, workspace, "finance_accounts:read")
	if !ok {
		return
	}
	report, err := h.financePosition.Obligations(r.Context(), actor, workspace, r.URL.Query().Get("cutoff"))
	if errors.Is(err, finance.ErrPositionUnresolved) {
		writeProblem(w, http.StatusConflict, "obligations-unresolved", "Historical obligations are unavailable until source dates are resolved.", requestID(r))
		return
	}
	if err != nil {
		h.financeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		finance.ObligationsReport
		Locale string `json:"locale"`
	}{ObligationsReport: report, Locale: txnLocale(h, r, session, workspace)})
}
