package uiapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"example.com/dynamis-code/apps-template/internal/identity"
)

// roleDetailService is the slice of the identity service the private UI
// adapter drives for the role editor. Every method re-authorizes inside
// the service: reads under any roles permission, preview/apply under the
// kind permission (create/update/delete) plus a roles permission, with
// delegation, name, inheritance, grant, and version checks.
type roleDetailService interface {
	ListWorkspaceRoles(ctx context.Context, actor identity.Principal) ([]identity.WorkspaceRole, error)
	GetWorkspaceRole(ctx context.Context, actor identity.Principal, roleID identity.WorkspaceRoleID) (identity.WorkspaceRole, error)
	ListWorkspaceRoleCatalog(ctx context.Context, actor identity.Principal) ([]identity.RoleCatalogEntry, error)
	PreviewWorkspaceRoleChange(ctx context.Context, actor identity.Principal, change identity.RoleChange, query identity.RoleImpactQuery) (identity.RoleImpact, error)
	ApplyWorkspaceRoleChange(ctx context.Context, actor identity.Principal, change identity.RoleChange, previewToken string, audit identity.AuditContext) error
}

// WithRoleDetail enables the role-detail operations backed by the identity
// service. Without it the operations stay unavailable (404), matching the
// legacy page registration.
func WithRoleDetail(service roleDetailService) Option {
	return func(h *Handler) { h.roleDetail = service }
}

type roleDetailGrantJSON struct {
	Permission string   `json:"permission"`
	Conditions []string `json:"conditions"`
}

type roleDetailRoleJSON struct {
	ID        string                `json:"id"`
	Name      string                `json:"name"`
	Version   int64                 `json:"version"`
	ParentIDs []string              `json:"parentIds"`
	Grants    []roleDetailGrantJSON `json:"grants"`
}

type roleDetailRoleOptionJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type roleDetailCatalogEntryJSON struct {
	Permission string   `json:"permission"`
	Group      string   `json:"group"`
	Action     string   `json:"action"`
	Conditions []string `json:"conditions"`
}

type roleDetailContextJSON struct {
	WorkspaceID int64                        `json:"workspaceId"`
	RoleID      string                       `json:"roleId"`
	Role        *roleDetailRoleJSON          `json:"role"`
	Roles       []roleDetailRoleOptionJSON   `json:"roles"`
	Catalog     []roleDetailCatalogEntryJSON `json:"catalog"`
	CanCreate   bool                         `json:"canCreate"`
	CanUpdate   bool                         `json:"canUpdate"`
	CanDelete   bool                         `json:"canDelete"`
}

// roleDetailActor mirrors the legacy roleSession gate: any roles
// permission opens the editor; the first that authorizes supplies the
// actor whose permission facts drive canCreate/canUpdate/canDelete.
func (h *Handler) roleDetailActor(w http.ResponseWriter, r *http.Request, session identity.Session, workspaceID identity.WorkspaceID) (identity.Principal, bool) {
	secret, _ := sessionSecret(r)
	for _, permission := range []identity.Permission{
		identity.RolesRead, identity.RolesCreate, identity.RolesUpdate, identity.RolesDelete, identity.RolesAssign,
	} {
		principal, err := h.identity.AuthenticateSessionForWorkspace(r.Context(), secret, workspaceID, permission)
		if err == nil {
			return principal, true
		}
	}
	writeProblem(w, http.StatusForbidden, "role-detail-denied", "The requested role is not available.", requestID(r))
	return identity.Principal{}, false
}

func roleDetailRoleValue(role identity.WorkspaceRole) roleDetailRoleJSON {
	out := roleDetailRoleJSON{
		ID: string(role.ID), Name: role.Name, Version: role.Version,
		ParentIDs: []string{}, Grants: []roleDetailGrantJSON{},
	}
	for _, parent := range role.ParentIDs {
		out.ParentIDs = append(out.ParentIDs, string(parent))
	}
	for _, grant := range role.Grants {
		entry := roleDetailGrantJSON{Permission: string(grant.Permission), Conditions: []string{}}
		for _, condition := range grant.Conditions {
			entry.Conditions = append(entry.Conditions, string(condition))
		}
		out.Grants = append(out.Grants, entry)
	}
	return out
}

