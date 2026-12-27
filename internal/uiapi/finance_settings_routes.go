package uiapi

import "net/http"

// FinanceSettingsRoutes registers the Finance capability's settings HTTP routes.
var FinanceSettingsRoutes = SettingsRouteSet{
	ID:       "finance",
	Register: registerFinanceSettingsRoutes,
}

func init() { registerDefaultSettingsRouteSet(FinanceSettingsRoutes) }

func registerFinanceSettingsRoutes(mux *http.ServeMux, h *Handler) {
	if h.receivables != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/receivable-reminders", h.receivableReminderSettings)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/receivable-reminders", h.saveReceivableReminderSettings)
	}
	if h.financeStripe != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/stripe", h.stripeContext)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/stripe", h.stripeConnect)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/stripe/disconnect", h.stripeDisconnect)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/stripe/reviews/{reviewId}/reconcile", h.stripeReconcile)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/stripe/reviews/{reviewId}/match", h.stripeMatchReview)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/stripe/review-evidence", h.stripeReviewEvidence)
	}
}
