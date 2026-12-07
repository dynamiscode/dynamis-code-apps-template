package engagement

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func resourcePredicate(plan identity.ResourceAccessPlan, condition identity.RoleCondition, column string) (string, []any) {
	if plan.UserID == 0 {
		return "1 = 0", nil
	}
	var alternatives []string
	var args []any
	for _, grant := range plan.Grants {
		var parts []string
		var values []any
		valid := true
		for _, item := range grant {
			if item != condition {
				valid = false
				break
			}
			parts = append(parts, column+" = ?")
			values = append(values, plan.UserID)
		}
		if !valid {
			continue
		}
		if len(parts) == 0 {
			return "1 = 1", nil
		}
		alternatives = append(alternatives, "("+strings.Join(parts, " AND ")+")")
		args = append(args, values...)
	}
	if len(alternatives) == 0 {
		return "1 = 0", nil
	}
	return "(" + strings.Join(alternatives, " OR ") + ")", args
}

func engagementPredicate(plan identity.ResourceAccessPlan, alias string) (string, []any) {
	return resourcePredicate(plan, identity.RoleConditionAssignedToCurrentMember, alias+".assignee_id")
}

func clientPredicate(plan identity.ResourceAccessPlan, alias string) (string, []any) {
	return resourcePredicate(plan, identity.RoleConditionCreatedByCurrentMember, alias+".created_by_user_id")
}

func (s *Service) admitMutation(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID) error {
	available, err := s.auth.FeatureAvailableInTx(ctx, tx, workspaceID, "clients")
	if err != nil {
		return err
	}
	if !available {
		return identity.ErrForbidden
	}
	return nil
}

func (s *Service) authorizeEngagementInTx(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspaceID identity.WorkspaceID, engagementID ID, permission identity.Permission) error {
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, permission)
	if err != nil {
		return identity.ErrForbidden
	}
	var assignee identity.UserID
	err = tx.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT COALESCE(assignee_id, 0) FROM engagements WHERE workspace_id = ? AND id = ?`), workspaceID, engagementID).Scan(&assignee)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if !plan.Allows(identity.ResourceAttributes{AssignedTo: assignee}) {
		return ErrNotFound
	}
	return nil
}

func (s *Service) AuthorizeClientEngagementUpdate(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID clients.ClientID, engagementID ID) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.authorizeEngagementInTx(ctx, tx, actor, workspaceID, engagementID, "engagements:update"); err != nil {
		return err
	}
	if _, err := clients.NewService(s.db, s.driver, s.auth, 0).GetInTx(ctx, tx, actor, workspaceID, clientID); err != nil {
		return err
	}
	var found int
	err = tx.QueryRowContext(ctx, database.Rebind(s.driver, `SELECT 1 FROM engagements WHERE workspace_id = ? AND id = ? AND client_id = ?`), workspaceID, engagementID, clientID).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) maskRelated(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspaceID identity.WorkspaceID, value *Engagement) {
	members, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, "members:read")
	if err != nil || !members.Allows(identity.ResourceAttributes{}) {
		if value.AssigneeID != actor.UserID {
			value.AssigneeID = 0
		}
		if value.NextAction.OwnerID != actor.UserID {
			value.NextAction.OwnerID = 0
		}
		for i := range value.History {
			if value.History[i].ActorUserID != actor.UserID {
				value.History[i].ActorUserID = 0
				value.History[i].ActorName = ""
			}
		}
	}
	files, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, "files:read")
	if err != nil || !files.Allows(identity.ResourceAttributes{}) {
		value.Agreement.FileID = ""
	}
}
