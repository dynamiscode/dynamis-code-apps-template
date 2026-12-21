package uiapi

import (
	"crypto/aes"
	"errors"
	"net/http"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/intake"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
)

const permissionPublicIntakeManage identity.Permission = "public_intake:manage"

// Intake settings link states. "none" is a disabled link; "unavailable" is an
// older hash-only link that can no longer be retrieved; "key-unavailable" is
// a link whose decryption key cannot be restored from current configuration.
const (
	intakeLinkNone           = "none"
	intakeLinkAvailable      = "available"
	intakeLinkUnavailable    = "unavailable"
	intakeLinkKeyUnavailable = "key-unavailable"
)

type intakeSettingsJSON struct {
	WorkspaceID            int64                   `json:"workspaceId"`
	Active                 bool                    `json:"active"`
	HasOpenStage           bool                    `json:"hasOpenStage"`
	StageAvailabilityKnown bool                    `json:"stageAvailabilityKnown"`
	ConsentText            string                  `json:"consentText"`
	PublicLink             string                  `json:"publicLink"`
	LinkState              string                  `json:"linkState"`
	Offerings              []intake.OfferingChoice `json:"offerings,omitempty"`
}

type intakeSettingsInput struct {
	ConsentText string `json:"consentText"`
	Confirmed   bool   `json:"confirmed"`
	EntryID     int64  `json:"entryId"`
	PriceID     int64  `json:"priceId"`
	Published   bool   `json:"published"`
}

// intakeSettingsProblem maps service errors the way the legacy page rendered
// them: forbidden is denied, bad consent is a 422, a raced link state is a
// conflict, and missing encryption is unavailable rather than a dead page.
func (h *Handler) intakeSettingsProblem(w http.ResponseWriter, r *http.Request, err error) {
	var keySizeError aes.KeySizeError
	switch {
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
	case errors.Is(err, intake.ErrInvalidInput):
		writeProblem(w, http.StatusUnprocessableEntity, "intake-consent-invalid", "Enter consent text of up to 2,000 characters.", requestID(r))
	case errors.Is(err, intake.ErrActive), errors.Is(err, intake.ErrNotFound):
		writeProblem(w, http.StatusConflict, "intake-conflict", "The link state changed. Refresh and try again.", requestID(r))
	case errors.Is(err, secretbox.ErrNoPrimaryKey), errors.Is(err, secretbox.ErrUnknownKey), errors.Is(err, secretbox.ErrInvalidValue), errors.As(err, &keySizeError):
		writeProblem(w, http.StatusServiceUnavailable, "intake-secret-unavailable", "The intake link cannot be used right now. Check the server encryption key.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "intake-settings-failed", "Unable to load intake settings.", requestID(r))
	}
}

func (h *Handler) intakeSettingsContext(w http.ResponseWriter, r *http.Request, principal identity.Principal, workspaceID identity.WorkspaceID) (intakeSettingsJSON, bool) {
	ctx := r.Context()
	settings, err := h.intake.GetSettings(ctx, principal, workspaceID)
	if err != nil {
		h.intakeSettingsProblem(w, r, err)
		return intakeSettingsJSON{}, false
	}
	result := intakeSettingsJSON{
		WorkspaceID:            int64(workspaceID),
		Active:                 settings.Active,
		HasOpenStage:           settings.HasOpenStage,
		StageAvailabilityKnown: settings.StageAvailabilityKnown,
		ConsentText:            settings.ConsentText,
		LinkState:              intakeLinkNone,
	}
	choices, err := h.intake.OfferingChoices(ctx, principal, workspaceID)
	if err != nil && !errors.Is(err, identity.ErrForbidden) {
		h.intakeSettingsProblem(w, r, err)
		return intakeSettingsJSON{}, false
	}
	result.Offerings = choices
	if !settings.Active {
		return result, true
	}
	token, err := h.intake.GetToken(ctx, principal, workspaceID)
	if err != nil {
		var keySizeError aes.KeySizeError
		switch {
		case errors.Is(err, intake.ErrNotFound):
			result.LinkState = intakeLinkUnavailable
		case errors.Is(err, secretbox.ErrUnknownKey), errors.Is(err, secretbox.ErrInvalidValue), errors.Is(err, secretbox.ErrNoPrimaryKey), errors.As(err, &keySizeError):
			result.LinkState = intakeLinkKeyUnavailable
		default:
			h.intakeSettingsProblem(w, r, err)
			return intakeSettingsJSON{}, false
		}
		return result, true
	}
	result.LinkState = intakeLinkAvailable
	result.PublicLink = strings.TrimRight(h.origin, "/") + "/intake#" + token
	return result, true
}

func (h *Handler) intakeSettingsActor(w http.ResponseWriter, r *http.Request, session identity.Session, workspaceID identity.WorkspaceID) (identity.Principal, bool) {
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, permissionPublicIntakeManage)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
		return identity.Principal{}, false
	}
	return principal, true
}

func (h *Handler) writeIntakeSettings(w http.ResponseWriter, r *http.Request, principal identity.Principal, workspaceID identity.WorkspaceID) {
	contextJSON, ok := h.intakeSettingsContext(w, r, principal, workspaceID)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, contextJSON)
}

// workspaceIntakeSettings serves the legacy intake settings read: link state,
// consent text, open-stage readiness, and the shareable public link when one
// can be retrieved. Gated on public_intake:manage.
func (h *Handler) workspaceIntakeSettings(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseWebhookWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, ok := h.intakeSettingsActor(w, r, session, workspaceID)
	if !ok {
		return
	}
	h.writeIntakeSettings(w, r, principal, workspaceID)
}

func (h *Handler) intakeSettingsMutation(w http.ResponseWriter, r *http.Request) {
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
	principal, ok := h.intakeSettingsActor(w, r, session, workspaceID)
	if !ok {
		return
	}
	var input intakeSettingsInput
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	action := r.PathValue("action")
	if (action == "rotate" || action == "disable") && !input.Confirmed {
		writeProblem(w, http.StatusUnprocessableEntity, "intake-confirmation-required", "Confirm this action before continuing.", requestID(r))
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	var err error
	switch action {
	case "create":
		_, err = h.intake.Create(r.Context(), principal, workspaceID, input.ConsentText, audit)
	case "rotate":
		_, err = h.intake.Rotate(r.Context(), principal, workspaceID, input.ConsentText, audit)
	case "disable":
		err = h.intake.Disable(r.Context(), principal, workspaceID, audit)
	case "consent":
		err = h.intake.SetConsent(r.Context(), principal, workspaceID, input.ConsentText, audit)
	case "offering":
		err = h.intake.SetOfferingPublished(r.Context(), principal, workspaceID, input.EntryID, input.PriceID, input.Published, audit)
	default:
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource was not found.", requestID(r))
		return
	}
	if err != nil {
		h.intakeSettingsProblem(w, r, err)
		return
	}
	h.writeIntakeSettings(w, r, principal, workspaceID)
}
