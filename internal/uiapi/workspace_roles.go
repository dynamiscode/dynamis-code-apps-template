package uiapi

import (
	"errors"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type workspaceRoleJSON struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Version     int64    `json:"version"`
	ParentIDs   []string `json:"parentIds"`
	GrantCount  int      `json:"grantCount"`
	MemberCount *int     `json:"memberCount"`
}

type workspaceRolesContextJSON struct {
	WorkspaceID int64               `json:"workspaceId"`
	CanCreate   bool                `json:"canCreate"`
	CanUpdate   bool                `json:"canUpdate"`
	CanDelete   bool                `json:"canDelete"`
	Roles       []workspaceRoleJSON `json:"roles"`
}

// workspaceRolesList serves the read-only roles list. The gate mirrors the
// legacy page exactly: any one of roles:read/create/update/delete/assign
// opens it (403 for a member without any, 404 concealing the workspace
// otherwise), and the identity service rechecks the same gate while listing.
// Member counts are direct workspace-role assignments from Go and are
// reported only when the caller can also read members; otherwise they stay
// concealed (null), as member detail is on the legacy page.
func (h *Handler) workspaceRolesList(w http.ResponseWriter, r *http.Request) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	var principal identity.Principal
	canCreate, canUpdate, canDelete := false, false, false
	allowed := false
	for _, permission := range []identity.Permission{
		identity.RolesRead, identity.RolesCreate, identity.RolesUpdate, identity.RolesDelete, identity.RolesAssign,
	} {
		authorized, err := h.identity.Authorize(ctx, session.UserID, workspaceID, permission)
		if err != nil {
			continue
		}
		allowed = true
		principal = authorized
		switch permission {
		case identity.RolesCreate:
			canCreate = true
		case identity.RolesUpdate:
			canUpdate = true
		case identity.RolesDelete:
			canDelete = true
		}
	}
	if !allowed {
		status, code := http.StatusNotFound, "roles-not-found"
		if h.workspaceExportIsMember(r, session.UserID, workspaceID) {
			status, code = http.StatusForbidden, "roles-denied"
		}
		writeProblem(w, status, code, "The requested roles list is not available.", requestID(r))
		return
	}
	roles, err := h.identity.ListWorkspaceRoles(ctx, principal)
	if err != nil {
		if errors.Is(err, identity.ErrForbidden) {
			writeProblem(w, http.StatusForbidden, "roles-denied", "The requested roles list is not available.", requestID(r))
			return
		}
		writeProblem(w, http.StatusInternalServerError, "roles-failed", "Unable to load the roles list.", requestID(r))
		return
	}
	counts := h.workspaceRoleMemberCounts(r, principal)
	out := make([]workspaceRoleJSON, 0, len(roles))
	for _, role := range roles {
		parentIDs := make([]string, 0, len(role.ParentIDs))
		for _, parent := range role.ParentIDs {
			parentIDs = append(parentIDs, string(parent))
		}
		entry := workspaceRoleJSON{
			ID:         string(role.ID),
			Name:       role.Name,
			Version:    role.Version,
			ParentIDs:  parentIDs,
			GrantCount: len(role.Grants),
		}
		if counts != nil {
			count := counts[role.ID]
			entry.MemberCount = &count
		}
		out = append(out, entry)
	}
	writeJSON(w, http.StatusOK, workspaceRolesContextJSON{
		WorkspaceID: int64(workspaceID),
		CanCreate:   canCreate,
		CanUpdate:   canUpdate,
		CanDelete:   canDelete,
		Roles:       out,
	})
}

// workspaceRoleMemberCounts returns direct-assignment counts per role when
// the caller can read members and every member's workspace roles resolve;
// any failure conceals all counts (nil), never a partial or guessed number.
func (h *Handler) workspaceRoleMemberCounts(r *http.Request, principal identity.Principal) map[identity.WorkspaceRoleID]int {
	members, err := h.identity.ListMembers(r.Context(), principal)
	if err != nil {
		return nil
	}
	counts := map[identity.WorkspaceRoleID]int{}
	for _, member := range members {
		roleIDs, err := h.identity.ListMemberWorkspaceRoles(r.Context(), principal, member.ID)
		if err != nil {
			return nil
		}
		for _, roleID := range roleIDs {
			counts[roleID]++
		}
	}
	return counts
}
