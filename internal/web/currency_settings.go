package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"example.com/dynamis-code/apps-template/internal/currency"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
	"github.com/a-h/templ"
)

type currencySettingsRow struct {
	Code, Decimals                         string
	Default, Remove, Legacy, LegacyDefault bool
	Snapshot                               string
}

type currencySettingsSnapshot struct {
	currency.Currency
	Revision *int64
}

func (h *Handler) currencySettingsPage(writer http.ResponseWriter, request *http.Request) {
	if h.currencyService == nil {
		h.renderError(writer, http.StatusNotFound)
		return
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	principal, session, csrf, ok := h.workspaceSession(writer, request, workspaceID, "")
	if !ok {
		return
	}
	if !principal.Permissions["currencies:read"] && !principal.Permissions["currencies:update"] {
		h.renderError(writer, http.StatusForbidden)
		return
	}
	var currencies []currency.Currency
	var revision int64
	if principal.Permissions["currencies:read"] {
		var err error
		currencies, revision, err = h.currencyService.ListCurrenciesSnapshot(request.Context(), principal, workspaceID)
		if err != nil {
			h.renderError(writer, http.StatusInternalServerError)
			return
		}
	}
	rows := make([]currencySettingsRow, 0, len(currencies))
	for _, c := range currencies {
		canonical, ok := currency.Canonical(c.Code)
		legacy := !ok || canonical.Decimals != c.Decimals
		snapshot, _ := json.Marshal(currencySettingsSnapshot{Currency: c, Revision: &revision})
		rows = append(rows, currencySettingsRow{Code: c.Code, Decimals: strconv.Itoa(c.Decimals), Default: c.Default, Legacy: legacy, LegacyDefault: legacy && c.Default, Snapshot: string(snapshot)})
	}
	h.renderCurrencySettings(writer, request, workspaceID, principal, session, csrf, rows, request.URL.Query().Get("new_code"), "", request.URL.Query().Get("q"), "", http.StatusOK)
}

func (h *Handler) currencySettingsSave(writer http.ResponseWriter, request *http.Request) {
	if h.currencyService == nil {
		h.renderError(writer, http.StatusNotFound)
		return
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(request.PathValue("workspaceId"))
	principal, session, csrf, ok := h.managementPrincipal(writer, request, workspaceID, "currencies:update")
	if !ok {
		return
	}
	if !principal.Permissions["currencies:read"] {
		defaultCode := request.FormValue("default")
		err := currency.ErrInvalidInput
		if defaultCode == "" || defaultCode == "__new" {
			revision, parseErr := strconv.ParseInt(request.FormValue("revision"), 10, 64)
			if parseErr != nil || revision < 0 {
				err = currency.ErrConflict
			} else {
				err = h.currencyService.AddCurrencyAtRevision(request.Context(), principal, workspaceID, request.FormValue("new_code"), defaultCode == "__new", revision)
			}
		}
		if err == nil {
			h.redirect(writer, request, "/workspaces/"+workspaceID.String()+"/settings/currencies?saved=1")
		} else if errors.Is(err, identity.ErrForbidden) {
			h.renderError(writer, http.StatusForbidden)
		} else if errors.Is(err, currency.ErrConflict) {
			h.renderCurrencySettings(writer, request, workspaceID, principal, session, csrf, nil, request.FormValue("new_code"), defaultCode, request.FormValue("q"), "preset.review_stale", http.StatusConflict)
		} else if errors.Is(err, currency.ErrInvalidInput) || errors.Is(err, currency.ErrInUse) {
			h.renderCurrencySettings(writer, request, workspaceID, principal, session, csrf, nil, request.FormValue("new_code"), request.FormValue("default"), request.FormValue("q"), "currency.invalid", http.StatusUnprocessableEntity)
		} else {
			h.renderError(writer, http.StatusInternalServerError)
		}
		return
	}
	_, err := h.currencyService.ListCurrencies(request.Context(), principal, workspaceID)
	if errors.Is(err, identity.ErrForbidden) {
		h.renderError(writer, http.StatusForbidden)
		return
	}
	if err != nil {
		h.renderError(writer, http.StatusInternalServerError)
		return
	}
	var current []currency.Currency
	var revision *int64
	for _, snapshot := range request.PostForm["snapshot"] {
		var saved currencySettingsSnapshot
		if json.Unmarshal([]byte(snapshot), &saved) != nil || saved.Revision == nil || (revision != nil && *revision != *saved.Revision) {
			current = nil
			break
		}
		revision = saved.Revision
		current = append(current, saved.Currency)
	}
	rows := make([]currencySettingsRow, 0, len(current))
	values := make([]currency.Currency, 0, len(current)+1)
	defaultCode := request.FormValue("default")
	for _, c := range current {
		canonical, ok := currency.Canonical(c.Code)
		legacy := !ok || canonical.Decimals != c.Decimals
		snapshot, _ := json.Marshal(currencySettingsSnapshot{Currency: c, Revision: revision})
		row := currencySettingsRow{Code: c.Code, Decimals: strconv.Itoa(c.Decimals), Default: defaultCode == c.Code, Remove: request.FormValue("remove_"+c.Code) == "1", Legacy: legacy, LegacyDefault: legacy && c.Default, Snapshot: string(snapshot)}
		rows = append(rows, row)
		if !row.Remove {
			c.Default = row.Default
			values = append(values, c)
		}
	}
	newCode := request.FormValue("new_code")
	found := newCode == ""
	for _, c := range currency.Available() {
		if c.Code == newCode {
			c.Default = defaultCode == "__new"
			values = append(values, c)
			found = true
			break
		}
	}
	if len(current) == 0 {
		err = currency.ErrConflict
	} else if !found || (newCode == "" && defaultCode == "__new") {
		err = currency.ErrInvalidInput
	} else {
		err = h.currencyService.SetCurrenciesAtRevision(request.Context(), principal, workspaceID, values, current, *revision)
	}
	if err == nil {
		h.redirect(writer, request, "/workspaces/"+workspaceID.String()+"/settings/currencies?saved=1")
		return
	}
	if errors.Is(err, identity.ErrForbidden) {
		h.renderError(writer, http.StatusForbidden)
		return
	}
	if errors.Is(err, currency.ErrConflict) {
		h.renderCurrencySettings(writer, request, workspaceID, principal, session, csrf, rows, newCode, defaultCode, request.FormValue("q"), "preset.review_stale", http.StatusConflict)
		return
	}
	message := "currency.invalid"
	if errors.Is(err, currency.ErrInUse) {
		message = "currency.in_use"
	} else if !errors.Is(err, currency.ErrInvalidInput) {
		h.renderError(writer, http.StatusInternalServerError)
		return
	}
	h.renderCurrencySettings(writer, request, workspaceID, principal, session, csrf, rows, newCode, defaultCode, request.FormValue("q"), message, http.StatusUnprocessableEntity)
}

func (h *Handler) renderCurrencySettings(writer http.ResponseWriter, request *http.Request, workspaceID identity.WorkspaceID, principal identity.Principal, session identity.Session, csrf string, rows []currencySettingsRow, newCode, defaultCode, query, message string, status int) {
	var savedCurrencies []currency.Currency
	if message == "preset.review_stale" && principal.Permissions["currencies:read"] {
		var err error
		savedCurrencies, err = h.currencyService.ListCurrencies(request.Context(), principal, workspaceID)
		if errors.Is(err, identity.ErrForbidden) {
			h.renderError(writer, http.StatusForbidden)
			return
		}
		if err != nil {
			h.renderError(writer, http.StatusInternalServerError)
			return
		}
	}
	var revisionValue string
	if principal.Permissions["currencies:update"] && !principal.Permissions["currencies:read"] {
		if request.Method == http.MethodPost {
			revisionValue = request.FormValue("revision")
		} else {
			revision, err := h.currencyService.Revision(request.Context(), principal, workspaceID)
			if errors.Is(err, identity.ErrForbidden) {
				h.renderError(writer, http.StatusForbidden)
				return
			}
			if err != nil {
				h.renderError(writer, http.StatusInternalServerError)
				return
			}
			revisionValue = strconv.FormatInt(revision, 10)
		}
	}
	workspaces, err := h.identity.ListWorkspaces(request.Context(), session.UserID)
	if err != nil {
		h.renderError(writer, http.StatusInternalServerError)
		return
	}
	enabled := make(map[string]bool, len(rows))
	for _, row := range rows {
		enabled[row.Code] = true
	}
	query = strings.TrimSpace(query)
	var choices []currency.Currency
	for _, c := range currency.Available() {
		if !enabled[c.Code] && (strings.Contains(strings.ToLower(c.Code), strings.ToLower(query)) || c.Code == newCode) {
			choices = append(choices, c)
		}
	}
	data := viewmodel.PageData{Title: "Currencies", NavPage: "currencies", NavSection: "settings", Workspace: workspaceByID(workspaces, workspaceID), Workspaces: workspaces, CSRF: csrf, Saved: request.URL.Query().Get("saved") == "1"}
	h.renderSettingsPage(writer, request, status, data, func(data viewmodel.PageData) templ.Component {
		return currencySettingsView(data, rows, savedCurrencies, choices, newCode, query, message, revisionValue, defaultCode == "__new", principal.Permissions["currencies:update"], principal.Permissions[identity.WorkspaceRead])
	})
}
