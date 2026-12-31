package identityusecases

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	ident "example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

// useCaseMeta builds metadata for identity use cases on the private UI and
// public API surfaces. Both surfaces share the same domain contract. Reads are
// ordinary; writes declare an explicit high-risk category when they change
// access, credentials, or external delivery.
func useCaseMeta(id, title, description string, permissions []ident.Permission, risk usecases.Risk, classification usecases.ActionClassification, scope usecases.ScopeKind, auditAction, recovery string) usecases.Meta {
	return usecases.Meta{
		ID: id, Version: "v1", Title: title, Description: description,
		Permissions: permissions, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: risk, Classification: classification,
		AuditAction: auditAction, Recovery: recovery, Scope: scope,
		SupportedSurfaces: []usecases.Surface{usecases.SurfacePrivateUI, usecases.SurfaceAPI},
		DefaultSurfaces:   []usecases.Surface{usecases.SurfacePrivateUI, usecases.SurfaceAPI},
	}
}

const (
	invitationsRead   ident.Permission = "invitations:read"
	invitationsCreate ident.Permission = "invitations:create"
	invitationsResend ident.Permission = "invitations:resend"
	invitationsDelete ident.Permission = "invitations:delete"
)

// ---- inputs ----

type membersListUseCaseInput struct {
	Query string `json:"q,omitempty"`
	Email string `json:"email,omitempty"`
	Role  string `json:"role,omitempty"`
	Sort  string `json:"sort,omitempty"`
	Page  int    `json:"page,omitempty"`
	Limit int    `json:"limit,omitempty"`
}

type memberRoleUseCaseInput struct {
	MemberID int64  `json:"memberId,omitempty"`
	Role     string `json:"role,omitempty"`
}

type memberRemoveUseCaseInput struct {
	MemberID int64 `json:"memberId,omitempty"`
}

type memberRolesListUseCaseInput struct {
	MemberID int64 `json:"memberId,omitempty"`
}

type memberRolesSetUseCaseInput struct {
	MemberID int64    `json:"memberId,omitempty"`
	RoleIDs  []string `json:"roleIds,omitempty"`
}

type roleGetUseCaseInput struct {
	RoleID string `json:"roleId,omitempty"`
}

type roleChangeUseCase struct {
	Kind            string           `json:"kind"`
	RoleID          string           `json:"roleId,omitempty"`
	ExpectedVersion int64            `json:"expectedVersion"`
	Draft           roleDraftUseCase `json:"draft"`
	Search          string           `json:"search,omitempty"`
	Page            int              `json:"page,omitempty"`
	Limit           int              `json:"limit,omitempty"`
	PreviewToken    string           `json:"previewToken,omitempty"`
	Confirm         bool             `json:"confirm,omitempty"`
}

func (input roleChangeUseCase) roleRef() string {
	if input.RoleID != "" {
		return input.RoleID
	}
	return "new"
}

func identityAudit(ex usecases.Execution) ident.AuditContext {
	return ident.AuditContext{RequestID: ex.RequestID}
}

func invalidUseCaseInput(message string) error {
	return fmt.Errorf("%w: %s", usecases.ErrInvalidInput, message)
}

type roleGrantUseCase struct {
	Permission string   `json:"permission"`
	Conditions []string `json:"conditions,omitempty"`
}

type roleDraftUseCase struct {
	Name      string             `json:"name"`
	ParentIDs []string           `json:"parentIds,omitempty"`
	Grants    []roleGrantUseCase `json:"grants,omitempty"`
}

func roleDraftOf(input roleDraftUseCase) ident.WorkspaceRoleDraft {
	draft := ident.WorkspaceRoleDraft{Name: input.Name}
	for _, parent := range input.ParentIDs {
		draft.ParentIDs = append(draft.ParentIDs, ident.WorkspaceRoleID(parent))
	}
	for _, grant := range input.Grants {
		value := ident.RoleGrant{Permission: ident.Permission(grant.Permission)}
		for _, condition := range grant.Conditions {
			value.Conditions = append(value.Conditions, ident.RoleCondition(condition))
		}
		draft.Grants = append(draft.Grants, value)
	}
	return draft
}

func roleChangesOf(input roleChangeUseCase) ident.RoleChange {
	return ident.RoleChange{
		Kind: ident.RoleChangeKind(input.Kind), RoleID: ident.WorkspaceRoleID(input.RoleID),
		ExpectedVersion: input.ExpectedVersion, Draft: roleDraftOf(input.Draft),
	}
}

type invitationCreateUseCaseInput struct {
	Email               string   `json:"email"`
	Role                string   `json:"role"`
	RoleIDs             []string `json:"roleIds,omitempty"`
	LifetimeMinutes     int      `json:"lifetimeMinutes,omitempty"`
	ReplaceInvitationID string   `json:"replaceInvitationId,omitempty"`
}

type invitationUseCaseResult struct {
	InvitationID string `json:"invitationId,omitempty"`
	Email        string `json:"email,omitempty"`
	Secret       string `json:"secret,omitempty"`
	Revoked      bool   `json:"revoked,omitempty"`
}

type invitationIDUseCaseInput struct {
	InvitationID    string `json:"invitationId"`
	LifetimeMinutes int    `json:"lifetimeMinutes,omitempty"`
	Confirm         bool   `json:"confirm,omitempty"`
}

type invitationCheckUseCaseInput struct {
	Email               string `json:"email"`
	ReplaceInvitationID string `json:"replaceInvitationId,omitempty"`
}

type invitationCheckUseCaseResult struct {
	Email     string `json:"email"`
	Available bool   `json:"available"`
}

type memberTokenListUseCaseInput struct {
	MemberID int64 `json:"memberId,omitempty"`
}

type memberTokenCreateUseCaseInput struct {
	MemberID  int64    `json:"memberId"`
	Name      string   `json:"name"`
	Scopes    []string `json:"scopes"`
	ExpiresAt string   `json:"expiresAt,omitempty"`
}

type memberTokenUpdateUseCaseInput struct {
	MemberID int64    `json:"memberId"`
	TokenID  int64    `json:"tokenId"`
	Scopes   []string `json:"scopes"`
}

type memberTokenRevokeUseCaseInput struct {
	MemberID int64 `json:"memberId"`
	TokenID  int64 `json:"tokenId"`
}

type tokenCreateUseCaseInput struct {
	Name      string   `json:"name"`
	Scopes    []string `json:"scopes"`
	ExpiresAt string   `json:"expiresAt,omitempty"`
}

type tokenUpdateUseCaseInput struct {
	TokenID string   `json:"tokenId"`
	Scopes  []string `json:"scopes"`
}

type tokenIDUseCaseInput struct {
	TokenID string `json:"tokenId"`
}

func parseTokenScopes(values []string) []ident.Permission {
	scopes := make([]ident.Permission, 0, len(values))
	for _, value := range values {
		scopes = append(scopes, ident.Permission(value))
	}
	return scopes
}

func parseTokenExpiry(raw string) (*time.Time, error) {
	if raw == "" {
		return nil, nil
	}
	if value, err := time.Parse("2006-01-02", raw); err == nil {
		return &value, nil
	}
	if value, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return &value, nil
	}
	return nil, invalidUseCaseInput("expiresAt must use YYYY-MM-DD")
}

type provisioningDefaultRoleUseCaseInput struct {
	RoleID string `json:"roleId"`
}

type ownershipContextUseCaseInput struct {
	AuthMethod string `json:"authMethod,omitempty"`
	ProofReady bool   `json:"proofReady,omitempty"`
}

type ownershipMutationUseCaseInput struct {
	SessionSecret string `json:"sessionSecret"`
	MemberID      int64  `json:"memberId,omitempty"`
	Password      string `json:"password,omitempty"`
	OIDCProof     string `json:"oidcProof,omitempty"`
	APIToken      string `json:"apiToken,omitempty"`
}

type allowanceAccountUseCaseView struct {
	UserID int64  `json:"userId"`
	Email  string `json:"email"`
	Limit  *int64 `json:"limit"`
	Count  int64  `json:"count"`
}

type allowanceListUseCaseResult struct {
	Accounts   []allowanceAccountUseCaseView `json:"accounts"`
	Incomplete bool                          `json:"incomplete"`
}

type allowanceSetUseCaseInput struct {
	UserID           int64  `json:"userId"`
	Limit            *int64 `json:"limit,omitempty"`
	ReviewCount      *int64 `json:"reviewCount,omitempty"`
	ReviewIncomplete *bool  `json:"reviewIncomplete,omitempty"`
}

type creatorAttestUseCaseInput struct {
	WorkspaceID int64  `json:"workspaceId"`
	UserID      int64  `json:"userId"`
	Reference   string `json:"reference"`
	Attested    bool   `json:"attested"`
}

type creatorAttestUseCaseResult struct {
	Recorded bool `json:"recorded"`
}

// ---- response helpers ----

func permissionStrings(values []ident.Permission) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		result = append(result, string(value))
	}
	return result
}

func routeRoleGrant(grant ident.RoleGrant) map[string]any {
	return map[string]any{
		"permission": string(grant.Permission),
		"conditions": permissionStringsOfConditions(grant.Conditions),
	}
}

func permissionStringsOfConditions(values []ident.RoleCondition) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		out = append(out, string(value))
	}
	return out
}

func apiRoleDTO(role ident.WorkspaceRole) map[string]any {
	parents := make([]string, 0, len(role.ParentIDs))
	for _, parent := range role.ParentIDs {
		parents = append(parents, string(parent))
	}
	grants := make([]map[string]any, 0, len(role.Grants))
	for _, grant := range role.Grants {
		grants = append(grants, routeRoleGrant(grant))
	}
	return map[string]any{
		"id": string(role.ID), "version": role.Version, "name": role.Name,
		"parentIds": parents, "grants": grants,
	}
}

func uiRoleDTO(role ident.WorkspaceRole, memberCount *int) map[string]any {
	parents := make([]string, 0, len(role.ParentIDs))
	for _, parent := range role.ParentIDs {
		parents = append(parents, string(parent))
	}
	return map[string]any{
		"id": string(role.ID), "name": role.Name, "version": role.Version,
		"parentIds": parents, "grantCount": len(role.Grants), "memberCount": memberCount,
	}
}

type missingRoleProblem struct{}

func (missingRoleProblem) Error() string { return "The requested role was not found." }

func (e missingRoleProblem) HTTPProblem() (int, string, string) {
	return http.StatusNotFound, "role-not-found", e.Error()
}

func uiRoleDetailRole(role ident.WorkspaceRole) map[string]any {
	parents := make([]string, 0, len(role.ParentIDs))
	for _, parent := range role.ParentIDs {
		parents = append(parents, string(parent))
	}
	grants := make([]map[string]any, 0, len(role.Grants))
	for _, grant := range role.Grants {
		grants = append(grants, routeRoleGrant(grant))
	}
	return map[string]any{
		"id": string(role.ID), "name": role.Name, "version": role.Version,
		"parentIds": parents, "grants": grants,
	}
}

func apiInvitationDTO(invitation ident.Invitation) map[string]any {
	out := map[string]any{
		"id": invitation.ID, "workspaceId": invitation.WorkspaceID,
		"email": invitation.Email, "role": invitation.Role, "roleIds": invitation.RoleIDs,
		"createdAt": invitation.CreatedAt, "expiresAt": invitation.ExpiresAt,
	}
	if invitation.AcceptedAt != nil {
		out["acceptedAt"] = *invitation.AcceptedAt
	}
	if invitation.ExpiredAt != nil {
		out["expiredAt"] = *invitation.ExpiredAt
	}
	if invitation.RevokedAt != nil {
		out["revokedAt"] = *invitation.RevokedAt
	}
	return out
}

