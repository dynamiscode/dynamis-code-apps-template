package web

import (
	"net/http"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
	"github.com/a-h/templ"
)

func (h *Handler) managedFeaturePage(w http.ResponseWriter, r *http.Request) {
	workspace := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	target := workspace
	manager := r.PathValue("targetId") != ""
	if manager {
		target = identity.ParseWorkspaceIDOrZero(r.PathValue("targetId"))
	}
	principal, session, csrf, ok := h.workspaceSession(w, r, workspace, identity.WorkspaceRead)
	if !ok {
		return
	}
	view, err := h.identity.ManagedWorkspaceGrants(r.Context(), principal, target)
	if err != nil {
		h.renderError(w, http.StatusForbidden)
		return
	}
	data := managedFeaturePageData{Path: r.URL.Path, Manager: manager && view.ManagingWorkspaceID == workspace, Owner: !manager && principal.Role == identity.Owner}
	if r.Method == http.MethodPost {
		if !data.Manager || r.ParseForm() != nil || !h.identity.VerifyCSRF(r.Context(), session.ID, r.FormValue("csrf")) {
			h.renderError(w, http.StatusForbidden)
			return
		}
		value := r.FormValue("action")
		if value != "restrict" && value != "allow" {
			h.renderError(w, http.StatusBadRequest)
			return
		}
		if err := h.identity.SetManagedFeatureRestriction(r.Context(), principal, target, r.FormValue("feature"), value == "restrict", auditContext(r)); err != nil {
			data.Error = true
		} else {
			data.Saved = true
		}
	}
	data.Restrictions, err = h.identity.ManagedFeatureRestrictions(r.Context(), principal, target)
	if err != nil {
		h.renderError(w, http.StatusForbidden)
		return
	}
	data.Features, err = h.identity.InstalledManagedFeatures(r.Context())
	if err != nil {
		h.renderError(w, http.StatusInternalServerError)
		return
	}
	workspaces, err := h.identity.ListWorkspaces(r.Context(), session.UserID)
	if err != nil {
		h.renderError(w, http.StatusInternalServerError)
		return
	}
	targetWorkspace := workspaceByID(workspaces, target)
	if target != workspace {
		var managed []identity.WorkspaceSummary
		if view.ManagingWorkspaceID == workspace {
			managed, err = h.identity.ListManagedWorkspaces(r.Context(), principal)
		} else {
			managed, err = h.identity.ListManagedWorkspaceDescendants(r.Context(), principal)
		}
		if err != nil {
			h.renderError(w, http.StatusInternalServerError)
			return
		}
		targetWorkspace = workspaceByID(managed, target)
	}
	data.WorkspaceName = targetWorkspace.Name
	page := viewmodel.PageData{Title: "Features", NavPage: "management", NavSection: "settings", CSRF: csrf, Workspace: workspaceByID(workspaces, workspace), Workspaces: workspaces}
	h.renderInvitationComponent(w, r, http.StatusOK, page, func(page viewmodel.PageData) templ.Component { data.Page = page; return managedFeaturePage(data) })
}
