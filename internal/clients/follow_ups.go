package clients

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

const (
	EmailDispatchTemplateComplimentaryFollowUp = "complimentary-follow-up"

	FollowUpEventComplimentaryAttendance = "complimentary-attendance"
	FollowUpPurposePromotional           = EmailDispatchPurposePromotional
	FollowUpChannelEmail                 = "email"
	FollowUpTemplateComplimentary        = "complimentary-follow-up"

	followUpSourceType           = "client_follow_up"
	followUpRequestPrefix        = "client-followup:"
	maxFollowUpSubjectRunes      = 200
	maxFollowUpBodyRunes         = 2000
	maxFollowUpSettingsTextRunes = 2000
	followUpContextPageLimit     = 50
	followUpStatusPending        = "pending"
	followUpStatusCanceled       = "canceled"
	followUpStatusSuppressed     = "suppressed"
)

var (
	ErrFollowUpBlocked           = errors.New("client follow-up blocked")
	ErrFollowUpNotCancelable     = errors.New("client follow-up cannot be canceled")
	ErrFollowUpSettingsConflict  = errors.New("client follow-up settings changed")
	ErrFollowUpSettingsInvalid   = errors.New("client follow-up settings are invalid")
	ErrFollowUpUnavailable       = errors.New("client follow-up dispatch is unavailable")
	errFollowUpDuplicateSchedule = errors.New("client follow-up already exists")
)

type FollowUpBlockedError struct{ Reason string }

func (e *FollowUpBlockedError) Error() string { return "client follow-up blocked: " + e.Reason }
func (e *FollowUpBlockedError) Unwrap() error { return ErrFollowUpBlocked }

type FollowUpSettings struct {
	Configured bool             `json:"configured"`
	Enabled    bool             `json:"enabled"`
	Template   string           `json:"template"`
	Revision   int64            `json:"revision"`
	Subject    string           `json:"subject"`
	Body       string           `json:"body"`
	UpdatedAt  *time.Time       `json:"updatedAt"`
	UpdatedBy  *identity.UserID `json:"updatedBy,omitempty"`
}

type FollowUpSettingsView struct {
	WorkspaceID  int64            `json:"workspaceId"`
	Settings     FollowUpSettings `json:"settings"`
	CanConfigure bool             `json:"canConfigure"`
}

type FollowUpSettingsInput struct {
	Enabled          bool
	Subject          string
	Body             string
	ExpectedRevision int64
}

type FollowUpClient struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
	Email       string `json:"email"`
	Archived    bool   `json:"archived"`
}

type FollowUp struct {
	ID                string     `json:"id"`
	ClientID          string     `json:"clientId"`
	EventType         string     `json:"eventType"`
	EventID           string     `json:"eventId"`
	BookingID         string     `json:"bookingId"`
	EventLabel        string     `json:"eventLabel"`
	Purpose           string     `json:"purpose"`
	Channel           string     `json:"channel"`
	Template          string     `json:"template"`
	TemplateRevision  int64      `json:"templateRevision"`
	RecipientAddress  string     `json:"recipientAddress"`
	Subject           string     `json:"subject"`
	Body              string     `json:"body"`
	ScheduledAt       time.Time  `json:"scheduledAt"`
	Status            string     `json:"status"`
	Reason            string     `json:"reason"`
	AttemptCount      int        `json:"attemptCount"`
	ProviderMessageID string     `json:"providerMessageId"`
	CreatedAt         time.Time  `json:"createdAt"`
	UpdatedAt         time.Time  `json:"updatedAt"`
	FirstAttemptAt    *time.Time `json:"firstAttemptAt"`
	LastAttemptAt     *time.Time `json:"lastAttemptAt"`
	CompletedAt       *time.Time `json:"completedAt"`
	CanceledAt        *time.Time `json:"canceledAt"`
	CanCancel         bool       `json:"canCancel"`
}

type FollowUpEvent struct {
	EventType            string
	EventID              int64
	EventVersion         string
	BookingID            int64
	EventLabel           string
	StartsAt             string
	TimeZone             string
	AttendanceRecordedAt time.Time
	ScheduledAt          time.Time
}

type FollowUpEventView struct {
	EventType                string    `json:"eventType"`
	EventID                  string    `json:"eventId"`
	BookingID                string    `json:"bookingId"`
	EventLabel               string    `json:"eventLabel"`
	StartsAt                 string    `json:"startsAt"`
	TimeZone                 string    `json:"timeZone"`
	AttendanceRecordedAt     time.Time `json:"attendanceRecordedAt"`
	ScheduledAt              time.Time `json:"scheduledAt"`
	PreviewSubject           string    `json:"previewSubject"`
	PreviewBody              string    `json:"previewBody"`
	CanSchedule              bool      `json:"canSchedule"`
	Reason                   string    `json:"reason"`
	ExistingFollowUpID       string    `json:"existingFollowUpId,omitempty"`
	ExistingFollowUpStatus   string    `json:"existingFollowUpStatus,omitempty"`
	ExistingRecipientAddress string    `json:"existingRecipientAddress,omitempty"`
}

type FollowUpContext struct {
	Client             FollowUpClient           `json:"client"`
	Settings           FollowUpSettings         `json:"settings"`
	Channel            string                   `json:"channel"`
	Purpose            string                   `json:"purpose"`
	Template           string                   `json:"template"`
	Verified           bool                     `json:"verified"`
	VerificationMethod string                   `json:"verificationMethod"`
	VerifiedAt         *time.Time               `json:"verifiedAt"`
	Consent            *CommunicationPreference `json:"consent"`
	Eligible           bool                     `json:"eligible"`
	EligibilityReason  string                   `json:"eligibilityReason"`
	CanSchedule        bool                     `json:"canSchedule"`
	CanCancel          bool                     `json:"canCancel"`
	CanConfigure       bool                     `json:"canConfigure"`
	FollowUps          []FollowUp               `json:"followUps"`
	Events             []FollowUpEventView      `json:"events"`
}

type FollowUpSource struct {
	EventVersion string
	BookingID    int64
	EventLabel   string
	ScheduledAt  time.Time
}

type FollowUpScheduleInput struct {
	EventType string
	EventID   int64
	Purpose   string
	Channel   string
	Template  string
	Confirmed bool
	Admit     func(context.Context, *sql.Tx) (FollowUpSource, error)
}

