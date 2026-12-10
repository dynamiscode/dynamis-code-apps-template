package uiapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type notificationPreferenceJSON struct {
	Scope            string `json:"scope"`
	NotificationType string `json:"notificationType"`
	Enabled          bool   `json:"enabled"`
}

// accountContext serves the authenticated account page read: the current
// user's profile (email read-only) plus stored user-scoped notification
// preferences. Absent preferences are not rows; the client defaults the
// known types to enabled, matching the legacy account page.
func (h *Handler) accountContext(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	profile, err := h.identity.GetUserProfile(r.Context(), session.UserID)
	if err != nil {
		writeProblem(w, http.StatusUnauthorized, "session-invalid", "A valid session is required.", requestID(r))
		return
	}
	preferences, err := h.identity.GetNotificationPreferences(r.Context(), session.UserID, 0)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "account-failed", "Unable to load account.", requestID(r))
		return
	}
	stored := make([]notificationPreferenceJSON, 0, len(preferences))
	for _, preference := range preferences {
		stored = append(stored, notificationPreferenceJSON{preference.Scope, preference.NotificationType, preference.Enabled})
	}
	writeJSON(w, http.StatusOK, struct {
		User                    profileJSON                  `json:"user"`
		NotificationPreferences []notificationPreferenceJSON `json:"notificationPreferences"`
	}{
		User:                    profileJSON{ID: int64(session.UserID), Email: profile.Email, DisplayName: profile.DisplayName, Locale: profile.Locale, Timezone: profile.Timezone, Theme: profile.Theme},
		NotificationPreferences: stored,
	})
}

// accountProfile updates display name, locale, timezone, and theme through
// the existing profile service. Validation failures are 422 with a stable
// code so the BFF can attach the error to the responsible field.
func (h *Handler) accountProfile(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
		return
	}
	var input struct {
		DisplayName string `json:"displayName"`
		Locale      string `json:"locale"`
		Timezone    string `json:"timezone"`
		Theme       string `json:"theme"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	err := h.identity.UpdateUserProfile(r.Context(), session.UserID, identity.ProfileUpdateInput{
		DisplayName: input.DisplayName, Locale: input.Locale, Timezone: input.Timezone, Theme: input.Theme,
	}, audit)
	if err != nil {
		switch {
		case errors.Is(err, identity.ErrInvalidTimezone):
			writeProblem(w, http.StatusUnprocessableEntity, "timezone-invalid", "Enter a valid time zone, such as America/New_York or UTC.", requestID(r))
		case errors.Is(err, identity.ErrInvalidLocale):
			writeProblem(w, http.StatusUnprocessableEntity, "invalid-locale", "The locale is invalid.", requestID(r))
		case errors.Is(err, identity.ErrInvalidProfile):
			writeProblem(w, http.StatusUnprocessableEntity, "profile-invalid", "The account settings are invalid.", requestID(r))
		case errors.Is(err, identity.ErrForbidden):
			writeProblem(w, http.StatusForbidden, "forbidden", "The account is not available.", requestID(r))
		default:
			writeProblem(w, http.StatusInternalServerError, "account-failed", "Unable to update account.", requestID(r))
		}
		return
	}
	profile, err := h.identity.GetUserProfile(r.Context(), session.UserID)
	if err != nil {
		writeProblem(w, http.StatusInternalServerError, "account-failed", "Unable to update account.", requestID(r))
		return
	}
	writeJSON(w, http.StatusOK, profileJSON{ID: int64(session.UserID), Email: profile.Email, DisplayName: profile.DisplayName, Locale: profile.Locale, Timezone: profile.Timezone, Theme: profile.Theme})
}

// accountNotificationPreference updates one user-scoped notification
// preference. Only the three types the legacy account page offered are
// accepted here.
func (h *Handler) accountNotificationPreference(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	if !h.accountCSRF(w, r, session) {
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
	if err := h.identity.SetNotificationPreference(r.Context(), session.UserID, input.NotificationType, *input.Enabled, audit); err != nil {
		if errors.Is(err, identity.ErrInvalidProfile) {
			writeProblem(w, http.StatusUnprocessableEntity, "notification-preference-invalid", "The notification preference is invalid.", requestID(r))
			return
		}
		writeProblem(w, http.StatusInternalServerError, "account-failed", "Unable to update notification preferences.", requestID(r))
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) accountSession(w http.ResponseWriter, r *http.Request) (identity.Session, bool) {
	secret, ok := sessionSecret(r)
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "session-required", "A valid session is required.", requestID(r))
		return identity.Session{}, false
	}
	session, err := h.identity.AuthenticateSession(r.Context(), secret)
	if err != nil {
		writeProblem(w, http.StatusUnauthorized, "session-invalid", "A valid session is required.", requestID(r))
		return identity.Session{}, false
	}
	return session, true
}

func (h *Handler) accountCSRF(w http.ResponseWriter, r *http.Request, session identity.Session) bool {
	csrf := r.Header.Get("X-CSRF-Token")
	if csrf == "" || !h.identity.VerifyCSRF(r.Context(), session.ID, csrf) {
		writeProblem(w, http.StatusForbidden, "csrf-invalid", "A valid CSRF token is required.", requestID(r))
		return false
	}
	return true
}
