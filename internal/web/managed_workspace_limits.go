package web

import (
	"net/http"
	"strconv"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
	"github.com/a-h/templ"
)

func limitText(value *int64) string {
	if value == nil {
		return ""
	}
	return strconv.FormatInt(*value, 10)
}

func parseManagedLimit(value string) (*int64, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil || n < 0 {
		return nil, identity.ErrInvalidProfile
	}
	return &n, nil
}

func (h *Handler) managedLimitsPage(w http.ResponseWriter, r *http.Request) {
	workspace := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	target := identity.ParseWorkspaceIDOrZero(r.PathValue("targetId"))
	if r.PathValue("targetId") == "" {
		target = workspace
	}
	principal, session, csrf, ok := h.workspaceSession(w, r, workspace, identity.WorkspaceRead)
	if !ok {
		return
	}
	view, err := h.identity.ManagedLimits(r.Context(), principal, target)
	if err != nil && r.Method != http.MethodPost {
		h.renderError(w, http.StatusForbidden)
		return
	}
	data := managedLimitsPageData{View: view, Path: r.URL.Path, Descendants: limitText(view.Direct.Descendants), Memberships: limitText(view.Direct.Memberships), Clients: limitText(view.Direct.Clients), ClientsEnabled: h.clientsEnabled, RetainedBytes: limitText(view.Direct.RetainedBytes), FilesEnabled: h.files != nil}
	if r.Method == http.MethodPost {
		if r.ParseForm() != nil || !h.identity.VerifyCSRF(r.Context(), session.ID, r.FormValue("csrf")) {
			h.renderError(w, http.StatusForbidden)
			return
		}
		data.Descendants, data.Memberships = r.FormValue("descendants"), r.FormValue("memberships")
		if h.files != nil {
			data.RetainedBytes = r.FormValue("retainedBytes")
		}
		if h.clientsEnabled {
			data.Clients = r.FormValue("clients")
		}
		if err != nil || !view.Editable {
			data.Error = "managed.limits_authority"
			data.View.Editable = true
		} else {
			descendants, e1 := parseManagedLimit(data.Descendants)
			memberships, e2 := parseManagedLimit(data.Memberships)
			clients, e3 := parseManagedLimit(data.Clients)
			retainedBytes := view.Direct.RetainedBytes
			var e4 error
			if h.files != nil {
				retainedBytes, e4 = parseManagedLimit(data.RetainedBytes)
			}
			if e1 != nil || e2 != nil || e3 != nil || e4 != nil {
				data.Error = "managed.limits_invalid"
			} else if r.FormValue("action") == "save" {
				if err := h.identity.SetManagedLimits(r.Context(), principal, target, identity.ManagedWorkspaceLimits{Descendants: descendants, Memberships: memberships, Clients: clients, RetainedBytes: retainedBytes}, auditContext(r)); err != nil {
					data.Error = "managed.limits_authority"
				} else {
					data.Notice = "managed.limits_saved"
				}
			} else if r.FormValue("action") == "review" {
				data.Review = true
			}
		}
	}
	workspaces, err := h.identity.ListWorkspaces(r.Context(), session.UserID)
	if err != nil {
		h.renderError(w, http.StatusInternalServerError)
		return
	}
	page := viewmodel.PageData{Title: "Limits", NavPage: "management", NavSection: "settings", CSRF: csrf, Workspace: workspaceByID(workspaces, workspace), Workspaces: workspaces}
	h.renderInvitationComponent(w, r, http.StatusOK, page, func(page viewmodel.PageData) templ.Component { data.Page = page; return managedLimitsPage(data) })
}
