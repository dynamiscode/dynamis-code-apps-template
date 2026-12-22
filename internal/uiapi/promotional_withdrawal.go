package uiapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	appclients "example.com/dynamis-code/apps-template/internal/clients"
)

type promotionalWithdrawalService interface {
	WithdrawPromotionalPermission(context.Context, string) error
}

// withdrawPromotionalPermission is the no-login BFF endpoint for a capability
// link token submitted only in an explicit POST body. Invalid, repeated,
// stale, and changed-address tokens all return the same generic outcome.
func (h *Handler) withdrawPromotionalPermission(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	service, ok := h.clientDetail.(promotionalWithdrawalService)
	if !ok {
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource was not found.", requestID(r))
		return
	}
	var input struct {
		Token string `json:"token"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-withdrawal-request", "The request could not be processed.", requestID(r))
		return
	}
	if err := service.WithdrawPromotionalPermission(r.Context(), input.Token); err != nil && !errors.Is(err, appclients.ErrPromotionalWithdrawal) {
		writeProblem(w, http.StatusServiceUnavailable, "withdrawal-unavailable", "The request could not be completed.", requestID(r))
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Accepted bool `json:"accepted"`
	}{true})
}
