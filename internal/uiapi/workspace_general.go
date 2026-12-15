package uiapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
)

type workspaceGeneralSettingsJSON struct {
	WorkspaceID             int64                        `json:"workspaceId"`
	WorkspaceName           string                       `json:"workspaceName"`
	Role                    identity.Role                `json:"role"`
	Locale                  string                       `json:"locale"`
	CanRead                 bool                         `json:"canRead"`
	CanManage               bool                         `json:"canManage"`
	CatalogEnabled          bool                         `json:"catalogEnabled"`
	NotificationPreferences []notificationPreferenceJSON `json:"notificationPreferences"`
	WorkItemLabelsAvailable bool                         `json:"workItemLabelsAvailable,omitempty"`
	WorkItemLabelSingular   string                       `json:"workItemLabelSingular,omitempty"`
	WorkItemLabelPlural     string                       `json:"workItemLabelPlural,omitempty"`
}

// generalContext builds the facts the general settings page renders. The
// legacy page gate is workspace:read OR workspace:update; a write-only
// editor (update without read) sees the form with the stored locale and
// notification preferences concealed, exactly as the Go template blanked
// workspace.Locale when read was missing.
func (h *Handler) generalContext(w http.ResponseWriter, r *http.Request, session identity.Session, workspaceID identity.WorkspaceID) (workspaceGeneralSettingsJSON, bool) {
	ctx := r.Context()
	readPrincipal, readErr := h.identity.Authorize(ctx, session.UserID, workspaceID, identity.WorkspaceRead)
	updatePrincipal, updateErr := h.identity.Authorize(ctx, session.UserID, workspaceID, identity.WorkspaceUpdate)
	if readErr != nil && updateErr != nil {
		writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
		return workspaceGeneralSettingsJSON{}, false
	}
	principal := readPrincipal
	if readErr != nil {
		principal = updatePrincipal
	}
	name, locale := "", ""
	if summaries, err := h.identity.ListWorkspaces(ctx, session.UserID); err == nil {
		for _, summary := range summaries {
			if summary.ID == workspaceID {
				name = summary.Name
				locale = summary.Locale
			}
		}
	}
	canRead := readErr == nil
	preferences := make([]notificationPreferenceJSON, 0)
	if canRead {
		stored, err := h.identity.GetNotificationPreferences(ctx, session.UserID, workspaceID)
		if err != nil {
			writeProblem(w, http.StatusInternalServerError, "general-settings-failed", "Unable to load workspace general settings.", requestID(r))
			return workspaceGeneralSettingsJSON{}, false
		}
		for _, preference := range stored {
			preferences = append(preferences, notificationPreferenceJSON{preference.Scope, preference.NotificationType, preference.Enabled})
		}
	} else {
		locale = ""
	}
	catalogEnabled := false
	if canRead {
		if available, err := h.identity.FeatureAvailable(ctx, workspaceID, "catalog"); err == nil {
			catalogEnabled = available
		}
	}
	labels := engagement.Labels{}
	if canRead && h.home != nil {
		loaded, err := h.home.Labels(ctx, principal, workspaceID)
		if err != nil && !errors.Is(err, identity.ErrForbidden) {
			writeProblem(w, http.StatusInternalServerError, "general-settings-failed", "Unable to load workspace general settings.", requestID(r))
			return workspaceGeneralSettingsJSON{}, false
		}
		if err == nil {
			labels = loaded
		}
	}
	return workspaceGeneralSettingsJSON{
		WorkspaceID: int64(workspaceID), WorkspaceName: name, Role: principal.Role,
		Locale: locale, CanRead: canRead, CanManage: updateErr == nil,
		CatalogEnabled: catalogEnabled, NotificationPreferences: preferences,
		WorkItemLabelsAvailable: h.home != nil,
		WorkItemLabelSingular:   labels.Singular, WorkItemLabelPlural: labels.Plural,
	}, true
}

func parseGeneralWorkspaceID(w http.ResponseWriter, r *http.Request) (identity.WorkspaceID, bool) {
	parsed, err := strconv.ParseInt(r.PathValue("workspaceId"), 10, 64)
	if err != nil || parsed <= 0 {
		writeProblem(w, http.StatusBadRequest, "invalid-workspace", "The workspace selection is invalid.", requestID(r))
		return 0, false
	}
	return identity.WorkspaceID(parsed), true
}

