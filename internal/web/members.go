package web

import (
	"net/http"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/web/viewmodel"
	"github.com/a-h/templ"
)

func (h *Handler) memberMutationError(w http.ResponseWriter, r *http.Request, principal identity.Principal, session identity.Session, csrf string, memberID identity.MemberID, message string) {
	workspaces, err := h.identity.ListWorkspaces(r.Context(), session.UserID)
	if err != nil {
		h.renderError(w, http.StatusInternalServerError)
		return
	}
	data := viewmodel.PageData{
		Title: "Members", NavPage: "members", NavSection: "settings", CSRF: csrf,
		Workspace: workspaceByID(workspaces, principal.WorkspaceID), Workspaces: workspaces,
		CurrentUserID: session.UserID, Error: message,
		CanManage: principal.Permissions[identity.MembersDelete], CanTransfer: principal.Permissions[identity.OwnershipTransfer],
	}
	canRead := principal.Permissions[identity.MembersRead]
	blind := !canRead && principal.Permissions[identity.MembersDelete]
	var member identity.MemberSummary
	found := false
	if canRead {
		members, err := h.identity.ListMembers(r.Context(), principal)
		if err != nil {
			h.renderError(w, http.StatusInternalServerError)
			return
		}
		for _, candidate := range members {
			if candidate.ID == memberID {
				member, found = candidate, true
				break
			}
		}
		role := identity.Role(r.FormValue("role"))
		if found && member.Role != identity.Owner && member.UserID != session.UserID && r.FormValue("action") == "role" && (role == identity.Admin || role == identity.Member) {
			member.Role = role
		}
	}
	h.renderSettingsPage(w, r, http.StatusUnprocessableEntity, data, func(data viewmodel.PageData) templ.Component {
		return memberMutationErrorPage(data, member, found, blind, r.FormValue("member_id"))
	})
}
