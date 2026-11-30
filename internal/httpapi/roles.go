package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type roleGrant struct {
	Permission identity.Permission      `json:"permission"`
	Conditions []identity.RoleCondition `json:"conditions"`
}

type roleDraft struct {
	Name      string                     `json:"name"`
	ParentIDs []identity.WorkspaceRoleID `json:"parentIds"`
	Grants    []roleGrant                `json:"grants"`
}

type roleChange struct {
	Kind            identity.RoleChangeKind  `json:"kind"`
	RoleID          identity.WorkspaceRoleID `json:"roleId"`
	ExpectedVersion int64                    `json:"expectedVersion"`
	Draft           roleDraft                `json:"draft"`
}

func (c roleChange) domain() identity.RoleChange {
	grants := make([]identity.RoleGrant, len(c.Draft.Grants))
	for i, grant := range c.Draft.Grants {
		grants[i] = identity.RoleGrant{Permission: grant.Permission, Conditions: grant.Conditions}
	}
	return identity.RoleChange{Kind: c.Kind, RoleID: c.RoleID, ExpectedVersion: c.ExpectedVersion, Draft: identity.WorkspaceRoleDraft{Name: c.Draft.Name, ParentIDs: c.Draft.ParentIDs, Grants: grants}}
}

func roleDTO(role identity.WorkspaceRole) map[string]any {
	grants := make([]roleGrant, len(role.Grants))
	for i, grant := range role.Grants {
		conditions := append([]identity.RoleCondition{}, grant.Conditions...)
		grants[i] = roleGrant{Permission: grant.Permission, Conditions: conditions}
	}
	return map[string]any{"id": role.ID, "version": role.Version, "name": role.Name, "parentIds": append([]identity.WorkspaceRoleID{}, role.ParentIDs...), "grants": grants}
}

func (h *handler) roleBearer(w http.ResponseWriter, r *http.Request, permission identity.Permission) (identity.Principal, bool) {
	return h.workspaceBearer(w, r, identity.ParseWorkspaceIDOrZero(r.PathValue("workspaceId")), permission)
}

func (h *handler) roleReader(w http.ResponseWriter, r *http.Request) (identity.Principal, bool) {
	actor, ok := h.roleBearer(w, r, "")
	if !ok {
		return actor, false
	}
	for _, permission := range []identity.Permission{identity.RolesRead, identity.RolesCreate, identity.RolesUpdate, identity.RolesDelete, identity.RolesAssign} {
		if actor.Permissions[permission] {
			return actor, true
		}
	}
	writeProblem(w, r, http.StatusForbidden, "insufficient-scope", "The credential lacks the required scope.")
	return identity.Principal{}, false
}

func (h *handler) listWorkspaceRoles(w http.ResponseWriter, r *http.Request) {
	if len(r.URL.Query()) != 0 {
		h.invalidRequest(w, r, "The request parameters are invalid.")
		return
	}
	actor, ok := h.roleReader(w, r)
	if !ok {
		return
	}
	roles, err := h.identity.ListWorkspaceRoles(r.Context(), actor)
	if err != nil {
		h.roleProblem(w, r, err)
		return
	}
	result := make([]map[string]any, len(roles))
	for i, role := range roles {
		result[i] = roleDTO(role)
	}
	writeJSON(w, http.StatusOK, map[string]any{"roles": result})
}

func (h *handler) listWorkspaceRoleCatalog(w http.ResponseWriter, r *http.Request) {
	if len(r.URL.Query()) != 0 {
		h.invalidRequest(w, r, "The request parameters are invalid.")
		return
	}
	actor, ok := h.roleReader(w, r)
	if !ok {
		return
	}
	catalog, err := h.identity.ListWorkspaceRoleCatalog(r.Context(), actor)
	if err != nil {
		h.roleProblem(w, r, err)
		return
	}
	result := make([]map[string]any, len(catalog))
	for i, entry := range catalog {
		result[i] = map[string]any{"permission": entry.Permission, "group": entry.Group, "action": entry.Action, "supportedConditions": append([]identity.RoleCondition{}, entry.SupportedConditions...)}
	}
	writeJSON(w, http.StatusOK, map[string]any{"catalog": result})
}

func (h *handler) getWorkspaceRole(w http.ResponseWriter, r *http.Request) {
	if len(r.URL.Query()) != 0 {
		h.invalidRequest(w, r, "The request parameters are invalid.")
		return
	}
	actor, ok := h.roleReader(w, r)
	if !ok {
		return
	}
	role, err := h.identity.GetWorkspaceRole(r.Context(), actor, identity.WorkspaceRoleID(r.PathValue("roleId")))
	if err != nil {
		h.roleProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, roleDTO(role))
}

func (h *handler) roleChangeRequest(w http.ResponseWriter, r *http.Request, change roleChange) (identity.Principal, bool) {
	var permission identity.Permission
	switch change.Kind {
	case identity.RoleChangeCreate:
		permission = identity.RolesCreate
	case identity.RoleChangeUpdate:
		permission = identity.RolesUpdate
	case identity.RoleChangeDelete:
		permission = identity.RolesDelete
	default:
		h.invalidRequest(w, r, "The role change kind is invalid.")
		return identity.Principal{}, false
	}
	return h.roleBearer(w, r, permission)
}

