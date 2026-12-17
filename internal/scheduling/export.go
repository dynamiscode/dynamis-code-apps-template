package scheduling

import (
	"context"
	"database/sql"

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
	for _, permission := range []identity.Permission{"scheduling_resources:read", "working_hours:read", "members:read", "workspace:read"} {
		plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, permission)
		if err != nil || !plan.Allows(identity.ResourceAttributes{}) {
			return nil, 0, identity.ErrForbidden
		}
	}
	var zone string
	if err := tx.QueryRowContext(ctx, `SELECT time_zone FROM workspaces WHERE id = $1`, workspace).Scan(&zone); err != nil {
		return nil, 0, err
	}
	resources := []exportResource{}
	rows, err := tx.QueryContext(ctx, `SELECT id, name, user_id FROM scheduling_resources WHERE workspace_id = $1 ORDER BY id LIMIT $2`, workspace, limit)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var r exportResource
		if err := rows.Scan(&r.ID, &r.Name, &r.UserID); err != nil {
			rows.Close()
			return nil, 0, err
		}
		resources = append(resources, r)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	rows.Close()
	hours := []exportHours{}
	rows, err = tx.QueryContext(ctx, `SELECT h.resource_id, h.weekday, h.start_time, h.end_time FROM scheduling_working_hours h JOIN scheduling_resources r ON r.id = h.resource_id WHERE r.workspace_id = $1 ORDER BY h.resource_id, h.weekday, h.start_time, h.end_time LIMIT $2`, workspace, limit)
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
	return map[string]any{"schedulingTimeZone": zone, "schedulingResources": resources, "schedulingWorkingHours": hours}, len(resources) + len(hours), nil
}