func apiTokenDTO(token ident.APIToken) map[string]any {
	out := map[string]any{
		"id": token.ID, "userId": token.UserID.String(), "workspaceId": token.WorkspaceID,
		"name": token.Name, "scopes": permissionStrings(token.Scopes), "createdAt": token.CreatedAt,
	}
	if token.ExpiresAt != nil {
		out["expiresAt"] = *token.ExpiresAt
	}
	if token.LastUsedAt != nil {
		out["lastUsedAt"] = *token.LastUsedAt
	}
	if token.RevokedAt != nil {
		out["revokedAt"] = *token.RevokedAt
	}
	return out
}

func uiMemberTokenDTO(token ident.APIToken) map[string]any {
	out := map[string]any{
		"id": int64(token.ID), "shortId": token.ID.String(), "name": token.Name,
		"scopes": permissionStrings(token.Scopes), "createdAt": token.CreatedAt.Format(time.RFC3339),
		"expiresAt": "", "revokedAt": "",
	}
	if token.ExpiresAt != nil {
		out["expiresAt"] = token.ExpiresAt.Format(time.RFC3339)
	}
	if token.RevokedAt != nil {
		out["revokedAt"] = token.RevokedAt.Format(time.RFC3339)
	}
	return out
}

func uiTokenStatus(token ident.APIToken, now time.Time) string {
	if token.RevokedAt != nil {
		return "revoked"
	}
	if token.ExpiresAt != nil && !token.ExpiresAt.After(now) {
		return "expired"
	}
	return "active"
}

func apiPreviewImpact(impact ident.RoleImpact) map[string]any {
	members := make([]map[string]any, 0, len(impact.Members))
	for _, member := range impact.Members {
		members = append(members, map[string]any{
			"id": member.ID, "email": member.Email,
			"gains": permissionStrings(member.Gains), "losses": permissionStrings(member.Losses),
			"uncertain": member.Uncertain, "becomesRoleless": member.BecomesRoleless,
			"becomesPermissionless": member.BecomesPermissionless,
		})
	}
	roles := make([]map[string]any, 0, len(impact.DependentRoles))
	for _, role := range impact.DependentRoles {
		roles = append(roles, map[string]any{
			"id": string(role.ID), "name": role.Name,
			"gains": permissionStrings(role.Gains), "losses": permissionStrings(role.Losses),
			"uncertain": role.Uncertain,
		})
	}
	return map[string]any{
		"previewToken": impact.PreviewToken, "members": members, "dependentRoles": roles,
		"memberCount": impact.MemberCount, "roleCount": impact.RoleCount, "uncertain": impact.Uncertain,
	}
}

func uiPreviewImpact(impact ident.RoleImpact) map[string]any {
	out := apiPreviewImpact(impact)
	members := make([]map[string]any, 0, len(impact.Members))
	for _, member := range impact.Members {
		members = append(members, map[string]any{
			"id": int64(member.ID), "email": member.Email,
			"gains": permissionStrings(member.Gains), "losses": permissionStrings(member.Losses),
			"uncertain": member.Uncertain, "becomesRoleless": member.BecomesRoleless,
			"becomesPermissionless": member.BecomesPermissionless,
		})
	}
	out["members"] = members
	return out
}

func workspaceNameFor(ctx context.Context, s *ident.Service, userID ident.UserID, workspaceID ident.WorkspaceID) string {
	workspaces, err := s.ListWorkspaces(ctx, userID)
	if err != nil {
		return ""
	}
	for _, workspace := range workspaces {
		if workspace.ID == workspaceID {
			return workspace.Name
		}
	}
	return ""
}

func membershipNotification(err error, warning *bool) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ident.ErrMembershipNotification), errors.Is(err, ident.ErrOwnershipNotification):
		*warning = true
		return nil
	default:
		return err
	}
}