func (h *handler) previewWorkspaceRoleChange(w http.ResponseWriter, r *http.Request) {
	if !onlyQuery(r, "search", "page", "limit") {
		h.invalidRequest(w, r, "The collection parameters are invalid.")
		return
	}
	page, ok := parsePage(r.URL.Query())
	if !ok {
		h.invalidRequest(w, r, "The page is invalid.")
		return
	}
	limit := h.cfg.DefaultPageSize
	if raw := r.URL.Query().Get("limit"); raw != "" {
		var err error
		limit, err = strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > h.cfg.MaxPageSize {
			h.invalidRequest(w, r, "The page limit is invalid.")
			return
		}
	}
	var change roleChange
	if err := decodeJSON(r, &change); err != nil {
		h.badJSON(w, r, err)
		return
	}
	actor, ok := h.roleChangeRequest(w, r, change)
	if !ok {
		return
	}
	impact, err := h.identity.PreviewWorkspaceRoleChange(r.Context(), actor, change.domain(), identity.RoleImpactQuery{Search: r.URL.Query().Get("search"), Page: page, Limit: limit})
	if err != nil {
		h.roleProblem(w, r, err)
		return
	}
	members := make([]map[string]any, len(impact.Members))
	for i, member := range impact.Members {
		members[i] = map[string]any{"id": member.ID, "email": member.Email, "gains": append([]identity.Permission{}, member.Gains...), "losses": append([]identity.Permission{}, member.Losses...), "uncertain": member.Uncertain, "becomesRoleless": member.BecomesRoleless, "becomesPermissionless": member.BecomesPermissionless}
	}
	roles := make([]map[string]any, len(impact.DependentRoles))
	for i, role := range impact.DependentRoles {
		roles[i] = map[string]any{"id": role.ID, "name": role.Name, "gains": append([]identity.Permission{}, role.Gains...), "losses": append([]identity.Permission{}, role.Losses...), "uncertain": role.Uncertain}
	}
	writeJSON(w, http.StatusOK, map[string]any{"previewToken": impact.PreviewToken, "members": members, "dependentRoles": roles, "memberCount": impact.MemberCount, "roleCount": impact.RoleCount, "uncertain": impact.Uncertain})
}

func (h *handler) applyWorkspaceRoleChange(w http.ResponseWriter, r *http.Request) {
	if len(r.URL.Query()) != 0 {
		h.invalidRequest(w, r, "The request parameters are invalid.")
		return
	}
	var input struct {
		Change       roleChange `json:"change"`
		PreviewToken string     `json:"previewToken"`
	}
	if err := decodeJSON(r, &input); err != nil {
		h.badJSON(w, r, err)
		return
	}
	if input.PreviewToken == "" {
		h.invalidRequest(w, r, "A preview token is required.")
		return
	}
	actor, ok := h.roleChangeRequest(w, r, input.Change)
	if !ok {
		return
	}
	if err := h.identity.ApplyWorkspaceRoleChange(r.Context(), actor, input.Change.domain(), input.PreviewToken, h.auditContext(r)); err != nil {
		h.roleProblem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) listMemberWorkspaceRoles(w http.ResponseWriter, r *http.Request) {
	if len(r.URL.Query()) != 0 {
		h.invalidRequest(w, r, "The request parameters are invalid.")
		return
	}
	actor, ok := h.roleBearer(w, r, identity.RolesAssign)
	if !ok {
		return
	}
	member, _ := identity.ParseMemberID(r.PathValue("memberId"))
	roles, err := h.identity.ListMemberWorkspaceRoles(r.Context(), actor, member)
	if err != nil {
		h.roleProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"roleIds": append([]identity.WorkspaceRoleID{}, roles...)})
}

func (h *handler) setMemberWorkspaceRoles(w http.ResponseWriter, r *http.Request) {
	if len(r.URL.Query()) != 0 {
		h.invalidRequest(w, r, "The request parameters are invalid.")
		return
	}
	actor, ok := h.roleBearer(w, r, identity.RolesAssign)
	if !ok {
		return
	}
	var input struct {
		RoleIDs *[]identity.WorkspaceRoleID `json:"roleIds"`
	}
	if err := decodeJSON(r, &input); err != nil {
		h.badJSON(w, r, err)
		return
	}
	if input.RoleIDs == nil {
		h.invalidRequest(w, r, "The role IDs are required.")
		return
	}
	member, _ := identity.ParseMemberID(r.PathValue("memberId"))
	if err := h.identity.SetMemberWorkspaceRoles(r.Context(), actor, member, *input.RoleIDs, h.auditContext(r)); err != nil {
		h.roleProblem(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) roleProblem(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, identity.ErrRoleConflict) {
		writeProblem(w, r, http.StatusConflict, "role-conflict", "The role change is stale. Refresh and preview again.")
		return
	}
	if errors.Is(err, identity.ErrInvalidRole) {
		h.invalidRequest(w, r, "The role request is invalid.")
		return
	}
	if errors.Is(err, identity.ErrForbidden) || errors.Is(err, identity.ErrNotFound) {
		h.identityProblem(w, r, err)
		return
	}
	h.internal(w, r)
}