// roleDetailContext builds the editor facts. Role id "new" is the legacy
// create mode: no stored role, expected version 0.
func (h *Handler) roleDetailContext(w http.ResponseWriter, r *http.Request, principal identity.Principal, workspaceID identity.WorkspaceID, roleID string) (roleDetailContextJSON, bool) {
	ctx := r.Context()
	roles, err := h.roleDetail.ListWorkspaceRoles(ctx, principal)
	if err != nil {
		roleDetailProblem(w, r, err)
		return roleDetailContextJSON{}, false
	}
	catalog, err := h.roleDetail.ListWorkspaceRoleCatalog(ctx, principal)
	if err != nil {
		roleDetailProblem(w, r, err)
		return roleDetailContextJSON{}, false
	}
	out := roleDetailContextJSON{
		WorkspaceID: int64(workspaceID), RoleID: roleID,
		Roles: []roleDetailRoleOptionJSON{}, Catalog: []roleDetailCatalogEntryJSON{},
		CanCreate: principal.Permissions[identity.RolesCreate],
		CanUpdate: principal.Permissions[identity.RolesUpdate],
		CanDelete: principal.Permissions[identity.RolesDelete],
	}
	for _, role := range roles {
		out.Roles = append(out.Roles, roleDetailRoleOptionJSON{ID: string(role.ID), Name: role.Name})
	}
	for _, entry := range catalog {
		row := roleDetailCatalogEntryJSON{
			Permission: string(entry.Permission), Group: entry.Group, Action: entry.Action, Conditions: []string{},
		}
		for _, condition := range entry.SupportedConditions {
			row.Conditions = append(row.Conditions, string(condition))
		}
		out.Catalog = append(out.Catalog, row)
	}
	if roleID != "new" {
		role, err := h.roleDetail.GetWorkspaceRole(ctx, principal, identity.WorkspaceRoleID(roleID))
		if err != nil {
			roleDetailProblem(w, r, err)
			return roleDetailContextJSON{}, false
		}
		value := roleDetailRoleValue(role)
		out.Role = &value
	}
	return out, true
}

func roleDetailProblem(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, identity.ErrRoleConflict):
		writeProblem(w, http.StatusConflict, "role-change-stale", "This preview is out of date. Refresh the role and review your changes again.", requestID(r))
	case errors.Is(err, identity.ErrInvalidRole):
		writeProblem(w, http.StatusUnprocessableEntity, "role-change-invalid", "The change is invalid. Review the role name, inheritance and grants.", requestID(r))
	case errors.Is(err, identity.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "role-not-found", "The requested role was not found.", requestID(r))
	case errors.Is(err, identity.ErrForbidden):
		writeProblem(w, http.StatusForbidden, "role-detail-denied", "The requested role is not available.", requestID(r))
	default:
		writeProblem(w, http.StatusInternalServerError, "role-detail-failed", "Unable to complete the role request.", requestID(r))
	}
}

func (h *Handler) getRoleDetail(w http.ResponseWriter, r *http.Request) {
	if h.roleDetail == nil {
		writeProblem(w, http.StatusNotFound, "role-not-found", "The requested role was not found.", requestID(r))
		return
	}
	session, ok := h.accountSession(w, r)
	if !ok {
		return
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return
	}
	principal, ok := h.roleDetailActor(w, r, session, workspaceID)
	if !ok {
		return
	}
	out, ok := h.roleDetailContext(w, r, principal, workspaceID, r.PathValue("roleId"))
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, out)
}

type roleDetailChangeInput struct {
	Kind            string                `json:"kind"`
	ExpectedVersion int64                 `json:"expectedVersion"`
	Name            string                `json:"name"`
	ParentIDs       []string              `json:"parentIds"`
	Grants          []roleDetailGrantJSON `json:"grants"`
	Search          string                `json:"search"`
	Page            int                   `json:"page"`
	PreviewToken    string                `json:"previewToken"`
	Confirm         bool                  `json:"confirm"`
}

