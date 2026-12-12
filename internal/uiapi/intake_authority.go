package uiapi

import (
	"errors"
	"net/http"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
)

const permissionIntakeEmailUpdate identity.Permission = "workspace_email:update"

type intakeEmailTokenJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type intakeEmailAuthorityContextJSON struct {
	WorkspaceID      int64                  `json:"workspaceId"`
	CurrentTokenID   string                 `json:"currentTokenId"`
	Tokens           []intakeEmailTokenJSON `json:"tokens"`
	FailedDeliveries bool                   `json:"failedDeliveries"`
}

// intakeEmailAuthorityProblem maps service errors the way the legacy page
// rendered them: a token the service refuses (unknown, revoked, or lacking
// clients:read) is the one invalid state; anything else is generic.
func (h *Handler) intakeEmailAuthorityProblem(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, identity.ErrForbidden), errors.Is(err, identity.ErrNotFound):
		writeProblem(w, http.StatusUnprocessableEntity, "intake-email-token-invalid", "The token cannot be used for intake email delivery.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "intake-email-authority-failed", "Unable to save intake email delivery settings.", requestID(r))
	}
}

func (h *Handler) intakeEmailContext(w http.ResponseWriter, r *http.Request, principal identity.Principal, workspaceID identity.WorkspaceID) (intakeEmailAuthorityContextJSON, bool) {
	ctx := r.Context()
	current, err := h.intake.IntakeEmailAuthority(ctx, principal, workspaceID)
	if err != nil {
		h.intakeEmailAuthorityProblem(w, r, err)
		return intakeEmailAuthorityContextJSON{}, false
	}
	active, err := activeAPITokens(ctx, h.identity, principal)
	if err != nil {
		h.intakeEmailAuthorityProblem(w, r, err)
		return intakeEmailAuthorityContextJSON{}, false
	}
	failed, err := h.intake.FailedEmailDeliveries(ctx, principal, workspaceID)
	if err != nil {
		h.intakeEmailAuthorityProblem(w, r, err)
		return intakeEmailAuthorityContextJSON{}, false
	}
	tokens := make([]intakeEmailTokenJSON, 0, len(active))
	for _, token := range active {
		tokens = append(tokens, intakeEmailTokenJSON{ID: token.ID.String(), Name: token.Name})
	}
	currentID := ""
	if current != 0 {
		currentID = current.String()
	}
	return intakeEmailAuthorityContextJSON{
		WorkspaceID: int64(workspaceID), CurrentTokenID: currentID, Tokens: tokens, FailedDeliveries: failed,
	}, true
}

func (h *Handler) intakeEmailActor(w http.ResponseWriter, r *http.Request, session identity.Session, workspaceID identity.WorkspaceID) (identity.Principal, bool) {
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, permissionIntakeEmailUpdate)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
		return identity.Principal{}, false
	}
	return principal, true
}

// workspaceIntakeEmailAuthority serves the legacy intake-email authority
// read: the actor's active tokens, the current designation, and whether
// failed deliveries await retry. Gated on workspace_email:update.
func (h *Handler) workspaceIntakeEmailAuthority(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseWebhookWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, ok := h.intakeEmailActor(w, r, session, workspaceID)
	if !ok {
		return
	}
	contextJSON, ok := h.intakeEmailContext(w, r, principal, workspaceID)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, contextJSON)
}

// saveIntakeEmailAuthority designates (or with an empty tokenId, clears)
// the intake email token through the existing intake service, which
// re-authorizes and requires clients:read on the token in its transaction.
func (h *Handler) saveIntakeEmailAuthority(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	workspaceID, ok := parseWebhookWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, ok := h.intakeEmailActor(w, r, session, workspaceID)
	if !ok {
		return
	}
	var input struct {
		TokenID string `json:"tokenId"`
	}
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	tokenID, err := identity.ParseAPITokenID(strings.TrimSpace(input.TokenID))
	if err != nil || tokenID == 0 {
		writeProblem(w, http.StatusUnprocessableEntity, "intake-email-token-invalid", "The token cannot be used for intake email delivery.", requestID(r))
		return
	}
	if err := h.intake.SetIntakeEmailAuthority(r.Context(), principal, workspaceID, tokenID); err != nil {
		h.intakeEmailAuthorityProblem(w, r, err)
		return
	}
	h.writeIntakeEmailContext(w, r, principal, workspaceID)
}

func (h *Handler) clearIntakeEmailAuthority(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	workspaceID, ok := parseWebhookWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, ok := h.intakeEmailActor(w, r, session, workspaceID)
	if !ok {
		return
	}
	var input struct{}
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	if err := h.intake.SetIntakeEmailAuthority(r.Context(), principal, workspaceID, 0); err != nil {
		h.intakeEmailAuthorityProblem(w, r, err)
		return
	}
	h.writeIntakeEmailContext(w, r, principal, workspaceID)
}

func (h *Handler) retryIntakeEmailDeliveries(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	workspaceID, ok := parseWebhookWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, ok := h.intakeEmailActor(w, r, session, workspaceID)
	if !ok {
		return
	}
	var input struct{}
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	if err := h.intake.RetryFailedEmailDeliveries(r.Context(), principal, workspaceID); err != nil {
		if errors.Is(err, identity.ErrForbidden) || errors.Is(err, identity.ErrNotFound) {
			writeProblem(w, http.StatusUnprocessableEntity, "intake-email-retry-failed", "Some deliveries could not be retried. Check the delivery token and access, then try again.", requestID(r))
			return
		}
		writeProblem(w, http.StatusInternalServerError, "intake-email-authority-failed", "Unable to save intake email delivery settings.", requestID(r))
		return
	}
	h.writeIntakeEmailContext(w, r, principal, workspaceID)
}

func (h *Handler) writeIntakeEmailContext(w http.ResponseWriter, r *http.Request, principal identity.Principal, workspaceID identity.WorkspaceID) {
	contextJSON, ok := h.intakeEmailContext(w, r, principal, workspaceID)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, contextJSON)
}
