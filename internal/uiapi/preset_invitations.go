package uiapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/mail"
	"strconv"
	"strings"

	"example.com/dynamis-code/apps-template/internal/i18n"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
)

type presetInvitationPresetJSON struct {
	ID          string                            `json:"id"`
	Name        string                            `json:"name"`
	Description string                            `json:"description"`
	Controls    identity.ManagementPresetControls `json:"controls"`
}

type presetInvitationRequest struct {
	Email       string                            `json:"email"`
	Controls    identity.ManagementPresetControls `json:"controls"`
	ReviewToken string                            `json:"reviewToken,omitempty"`
}

// presetInvitationActor authenticates the session and requires a managing
// owner or administrator of the workspace, recomputed on this request.
func (h *Handler) presetInvitationActor(w http.ResponseWriter, r *http.Request) (identity.Principal, identity.Session, bool) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return identity.Principal{}, identity.Session{}, false
	}
	parsed, err := strconv.ParseInt(r.PathValue("workspaceId"), 10, 64)
	if err != nil || parsed <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.", requestID(r))
		return identity.Principal{}, identity.Session{}, false
	}
	principal, err := h.identity.Authorize(r.Context(), session.UserID, identity.WorkspaceID(parsed), identity.WorkspaceRead)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
		return identity.Principal{}, identity.Session{}, false
	}
	if principal.Role != identity.Owner && principal.Role != identity.Admin {
		writeProblem(w, http.StatusForbidden, "forbidden", "Managing owner or administrator access is required.", requestID(r))
		return identity.Principal{}, identity.Session{}, false
	}
	return principal, session, true
}

func writePresetInvitationFields(w http.ResponseWriter, r *http.Request, fields map[string]string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(http.StatusUnprocessableEntity)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"type": "urn:dynamis-code:problem:preset-invitation-invalid", "title": http.StatusText(http.StatusUnprocessableEntity),
		"status": http.StatusUnprocessableEntity, "detail": "Check the highlighted fields, then try again.", "instance": "urn:request:" + requestID(r),
		"code": "preset-invitation-invalid", "requestId": requestID(r), "fields": fields,
	})
}

func presetInvitationFieldErrors(email string, controls identity.ManagementPresetControls) map[string]string {
	fields := map[string]string{}
	value := strings.ToLower(strings.TrimSpace(email))
	if parsed, err := mail.ParseAddress(value); err != nil || parsed.Address != value || len(value) > 320 {
		fields["email"] = "Enter a valid email address."
	}
	limits := map[string]*identity.PresetLimit{
		"descendants": controls.Descendants, "memberships": controls.Memberships,
		"clients": controls.Clients, "retainedBytes": controls.RetainedBytes,
	}
	for name, limit := range limits {
		if limit != nil && (limit.Action != identity.PresetSet && limit.Action != identity.PresetReset || limit.Action == identity.PresetSet && limit.Value < 0) {
			fields[name] = "Enter a whole number of 0 or more, or choose reset."
		}
	}
	if controls.Connection != "" && controls.Connection != identity.PresetSet && controls.Connection != identity.PresetReset {
		fields["connection"] = "Choose unchanged, set, or reset."
	}
	for feature, action := range controls.Features {
		if feature != "clients" && feature != "catalog" && feature != "transactions" && feature != "files" || action != identity.PresetSet && action != identity.PresetReset {
			fields["features"] = "Choose unchanged, set, or reset for each feature."
			break
		}
	}
	return fields
}

func (h *Handler) writePresetInvitationProblem(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "forbidden", "Managing owner or administrator access is required.", requestID(r))
	case errors.Is(err, identity.ErrManagedGrantStale):
		writeProblem(w, http.StatusConflict, "review-stale", "This review is no longer valid. Review the invitation again.", requestID(r))
	case errors.Is(err, identity.ErrManagementPresetUnavailable):
		detail := strings.TrimPrefix(err.Error(), identity.ErrManagementPresetUnavailable.Error()+": ")
		writeProblem(w, http.StatusConflict, "preset-unavailable", "A preset control is unavailable: "+detail, requestID(r))
	case errors.Is(err, identity.ErrWorkspaceCreationDisabled):
		writeProblem(w, http.StatusConflict, "workspace-creation-disabled", "Workspace creation is disabled in single-workspace mode.", requestID(r))
	case errors.Is(err, identity.ErrInvalidProfile):
		writePresetInvitationFields(w, r, map[string]string{"controls": "Check the preset controls, then try again."})
	default:
		writeProblem(w, http.StatusInternalServerError, "preset-invitation-failed", "Unable to prepare the preset invitation.", requestID(r))
	}
}

func decodePresetInvitationRequest(w http.ResponseWriter, r *http.Request) (presetInvitationRequest, bool) {
	var input presetInvitationRequest
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writePresetInvitationFields(w, r, map[string]string{"controls": "Check the preset controls, then try again."})
		return input, false
	}
	if fields := presetInvitationFieldErrors(input.Email, input.Controls); len(fields) > 0 {
		writePresetInvitationFields(w, r, fields)
		return input, false
	}
	return input, true
}