// FollowUpSourceChecker rechecks the authoritative scheduling event source at
// dispatch time inside the serialized dispatch transaction.
type FollowUpSourceChecker func(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, eventType string, eventID int64, eventVersion string) error

type FollowUpEventLoader func(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, clientID ClientID) ([]FollowUpEvent, error)

type followUpRecord struct {
	FollowUp
	idInt             int64
	clientIDInt       ClientID
	eventIDInt        int64
	eventBookingInt   int64
	eventVersion      string
	suppressionReason string
	dispatchID        sql.NullInt64
	requestKey        string
	dispatchStatus    string
	dispatchLastError string
}

const followUpColumns = `f.id, f.client_id, f.event_type, f.event_id, f.event_booking_id, f.event_label, f.event_version,
	f.purpose, f.channel, f.template, f.template_revision, f.recipient_address, f.subject, f.body,
	f.scheduled_at, f.status, f.suppression_reason, f.dispatch_id, f.request_key,
	f.created_at, f.updated_at, f.canceled_at,
	COALESCE(d.status, ''), COALESCE(d.attempt_count, 0), COALESCE(d.last_error, ''),
	COALESCE(d.provider_message_id, ''), d.first_attempt_at, d.last_attempt_at, d.completed_at`

const followUpFrom = ` FROM client_follow_ups f LEFT JOIN client_email_dispatches d ON d.id = f.dispatch_id AND d.workspace_id = f.workspace_id`

func (s *Service) SetFollowUpSourceChecker(checker FollowUpSourceChecker) {
	s.followUpSourceChecker = checker
}

func followUpRequestKey(workspaceID identity.WorkspaceID, eventType string, eventID int64, purpose, channel string) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%d\x00%s\x00%d\x00%s\x00%s", workspaceID, eventType, eventID, purpose, channel)))
	return followUpRequestPrefix + hex.EncodeToString(sum[:16])
}

func validFollowUpTemplateText(subject, body string) bool {
	if !utf8.ValidString(subject) || !utf8.ValidString(body) {
		return false
	}
	if strings.TrimSpace(subject) == "" || strings.ContainsAny(subject, "\r\n") || utf8.RuneCountInString(subject) > maxFollowUpSubjectRunes {
		return false
	}
	if strings.TrimSpace(body) == "" || utf8.RuneCountInString(body) > maxFollowUpBodyRunes {
		return false
	}
	return true
}

func renderFollowUpContent(subject, body, clientName, workspaceName, sessionName string) (string, string, error) {
	replace := func(value string) string {
		value = strings.ReplaceAll(value, "{client_name}", clientName)
		value = strings.ReplaceAll(value, "{workspace_name}", workspaceName)
		value = strings.ReplaceAll(value, "{session_name}", sessionName)
		return value
	}
	renderedSubject, renderedBody := replace(subject), replace(body)
	if !validFollowUpTemplateText(renderedSubject, renderedBody) {
		return "", "", ErrFollowUpSettingsInvalid
	}
	return renderedSubject, renderedBody, nil
}

func (s *Service) canConfigureFollowUps(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspaceID identity.WorkspaceID) (bool, error) {
	if actor.WorkspaceID != workspaceID || actor.UserID == 0 {
		return false, identity.ErrForbidden
	}
	current, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspaceID, "workspace:update")
	if err != nil {
		return false, err
	}
	return current.Role == identity.Owner || current.Role == identity.Admin, nil
}

func (s *Service) loadFollowUpSettingsTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID) (FollowUpSettings, error) {
	settings := FollowUpSettings{Template: FollowUpTemplateComplimentary}
	var subject, body, created, updated string
	var enabled bool
	var revision int64
	var updatedBy sql.NullInt64
	err := s.queryRow(ctx, tx, `SELECT enabled, template_subject, template_body, revision, updated_by_user_id, created_at, updated_at FROM client_followup_settings WHERE workspace_id = ?`, workspaceID).Scan(&enabled, &subject, &body, &revision, &updatedBy, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return settings, nil
	}
	if err != nil {
		return FollowUpSettings{}, err
	}
	at, err := parseTime(updated)
	if err != nil {
		return FollowUpSettings{}, err
	}
	settings.Configured = true
	settings.Enabled = enabled
	settings.Subject = subject
	settings.Body = body
	settings.Revision = revision
	settings.UpdatedAt = &at
	if updatedBy.Valid {
		user := identity.UserID(updatedBy.Int64)
		settings.UpdatedBy = &user
	}
	return settings, nil
}

// FollowUpSettings returns the workspace-approved follow-up template and
// enablement state. Only current workspace owners and administrators may read
// or change it.
func (s *Service) FollowUpSettings(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) (FollowUpSettingsView, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return FollowUpSettingsView{}, err
	}
	defer tx.Rollback()
	allowed, err := s.canConfigureFollowUps(ctx, tx, actor, workspaceID)
	if err != nil {
		return FollowUpSettingsView{}, err
	}
	if !allowed {
		return FollowUpSettingsView{}, identity.ErrForbidden
	}
	settings, err := s.loadFollowUpSettingsTx(ctx, tx, workspaceID)
	if err != nil {
		return FollowUpSettingsView{}, err
	}
	if err := tx.Commit(); err != nil {
		return FollowUpSettingsView{}, err
	}
	return FollowUpSettingsView{WorkspaceID: int64(workspaceID), Settings: settings, CanConfigure: true}, nil
}

