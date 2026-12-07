package web

import (
	"errors"
	"net/http"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
	"github.com/a-h/templ"
)

func (h *Handler) workspaceDeletion(w http.ResponseWriter, r *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	actor, session, csrf, ok := h.workspaceSession(w, r, workspaceID, "")
	if !ok {
		return
	}
	if actor.Role != identity.Owner {
		h.renderError(w, http.StatusForbidden)
		return
	}
	data := workspaceDeletionData{}
	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil {
			h.renderError(w, http.StatusBadRequest)
			return
		}
		if !h.identity.VerifyCSRF(r.Context(), session.ID, r.FormValue("csrf")) {
			h.renderError(w, http.StatusForbidden)
			return
		}
		data.Date = r.FormValue("date")
		var err error
		switch r.FormValue("action") {
		case "cancel":
			err = h.identity.CancelWorkspaceDeletion(r.Context(), actor, auditContext(r))
		case "delete":
			if r.FormValue("confirm") != "yes" {
				data.ErrorKey = "lifecycle.invalid"
				break
			}
			err = h.identity.DeleteWorkspace(r.Context(), actor, r.FormValue("consequence_token"), auditContext(r))
			if err == nil {
				h.redirect(w, r, "/recoverable-workspaces")
				return
			}
		case "schedule":
			at, parseErr := time.Parse("2006-01-02T15:04", data.Date)
			if r.FormValue("confirm") != "yes" || parseErr != nil || !at.After(time.Now()) {
				data.ErrorKey = "lifecycle.invalid"
				break
			}
			err = h.identity.ScheduleWorkspaceDeletion(r.Context(), actor, at, r.FormValue("consequence_token"), auditContext(r))
		default:
			h.renderError(w, http.StatusBadRequest)
			return
		}
		if errors.Is(err, identity.ErrForbidden) {
			h.renderError(w, http.StatusForbidden)
			return
		}
		if errors.Is(err, identity.ErrWorkspaceDeletionChanged) {
			data.ErrorKey = "lifecycle.changed"
		} else if errors.Is(err, identity.ErrWorkspaceDeletionRoot) {
			data.ErrorKey = "lifecycle.root"
		} else if err != nil {
			data.ErrorKey = "lifecycle.failure"
		} else if data.ErrorKey == "" {
			h.redirect(w, r, "/workspaces/"+workspaceID.String()+"/settings/deletion")
			return
		}
	}
	preview, err := h.identity.PreviewWorkspaceDeletion(r.Context(), actor)
	if errors.Is(err, identity.ErrWorkspaceDeletionRoot) {
		data.ErrorKey = "lifecycle.root"
		data.Blocked = true
	} else if errors.Is(err, identity.ErrForbidden) {
		h.renderError(w, http.StatusForbidden)
		return
	} else if err != nil {
		h.renderError(w, http.StatusInternalServerError)
		return
	}
	data.Preview = preview
	workspaces, err := h.identity.ListWorkspaces(r.Context(), session.UserID)
	if err != nil {
		h.renderError(w, http.StatusInternalServerError)
		return
	}
	page := viewmodel.PageData{Title: "Delete workspace", NavPage: "general", NavSection: "settings", CSRF: csrf, Workspace: workspaceByID(workspaces, workspaceID), Workspaces: workspaces}
	h.renderInvitationComponent(w, r, http.StatusOK, page, func(page viewmodel.PageData) templ.Component {
		data.Page = page
		return workspaceDeletionView(data)
	})
}

func (h *Handler) recoverableWorkspaces(w http.ResponseWriter, r *http.Request) {
	session, csrf, ok := h.session(w, r)
	if !ok {
		return
	}
	actor, err := h.identity.AuthenticateRecoverySession(r.Context(), cookieValue(r, "session"))
	if errors.Is(err, identity.ErrMFARequired) {
		h.beginMFALogin(w, r, session, "/recoverable-workspaces")
		return
	}
	if err != nil {
		h.renderError(w, http.StatusForbidden)
		return
	}
	errorKey := ""
	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil {
			h.renderError(w, http.StatusBadRequest)
			return
		}
		if !h.identity.VerifyCSRF(r.Context(), session.ID, r.FormValue("csrf")) {
			h.renderError(w, http.StatusForbidden)
			return
		}
		err := h.identity.RestoreWorkspace(r.Context(), actor, identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId")), auditContext(r))
		if errors.Is(err, identity.ErrForbidden) || errors.Is(err, identity.ErrNotFound) {
			h.renderError(w, http.StatusNotFound)
			return
		}
		if err != nil {
			errorKey = "lifecycle.failure"
		} else {
			h.redirect(w, r, "/?workspaces=1")
			return
		}
	}
	workspaces, err := h.identity.ListRecoverableWorkspaces(r.Context(), actor)
	if err != nil {
		h.renderError(w, http.StatusInternalServerError)
		return
	}
	page := viewmodel.PageData{Title: "Recover deleted workspaces", CSRF: csrf}
	h.renderInvitationComponent(w, r, http.StatusOK, page, func(page viewmodel.PageData) templ.Component {
		return recoverableWorkspacesView(page, workspaces, errorKey)
	})
}
