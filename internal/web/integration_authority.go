package web

import (
	"errors"
	"net/http"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
	"github.com/a-h/templ"
)

type integrationAuthorityPage struct {
	Prefix, Path                                                            string
	Tokens                                                                  []identity.APIToken
	Saved, Invalid, CanManageOthers, FailedDeliveries, Retried, RetryFailed bool
	ReminderStatus                                                          string
	ReminderFailed                                                          bool
}

func (h *Handler) reminderAuthorityPage(w http.ResponseWriter, r *http.Request) {
	h.authorityPage(w, r, false)
}
func (h *Handler) intakeEmailAuthorityPage(w http.ResponseWriter, r *http.Request) {
	h.authorityPage(w, r, true)
}
func (h *Handler) reminderAuthorityMutation(w http.ResponseWriter, r *http.Request) {
	h.authorityMutation(w, r, false)
}
func (h *Handler) intakeEmailAuthorityMutation(w http.ResponseWriter, r *http.Request) {
	h.authorityMutation(w, r, true)
}

func (h *Handler) authorityPage(w http.ResponseWriter, r *http.Request, intake bool) {
	if (intake && h.intake == nil) || (!intake && h.scheduling == nil) {
		h.renderError(w, http.StatusNotFound)
		return
	}
	workspace := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	permission := identity.WorkspaceUpdate
	if intake {
		permission = "workspace_email:update"
	}
	principal, session, csrf, ok := h.workspaceSession(w, r, workspace, permission)
	if !ok {
		return
	}
	h.renderAuthority(w, r, principal, session, csrf, intake, r.URL.Query().Get("saved") == "1", false, http.StatusOK)
}

func (h *Handler) authorityMutation(w http.ResponseWriter, r *http.Request, intake bool) {
	if (intake && h.intake == nil) || (!intake && h.scheduling == nil) {
		h.renderError(w, http.StatusNotFound)
		return
	}
	workspace := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	permission := identity.WorkspaceUpdate
	if intake {
		permission = "workspace_email:update"
	}
	principal, session, csrf, ok := h.managementPrincipal(w, r, workspace, permission)
	if !ok {
		return
	}
	if r.FormValue("action") == "retry" {
		if !intake {
			h.renderError(w, http.StatusBadRequest)
			return
		}
		if err := h.intake.RetryFailedEmailDeliveries(r.Context(), principal, workspace); err != nil {
			h.renderAuthority(w, r, principal, session, csrf, true, false, false, http.StatusUnprocessableEntity)
			return
		}
		h.redirect(w, r, "/workspaces/"+workspace.String()+"/settings/intake-email-authority?retried=1")
		return
	}
	var token identity.APITokenID
	user := principal.UserID
	switch r.FormValue("action") {
	case "save":
		var err error
		token, err = identity.ParseAPITokenID(r.FormValue("token_id"))
		if err != nil || token == 0 {
			h.renderAuthority(w, r, principal, session, csrf, intake, false, true, http.StatusUnprocessableEntity)
			return
		}
	case "save_other":
		var err error
		if intake {
			h.renderError(w, http.StatusBadRequest)
			return
		}
		user, err = identity.ParseUserID(r.FormValue("user_id"))
		if err != nil || user == 0 {
			h.renderAuthority(w, r, principal, session, csrf, intake, false, true, http.StatusUnprocessableEntity)
			return
		}
		token, err = identity.ParseAPITokenID(r.FormValue("token_id"))
		if err != nil || token == 0 {
			h.renderAuthority(w, r, principal, session, csrf, intake, false, true, http.StatusUnprocessableEntity)
			return
		}
	case "clear":
	default:
		h.renderError(w, http.StatusBadRequest)
		return
	}
	var err error
	if intake {
		err = h.intake.SetIntakeEmailAuthority(r.Context(), principal, workspace, token)
	} else {
		err = h.scheduling.SetReminderAuthority(r.Context(), principal, workspace, user, token)
	}
	if err != nil {
		if errors.Is(err, identity.ErrForbidden) || errors.Is(err, identity.ErrNotFound) {
			h.renderAuthority(w, r, principal, session, csrf, intake, false, true, http.StatusUnprocessableEntity)
			return
		}
		h.renderError(w, http.StatusInternalServerError)
		return
	}
	path := "/workspaces/" + workspace.String() + "/settings/reminder-authority"
	if intake {
		path = "/workspaces/" + workspace.String() + "/settings/intake-email-authority"
	}
	h.redirect(w, r, path+"?saved=1")
}

func (h *Handler) renderAuthority(w http.ResponseWriter, r *http.Request, principal identity.Principal, session identity.Session, csrf string, intake, saved, invalid bool, status int) {
	workspaces, err := h.identity.ListWorkspaces(r.Context(), session.UserID)
	if err != nil {
		h.renderError(w, http.StatusInternalServerError)
		return
	}
	tokens, err := h.identity.ListAPITokens(r.Context(), principal)
	if err != nil {
		h.renderError(w, http.StatusInternalServerError)
		return
	}
	page := integrationAuthorityPage{Prefix: "reminder_authority", Path: "/workspaces/" + principal.WorkspaceID.String() + "/settings/reminder-authority", Saved: saved, Invalid: invalid}
	if intake {
		page.Prefix = "intake_authority"
		page.Path = "/workspaces/" + principal.WorkspaceID.String() + "/settings/intake-email-authority"
	}
	if intake {
		page.FailedDeliveries, err = h.intake.FailedEmailDeliveries(r.Context(), principal, principal.WorkspaceID)
		if err != nil {
			h.renderError(w, http.StatusInternalServerError)
			return
		}
		page.Retried = r.URL.Query().Get("retried") == "1"
		page.RetryFailed = status == http.StatusUnprocessableEntity && r.FormValue("action") == "retry"
	} else {
		reminder, err := h.scheduling.ReminderStatus(r.Context(), principal, principal.WorkspaceID)
		if err != nil {
			h.renderError(w, http.StatusInternalServerError)
			return
		}
		page.ReminderStatus = "reminder_authority.status_disabled"
		if reminder.Configured {
			page.ReminderStatus = "reminder_authority.status_invalid"
			if reminder.Enabled {
				page.ReminderStatus = "reminder_authority.status_enabled"
			}
		}
		page.ReminderFailed = reminder.FailedDeliveries
	}
	page.CanManageOthers = !intake && principal.Permissions["member_tokens:manage_others"]
	for _, token := range tokens {
		if token.RevokedAt == nil && (token.ExpiresAt == nil || token.ExpiresAt.After(time.Now())) {
			page.Tokens = append(page.Tokens, token)
		}
	}
	data := viewmodel.PageData{Title: "Settings", NavSection: "settings", CSRF: csrf, Workspace: workspaceByID(workspaces, principal.WorkspaceID), Workspaces: workspaces}
	h.renderSettingsPage(w, r, status, data, func(data viewmodel.PageData) templ.Component { return integrationAuthorityView(data, page) })
}
