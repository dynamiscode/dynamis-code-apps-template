package catalogclients

import (
	"context"
	"database/sql"
	"errors"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/notifications"
)

// ReminderStatus contains workspace-level status without credential or booking details.
type ReminderStatus struct {
	Configured       bool
	Enabled          bool
	FailedDeliveries bool
}

func (s *Service) ReminderStatus(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) (ReminderStatus, error) {
	var status ReminderStatus
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return status, err
	}
	defer tx.Rollback()
	if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspace, identity.WorkspaceUpdate); err != nil {
		return status, err
	}
	principal, err := s.reminderPrincipal(ctx, tx, workspace)
	status.Configured = !errors.Is(err, sql.ErrNoRows)
	if err != nil && !errors.Is(err, sql.ErrNoRows) && !errors.Is(err, identity.ErrForbidden) && !errors.Is(err, identity.ErrInvalidToken) {
		return status, err
	}
	status.Enabled = err == nil
	permissions := []identity.Permission{"bookings:read", "engagements:read", "clients:read"}
	if status.Enabled {
		for _, permission := range permissions {
			_, err := s.auth.PlanResourceAccessInTx(ctx, tx, principal, workspace, permission)
			if errors.Is(err, identity.ErrForbidden) {
				status.Enabled = false
				break
			}
			if err != nil {
				return status, err
			}
		}
	}
	// A workspace-wide failure indicator must not disclose hidden bookings.
	for _, permission := range permissions {
		plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspace, permission)
		if errors.Is(err, identity.ErrForbidden) {
			return status, tx.Commit()
		}
		if err != nil {
			return status, err
		}
		if !plan.Allows(identity.ResourceAttributes{}) {
			return status, tx.Commit()
		}
	}
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM background_jobs WHERE workspace_id = $1 AND kind IN ($2, $3) AND status = 'failed')`, workspace, notifications.BookingReminderKind, notifications.GroupReservationReminderKind).Scan(&status.FailedDeliveries)
	if err != nil {
		return status, err
	}
	return status, tx.Commit()
}
