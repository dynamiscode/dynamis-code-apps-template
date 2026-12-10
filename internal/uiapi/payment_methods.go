package uiapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

// paymentMethodService is the slice of the legacy transactions service the
// private UI adapter drives. The service re-authorizes every operation
// (read/create/update, plus the transactions feature on saves) inside its
// transaction, so the BFF session + CSRF + exact-origin checks only replace
// the legacy browser form nonce.
type paymentMethodService interface {
	ListMethods(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) ([]transactions.Method, error)
	SaveMethod(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, id, name string, enabled bool) (transactions.Method, error)
}

const (
	permissionPaymentMethodsRead   identity.Permission = "payment_methods:read"
	permissionPaymentMethodsCreate identity.Permission = "payment_methods:create"
	permissionPaymentMethodsUpdate identity.Permission = "payment_methods:update"
)

type paymentMethodsContextJSON struct {
	WorkspaceID int64                 `json:"workspaceId"`
	CanRead     bool                  `json:"canRead"`
	CanCreate   bool                  `json:"canCreate"`
	CanUpdate   bool                  `json:"canUpdate"`
	Methods     []transactions.Method `json:"methods"`
}

type savePaymentMethodInput struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
}

type savePaymentMethodResultJSON struct {
	// Method is null for blind writers (create/update without read): the
	// service conceals the outcome exactly like the legacy page.
	Method *transactions.Method `json:"method"`
}

func (h *Handler) paymentMethodProblem(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, transactions.ErrLastMethod):
		writeProblem(w, http.StatusUnprocessableEntity, "payment-method-last-enabled", "Enable another payment method before disabling this one.", requestID(r))
	case errors.Is(err, transactions.ErrInvalidInput):
		writeProblem(w, http.StatusUnprocessableEntity, "payment-method-invalid", "Enter a unique payment method name of at most 64 characters.", requestID(r))
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "payment-method-denied", "The requested payment method action is not available.", requestID(r))
	case errors.Is(err, identity.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "payment-method-not-found", "The payment method was not found.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "payment-method-failed", "Unable to complete the payment method request.", requestID(r))
	}
}

func parsePaymentMethodWorkspaceID(w http.ResponseWriter, r *http.Request) (identity.WorkspaceID, bool) {
	parsed, err := strconv.ParseInt(r.PathValue("workspaceId"), 10, 64)
	if err != nil || parsed <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.", requestID(r))
		return 0, false
	}
	return identity.WorkspaceID(parsed), true
}

func (h *Handler) paymentMethodActor(w http.ResponseWriter, r *http.Request, session identity.Session, workspaceID identity.WorkspaceID, permission identity.Permission) (identity.Principal, bool) {
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, permission)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
		return identity.Principal{}, false
	}
	return principal, true
}

// workspacePaymentMethods serves the legacy payment-methods read: readers
// see every method, creators without read see the page with no list, and
// anyone else (including update-only, matching the legacy page) is denied.
func (h *Handler) workspacePaymentMethods(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parsePaymentMethodWorkspaceID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	var principal identity.Principal
	canRead, canCreate, canUpdate := false, false, false
	for _, fact := range []struct {
		permission identity.Permission
		grant      *bool
	}{
		{permissionPaymentMethodsRead, &canRead},
		{permissionPaymentMethodsCreate, &canCreate},
		{permissionPaymentMethodsUpdate, &canUpdate},
	} {
		if authorized, err := h.identity.Authorize(ctx, session.UserID, workspaceID, fact.permission); err == nil {
			*fact.grant = true
			principal = authorized
		}
	}
	if !canRead && !canCreate {
		writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
		return
	}
	methods := []transactions.Method{}
	if canRead {
		listed, err := h.paymentMethods.ListMethods(ctx, principal, workspaceID)
		if err != nil {
			h.paymentMethodProblem(w, r, err)
			return
		}
		methods = listed
	}
	writeJSON(w, http.StatusOK, paymentMethodsContextJSON{
		WorkspaceID: int64(workspaceID),
		CanRead:     canRead, CanCreate: canCreate, CanUpdate: canUpdate,
		Methods: methods,
	})
}

// saveWorkspacePaymentMethod creates a method when the body id is empty,
// otherwise renames and enables/disables it, mirroring the legacy form.
// The transactions service enforces the last-enabled rule; blind writers
// (no payment_methods:read) get the same concealed success the legacy
// page returned (method is null).
func (h *Handler) saveWorkspacePaymentMethod(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	workspaceID, ok := parsePaymentMethodWorkspaceID(w, r)
	if !ok {
		return
	}
	var input savePaymentMethodInput
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	permission := permissionPaymentMethodsUpdate
	if input.ID == "" {
		permission = permissionPaymentMethodsCreate
	}
	principal, ok := h.paymentMethodActor(w, r, session, workspaceID, permission)
	if !ok {
		return
	}
	saved, err := h.paymentMethods.SaveMethod(r.Context(), principal, workspaceID, input.ID, input.Name, input.Enabled)
	if err != nil {
		h.paymentMethodProblem(w, r, err)
		return
	}
	if saved.ID == "" {
		writeJSON(w, http.StatusOK, savePaymentMethodResultJSON{})
		return
	}
	status := http.StatusOK
	if input.ID == "" {
		status = http.StatusCreated
	}
	writeJSON(w, status, savePaymentMethodResultJSON{Method: &saved})
}
