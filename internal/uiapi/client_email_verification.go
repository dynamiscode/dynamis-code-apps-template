package uiapi

import (
	"context"
	"encoding/json"
	"net/http"

	appclients "example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
)

type clientEmailVerificationService interface {
	EmailVerification(context.Context, identity.Principal, identity.WorkspaceID, appclients.ClientID) (appclients.EmailVerificationStatus, error)
	AttestEmail(context.Context, identity.Principal, identity.WorkspaceID, appclients.ClientID, string) error
	SendEmailVerification(context.Context, identity.Principal, identity.WorkspaceID, appclients.ClientID) error
	CompleteEmailVerification(context.Context, identity.WorkspaceID, string) error
}

func (h *Handler) clientEmailVerificationStatus(w http.ResponseWriter, r *http.Request) {
	service, ok := h.clientDetail.(clientEmailVerificationService)
	if !ok {
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource was not found.", requestID(r))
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
	client := clientDetailID(r)
	principal, ok := h.clientDetailActor(w, r, session, workspace, "clients:read")
	if !ok {
		return
	}
	status, err := service.EmailVerification(r.Context(), principal, workspace, client)
	if err != nil {
		h.clientDetailProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (h *Handler) clientEmailVerificationAction(w http.ResponseWriter, r *http.Request) {
	service, ok := h.clientDetail.(clientEmailVerificationService)
	if !ok {
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource was not found.", requestID(r))
		return
	}
	principal, workspace, client, ok := h.clientDetailMutation(w, r, "client_email_verification:manage")
	if !ok {
		return
	}
	var err error
	switch r.PathValue("action") {
	case "send":
		err = service.SendEmailVerification(r.Context(), principal, workspace, client)
	case "attest":
		var input struct {
			Evidence string `json:"evidence"`
		}
		if !h.decodeInvitationBody(w, r, &input) {
			return
		}
		err = service.AttestEmail(r.Context(), principal, workspace, client, input.Evidence)
	default:
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource was not found.", requestID(r))
		return
	}
	if err != nil {
		writeProblem(w, http.StatusUnprocessableEntity, "verification-unavailable", "Unable to complete verification. Check the information and try again.", requestID(r))
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Completed bool `json:"completed"`
	}{true})
}

func (h *Handler) completeClientEmailVerification(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	service, ok := h.clientDetail.(clientEmailVerificationService)
	workspace, parseErr := identity.ParseWorkspaceID(r.PathValue("workspaceId"))
	var input struct {
		Code string `json:"code"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	decodeErr := decoder.Decode(&input)
	if !ok || parseErr != nil || decodeErr != nil || service.CompleteEmailVerification(r.Context(), workspace, input.Code) != nil {
		writeProblem(w, http.StatusUnprocessableEntity, "verification-unavailable", "The code could not be verified. Request another code and try again.", requestID(r))
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Verified bool `json:"verified"`
	}{true})
}