// roleDetailChange maps the body onto a service change, pinning the kind
// to the path mode: "new" creates, any other id updates or deletes.
func roleDetailChange(roleID string, input roleDetailChangeInput) (identity.RoleChange, identity.Permission, bool) {
	kind := identity.RoleChangeKind(input.Kind)
	var permission identity.Permission
	switch kind {
	case identity.RoleChangeCreate:
		permission = identity.RolesCreate
	case identity.RoleChangeUpdate:
		permission = identity.RolesUpdate
	case identity.RoleChangeDelete:
		permission = identity.RolesDelete
	default:
		return identity.RoleChange{}, "", false
	}
	if roleID == "new" && kind != identity.RoleChangeCreate {
		return identity.RoleChange{}, "", false
	}
	if roleID != "new" && kind == identity.RoleChangeCreate {
		return identity.RoleChange{}, "", false
	}
	change := identity.RoleChange{Kind: kind, ExpectedVersion: input.ExpectedVersion, Draft: identity.WorkspaceRoleDraft{Name: input.Name}}
	if kind != identity.RoleChangeCreate {
		change.RoleID = identity.WorkspaceRoleID(roleID)
	}
	for _, parent := range input.ParentIDs {
		change.Draft.ParentIDs = append(change.Draft.ParentIDs, identity.WorkspaceRoleID(parent))
	}
	for _, grant := range input.Grants {
		value := identity.RoleGrant{Permission: identity.Permission(grant.Permission)}
		for _, condition := range grant.Conditions {
			value.Conditions = append(value.Conditions, identity.RoleCondition(condition))
		}
		change.Draft.Grants = append(change.Draft.Grants, value)
	}
	return change, permission, true
}

type roleDetailImpactMemberJSON struct {
	ID                    int64    `json:"id"`
	Email                 string   `json:"email"`
	Gains                 []string `json:"gains"`
	Losses                []string `json:"losses"`
	Uncertain             bool     `json:"uncertain"`
	BecomesRoleless       bool     `json:"becomesRoleless"`
	BecomesPermissionless bool     `json:"becomesPermissionless"`
}

type roleDetailImpactRoleJSON struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Gains     []string `json:"gains"`
	Losses    []string `json:"losses"`
	Uncertain bool     `json:"uncertain"`
}

type roleDetailImpactJSON struct {
	PreviewToken   string                       `json:"previewToken"`
	Members        []roleDetailImpactMemberJSON `json:"members"`
	DependentRoles []roleDetailImpactRoleJSON   `json:"dependentRoles"`
	MemberCount    int                          `json:"memberCount"`
	RoleCount      int                          `json:"roleCount"`
	Uncertain      bool                         `json:"uncertain"`
}

func permissionsJSON(permissions []identity.Permission) []string {
	out := []string{}
	for _, permission := range permissions {
		out = append(out, string(permission))
	}
	return out
}

// roleDetailMutationGuard enforces session, workspace, and CSRF before
// the body is read; the kind permission is authorized after decoding.
func (h *Handler) roleDetailMutationGuard(w http.ResponseWriter, r *http.Request) (identity.Session, identity.WorkspaceID, bool) {
	session, ok := h.accountSession(w, r)
	if !ok {
		return identity.Session{}, 0, false
	}
	workspaceID, ok := parseGeneralWorkspaceID(w, r)
	if !ok {
		return identity.Session{}, 0, false
	}
	if !h.accountCSRF(w, r, session) {
		return identity.Session{}, 0, false
	}
	return session, workspaceID, true
}

func (h *Handler) roleDetailKindActor(w http.ResponseWriter, r *http.Request, session identity.Session, workspaceID identity.WorkspaceID, permission identity.Permission) (identity.Principal, bool) {
	secret, _ := sessionSecret(r)
	principal, err := h.identity.AuthenticateSessionForWorkspace(r.Context(), secret, workspaceID, permission)
	if err != nil {
		writeProblem(w, http.StatusForbidden, "role-detail-denied", "The requested role is not available.", requestID(r))
		return identity.Principal{}, false
	}
	return principal, true
}

