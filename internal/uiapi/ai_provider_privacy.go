package uiapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/workspaceai"
)

type aiProviderPrivacyService interface {
	ListProviderPrivacy(context.Context, identity.Principal, identity.WorkspaceID) ([]workspaceai.ProviderPrivacyReview, error)
	SaveProviderPrivacy(context.Context, identity.Principal, identity.WorkspaceID, workspaceai.ProviderPrivacyInput) error
}

func (h *Handler) workspaceAIProviderPrivacy(w http.ResponseWriter, r *http.Request) {
	service, ok := h.ai.(aiProviderPrivacyService)
	if !ok {
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource was not found.", requestID(r))
		return
	}
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	if r.Method == http.MethodPost && !h.accountCSRF(w, r, session) {
		return
	}
	principal, ok := h.authorizeAIOwner(w, r, session, workspaceID)
	if !ok {
		return
	}
	if r.Method == http.MethodPost {
		var input workspaceai.ProviderPrivacyInput
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&input); err != nil {
			writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
			return
		}
		if err := service.SaveProviderPrivacy(r.Context(), principal, workspaceID, input); err != nil {
			var invalid *workspaceai.InvalidError
			switch {
			case errors.As(err, &invalid):
				writeAIProblem(w, r, http.StatusUnprocessableEntity, "ai-provider-privacy-invalid", "Review the selected connection, model and non-secret evidence reference.", invalid.Fields)
			case errors.Is(err, workspaceai.ErrInvalidInput), errors.Is(err, workspaceai.ErrProviderPrivacyReview):
				writeProblem(w, http.StatusUnprocessableEntity, "ai-provider-privacy-invalid", "Review the selected connection, model and non-secret evidence reference.", requestID(r))
			case errors.Is(err, identity.ErrForbidden):
				writeProblem(w, http.StatusForbidden, "ai-owner-denied", "Only a workspace owner can review provider privacy.", requestID(r))
			default:
				writeProblem(w, http.StatusInternalServerError, "ai-provider-privacy-unavailable", "The privacy review could not be saved.", requestID(r))
			}
			return
		}
	}
	reviews, err := service.ListProviderPrivacy(r.Context(), principal, workspaceID)
	if err != nil {
		if errors.Is(err, identity.ErrForbidden) {
			writeProblem(w, http.StatusForbidden, "ai-owner-denied", "Only a workspace owner can review provider privacy.", requestID(r))
			return
		}
		writeProblem(w, http.StatusInternalServerError, "ai-provider-privacy-unavailable", "The privacy reviews could not be loaded.", requestID(r))
		return
	}
	if reviews == nil {
		reviews = []workspaceai.ProviderPrivacyReview{}
	}
	writeJSON(w, http.StatusOK, struct {
		Reviews []workspaceai.ProviderPrivacyReview `json:"reviews"`
	}{reviews})
}
