package uiapi

import "net/http"

// TransactionsSettingsRoutes registers the Transactions capability's settings HTTP routes.
var TransactionsSettingsRoutes = SettingsRouteSet{
	ID:       "transactions",
	Register: registerTransactionsSettingsRoutes,
}

func init() { registerDefaultSettingsRouteSet(TransactionsSettingsRoutes) }

func registerTransactionsSettingsRoutes(mux *http.ServeMux, h *Handler) {
	if h.transactionSettings != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/transactions", h.workspaceTransactionSettings)
	}
	if h.expenseCategories != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/transactions/categories", h.expenseCategoriesContext)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/transactions/categories", h.createExpenseCategory)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/transactions/categories/{categoryId}/rename", h.renameExpenseCategory)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/transactions/categories/{categoryId}/archive", h.archiveExpenseCategory)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/transactions/categories/check", h.checkExpenseCategory)
	}
	if h.paymentMethods != nil {
		mux.HandleFunc("GET "+prefix+"/workspaces/{workspaceId}/settings/transactions/payment-methods", h.workspacePaymentMethods)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/transactions/payment-methods", h.saveWorkspacePaymentMethod)
		mux.HandleFunc("POST "+prefix+"/workspaces/{workspaceId}/settings/transactions/payment-methods/check", h.checkWorkspacePaymentMethod)
	}
}
