package uiapi

import (
	"net/http"
	"net/mail"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
)

// workspaceInvitationCheckInput is the peek body for the invitation create
// form. replaceInvitationId mirrors create: that invitation does not count
// as a duplicate.
type workspaceInvitationCheckInput struct {
	Email               string `json:"email"`
	ReplaceInvitationID string `json:"replaceInvitationId,omitempty"`
}

type workspaceInvitationCheckJSON struct {
	Email     string `json:"email"`
	Available bool   `json:"available"`
}

// checkWorkspaceInvitation is the advisory peek behind the create form's
// async validation: session + CSRF + invitations:create, exactly like
// create, but it creates, expires, and audits nothing and returns no
// invitation id or secret. available=false means an active invitation
// already exists for the email; create stays authoritative (409
// invitation-active) because the peek can race a concurrent create.
func (h *Handler) checkWorkspaceInvitation(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	workspaceID, ok := parseInvitationWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, ok := h.invitationActor(w, r, session, workspaceID, permissionInvitationsCreate)
	if !ok {
		return
	}
	var input workspaceInvitationCheckInput
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	fields := map[string]string{}
	email := strings.ToLower(strings.TrimSpace(input.Email))
	if parsed, err := mail.ParseAddress(email); err != nil || parsed.Address != email || len(email) > 320 {
		fields["email"] = "Enter a valid email address."
	}
	var replaceID identity.InvitationID
	if input.ReplaceInvitationID != "" {
		parsed, err := identity.ParseInvitationID(input.ReplaceInvitationID)
		if err != nil {
			fields["replaceInvitationId"] = "The invitation to replace is invalid."
		} else {
			replaceID = parsed
		}
	}
	if len(fields) > 0 {
		writeInvitationFields(w, r, fields)
		return
	}
	available, err := h.identity.InvitationEmailAvailable(r.Context(), principal, email, replaceID)
	if err != nil {
		h.invitationProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, workspaceInvitationCheckJSON{Email: email, Available: available})
}