// workspaceGeneralSettings serves the general settings read: workspace facts,
// the locale fallback (concealed without workspace:read), and the caller's
// notification preferences (read-gated, as on the legacy page).
func (h *Handler) workspaceGeneralSettings(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	general, ok := h.generalContext(w, r, session, workspaceID)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, general)
}

// updateWorkspaceGeneralSettings saves the workspace locale fallback through
// the existing identity service. Session + CSRF required; the service
// rechecks workspace:update in its transaction. An invalid locale is a
// field-level 422 so the BFF can attach it to the select.
func (h *Handler) updateWorkspaceGeneralSettings(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, identity.WorkspaceUpdate)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
		return
	}
	var input struct {
		Locale string `json:"locale"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	if err := h.identity.UpdateWorkspaceLocale(r.Context(), principal, input.Locale, audit); err != nil {
		switch {
		case errors.Is(err, identity.ErrInvalidLocale):
			writeProblem(w, http.StatusUnprocessableEntity, "invalid-locale", "The selected language is invalid.", requestID(r))
		case errors.Is(err, identity.ErrForbidden):
			writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
		default:
			writeProblem(w, http.StatusInternalServerError, "general-settings-failed", "Unable to save workspace general settings.", requestID(r))
		}
		return
	}
	general, ok := h.generalContext(w, r, session, workspaceID)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, general)
}

// updateWorkspaceGeneralNotificationPreference saves one workspace-scoped
// notification preference, mirroring the legacy settings/notifications form:
// workspace:read gates both the section and the save, and only the three
// types the legacy form offered are accepted.
func (h *Handler) updateWorkspaceGeneralNotificationPreference(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, identity.WorkspaceRead)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
		return
	}
	var input struct {
		NotificationType string `json:"notificationType"`
		Enabled          *bool  `json:"enabled"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil || input.Enabled == nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	switch input.NotificationType {
	case "security", "workspace", "system":
	default:
		writeProblem(w, http.StatusUnprocessableEntity, "notification-preference-invalid", "The notification preference is invalid.", requestID(r))
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	if err := h.identity.SetWorkspaceNotificationPreference(r.Context(), principal, input.NotificationType, *input.Enabled, audit); err != nil {
		switch {
		case errors.Is(err, identity.ErrInvalidProfile):
			writeProblem(w, http.StatusUnprocessableEntity, "notification-preference-invalid", "The notification preference is invalid.", requestID(r))
		case errors.Is(err, identity.ErrForbidden):
			writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
		default:
			writeProblem(w, http.StatusInternalServerError, "general-settings-failed", "Unable to save notification preferences.", requestID(r))
		}
		return
	}
	general, ok := h.generalContext(w, r, session, workspaceID)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, general)
}

// updateWorkspaceGeneralTerminology saves the workspace's singular and plural
// work-item labels through the shared engagement service. Session + CSRF and
// workspace:update are required; both labels must be set together or both
// empty to reset.
func (h *Handler) updateWorkspaceGeneralTerminology(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	if h.home == nil {
		writeProblem(w, http.StatusNotFound, "not-found", "The requested resource was not found.", requestID(r))
		return
	}
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, identity.WorkspaceUpdate)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
		return
	}
	var input struct {
		SingularLabel *string `json:"singularLabel"`
		PluralLabel   *string `json:"pluralLabel"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil || input.SingularLabel == nil || input.PluralLabel == nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	if err := h.home.SetLabels(r.Context(), principal, workspaceID, *input.SingularLabel, *input.PluralLabel, audit); err != nil {
		switch {
		case errors.Is(err, engagement.ErrInvalidInput):
			writeEngagementStageFields(w, r, "work-item-label-invalid", "singularLabel", "Enter both singular and plural labels, or leave both empty to reset.")
		case errors.Is(err, identity.ErrForbidden):
			writeProblem(w, http.StatusForbidden, "workspace-forbidden", "The requested workspace is not available.", requestID(r))
		default:
			writeProblem(w, http.StatusInternalServerError, "general-settings-failed", "Unable to save workspace terminology.", requestID(r))
		}
		return
	}
	general, ok := h.generalContext(w, r, session, workspaceID)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, general)
}
