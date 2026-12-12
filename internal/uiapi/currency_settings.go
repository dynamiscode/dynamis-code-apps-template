package uiapi

import (
	"context"
	"errors"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/identity"
)

// currencySettingsService is the slice of the legacy currency service the
// private UI adapter drives. Every method re-authorizes currencies:read or
// currencies:update inside the service; SetCurrenciesAtRevision additionally
// rechecks the read permission, so an update-only caller cannot use the
// conditional save (mirroring the legacy save branch).
type currencySettingsService interface {
	ListCurrenciesSnapshot(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) ([]currency.Currency, int64, error)
	Revision(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) (int64, error)
	SetCurrenciesAtRevision(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, currencies, expected []currency.Currency, revision int64) error
	AddCurrencyAtRevision(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, code string, makeDefault bool, revision int64) error
}

// WithCurrencySettings enables the currency-settings operations backed by
// the currency service. Without it the operations stay unavailable (404),
// matching the legacy page registration.
func WithCurrencySettings(service currencySettingsService) Option {
	return func(h *Handler) { h.currencySettings = service }
}

const permissionCurrenciesUpdate identity.Permission = "currencies:update"

type currencySettingJSON struct {
	Code     string `json:"code"`
	Decimals int    `json:"decimals"`
	Default  bool   `json:"default"`
}

type currencyAvailableJSON struct {
	Code     string `json:"code"`
	Decimals int    `json:"decimals"`
}

type currencySettingRowJSON struct {
	Code          string `json:"code"`
	Decimals      int    `json:"decimals"`
	Default       bool   `json:"default"`
	Legacy        bool   `json:"legacy"`
	LegacyDefault bool   `json:"legacyDefault"`
}

type currencySettingsContextJSON struct {
	WorkspaceID      int64                    `json:"workspaceId"`
	CanRead          bool                     `json:"canRead"`
	CanWrite         bool                     `json:"canWrite"`
	CanReadWorkspace bool                     `json:"canReadWorkspace"`
	Revision         int64                    `json:"revision"`
	Currencies       []currencySettingRowJSON `json:"currencies"`
	Available        []currencyAvailableJSON  `json:"available"`
}

func currencySettingsProblem(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, currency.ErrConflict):
		writeProblem(w, http.StatusConflict, "currency-conflict", "The currency settings changed since this page was loaded. Review the saved settings, then try again.", requestID(r))
	case errors.Is(err, currency.ErrInvalidInput):
		writeProblem(w, http.StatusUnprocessableEntity, "currency-invalid", "Choose a listed currency and exactly one enabled default.", requestID(r))
	case errors.Is(err, currency.ErrInUse):
		writeProblem(w, http.StatusUnprocessableEntity, "currency-in-use", "A currency used by existing records cannot be disabled.", requestID(r))
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "currencies-denied", "The requested currency settings are not available.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "currency-settings-failed", "Unable to complete the currency settings request.", requestID(r))
	}
}

// currencySettingsContext builds the facts the currency settings page
// renders. The legacy page gate is currencies:read OR currencies:update;
// a write-only editor sees the add form with the stored configuration
// concealed, exactly as the legacy template withheld the rows and snapshots.
func (h *Handler) currencySettingsContext(w http.ResponseWriter, r *http.Request, session identity.Session, workspaceID identity.WorkspaceID) (currencySettingsContextJSON, bool) {
	ctx := r.Context()
	readPrincipal, readErr := h.identity.Authorize(ctx, session.UserID, workspaceID, permissionCurrenciesRead)
	updatePrincipal, updateErr := h.identity.Authorize(ctx, session.UserID, workspaceID, permissionCurrenciesUpdate)
	if readErr != nil && updateErr != nil {
		writeProblem(w, http.StatusForbidden, "currencies-denied", "The requested currency settings are not available.", requestID(r))
		return currencySettingsContextJSON{}, false
	}
	_, workspaceReadErr := h.identity.Authorize(ctx, session.UserID, workspaceID, identity.WorkspaceRead)
	available := make([]currencyAvailableJSON, 0)
	for _, c := range currency.Available() {
		available = append(available, currencyAvailableJSON{Code: c.Code, Decimals: c.Decimals})
	}
	out := currencySettingsContextJSON{
		WorkspaceID:      int64(workspaceID),
		CanRead:          readErr == nil,
		CanWrite:         updateErr == nil,
		CanReadWorkspace: workspaceReadErr == nil,
		Currencies:       []currencySettingRowJSON{},
		Available:        available,
	}
	if out.CanRead {
		stored, revision, err := h.currencySettings.ListCurrenciesSnapshot(ctx, readPrincipal, workspaceID)
		if err != nil {
			currencySettingsProblem(w, r, err)
			return currencySettingsContextJSON{}, false
		}
		out.Revision = revision
		for _, c := range stored {
			canonical, ok := currency.Canonical(c.Code)
			legacy := !ok || canonical.Decimals != c.Decimals
			out.Currencies = append(out.Currencies, currencySettingRowJSON{
				Code: c.Code, Decimals: c.Decimals, Default: c.Default,
				Legacy: legacy, LegacyDefault: legacy && c.Default,
			})
		}
		return out, true
	}
	revision, err := h.currencySettings.Revision(ctx, updatePrincipal, workspaceID)
	if err != nil {
		currencySettingsProblem(w, r, err)
		return currencySettingsContextJSON{}, false
	}
	out.Revision = revision
	return out, true
}

