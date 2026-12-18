package uiapi

import (
	"context"
	"net/http"

	appclients "example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
)

type customerGrantService interface {
	CustomerGrantStatus(context.Context, identity.Principal, identity.WorkspaceID, appclients.ClientID) (appclients.CustomerGrantStatus, error)
	IssueCustomerGrant(context.Context, identity.Principal, identity.WorkspaceID, appclients.ClientID, string) (appclients.CustomerGrantInvitation, error)
	RevokeCustomerGrant(context.Context, identity.Principal, identity.WorkspaceID, appclients.ClientID) error
	ReviewCustomerGrant(context.Context, identity.UserID, string) (appclients.CustomerGrantReview, error)
	AcceptCustomerGrant(context.Context, identity.UserID, string) error
}

func (h *Handler) customerGrantStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	service, ok := h.clientDetail.(customerGrantService)
	if !ok {
		writeProblem(w, 404, "not-found", "The requested resource was not found.", requestID(r))
		return
	}
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspace, ok := txnWorkspaceID(w, r)
	if !ok {
		return
	}
	actor, ok := h.clientDetailActor(w, r, session, workspace, "clients:read")
	if !ok {
		return
	}
	result, err := service.CustomerGrantStatus(r.Context(), actor, workspace, clientDetailID(r))
	if err != nil {
		h.clientDetailProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (h *Handler) customerGrantAction(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	service, ok := h.clientDetail.(customerGrantService)
	if !ok {
		writeProblem(w, 404, "not-found", "The requested resource was not found.", requestID(r))
		return
	}
	actor, workspace, client, ok := h.clientDetailMutation(w, r, "customer_grants:manage")
	if !ok {
		return
	}
	switch r.PathValue("action") {
	case "issue":
		var input struct {
			Evidence string `json:"evidence"`
		}
		if !h.decodeInvitationBody(w, r, &input) {
			return
		}
		result, err := service.IssueCustomerGrant(r.Context(), actor, workspace, client, input.Evidence)
		if err != nil {
			writeProblem(w, 422, "grant-unavailable", "The customer link could not be created.", requestID(r))
			return
		}
		writeJSON(w, 200, result)
	case "revoke":
		if err := service.RevokeCustomerGrant(r.Context(), actor, workspace, client); err != nil {
			writeProblem(w, 422, "grant-unavailable", "The customer link could not be revoked.", requestID(r))
			return
		}
		writeJSON(w, 200, struct {
			Revoked bool `json:"revoked"`
		}{true})
	default:
		writeProblem(w, 404, "not-found", "The requested resource was not found.", requestID(r))
	}
}

func (h *Handler) customerGrantCustomerAction(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	service, ok := h.clientDetail.(customerGrantService)
	if !ok {
		writeProblem(w, 404, "not-found", "The requested resource was not found.", requestID(r))
		return
	}
	session, ok := h.accountSession(w, r)
	if !ok || !h.accountCSRF(w, r, session) {
		return
	}
	var input struct {
		Code string `json:"code"`
	}
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	switch r.PathValue("action") {
	case "review":
		result, err := service.ReviewCustomerGrant(r.Context(), session.UserID, input.Code)
		if err == nil {
			writeJSON(w, 200, result)
			return
		}
	case "accept":
		if service.AcceptCustomerGrant(r.Context(), session.UserID, input.Code) == nil {
			writeJSON(w, 200, struct {
				Accepted bool `json:"accepted"`
			}{true})
			return
		}
	default:
		writeProblem(w, 404, "not-found", "The requested resource was not found.", requestID(r))
		return
	}
	writeProblem(w, 422, "grant-unavailable", "The customer link is unavailable. Ask staff for a new link.", requestID(r))
}