// UseCases registers the workspace identity use cases. Account-scoped use
// cases are registered by AccountUseCases.
func UseCases(s *ident.Service) ([]*usecases.Descriptor, error) {
	if s == nil {
		return nil, errors.New("identity use cases require the identity service")
	}
	codec := newRouteCodec(s)
	descriptors := make([]*usecases.Descriptor, 0, 42)
	add := func(descriptor *usecases.Descriptor, err error) error {
		if err != nil {
			return err
		}
		descriptors = append(descriptors, descriptor)
		return nil
	}

	if err := registerAssignments(s, add); err != nil {
		return nil, err
	}

	// Members.
	descriptor, err := usecases.Define(
		useCaseMeta("workspace_members_list", "List workspace members",
			"List the current members of the caller's workspace with their workspace role.",
			[]ident.Permission{ident.MembersRead}, usecases.RiskRead, usecases.OrdinaryAction(), usecases.ScopeWorkspace, "member.list", ""),
		func(ctx context.Context, ex usecases.Execution, input membersListUseCaseInput) (usecases.Reply[map[string]any], error) {
			members, err := s.ListMembers(ctx, ex.Actor)
			if err != nil {
				return usecases.Reply[map[string]any]{}, err
			}
			filtered := make([]ident.MemberSummary, 0, len(members))
			for _, member := range members {
				if input.Query != "" && !ident.MemberSearchMatches(member, input.Query) {
					continue
				}
				if input.Email != "" && !containsFold(member.Email, input.Email) {
					continue
				}
				if input.Role != "" && string(member.Role) != input.Role {
					continue
				}
				filtered = append(filtered, member)
			}
			if input.Sort != "" {
				filtered = ident.SortMembers(filtered, input.Sort)
			}
			total := len(filtered)
			page, limit := input.Page, input.Limit
			if page < 1 {
				page = 1
			}
			if limit > 0 {
				from := total
				if page-1 <= total/limit {
					from = (page - 1) * limit
				}
				filtered = filtered[from : from+min(limit, total-from)]
			}
			items := make([]map[string]any, 0, len(filtered))
			if ex.Surface == usecases.SurfaceAPI {
				for _, member := range filtered {
					items = append(items, map[string]any{
						"id": member.ID, "email": member.Email, "role": member.Role, "createdAt": member.CreatedAt,
					})
				}
				return usecases.Reply[map[string]any]{
					Data:      map[string]any{"members": items, "total": total, "page": page},
					Summary:   fmt.Sprintf("Listed %d member(s).", len(items)),
					Reference: &usecases.Reference{Type: "workspace_member", ID: "members", WorkspaceID: int64(ex.WorkspaceID)},
				}, nil
			}
			var roleNames map[ident.WorkspaceRoleID]string
			availableRoles := []map[string]string{}
			canAssign := ex.Actor.Permissions[ident.RolesAssign]
			if canAssign {
				roles, err := s.ListWorkspaceRoles(ctx, ex.Actor)
				if err != nil {
					return usecases.Reply[map[string]any]{}, err
				}
				roleNames = make(map[ident.WorkspaceRoleID]string, len(roles))
				for _, role := range roles {
					roleNames[role.ID] = role.Name
					availableRoles = append(availableRoles, map[string]string{"id": string(role.ID), "name": role.Name})
				}
			}
			for _, member := range filtered {
				assignedRoles := []string{}
				assignments := []map[string]string{}
				if roleNames != nil {
					assigned, err := s.ListMemberWorkspaceRoles(ctx, ex.Actor, member.ID)
					if err != nil {
						return usecases.Reply[map[string]any]{}, err
					}
					for _, roleID := range assigned {
						if name, ok := roleNames[roleID]; ok {
							assignedRoles = append(assignedRoles, name)
							assignments = append(assignments, map[string]string{"id": string(roleID), "name": name})
						}
					}
				}
				items = append(items, map[string]any{
					"id": int64(member.ID), "shortId": member.ID.String(), "userId": int64(member.UserID),
					"email": member.Email, "role": string(member.Role),
					"createdAt": member.CreatedAt.Format(time.RFC3339), "workspaceRoles": assignedRoles,
					"assignments": assignments,
				})
			}
			pendingOwnership := ""
			if pending, err := s.PendingOwnershipTransfer(ctx, ex.Actor.UserID, ex.WorkspaceID); err == nil {
				switch {
				case pending.OwnerUserID == ex.Actor.UserID:
					pendingOwnership = "outgoing"
				case pending.TargetUserID == ex.Actor.UserID:
					pendingOwnership = "incoming"
				}
			} else if !errors.Is(err, ident.ErrNotFound) {
				return usecases.Reply[map[string]any]{}, err
			}
			data := map[string]any{
				"workspaceId": int64(ex.WorkspaceID), "currentUserId": int64(ex.Actor.UserID),
				"currentRole": string(ex.Actor.Role), "blind": false, "members": items,
				"total": total, "page": page, "limit": limit,
				"canDelete": ex.Actor.Permissions[ident.MembersDelete], "canTransfer": ex.Actor.Permissions[ident.OwnershipTransfer],
				"canAssignWorkspaceRoles": canAssign, "pendingOwnership": pendingOwnership,
				"availableRoles": availableRoles,
			}
			return usecases.Reply[map[string]any]{
				Data:      data,
				Summary:   fmt.Sprintf("Listed %d member(s).", len(items)),
				Reference: &usecases.Reference{Type: "workspace_member", ID: "members", WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		uiBinding(http.MethodGet, "/workspaces/{workspaceId}/settings/members", http.StatusOK, decodeMembersListUI),
		apiBinding(http.MethodGet, "/api/v1/workspaces/{workspaceId}/members", http.StatusOK, decodeMembersListAPI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}
	descriptor.Meta.SupportedSurfaces = append(descriptor.Meta.SupportedSurfaces, usecases.SurfaceAssistant)
	descriptor.Meta.DefaultSurfaces = append(descriptor.Meta.DefaultSurfaces, usecases.SurfaceAssistant)

	descriptor, err = usecases.Define(
		useCaseMeta("workspace_member_role_change", "Change member role",
			"Change a workspace member's base role between member and admin.",
			[]ident.Permission{ident.MembersManage}, usecases.RiskWrite, usecases.HighRiskAction(usecases.ActionCategoryAccessPolicy), usecases.ScopeWorkspace, "member.role.change", "Change the member's role back to the previous value."),
		func(ctx context.Context, ex usecases.Execution, input memberRoleUseCaseInput) (usecases.Reply[map[string]any], error) {
			if input.MemberID <= 0 {
				if ex.Surface == usecases.SurfaceAPI {
					return usecases.Reply[map[string]any]{}, ident.ErrNotFound
				}
				return usecases.Reply[map[string]any]{}, invalidUseCaseInput("memberId is required")
			}
			role := ident.Role(input.Role)
			if role != ident.Admin && role != ident.Member {
				return usecases.Reply[map[string]any]{}, invalidUseCaseInput("role must be member or admin")
			}
			warn := false
			err := s.ChangeMemberRole(ctx, ex.Actor, ident.MemberID(input.MemberID), role, identityAudit(ex))
			if err := membershipNotification(err, &warn); err != nil {
				return usecases.Reply[map[string]any]{}, err
			}
			ref := &usecases.Reference{Type: "workspace_member", ID: fmt.Sprintf("%d", input.MemberID), WorkspaceID: int64(ex.WorkspaceID)}
			if ex.Surface == usecases.SurfaceAPI {
				return usecases.Reply[map[string]any]{
					Data:    map[string]any{"status": "updated", "notificationWarning": "The member status changed, but the notification could not be delivered."},
					Summary: "Changed member role.", Reference: ref,
				}, nil
			}
			return usecases.Reply[map[string]any]{
				Data:    map[string]any{"ok": true, "notificationWarning": warn, "removedSelf": false},
				Summary: "Changed member role.", Reference: ref,
			}, nil
		},
		uiBinding(http.MethodPost, "/workspaces/{workspaceId}/settings/members/role", http.StatusOK, decodeMemberRoleUI),
		apiBinding(http.MethodPatch, "/api/v1/workspaces/{workspaceId}/members/{memberId}", http.StatusNoContent, decodeMemberRoleAPI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}

	descriptor, err = usecases.Define(
		useCaseMeta("workspace_member_remove", "Remove workspace member",
			"Remove one member from the workspace. The final owner cannot be removed.",
			[]ident.Permission{ident.MembersDelete}, usecases.RiskWrite, usecases.HighRiskAction(usecases.ActionCategoryAccessPolicy), usecases.ScopeWorkspace, "member.remove", "The removed member must be invited again."),
		func(ctx context.Context, ex usecases.Execution, input memberRemoveUseCaseInput) (usecases.Reply[map[string]any], error) {
			if input.MemberID <= 0 {
				if ex.Surface == usecases.SurfaceAPI {
					return usecases.Reply[map[string]any]{}, ident.ErrNotFound
				}
				return usecases.Reply[map[string]any]{}, invalidUseCaseInput("memberId is required")
			}
			removedSelf := false
			if ex.Actor.Permissions[ident.MembersRead] {
				if members, err := s.ListMembers(ctx, ex.Actor); err == nil {
					for _, member := range members {
						if int64(member.ID) == input.MemberID && member.UserID == ex.Actor.UserID {
							removedSelf = true
						}
					}
				}
			}
			warn := false
			err := s.RemoveMember(ctx, ex.Actor, ident.MemberID(input.MemberID), identityAudit(ex))
			if err := membershipNotification(err, &warn); err != nil {
				return usecases.Reply[map[string]any]{}, err
			}
			ref := &usecases.Reference{Type: "workspace_member", ID: fmt.Sprintf("%d", input.MemberID), WorkspaceID: int64(ex.WorkspaceID)}
			if ex.Surface == usecases.SurfaceAPI {
				return usecases.Reply[map[string]any]{
					Data:    map[string]any{"status": "removed", "notificationWarning": "The member was removed, but the notification could not be delivered."},
					Summary: "Removed workspace member.", Reference: ref,
				}, nil
			}
			return usecases.Reply[map[string]any]{
				Data:    map[string]any{"ok": true, "notificationWarning": warn, "removedSelf": removedSelf},
				Summary: "Removed workspace member.", Reference: ref,
			}, nil
		},
		uiBinding(http.MethodPost, "/workspaces/{workspaceId}/settings/members/remove", http.StatusOK, decodeMemberRemoveUI),
		apiBinding(http.MethodDelete, "/api/v1/workspaces/{workspaceId}/members/{memberId}", http.StatusNoContent, decodeMemberRemoveAPI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}

	descriptor, err = usecases.Define(
		useCaseMeta("workspace_member_roles_list", "List member workspace roles",
			"List the custom workspace roles assigned to one workspace member.",
			[]ident.Permission{ident.MembersRead}, usecases.RiskRead, usecases.OrdinaryAction(), usecases.ScopeWorkspace, "member.roles.list", ""),
		func(ctx context.Context, ex usecases.Execution, input memberRolesListUseCaseInput) (usecases.Reply[map[string]any], error) {
			roles, err := s.ListMemberWorkspaceRoles(ctx, ex.Actor, ident.MemberID(input.MemberID))
			if err != nil {
				return usecases.Reply[map[string]any]{}, err
			}
			views := make([]string, 0, len(roles))
			for _, role := range roles {
				views = append(views, string(role))
			}
			return usecases.Reply[map[string]any]{
				Data: map[string]any{"roleIds": views}, Summary: fmt.Sprintf("Listed %d assigned role(s).", len(views)),
				Reference: &usecases.Reference{Type: "workspace_member", ID: fmt.Sprintf("%d", input.MemberID), WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		apiBinding(http.MethodGet, "/api/v1/workspaces/{workspaceId}/members/{memberId}/roles", http.StatusOK, decodeMemberIDPathAPI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}

	descriptor, err = usecases.Define(
		useCaseMeta("workspace_member_roles_set", "Set member workspace roles",
			"Replace the custom workspace roles assigned to one workspace member.",
			[]ident.Permission{ident.RolesAssign}, usecases.RiskWrite, usecases.HighRiskAction(usecases.ActionCategoryAccessPolicy), usecases.ScopeWorkspace, "member.roles.set", "Restore the member's previous workspace role assignments."),
		func(ctx context.Context, ex usecases.Execution, input memberRolesSetUseCaseInput) (usecases.Reply[map[string]any], error) {
			roles := make([]ident.WorkspaceRoleID, 0, len(input.RoleIDs))
			for _, role := range input.RoleIDs {
				roles = append(roles, ident.WorkspaceRoleID(role))
			}
			if err := s.SetMemberWorkspaceRoles(ctx, ex.Actor, ident.MemberID(input.MemberID), roles, identityAudit(ex)); err != nil {
				return usecases.Reply[map[string]any]{}, err
			}
			return usecases.Reply[map[string]any]{
				Data: map[string]any{}, Summary: "Updated member workspace roles.",
				Reference: &usecases.Reference{Type: "workspace_member", ID: fmt.Sprintf("%d", input.MemberID), WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		apiBinding(http.MethodPut, "/api/v1/workspaces/{workspaceId}/members/{memberId}/roles", http.StatusNoContent, decodeMemberRolesSetAPI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}

	// Workspace roles.
	descriptor, err = usecases.Define(
		useCaseMeta("workspace_roles_list", "List workspace roles",
			"List the custom workspace roles defined in the caller's workspace.",
			[]ident.Permission{ident.RolesRead}, usecases.RiskRead, usecases.OrdinaryAction(), usecases.ScopeWorkspace, "role.list", ""),
		func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[map[string]any], error) {
			roles, err := s.ListWorkspaceRoles(ctx, ex.Actor)
			if err != nil {
				return usecases.Reply[map[string]any]{}, err
			}
			if ex.Surface == usecases.SurfaceAPI {
				items := make([]map[string]any, 0, len(roles))
				for _, role := range roles {
					items = append(items, apiRoleDTO(role))
				}
				return usecases.Reply[map[string]any]{
					Data: map[string]any{"roles": items}, Summary: fmt.Sprintf("Listed %d workspace role(s).", len(items)),
					Reference: &usecases.Reference{Type: "workspace_role", ID: "roles", WorkspaceID: int64(ex.WorkspaceID)},
				}, nil
			}
			var counts map[ident.WorkspaceRoleID]int
			if members, err := s.ListMembers(ctx, ex.Actor); err == nil {
				counts = map[ident.WorkspaceRoleID]int{}
				for _, member := range members {
					assigned, err := s.ListMemberWorkspaceRoles(ctx, ex.Actor, member.ID)
					if err != nil {
						counts = nil
						break
					}
					for _, roleID := range assigned {
						counts[roleID]++
					}
				}
			}
			items := make([]map[string]any, 0, len(roles))
			for _, role := range roles {
				var count *int
				if counts != nil {
					value := counts[role.ID]
					count = &value
				}
				items = append(items, uiRoleDTO(role, count))
			}
			return usecases.Reply[map[string]any]{
				Data: map[string]any{
					"workspaceId": int64(ex.WorkspaceID),
					"canCreate":   ex.Actor.Permissions[ident.RolesCreate],
					"canUpdate":   ex.Actor.Permissions[ident.RolesUpdate],
					"canDelete":   ex.Actor.Permissions[ident.RolesDelete],
					"canAssign":   counts != nil && ex.Actor.Permissions[ident.RolesAssign],
					"roles":       items,
				},
				Summary:   fmt.Sprintf("Listed %d workspace role(s).", len(items)),
				Reference: &usecases.Reference{Type: "workspace_role", ID: "roles", WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		uiBinding(http.MethodGet, "/workspaces/{workspaceId}/settings/roles", http.StatusOK, decodeRolesListUI),
		apiBinding(http.MethodGet, "/api/v1/workspaces/{workspaceId}/roles", http.StatusOK, decodeRolesListAPI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}

	descriptor, err = usecases.Define(
		useCaseMeta("workspace_role_get", "Get workspace role",
			"Read one custom workspace role, including its inheritance and grants.",
			[]ident.Permission{ident.RolesRead}, usecases.RiskRead, usecases.OrdinaryAction(), usecases.ScopeWorkspace, "role.get", ""),
		func(ctx context.Context, ex usecases.Execution, input roleGetUseCaseInput) (usecases.Reply[map[string]any], error) {
			if ex.Surface == usecases.SurfaceAPI {
				role, err := s.GetWorkspaceRole(ctx, ex.Actor, ident.WorkspaceRoleID(input.RoleID))
				if err != nil {
					return usecases.Reply[map[string]any]{}, err
				}
				return usecases.Reply[map[string]any]{
					Data: apiRoleDTO(role), Summary: "Read workspace role " + role.Name + ".",
					Reference: &usecases.Reference{Type: "workspace_role", ID: string(role.ID), Title: role.Name, WorkspaceID: int64(ex.WorkspaceID)},
				}, nil
			}
			roles, err := s.ListWorkspaceRoles(ctx, ex.Actor)
			if err != nil {
				return usecases.Reply[map[string]any]{}, err
			}
			catalog, err := s.ListWorkspaceRoleCatalog(ctx, ex.Actor)
			if err != nil {
				return usecases.Reply[map[string]any]{}, err
			}
			roleOptions := make([]map[string]any, 0, len(roles))
			for _, role := range roles {
				roleOptions = append(roleOptions, map[string]any{"id": string(role.ID), "name": role.Name})
			}
			catalogItems := make([]map[string]any, 0, len(catalog))
			for _, entry := range catalog {
				catalogItems = append(catalogItems, map[string]any{
					"permission": string(entry.Permission), "group": entry.Group, "action": entry.Action,
					"conditions": permissionStringsOfConditions(entry.SupportedConditions),
				})
			}
			data := map[string]any{
				"workspaceId": int64(ex.WorkspaceID), "roleId": input.RoleID, "role": nil,
				"roles": roleOptions, "catalog": catalogItems,
				"canCreate": ex.Actor.Permissions[ident.RolesCreate],
				"canUpdate": ex.Actor.Permissions[ident.RolesUpdate],
				"canDelete": ex.Actor.Permissions[ident.RolesDelete],
			}
			ref := &usecases.Reference{Type: "workspace_role", ID: input.RoleID, WorkspaceID: int64(ex.WorkspaceID)}
			if input.RoleID != "new" {
				role, err := s.GetWorkspaceRole(ctx, ex.Actor, ident.WorkspaceRoleID(input.RoleID))
				if errors.Is(err, ident.ErrNotFound) {
					return usecases.Reply[map[string]any]{}, missingRoleProblem{}
				}
				if err != nil {
					return usecases.Reply[map[string]any]{}, err
				}
				data["role"] = uiRoleDetailRole(role)
				ref.ID = string(role.ID)
				ref.Title = role.Name
			}
			return usecases.Reply[map[string]any]{Data: data, Summary: "Read workspace role.", Reference: ref}, nil
		},
		uiBinding(http.MethodGet, "/workspaces/{workspaceId}/settings/roles/{roleId}/detail", http.StatusOK, decodeRoleIDPathUI),
		apiBinding(http.MethodGet, "/api/v1/workspaces/{workspaceId}/roles/{roleId}", http.StatusOK, decodeRoleIDPathAPI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}

	descriptor, err = usecases.Define(
		useCaseMeta("workspace_role_catalog_list", "List workspace role catalog",
			"List the permissions and supported conditions available for workspace role grants.",
			[]ident.Permission{ident.RolesRead}, usecases.RiskRead, usecases.OrdinaryAction(), usecases.ScopeWorkspace, "role.catalog.list", ""),
		func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[map[string]any], error) {
			entries, err := s.ListWorkspaceRoleCatalog(ctx, ex.Actor)
			if err != nil {
				return usecases.Reply[map[string]any]{}, err
			}
			items := make([]map[string]any, 0, len(entries))
			for _, entry := range entries {
				items = append(items, map[string]any{
					"permission": string(entry.Permission), "group": entry.Group, "action": entry.Action,
					"supportedConditions": permissionStringsOfConditions(entry.SupportedConditions),
				})
			}
			return usecases.Reply[map[string]any]{
				Data: map[string]any{"catalog": items}, Summary: fmt.Sprintf("Listed %d role catalog permission(s).", len(items)),
				Reference: &usecases.Reference{Type: "workspace_role", ID: "catalog", WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		apiBinding(http.MethodGet, "/api/v1/workspaces/{workspaceId}/roles/catalog", http.StatusOK, decodeRoleCatalogAPI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}

	descriptor, err = usecases.Define(
		useCaseMeta("workspace_role_preview", "Preview workspace role change",
			"Preview a workspace role create, update, or delete and return its member and role impact plus a single-use preview token.",
			[]ident.Permission{ident.RolesRead}, usecases.RiskRead, usecases.OrdinaryAction(), usecases.ScopeWorkspace, "role.preview", ""),
		func(ctx context.Context, ex usecases.Execution, input roleChangeUseCase) (usecases.Reply[map[string]any], error) {
			query := ident.RoleImpactQuery{Search: input.Search, Page: input.Page, Limit: input.Limit}
			if query.Page < 1 {
				query.Page = 1
			}
			if query.Limit < 1 {
				query.Limit = 20
			}
			impact, err := s.PreviewWorkspaceRoleChange(ctx, ex.Actor, roleChangesOf(input), query)
			if err != nil {
				if errors.Is(err, ident.ErrInvalidRole) {
					return usecases.Reply[map[string]any]{}, fmt.Errorf("%w: %v", usecases.ErrInvalidInput, err)
				}
				return usecases.Reply[map[string]any]{}, err
			}
			data := uiPreviewImpact(impact)
			if ex.Surface == usecases.SurfaceAPI {
				data = apiPreviewImpact(impact)
			}
			return usecases.Reply[map[string]any]{
				Data: data, Summary: fmt.Sprintf("Previewed role change affecting %d member(s) and %d role(s).", impact.MemberCount, impact.RoleCount),
				Reference: &usecases.Reference{Type: "workspace_role", ID: input.roleRef(), WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		uiBinding(http.MethodPost, "/workspaces/{workspaceId}/settings/roles/{roleId}/detail/preview", http.StatusOK, decodeRolePreviewUI),
		apiBinding(http.MethodPost, "/api/v1/workspaces/{workspaceId}/role-changes/preview", http.StatusOK, decodeRolePreviewAPI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}

	descriptor, err = usecases.Define(
		useCaseMeta("workspace_role_apply", "Apply workspace role change",
			"Apply a previously previewed workspace role create, update, or delete using its preview token.",
			[]ident.Permission{ident.RolesUpdate}, usecases.RiskWrite, usecases.HighRiskAction(usecases.ActionCategoryAccessPolicy), usecases.ScopeWorkspace, "role.apply", "Re-apply the prior role definition through a fresh preview."),
		func(ctx context.Context, ex usecases.Execution, input roleChangeUseCase) (usecases.Reply[map[string]any], error) {
			if !input.Confirm {
				return usecases.Reply[map[string]any]{}, invalidUseCaseInput("confirm is required")
			}
			if err := s.ApplyWorkspaceRoleChange(ctx, ex.Actor, roleChangesOf(input), input.PreviewToken, identityAudit(ex)); err != nil {
				if errors.Is(err, ident.ErrInvalidRole) {
					return usecases.Reply[map[string]any]{}, fmt.Errorf("%w: %v", usecases.ErrInvalidInput, err)
				}
				return usecases.Reply[map[string]any]{}, err
			}
			return usecases.Reply[map[string]any]{
				Data: map[string]any{"saved": true}, Summary: "Applied workspace role change.",
				Reference: &usecases.Reference{Type: "workspace_role", ID: input.roleRef(), WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		uiBinding(http.MethodPost, "/workspaces/{workspaceId}/settings/roles/{roleId}/detail/apply", http.StatusOK, decodeRoleApplyUI),
		apiBinding(http.MethodPost, "/api/v1/workspaces/{workspaceId}/role-changes/apply", http.StatusNoContent, decodeRoleApplyAPI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}

	// Invitations.
	descriptor, err = usecases.Define(
		useCaseMeta("workspace_invitations_list", "List workspace invitations",
			"List workspace invitations with their email, role, status, and expiry.",
			[]ident.Permission{invitationsRead}, usecases.RiskRead, usecases.OrdinaryAction(), usecases.ScopeWorkspace, "invitation.list", ""),
		func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[map[string]any], error) {
			if ex.Surface == usecases.SurfaceAPI {
				invitations, err := s.ListInvitations(ctx, ex.Actor)
				if err != nil {
					return usecases.Reply[map[string]any]{}, err
				}
				items := make([]map[string]any, 0, len(invitations))
				for _, invitation := range invitations {
					items = append(items, apiInvitationDTO(invitation))
				}
				available := make([]map[string]any, 0)
				if ex.Actor.Permissions[invitationsCreate] {
					roles, err := s.ListInvitationRoles(ctx, ex.Actor)
					if err != nil {
						return usecases.Reply[map[string]any]{}, err
					}
					for _, role := range roles {
						available = append(available, map[string]any{"id": string(role.ID), "name": role.Name})
					}
				}
				return usecases.Reply[map[string]any]{
					Data:      map[string]any{"invitations": items, "availableRoles": available},
					Summary:   fmt.Sprintf("Listed %d invitation(s).", len(items)),
					Reference: &usecases.Reference{Type: "workspace_invitation", ID: "invitations", WorkspaceID: int64(ex.WorkspaceID)},
				}, nil
			}
			canRead := ex.Actor.Permissions[invitationsRead]
			canCreate := ex.Actor.Permissions[invitationsCreate]
			canResend := ex.Actor.Permissions[invitationsResend]
			canDelete := ex.Actor.Permissions[invitationsDelete]
			invitations := make([]map[string]any, 0)
			if canRead {
				listed, err := s.ListInvitations(ctx, ex.Actor)
				if err != nil {
					return usecases.Reply[map[string]any]{}, err
				}
				now := time.Now().UTC()
				for _, invitation := range listed {
					roleIDs := make([]string, 0, len(invitation.RoleIDs))
					for _, roleID := range invitation.RoleIDs {
						roleIDs = append(roleIDs, string(roleID))
					}
					invitations = append(invitations, map[string]any{
						"id": invitation.ID.String(), "email": invitation.Email, "role": string(invitation.Role),
						"roleIds": roleIDs, "status": string(invitation.Status(now)), "expiresAt": invitation.ExpiresAt,
					})
				}
			}
			roles := make([]map[string]any, 0)
			if canCreate {
				listed, err := s.ListInvitationRoles(ctx, ex.Actor)
				if err != nil {
					return usecases.Reply[map[string]any]{}, err
				}
				for _, role := range listed {
					roles = append(roles, map[string]any{"id": string(role.ID), "name": role.Name})
				}
			}
			return usecases.Reply[map[string]any]{
				Data: map[string]any{
					"workspaceId": int64(ex.WorkspaceID), "workspaceName": workspaceNameFor(ctx, s, ex.Actor.UserID, ex.WorkspaceID),
					"role": string(ex.Actor.Role), "canRead": canRead, "canCreate": canCreate,
					"canResend": canResend, "canDelete": canDelete, "canAdmin": ex.Actor.Role == ident.Owner,
					"invitations": invitations, "roles": roles,
				},
				Summary:   fmt.Sprintf("Listed %d invitation(s).", len(invitations)),
				Reference: &usecases.Reference{Type: "workspace_invitation", ID: "invitations", WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		uiBinding(http.MethodGet, "/workspaces/{workspaceId}/settings/invitations", http.StatusOK, decodeInvitationsListUI),
		apiBinding(http.MethodGet, "/api/v1/workspaces/{workspaceId}/invitations", http.StatusOK, decodeInvitationsListAPI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}

	// Invitation creation and resend stay on the legacy handlers until the
	// use case owns mail delivery and the public link base URL.
	descriptor, err = usecases.Define(
		useCaseMeta("workspace_invitation_create", "Create workspace invitation",
			"Create an email invitation to the workspace with a base role and optional custom workspace roles.",
			[]ident.Permission{invitationsCreate}, usecases.RiskWrite, usecases.HighRiskAction(usecases.ActionCategoryExternalDelivery), usecases.ScopeWorkspace, "invitation.create", "Revoke the created invitation."),
		func(ctx context.Context, ex usecases.Execution, input invitationCreateUseCaseInput) (usecases.Reply[invitationUseCaseResult], error) {
			role := ident.Role(input.Role)
			if role != ident.Admin && role != ident.Member {
				return usecases.Reply[invitationUseCaseResult]{}, invalidUseCaseInput("role must be member or admin")
			}
			roleIDs := make([]ident.WorkspaceRoleID, 0, len(input.RoleIDs))
			for _, roleID := range input.RoleIDs {
				roleIDs = append(roleIDs, ident.WorkspaceRoleID(roleID))
			}
			var lifetime time.Duration
			if input.LifetimeMinutes > 0 {
				lifetime = time.Duration(input.LifetimeMinutes) * time.Minute
			}
			var replaceID ident.InvitationID
			if input.ReplaceInvitationID != "" {
				parsed, err := ident.ParseInvitationID(input.ReplaceInvitationID)
				if err != nil {
					return usecases.Reply[invitationUseCaseResult]{}, invalidUseCaseInput("replaceInvitationId is invalid")
				}
				replaceID = parsed
			}
			var created ident.NewInvitation
			if replaceID != 0 {
				created, err = s.ReplaceInvitation(ctx, ex.Actor, replaceID, input.Email, role, lifetime, identityAudit(ex), roleIDs...)
			} else {
				created, err = s.CreateInvitation(ctx, ex.Actor, input.Email, role, lifetime, identityAudit(ex), roleIDs...)
			}
			if err != nil {
				return usecases.Reply[invitationUseCaseResult]{}, err
			}
			return usecases.Reply[invitationUseCaseResult]{
				Data:      invitationUseCaseResult{InvitationID: created.ID.String(), Email: created.Email, Secret: created.Secret},
				Summary:   "Created workspace invitation.",
				Reference: &usecases.Reference{Type: "workspace_invitation", ID: created.ID.String(), Title: created.Email, WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		})
	if err := add(descriptor, err); err != nil {
		return nil, err
	}

	descriptor, err = usecases.Define(
		useCaseMeta("workspace_invitation_check", "Check invitation email availability",
			"Check whether an active invitation already exists for an email without creating or modifying anything.",
			[]ident.Permission{invitationsCreate}, usecases.RiskRead, usecases.OrdinaryAction(), usecases.ScopeWorkspace, "invitation.check", ""),
		func(ctx context.Context, ex usecases.Execution, input invitationCheckUseCaseInput) (usecases.Reply[invitationCheckUseCaseResult], error) {
			var replaceID ident.InvitationID
			if input.ReplaceInvitationID != "" {
				parsed, err := ident.ParseInvitationID(input.ReplaceInvitationID)
				if err != nil {
					return usecases.Reply[invitationCheckUseCaseResult]{}, invalidUseCaseInput("replaceInvitationId is invalid")
				}
				replaceID = parsed
			}
			available, err := s.InvitationEmailAvailable(ctx, ex.Actor, input.Email, replaceID)
			if err != nil {
				return usecases.Reply[invitationCheckUseCaseResult]{}, err
			}
			return usecases.Reply[invitationCheckUseCaseResult]{
				Data:      invitationCheckUseCaseResult{Email: input.Email, Available: available},
				Summary:   "Checked invitation email availability.",
				Reference: &usecases.Reference{Type: "workspace_invitation", ID: "email", WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		uiBinding(http.MethodPost, "/workspaces/{workspaceId}/settings/invitations/check", http.StatusOK, decodeInvitationCheckUI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}

	descriptor, err = usecases.Define(
		useCaseMeta("workspace_invitation_resend", "Resend workspace invitation",
			"Rotate the invitation secret and expiry and return the new invitation link secret.",
			[]ident.Permission{invitationsResend}, usecases.RiskWrite, usecases.HighRiskAction(usecases.ActionCategoryExternalDelivery), usecases.ScopeWorkspace, "invitation.resend", "Revoke the invitation if the new link was not delivered."),
		func(ctx context.Context, ex usecases.Execution, input invitationIDUseCaseInput) (usecases.Reply[invitationUseCaseResult], error) {
			invitationID, err := ident.ParseInvitationID(input.InvitationID)
			if err != nil {
				return usecases.Reply[invitationUseCaseResult]{}, invalidUseCaseInput("invitationId is invalid")
			}
			var lifetime time.Duration
			if input.LifetimeMinutes > 0 {
				lifetime = time.Duration(input.LifetimeMinutes) * time.Minute
			}
			secret, err := s.ResendInvitation(ctx, ex.Actor, invitationID, lifetime, identityAudit(ex))
			if err != nil {
				return usecases.Reply[invitationUseCaseResult]{}, err
			}
			return usecases.Reply[invitationUseCaseResult]{
				Data:      invitationUseCaseResult{InvitationID: invitationID.String(), Secret: secret},
				Summary:   "Resent workspace invitation.",
				Reference: &usecases.Reference{Type: "workspace_invitation", ID: invitationID.String(), WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		})
	if err := add(descriptor, err); err != nil {
		return nil, err
	}

	descriptor, err = usecases.Define(
		useCaseMeta("workspace_invitation_revoke", "Revoke workspace invitation",
			"Revoke a pending workspace invitation so its link can no longer be accepted.",
			[]ident.Permission{invitationsDelete}, usecases.RiskWrite, usecases.HighRiskAction(usecases.ActionCategoryAccessPolicy), usecases.ScopeWorkspace, "invitation.revoke", "Create a new invitation for the email."),
		func(ctx context.Context, ex usecases.Execution, input invitationIDUseCaseInput) (usecases.Reply[map[string]any], error) {
			if !input.Confirm {
				return usecases.Reply[map[string]any]{}, invalidUseCaseInput("confirm is required")
			}
			blind := ex.Surface == usecases.SurfaceAPI && !ex.Actor.Permissions[invitationsRead]
			conceal := func(err error) (usecases.Reply[map[string]any], error) {
				if blind && (errors.Is(err, ident.ErrNotFound) || errors.Is(err, ident.ErrForbidden) || errors.Is(err, ident.ErrInvalidInvitation)) {
					return usecases.Reply[map[string]any]{Data: map[string]any{}, Summary: "Revoked workspace invitation."}, nil
				}
				return usecases.Reply[map[string]any]{}, err
			}
			invitationID, err := ident.ParseInvitationID(input.InvitationID)
			if err != nil {
				return conceal(ident.ErrNotFound)
			}
			if err := s.RevokeInvitation(ctx, ex.Actor, invitationID, identityAudit(ex)); err != nil {
				return conceal(err)
			}
			return usecases.Reply[map[string]any]{
				Data:      map[string]any{"invitationId": invitationID.String(), "revoked": true},
				Summary:   "Revoked workspace invitation.",
				Reference: &usecases.Reference{Type: "workspace_invitation", ID: invitationID.String(), WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		uiBinding(http.MethodPost, "/workspaces/{workspaceId}/settings/invitations/revoke", http.StatusOK, decodeInvitationRevokeUI),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodDelete,
			Path: "/api/v1/workspaces/{workspaceId}/invitations/{invitationId}", SuccessStatus: http.StatusNoContent,
			ResponseHeaders: map[string]string{"Cache-Control": "no-store"}, DecodeRequest: decodeInvitationRevokeAPI,
		}),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}

	// Member API tokens.
	descriptor, err = usecases.Define(
		useCaseMeta("workspace_member_tokens_list", "List member API tokens",
			"List another workspace member's API tokens with metadata only; secrets are never returned.",
			[]ident.Permission{"member_tokens:manage_others"}, usecases.RiskRead, usecases.OrdinaryAction(), usecases.ScopeWorkspace, "member_token.list", ""),
		func(ctx context.Context, ex usecases.Execution, input memberTokenListUseCaseInput) (usecases.Reply[map[string]any], error) {
			if ex.Surface == usecases.SurfaceAPI {
				tokens, err := s.ListMemberAPITokens(ctx, ex.Actor, ident.MemberID(input.MemberID))
				if err != nil {
					return usecases.Reply[map[string]any]{}, err
				}
				items := make([]map[string]any, 0, len(tokens))
				for _, token := range tokens {
					items = append(items, apiTokenDTO(token))
				}
				return usecases.Reply[map[string]any]{
					Data: map[string]any{"tokens": items}, Summary: fmt.Sprintf("Listed %d member token(s).", len(items)),
					Reference: &usecases.Reference{Type: "workspace_member", ID: fmt.Sprintf("%d", input.MemberID), WorkspaceID: int64(ex.WorkspaceID)},
				}, nil
			}
			canRead := ex.Actor.Permissions[ident.MembersRead]
			data := map[string]any{
				"workspaceId": int64(ex.WorkspaceID), "currentUserId": int64(ex.Actor.UserID),
				"blind": !canRead, "members": []map[string]any{}, "selectedMemberId": int64(0), "tokens": []map[string]any{},
			}
			if !canRead {
				return usecases.Reply[map[string]any]{Data: data, Summary: "Listed member tokens.", Reference: &usecases.Reference{Type: "workspace_member", ID: "member-tokens", WorkspaceID: int64(ex.WorkspaceID)}}, nil
			}
			members, err := s.ListMembers(ctx, ex.Actor)
			if err != nil {
				return usecases.Reply[map[string]any]{}, err
			}
			memberItems := make([]map[string]any, 0)
			for _, member := range members {
				if member.UserID != ex.Actor.UserID && member.Role != ident.Owner && (member.Role != ident.Admin || ex.Actor.Role == ident.Owner) {
					memberItems = append(memberItems, map[string]any{
						"id": int64(member.ID), "shortId": member.ID.String(), "email": member.Email, "role": string(member.Role),
					})
				}
			}
			data["members"] = memberItems
			if input.MemberID > 0 {
				tokens, err := s.ListMemberAPITokens(ctx, ex.Actor, ident.MemberID(input.MemberID))
				if err != nil {
					return usecases.Reply[map[string]any]{}, err
				}
				tokenItems := make([]map[string]any, 0, len(tokens))
				for _, token := range tokens {
					tokenItems = append(tokenItems, uiMemberTokenDTO(token))
				}
				data["selectedMemberId"] = input.MemberID
				data["tokens"] = tokenItems
			}
			return usecases.Reply[map[string]any]{
				Data: data, Summary: "Listed member tokens.",
				Reference: &usecases.Reference{Type: "workspace_member", ID: "member-tokens", WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		uiBinding(http.MethodGet, "/workspaces/{workspaceId}/settings/member-tokens", http.StatusOK, decodeMemberTokensListUI),
		apiBinding(http.MethodGet, "/api/v1/workspaces/{workspaceId}/members/{memberId}/tokens", http.StatusOK, decodeMemberTokensListAPI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}

	descriptor, err = usecases.Define(
		useCaseMeta("workspace_member_token_create", "Create member API token",
			"Create a delegate-scoped API token for another workspace member. The secret is returned once.",
			[]ident.Permission{"member_tokens:manage_others"}, usecases.RiskWrite, usecases.HighRiskAction(usecases.ActionCategoryCredentials), usecases.ScopeWorkspace, "member_token.create", "Revoke the created token."),
		func(ctx context.Context, ex usecases.Execution, input memberTokenCreateUseCaseInput) (usecases.Reply[map[string]any], error) {
			expiresAt, err := parseTokenExpiry(input.ExpiresAt)
			if err != nil {
				return usecases.Reply[map[string]any]{}, err
			}
			created, err := s.CreateMemberAPIToken(ctx, ex.Actor, ident.MemberID(input.MemberID), input.Name, parseTokenScopes(input.Scopes), expiresAt, identityAudit(ex))
			if err != nil {
				return usecases.Reply[map[string]any]{}, err
			}
			ref := &usecases.Reference{Type: "api_token", ID: created.ID.String(), Title: created.Name, WorkspaceID: int64(ex.WorkspaceID)}
			if ex.Surface == usecases.SurfaceAPI {
				return usecases.Reply[map[string]any]{
					Data:    map[string]any{"token": apiTokenDTO(created.APIToken), "secret": created.Secret},
					Summary: "Created member API token.", Reference: ref,
				}, nil
			}
			data := map[string]any{"ok": true, "processed": created.Secret == "", "secret": created.Secret, "token": nil}
			if created.Secret != "" {
				data["token"] = uiMemberTokenDTO(created.APIToken)
			}
			return usecases.Reply[map[string]any]{Data: data, Summary: "Created member API token.", Reference: ref}, nil
		},
		uiBinding(http.MethodPost, "/workspaces/{workspaceId}/settings/member-tokens/create", http.StatusOK, decodeMemberTokenCreateUI),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPost,
			Path: "/api/v1/workspaces/{workspaceId}/members/{memberId}/tokens", SuccessStatus: http.StatusCreated,
			ResponseHeaders: map[string]string{"Cache-Control": "no-store"}, DecodeRequest: decodeMemberTokenCreateAPI,
		}),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}

	descriptor, err = usecases.Define(
		useCaseMeta("workspace_member_token_update", "Update member API token scopes",
			"Replace the permission scopes of another workspace member's active API token.",
			[]ident.Permission{"member_tokens:manage_others"}, usecases.RiskWrite, usecases.HighRiskAction(usecases.ActionCategoryCredentials), usecases.ScopeWorkspace, "member_token.update", "Restore the token's previous scopes."),
		func(ctx context.Context, ex usecases.Execution, input memberTokenUpdateUseCaseInput) (usecases.Reply[map[string]any], error) {
			if err := s.UpdateMemberAPITokenScopes(ctx, ex.Actor, ident.MemberID(input.MemberID), ident.APITokenID(input.TokenID), parseTokenScopes(input.Scopes), identityAudit(ex)); err != nil {
				return usecases.Reply[map[string]any]{}, err
			}
			ref := &usecases.Reference{Type: "api_token", ID: ident.APITokenID(input.TokenID).String(), WorkspaceID: int64(ex.WorkspaceID)}
			if ex.Surface == usecases.SurfaceAPI {
				return usecases.Reply[map[string]any]{Data: map[string]any{}, Summary: "Updated member API token scopes.", Reference: ref}, nil
			}
			return usecases.Reply[map[string]any]{
				Data:    map[string]any{"ok": true, "processed": false, "secret": "", "token": nil},
				Summary: "Updated member API token scopes.", Reference: ref,
			}, nil
		},
		uiBinding(http.MethodPost, "/workspaces/{workspaceId}/settings/member-tokens/update", http.StatusOK, decodeMemberTokenUpdateUI),
		apiBinding(http.MethodPatch, "/api/v1/workspaces/{workspaceId}/members/{memberId}/tokens/{tokenId}", http.StatusNoContent, decodeMemberTokenUpdateAPI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}

	descriptor, err = usecases.Define(
		useCaseMeta("workspace_member_token_revoke", "Revoke member API token",
			"Revoke another workspace member's active API token.",
			[]ident.Permission{"member_tokens:manage_others"}, usecases.RiskWrite, usecases.HighRiskAction(usecases.ActionCategoryCredentials), usecases.ScopeWorkspace, "member_token.revoke", "Issue a new token for the member."),
		func(ctx context.Context, ex usecases.Execution, input memberTokenRevokeUseCaseInput) (usecases.Reply[map[string]any], error) {
			if err := s.RevokeMemberAPIToken(ctx, ex.Actor, ident.MemberID(input.MemberID), ident.APITokenID(input.TokenID), identityAudit(ex)); err != nil {
				return usecases.Reply[map[string]any]{}, err
			}
			ref := &usecases.Reference{Type: "api_token", ID: ident.APITokenID(input.TokenID).String(), WorkspaceID: int64(ex.WorkspaceID)}
			if ex.Surface == usecases.SurfaceAPI {
				return usecases.Reply[map[string]any]{Data: map[string]any{}, Summary: "Revoked member API token.", Reference: ref}, nil
			}
			return usecases.Reply[map[string]any]{
				Data:    map[string]any{"ok": true, "processed": false, "secret": "", "token": nil},
				Summary: "Revoked member API token.", Reference: ref,
			}, nil
		},
		uiBinding(http.MethodPost, "/workspaces/{workspaceId}/settings/member-tokens/revoke", http.StatusOK, decodeMemberTokenRevokeUI),
		apiBinding(http.MethodDelete, "/api/v1/workspaces/{workspaceId}/members/{memberId}/tokens/{tokenId}", http.StatusNoContent, decodeMemberTokenRevokeAPI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}

	// Workspace (personal) API tokens.
	descriptor, err = usecases.Define(
		useCaseMeta("workspace_tokens_list", "List workspace API tokens",
			"List the caller's own API tokens in the workspace plus the scopes their current permissions allow.",
			[]ident.Permission{ident.WorkspaceRead}, usecases.RiskRead, usecases.OrdinaryAction(), usecases.ScopeWorkspace, "token.list", ""),
		func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[map[string]any], error) {
			tokens, err := s.ListAPITokens(ctx, ex.Actor)
			if err != nil {
				return usecases.Reply[map[string]any]{}, err
			}
			if ex.Surface == usecases.SurfaceAPI {
				items := make([]map[string]any, 0, len(tokens))
				for _, token := range tokens {
					items = append(items, apiTokenDTO(token))
				}
				return usecases.Reply[map[string]any]{
					Data: map[string]any{"tokens": items}, Summary: fmt.Sprintf("Listed %d API token(s).", len(items)),
					Reference: &usecases.Reference{Type: "api_token", ID: "tokens", WorkspaceID: int64(ex.WorkspaceID)},
				}, nil
			}
			available, err := s.AvailableAPITokenScopes(ctx, ex.Actor)
			if err != nil {
				return usecases.Reply[map[string]any]{}, err
			}
			now := time.Now().UTC()
			items := make([]map[string]any, 0, len(tokens))
			for _, token := range tokens {
				entry := map[string]any{
					"id": token.ID.String(), "name": token.Name, "scopes": permissionStrings(token.Scopes),
					"status": uiTokenStatus(token, now), "createdAt": token.CreatedAt,
				}
				if token.ExpiresAt != nil {
					entry["expiresAt"] = *token.ExpiresAt
				}
				if token.LastUsedAt != nil {
					entry["lastUsedAt"] = *token.LastUsedAt
				}
				if token.RevokedAt != nil {
					entry["revokedAt"] = *token.RevokedAt
				}
				items = append(items, entry)
			}
			scopes := make([]map[string]any, 0, len(available))
			for _, entry := range available {
				scopes = append(scopes, map[string]any{"permission": string(entry.Permission), "group": entry.Group, "action": entry.Action})
			}
			return usecases.Reply[map[string]any]{
				Data: map[string]any{
					"workspaceId": int64(ex.WorkspaceID), "workspaceName": workspaceNameFor(ctx, s, ex.Actor.UserID, ex.WorkspaceID),
					"role": string(ex.Actor.Role), "tokens": items, "scopes": scopes,
				},
				Summary:   fmt.Sprintf("Listed %d API token(s).", len(items)),
				Reference: &usecases.Reference{Type: "api_token", ID: "tokens", WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		uiBinding(http.MethodGet, "/workspaces/{workspaceId}/settings/tokens", http.StatusOK, decodeWorkspaceTokensListUI),
		apiBinding(http.MethodGet, "/api/v1/workspaces/{workspaceId}/tokens", http.StatusOK, decodeWorkspaceTokensListAPI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}

	descriptor, err = usecases.Define(
		useCaseMeta("workspace_token_create", "Create workspace API token",
			"Create a personal workspace API token limited to a subset of the caller's permissions. The secret is returned once.",
			[]ident.Permission{ident.WorkspaceUpdate}, usecases.RiskWrite, usecases.HighRiskAction(usecases.ActionCategoryCredentials), usecases.ScopeWorkspace, "token.create", "Revoke the created token."),
		func(ctx context.Context, ex usecases.Execution, input tokenCreateUseCaseInput) (usecases.Reply[map[string]any], error) {
			expiresAt, err := parseTokenExpiry(input.ExpiresAt)
			if err != nil {
				return usecases.Reply[map[string]any]{}, err
			}
			created, err := s.CreateAPIToken(ctx, ex.Actor, input.Name, parseTokenScopes(input.Scopes), expiresAt, identityAudit(ex))
			if err != nil {
				return usecases.Reply[map[string]any]{}, err
			}
			ref := &usecases.Reference{Type: "api_token", ID: created.ID.String(), Title: created.Name, WorkspaceID: int64(ex.WorkspaceID)}
			if ex.Surface == usecases.SurfaceAPI {
				return usecases.Reply[map[string]any]{
					Data:    map[string]any{"token": apiTokenDTO(created.APIToken), "secret": created.Secret},
					Summary: "Created workspace API token.", Reference: ref,
				}, nil
			}
			return usecases.Reply[map[string]any]{
				Data:    map[string]any{"tokenId": created.ID.String(), "name": created.Name, "secret": created.Secret},
				Summary: "Created workspace API token.", Reference: ref,
			}, nil
		},
		uiBinding(http.MethodPost, "/workspaces/{workspaceId}/settings/tokens/create", http.StatusOK, decodeWorkspaceTokenCreateUI),
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPost,
			Path: "/api/v1/workspaces/{workspaceId}/tokens", SuccessStatus: http.StatusCreated,
			ResponseHeaders: map[string]string{"Cache-Control": "no-store"}, DecodeRequest: decodeWorkspaceTokenCreateAPI,
		}),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}

	descriptor, err = usecases.Define(
		useCaseMeta("workspace_token_update", "Update workspace API token scopes",
			"Replace the permission scopes of the caller's own workspace API token.",
			[]ident.Permission{ident.WorkspaceUpdate}, usecases.RiskWrite, usecases.HighRiskAction(usecases.ActionCategoryCredentials), usecases.ScopeWorkspace, "token.update", "Restore the token's previous scopes."),
		func(ctx context.Context, ex usecases.Execution, input tokenUpdateUseCaseInput) (usecases.Reply[map[string]any], error) {
			tokenID, err := ident.ParseAPITokenID(input.TokenID)
			if err != nil {
				if ex.Surface == usecases.SurfaceAPI {
					return usecases.Reply[map[string]any]{}, ident.ErrNotFound
				}
				return usecases.Reply[map[string]any]{}, invalidUseCaseInput("tokenId is invalid")
			}
			if err := s.UpdateAPITokenScopes(ctx, ex.Actor, tokenID, parseTokenScopes(input.Scopes), identityAudit(ex)); err != nil {
				return usecases.Reply[map[string]any]{}, err
			}
			return usecases.Reply[map[string]any]{
				Data: map[string]any{}, Summary: "Updated workspace API token scopes.",
				Reference: &usecases.Reference{Type: "api_token", ID: tokenID.String(), WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		apiBinding(http.MethodPatch, "/api/v1/workspaces/{workspaceId}/tokens/{tokenId}", http.StatusNoContent, decodeWorkspaceTokenUpdateAPI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}

	descriptor, err = usecases.Define(
		useCaseMeta("workspace_token_revoke", "Revoke workspace API token",
			"Revoke one of the caller's own workspace API tokens.",
			[]ident.Permission{ident.WorkspaceUpdate}, usecases.RiskWrite, usecases.HighRiskAction(usecases.ActionCategoryCredentials), usecases.ScopeWorkspace, "token.revoke", "Issue a new token."),
		func(ctx context.Context, ex usecases.Execution, input tokenIDUseCaseInput) (usecases.Reply[map[string]any], error) {
			tokenID, err := ident.ParseAPITokenID(input.TokenID)
			if err != nil {
				if ex.Surface == usecases.SurfaceAPI {
					return usecases.Reply[map[string]any]{}, ident.ErrNotFound
				}
				return usecases.Reply[map[string]any]{}, invalidUseCaseInput("tokenId is invalid")
			}
			if err := s.RevokeAPIToken(ctx, ex.Actor, tokenID, identityAudit(ex)); err != nil {
				return usecases.Reply[map[string]any]{}, err
			}
			ref := &usecases.Reference{Type: "api_token", ID: tokenID.String(), WorkspaceID: int64(ex.WorkspaceID)}
			if ex.Surface == usecases.SurfaceAPI {
				return usecases.Reply[map[string]any]{Data: map[string]any{}, Summary: "Revoked workspace API token.", Reference: ref}, nil
			}
			return usecases.Reply[map[string]any]{
				Data:    map[string]any{"tokenId": tokenID.String(), "revoked": true},
				Summary: "Revoked workspace API token.", Reference: ref,
			}, nil
		},
		uiBinding(http.MethodPost, "/workspaces/{workspaceId}/settings/tokens/revoke", http.StatusOK, decodeWorkspaceTokenRevokeUI),
		apiBinding(http.MethodDelete, "/api/v1/workspaces/{workspaceId}/tokens/{tokenId}", http.StatusNoContent, decodeWorkspaceTokenRevokeAPI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}

	// Provisioning credentials and default role.
	descriptor, err = usecases.Define(
		useCaseMeta("workspace_provisioning_get", "Read provisioning settings",
			"Read the workspace SCIM provisioning default role and the delegable role choices.",
			[]ident.Permission{ident.SCIMManage}, usecases.RiskRead, usecases.OrdinaryAction(), usecases.ScopeWorkspace, "provisioning.get", ""),
		func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[map[string]any], error) {
			defaultRole, err := s.GetSCIMDefaultRole(ctx, ex.Actor)
			if err != nil {
				return usecases.Reply[map[string]any]{}, err
			}
			roles, err := s.ListSCIMDefaultRoles(ctx, ex.Actor)
			if err != nil {
				return usecases.Reply[map[string]any]{}, err
			}
			items := make([]map[string]any, 0, len(roles))
			for _, role := range roles {
				items = append(items, map[string]any{"id": string(role.ID), "name": role.Name})
			}
			return usecases.Reply[map[string]any]{
				Data:      map[string]any{"defaultRoleId": string(defaultRole), "roles": items},
				Summary:   "Read provisioning settings.",
				Reference: &usecases.Reference{Type: "workspace", ID: ex.WorkspaceID.String(), WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		})
	if err := add(descriptor, err); err != nil {
		return nil, err
	}
	credentialMeta := func(id, title, description, auditAction, recovery string) usecases.Meta {
		return useCaseMeta(id, title, description, []ident.Permission{ident.SCIMManage}, usecases.RiskWrite, usecases.HighRiskAction(usecases.ActionCategoryCredentials), usecases.ScopeWorkspace, auditAction, recovery)
	}
	descriptor, err = usecases.Define(
		credentialMeta("provisioning_credential_create", "Create provisioning credential",
			"Create a new SCIM provisioning credential, revoking the previous active credential. The secret is returned once.",
			"provisioning_credential.create", "Revoke the credential."),
		func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[map[string]any], error) {
			created, err := s.CreateSCIMToken(ctx, ex.Actor, identityAudit(ex))
			if err != nil {
				return usecases.Reply[map[string]any]{}, err
			}
			return usecases.Reply[map[string]any]{
				Data: map[string]any{"secret": created.Secret}, Summary: "Created provisioning credential.",
				Reference: &usecases.Reference{Type: "provisioning_credential", ID: created.ID.String(), WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		uiBinding(http.MethodPost, "/workspaces/{workspaceId}/settings/provisioning/create", http.StatusOK, decodeProvisioningCreateUI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}
	descriptor, err = usecases.Define(
		credentialMeta("provisioning_credential_revoke", "Revoke provisioning credential",
			"Revoke the workspace's active SCIM provisioning credential.",
			"provisioning_credential.revoke", "Create a new provisioning credential."),
		func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[map[string]any], error) {
			if err := s.RevokeSCIMToken(ctx, ex.Actor, identityAudit(ex)); err != nil {
				return usecases.Reply[map[string]any]{}, err
			}
			return usecases.Reply[map[string]any]{
				Data: map[string]any{"revoked": true}, Summary: "Revoked provisioning credential.",
				Reference: &usecases.Reference{Type: "provisioning_credential", ID: "credential", WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		uiBinding(http.MethodPost, "/workspaces/{workspaceId}/settings/provisioning/revoke", http.StatusOK, decodeProvisioningRevokeUI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}
	descriptor, err = usecases.Define(
		credentialMeta("scim_token_create", "Create SCIM token",
			"Create a new SCIM token for the workspace, revoking the previous active token. The secret is returned once.",
			"scim.token.create", "Revoke the SCIM token."),
		func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[map[string]any], error) {
			created, err := s.CreateSCIMToken(ctx, ex.Actor, identityAudit(ex))
			if err != nil {
				return usecases.Reply[map[string]any]{}, err
			}
			return usecases.Reply[map[string]any]{
				Data:      map[string]any{"id": created.ID.String(), "workspaceId": created.WorkspaceID, "secret": created.Secret},
				Summary:   "Created SCIM token.",
				Reference: &usecases.Reference{Type: "provisioning_credential", ID: created.ID.String(), WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		usecases.WithRoute(usecases.RouteBinding{
			Surface: usecases.SurfaceAPI, Method: http.MethodPost,
			Path: "/api/v1/workspaces/{workspaceId}/scim-token", SuccessStatus: http.StatusCreated,
			ResponseHeaders: map[string]string{"Cache-Control": "no-store"}, DecodeRequest: decodeSCIMTokenAPI,
		}),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}
	descriptor, err = usecases.Define(
		credentialMeta("scim_token_revoke", "Revoke SCIM token",
			"Revoke the workspace's active SCIM token.",
			"scim.token.revoke", "Create a new SCIM token."),
		func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[map[string]any], error) {
			if err := s.RevokeSCIMToken(ctx, ex.Actor, identityAudit(ex)); err != nil {
				return usecases.Reply[map[string]any]{}, err
			}
			return usecases.Reply[map[string]any]{
				Data: map[string]any{}, Summary: "Revoked SCIM token.",
				Reference: &usecases.Reference{Type: "provisioning_credential", ID: "credential", WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		apiBinding(http.MethodDelete, "/api/v1/workspaces/{workspaceId}/scim-token", http.StatusNoContent, decodeSCIMTokenAPI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}
	descriptor, err = usecases.Define(
		useCaseMeta("provisioning_default_role_set", "Set provisioning default role",
			"Set or clear the custom workspace role assigned to newly SCIM-provisioned members.",
			[]ident.Permission{ident.SCIMManage}, usecases.RiskWrite, usecases.HighRiskAction(usecases.ActionCategoryAccessPolicy), usecases.ScopeWorkspace, "scim.default_role.set", "Set the previous default role."),
		func(ctx context.Context, ex usecases.Execution, input provisioningDefaultRoleUseCaseInput) (usecases.Reply[map[string]any], error) {
			roleID := ident.WorkspaceRoleID(input.RoleID)
			if err := s.SetSCIMDefaultRole(ctx, ex.Actor, roleID, identityAudit(ex)); err != nil {
				return usecases.Reply[map[string]any]{}, err
			}
			data := map[string]any{}
			if input.RoleID != "" {
				data["defaultRoleId"] = input.RoleID
			}
			return usecases.Reply[map[string]any]{
				Data: data, Summary: "Updated provisioning default role.",
				Reference: &usecases.Reference{Type: "workspace", ID: ex.WorkspaceID.String(), WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		uiBinding(http.MethodPost, "/workspaces/{workspaceId}/settings/provisioning/default-role", http.StatusOK, decodeProvisioningDefaultRoleUI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}

	// Ownership transfer and leaving.
	descriptor, err = usecases.Define(
		// Legacy gate is membership, not ownership:transfer — targets must read
		// the context to accept. The service still enforces owner/target authority.
		useCaseMeta("ownership_context_get", "Read ownership transfer context",
			"Read the workspace members eligible for an ownership transfer and any pending transfer for the caller.",
			[]ident.Permission{ident.WorkspaceRead}, usecases.RiskRead, usecases.OrdinaryAction(), usecases.ScopeWorkspace, "ownership.context.get", ""),
		func(ctx context.Context, ex usecases.Execution, input ownershipContextUseCaseInput) (usecases.Reply[map[string]any], error) {
			workspaceName := ""
			workspaceRole := string(ex.Actor.Role)
			if workspaces, err := s.ListWorkspaces(ctx, ex.Actor.UserID); err == nil {
				for _, workspace := range workspaces {
					if workspace.ID == ex.WorkspaceID {
						workspaceName = workspace.Name
						workspaceRole = string(workspace.Role)
						break
					}
				}
			}
			authMethod := input.AuthMethod
			if authMethod == "" {
				authMethod = ex.Actor.AuthMethod
			}
			memberItems := make([]map[string]any, 0)
			var members []ident.MemberSummary
			if ex.Actor.Permissions[ident.MembersRead] {
				listed, err := s.ListMembers(ctx, ex.Actor)
				if err == nil {
					members = listed
					for _, member := range listed {
						if workspaceRole == string(ident.Owner) && member.UserID != ex.Actor.UserID {
							memberItems = append(memberItems, map[string]any{
								"memberId": int64(member.ID), "email": member.Email, "role": string(member.Role),
							})
						}
					}
				}
			}
			var pendingValue any
			if pending, err := s.PendingOwnershipTransfer(ctx, ex.Actor.UserID, ex.WorkspaceID); err == nil {
				viewerRole := ""
				if pending.TargetUserID == ex.Actor.UserID {
					viewerRole = "target"
				} else if pending.OwnerUserID == ex.Actor.UserID {
					viewerRole = "owner"
				}
				targetEmail := ""
				for _, member := range members {
					if member.ID == pending.TargetMemberID {
						targetEmail = member.Email
						break
					}
				}
				pendingValue = map[string]any{
					"targetMemberId": int64(pending.TargetMemberID), "targetEmail": targetEmail,
					"expiresAt": pending.ExpiresAt, "viewerRole": viewerRole,
				}
			} else if !errors.Is(err, ident.ErrNotFound) {
				return usecases.Reply[map[string]any]{}, err
			}
			return usecases.Reply[map[string]any]{
				Data: map[string]any{
					"workspaceId": int64(ex.WorkspaceID), "workspaceName": workspaceName,
					"role": workspaceRole, "authMethod": authMethod, "proofReady": input.ProofReady,
					"members": memberItems, "pending": pendingValue,
				},
				Summary:   "Read ownership transfer context.",
				Reference: &usecases.Reference{Type: "workspace", ID: ex.WorkspaceID.String(), WorkspaceID: int64(ex.WorkspaceID)},
			}, nil
		},
		uiBinding(http.MethodGet, "/workspaces/{workspaceId}/settings/ownership", http.StatusOK, codec.decodeOwnershipContextUI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}
	ownershipMeta := func(id, title, description, auditAction, recovery string) usecases.Meta {
		return useCaseMeta(id, title, description, []ident.Permission{ident.OwnershipTransfer}, usecases.RiskWrite, usecases.HighRiskAction(usecases.ActionCategoryAccessPolicy), usecases.ScopeWorkspace, auditAction, recovery)
	}
	ownershipUIFailureResult := func(ex usecases.Execution, err error) (usecases.Reply[map[string]any], error) {
		warn := false
		if err := membershipNotification(err, &warn); err != nil {
			return usecases.Reply[map[string]any]{}, err
		}
		return usecases.Reply[map[string]any]{
			Data:      map[string]any{"workspaceId": int64(ex.WorkspaceID), "notificationFailed": warn},
			Summary:   "Updated workspace ownership.",
			Reference: &usecases.Reference{Type: "workspace", ID: ex.WorkspaceID.String(), WorkspaceID: int64(ex.WorkspaceID)},
		}, nil
	}
	descriptor, err = usecases.Define(
		ownershipMeta("ownership_transfer_propose", "Propose ownership transfer",
			"Propose transferring workspace ownership to another member after fresh reauthentication.",
			"ownership.transfer.propose", "Cancel the pending transfer."),
		func(ctx context.Context, ex usecases.Execution, input ownershipMutationUseCaseInput) (usecases.Reply[map[string]any], error) {
			if input.SessionSecret == "" {
				if ex.Surface == usecases.SurfaceAPI {
					return usecases.Reply[map[string]any]{}, ident.ErrInvalidSession
				}
				return usecases.Reply[map[string]any]{}, invalidUseCaseInput("sessionSecret is required")
			}
			if ex.Surface == usecases.SurfaceAPI && input.MemberID <= 0 {
				return usecases.Reply[map[string]any]{}, usecases.ErrInvalidInput
			}
			if input.MemberID <= 0 {
				return usecases.Reply[map[string]any]{}, invalidUseCaseInput("memberId is required")
			}
			credential := ident.OwnershipReauthentication{Password: input.Password, OIDCProof: input.OIDCProof}
			var err error
			if ex.Surface == usecases.SurfaceAPI && input.APIToken != "" {
				err = s.ProposeOwnershipTransferWithAPIToken(ctx, input.APIToken, input.SessionSecret, ex.WorkspaceID, ident.MemberID(input.MemberID), credential, identityAudit(ex))
			} else {
				err = s.ProposeOwnershipTransfer(ctx, input.SessionSecret, ex.WorkspaceID, ident.MemberID(input.MemberID), credential, identityAudit(ex))
			}
			if ex.Surface == usecases.SurfaceAPI {
				warn := false
				if err := membershipNotification(err, &warn); err != nil {
					return usecases.Reply[map[string]any]{}, err
				}
				data := map[string]any{"status": "pending"}
				if warn {
					data["notificationWarning"] = "The transfer was proposed, but the notification could not be delivered."
				}
				return usecases.Reply[map[string]any]{
					Data: data, Summary: "Proposed workspace ownership transfer.",
					Reference: &usecases.Reference{Type: "workspace", ID: ex.WorkspaceID.String(), WorkspaceID: int64(ex.WorkspaceID)},
				}, nil
			}
			return ownershipUIFailureResult(ex, err)
		},
		uiBinding(http.MethodPost, "/workspaces/{workspaceId}/settings/ownership/propose", http.StatusOK, codec.decodeOwnershipMutationUI),
		apiBinding(http.MethodPost, "/api/v1/workspaces/{workspaceId}/ownership", http.StatusAccepted, codec.decodeTransferOwnershipAPI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}
	descriptor, err = usecases.Define(
		useCaseMeta("ownership_transfer_accept", "Accept ownership transfer",
			"Accept a pending ownership transfer to the caller after fresh reauthentication.",
			[]ident.Permission{ident.WorkspaceRead}, usecases.RiskWrite, usecases.HighRiskAction(usecases.ActionCategoryAccessPolicy), usecases.ScopeWorkspace, "ownership.transfer.accept", "Transfer ownership back."),
		func(ctx context.Context, ex usecases.Execution, input ownershipMutationUseCaseInput) (usecases.Reply[map[string]any], error) {
			if input.SessionSecret == "" {
				return usecases.Reply[map[string]any]{}, invalidUseCaseInput("sessionSecret is required")
			}
			err := s.AcceptOwnershipTransfer(ctx, input.SessionSecret, ex.WorkspaceID, ident.OwnershipReauthentication{Password: input.Password, OIDCProof: input.OIDCProof}, identityAudit(ex))
			return ownershipUIFailureResult(ex, err)
		},
		uiBinding(http.MethodPost, "/workspaces/{workspaceId}/settings/ownership/accept", http.StatusOK, codec.decodeOwnershipMutationUI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}
	descriptor, err = usecases.Define(
		ownershipMeta("ownership_transfer_cancel", "Cancel ownership transfer",
			"Cancel a pending ownership transfer proposed by the current owner.",
			"ownership.transfer.cancel", "Propose the transfer again."),
		func(ctx context.Context, ex usecases.Execution, input ownershipMutationUseCaseInput) (usecases.Reply[map[string]any], error) {
			if input.SessionSecret == "" {
				return usecases.Reply[map[string]any]{}, invalidUseCaseInput("sessionSecret is required")
			}
			return ownershipUIFailureResult(ex, s.CancelOwnershipTransfer(ctx, input.SessionSecret, ex.WorkspaceID, identityAudit(ex)))
		},
		uiBinding(http.MethodPost, "/workspaces/{workspaceId}/settings/ownership/cancel", http.StatusOK, codec.decodeOwnershipMutationUI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}
	descriptor, err = usecases.Define(
		useCaseMeta("workspace_leave", "Leave workspace",
			"Remove the caller's own membership from the workspace. An owner must transfer ownership first.",
			[]ident.Permission{ident.MembersRead}, usecases.RiskWrite, usecases.HighRiskAction(usecases.ActionCategoryAccessPolicy), usecases.ScopeWorkspace, "workspace.leave", "Ask an administrator to add you back to the workspace."),
		func(ctx context.Context, ex usecases.Execution, input ownershipMutationUseCaseInput) (usecases.Reply[map[string]any], error) {
			if input.SessionSecret == "" {
				return usecases.Reply[map[string]any]{}, invalidUseCaseInput("sessionSecret is required")
			}
			return ownershipUIFailureResult(ex, s.LeaveWorkspace(ctx, input.SessionSecret, ex.WorkspaceID, identityAudit(ex)))
		},
		uiBinding(http.MethodPost, "/workspaces/{workspaceId}/settings/ownership/leave", http.StatusOK, codec.decodeOwnershipMutationUI),
	)
	if err := add(descriptor, err); err != nil {
		return nil, err
	}

	// Platform administrator allowances and creator attestation keep their
	// legacy private UI routes until the platform scope carries a session
	// actor; registry ScopePlatform authorizes only service principals.
	descriptor, err = usecases.Define(
		useCaseMeta("workspace_allowances_list", "List workspace allowances",
			"List workspace creator accounts with their creation allowance and count. Instance administrator only.",
			[]ident.Permission{ident.WorkspaceRead}, usecases.RiskRead, usecases.OrdinaryAction(), usecases.ScopePlatform, "workspace.allowance.list", ""),
		func(ctx context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[allowanceListUseCaseResult], error) {
			actor := ident.Principal{UserID: ex.Actor.UserID, AuthMethod: ex.Actor.AuthMethod, AuthLevel: ex.Actor.AuthLevel}
			if err := s.RequireInstanceAdminMFA(ctx, actor.UserID, actor.AuthLevel); err != nil {
				return usecases.Reply[allowanceListUseCaseResult]{}, err
			}
			accounts, err := s.ListWorkspaceCreatorAccounts(ctx, actor.UserID)
			if err != nil {
				return usecases.Reply[allowanceListUseCaseResult]{}, err
			}
			incomplete, err := s.WorkspaceCreatorAttributionIncomplete(ctx, actor.UserID)
			if err != nil {
				return usecases.Reply[allowanceListUseCaseResult]{}, err
			}
			result := allowanceListUseCaseResult{Accounts: make([]allowanceAccountUseCaseView, 0, len(accounts)), Incomplete: incomplete}
			for _, account := range accounts {
				result.Accounts = append(result.Accounts, allowanceAccountUseCaseView{UserID: int64(account.UserID), Email: account.Email, Limit: account.Limit, Count: account.Count})
			}
			return usecases.Reply[allowanceListUseCaseResult]{
				Data: result, Summary: fmt.Sprintf("Listed %d workspace creator account(s).", len(result.Accounts)),
				Reference: &usecases.Reference{Type: "workspace_creator_allowance", ID: "allowances"},
			}, nil
		})
	if err := add(descriptor, err); err != nil {
		return nil, err
	}
	descriptor, err = usecases.Define(
		useCaseMeta("workspace_allowance_set", "Set workspace allowance",
			"Set or clear a user's workspace creation allowance. Instance administrator only.",
			[]ident.Permission{ident.WorkspaceUpdate}, usecases.RiskWrite, usecases.HighRiskAction(usecases.ActionCategoryAccessPolicy), usecases.ScopePlatform, "workspace.allowance.set", "Restore the previous workspace creation allowance."),
		func(ctx context.Context, ex usecases.Execution, input allowanceSetUseCaseInput) (usecases.Reply[allowanceAccountUseCaseView], error) {
			if input.UserID <= 0 {
				return usecases.Reply[allowanceAccountUseCaseView]{}, invalidUseCaseInput("userId is required")
			}
			actor := ident.Principal{UserID: ex.Actor.UserID, AuthMethod: ex.Actor.AuthMethod, AuthLevel: ex.Actor.AuthLevel}
			var reviewed []ident.WorkspaceCreatorReview
			if input.ReviewCount != nil && input.ReviewIncomplete != nil {
				reviewed = append(reviewed, ident.WorkspaceCreatorReview{Count: *input.ReviewCount, Incomplete: *input.ReviewIncomplete})
			}
			if err := s.SetWorkspaceCreatorAllowance(ctx, actor, ident.UserID(input.UserID), input.Limit, identityAudit(ex), reviewed...); err != nil {
				return usecases.Reply[allowanceAccountUseCaseView]{}, err
			}
			accounts, err := s.ListWorkspaceCreatorAccounts(ctx, actor.UserID)
			if err != nil {
				return usecases.Reply[allowanceAccountUseCaseView]{}, err
			}
			for _, account := range accounts {
				if int64(account.UserID) == input.UserID {
					view := allowanceAccountUseCaseView{UserID: int64(account.UserID), Email: account.Email, Limit: account.Limit, Count: account.Count}
					return usecases.Reply[allowanceAccountUseCaseView]{
						Data: view, Summary: "Updated workspace creation allowance.",
						Reference: &usecases.Reference{Type: "workspace_creator_allowance", ID: fmt.Sprintf("%d", input.UserID), Title: account.Email},
					}, nil
				}
			}
			return usecases.Reply[allowanceAccountUseCaseView]{}, ident.ErrNotFound
		})
	if err := add(descriptor, err); err != nil {
		return nil, err
	}
	descriptor, err = usecases.Define(
		useCaseMeta("workspace_creator_attest", "Attest workspace creator",
			"Record administrator-verified external evidence of a workspace's creator. Instance administrator only.",
			[]ident.Permission{ident.WorkspaceUpdate}, usecases.RiskWrite, usecases.HighRiskAction(usecases.ActionCategorySecurityControls), usecases.ScopePlatform, "workspace.creator_attribution.attest", "Attribution changes are append-only evidence."),
		func(ctx context.Context, ex usecases.Execution, input creatorAttestUseCaseInput) (usecases.Reply[creatorAttestUseCaseResult], error) {
			actor := ident.Principal{UserID: ex.Actor.UserID, AuthMethod: ex.Actor.AuthMethod, AuthLevel: ex.Actor.AuthLevel}
			if err := s.AttestWorkspaceCreator(ctx, actor, ident.WorkspaceID(input.WorkspaceID), ident.UserID(input.UserID), input.Reference, input.Attested, identityAudit(ex)); err != nil {
				return usecases.Reply[creatorAttestUseCaseResult]{}, err
			}
			return usecases.Reply[creatorAttestUseCaseResult]{
				Data: creatorAttestUseCaseResult{Recorded: true}, Summary: "Recorded workspace creator attestation.",
				Reference: &usecases.Reference{Type: "workspace", ID: ident.WorkspaceID(input.WorkspaceID).String(), WorkspaceID: input.WorkspaceID},
			}, nil
		})
	if err := add(descriptor, err); err != nil {
		return nil, err
	}
	return descriptors, nil
}

func containsFold(value, lower string) bool {
	return strings.Contains(strings.ToLower(value), strings.ToLower(lower))
}
