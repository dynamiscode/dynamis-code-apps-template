package uiapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/i18n"
	"example.com/dynamis-code/apps-template/internal/identity"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
)

type invitationLandingStatus struct {
	Valid         bool      `json:"valid"`
	Email         string    `json:"email,omitempty"`
	WorkspaceName string    `json:"workspaceName,omitempty"`
	Role          string    `json:"role,omitempty"`
	ExpiresAt     time.Time `json:"expiresAt,omitempty"`
	Authenticated bool      `json:"authenticated"`
}

type invitationLandingRegisterResult struct {
	Sent  bool   `json:"sent"`
	Email string `json:"email"`
}

func decodeInvitationLandingToken(w http.ResponseWriter, r *http.Request) (string, bool) {
	var input struct {
		Token string `json:"token"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return "", false
	}
	return input.Token, true
}

// invitationLandingCheck peeks at an invitation link without consuming it and
// returns the invited email, workspace, and offered role the legacy landing
// page shows. Unknown, expired, revoked, and accepted links are the one
// unavailable state. The token travels in the JSON body only; this
// unauthenticated read is guarded by the service credential and exact-origin
// middleware. A forwarded session cookie, when present, only marks the page
// authenticated — it grants nothing.
func (h *Handler) invitationLandingCheck(w http.ResponseWriter, r *http.Request) {
	if h.identity == nil {
		writeProblem(w, http.StatusInternalServerError, "invitation-landing-check-failed", "Unable to check the invitation link. Please try again.", requestID(r))
		return
	}
	token, ok := decodeInvitationLandingToken(w, r)
	if !ok {
		return
	}
	invitation, err := h.identity.InvitationForSecret(r.Context(), token)
	if errors.Is(err, identity.ErrInvalidInvitation) {
		writeJSON(w, http.StatusOK, invitationLandingStatus{Valid: false})
		return
	}
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "invitation-landing-check-failed", "Unable to check the invitation link. Please try again.", requestID(r))
		return
	}
	authenticated := false
	if secret, present := sessionSecret(r); present {
		if _, err := h.identity.AuthenticateSession(r.Context(), secret); err == nil {
			authenticated = true
		}
	}
	writeJSON(w, http.StatusOK, invitationLandingStatus{
		Valid:         true,
		Email:         invitation.Email,
		WorkspaceName: invitation.WorkspaceName,
		Role:          string(invitation.Role),
		ExpiresAt:     invitation.ExpiresAt,
		Authenticated: authenticated,
	})
}

// invitationLandingRegister mirrors the legacy landing POST for a new
// account: it starts email verification for the invitation and mails the
// proof link (handled by the DCS-382 verify page). Delivery reuses the
// preset-invitation mailer wiring, so with no mailer configured it reports
// the legacy verification-delivery failure instead of claiming success. The
// invitation secret itself never appears in the email or the response.
func (h *Handler) invitationLandingRegister(w http.ResponseWriter, r *http.Request) {
	if h.identity == nil {
		writeProblem(w, http.StatusInternalServerError, "invitation-register-failed", "Unable to send the verification email. Please try again.", requestID(r))
		return
	}
	token, ok := decodeInvitationLandingToken(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	invitation, err := h.identity.InvitationForSecret(ctx, token)
	if errors.Is(err, identity.ErrInvalidInvitation) {
		writeProblem(w, http.StatusUnprocessableEntity, "invitation-token-invalid", "This invitation link is unavailable.", requestID(r))
		return
	}
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "invitation-register-failed", "Unable to send the verification email. Please try again.", requestID(r))
		return
	}
	verification, err := h.identity.BeginInvitationEmailVerification(ctx, token)
	if errors.Is(err, identity.ErrInvalidInvitation) {
		writeProblem(w, http.StatusUnprocessableEntity, "invitation-token-invalid", "This invitation link is unavailable.", requestID(r))
		return
	}
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "invitation-register-failed", "Unable to send the verification email. Please try again.", requestID(r))
		return
	}
	if !h.presetDeliveryEnabled || !appmail.Enabled(h.presetMailer) || strings.TrimSpace(h.presetPublicURL) == "" {
		writeProblem(w, http.StatusServiceUnavailable, "invitation-delivery-failed", "The verification email could not be sent. Try again or ask the inviter for help.", requestID(r))
		return
	}
	locale := i18n.English
	if parsed, ok := i18n.ParseLocale(invitation.WorkspaceLocale); ok {
		locale = parsed
	}
	translate := func(key string, args map[string]any) string {
		if h.presetCatalog == nil {
			return key
		}
		return h.presetCatalog.Translate(locale, key, args)
	}
	link := strings.TrimRight(h.presetPublicURL, "/") + "/invitations/" + verification.Secret + "/verify"
	subject := translate("email.verification_subject", nil)
	body := translate("email.verification_body", map[string]any{"link": link})
	if err := h.presetMailer.Send(ctx, verification.Email, subject, body); err != nil {
		writeProblem(w, http.StatusServiceUnavailable, "invitation-delivery-failed", "The verification email could not be sent. Try again or ask the inviter for help.", requestID(r))
		return
	}
	writeJSON(w, http.StatusOK, invitationLandingRegisterResult{Sent: true, Email: verification.Email})
}
