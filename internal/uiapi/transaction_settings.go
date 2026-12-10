package uiapi

import (
	"context"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

// transactionSettingsService is the slice of the legacy transactions
// service the settings registration is composed from. The overview read
// itself derives its facts from identity (Authorize + FeatureAvailable),
// exactly as the legacy page derives them from the session principal.
type transactionSettingsService interface {
	Categories(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) ([]transactions.Category, error)
	ListMethods(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) ([]transactions.Method, error)
}

type transactionSettingsJSON struct {
	WorkspaceID         int64  `json:"workspaceId"`
	WorkspaceName       string `json:"workspaceName"`
	TransactionsEnabled bool   `json:"transactionsEnabled"`
	CanReadMethods      bool   `json:"canReadMethods"`
	CanCreateMethod     bool   `json:"canCreateMethod"`
	CanUpdateMethod     bool   `json:"canUpdateMethod"`
	CanReadCategories   bool   `json:"canReadCategories"`
	CanCreateCategory   bool   `json:"canCreateCategory"`
	CanUpdateCategory   bool   `json:"canUpdateCategory"`
	CanArchiveCategory  bool   `json:"canArchiveCategory"`
}

// workspaceTransactionSettings serves the legacy transaction-settings
// overview: any one of the seven payment-method / expense-category
// permissions opens the page; a workspace member without any is 403, a
// non-member conceals as 404. Feature availability (the "transactions"
// managed feature) is rechecked here and reported as a fact, never
// inferred from the browser's shell context.
func (h *Handler) workspaceTransactionSettings(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseWebhookWorkspaceID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	result := transactionSettingsJSON{WorkspaceID: int64(workspaceID)}
	grants := []struct {
		permission identity.Permission
		target     *bool
	}{
		{"payment_methods:read", &result.CanReadMethods},
		{"payment_methods:create", &result.CanCreateMethod},
		{"payment_methods:update", &result.CanUpdateMethod},
		{"expense_categories:read", &result.CanReadCategories},
		{"expense_categories:create", &result.CanCreateCategory},
		{"expense_categories:update", &result.CanUpdateCategory},
		{"expense_categories:archive", &result.CanArchiveCategory},
	}
	any := false
	for _, grant := range grants {
		if _, err := h.identity.Authorize(ctx, session.UserID, workspaceID, grant.permission); err == nil {
			*grant.target = true
			any = true
		}
	}
	// Membership first: a restricted "transactions" feature strips the
	// transaction permissions themselves, so the feature fact must be
	// read before the permission gate can tell disabled from denied.
	if !any && !h.workspaceExportIsMember(r, session.UserID, workspaceID) {
		writeProblem(w, http.StatusNotFound, "transaction-settings-not-found", "The requested transaction settings are not available.", requestID(r))
		return
	}
	enabled, err := h.identity.FeatureAvailable(ctx, workspaceID, "transactions")
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "transaction-settings-failed", "Unable to load transaction settings.", requestID(r))
		return
	}
	result.TransactionsEnabled = enabled
	if enabled && !any {
		writeProblem(w, http.StatusForbidden, "transaction-settings-denied", "The requested transaction settings are not available.", requestID(r))
		return
	}
	if workspaces, listErr := h.identity.ListWorkspaces(ctx, session.UserID); listErr == nil {
		for _, workspace := range workspaces {
			if workspace.ID == workspaceID {
				result.WorkspaceName = workspace.Name
			}
		}
	}
	writeJSON(w, http.StatusOK, result)
}
