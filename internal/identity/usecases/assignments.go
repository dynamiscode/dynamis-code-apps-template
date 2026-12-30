package identityusecases

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	ident "example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

type assignmentInput struct {
	RoleID       string `json:"roleId"`
	MemberID     int64  `json:"memberId"`
	Action       string `json:"action"`
	PreviewToken string `json:"previewToken,omitempty"`
	Confirm      bool   `json:"confirm,omitempty"`
}

func (input assignmentInput) change() ident.MemberRoleChange {
	return ident.MemberRoleChange{MemberID: ident.MemberID(input.MemberID), RoleID: ident.WorkspaceRoleID(input.RoleID), Action: input.Action}
}

func decodeAssignment(r *http.Request) (json.RawMessage, error) {
	var input assignmentInput
	if err := decodeStrictBody(r, &input); err != nil {
		return nil, err
	}
	if input.MemberID <= 0 || input.RoleID == "" || (input.Action != "add" && input.Action != "remove") {
		return nil, errors.New("select a member, role and assignment action")
	}
	return marshalRouteInput(input)
}

type staleAssignment struct{}

func (staleAssignment) Error() string {
	return "Access changed. Check the current assignment and review again."
}

func (e staleAssignment) HTTPProblem() (int, string, string) {
	return http.StatusConflict, "assignment-stale", e.Error()
}

func assignmentError(err error) error {
	switch {
	case errors.Is(err, ident.ErrNotFound), errors.Is(err, ident.ErrInvalidRole), errors.Is(err, ident.ErrRoleConflict):
		return staleAssignment{}
	default:
		return err
	}
}

func assignmentGrants(values []ident.RoleGrant) []map[string]any {
	grants := make([]map[string]any, 0, len(values))
	for _, grant := range values {
		grants = append(grants, routeRoleGrant(grant))
	}
	return grants
}

func registerAssignments(s *ident.Service, add func(*usecases.Descriptor, error) error) error {
	const base = "/workspaces/{workspaceId}/settings/roles/"
	meta := func(id, title string, risk usecases.Risk) usecases.Meta {
		m := useCaseMeta(id, title, title, []ident.Permission{ident.MembersRead, ident.RolesAssign},
			risk, usecases.OrdinaryAction(), usecases.ScopeWorkspace, id, "")
		m.SupportedSurfaces = []usecases.Surface{usecases.SurfacePrivateUI}
		m.DefaultSurfaces = m.SupportedSurfaces
		if risk == usecases.RiskWrite {
			m.Classification = usecases.HighRiskAction(usecases.ActionCategoryAccessPolicy)
			m.Recovery = "Inspect current access and review the reverse change."
		}
		return m
	}
	type reply = usecases.Reply[map[string]any]
	if err := add(usecases.Define(
		meta("workspace_role_holders", "Inspect assigned members and effective grants", usecases.RiskRead),
		func(ctx context.Context, ex usecases.Execution, input roleGetUseCaseInput) (reply, error) {
			view, err := s.InspectWorkspaceRole(ctx, ex.Actor, ident.WorkspaceRoleID(input.RoleID))
			if errors.Is(err, ident.ErrNotFound) {
				return reply{}, missingRoleProblem{}
			}
			if err != nil {
				return reply{}, err
			}
			holders := make([]map[string]any, 0, len(view.DirectMembers))
			for _, member := range view.DirectMembers {
				holders = append(holders, map[string]any{
					"id": int64(member.ID), "email": member.Email, "status": string(member.Status),
					"canRemove": !member.Self && member.Status == ident.Member,
				})
			}
			return reply{Data: map[string]any{
				"id": input.RoleID, "name": view.Role.Name, "members": holders, "grants": assignmentGrants(view.EffectiveGrants),
			}, Summary: "Inspected role assignments."}, nil
		},
		uiBinding(http.MethodGet, base+"{roleId}/assignments", http.StatusOK, decodeRoleIDPathUI),
	)); err != nil {
		return err
	}
	if err := add(usecases.Define(
		meta("workspace_assignment_preview", "Review one member role assignment", usecases.RiskRead),
		func(ctx context.Context, ex usecases.Execution, input assignmentInput) (reply, error) {
			if input.Confirm || input.PreviewToken != "" {
				return reply{}, invalidUseCaseInput("start a new review without confirmation")
			}
			review, err := s.PreviewMemberRoleChange(ctx, ex.Actor, input.change())
			if err != nil {
				return reply{}, assignmentError(err)
			}
			m := review.Member
			return reply{Data: map[string]any{
				"id": int64(m.ID), "email": m.Email, "roleName": review.RoleName,
				"before": assignmentGrants(review.Before), "after": assignmentGrants(review.After),
				"retained": append([]string{}, review.Retained...), "previewToken": review.PreviewToken,
				"gains": permissionStrings(m.Gains), "losses": permissionStrings(m.Losses), "uncertain": m.Uncertain,
				"becomesRoleless": m.BecomesRoleless, "becomesPermissionless": m.BecomesPermissionless,
			}, Summary: "Reviewed one role assignment."}, nil
		},
		uiBinding(http.MethodPost, base+"assignments/preview", http.StatusOK, decodeAssignment),
	)); err != nil {
		return err
	}
	return add(usecases.Define(
		meta("workspace_assignment_apply", "Confirm one member role assignment", usecases.RiskWrite),
		func(ctx context.Context, ex usecases.Execution, input assignmentInput) (reply, error) {
			if !input.Confirm || input.PreviewToken == "" {
				return reply{}, invalidUseCaseInput("review and confirm the assignment")
			}
			if err := s.ApplyMemberRoleChange(ctx, ex.Actor, input.change(), input.PreviewToken, identityAudit(ex)); err != nil {
				return reply{}, assignmentError(err)
			}
			return reply{Data: map[string]any{"saved": true}, Summary: "Updated one role assignment."}, nil
		},
		uiBinding(http.MethodPost, base+"assignments/apply", http.StatusOK, decodeAssignment),
	))
}
