package uiapi

import (
	"context"
	"errors"
	"net/http"

	appclients "example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
)

type clientOnboardingService interface {
	Onboarding(context.Context, identity.Principal, identity.WorkspaceID, appclients.ClientID) (appclients.OnboardingState, error)
	ChangeOnboarding(context.Context, identity.Principal, identity.WorkspaceID, appclients.ClientID, appclients.OnboardingInput, identity.AuditContext) error
}

func (h *Handler) addClientOnboarding(w http.ResponseWriter, r *http.Request) {
	service, ok := h.clientDetail.(clientOnboardingService)
	if !ok {
		http.NotFound(w, r)
		return
	}
	principal, workspaceID, clientID, ok := h.clientDetailMutation(w, r, "onboarding:update")
	if !ok {
		return
	}
	var input struct {
		Action            string `json:"action"`
		EvidenceType      string `json:"evidenceType"`
		EvidenceReference string `json:"evidenceReference"`
		EngagementID      string `json:"engagementId"`
		Confirm           bool   `json:"confirm"`
	}
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	if input.Action == "activate" && !input.Confirm {
		writeProblem(w, http.StatusUnprocessableEntity, "onboarding-confirm", "Confirm activation before continuing.", requestID(r))
		return
	}
	err := service.ChangeOnboarding(r.Context(), principal, workspaceID, clientID, appclients.OnboardingInput{Action: input.Action, EvidenceType: input.EvidenceType, EvidenceReference: input.EvidenceReference, EngagementID: input.EngagementID}, identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr})
	if errors.Is(err, appclients.ErrOnboardingBlocked) {
		writeProblem(w, http.StatusConflict, "onboarding-blocked", "The prerequisites or evidence changed. Review the checklist and try again.", requestID(r))
		return
	}
	if err != nil {
		h.clientDetailProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"saved": true})
}
