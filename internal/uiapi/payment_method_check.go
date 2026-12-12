package uiapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"unicode/utf8"

	"example.com/dynamis-code/apps-template/internal/identity"
)

// paymentMethodNamePeekService is asserted locally so the peek stays
// unavailable (404) when the composed service predates it, without
// widening the paymentMethodService slice other operations use.
type paymentMethodNamePeekService interface {
	PaymentMethodNameAvailable(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, name string, excludeID string) (bool, error)
}

// paymentMethodCheckInput is the peek body for the payment-method
// create form. id optionally names the method being edited; it does not
// count as a duplicate of itself, mirroring save.
type paymentMethodCheckInput struct {
	Name string `json:"name"`
	ID   string `json:"id,omitempty"`
}

type paymentMethodCheckJSON struct {
	Name      string `json:"name"`
	Available bool   `json:"available"`
}

func writePaymentMethodCheckFields(w http.ResponseWriter, r *http.Request, fields map[string]string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(http.StatusUnprocessableEntity)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"type": "urn:dynamis-code:problem:payment-method-invalid", "title": http.StatusText(http.StatusUnprocessableEntity),
		"status": http.StatusUnprocessableEntity, "detail": "Check the highlighted fields, then try again.",
		"instance": "urn:request:" + requestID(r), "code": "payment-method-invalid", "requestId": requestID(r),
		"fields": fields,
	})
}

// checkWorkspacePaymentMethod is the advisory peek behind the
// payment-method create form's async validation: session + CSRF +
// payment_methods:create (update when id names an edit), exactly like
// the save it previews, but it creates, seeds, and audits nothing and
// returns no method id. available=false means a method already has the
// display name (disabled methods count, as on save). Save stays
// authoritative because the peek can race a concurrent save.
func (h *Handler) checkWorkspacePaymentMethod(w http.ResponseWriter, r *http.Request) {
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
	var input paymentMethodCheckInput
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	name := strings.TrimSpace(input.Name)
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > 64 {
		writePaymentMethodCheckFields(w, r, map[string]string{"name": "Enter a unique payment method name of at most 64 characters."})
		return
	}
	permission := permissionPaymentMethodsCreate
	if input.ID != "" {
		permission = permissionPaymentMethodsUpdate
	}
	principal, ok := h.paymentMethodActor(w, r, session, workspaceID, permission)
	if !ok {
		return
	}
	peek, ok := h.paymentMethods.(paymentMethodNamePeekService)
	if !ok {
		h.paymentMethodProblem(w, r, identity.ErrNotFound)
		return
	}
	available, err := peek.PaymentMethodNameAvailable(r.Context(), principal, workspaceID, name, input.ID)
	if err != nil {
		h.paymentMethodProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, paymentMethodCheckJSON{Name: name, Available: available})
}
