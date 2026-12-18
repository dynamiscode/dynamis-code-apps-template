package catalogclients

import (
	"context"
	"database/sql"
	"errors"

	"example.com/dynamis-code/apps-template/internal/engagement"
	"example.com/dynamis-code/apps-template/internal/identity"
	bookingcatalog "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
)

type exportBookingEngagement struct {
	BookingID    bookingcatalog.BookingID `json:"bookingId"`
	EngagementID engagement.ID            `json:"engagementId"`
}

func (s *Service) ExportSection(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, limit int) (map[string]any, int, error) {
	if limit <= 0 {
		return nil, 0, nil
	}
	access := func(permission identity.Permission) (identity.ResourceAccessPlan, error) {
		plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, permission)
		if errors.Is(err, identity.ErrForbidden) {
			return s.auth.PlanOwnerRecoveryAccessInTx(ctx, tx, actor, workspace, permission)
		}
		return plan, err
	}
	bookingPlan, err := access("bookings:read")
	if errors.Is(err, identity.ErrForbidden) && actor.WorkspaceID == workspace {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	if !bookingPlan.Allows(identity.ResourceAttributes{}) {
		return nil, 0, nil
	}
	engagementPlan, err := access("engagements:read")
	if err != nil && !errors.Is(err, identity.ErrForbidden) {
		return nil, 0, err
	}
	clientPlan, err := access("clients:read")
	if err != nil && !errors.Is(err, identity.ErrForbidden) {
		return nil, 0, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT b.id, b.engagement_id, e.id, COALESCE(e.assignee_id, 0), c.id, COALESCE(c.created_by_user_id, 0) FROM scheduling_bookings b LEFT JOIN engagements e ON e.id = b.engagement_id AND e.workspace_id = b.workspace_id LEFT JOIN clients c ON c.id = e.client_id AND c.workspace_id = e.workspace_id WHERE b.workspace_id = $1 AND b.engagement_id IS NOT NULL ORDER BY b.id LIMIT $2`, workspace, limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	links := []exportBookingEngagement{}
	for rows.Next() {
		var link exportBookingEngagement
		var foundEngagement, foundClient sql.NullInt64
		var assigned, creator identity.UserID
		if err := rows.Scan(&link.BookingID, &link.EngagementID, &foundEngagement, &assigned, &foundClient, &creator); err != nil {
			return nil, 0, err
		}
		if !foundEngagement.Valid || !foundClient.Valid || !engagementPlan.Allows(identity.ResourceAttributes{AssignedTo: assigned}) || !clientPlan.Allows(identity.ResourceAttributes{CreatedBy: creator}) {
			return nil, 0, identity.ErrForbidden
		}
		links = append(links, link)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return map[string]any{"schedulingBookingEngagements": links}, len(links), nil
}