// decodeRoleDetailBody bounds the editor payload (a full grant matrix
// exceeds the small invitation body limit) and rejects unknown fields.
func (h *Handler) decodeRoleDetailBody(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid-request", "The request body is invalid.", requestID(r))
		return false
	}
	return true
}

// previewRoleDetail mirrors the legacy preview branch: the service
// validates the draft, delegation, and version, then records a
// single-use preview token the apply must echo with confirmation.
func (h *Handler) previewRoleDetail(w http.ResponseWriter, r *http.Request) {
	if h.roleDetail == nil {
		writeProblem(w, http.StatusNotFound, "role-not-found", "The requested role was not found.", requestID(r))
		return
	}
	session, workspaceID, ok := h.roleDetailMutationGuard(w, r)
	if !ok {
		return
	}
	var input roleDetailChangeInput
	if !h.decodeRoleDetailBody(w, r, &input) {
		return
	}
	change, permission, valid := roleDetailChange(r.PathValue("roleId"), input)
	if !valid {
		roleDetailProblem(w, r, identity.ErrInvalidRole)
		return
	}
	principal, ok := h.roleDetailKindActor(w, r, session, workspaceID, permission)
	if !ok {
		return
	}
	page := input.Page
	if page < 1 {
		page = 1
	}
	impact, err := h.roleDetail.PreviewWorkspaceRoleChange(r.Context(), principal, change, identity.RoleImpactQuery{Search: input.Search, Page: page, Limit: 20})
	if err != nil {
		roleDetailProblem(w, r, err)
		return
	}
	out := roleDetailImpactJSON{
		PreviewToken: impact.PreviewToken, Members: []roleDetailImpactMemberJSON{}, DependentRoles: []roleDetailImpactRoleJSON{},
		MemberCount: impact.MemberCount, RoleCount: impact.RoleCount, Uncertain: impact.Uncertain,
	}
	for _, member := range impact.Members {
		out.Members = append(out.Members, roleDetailImpactMemberJSON{
			ID: int64(member.ID), Email: member.Email,
			Gains: permissionsJSON(member.Gains), Losses: permissionsJSON(member.Losses),
			Uncertain: member.Uncertain, BecomesRoleless: member.BecomesRoleless,
			BecomesPermissionless: member.BecomesPermissionless,
		})
	}
	for _, role := range impact.DependentRoles {
		out.DependentRoles = append(out.DependentRoles, roleDetailImpactRoleJSON{
			ID: string(role.ID), Name: role.Name,
			Gains: permissionsJSON(role.Gains), Losses: permissionsJSON(role.Losses), Uncertain: role.Uncertain,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

// applyRoleDetail mirrors the legacy apply branch: confirmation plus
// the preview token, both verified by the service transaction.
func (h *Handler) applyRoleDetail(w http.ResponseWriter, r *http.Request) {
	if h.roleDetail == nil {
		writeProblem(w, http.StatusNotFound, "role-not-found", "The requested role was not found.", requestID(r))
		return
	}
	session, workspaceID, ok := h.roleDetailMutationGuard(w, r)
	if !ok {
		return
	}
	var input roleDetailChangeInput
	if !h.decodeRoleDetailBody(w, r, &input) {
		return
	}
	change, permission, valid := roleDetailChange(r.PathValue("roleId"), input)
	if !valid {
		roleDetailProblem(w, r, identity.ErrInvalidRole)
		return
	}
	principal, ok := h.roleDetailKindActor(w, r, session, workspaceID, permission)
	if !ok {
		return
	}
	if !input.Confirm {
		writeProblem(w, http.StatusUnprocessableEntity, "role-change-confirm-required", "Review and confirm the impact before applying.", requestID(r))
		return
	}
	audit := identity.AuditContext{RequestID: requestID(r), SourceAddress: r.RemoteAddr}
	if err := h.roleDetail.ApplyWorkspaceRoleChange(r.Context(), principal, change, input.PreviewToken, audit); err != nil {
		roleDetailProblem(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Saved bool `json:"saved"`
	}{Saved: true})
}
