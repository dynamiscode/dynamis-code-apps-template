package web

import (
	"errors"
	"net/http"
	"strconv"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
	"github.com/a-h/templ"
)

func (h *Handler) managedGrantPage(w http.ResponseWriter, r *http.Request) {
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
	data := managedGrantPageData{View: view, Manager: manager && view.ManagingWorkspaceID == workspace, Owner: !manager && principal.Role == identity.Owner, Draft: view.Direct, Path: r.URL.Path}
	if r.Method == http.MethodPost {
		if err := r.ParseForm(); err != nil || !h.identity.VerifyCSRF(r.Context(), session.ID, r.FormValue("csrf")) {
			h.renderError(w, http.StatusForbidden)
			return
		}
		switch r.FormValue("action") {
		case "preview", "apply", "edit":
			if !data.Manager {
				h.renderError(w, http.StatusForbidden)
				return
			}
			data.Draft = managedGrantsFromForm(r)
			revision, err := strconv.ParseInt(r.FormValue("revision"), 10, 64)
			if err != nil || revision != view.Revision {
				data.Error = "managed.grants_stale"
			} else if r.FormValue("action") == "edit" {
				data.Review = false
			} else if r.FormValue("action") == "preview" {
				preview, err := h.identity.PreviewManagedWorkspaceGrants(r.Context(), principal, target, revision, data.Draft)
				if err != nil {
					data.Error = "managed.grants_failed"
					if errors.Is(err, identity.ErrManagedGrantStale) {
						data.Error = "managed.grants_stale"
					}
				} else {
					data.Impact = preview.Impact
					data.GraphRevision = preview.GraphRevision
					data.Review = true
				}
			} else {
				limits, limitsErr := strconv.ParseBool(r.FormValue("impact_limits"))
				features, featuresErr := strconv.ParseBool(r.FormValue("impact_features"))
				connections, connectionsErr := strconv.ParseBool(r.FormValue("impact_connections"))
				graphRevision, graphErr := strconv.ParseInt(r.FormValue("impact_graph_revision"), 10, 64)
				if limitsErr != nil || featuresErr != nil || connectionsErr != nil || graphErr != nil || graphRevision < 0 {
					h.renderError(w, http.StatusBadRequest)
					return
				}
				impact := identity.ManagementGrants{Limits: identity.ManagementRight{Exercise: limits}, Features: identity.ManagementRight{Exercise: features}, Connections: identity.ManagementRight{Exercise: connections}}
				preview := identity.ManagedGrantPreview{Impact: impact, GraphRevision: graphRevision}
				proposal, err := h.identity.UpdateReviewedManagedWorkspaceGrants(r.Context(), principal, target, revision, data.Draft, preview, auditContext(r))
				if err != nil {
					data.Error = "managed.grants_failed"
					if errors.Is(err, identity.ErrManagedGrantStale) {
						data.Error = "managed.grants_stale"
					}
				} else if proposal == nil {
					data.Notice = "managed.grants_updated"
				} else {
					data.Notice = "managed.grants_requested"
				}
			}
		case "approve", "reject":
			if manager || !data.Owner {
				h.renderError(w, http.StatusForbidden)
				return
			}
			proposalID, err := id.DecodeKey(id.TypeManagedGrantProposal, r.FormValue("proposal"))
			if err != nil {
				h.renderError(w, http.StatusBadRequest)
				return
			}
			err = h.identity.ResolveManagedWorkspaceGrants(r.Context(), principal, proposalID, r.FormValue("action") == "approve", auditContext(r))
			if err != nil {
				data.Error = "managed.grants_stale"
			} else if r.FormValue("action") == "approve" {
				data.Notice = "managed.grants_approved"
			} else {
				data.Notice = "managed.grants_rejected"
			}
		default:
			h.renderError(w, http.StatusBadRequest)
			return
		}
		view, err = h.identity.ManagedWorkspaceGrants(r.Context(), principal, target)
		if err != nil {
			h.renderError(w, http.StatusForbidden)
			return
		}
		if data.Review && data.View.Revision != view.Revision {
			data.Review = false
			data.Error = "managed.grants_stale"
		}
		data.View = view
	}
	workspaces, err := h.identity.ListWorkspaces(r.Context(), session.UserID)
	if err != nil {
		h.renderError(w, http.StatusInternalServerError)
		return
	}
	page := viewmodel.PageData{Title: "Management grants", NavPage: "management", NavSection: "settings", CSRF: csrf, Workspace: workspaceByID(workspaces, workspace), Workspaces: workspaces}
	h.renderInvitationComponent(w, r, http.StatusOK, page, func(page viewmodel.PageData) templ.Component { data.Page = page; return managedGrantPage(data) })
}
