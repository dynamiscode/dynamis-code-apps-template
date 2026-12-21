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
)

func (s *Service) denyGroupReservationReminder(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID) error {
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
		EventType: "group_reservation.reminder_denied", ActorUserID: user, AuthMethod: "api_token",
		WorkspaceID: workspace, TargetType: "workspace", Action: "group_reservation.reminder.send",
		Outcome: "denied", Metadata: metadata, CreatedAt: time.Now().UTC(),
	}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return jobs.Failure{Category: "reminder-authorization"}
}

// GroupReservationReminderHandler delivers a pending group-reservation
// reminder through the shared client email dispatch boundary. It rechecks the
// session start, reservation status, current authority, verified address and
// recorded consent before any provider call.
func (s *Service) GroupReservationReminderHandler(sender mail.Sender) jobs.Handler {
	return func(ctx context.Context, job jobs.Job) error {
		var request notifications.GroupReservationReminder
		if err := json.Unmarshal([]byte(job.Payload), &request); err != nil || request.ReservationID <= 0 || request.BookingID <= 0 {
			return jobs.Failure{Category: "invalid-reminder"}
		}
		if s.emailDispatch == nil {
			return jobs.Failure{Category: "email-delivery"}
		}
		var principal identity.Principal
		eventType := "group_reservation.reminder_sent"
		requestKey := fmt.Sprintf("group-reservation-reminder:%d:%d:%s", request.ReservationID, request.BookingID, request.Start.UTC().Format(time.RFC3339Nano))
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
			Template:      clients.EmailDispatchTemplateGroupReservationReminder,
			SourceType:    "group-reservation",
			SourceID:      request.ReservationID,
			SourceVersion: request.Start.UTC().Format(time.RFC3339Nano),
			RequestKey:    requestKey,
			ResolveClientID: func(ctx context.Context, tx *sql.Tx) (clients.ClientID, error) {
				var clientID, bookingID int64
				var start, status string
				err := tx.QueryRowContext(ctx, `SELECT r.client_id, r.booking_id, b.starts_at, b.status FROM scheduling_group_reservations r JOIN scheduling_group_sessions g ON g.booking_id = r.booking_id AND g.workspace_id = r.workspace_id JOIN scheduling_bookings b ON b.id = g.booking_id AND b.workspace_id = g.workspace_id WHERE r.workspace_id = $1 AND r.id = $2 AND r.status = 'confirmed'`, job.WorkspaceID, request.ReservationID).Scan(&clientID, &bookingID, &start, &status)
				if errors.Is(err, sql.ErrNoRows) {
					return 0, nil
				}
				if err != nil {
					return 0, err
				}
				when, err := time.Parse(bookingTimeLayout, start)
				if err != nil {
					return 0, err
				}
				if bookingID != request.BookingID || status != "group" || !when.Equal(request.Start) || (request.ClientID != 0 && clientID != request.ClientID) {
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
				result, err := tx.ExecContext(ctx, `UPDATE scheduling_group_sessions SET version = version WHERE workspace_id = $1 AND booking_id = $2`, job.WorkspaceID, request.BookingID)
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
				result, err = tx.ExecContext(ctx, `UPDATE scheduling_group_reservations SET status = status WHERE workspace_id = $1 AND booking_id = $2 AND id = $3`, job.WorkspaceID, request.BookingID, request.ReservationID)
				if err != nil {
					return clients.EmailDispatchContent{}, err
				}
				if n, err := result.RowsAffected(); err != nil {
					return clients.EmailDispatchContent{}, err
				} else if n == 0 {
					return clients.EmailDispatchContent{}, clients.ErrEmailDispatchSuppressed
				}
				clientAccess, err := s.auth.PlanResourceAccessInTx(ctx, tx, principal, job.WorkspaceID, "clients:read")
				if errors.Is(err, identity.ErrForbidden) {
					return clients.EmailDispatchContent{}, errReminderAuthorization
				}
				if err != nil {
					return clients.EmailDispatchContent{}, err
				}
				var clientID int64
				var creator identity.UserID
				var status, attendance, start, bookingStatus, resourceName, entryName, zone string
				err = tx.QueryRowContext(ctx, `SELECT r.client_id, r.status, r.attendance, b.starts_at, b.status, r2.name, COALESCE(e.name, ''), w.time_zone, COALESCE(c.created_by_user_id, 0) FROM scheduling_group_reservations r JOIN scheduling_group_sessions g ON g.booking_id = r.booking_id AND g.workspace_id = r.workspace_id JOIN scheduling_bookings b ON b.id = g.booking_id AND b.workspace_id = g.workspace_id JOIN scheduling_resources r2 ON r2.id = b.resource_id AND r2.workspace_id = b.workspace_id JOIN workspaces w ON w.id = r.workspace_id LEFT JOIN catalog_entries e ON e.id = b.entry_id AND e.workspace_id = b.workspace_id LEFT JOIN clients c ON c.id = r.client_id AND c.workspace_id = r.workspace_id WHERE r.workspace_id = $1 AND r.id = $2 AND b.id = $3`, job.WorkspaceID, request.ReservationID, request.BookingID).Scan(&clientID, &status, &attendance, &start, &bookingStatus, &resourceName, &entryName, &zone, &creator)
				if errors.Is(err, sql.ErrNoRows) {
					return clients.EmailDispatchContent{}, clients.ErrEmailDispatchSuppressed
				}
				if err != nil {
					return clients.EmailDispatchContent{}, err
				}
				if request.ClientID != 0 && int64(snapshot.Client.ID) != request.ClientID {
					return clients.EmailDispatchContent{}, clients.ErrEmailDispatchSuppressed
				}
				if status != "confirmed" || attendance != "" || bookingStatus != "group" {
					return clients.EmailDispatchContent{}, clients.ErrEmailDispatchSuppressed
				}
				when, err := time.Parse(bookingTimeLayout, start)
				if err != nil {
					return clients.EmailDispatchContent{}, err
				}
				if !when.Equal(request.Start) || !when.After(time.Now()) {
					return clients.EmailDispatchContent{}, clients.ErrEmailDispatchSuppressed
				}
				if !clientAccess.Allows(identity.ResourceAttributes{CreatedBy: creator}) {
					return clients.EmailDispatchContent{}, errReminderAuthorization
				}
				location, err := time.LoadLocation(zone)
				if err != nil {
					return clients.EmailDispatchContent{}, err
				}
				subject := "Session reminder"
				body := "Your session " + entryName + " starts at " + when.In(location).Format(time.RFC3339) + " (" + zone + ") at " + resourceName + "."
				return clients.EmailDispatchContent{Subject: subject, Body: body}, nil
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
				return s.denyGroupReservationReminder(ctx, tx, job.WorkspaceID)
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
				EventType: eventType, ActorUserID: principal.UserID, AuthMethod: principal.AuthMethod,
				WorkspaceID: job.WorkspaceID, TargetType: "group_reservation", TargetKey: request.ReservationID,
				Action: "group_reservation.reminder.send", Outcome: "success",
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