func (h *Handler) presetInvitationContext(w http.ResponseWriter, r *http.Request) {
	principal, _, ok := h.presetInvitationActor(w, r)
	if !ok {
		return
	}
	presets, err := h.identity.ListManagementPresets(r.Context(), principal)
	if err != nil {
		h.writePresetInvitationProblem(w, r, err)
		return
	}
	features, err := h.identity.InstalledManagedFeatures(r.Context())
	if err != nil {
		h.writePresetInvitationProblem(w, r, err)
		return
	}
	if features == nil {
		features = []string{}
	}
	workspaceName := ""
	if summaries, listErr := h.identity.ListWorkspaces(r.Context(), principal.UserID); listErr == nil {
		for _, summary := range summaries {
			if summary.ID == principal.WorkspaceID {
				workspaceName = summary.Name
			}
		}
	}
	listed := make([]presetInvitationPresetJSON, 0, len(presets))
	for _, preset := range presets {
		listed = append(listed, presetInvitationPresetJSON{
			ID: id.EncodeKey(id.TypeManagementPreset, preset.ID), Name: preset.Name,
			Description: preset.Description, Controls: preset.Controls,
		})
	}
	writeJSON(w, http.StatusOK, struct {
		WorkspaceID   int64                        `json:"workspaceId"`
		WorkspaceName string                       `json:"workspaceName"`
		Role          identity.Role                `json:"role"`
		ModeEnabled   bool                         `json:"modeEnabled"`
		Presets       []presetInvitationPresetJSON `json:"presets"`
		Features      []string                     `json:"features"`
	}{
		WorkspaceID: int64(principal.WorkspaceID), WorkspaceName: workspaceName, Role: principal.Role,
		ModeEnabled: h.identity.WorkspaceCreationEnabled(), Presets: listed, Features: features,
	})
}

func (h *Handler) reviewPresetInvitation(w http.ResponseWriter, r *http.Request) {
	principal, session, ok := h.presetInvitationActor(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	input, ok := decodePresetInvitationRequest(w, r)
	if !ok {
		return
	}
	preview, err := h.identity.PreviewManagementPresetInvitation(r.Context(), principal, input.Email, input.Controls)
	if err != nil {
		h.writePresetInvitationProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		ReviewToken string                            `json:"reviewToken"`
		Connection  *identity.PresetConnectionSummary `json:"connection"`
	}{ReviewToken: preview.Token, Connection: preview.Connection})
}

func (h *Handler) deliverPresetInvitation(ctx context.Context, workspaceID identity.WorkspaceID, recipient, link, secret string) string {
	locale := i18n.English
	if workspaceLocale, err := h.identity.GetWorkspaceLocale(ctx, workspaceID); err == nil {
		if parsed, ok := i18n.ParseLocale(workspaceLocale); ok {
			locale = parsed
		}
	}
	translate := func(key string, args map[string]any) string {
		if h.presetCatalog == nil {
			return key
		}
		return h.presetCatalog.Translate(locale, key, args)
	}
	if strings.TrimSpace(h.presetPublicURL) == "" {
		return translate("managed.public_url_required", nil)
	}
	if !h.presetDeliveryEnabled || !appmail.Enabled(h.presetMailer) {
		return translate("managed.delivery_failed", nil)
	}
	subject := translate("managed.email_subject", nil)
	body := translate("managed.email_body", map[string]any{"link": link})
	tracker, supported, err := appmail.ResolveSubmissionTracker(ctx, h.presetMailer, workspaceID.String())
	if err == nil && supported {
		err = tracker.SendTracked(ctx, recipient, subject, body, identity.ManagedInvitationDeliveryReference(secret))
	} else if err == nil {
		err = appmail.SendFor(ctx, h.presetMailer, workspaceID.String(), recipient, subject, body)
	}
	if err != nil {
		return translate("managed.delivery_failed", nil)
	}
	return ""
}

func (h *Handler) sendPresetInvitation(w http.ResponseWriter, r *http.Request) {
	principal, session, ok := h.presetInvitationActor(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	input, ok := decodePresetInvitationRequest(w, r)
	if !ok {
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	invitation, err := h.identity.CreateManagedWorkspaceInvitationWithPreset(r.Context(), principal, input.Email, input.Controls, input.ReviewToken, audit)
	if err != nil {
		h.writePresetInvitationProblem(w, r, err)
		return
	}
	link := strings.TrimRight(h.presetPublicURL, "/") + "/managed-invitations/" + invitation.Secret
	warning := h.deliverPresetInvitation(r.Context(), principal.WorkspaceID, invitation.Email, link, invitation.Secret)
	_ = h.identity.RecordManagedWorkspaceInvitationDelivery(r.Context(), principal, invitation.ID, invitation.Secret, warning != "", audit)
	var deliveryWarning *string
	if warning != "" {
		deliveryWarning = &warning
	}
	writeJSON(w, http.StatusOK, struct {
		Link            string  `json:"link"`
		DeliveryWarning *string `json:"deliveryWarning"`
		Email           string  `json:"email"`
	}{Link: link, DeliveryWarning: deliveryWarning, Email: invitation.Email})
}