func (s *Service) SaveFollowUpSettings(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input FollowUpSettingsInput, audit identity.AuditContext) (FollowUpSettingsView, error) {
	input.Subject = strings.TrimSpace(input.Subject)
	input.Body = strings.TrimSpace(input.Body)
	if input.ExpectedRevision < 0 || (input.Enabled && (input.Subject == "" || input.Body == "")) ||
		!utf8.ValidString(input.Subject) || !utf8.ValidString(input.Body) ||
		utf8.RuneCountInString(input.Subject) > maxFollowUpSubjectRunes || strings.ContainsAny(input.Subject, "\r\n") ||
		utf8.RuneCountInString(input.Body) > maxFollowUpBodyRunes {
		return FollowUpSettingsView{}, ErrFollowUpSettingsInvalid
	}
	if input.Subject != "" && !validFollowUpTemplateText(input.Subject, input.Body) {
		return FollowUpSettingsView{}, ErrFollowUpSettingsInvalid
	}
	if input.Subject == "" && input.Body != "" {
		return FollowUpSettingsView{}, ErrFollowUpSettingsInvalid
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return FollowUpSettingsView{}, err
	}
	defer tx.Rollback()
	if err := s.admitMutation(ctx, tx, workspaceID); err != nil {
		return FollowUpSettingsView{}, err
	}
	allowed, err := s.canConfigureFollowUps(ctx, tx, actor, workspaceID)
	if err != nil {
		return FollowUpSettingsView{}, err
	}
	if !allowed {
		return FollowUpSettingsView{}, identity.ErrForbidden
	}
	existing, err := s.loadFollowUpSettingsTx(ctx, tx, workspaceID)
	if err != nil {
		return FollowUpSettingsView{}, err
	}
	effectiveRevision := int64(0)
	if existing.Configured {
		effectiveRevision = existing.Revision
	}
	if input.ExpectedRevision != effectiveRevision {
		return FollowUpSettingsView{}, ErrFollowUpSettingsConflict
	}
	now := s.now().UTC()
	if existing.Configured && existing.Enabled == input.Enabled && existing.Subject == input.Subject && existing.Body == input.Body {
		if err := tx.Commit(); err != nil {
			return FollowUpSettingsView{}, err
		}
		return FollowUpSettingsView{WorkspaceID: int64(workspaceID), Settings: existing, CanConfigure: true}, nil
	}
	revision := effectiveRevision + 1
	if existing.Configured {
		if _, err := s.exec(ctx, tx, `UPDATE client_followup_settings SET enabled = ?, template_subject = ?, template_body = ?, revision = ?, updated_by_user_id = ?, updated_at = ? WHERE workspace_id = ?`, input.Enabled, input.Subject, input.Body, revision, actor.UserID, formatTime(now), workspaceID); err != nil {
			return FollowUpSettingsView{}, err
		}
	} else {
		if _, err := s.exec(ctx, tx, `INSERT INTO client_followup_settings (workspace_id, enabled, template_subject, template_body, revision, updated_by_user_id, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, workspaceID, input.Enabled, input.Subject, input.Body, revision, actor.UserID, formatTime(now), formatTime(now)); err != nil {
			return FollowUpSettingsView{}, err
		}
	}
	if existing.Configured {
		if !input.Enabled {
			if err := s.suppressFollowUpsTx(ctx, tx, workspaceID, 0, "", "", 0, "follow-ups-disabled", now); err != nil {
				return FollowUpSettingsView{}, err
			}
		} else if existing.Subject != input.Subject || existing.Body != input.Body {
			if err := s.suppressFollowUpsTx(ctx, tx, workspaceID, 0, "", "", 0, "template-changed", now); err != nil {
				return FollowUpSettingsView{}, err
			}
		}
	}
	if err := s.recordAudit(ctx, tx, actor, workspaceID, audit, auditRecord{eventType: "client.followup_settings_updated", action: "client.followup_settings.update", targetType: "workspace", targetKey: int64(workspaceID), metadata: fmt.Sprintf(`{"revision":%d,"enabled":%t}`, revision, input.Enabled), at: now}); err != nil {
		return FollowUpSettingsView{}, err
	}
	if err := tx.Commit(); err != nil {
		return FollowUpSettingsView{}, err
	}
	updated := FollowUpSettings{Configured: true, Enabled: input.Enabled, Template: FollowUpTemplateComplimentary, Revision: revision, Subject: input.Subject, Body: input.Body, UpdatedAt: &now, UpdatedBy: &actor.UserID}
	return FollowUpSettingsView{WorkspaceID: int64(workspaceID), Settings: updated, CanConfigure: true}, nil
}

func (s *Service) suppressFollowUpsTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, clientID ClientID, purpose, eventType string, eventID int64, reason string, now time.Time) error {
	query := `SELECT f.id, f.client_id, f.dispatch_id, COALESCE(d.status, '') FROM client_follow_ups f LEFT JOIN client_email_dispatches d ON d.id = f.dispatch_id AND d.workspace_id = f.workspace_id WHERE f.workspace_id = ? AND f.status = 'pending'`
	args := []any{workspaceID}
	if clientID != 0 {
		query += ` AND f.client_id = ?`
		args = append(args, clientID)
	}
	if purpose != "" {
		query += ` AND f.purpose = ?`
		args = append(args, purpose)
	}
	if eventType != "" {
		query += ` AND f.event_type = ?`
		args = append(args, eventType)
	}
	if eventID != 0 {
		query += ` AND f.event_id = ?`
		args = append(args, eventID)
	}
	rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, query), args...)
	if err != nil {
		return err
	}
	type item struct {
		id             int64
		clientID       ClientID
		dispatchID     sql.NullInt64
		dispatchStatus string
	}
	var items []item
	var clientIDs []ClientID
	seenClients := map[ClientID]bool{}
	for rows.Next() {
		var value item
		if err := rows.Scan(&value.id, &value.clientID, &value.dispatchID, &value.dispatchStatus); err != nil {
			rows.Close()
			return err
		}
		items = append(items, value)
		if !seenClients[value.clientID] {
			seenClients[value.clientID] = true
			clientIDs = append(clientIDs, value.clientID)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, id := range clientIDs {
		if _, err := s.exec(ctx, tx, `UPDATE clients SET version = version WHERE workspace_id = ? AND id = ?`, workspaceID, id); err != nil {
			return err
		}
	}
	for _, value := range items {
		if value.dispatchID.Valid {
			switch value.dispatchStatus {
			case EmailDispatchStatusDispatching, EmailDispatchStatusUnknown, EmailDispatchStatusAccepted, EmailDispatchStatusDelivered, EmailDispatchStatusReconciliation, EmailDispatchStatusCanceled:
				continue
			case EmailDispatchStatusQueued, EmailDispatchStatusFailed, EmailDispatchStatusSuppressed, "":
			default:
				continue
			}
		}
		result, err := s.exec(ctx, tx, `UPDATE client_follow_ups SET status = 'suppressed', suppression_reason = ?, updated_at = ? WHERE workspace_id = ? AND id = ? AND status = 'pending'`, reason, formatTime(now), workspaceID, value.id)
		if err != nil {
			return err
		}
		if changed, err := result.RowsAffected(); err != nil {
			return err
		} else if changed == 0 {
			continue
		}
		if value.dispatchID.Valid && (value.dispatchStatus == EmailDispatchStatusQueued || value.dispatchStatus == EmailDispatchStatusFailed) {
			result, err := s.exec(ctx, tx, `UPDATE client_email_dispatches SET status = 'suppressed', last_error = ?, updated_at = ?, completed_at = ? WHERE workspace_id = ? AND id = ? AND status IN ('queued', 'failed')`, reason, formatTime(now), formatTime(now), workspaceID, value.dispatchID.Int64)
			if err != nil {
				return err
			}
			if changed, err := result.RowsAffected(); err != nil {
				return err
			} else if changed == 1 {
				if _, err := s.exec(ctx, tx, `INSERT INTO client_email_dispatch_events (workspace_id, dispatch_id, kind, status, detail, created_at) VALUES (?, ?, 'suppressed', 'suppressed', ?, ?)`, workspaceID, value.dispatchID.Int64, reason, formatTime(now)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// ReconcileFollowUpSourceTx suppresses pending follow-ups when their
// scheduling source changes or becomes ineligible. It never rewrites an
// ambiguous or provider-accepted dispatch as suppressed.
func (s *Service) ReconcileFollowUpSourceTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, eventType string, eventID int64, currentVersion string, eligible bool, reason string) error {
	if eventType == "" || eventID <= 0 {
		return nil
	}
	now := s.now().UTC()
	if !eligible {
		if reason == "" {
			reason = "source-changed"
		}
		return s.suppressFollowUpsTx(ctx, tx, workspaceID, 0, "", eventType, eventID, reason, now)
	}
	var stale int
	if err := s.queryRow(ctx, tx, `SELECT COUNT(*) FROM client_follow_ups WHERE workspace_id = ? AND event_type = ? AND event_id = ? AND status = 'pending' AND event_version <> ?`, workspaceID, eventType, eventID, currentVersion).Scan(&stale); err != nil {
		return err
	}
	if stale > 0 {
		return s.suppressFollowUpsTx(ctx, tx, workspaceID, 0, "", eventType, eventID, "booking-changed", now)
	}
	return nil
}

func (s *Service) followUpReadPlan(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspaceID identity.WorkspaceID, client Client) (identity.ResourceAccessPlan, error) {
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, "client_followups:read")
	if err != nil {
		return identity.ResourceAccessPlan{}, err
	}
	if !plan.Allows(clientAttributes(client)) {
		return identity.ResourceAccessPlan{}, identity.ErrForbidden
	}
	return plan, nil
}

func (s *Service) followUpWritePlan(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspaceID identity.WorkspaceID, client Client, permission identity.Permission) (identity.ResourceAccessPlan, error) {
	plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, permission)
	if err != nil {
		return identity.ResourceAccessPlan{}, err
	}
	if !plan.Allows(clientAttributes(client)) {
		return identity.ResourceAccessPlan{}, identity.ErrForbidden
	}
	return plan, nil
}

// FollowUpContext returns the current recipient, consent, verification,
// approval, events and follow-up history for staff review.
func (s *Service) FollowUpContext(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID ClientID, loadEvents FollowUpEventLoader) (FollowUpContext, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return FollowUpContext{}, err
	}
	defer tx.Rollback()
	client, err := s.authorizedClient(ctx, tx, actor, workspaceID, clientID, clientRead)
	if err != nil {
		return FollowUpContext{}, err
	}
	if _, err := s.followUpReadPlan(ctx, tx, actor, workspaceID, client); err != nil {
		if errors.Is(err, identity.ErrForbidden) {
			return FollowUpContext{}, identity.ErrForbidden
		}
		return FollowUpContext{}, err
	}
	prefReadPlan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, "communication_preferences:read")
	if err != nil || !prefReadPlan.Allows(clientAttributes(client)) {
		return FollowUpContext{}, identity.ErrForbidden
	}
	canCreate := false
	if plan, err := s.followUpWritePlan(ctx, tx, actor, workspaceID, client, "client_followups:create"); err == nil {
		if createPlan, prefErr := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, "communication_preferences:create"); prefErr == nil && createPlan.Allows(clientAttributes(client)) {
			canCreate = plan.Allows(clientAttributes(client))
		}
	}
	canCancelPlan, cancelErr := s.followUpWritePlan(ctx, tx, actor, workspaceID, client, "client_followups:cancel")
	if cancelErr != nil && !errors.Is(cancelErr, identity.ErrForbidden) {
		return FollowUpContext{}, cancelErr
	}
	canCancelPermission := cancelErr == nil
	canConfigure, configureErr := s.canConfigureFollowUps(ctx, tx, actor, workspaceID)
	if configureErr != nil && !errors.Is(configureErr, identity.ErrForbidden) {
		return FollowUpContext{}, configureErr
	}
	settings, err := s.loadFollowUpSettingsTx(ctx, tx, workspaceID)
	if err != nil {
		return FollowUpContext{}, err
	}
	var workspaceName string
	if err := s.queryRow(ctx, tx, `SELECT name FROM workspaces WHERE id = ?`, workspaceID).Scan(&workspaceName); err != nil {
		return FollowUpContext{}, err
	}
	verification, err := s.emailVerificationStatusTx(ctx, tx, workspaceID, clientID, client.Email)
	if err != nil {
		return FollowUpContext{}, err
	}
	readMembers, readAll := s.clientOutputAccess(ctx, tx, actor, workspaceID)
	_ = readAll
	currentPreference, err := s.latestCommunicationPreferenceTx(ctx, tx, workspaceID, clientID, FollowUpPurposePromotional, actor, readMembers)
	if err != nil {
		return FollowUpContext{}, err
	}
	now := s.now().UTC()
	snapshot, snapshotReason, err := s.emailDispatchSnapshotTx(ctx, tx, workspaceID, clientID, client, FollowUpPurposePromotional, FollowUpTemplateComplimentary, now)
	if err != nil {
		return FollowUpContext{}, err
	}
	_ = snapshot
	eligibilityReason := ""
	switch {
	case !settings.Configured:
		eligibilityReason = "settings-missing"
	case !settings.Enabled:
		eligibilityReason = "follow-ups-disabled"
	case client.ArchivedAt != nil:
		eligibilityReason = "client-archived"
	case snapshotReason != "":
		eligibilityReason = snapshotReason
	}
	list, err := s.listFollowUpsTx(ctx, tx, workspaceID, clientID, canCancelPermission && canCancelPlan.Allows(clientAttributes(client)), now, followUpContextPageLimit)
	if err != nil {
		return FollowUpContext{}, err
	}
	events := []FollowUpEvent{}
	if loadEvents != nil {
		events, err = loadEvents(ctx, tx, workspaceID, clientID)
		if err != nil {
			return FollowUpContext{}, err
		}
	}
	byEvent := make(map[string]*FollowUp, len(list))
	for index := range list {
		item := &list[index]
		key := fmt.Sprintf("%s:%s", item.EventType, item.EventID)
		if _, exists := byEvent[key]; !exists {
			byEvent[key] = item
		}
	}
	eventViews := make([]FollowUpEventView, 0, len(events))
	for _, event := range events {
		view := FollowUpEventView{
			EventType: event.EventType, EventID: fmt.Sprintf("%d", event.EventID),
			BookingID:  id.EncodeKey(id.TypeSchedulingBooking, event.BookingID),
			EventLabel: event.EventLabel, StartsAt: event.StartsAt, TimeZone: event.TimeZone,
			AttendanceRecordedAt: event.AttendanceRecordedAt, ScheduledAt: event.ScheduledAt,
		}
		if settings.Enabled && settings.Subject != "" && settings.Body != "" {
			if subject, body, renderErr := renderFollowUpContent(settings.Subject, settings.Body, client.DisplayName, workspaceName, event.EventLabel); renderErr == nil {
				view.PreviewSubject, view.PreviewBody = subject, body
			} else {
				view.Reason = "template-invalid"
			}
		}
		if existing := byEvent[fmt.Sprintf("%s:%d", event.EventType, event.EventID)]; existing != nil {
			view.ExistingFollowUpID = existing.ID
			view.ExistingFollowUpStatus = existing.Status
			view.ExistingRecipientAddress = existing.RecipientAddress
			view.Reason = "follow-up-exists"
			view.CanSchedule = false
		} else if canCreate && eligibilityReason == "" && view.Reason == "" && view.PreviewSubject != "" && view.PreviewBody != "" {
			view.CanSchedule = true
		} else if view.Reason == "" {
			if !canCreate {
				view.Reason = "permission-denied"
			} else {
				view.Reason = eligibilityReason
			}
		}
		eventViews = append(eventViews, view)
	}
	if err := tx.Commit(); err != nil {
		return FollowUpContext{}, err
	}
	return FollowUpContext{
		Client:   FollowUpClient{ID: client.ID.String(), DisplayName: client.DisplayName, Email: client.Email, Archived: client.ArchivedAt != nil},
		Settings: settings, Channel: FollowUpChannelEmail, Purpose: FollowUpPurposePromotional, Template: FollowUpTemplateComplimentary,
		Verified: verification.Verified, VerificationMethod: verification.Method, VerifiedAt: verification.VerifiedAt,
		Consent: currentPreference, Eligible: eligibilityReason == "", EligibilityReason: eligibilityReason,
		CanSchedule: canCreate && eligibilityReason == "", CanCancel: canCancelPermission, CanConfigure: canConfigure && configureErr == nil,
		FollowUps: list, Events: eventViews,
	}, nil
}

func scanFollowUp(row interface{ Scan(...any) error }) (followUpRecord, error) {
	var record followUpRecord
	var scheduled, created, updated string
	var canceled, firstAttempt, lastAttempt, completed sql.NullString
	if err := row.Scan(
		&record.idInt, &record.clientIDInt, &record.EventType, &record.eventIDInt, &record.eventBookingInt, &record.EventLabel, &record.eventVersion,
		&record.Purpose, &record.Channel, &record.Template, &record.TemplateRevision, &record.RecipientAddress, &record.Subject, &record.Body,
		&scheduled, &record.FollowUp.Status, &record.suppressionReason, &record.dispatchID, &record.requestKey,
		&created, &updated, &canceled,
		&record.dispatchStatus, &record.AttemptCount, &record.dispatchLastError, &record.ProviderMessageID, &firstAttempt, &lastAttempt, &completed,
	); err != nil {
		return followUpRecord{}, err
	}
	var err error
	if record.ScheduledAt, err = parseTime(scheduled); err != nil {
		return followUpRecord{}, err
	}
	if record.CreatedAt, err = parseTime(created); err != nil {
		return followUpRecord{}, err
	}
	if record.UpdatedAt, err = parseTime(updated); err != nil {
		return followUpRecord{}, err
	}
	if canceled.Valid {
		value, err := parseTime(canceled.String)
		if err != nil {
			return followUpRecord{}, err
		}
		record.CanceledAt = &value
	}
	if firstAttempt.Valid {
		value, err := parseTime(firstAttempt.String)
		if err != nil {
			return followUpRecord{}, err
		}
		record.FirstAttemptAt = &value
	}
	if lastAttempt.Valid {
		value, err := parseTime(lastAttempt.String)
		if err != nil {
			return followUpRecord{}, err
		}
		record.LastAttemptAt = &value
	}
	if completed.Valid {
		value, err := parseTime(completed.String)
		if err != nil {
			return followUpRecord{}, err
		}
		record.CompletedAt = &value
	}
	record.FollowUp.ID = fmt.Sprintf("%d", record.idInt)
	record.FollowUp.ClientID = record.clientIDInt.String()
	record.FollowUp.EventID = fmt.Sprintf("%d", record.eventIDInt)
	record.FollowUp.BookingID = id.EncodeKey(id.TypeSchedulingBooking, record.eventBookingInt)
	return record, nil
}

func followUpDisplayStatus(followUpStatus, dispatchStatus string) string {
	switch dispatchStatus {
	case EmailDispatchStatusQueued, EmailDispatchStatusDispatching:
		return followUpStatusPending
	case EmailDispatchStatusAccepted:
		return EmailDispatchStatusAccepted
	case EmailDispatchStatusDelivered:
		return EmailDispatchStatusDelivered
	case EmailDispatchStatusFailed:
		return EmailDispatchStatusFailed
	case EmailDispatchStatusUnknown:
		return EmailDispatchStatusUnknown
	case EmailDispatchStatusSuppressed:
		return EmailDispatchStatusSuppressed
	case EmailDispatchStatusCanceled:
		return EmailDispatchStatusCanceled
	case EmailDispatchStatusReconciliation:
		return EmailDispatchStatusReconciliation
	}
	switch followUpStatus {
	case followUpStatusCanceled:
		return followUpStatusCanceled
	case followUpStatusSuppressed:
		return followUpStatusSuppressed
	}
	return followUpStatusPending
}

func (s *Service) followUpView(record followUpRecord, canCancel bool) FollowUp {
	rawStatus := record.FollowUp.Status
	view := record.FollowUp
	view.Status = followUpDisplayStatus(rawStatus, record.dispatchStatus)
	view.Reason = ""
	switch view.Status {
	case EmailDispatchStatusSuppressed, EmailDispatchStatusCanceled, EmailDispatchStatusFailed, EmailDispatchStatusUnknown, EmailDispatchStatusReconciliation:
		if record.dispatchLastError != "" {
			view.Reason = record.dispatchLastError
		} else {
			view.Reason = record.suppressionReason
		}
	}
	view.CanCancel = canCancel && rawStatus == followUpStatusPending
	if view.CanCancel && record.dispatchStatus != "" {
		switch record.dispatchStatus {
		case EmailDispatchStatusQueued, EmailDispatchStatusFailed:
		default:
			view.CanCancel = false
		}
	}
	return view
}

func (s *Service) listFollowUpsTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, clientID ClientID, canCancel bool, now time.Time, limit int) ([]FollowUp, error) {
	_ = now
	rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, `SELECT `+followUpColumns+followUpFrom+` WHERE f.workspace_id = ? AND f.client_id = ? ORDER BY f.id DESC LIMIT ?`), workspaceID, clientID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]FollowUp, 0)
	for rows.Next() {
		record, err := scanFollowUp(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, s.followUpView(record, canCancel))
	}
	return result, rows.Err()
}

func (s *Service) loadFollowUpByIDTx(ctx context.Context, queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, workspaceID identity.WorkspaceID, id int64) (followUpRecord, error) {
	record, err := scanFollowUp(s.queryRow(ctx, queryer, `SELECT `+followUpColumns+followUpFrom+` WHERE f.workspace_id = ? AND f.id = ?`, workspaceID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return followUpRecord{}, ErrNotFound
	}
	return record, err
}

func (s *Service) loadFollowUpByEventTx(ctx context.Context, queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, workspaceID identity.WorkspaceID, eventType string, eventID int64, purpose, channel string) (followUpRecord, bool, error) {
	record, err := scanFollowUp(s.queryRow(ctx, queryer, `SELECT `+followUpColumns+followUpFrom+` WHERE f.workspace_id = ? AND f.event_type = ? AND f.event_id = ? AND f.purpose = ? AND f.channel = ?`, workspaceID, eventType, eventID, purpose, channel))
	if errors.Is(err, sql.ErrNoRows) {
		return followUpRecord{}, false, nil
	}
	if err != nil {
		return followUpRecord{}, false, err
	}
	return record, true, nil
}

// ScheduleFollowUp creates one idempotent follow-up request for one eligible
// event, purpose, recipient and channel, queues its serialized dispatch at the
// approved time, and returns the existing request on replay.
func (s *Service) ScheduleFollowUp(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID ClientID, input FollowUpScheduleInput, audit identity.AuditContext) (FollowUp, bool, error) {
	if clientID <= 0 || input.EventType != FollowUpEventComplimentaryAttendance || input.EventID <= 0 ||
		input.Purpose != FollowUpPurposePromotional || input.Channel != FollowUpChannelEmail ||
		input.Template != FollowUpTemplateComplimentary || !input.Confirmed || input.Admit == nil {
		return FollowUp{}, false, ErrInvalidInput
	}
	if s.emailDispatchQueue == nil {
		return FollowUp{}, false, ErrFollowUpUnavailable
	}
	if _, err := s.requireDispatchTemplate(input.Template, input.Purpose); err != nil {
		return FollowUp{}, false, ErrFollowUpUnavailable
	}
	var lastErr error
	for attempt := 0; attempt < 5; attempt++ {
		view, created, err := s.scheduleFollowUpOnce(ctx, actor, workspaceID, clientID, input, audit)
		if err == nil {
			return view, created, nil
		}
		if errors.Is(err, errFollowUpDuplicateSchedule) {
			tx, txErr := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
			if txErr != nil {
				return FollowUp{}, false, txErr
			}
			record, found, loadErr := s.loadFollowUpByEventTx(ctx, tx, workspaceID, input.EventType, input.EventID, input.Purpose, input.Channel)
			if loadErr == nil && found {
				loadErr = tx.Commit()
				if loadErr == nil {
					return s.followUpView(record, false), false, nil
				}
			}
			_ = tx.Rollback()
			if loadErr != nil {
				return FollowUp{}, false, loadErr
			}
		}
		if !serializationFailure(err) {
			return FollowUp{}, false, err
		}
		lastErr = err
	}
	return FollowUp{}, false, lastErr
}

func (s *Service) scheduleFollowUpOnce(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID ClientID, input FollowUpScheduleInput, audit identity.AuditContext) (FollowUp, bool, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return FollowUp{}, false, err
	}
	defer tx.Rollback()
	if err := s.admitMutation(ctx, tx, workspaceID); err != nil {
		return FollowUp{}, false, err
	}
	client, err := s.preferenceClient(ctx, tx, actor, workspaceID, clientID, "communication_preferences:create")
	if err != nil {
		return FollowUp{}, false, err
	}
	if err := s.lockClientTx(ctx, tx, workspaceID, clientID); err != nil {
		return FollowUp{}, false, err
	}
	client, err = s.get(ctx, tx, workspaceID, clientID)
	if err != nil {
		return FollowUp{}, false, err
	}
	createPlan, err := s.followUpWritePlan(ctx, tx, actor, workspaceID, client, "client_followups:create")
	if err != nil {
		return FollowUp{}, false, err
	}
	if !createPlan.Allows(clientAttributes(client)) {
		return FollowUp{}, false, identity.ErrForbidden
	}
	canCancelPlan, cancelErr := s.followUpWritePlan(ctx, tx, actor, workspaceID, client, "client_followups:cancel")
	canCancel := cancelErr == nil && canCancelPlan.Allows(clientAttributes(client))
	existing, found, err := s.loadFollowUpByEventTx(ctx, tx, workspaceID, input.EventType, input.EventID, input.Purpose, input.Channel)
	if err != nil {
		return FollowUp{}, false, err
	}
	if found {
		if err := tx.Commit(); err != nil {
			return FollowUp{}, false, err
		}
		return s.followUpView(existing, canCancel), false, nil
	}
	settings, err := s.loadFollowUpSettingsTx(ctx, tx, workspaceID)
	if err != nil {
		return FollowUp{}, false, err
	}
	if !settings.Configured || !settings.Enabled || settings.Subject == "" || settings.Body == "" {
		reason := "follow-ups-disabled"
		if !settings.Configured {
			reason = "settings-missing"
		}
		return FollowUp{}, false, &FollowUpBlockedError{Reason: reason}
	}
	now := s.now().UTC()
	_, reason, err := s.emailDispatchSnapshotTx(ctx, tx, workspaceID, clientID, client, input.Purpose, input.Template, now)
	if err != nil {
		return FollowUp{}, false, err
	}
	if reason != "" {
		return FollowUp{}, false, &FollowUpBlockedError{Reason: reason}
	}
	source, err := input.Admit(ctx, tx)
	if err != nil {
		return FollowUp{}, false, err
	}
	if source.ScheduledAt.IsZero() {
		source.ScheduledAt = now
	}
	var workspaceName string
	if err := s.queryRow(ctx, tx, `SELECT name FROM workspaces WHERE id = ?`, workspaceID).Scan(&workspaceName); err != nil {
		return FollowUp{}, false, err
	}
	subject, body, err := renderFollowUpContent(settings.Subject, settings.Body, client.DisplayName, workspaceName, source.EventLabel)
	if err != nil {
		return FollowUp{}, false, &FollowUpBlockedError{Reason: "template-invalid"}
	}
	requestKey := followUpRequestKey(workspaceID, input.EventType, input.EventID, input.Purpose, input.Channel)
	var followUpID int64
	err = s.queryRow(ctx, tx, `INSERT INTO client_follow_ups (
		workspace_id, client_id, event_type, event_id, event_booking_id, event_label, event_version,
		purpose, channel, template, template_revision, recipient_address, subject, body,
		scheduled_at, status, suppression_reason, request_key, created_by_user_id, created_at, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'pending', '', ?, ?, ?, ?) RETURNING id`,
		workspaceID, clientID, input.EventType, input.EventID, source.BookingID, source.EventLabel, source.EventVersion,
		input.Purpose, input.Channel, input.Template, settings.Revision, client.Email, subject, body,
		formatTime(source.ScheduledAt), requestKey, actor.UserID, formatTime(now), formatTime(now)).Scan(&followUpID)
	if err != nil {
		if followUpUniqueViolation(err) {
			return FollowUp{}, false, errFollowUpDuplicateSchedule
		}
		return FollowUp{}, false, err
	}
	var tokenID any
	if actor.TokenKind != "" && actor.TokenKey != 0 {
		tokenID = actor.TokenKey
	}
	var dispatchID int64
	err = s.queryRow(ctx, tx, `INSERT INTO client_email_dispatches (
		workspace_id, client_id, purpose, channel, template, source_type, source_id, source_version,
		request_key, recipient_address, grant_version, status, idempotency_key, request_hash,
		token_key_version, provider_message_id, last_error, requester_user_id, requester_token_id,
		created_at, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'queued', '', '', 0, '', '', ?, ?, ?, ?) RETURNING id`,
		workspaceID, clientID, input.Purpose, input.Channel, input.Template, followUpSourceType, followUpID, source.EventVersion,
		requestKey, client.Email, settings.Revision, actor.UserID, tokenID, formatTime(now), formatTime(now)).Scan(&dispatchID)
	if err != nil {
		return FollowUp{}, false, err
	}
	if _, err := s.exec(ctx, tx, `UPDATE client_follow_ups SET dispatch_id = ? WHERE workspace_id = ? AND id = ?`, dispatchID, workspaceID, followUpID); err != nil {
		return FollowUp{}, false, err
	}
	if _, err := s.exec(ctx, tx, `INSERT INTO client_email_dispatch_events (workspace_id, dispatch_id, kind, status, detail, created_at) VALUES (?, ?, 'queued', 'queued', '', ?)`, workspaceID, dispatchID, formatTime(now)); err != nil {
		return FollowUp{}, false, err
	}
	availableAt := source.ScheduledAt
	if availableAt.Before(now) {
		availableAt = now
	}
	payload, err := json.Marshal(map[string]int64{"dispatchId": dispatchID})
	if err != nil {
		return FollowUp{}, false, err
	}
	if err := s.emailDispatchQueue.EnqueueTx(ctx, tx, workspaceID, EmailDispatchJobKind, dispatchID, string(payload), availableAt); err != nil {
		return FollowUp{}, false, err
	}
	if err := s.recordAudit(ctx, tx, actor, workspaceID, audit, auditRecord{eventType: "client.followup_scheduled", action: "client.followup.schedule", targetType: "client", targetKey: int64(clientID), metadata: fmt.Sprintf(`{"followUpId":%d}`, followUpID), at: now}); err != nil {
		return FollowUp{}, false, err
	}
	record, err := s.loadFollowUpByIDTx(ctx, tx, workspaceID, followUpID)
	if err != nil {
		return FollowUp{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return FollowUp{}, false, err
	}
	return s.followUpView(record, canCancel), true, nil
}

func followUpUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	var state interface{ SQLState() string }
	if errors.As(err, &state) && state.SQLState() == "23505" {
		return true
	}
	text := err.Error()
	return strings.Contains(text, "UNIQUE constraint") || strings.Contains(text, "duplicate key")
}

// CancelFollowUp stops a pending follow-up before provider acceptance. It
// leaves provider-accepted, ambiguous and delivered outcomes unchanged.
func (s *Service) CancelFollowUp(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID ClientID, followUpID int64, audit identity.AuditContext) (FollowUp, error) {
	if followUpID <= 0 {
		return FollowUp{}, ErrInvalidInput
	}
	var lastErr error
	for attempt := 0; attempt < 5; attempt++ {
		view, err := s.cancelFollowUpOnce(ctx, actor, workspaceID, clientID, followUpID, audit)
		if err == nil || !serializationFailure(err) {
			return view, err
		}
		lastErr = err
	}
	return FollowUp{}, lastErr
}

func (s *Service) cancelFollowUpOnce(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID ClientID, followUpID int64, audit identity.AuditContext) (FollowUp, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return FollowUp{}, err
	}
	defer tx.Rollback()
	if err := s.admitMutation(ctx, tx, workspaceID); err != nil {
		return FollowUp{}, err
	}
	client, err := s.authorizedClient(ctx, tx, actor, workspaceID, clientID, clientRead)
	if err != nil {
		return FollowUp{}, err
	}
	if err := s.lockClientTx(ctx, tx, workspaceID, clientID); err != nil {
		return FollowUp{}, err
	}
	client, err = s.get(ctx, tx, workspaceID, clientID)
	if err != nil {
		return FollowUp{}, err
	}
	canCancelPlan, err := s.followUpWritePlan(ctx, tx, actor, workspaceID, client, "client_followups:cancel")
	if err != nil {
		return FollowUp{}, err
	}
	record, err := s.loadFollowUpByIDTx(ctx, tx, workspaceID, followUpID)
	if err != nil {
		return FollowUp{}, err
	}
	if record.clientIDInt != clientID {
		return FollowUp{}, ErrNotFound
	}
	now := s.now().UTC()
	if record.FollowUp.Status == followUpStatusCanceled || record.dispatchStatus == EmailDispatchStatusCanceled {
		if err := tx.Commit(); err != nil {
			return FollowUp{}, err
		}
		return s.followUpView(record, canCancelPlan.Allows(clientAttributes(client))), nil
	}
	if record.FollowUp.Status != followUpStatusPending {
		return FollowUp{}, ErrFollowUpNotCancelable
	}
	switch record.dispatchStatus {
	case EmailDispatchStatusDispatching, EmailDispatchStatusUnknown, EmailDispatchStatusAccepted, EmailDispatchStatusDelivered, EmailDispatchStatusSuppressed, EmailDispatchStatusReconciliation:
		return FollowUp{}, ErrFollowUpNotCancelable
	}
	if _, err := s.exec(ctx, tx, `UPDATE client_follow_ups SET status = 'canceled', canceled_by_user_id = ?, canceled_at = ?, updated_at = ? WHERE workspace_id = ? AND id = ? AND status = 'pending'`, actor.UserID, formatTime(now), formatTime(now), workspaceID, followUpID); err != nil {
		return FollowUp{}, err
	}
	if record.dispatchID.Valid {
		result, err := s.exec(ctx, tx, `UPDATE client_email_dispatches SET status = 'canceled', last_error = 'canceled-by-staff', updated_at = ?, completed_at = ? WHERE workspace_id = ? AND id = ? AND status IN ('queued', 'failed')`, formatTime(now), formatTime(now), workspaceID, record.dispatchID.Int64)
		if err != nil {
			return FollowUp{}, err
		}
		if changed, err := result.RowsAffected(); err != nil {
			return FollowUp{}, err
		} else if changed == 1 {
			if _, err := s.exec(ctx, tx, `INSERT INTO client_email_dispatch_events (workspace_id, dispatch_id, kind, status, detail, created_at) VALUES (?, ?, 'outcome', 'canceled', 'canceled-by-staff', ?)`, workspaceID, record.dispatchID.Int64, formatTime(now)); err != nil {
				return FollowUp{}, err
			}
		}
	}
	if err := s.recordAudit(ctx, tx, actor, workspaceID, audit, auditRecord{eventType: "client.followup_canceled", action: "client.followup.cancel", targetType: "client", targetKey: int64(clientID), metadata: fmt.Sprintf(`{"followUpId":%d}`, followUpID), at: now}); err != nil {
		return FollowUp{}, err
	}
	updated, err := s.loadFollowUpByIDTx(ctx, tx, workspaceID, followUpID)
	if err != nil {
		return FollowUp{}, err
	}
	if err := tx.Commit(); err != nil {
		return FollowUp{}, err
	}
	return s.followUpView(updated, canCancelPlan.Allows(clientAttributes(client))), nil
}

func (s *Service) renderComplimentaryFollowUp(ctx context.Context, tx *sql.Tx, snapshot EmailDispatchSnapshot, dispatch EmailDispatch) (EmailDispatchContent, error) {
	if dispatch.SourceType != followUpSourceType || dispatch.Purpose != FollowUpPurposePromotional || dispatch.Template != FollowUpTemplateComplimentary {
		return EmailDispatchContent{}, fmt.Errorf("%w: follow-up-unavailable", ErrEmailDispatchSuppressed)
	}
	record, err := s.loadFollowUpByIDTx(ctx, tx, snapshot.Client.WorkspaceID, dispatch.SourceID)
	if errors.Is(err, ErrNotFound) {
		return EmailDispatchContent{}, fmt.Errorf("%w: follow-up-unavailable", ErrEmailDispatchSuppressed)
	}
	if err != nil {
		return EmailDispatchContent{}, err
	}
	if record.clientIDInt != snapshot.Client.ID || record.FollowUp.Status != followUpStatusPending ||
		record.Purpose != FollowUpPurposePromotional || record.Channel != FollowUpChannelEmail ||
		record.RecipientAddress != snapshot.Recipient || snapshot.Recipient != snapshot.Client.Email {
		return EmailDispatchContent{}, fmt.Errorf("%w: follow-up-unavailable", ErrEmailDispatchSuppressed)
	}
	settings, err := s.loadFollowUpSettingsTx(ctx, tx, snapshot.Client.WorkspaceID)
	if err != nil {
		return EmailDispatchContent{}, err
	}
	if !settings.Configured || !settings.Enabled {
		return EmailDispatchContent{}, fmt.Errorf("%w: follow-ups-disabled", ErrEmailDispatchSuppressed)
	}
	if settings.Revision != record.TemplateRevision {
		return EmailDispatchContent{}, fmt.Errorf("%w: template-changed", ErrEmailDispatchSuppressed)
	}
	if s.followUpSourceChecker == nil {
		return EmailDispatchContent{}, fmt.Errorf("%w: source-unavailable", ErrEmailDispatchSuppressed)
	}
	if err := s.followUpSourceChecker(ctx, tx, snapshot.Client.WorkspaceID, record.EventType, record.eventIDInt, record.eventVersion); err != nil {
		return EmailDispatchContent{}, err
	}
	return EmailDispatchContent{Subject: record.Subject, Body: record.Body}, nil
}
