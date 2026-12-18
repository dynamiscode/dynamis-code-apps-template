package scheduling

import (
	"context"
	"database/sql"
	"errors"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type exportResource struct {
	ID     ResourceID       `json:"id"`
	Name   string           `json:"name"`
	UserID *identity.UserID `json:"userId"`
}
type exportHours struct {
	ResourceID ResourceID `json:"resourceId"`
	Weekday    int        `json:"weekday"`
	Start      string     `json:"start"`
	End        string     `json:"end"`
}

func (s *Service) ExportSection(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, limit int) (map[string]any, int, error) {
	if limit <= 0 {
		return nil, 0, nil
	}
	access := func(permission identity.Permission) (bool, error) {
		plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, permission)
		if errors.Is(err, identity.ErrForbidden) {
			plan, err = s.auth.PlanOwnerRecoveryAccessInTx(ctx, tx, actor, workspace, permission)
		}
		if errors.Is(err, identity.ErrForbidden) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		return plan.Allows(identity.ResourceAttributes{}), nil
	}
	canRead, err := access("scheduling_resources:read")
	if err != nil {
		return nil, 0, err
	}
	if !canRead {
		if actor.WorkspaceID != workspace {
			return nil, 0, identity.ErrForbidden
		}
		return nil, 0, nil
	}
	canHours, err := access("working_hours:read")
	if err != nil {
		return nil, 0, err
	}
	canMembers, err := access("members:read")
	if err != nil {
		return nil, 0, err
	}
	canWorkspace, err := access("workspace:read")
	if err != nil {
		return nil, 0, err
	}
	result := map[string]any{}
	if canWorkspace {
		var zone string
		if err := tx.QueryRowContext(ctx, `SELECT time_zone FROM workspaces WHERE id = $1`, workspace).Scan(&zone); err != nil {
			return nil, 0, err
		}
		result["schedulingTimeZone"] = zone
	}
	resources := []exportResource{}
	rows, err := tx.QueryContext(ctx, `SELECT r.id, r.name, r.user_id, u.id FROM scheduling_resources r LEFT JOIN users u ON u.id = r.user_id WHERE r.workspace_id = $1 ORDER BY r.id LIMIT $2`, workspace, limit)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var r exportResource
		var user sql.NullInt64
		if err := rows.Scan(&r.ID, &r.Name, &r.UserID, &user); err != nil {
			rows.Close()
			return nil, 0, err
		}
		if r.UserID != nil && (!user.Valid || !canMembers) {
			rows.Close()
			return nil, 0, identity.ErrForbidden
		}
		resources = append(resources, r)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	if len(resources) >= limit {
		return nil, len(resources), nil
	}
	result["schedulingResources"] = resources
	if !canHours {
		return result, len(resources), nil
	}
	hours := []exportHours{}
	rows, err = tx.QueryContext(ctx, `SELECT h.resource_id, h.weekday, h.start_time, h.end_time FROM scheduling_working_hours h JOIN scheduling_resources r ON r.id = h.resource_id WHERE r.workspace_id = $1 ORDER BY h.resource_id, h.weekday, h.start_time, h.end_time LIMIT $2`, workspace, limit-len(resources))
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var h exportHours
		if err := rows.Scan(&h.ResourceID, &h.Weekday, &h.Start, &h.End); err != nil {
			return nil, 0, err
		}
		hours = append(hours, h)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	result["schedulingWorkingHours"] = hours
	return result, len(resources) + len(hours), nil
}