func (h *Handler) workspaceCurrencySettings(w http.ResponseWriter, r *http.Request) {
	if h.currencySettings == nil {
		writeProblem(w, http.StatusNotFound, "currencies-not-found", "Currency settings are not available.", requestID(r))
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
	out, ok := h.currencySettingsContext(w, r, session, workspaceID)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, out)
}

type saveCurrencySettingsInput struct {
	Revision    *int64                `json:"revision"`
	Current     []currencySettingJSON `json:"current"`
	DefaultCode string                `json:"defaultCode"`
	RemoveCodes []string              `json:"removeCodes"`
	NewCode     string                `json:"newCode"`
}

// saveWorkspaceCurrencySettings mirrors the legacy currencySettingsSave:
// a reader+writer submits the rendered snapshot list (current), the chosen
// default ("__new" for a newly added code), removals, and an optional new
// code, saved through SetCurrenciesAtRevision; an update-only caller may
// only add a code (optionally as default) at a revision through
// AddCurrencyAtRevision. Session + CSRF required; the service rechecks
// currencies:update (and read, for the conditional save) in its transaction.
func (h *Handler) saveWorkspaceCurrencySettings(w http.ResponseWriter, r *http.Request) {
	if h.currencySettings == nil {
		writeProblem(w, http.StatusNotFound, "currencies-not-found", "Currency settings are not available.", requestID(r))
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
	if !h.accountCSRF(w, r, session) {
		return
	}
	principal, err := h.identity.Authorize(r.Context(), session.UserID, workspaceID, permissionCurrenciesUpdate)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "currencies-denied", "The requested currency settings are not available.", requestID(r))
		return
	}
	var input saveCurrencySettingsInput
	if !h.decodeInvitationBody(w, r, &input) {
		return
	}
	ctx := r.Context()
	_, readErr := h.identity.Authorize(ctx, session.UserID, workspaceID, permissionCurrenciesRead)
	if readErr != nil {
		// Update-only branch, as on the legacy page: only a blank or
		// "__new" default may add a currency; anything else is invalid,
		// and a missing/invalid revision is a conflict.
		if input.DefaultCode != "" && input.DefaultCode != "__new" {
			writeProblem(w, http.StatusUnprocessableEntity, "currency-invalid", "Choose a listed currency and exactly one enabled default.", requestID(r))
			return
		}
		if input.Revision == nil || *input.Revision < 0 {
			currencySettingsProblem(w, r, currency.ErrConflict)
			return
		}
		if err := h.currencySettings.AddCurrencyAtRevision(ctx, principal, workspaceID, input.NewCode, input.DefaultCode == "__new", *input.Revision); err != nil {
			currencySettingsProblem(w, r, err)
			return
		}
	} else {
		if len(input.Current) == 0 || input.Revision == nil {
			currencySettingsProblem(w, r, currency.ErrConflict)
			return
		}
		remove := make(map[string]bool, len(input.RemoveCodes))
		for _, code := range input.RemoveCodes {
			remove[code] = true
		}
		current := make([]currency.Currency, 0, len(input.Current))
		values := make([]currency.Currency, 0, len(input.Current)+1)
		for _, saved := range input.Current {
			c := currency.Currency{Code: saved.Code, Decimals: saved.Decimals, Default: saved.Default}
			current = append(current, c)
			if !remove[c.Code] {
				c.Default = input.DefaultCode == c.Code
				values = append(values, c)
			}
		}
		found := input.NewCode == ""
		for _, c := range currency.Available() {
			if c.Code == input.NewCode {
				c.Default = input.DefaultCode == "__new"
				values = append(values, c)
				found = true
				break
			}
		}
		if !found || (input.NewCode == "" && input.DefaultCode == "__new") {
			writeProblem(w, http.StatusUnprocessableEntity, "currency-invalid", "Choose a listed currency and exactly one enabled default.", requestID(r))
			return
		}
		if err := h.currencySettings.SetCurrenciesAtRevision(ctx, principal, workspaceID, values, current, *input.Revision); err != nil {
			currencySettingsProblem(w, r, err)
			return
		}
	}
	out, ok := h.currencySettingsContext(w, r, session, workspaceID)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, out)
}
