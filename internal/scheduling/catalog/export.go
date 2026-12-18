package catalog

import (
	"context"
	"database/sql"
	"errors"

	domaincatalog "example.com/dynamis-code/apps-template/internal/catalog"
	"example.com/dynamis-code/apps-template/internal/identity"
)

type exportBooking struct {
	ID         BookingID             `json:"id"`
	ResourceID ResourceID            `json:"resourceId"`
	EntryID    domaincatalog.EntryID `json:"entryId"`
	Start      string                `json:"start"`
	End        string                `json:"end"`
	Status     string                `json:"status"`
}
type exportMove struct {
	BookingID BookingID       `json:"bookingId"`
	ActorID   identity.UserID `json:"actorId"`
	OldStart  string          `json:"oldStart"`
	OldEnd    string          `json:"oldEnd"`
	NewStart  string          `json:"newStart"`
	NewEnd    string          `json:"newEnd"`
	MovedAt   string          `json:"movedAt"`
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
	canBookings, err := access("bookings:read")
	if err != nil {
		return nil, 0, err
	}
	if !canBookings {
		if actor.WorkspaceID != workspace {
			return nil, 0, identity.ErrForbidden
		}
		return nil, 0, nil
	}
	canResources, err := access("scheduling_resources:read")
	if err != nil {
		return nil, 0, err
	}
	canEntries, err := access("catalog_entries:read")
	if err != nil {
		return nil, 0, err
	}
	canMembers, err := access("members:read")
	if err != nil {
		return nil, 0, err
	}
	bookings := []exportBooking{}
	rows, err := tx.QueryContext(ctx, `SELECT b.id, b.resource_id, b.entry_id, b.starts_at, b.ends_at, b.status, r.id, e.id FROM scheduling_bookings b LEFT JOIN scheduling_resources r ON r.id = b.resource_id AND r.workspace_id = b.workspace_id LEFT JOIN catalog_entries e ON e.id = b.entry_id AND e.workspace_id = b.workspace_id WHERE b.workspace_id = $1 ORDER BY b.id LIMIT $2`, workspace, limit)
	if err != nil {
		return nil, 0, err
	}
	for rows.Next() {
		var b exportBooking
		var resource, entry sql.NullInt64
		if err := rows.Scan(&b.ID, &b.ResourceID, &b.EntryID, &b.Start, &b.End, &b.Status, &resource, &entry); err != nil {
			rows.Close()
			return nil, 0, err
		}
		if !resource.Valid || !entry.Valid || !canResources || !canEntries {
			rows.Close()
			return nil, 0, identity.ErrForbidden
		}
		bookings = append(bookings, b)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	if err := rows.Close(); err != nil {
		return nil, 0, err
	}
	if len(bookings) >= limit {
		return nil, len(bookings), nil
	}
	moves := []exportMove{}
	rows, err = tx.QueryContext(ctx, `SELECT m.booking_id, m.actor_id, m.old_start, m.old_end, m.new_start, m.new_end, m.moved_at, b.id, r.id, e.id, u.id FROM scheduling_booking_moves m LEFT JOIN scheduling_bookings b ON b.id = m.booking_id AND b.workspace_id = m.workspace_id LEFT JOIN scheduling_resources r ON r.id = b.resource_id AND r.workspace_id = b.workspace_id LEFT JOIN catalog_entries e ON e.id = b.entry_id AND e.workspace_id = b.workspace_id LEFT JOIN users u ON u.id = m.actor_id WHERE m.workspace_id = $1 ORDER BY m.id LIMIT $2`, workspace, limit-len(bookings))
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var m exportMove
		var booking, resource, entry, user sql.NullInt64
		if err := rows.Scan(&m.BookingID, &m.ActorID, &m.OldStart, &m.OldEnd, &m.NewStart, &m.NewEnd, &m.MovedAt, &booking, &resource, &entry, &user); err != nil {
			return nil, 0, err
		}
		if !booking.Valid || !resource.Valid || !entry.Valid || !user.Valid || !canResources || !canEntries || !canMembers {
			return nil, 0, identity.ErrForbidden
		}
		moves = append(moves, m)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return map[string]any{"schedulingBookings": bookings, "schedulingBookingMoves": moves}, len(bookings) + len(moves), nil
}
