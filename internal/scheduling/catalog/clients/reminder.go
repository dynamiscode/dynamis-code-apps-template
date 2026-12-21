package catalogclients

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/jobs"
	"example.com/dynamis-code/apps-template/internal/notifications"
	"example.com/dynamis-code/apps-template/internal/platform/mail"

	bookingcatalog "example.com/dynamis-code/apps-template/internal/scheduling/catalog"
)

type BookingID = bookingcatalog.BookingID
type BookingStatus = bookingcatalog.BookingStatus

// SetReminderAuthority designates the caller's API token for reminder delivery.
// Passing a zero token removes the designation.
func (s *Service) SetReminderAuthority(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, user identity.UserID, token identity.APITokenID) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspace, identity.WorkspaceUpdate); err != nil {
		return err
	}
	if token == 0 {
		if _, err := tx.ExecContext(ctx, `DELETE FROM workspace_reminder_authority WHERE workspace_id = $1`, workspace); err != nil {
			return err
		}
		return tx.Commit()
	}
	for _, feature := range []string{"catalog", "clients"} {
		if err := s.requireFeatureInTx(ctx, tx, workspace, feature); err != nil {
			return err
		}
	}
	if user != actor.UserID {
		return identity.ErrForbidden
	}
	principal, err := s.auth.BackgroundPrincipalInTx(ctx, tx, workspace, user, token)
	if err != nil {
		return err
	}
	for _, permission := range []identity.Permission{"bookings:read", "engagements:read", "clients:read"} {
		if _, err := s.auth.PlanResourceAccessInTx(ctx, tx, principal, workspace, permission); err != nil {
			return err
		}
	}
	scopes, err := s.auth.BackgroundTokenScopesInTx(ctx, tx, workspace, user, token)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO workspace_reminder_authority (workspace_id, user_id, token_id, scopes) VALUES ($1, $2, $3, $4)
		ON CONFLICT (workspace_id) DO UPDATE SET user_id = excluded.user_id, token_id = excluded.token_id, scopes = excluded.scopes`, workspace, user, token, scopes)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) reminderPrincipal(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID) (identity.Principal, error) {
	var user identity.UserID
	var token identity.APITokenID
	var scopes string
	if err := tx.QueryRowContext(ctx, `SELECT user_id, token_id, scopes FROM workspace_reminder_authority WHERE workspace_id = $1`, workspace).Scan(&user, &token, &scopes); err != nil {
		return identity.Principal{}, err
	}
	return s.auth.BackgroundPrincipalWithCeilingInTx(ctx, tx, workspace, user, token, scopes)
}

func (s *Service) denyReminder(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID) error {
	var user identity.UserID
	var token identity.APITokenID
	err := tx.QueryRowContext(ctx, `SELECT user_id, token_id FROM workspace_reminder_authority WHERE workspace_id = $1`, workspace).Scan(&user, &token)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	metadata := "{}"
	if err == nil {
		metadata = fmt.Sprintf(`{"tokenId":%d}`, token)
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
		EventType: "booking.reminder_denied", ActorUserID: user, AuthMethod: "api_token",
		WorkspaceID: workspace, TargetType: "workspace", Action: "booking.reminder.send",
		Outcome: "denied", Metadata: metadata, CreatedAt: time.Now().UTC(),
	}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return jobs.Failure{Category: "reminder-authorization"}
}

// ReconcileReminders backfills booking identifiers and times without reading recipients.
func (s *Service) ReconcileReminders(ctx context.Context) error {
	var after BookingID
	for {
		rows, err := s.db.QueryContext(ctx, `SELECT id, workspace_id FROM scheduling_bookings WHERE id > $1 AND status = 'booked' AND starts_at > $2 ORDER BY id LIMIT 100`, after, time.Now().UTC().Format(bookingTimeLayout))
		if err != nil {
			return err
		}
		type candidate struct {
			id        BookingID
			workspace identity.WorkspaceID
		}
		var batch []candidate
		for rows.Next() {
			var c candidate
			if err := rows.Scan(&c.id, &c.workspace); err != nil {
				rows.Close()
				return err
			}
			batch = append(batch, c)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		if err := rows.Close(); err != nil {
			return err
		}
		if len(batch) == 0 {
			return s.reconcileGroupReservationReminders(ctx)
		}
		for _, c := range batch {
			tx, err := s.db.BeginTx(ctx, nil)
			if err != nil {
				return err
			}
			for _, feature := range []string{"catalog", "clients"} {
				err = s.requireFeatureInTx(ctx, tx, c.workspace, feature)
				if err != nil {
					break
				}
			}
			if err != nil {
				tx.Rollback()
				if errors.Is(err, identity.ErrForbidden) {
					after = c.id
					continue
				}
				return err
			}
			result, err := tx.ExecContext(ctx, `UPDATE scheduling_bookings SET status = status WHERE workspace_id = $1 AND id = $2`, c.workspace, c.id)
			if err != nil {
				tx.Rollback()
				return err
			}
			n, err := result.RowsAffected()
			if err != nil {
				tx.Rollback()
				return err
			}
			if n != 0 {
				if err := refreshReminder(ctx, tx, c.workspace, c.id, false); err != nil {
					tx.Rollback()
					return err
				}
			}
			if err := tx.Commit(); err != nil {
				return err
			}
			after = c.id
		}
	}
}

func (s *Service) refreshGroupReservationReminder(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, reservation int64, force bool) error {
	if err := s.refreshFollowUpReservationTx(ctx, tx, workspace, reservation); err != nil {
		return err
	}
	var bookingID, clientID int64
	var status, attendance string
	err := tx.QueryRowContext(ctx, `SELECT booking_id, client_id, status, attendance FROM scheduling_group_reservations WHERE workspace_id = $1 AND id = $2`, workspace, reservation).Scan(&bookingID, &clientID, &status, &attendance)
	if errors.Is(err, sql.ErrNoRows) {
		return notifications.CancelGroupReservationReminderTx(ctx, tx, workspace, reservation)
	}
	if err != nil {
		return err
	}
	if status != "confirmed" || attendance != "" {
		return notifications.CancelGroupReservationReminderTx(ctx, tx, workspace, reservation)
	}
	var start, bookingStatus string
	err = tx.QueryRowContext(ctx, `SELECT b.starts_at, b.status FROM scheduling_group_sessions g JOIN scheduling_bookings b ON b.id = g.booking_id AND b.workspace_id = g.workspace_id WHERE g.workspace_id = $1 AND g.booking_id = $2`, workspace, bookingID).Scan(&start, &bookingStatus)
	if errors.Is(err, sql.ErrNoRows) {
		return notifications.CancelGroupReservationReminderTx(ctx, tx, workspace, reservation)
	}
	if err != nil {
		return err
	}
	when, err := time.Parse(bookingTimeLayout, start)
	if err != nil {
		return err
	}
	if bookingStatus != "group" || !when.After(time.Now()) {
		return notifications.CancelGroupReservationReminderTx(ctx, tx, workspace, reservation)
	}
	return notifications.RequestGroupReservationReminderTx(ctx, tx, workspace, reservation, bookingID, clientID, when, force)
}

func (s *Service) reconcileGroupReservationReminders(ctx context.Context) error {
	var after int64
	for {
		rows, err := s.db.QueryContext(ctx, `SELECT r.id, r.workspace_id FROM scheduling_group_reservations r JOIN scheduling_group_sessions g ON g.booking_id = r.booking_id AND g.workspace_id = r.workspace_id JOIN scheduling_bookings b ON b.id = g.booking_id AND b.workspace_id = g.workspace_id WHERE r.id > $1 AND r.status = 'confirmed' AND r.attendance = '' AND b.status = 'group' AND b.starts_at > $2 ORDER BY r.id LIMIT 100`, after, time.Now().UTC().Format(bookingTimeLayout))
		if err != nil {
			return err
		}
		type candidate struct {
			id        int64
			workspace identity.WorkspaceID
		}
		var batch []candidate
		for rows.Next() {
			var c candidate
			if err := rows.Scan(&c.id, &c.workspace); err != nil {
				rows.Close()
				return err
			}
			batch = append(batch, c)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		if err := rows.Close(); err != nil {
			return err
		}
		if len(batch) == 0 {
			return nil
		}
		for _, c := range batch {
			tx, err := s.db.BeginTx(ctx, nil)
			if err != nil {
				return err
			}
			for _, feature := range []string{"catalog", "clients"} {
				err = s.requireFeatureInTx(ctx, tx, c.workspace, feature)
				if err != nil {
					break
				}
			}
			if err != nil {
				tx.Rollback()
				if errors.Is(err, identity.ErrForbidden) {
					after = c.id
					continue
				}
				return err
			}
			if err := s.refreshGroupReservationReminder(ctx, tx, c.workspace, c.id, false); err != nil {
				tx.Rollback()
				return err
			}
			if err := tx.Commit(); err != nil {
				return err
			}
			after = c.id
		}
	}
}

func refreshReminder(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, booking BookingID, force bool) error {
	var start, status string
	var engagement int64
	err := tx.QueryRowContext(ctx, `SELECT starts_at, status, COALESCE(engagement_id, 0) FROM scheduling_bookings WHERE workspace_id = $1 AND id = $2`, workspace, booking).Scan(&start, &status, &engagement)
	if err != nil {
		return err
	}
	when, err := time.Parse(bookingTimeLayout, start)
	if err != nil {
		return err
	}
	if status != string(BookingBooked) || engagement == 0 || !when.After(time.Now()) {
		return notifications.CancelBookingReminderTx(ctx, tx, workspace, int64(booking))
	}
	return notifications.RequestBookingReminderTx(ctx, tx, workspace, int64(booking), engagement, when, force)
}

// RefreshClientRemindersTx updates upcoming reminders with the client's email change.
func (s *Service) RefreshClientRemindersTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, client clients.ClientID) error {
	if err := s.requireFeatureInTx(ctx, tx, workspace, "catalog"); err != nil {
		if errors.Is(err, identity.ErrForbidden) {
			return nil
		}
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT b.id FROM scheduling_bookings b JOIN engagements e ON e.id = b.engagement_id AND e.workspace_id = b.workspace_id WHERE b.workspace_id = $1 AND e.client_id = $2 AND b.status = 'booked' AND b.starts_at > $3 ORDER BY b.id`, workspace, client, time.Now().UTC().Format(bookingTimeLayout))
	if err != nil {
		return err
	}
	var bookings []BookingID
	for rows.Next() {
		var id BookingID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		bookings = append(bookings, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, booking := range bookings {
		if _, err := tx.ExecContext(ctx, `UPDATE scheduling_bookings SET status = status WHERE workspace_id = $1 AND id = $2`, workspace, booking); err != nil {
			return err
		}
		if err := refreshReminder(ctx, tx, workspace, booking, true); err != nil {
			return err
		}
	}
	rows, err = tx.QueryContext(ctx, `SELECT r.id, r.booking_id FROM scheduling_group_reservations r JOIN scheduling_group_sessions g ON g.booking_id = r.booking_id AND g.workspace_id = r.workspace_id JOIN scheduling_bookings b ON b.id = g.booking_id AND b.workspace_id = g.workspace_id WHERE r.workspace_id = $1 AND r.client_id = $2 AND r.status = 'confirmed' AND r.attendance = '' AND b.status = 'group' AND b.starts_at > $3 ORDER BY r.id`, workspace, client, time.Now().UTC().Format(bookingTimeLayout))
	if err != nil {
		return err
	}
	type groupReminder struct {
		id      int64
		booking int64
	}
	var groupReminders []groupReminder
	for rows.Next() {
		var item groupReminder
		if err := rows.Scan(&item.id, &item.booking); err != nil {
			rows.Close()
			return err
		}
		groupReminders = append(groupReminders, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, item := range groupReminders {
		if _, err := tx.ExecContext(ctx, `UPDATE scheduling_group_sessions SET version = version WHERE workspace_id = $1 AND booking_id = $2`, workspace, item.booking); err != nil {
			return err
		}
		if err := s.refreshGroupReservationReminder(ctx, tx, workspace, item.id, true); err != nil {
			return err
		}
	}
	return nil
}

var errReminderAuthorization = errors.New("reminder authorization unavailable")

// ReminderHandler validates the booking and current authority again through
// the shared client email dispatch boundary before any provider call. The
// sender argument is retained for wiring compatibility; delivery resolves only
// the workspace Resend configuration configured on the dispatch service.
func (s *Service) ReminderHandler(sender mail.Sender) jobs.Handler {
	return func(ctx context.Context, job jobs.Job) error {
		var request notifications.BookingReminder
		if err := json.Unmarshal([]byte(job.Payload), &request); err != nil || request.BookingID <= 0 {
			return jobs.Failure{Category: "invalid-reminder"}
		}
		if s.emailDispatch == nil {
			return jobs.Failure{Category: "email-delivery"}
		}
		var principal identity.Principal
		requestKey := fmt.Sprintf("booking-reminder:%d:%d:%s", request.BookingID, request.EngagementID, request.Start.UTC().Format(time.RFC3339Nano))
		var delivery clients.EmailVerificationDelivery
		if resolver, ok := sender.(interface {
			SecuritySenderFor(context.Context, identity.WorkspaceID) (mail.Sender, error)
		}); ok {
			delivery = resolver
		}
		dispatchRequest := clients.EmailDispatchRequest{
			WorkspaceID:   job.WorkspaceID,
			Sender:        delivery,
			Purpose:       clients.EmailDispatchPurposeOperational,
			Template:      clients.EmailDispatchTemplateBookingReminder,
			SourceType:    "booking",
			SourceID:      int64(request.BookingID),
			SourceVersion: request.Start.UTC().Format(time.RFC3339Nano),
			RequestKey:    requestKey,
			ResolveClientID: func(ctx context.Context, tx *sql.Tx) (clients.ClientID, error) {
				var clientID int64
				var engagementID int64
				err := tx.QueryRowContext(ctx, `SELECT e.id, e.client_id FROM scheduling_bookings b JOIN engagements e ON e.id = b.engagement_id AND e.workspace_id = b.workspace_id WHERE b.workspace_id = $1 AND b.id = $2`, job.WorkspaceID, request.BookingID).Scan(&engagementID, &clientID)
				if errors.Is(err, sql.ErrNoRows) {
					return 0, nil
				}
				if err != nil {
					return 0, err
				}
				if engagementID == 0 || engagementID != request.EngagementID || clientID == 0 {
					return 0, nil
				}
				return clients.ClientID(clientID), nil
			},
			Admit: func(ctx context.Context, tx *sql.Tx, snapshot clients.EmailDispatchSnapshot) (clients.EmailDispatchContent, error) {
				for _, feature := range []string{"catalog", "clients"} {
					if err := s.requireFeatureInTx(ctx, tx, job.WorkspaceID, feature); err != nil {
						if errors.Is(err, identity.ErrForbidden) {
							return clients.EmailDispatchContent{}, errReminderAuthorization
						}
						return clients.EmailDispatchContent{}, err
					}
				}
				var err error
				principal, err = s.reminderPrincipal(ctx, tx, job.WorkspaceID)
				if errors.Is(err, sql.ErrNoRows) || errors.Is(err, identity.ErrForbidden) || errors.Is(err, identity.ErrInvalidToken) {
					return clients.EmailDispatchContent{}, errReminderAuthorization
				}
				if err != nil {
					return clients.EmailDispatchContent{}, err
				}
				bookingAccess, err := s.auth.PlanResourceAccessInTx(ctx, tx, principal, job.WorkspaceID, "bookings:read")
				if errors.Is(err, identity.ErrForbidden) {
					return clients.EmailDispatchContent{}, errReminderAuthorization
				}
				if err != nil {
					return clients.EmailDispatchContent{}, err
				}
				if !bookingAccess.Allows(identity.ResourceAttributes{}) {
					return clients.EmailDispatchContent{}, errReminderAuthorization
				}
				result, err := tx.ExecContext(ctx, `UPDATE scheduling_bookings SET status = status WHERE workspace_id = $1 AND id = $2`, job.WorkspaceID, request.BookingID)
				if err != nil {
					return clients.EmailDispatchContent{}, err
				}
				if n, err := result.RowsAffected(); err != nil {
					return clients.EmailDispatchContent{}, err
				} else if n == 0 {
					return clients.EmailDispatchContent{}, clients.ErrEmailDispatchSuppressed
				}
				result, err = tx.ExecContext(ctx, `UPDATE background_jobs SET status = status WHERE id = $1 AND status = 'running' AND lease_token = $2`, job.ID, job.LeaseToken)
				if err != nil {
					return clients.EmailDispatchContent{}, err
				}
				if n, err := result.RowsAffected(); err != nil {
					return clients.EmailDispatchContent{}, err
				} else if n == 0 {
					return clients.EmailDispatchContent{}, clients.ErrEmailDispatchLeaseLost
				}
				engagementAccess, err := s.auth.PlanResourceAccessInTx(ctx, tx, principal, job.WorkspaceID, "engagements:read")
				if errors.Is(err, identity.ErrForbidden) {
					return clients.EmailDispatchContent{}, errReminderAuthorization
				}
				if err != nil {
					return clients.EmailDispatchContent{}, err
				}
				clientAccess, err := s.auth.PlanResourceAccessInTx(ctx, tx, principal, job.WorkspaceID, "clients:read")
				if errors.Is(err, identity.ErrForbidden) {
					return clients.EmailDispatchContent{}, errReminderAuthorization
				}
				if err != nil {
					return clients.EmailDispatchContent{}, err
				}
				var start, status, zone string
				var engagementID, clientID int64
				var assignee, creator identity.UserID
				err = tx.QueryRowContext(ctx, `SELECT b.starts_at, b.status, w.time_zone, COALESCE(e.id, 0), COALESCE(e.assignee_id, 0), COALESCE(c.id, 0), COALESCE(c.created_by_user_id, 0) FROM scheduling_bookings b JOIN workspaces w ON w.id = b.workspace_id LEFT JOIN engagements e ON e.id = b.engagement_id AND e.workspace_id = b.workspace_id LEFT JOIN clients c ON c.id = e.client_id AND c.workspace_id = b.workspace_id WHERE b.workspace_id = $1 AND b.id = $2`, job.WorkspaceID, request.BookingID).Scan(&start, &status, &zone, &engagementID, &assignee, &clientID, &creator)
				if errors.Is(err, sql.ErrNoRows) {
					return clients.EmailDispatchContent{}, clients.ErrEmailDispatchSuppressed
				}
				if err != nil {
					return clients.EmailDispatchContent{}, err
				}
				if engagementID == 0 || engagementID != request.EngagementID || clientID == 0 {
					return clients.EmailDispatchContent{}, clients.ErrEmailDispatchSuppressed
				}
				if !engagementAccess.Allows(identity.ResourceAttributes{AssignedTo: assignee}) ||
					!clientAccess.Allows(identity.ResourceAttributes{CreatedBy: creator}) {
					return clients.EmailDispatchContent{}, errReminderAuthorization
				}
				when, err := time.Parse(bookingTimeLayout, start)
				if err != nil {
					return clients.EmailDispatchContent{}, err
				}
				if status != string(BookingBooked) || !when.Equal(request.Start) || !when.After(time.Now()) {
					return clients.EmailDispatchContent{}, clients.ErrEmailDispatchSuppressed
				}
				location, err := time.LoadLocation(zone)
				if err != nil {
					return clients.EmailDispatchContent{}, err
				}
				body := "Your booking starts at " + when.In(location).Format(time.RFC3339) + " (" + zone + ")."
				return clients.EmailDispatchContent{Subject: "Booking reminder", Body: body}, nil
			},
		}
		dispatch, err := s.emailDispatch.DeliverClientEmail(ctx, dispatchRequest)
		if err != nil {
			if errors.Is(err, clients.ErrEmailDispatchLeaseLost) || errors.Is(err, clients.ErrEmailDispatchSuppressed) {
				return nil
			}
			if errors.Is(err, errReminderAuthorization) || errors.Is(err, identity.ErrForbidden) {
				tx, txErr := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
				if txErr != nil {
					return txErr
				}
				defer tx.Rollback()
				return s.denyReminder(ctx, tx, job.WorkspaceID)
			}
			if errors.Is(err, clients.ErrEmailDispatchDelivery) {
				return jobs.Failure{Category: "email-delivery"}
			}
			return err
		}
		if dispatch.Status != clients.EmailDispatchStatusAccepted && dispatch.Status != clients.EmailDispatchStatusDelivered {
			if dispatch.Status == clients.EmailDispatchStatusSuppressed || dispatch.Status == clients.EmailDispatchStatusCanceled {
				tx, txErr := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
				if txErr != nil {
					return txErr
				}
				defer tx.Rollback()
				suppressed := request
				suppressed.Suppressed = true
				encoded, encodeErr := json.Marshal(suppressed)
				if encodeErr != nil {
					return encodeErr
				}
				outcome := jobs.EvaluateJobOutcome(job.AttemptCount, jobs.MaxAttempts, nil, time.Now().UTC())
				if _, err := tx.ExecContext(ctx, `UPDATE background_jobs SET status = $1, completed_at = $2, lease_token = NULL, leased_until = NULL, last_error = NULL, payload = $5 WHERE id = $3 AND status = 'running' AND lease_token = $4`, string(outcome.Status), time.Now().UTC().Format(time.RFC3339Nano), job.ID, job.LeaseToken, string(encoded)); err != nil {
					return err
				}
				return tx.Commit()
			}
			return nil
		}
		tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
		if err != nil {
			return err
		}
		defer tx.Rollback()
		result, err := tx.ExecContext(ctx, `UPDATE background_jobs SET status = status WHERE id = $1 AND status = 'running' AND lease_token = $2`, job.ID, job.LeaseToken)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n == 0 {
			return err
		}
		if principal.UserID != 0 {
			if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
				EventType: "booking.reminder_sent", ActorUserID: principal.UserID, AuthMethod: principal.AuthMethod,
				WorkspaceID: job.WorkspaceID, TargetType: "booking", TargetKey: request.BookingID,
				Action: "booking.reminder.send", Outcome: "success",
				Metadata: fmt.Sprintf(`{"tokenId":%d}`, principal.TokenKey), CreatedAt: time.Now().UTC(),
			}); err != nil {
				return err
			}
		}
		outcome := jobs.EvaluateJobOutcome(job.AttemptCount, jobs.MaxAttempts, nil, time.Now().UTC())
		if _, err := tx.ExecContext(ctx, `UPDATE background_jobs SET status = $1, completed_at = $2, lease_token = NULL, leased_until = NULL, last_error = NULL, payload = $5 WHERE id = $3 AND lease_token = $4`, string(outcome.Status), time.Now().UTC().Format(time.RFC3339Nano), job.ID, job.LeaseToken, job.Payload); err != nil {
			return err
		}
		return tx.Commit()
	}
}
