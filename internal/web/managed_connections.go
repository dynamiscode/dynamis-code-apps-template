package web

import (
	"context"
	"errors"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/identity"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
	"example.com/dynamis-code/apps-template/internal/workspaceemail"
	"github.com/a-h/templ"
)

type managedConnectionService interface {
	Managed(context.Context, identity.Principal, identity.WorkspaceID) (workspaceemail.ManagedView, error)
	ApplyManaged(context.Context, identity.Principal, identity.WorkspaceID, string, identity.AuditContext) error
	RemoveManaged(context.Context, identity.Principal, identity.WorkspaceID, string, identity.AuditContext) error
}

func (h *Handler) managedConnectionsPage(w http.ResponseWriter, r *http.Request) {
	service, ok := h.mailer.(managedConnectionService)
	if !ok {
		h.renderError(w, http.StatusNotFound)
		return
	}
	workspace := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	target := identity.ParseWorkspaceIDOrZero(r.PathValue("targetId"))
	actor, session, csrf, ok := h.workspaceSession(w, r, workspace, identity.WorkspaceRead)
	if !ok {
		return
	}
	view, err := service.Managed(r.Context(), actor, target)
	if err != nil {
		if errors.Is(err, identity.ErrForbidden) {
			h.renderError(w, http.StatusForbidden)
		} else {
			h.renderError(w, http.StatusInternalServerError)
		}
		return
	}
	data := managedConnectionsPageData{View: view, Path: r.URL.Path}
	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil || !h.identity.VerifyCSRF(r.Context(), session.ID, r.FormValue("csrf")) {
			h.renderError(w, http.StatusForbidden)
			return
		}
		switch r.FormValue("action") {
		case "review_apply", "review_remove":
			data.Review = r.FormValue("action")
		case "apply", "remove":
			if r.FormValue("action") == "apply" {
				err = service.ApplyManaged(r.Context(), actor, target, r.FormValue("review_token"), auditContext(r))
			} else {
				err = service.RemoveManaged(r.Context(), actor, target, r.FormValue("review_token"), auditContext(r))
			}
			switch {
			case err == nil:
				h.redirect(w, r, r.URL.Path+"?saved=1")
				return
			case errors.Is(err, workspaceemail.ErrManagedReviewStale):
				data.Error = "managed.connection_stale"
			case errors.Is(err, identity.ErrForbidden):
				data.Error = "managed.connection_forbidden"
			case errors.Is(err, appmail.ErrNotConfigured):
				data.Error = "managed.connection_unavailable"
			default:
				data.Error = "managed.connection_failed"
			}
		case "edit":
		default:
			h.renderError(w, http.StatusBadRequest)
			return
		}
	}
	workspaces, err := h.identity.ListWorkspaces(r.Context(), session.UserID)
	if err != nil {
		h.renderError(w, http.StatusInternalServerError)
		return
	}
	data.Saved = r.URL.Query().Get("saved") == "1"
	page := viewmodel.PageData{Title: "Managed connection", NavPage: "managed-workspaces", NavSection: "settings", CSRF: csrf, Workspace: workspaceByID(workspaces, workspace), Workspaces: workspaces}
	h.renderInvitationComponent(w, r, http.StatusOK, page, func(page viewmodel.PageData) templ.Component { data.Page = page; return managedConnectionsPage(data) })
}
