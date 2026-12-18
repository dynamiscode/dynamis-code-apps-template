package uiapi

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"

	"example.com/dynamis-code/apps-template/internal/finance"
	"example.com/dynamis-code/apps-template/internal/identity"
)

type stripeService interface {
	Connect(context.Context, identity.Principal, identity.WorkspaceID, finance.StripeConnectInput) (finance.StripeConnection, error)
	Disconnect(context.Context, identity.Principal, identity.WorkspaceID) error
	Connection(context.Context, identity.Principal, identity.WorkspaceID) (finance.StripeConnection, error)
	Reviews(context.Context, identity.Principal, identity.WorkspaceID, int) ([]finance.StripeReview, error)
	Reconcile(context.Context, identity.Principal, identity.WorkspaceID, int64, string, string) error
}

func WithStripe(service stripeService) Option {
	return func(h *Handler) { h.financeStripe = service }
}

func (h *Handler) stripeError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "stripe-denied", "Stripe information is not available.", requestID(r))
	case errors.Is(err, sql.ErrNoRows):
		writeProblem(w, http.StatusNotFound, "stripe-not-found", "The review was not found.", requestID(r))
	case errors.Is(err, finance.ErrConflict):
		writeProblem(w, http.StatusConflict, "stripe-conflict", "The connection changed. Review it and try again.", requestID(r))
	case errors.Is(err, finance.ErrStripeInvalid), errors.Is(err, finance.ErrInvalidInput):
		writeProblem(w, http.StatusUnprocessableEntity, "stripe-invalid", "Check the Stripe details and try again.", requestID(r))
	default:
		writeProblem(w, http.StatusServiceUnavailable, "stripe-unavailable", "Stripe information is unavailable. Review the current state before retrying.", requestID(r))
	}
}

func (h *Handler) stripeContext(w http.ResponseWriter, r *http.Request) {
	workspace, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	session, actor, ok := h.txnActor(w, r, workspace, "finance_accounts:read")
	if !ok {
		return
	}
	page := 1
	if raw := r.URL.Query().Get("page"); raw != "" {
		var err error
		page, err = strconv.Atoi(raw)
		if err != nil || page < 1 || page > 10000 {
			h.stripeError(w, r, finance.ErrInvalidInput)
			return
		}
	}
	reviews, err := h.financeStripe.Reviews(r.Context(), actor, workspace, page)
	if err != nil {
		h.stripeError(w, r, err)
		return
	}
	hasNext := len(reviews) > 50
	if hasNext {
		reviews = reviews[:50]
	}
	manager, manageErr := h.identity.Authorize(r.Context(), session.UserID, workspace, "webhooks:manage")
	if manageErr != nil && !errors.Is(manageErr, identity.ErrForbidden) {
		h.stripeError(w, r, manageErr)
		return
	}
	connection := finance.StripeConnection{}
	if manageErr == nil {
		connection, manageErr = h.financeStripe.Connection(r.Context(), manager, workspace)
		if manageErr != nil && !errors.Is(manageErr, identity.ErrForbidden) {
			h.stripeError(w, r, manageErr)
			return
		}
	}
	_, reconcileErr := h.identity.Authorize(r.Context(), session.UserID, workspace, "finance_accounts:update")
	if reconcileErr != nil && !errors.Is(reconcileErr, identity.ErrForbidden) {
		h.stripeError(w, r, reconcileErr)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"connection": map[string]any{"connected": connection.Active, "accountId": connection.AccountID, "environment": connection.Environment}, "reviews": reviews, "canManage": manageErr == nil, "canRead": true, "canReconcile": reconcileErr == nil, "page": page, "hasNext": hasNext})
}

func (h *Handler) stripeConnect(w http.ResponseWriter, r *http.Request) {
	_, actor, workspace, ok := h.txnMutationActor(w, r, "webhooks:manage")
	if !ok {
		return
	}
	var input finance.StripeConnectInput
	if !decodeTxnBody(w, r, &input) {
		return
	}
	result, err := h.financeStripe.Connect(r.Context(), actor, workspace, input)
	if err != nil {
		h.stripeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"endpointToken": result.EndpointToken})
}

func (h *Handler) stripeDisconnect(w http.ResponseWriter, r *http.Request) {
	_, actor, workspace, ok := h.txnMutationActor(w, r, "webhooks:manage")
	if !ok {
		return
	}
	if err := h.financeStripe.Disconnect(r.Context(), actor, workspace); err != nil {
		h.stripeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) stripeReconcile(w http.ResponseWriter, r *http.Request) {
	_, actor, workspace, ok := h.txnMutationActor(w, r, "finance_accounts:update")
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PathValue("reviewId"), 10, 64)
	if err != nil || id <= 0 {
		h.stripeError(w, r, finance.ErrInvalidInput)
		return
	}
	var input struct {
		Status string `json:"status"`
		Note   string `json:"note"`
	}
	if !decodeTxnBody(w, r, &input) {
		return
	}
	if err := h.financeStripe.Reconcile(r.Context(), actor, workspace, id, input.Status, input.Note); err != nil {
		h.stripeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
