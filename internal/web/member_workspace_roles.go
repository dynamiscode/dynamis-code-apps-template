package web

import (
	"errors"
	"net/http"
	"strings"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
	"github.com/a-h/templ"
)

type memberRoleChoice struct {
	Role     identity.WorkspaceRole
	Selected bool
	Grants   []identity.RoleGrant
}

func roleConditionsText(data viewmodel.PageData, conditions []identity.RoleCondition) string {
	values := make([]string, len(conditions))
	for i, condition := range conditions {
		switch condition {
		case identity.RoleConditionCreatedByCurrentMember:
			values[i] = data.T("members.condition_created")
		case identity.RoleConditionAssignedToCurrentMember:
			values[i] = data.T("members.condition_assigned")
		default:
			values[i] = string(condition)
		}
	}
	return strings.Join(values, " "+data.T("members.condition_and")+" ")
}

func memberRoleChoices(roles []identity.WorkspaceRole, selected []identity.WorkspaceRoleID) []memberRoleChoice {
	byID := make(map[identity.WorkspaceRoleID]identity.WorkspaceRole, len(roles))
	chosen := make(map[identity.WorkspaceRoleID]bool, len(selected))
	for _, role := range roles {
		byID[role.ID] = role
	}
	for _, id := range selected {
		chosen[id] = true
	}
	choices := make([]memberRoleChoice, 0, len(roles))
	for _, role := range roles {
		choice := memberRoleChoice{Role: role, Selected: chosen[role.ID]}
		seen := map[identity.WorkspaceRoleID]bool{}
		var visit func(identity.WorkspaceRoleID)
		visit = func(id identity.WorkspaceRoleID) {
			if seen[id] {
				return
			}
			seen[id] = true
			current, ok := byID[id]
			if !ok {
				return
			}
			choice.Grants = append(choice.Grants, current.Grants...)
			for _, parent := range current.ParentIDs {
				visit(parent)
			}
		}
		visit(role.ID)
		choices = append(choices, choice)
	}
	for _, id := range selected {
		if _, ok := byID[id]; !ok {
			choices = append(choices, memberRoleChoice{Role: identity.WorkspaceRole{ID: id, WorkspaceRoleDraft: identity.WorkspaceRoleDraft{Name: string(id)}}, Selected: true})
		}
	}
	return choices
}

func (h *Handler) memberWorkspaceRolesPage(w http.ResponseWriter, r *http.Request) {
	workspaceID := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	principal, session, csrf, ok := h.workspaceSession(w, r, workspaceID, identity.RolesAssign)
	if !ok {
		return
	}
	memberID, err := identity.ParseMemberID(r.URL.Query().Get("workspace_roles"))
	if err != nil {
		h.renderError(w, http.StatusBadRequest)
		return
	}
	selected, err := h.identity.ListMemberWorkspaceRoles(r.Context(), principal, memberID)
	if err != nil {
		h.renderError(w, memberRoleErrorStatus(err))
		return
	}
	h.renderMemberWorkspaceRoles(w, r, principal, session, csrf, memberID, selected, http.StatusOK)
}

func (h *Handler) memberWorkspaceRolesMutation(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		h.renderError(w, http.StatusBadRequest)
		return
	}
	workspaceID := identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId"))
	memberID, err := identity.ParseMemberID(r.FormValue("member_id"))
	if err != nil {
		h.renderError(w, http.StatusBadRequest)
		return
	}
	selected := make([]identity.WorkspaceRoleID, 0, len(r.PostForm["workspace_role"]))
	for _, id := range r.PostForm["workspace_role"] {
		selected = append(selected, identity.WorkspaceRoleID(id))
	}
	session, csrf, ok := h.session(w, r)
	if !ok {
		return
	}
	if !h.identity.VerifyCSRF(r.Context(), session.ID, r.FormValue("csrf")) {
		h.renderError(w, http.StatusForbidden)
		return
	}
	principal, err := h.identity.AuthenticateSessionForWorkspace(r.Context(), cookieValue(r, "session"), workspaceID, identity.RolesAssign)
	if err != nil {
		h.renderMemberRoleDraft(w, r, workspaceID, selected, http.StatusForbidden)
		return
	}
	principal.AuthMethod, principal.AuthLevel = session.AuthMethod, session.AuthLevel
	err = h.identity.SetMemberWorkspaceRoles(r.Context(), principal, memberID, selected, auditContext(r))
	if err != nil {
		h.renderMemberWorkspaceRoles(w, r, principal, session, csrf, memberID, selected, memberRoleErrorStatus(err))
		return
	}
	h.redirect(w, r, "/workspaces/"+workspaceID.String()+"/settings/members")
}

func memberRoleErrorStatus(err error) int {
	if errors.Is(err, identity.ErrForbidden) {
		return http.StatusForbidden
	}
	if errors.Is(err, identity.ErrNotFound) {
		return http.StatusNotFound
	}
	return http.StatusUnprocessableEntity
}

func (h *Handler) renderMemberWorkspaceRoles(w http.ResponseWriter, r *http.Request, principal identity.Principal, session identity.Session, csrf string, memberID identity.MemberID, selected []identity.WorkspaceRoleID, status int) {
	roles, err := h.identity.ListWorkspaceRoles(r.Context(), principal)
	if err != nil {
		h.renderMemberRoleDraft(w, r, principal.WorkspaceID, selected, memberRoleErrorStatus(err))
		return
	}
	members, err := h.identity.ListMembers(r.Context(), principal)
	if err != nil {
		h.renderMemberRoleDraft(w, r, principal.WorkspaceID, selected, memberRoleErrorStatus(err))
		return
	}
	var member identity.MemberSummary
	found := false
	for _, candidate := range members {
		if candidate.ID == memberID {
			member, found = candidate, true
			break
		}
	}
	if !found {
		h.renderMemberRoleDraft(w, r, principal.WorkspaceID, selected, http.StatusNotFound)
		return
	}
	workspaces, err := h.identity.ListWorkspaces(r.Context(), session.UserID)
	if err != nil {
		h.renderMemberRoleDraft(w, r, principal.WorkspaceID, selected, http.StatusInternalServerError)
		return
	}
	data := viewmodel.PageData{Title: "Members", NavPage: "members", NavSection: "settings", CSRF: csrf, Workspace: workspaceByID(workspaces, principal.WorkspaceID), Workspaces: workspaces}
	if status != http.StatusOK {
		data.ErrorKey = "members.assignment_error"
	}
	choices := memberRoleChoices(roles, selected)
	h.renderSettingsPage(w, r, status, data, func(data viewmodel.PageData) templ.Component {
		return memberWorkspaceRolesView(data, member, choices, selected)
	})
}

func (h *Handler) renderMemberRoleDraft(w http.ResponseWriter, r *http.Request, workspaceID identity.WorkspaceID, selected []identity.WorkspaceRoleID, status int) {
	ids := make([]string, len(selected))
	for i, id := range selected {
		ids[i] = string(id)
	}
	data := viewmodel.PageData{Title: "Members", NavPage: "members", NavSection: "settings", Workspace: workspaceByID(nil, workspaceID), ErrorKey: "members.assignment_error"}
	h.renderSettingsPage(w, r, status, data, func(data viewmodel.PageData) templ.Component {
		return memberWorkspaceRoleDraftView(data, strings.Join(ids, "\n"))
	})
}
