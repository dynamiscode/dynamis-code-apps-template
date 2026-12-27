package finance

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"example.com/dynamis-code/apps-template/internal/clients"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/jobs"
	"example.com/dynamis-code/apps-template/internal/transactions"
)

const (
	ReceivableReminderJobKind = "receivable-overdue-reminder"

	ReceivableReminderStatusPending    = "pending"
	ReceivableReminderStatusSuppressed = "suppressed"
	ReceivableReminderStatusAccepted   = "accepted"
	ReceivableReminderStatusDelivered  = "delivered"
	ReceivableReminderStatusFailed     = "failed"
	ReceivableReminderStatusUnknown    = "unknown"

	receivableReminderSettingsApproved = "approved"
	receivableReminderSettingsDisabled = "disabled"

	maxReceivableReminderSubjectRunes = 200
	maxReceivableReminderBodyRunes    = 2000
	maxReceivableReminderBasisRunes   = 2000
	receivableReminderRetryWindow     = 24 * time.Hour
)

var (
	ErrReceivableReminderUnavailable = errors.New("receivable reminder dispatch is unavailable")

	receivableReminderPlaceholderPattern = regexp.MustCompile(`\{\{[^{}]*\}\}`)
	receivableReminderAllowedTokens      = map[string]bool{
		"{{amount}}": true, "{{currency}}": true, "{{dueDate}}": true, "{{clientName}}": true,
	}
	receivableReminderRequiredTokens = []string{"{{amount}}", "{{currency}}", "{{dueDate}}"}
)

type ReceivableReminderSettingsInput struct {
	Action           string
	Subject          string
	Body             string
	LawfulBasis      string
	ExpectedRevision int64
}

type ReceivableReminderSettingsView struct {
	WorkspaceID      int64            `json:"workspaceId"`
	Status           string           `json:"status"`
	Subject          string           `json:"subject"`
	Body             string           `json:"body"`
	LawfulBasis      string           `json:"lawfulBasis"`
	Revision         int64            `json:"revision"`
	ApprovedAt       *time.Time       `json:"approvedAt,omitempty"`
	ApprovedByUserID *identity.UserID `json:"approvedByUserId,omitempty"`
	TimeZone         string           `json:"timeZone"`
	EligibleCount    int              `json:"eligibleCount"`
	PendingCount     int              `json:"pendingCount"`
	SuppressedCount  int              `json:"suppressedCount"`
	UnknownCount     int              `json:"unknownCount"`
	CanManage        bool             `json:"canManage"`
}

type ReceivableReminderReconcileInput struct {
	Note      string
	Confirmed bool
}

type ReceivableReminderView struct {
	ReceivableID           string     `json:"receivableId"`
	ClientID               int64      `json:"clientId"`
	Recipient              string     `json:"recipient,omitempty"`
	RecipientReason        string     `json:"recipientReason,omitempty"`
	Status                 string     `json:"status"`
	Reason                 string     `json:"reason"`
	Eligible               bool       `json:"eligible"`
	EligibilityReason      string     `json:"eligibilityReason"`
	ScheduledFor           *time.Time `json:"scheduledFor,omitempty"`
	DueOn                  string     `json:"dueOn"`
	AttemptCount           int        `json:"attemptCount"`
	LastAttemptAt          *time.Time `json:"lastAttemptAt,omitempty"`
	CompletedAt            *time.Time `json:"completedAt,omitempty"`
	ReconciliationRequired bool       `json:"reconciliationRequired"`
	CanReconcile           bool       `json:"canReconcile"`
	ReconciledAt           *time.Time `json:"reconciledAt,omitempty"`
	ReconciliationNote     string     `json:"reconciliationNote,omitempty"`
}

type receivableReminderSettingsRow struct {
	WorkspaceID identity.WorkspaceID
	Status      string
	Subject     string
	Body        string
	LawfulBasis string
	Revision    int64
	ApprovedBy  sql.NullInt64
	ApprovedAt  sql.NullString
	UpdatedAt   string
}

type receivableReminderRow struct {
	ID            int64
	WorkspaceID   identity.WorkspaceID
	ReceivableID  int64
	ClientID      int64
	DueOn         string
	ScheduledFor  string
	Status        string
	Reason        string
	DispatchID    sql.NullInt64
	AttemptCount  int
	LastAttemptAt sql.NullString
	CompletedAt   sql.NullString
	ReconciledAt  sql.NullString
	ReconciledBy  sql.NullInt64
	ReconcileNote string
	CreatedAt     string
	UpdatedAt     string
}

type receivableReminderState struct {
	ID             ReceivableID
	ClientID       int64
	DueOn          string
	Canceled       bool
	AmountMinor    int64
	Currency       string
	ClientArchived bool
}

type receivableReminderDispatchInfo struct {
	Status       string
	FirstAttempt sql.NullString
	AttemptCount int
	LastAttempt  sql.NullString
	Completed    sql.NullString
	LastError    string
}

// ConfigureReceivableReminders wires the shared jobs queue and the approved
// client email dispatch boundary used by automatic receivable reminders.
func (s *Service) ConfigureReceivableReminders(queue *jobs.Queue, clientService *clients.Service) error {
	if queue == nil || clientService == nil {
		return ErrReceivableReminderUnavailable
	}
	s.reminderQueue = queue
	s.reminderClients = clientService
	clientService.SetCommunicationPreferenceHook(s.receivableReminderPreferenceChangedTx)
	clientService.AddEmailChangeHook(s.receivableReminderAddressChangedTx)
	return nil
}

func (s *Service) receivableReminderPreferenceChangedTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, clientID clients.ClientID, purpose, decision string) error {
	if purpose != "operational" || decision != "withdrawn" {
		return nil
	}
	return s.suppressPendingReceivableRemindersForClientTx(ctx, tx, workspace, int64(clientID), "consent-withdrawn")
}

func (s *Service) receivableReminderAddressChangedTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, clientID clients.ClientID) error {
	return s.suppressPendingReceivableRemindersForClientTx(ctx, tx, workspace, int64(clientID), "address-changed")
}

func (s *Service) suppressPendingReceivableRemindersForClientTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, clientID int64, reason string) error {
	rows, err := tx.QueryContext(ctx, `SELECT id, receivable_id FROM finance_receivable_reminders WHERE workspace_id=$1 AND client_id=$2 AND status IN ('pending','failed')`, workspace, clientID)
	if err != nil {
		return err
	}
	type pendingReminder struct {
		id           int64
		receivableID int64
	}
	var pending []pendingReminder
	for rows.Next() {
		var item pendingReminder
		if err := rows.Scan(&item.id, &item.receivableID); err != nil {
			rows.Close()
			return err
		}
		pending = append(pending, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	now := s.currentTime().Format(time.RFC3339Nano)
	for _, item := range pending {
		if _, err := tx.ExecContext(ctx, `UPDATE finance_receivable_reminders SET status='suppressed', reason=$1, completed_at=$2, updated_at=$2 WHERE workspace_id=$3 AND id=$4 AND status IN ('pending','failed')`, reason, now, workspace, item.id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM background_jobs WHERE workspace_id=$1 AND kind=$2 AND deduplication_key=$3 AND status IN ('pending','running')`, workspace, ReceivableReminderJobKind, item.receivableID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) currentTime() time.Time {
	if s.clock != nil {
		return s.clock().UTC()
	}
	return time.Now().UTC()
}

func (s *Service) workspaceReminderContextTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID) (*time.Location, string, string, error) {
	var zone, locale string
	if err := tx.QueryRowContext(ctx, `SELECT time_zone, locale FROM workspaces WHERE id=$1`, workspace).Scan(&zone, &locale); err != nil {
		return nil, "", "", err
	}
	location, err := time.LoadLocation(zone)
	if err != nil {
		return nil, "", "", err
	}
	return location, zone, locale, nil
}

func resolveLocalWallTime(year int, month time.Month, day, hour, minute int, location *time.Location) time.Time {
	wallUTC := time.Date(year, month, day, hour, minute, 0, 0, time.UTC)
	offsets := map[int]bool{}
	for delta := -48; delta <= 48; delta++ {
		_, offset := wallUTC.Add(time.Duration(delta) * time.Hour).In(location).Zone()
		offsets[offset] = true
	}
	candidates := make([]time.Time, 0, 2)
	for offset := range offsets {
		candidate := wallUTC.Add(-time.Duration(offset) * time.Second)
		local := candidate.In(location)
		if local.Year() == year && local.Month() == month && local.Day() == day &&
			local.Hour() == hour && local.Minute() == minute && local.Second() == 0 {
			candidates = append(candidates, candidate.UTC())
		}
	}
	if len(candidates) > 0 {
		sort.Slice(candidates, func(i, j int) bool { return candidates[i].Before(candidates[j]) })
		return candidates[0].In(location)
	}
	// The wall time falls in a daylight-saving or date-line gap. The first
	// valid instant after it is the transition instant where local wall time
	// jumps past the target.
	localWallAt := func(sec int64) time.Time {
		local := time.Unix(sec, 0).In(location)
		return time.Date(local.Year(), local.Month(), local.Day(), local.Hour(), local.Minute(), local.Second(), 0, time.UTC)
	}
	lo := wallUTC.Add(-48 * time.Hour).Unix()
	hi := wallUTC.Add(48 * time.Hour).Unix()
	for lo < hi {
		mid := lo + (hi-lo)/2
		if !localWallAt(mid).Before(wallUTC) {
			hi = mid
		} else {
			lo = mid + 1
		}
	}
	return time.Unix(lo, 0).In(location)
}

func nextReceivableReminderTime(dueOn string, location *time.Location) (time.Time, error) {
	date, err := time.Parse("2006-01-02", dueOn)
	if err != nil || date.Format("2006-01-02") != dueOn {
		return time.Time{}, ErrInvalidInput
	}
	next := date.AddDate(0, 0, 1)
	return resolveLocalWallTime(next.Year(), next.Month(), next.Day(), 9, 0, location).UTC(), nil
}

func validateReceivableReminderTemplate(subject, body, basis string) error {
	subject = strings.TrimSpace(subject)
	body = strings.TrimSpace(body)
	basis = strings.TrimSpace(basis)
	if subject == "" || strings.ContainsAny(subject, "\r\n") || !utf8.ValidString(subject) || utf8.RuneCountInString(subject) > maxReceivableReminderSubjectRunes {
		return ErrInvalidInput
	}
	if body == "" || !utf8.ValidString(body) || utf8.RuneCountInString(body) > maxReceivableReminderBodyRunes {
		return ErrInvalidInput
	}
	if basis == "" || !utf8.ValidString(basis) || utf8.RuneCountInString(basis) > maxReceivableReminderBasisRunes {
		return ErrInvalidInput
	}
	for _, token := range receivableReminderPlaceholderPattern.FindAllString(body, -1) {
		if !receivableReminderAllowedTokens[token] {
			return ErrInvalidInput
		}
	}
	for _, token := range receivableReminderRequiredTokens {
		if !strings.Contains(body, token) {
			return ErrInvalidInput
		}
	}
	for _, token := range receivableReminderPlaceholderPattern.FindAllString(subject, -1) {
		if !receivableReminderAllowedTokens[token] {
			return ErrInvalidInput
		}
	}
	return nil
}

func renderReceivableReminderContent(subject, body, clientName string, amountMinor int64, currency, dueOn, locale string) (clients.EmailDispatchContent, error) {
	cleanName := strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ", "\t", " ").Replace(strings.TrimSpace(clientName))
	amount := transactions.FormatAmount(amountMinor, currency, locale)
	values := map[string]string{
		"{{amount}}": amount, "{{currency}}": currency, "{{dueDate}}": dueOn, "{{clientName}}": cleanName,
	}
	var replacerArgs []string
	for token, value := range values {
		replacerArgs = append(replacerArgs, token, value)
	}
	replacer := strings.NewReplacer(replacerArgs...)
	renderedSubject := replacer.Replace(subject)
	renderedBody := replacer.Replace(body)
	if strings.TrimSpace(renderedSubject) == "" || strings.ContainsAny(renderedSubject, "\r\n") ||
		!utf8.ValidString(renderedSubject) || utf8.RuneCountInString(renderedSubject) > maxReceivableReminderSubjectRunes {
		return clients.EmailDispatchContent{}, ErrInvalidInput
	}
	if strings.TrimSpace(renderedBody) == "" || !utf8.ValidString(renderedBody) || utf8.RuneCountInString(renderedBody) > maxReceivableReminderBodyRunes {
		return clients.EmailDispatchContent{}, ErrInvalidInput
	}
	if !strings.Contains(renderedBody, amount) || !strings.Contains(renderedBody, currency) || !strings.Contains(renderedBody, dueOn) {
		return clients.EmailDispatchContent{}, ErrInvalidInput
	}
	return clients.EmailDispatchContent{Subject: renderedSubject, Body: renderedBody}, nil
}

func (s *Service) loadReceivableReminderSettingsTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID) (receivableReminderSettingsRow, bool, error) {
	var row receivableReminderSettingsRow
	err := tx.QueryRowContext(ctx, `SELECT workspace_id, status, subject, body, lawful_basis, revision, approved_by_user_id, approved_at, updated_at
		FROM finance_receivable_reminder_settings WHERE workspace_id=$1`, workspace).Scan(
		&row.WorkspaceID, &row.Status, &row.Subject, &row.Body, &row.LawfulBasis, &row.Revision,
		&row.ApprovedBy, &row.ApprovedAt, &row.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return receivableReminderSettingsRow{}, false, nil
	}
	if err != nil {
		return receivableReminderSettingsRow{}, false, err
	}
	return row, true, nil
}

func (s *Service) receivableReminderManageAccess(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID) (identity.Principal, error) {
	if err := s.receivableAccess(ctx, tx, actor, workspace, "finance_accounts:read"); err != nil {
		return identity.Principal{}, err
	}
	current, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspace, "finance_accounts:update")
	if err != nil {
		return identity.Principal{}, identity.ErrForbidden
	}
	if current.Role != identity.Owner && current.Role != identity.Admin {
		return identity.Principal{}, identity.ErrForbidden
	}
	return current, nil
}

func (s *Service) receivableReminderReadAccess(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID) (identity.Principal, error) {
	if err := s.receivableAccess(ctx, tx, actor, workspace, "finance_accounts:read"); err != nil {
		return identity.Principal{}, err
	}
	current, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspace, "finance_accounts:read")
	if err != nil {
		return identity.Principal{}, identity.ErrForbidden
	}
	if current.Role != identity.Owner && current.Role != identity.Admin {
		return identity.Principal{}, identity.ErrForbidden
	}
	return current, nil
}

func (s *Service) receivableReminderSettingsViewTx(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID) (ReceivableReminderSettingsView, error) {
	_, zone, _, err := s.workspaceReminderContextTx(ctx, tx, workspace)
	if err != nil {
		return ReceivableReminderSettingsView{}, err
	}
	view := ReceivableReminderSettingsView{
		WorkspaceID: int64(workspace), Status: receivableReminderSettingsDisabled,
		TimeZone: zone, CanManage: true,
	}
	row, found, err := s.loadReceivableReminderSettingsTx(ctx, tx, workspace)
	if err != nil {
		return view, err
	}
	if found {
		view.Status = row.Status
		view.Subject = row.Subject
		view.Body = row.Body
		view.LawfulBasis = row.LawfulBasis
		view.Revision = row.Revision
		if row.ApprovedAt.Valid {
			if parsed, parseErr := time.Parse(time.RFC3339Nano, row.ApprovedAt.String); parseErr == nil {
				view.ApprovedAt = &parsed
			}
		}
		if row.ApprovedBy.Valid {
			id := identity.UserID(row.ApprovedBy.Int64)
			view.ApprovedByUserID = &id
		}
	}
	if err := tx.QueryRowContext(ctx, `SELECT
		COALESCE(SUM(CASE WHEN status='pending' THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN status='suppressed' THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN status IN ('unknown','reconciliation') THEN 1 ELSE 0 END),0)
		FROM finance_receivable_reminders WHERE workspace_id=$1`, workspace).Scan(&view.PendingCount, &view.SuppressedCount, &view.UnknownCount); err != nil {
		return view, err
	}
	location, err := time.LoadLocation(zone)
	if err != nil {
		return view, err
	}
	today := s.currentTime().In(location).Format("2006-01-02")
	rows, err := tx.QueryContext(ctx, `SELECT r.id, r.client_id, r.due_on, r.canceled, r.amount_minor, r.currency, COALESCE(c.archived_at,'')<>''
		FROM finance_receivables r JOIN clients c ON c.workspace_id=r.workspace_id AND c.id=r.client_id WHERE r.workspace_id=$1 ORDER BY r.id`, workspace)
	if err != nil {
		return view, err
	}
	var states []receivableReminderState
	for rows.Next() {
		var state receivableReminderState
		if err := rows.Scan(&state.ID, &state.ClientID, &state.DueOn, &state.Canceled, &state.AmountMinor, &state.Currency, &state.ClientArchived); err != nil {
			rows.Close()
			return view, err
		}
		states = append(states, state)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return view, err
	}
	if err := rows.Close(); err != nil {
		return view, err
	}
	for _, state := range states {
		eligible, _, _, err := s.receivableReminderEligibilitySystemTx(ctx, tx, workspace, state, today, view.Status == receivableReminderSettingsApproved)
		if err != nil {
			return view, err
		}
		if eligible {
			view.EligibleCount++
		}
	}
	if err := tx.Commit(); err != nil {
		return view, err
	}
	return view, nil
}

func (s *Service) ReceivableReminderSettings(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID) (ReceivableReminderSettingsView, error) {
	ctx = withReadFeatureAccess(ctx)
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ReceivableReminderSettingsView{}, err
	}
	defer tx.Rollback()
	if _, err := s.receivableReminderReadAccess(ctx, tx, actor, workspace); err != nil {
		return ReceivableReminderSettingsView{}, err
	}
	return s.receivableReminderSettingsViewTx(ctx, tx, actor, workspace)
}

func (s *Service) SaveReceivableReminderSettings(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input ReceivableReminderSettingsInput, audit identity.AuditContext) (ReceivableReminderSettingsView, error) {
	input.Action = strings.TrimSpace(input.Action)
	input.Subject = strings.TrimSpace(input.Subject)
	input.Body = strings.TrimSpace(input.Body)
	input.LawfulBasis = strings.TrimSpace(input.LawfulBasis)
	if input.Action != "approve" && input.Action != "disable" {
		return ReceivableReminderSettingsView{}, ErrInvalidInput
	}
	if input.Action == "approve" && validateReceivableReminderTemplate(input.Subject, input.Body, input.LawfulBasis) != nil {
		return ReceivableReminderSettingsView{}, ErrInvalidInput
	}
	if s.reminderQueue == nil || s.reminderClients == nil {
		return ReceivableReminderSettingsView{}, ErrReceivableReminderUnavailable
	}
	var lastErr error
	for attempt := 0; attempt < 5; attempt++ {
		view, err := s.saveReceivableReminderSettings(ctx, actor, workspace, input, audit)
		if err == nil || !reminderSerializationFailure(err) {
			return view, err
		}
		lastErr = err
	}
	return ReceivableReminderSettingsView{}, lastErr
}

func (s *Service) saveReceivableReminderSettings(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, input ReceivableReminderSettingsInput, audit identity.AuditContext) (ReceivableReminderSettingsView, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ReceivableReminderSettingsView{}, err
	}
	defer tx.Rollback()
	current, err := s.receivableReminderManageAccess(ctx, tx, actor, workspace)
	if err != nil {
		return ReceivableReminderSettingsView{}, err
	}
	existing, found, err := s.loadReceivableReminderSettingsTx(ctx, tx, workspace)
	if err != nil {
		return ReceivableReminderSettingsView{}, err
	}
	revision := int64(0)
	if found {
		revision = existing.Revision
	}
	if input.ExpectedRevision != revision {
		return ReceivableReminderSettingsView{}, ErrConflict
	}
	now := s.currentTime()
	// Lock the workspace row so approval, disable and receivable scheduling serialize.
	var locked int64
	if err := tx.QueryRowContext(ctx, `UPDATE workspaces SET currency_revision=currency_revision WHERE id=$1 RETURNING id`, workspace).Scan(&locked); err != nil {
		return ReceivableReminderSettingsView{}, err
	}
	if input.Action == "approve" {
		approvedAt := now.Format(time.RFC3339Nano)
		if found {
			if _, err := tx.ExecContext(ctx, `UPDATE finance_receivable_reminder_settings SET status='approved', subject=$1, body=$2, lawful_basis=$3, revision=revision+1, approved_by_user_id=$4, approved_at=$5, updated_at=$6 WHERE workspace_id=$7`, input.Subject, input.Body, input.LawfulBasis, actor.UserID, approvedAt, approvedAt, workspace); err != nil {
				return ReceivableReminderSettingsView{}, err
			}
		} else {
			if _, err := tx.ExecContext(ctx, `INSERT INTO finance_receivable_reminder_settings(workspace_id,status,subject,body,lawful_basis,revision,approved_by_user_id,approved_at,updated_at) VALUES($1,'approved',$2,$3,$4,1,$5,$6,$6)`,
				workspace, input.Subject, input.Body, input.LawfulBasis, actor.UserID, approvedAt); err != nil {
				return ReceivableReminderSettingsView{}, err
			}
		}
		rows, err := tx.QueryContext(ctx, `SELECT id FROM finance_receivables WHERE workspace_id=$1 ORDER BY id`, workspace)
		if err != nil {
			return ReceivableReminderSettingsView{}, err
		}
		var ids []ReceivableID
		for rows.Next() {
			var id ReceivableID
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return ReceivableReminderSettingsView{}, err
			}
			ids = append(ids, id)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return ReceivableReminderSettingsView{}, err
		}
		if err := rows.Close(); err != nil {
			return ReceivableReminderSettingsView{}, err
		}
		for _, id := range ids {
			if err := s.syncReceivableReminderTx(ctx, tx, workspace, id); err != nil {
				return ReceivableReminderSettingsView{}, err
			}
		}
		metadata, _ := json.Marshal(map[string]any{"status": "approved", "revision": revision + 1})
		if err := s.recordReminderAuditTx(ctx, tx, current.UserID, current.AuthMethod, workspace, "finance.receivable_reminder_settings.approved", "finance.receivable_reminder_settings.approve", 0, "success", string(metadata), now, audit); err != nil {
			return ReceivableReminderSettingsView{}, err
		}
	} else if found {
		if _, err := tx.ExecContext(ctx, `UPDATE finance_receivable_reminder_settings SET status='disabled', revision=revision+1, updated_at=$1 WHERE workspace_id=$2`, now.Format(time.RFC3339Nano), workspace); err != nil {
			return ReceivableReminderSettingsView{}, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE finance_receivable_reminders SET status='suppressed', reason='reminders-disabled', completed_at=$1, updated_at=$1 WHERE workspace_id=$2 AND status IN ('pending','failed')`, now.Format(time.RFC3339Nano), workspace); err != nil {
			return ReceivableReminderSettingsView{}, err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM background_jobs WHERE workspace_id=$1 AND kind=$2 AND status IN ('pending','running')`, workspace, ReceivableReminderJobKind); err != nil {
			return ReceivableReminderSettingsView{}, err
		}
		metadata, _ := json.Marshal(map[string]any{"status": "disabled", "revision": revision + 1})
		if err := s.recordReminderAuditTx(ctx, tx, current.UserID, current.AuthMethod, workspace, "finance.receivable_reminder_settings.disabled", "finance.receivable_reminder_settings.disable", 0, "success", string(metadata), now, audit); err != nil {
			return ReceivableReminderSettingsView{}, err
		}
	}
	view, err := s.receivableReminderSettingsViewTx(ctx, tx, current, workspace)
	if err != nil {
		return ReceivableReminderSettingsView{}, err
	}
	return view, nil
}

func reminderSerializationFailure(err error) bool {
	var state interface{ SQLState() string }
	if !errors.As(err, &state) {
		return false
	}
	return state.SQLState() == "40001" || state.SQLState() == "40P01"
}

func (s *Service) recordReminderAuditTx(ctx context.Context, tx *sql.Tx, actorID identity.UserID, authMethod string, workspace identity.WorkspaceID, eventType, action string, targetID int64, outcome, metadata string, at time.Time, audit identity.AuditContext) error {
	if actorID == 0 {
		return nil
	}
	if authMethod == "" {
		authMethod = "system"
	}
	return s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
		EventType: eventType, ActorUserID: actorID, AuthMethod: authMethod, WorkspaceID: workspace,
		TargetType: "finance_receivable", TargetKey: targetID, Action: action, Outcome: outcome,
		Metadata: metadata, RequestID: audit.RequestID, SourceAddress: audit.SourceAddress, CreatedAt: at,
	})
}

func (s *Service) receivableReminderStateTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, receivableID ReceivableID) (receivableReminderState, error) {
	var state receivableReminderState
	err := tx.QueryRowContext(ctx, `SELECT r.id, r.client_id, r.due_on, r.canceled, r.amount_minor, r.currency, COALESCE(c.archived_at,'')<>''
		FROM finance_receivables r JOIN clients c ON c.workspace_id=r.workspace_id AND c.id=r.client_id
		WHERE r.workspace_id=$1 AND r.id=$2`, workspace, receivableID).Scan(
		&state.ID, &state.ClientID, &state.DueOn, &state.Canceled, &state.AmountMinor, &state.Currency, &state.ClientArchived)
	if errors.Is(err, sql.ErrNoRows) {
		return state, identity.ErrNotFound
	}
	return state, err
}

func (s *Service) receivableReminderEligibilitySystemTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, state receivableReminderState, today string, settingsApproved bool) (bool, string, int64, error) {
	if !settingsApproved {
		return false, "reminder-settings-required", 0, nil
	}
	if state.DueOn == "" {
		return false, "no-due-date", 0, nil
	}
	if state.Canceled {
		return false, "receivable-canceled", 0, nil
	}
	outstanding, err := receiptOutstandingInTx(ctx, tx, workspace, state.ID, state.AmountMinor, today)
	if errors.Is(err, ErrConflict) {
		return false, "balance-unavailable", 0, nil
	}
	if err != nil {
		return false, "", 0, err
	}
	if outstanding <= 0 {
		return false, "receivable-paid", outstanding, nil
	}
	if err := requireStripeCollectionEvidence(ctx, tx, workspace, state.ID); errors.Is(err, ErrConflict) {
		return false, "balance-unavailable", 0, nil
	} else if err != nil {
		return false, "", 0, err
	}
	if state.ClientArchived {
		return false, "client-archived", outstanding, nil
	}
	return true, "", outstanding, nil
}

func rejectionReason(err error) string {
	text := err.Error()
	if index := strings.Index(text, ":"); index >= 0 && index+1 < len(text) {
		value := strings.TrimSpace(text[index+1:])
		if value != "" && len(value) <= 64 {
			return value
		}
	}
	return "suppressed"
}

func reminderSuppressed(reason string) error {
	return fmt.Errorf("%w: %s", clients.ErrEmailDispatchSuppressed, reason)
}

func (s *Service) syncReceivableReminderTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, receivableID ReceivableID) error {
	state, err := s.receivableReminderStateTx(ctx, tx, workspace, receivableID)
	if errors.Is(err, identity.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	settings, settingsFound, err := s.loadReceivableReminderSettingsTx(ctx, tx, workspace)
	if err != nil {
		return err
	}
	settingsApproved := settingsFound && settings.Status == receivableReminderSettingsApproved && settings.ApprovedBy.Valid && validateReceivableReminderTemplate(settings.Subject, settings.Body, settings.LawfulBasis) == nil
	location, _, _, err := s.workspaceReminderContextTx(ctx, tx, workspace)
	if err != nil {
		return err
	}
	now := s.currentTime()
	today := now.In(location).Format("2006-01-02")
	existing, existingFound, err := s.loadReceivableReminderByReceivableTx(ctx, tx, workspace, receivableID)
	if err != nil {
		return err
	}
	if existingFound {
		switch existing.Status {
		case ReceivableReminderStatusPending:
			eligible, reason, _, eligErr := s.receivableReminderEligibilitySystemTx(ctx, tx, workspace, state, today, settingsApproved)
			if eligErr != nil {
				return eligErr
			}
			if !eligible {
				if !settingsApproved {
					reason = "reminders-disabled"
				}
				if _, err := tx.ExecContext(ctx, `UPDATE finance_receivable_reminders SET status='suppressed', reason=$1, completed_at=$2, updated_at=$2 WHERE workspace_id=$3 AND id=$4 AND status='pending'`, reason, now.Format(time.RFC3339Nano), workspace, existing.ID); err != nil {
					return err
				}
				if _, err := tx.ExecContext(ctx, `DELETE FROM background_jobs WHERE workspace_id=$1 AND kind=$2 AND deduplication_key=$3 AND status IN ('pending','running')`, workspace, ReceivableReminderJobKind, int64(receivableID)); err != nil {
					return err
				}
				return nil
			}
			if state.DueOn != existing.DueOn {
				scheduled, err := nextReceivableReminderTime(state.DueOn, location)
				if err != nil {
					return err
				}
				if _, err := tx.ExecContext(ctx, `UPDATE finance_receivable_reminders SET due_on=$1, scheduled_for=$2, updated_at=$3 WHERE workspace_id=$4 AND id=$5 AND status='pending'`, state.DueOn, scheduled.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano), workspace, existing.ID); err != nil {
					return err
				}
				if err := s.updateReceivableReminderJobTx(ctx, tx, workspace, existing.ID, receivableID, scheduled, now); err != nil {
					return err
				}
			}
			return nil
		case ReceivableReminderStatusFailed:
			eligible, reason, _, eligErr := s.receivableReminderEligibilitySystemTx(ctx, tx, workspace, state, today, settingsApproved)
			if eligErr != nil {
				return eligErr
			}
			if !eligible || state.DueOn != existing.DueOn {
				if !settingsApproved {
					reason = "reminders-disabled"
				} else if eligible && state.DueOn != existing.DueOn {
					reason = "due-date-changed"
				}
				if _, err := tx.ExecContext(ctx, `UPDATE finance_receivable_reminders SET status='suppressed', reason=$1, completed_at=$2, updated_at=$2 WHERE workspace_id=$3 AND id=$4 AND status='failed'`, reason, now.Format(time.RFC3339Nano), workspace, existing.ID); err != nil {
					return err
				}
				if _, err := tx.ExecContext(ctx, `DELETE FROM background_jobs WHERE workspace_id=$1 AND kind=$2 AND deduplication_key=$3 AND status IN ('pending','running')`, workspace, ReceivableReminderJobKind, int64(receivableID)); err != nil {
					return err
				}
			}
			return nil
		default:
			// Accepted, delivered, unknown, suppressed and reconciled work is never revived.
			return nil
		}
	}
	if !settingsApproved {
		return nil
	}
	eligible, _, _, err := s.receivableReminderEligibilitySystemTx(ctx, tx, workspace, state, today, true)
	if err != nil {
		return err
	}
	if !eligible {
		return nil
	}
	scheduled, err := nextReceivableReminderTime(state.DueOn, location)
	if err != nil {
		return err
	}
	requestKey := fmt.Sprintf("receivable-overdue-reminder:%d", receivableID)
	nowText := now.Format(time.RFC3339Nano)
	availability := scheduled
	if availability.Before(now) {
		availability = now
	}
	var reminderID int64
	if err := tx.QueryRowContext(ctx, `INSERT INTO finance_receivable_reminders(workspace_id,receivable_id,client_id,due_on,scheduled_for,status,reason,request_key,created_at,updated_at)
		VALUES($1,$2,$3,$4,$5,'pending','',$6,$7,$7) RETURNING id`, workspace, receivableID, state.ClientID, state.DueOn, scheduled.Format(time.RFC3339Nano), requestKey, nowText).Scan(&reminderID); err != nil {
		return err
	}
	if err := s.enqueueReceivableReminderJobTx(ctx, tx, workspace, reminderID, receivableID, availability); err != nil {
		return err
	}
	return nil
}

func (s *Service) enqueueReceivableReminderJobTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, reminderID int64, receivableID ReceivableID, availability time.Time) error {
	if s.reminderQueue == nil {
		return ErrReceivableReminderUnavailable
	}
	payload, err := json.Marshal(map[string]int64{"reminderId": reminderID, "receivableId": int64(receivableID)})
	if err != nil {
		return err
	}
	return s.reminderQueue.EnqueueTx(ctx, tx, workspace, ReceivableReminderJobKind, int64(receivableID), string(payload), availability)
}

func (s *Service) updateReceivableReminderJobTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, reminderID int64, receivableID ReceivableID, scheduled, now time.Time) error {
	payload, err := json.Marshal(map[string]int64{"reminderId": reminderID, "receivableId": int64(receivableID)})
	if err != nil {
		return err
	}
	availability := scheduled
	if availability.Before(now) {
		availability = now
	}
	result, err := tx.ExecContext(ctx, `UPDATE background_jobs SET payload=$1, status='pending', attempt_count=0, available_at=$2, lease_token=NULL, leased_until=NULL, started_at=NULL, completed_at=NULL, last_error=NULL
		WHERE workspace_id=$3 AND kind=$4 AND deduplication_key=$5`, string(payload), availability.Format(time.RFC3339Nano), workspace, ReceivableReminderJobKind, int64(receivableID))
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return s.enqueueReceivableReminderJobTx(ctx, tx, workspace, reminderID, receivableID, availability)
	}
	return nil
}

func (s *Service) loadReceivableReminderByReceivableTx(ctx context.Context, tx *sql.Tx, workspace identity.WorkspaceID, receivableID ReceivableID) (receivableReminderRow, bool, error) {
	row, err := scanReceivableReminder(tx.QueryRowContext(ctx, `SELECT id, workspace_id, receivable_id, client_id, due_on, scheduled_for, status, reason, dispatch_id, attempt_count, last_attempt_at, completed_at, reconciled_at, reconciled_by_user_id, reconciliation_note, created_at, updated_at
		FROM finance_receivable_reminders WHERE workspace_id=$1 AND receivable_id=$2`, workspace, int64(receivableID)))
	if errors.Is(err, sql.ErrNoRows) {
		return receivableReminderRow{}, false, nil
	}
	if err != nil {
		return receivableReminderRow{}, false, err
	}
	return row, true, nil
}

func scanReceivableReminder(scanner interface{ Scan(...any) error }) (receivableReminderRow, error) {
	var row receivableReminderRow
	err := scanner.Scan(
		&row.ID, &row.WorkspaceID, &row.ReceivableID, &row.ClientID, &row.DueOn, &row.ScheduledFor,
		&row.Status, &row.Reason, &row.DispatchID, &row.AttemptCount, &row.LastAttemptAt, &row.CompletedAt,
		&row.ReconciledAt, &row.ReconciledBy, &row.ReconcileNote, &row.CreatedAt, &row.UpdatedAt)
	return row, err
}

func parseOptionalReminderTime(value sql.NullString) *time.Time {
	if !value.Valid || value.String == "" {
		return nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, value.String)
	if err != nil {
		return nil
	}
	return &parsed
}

func (s *Service) receivableReminderViewTx(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, receivableID ReceivableID, canManage bool) (ReceivableReminderView, error) {
	view := ReceivableReminderView{ReceivableID: receivableID.String()}
	location, _, _, err := s.workspaceReminderContextTx(ctx, tx, workspace)
	if err != nil {
		return view, err
	}
	now := s.currentTime()
	today := now.In(location).Format("2006-01-02")
	base, err := s.receivableReceivableForReminderViewTx(ctx, tx, actor, workspace, receivableID, today)
	if err != nil {
		return view, err
	}
	view.ClientID = base.ClientID
	view.DueOn = base.DueOn
	view.Eligible = base.Status != "canceled" && base.Status != "paid" && base.Status != "unknown" && base.DueOn != ""
	if base.Status == "canceled" {
		view.EligibilityReason = "receivable-canceled"
	} else if base.Status == "paid" {
		view.EligibilityReason = "receivable-paid"
	} else if base.Status == "unknown" || base.ReconciliationRequired {
		view.EligibilityReason = "balance-unavailable"
	} else if base.DueOn == "" {
		view.EligibilityReason = "no-due-date"
	}
	if base.Status == "unknown" || base.ReconciliationRequired {
		view.Eligible = false
	}
	settings, settingsFound, err := s.loadReceivableReminderSettingsTx(ctx, tx, workspace)
	if err != nil {
		return view, err
	}
	approved := settingsFound && settings.Status == receivableReminderSettingsApproved
	if !approved && view.Eligible {
		view.Eligible = false
		view.EligibilityReason = "reminder-settings-required"
	}
	if view.Eligible {
		var clientArchived bool
		if err := tx.QueryRowContext(ctx, `SELECT archived_at IS NOT NULL FROM clients WHERE workspace_id=$1 AND id=$2`, workspace, base.ClientID).Scan(&clientArchived); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return view, err
		}
		if clientArchived {
			view.Eligible = false
			view.EligibilityReason = "client-archived"
		}
	}
	row, found, err := s.loadReceivableReminderByReceivableTx(ctx, tx, workspace, receivableID)
	if err != nil {
		return view, err
	}
	if !found {
		return view, nil
	}
	view.Status = row.Status
	view.Reason = row.Reason
	view.ScheduledFor = parseOptionalReminderTime(sql.NullString{String: row.ScheduledFor, Valid: row.ScheduledFor != ""})
	view.DueOn = row.DueOn
	view.AttemptCount = row.AttemptCount
	view.LastAttemptAt = parseOptionalReminderTime(row.LastAttemptAt)
	view.CompletedAt = parseOptionalReminderTime(row.CompletedAt)
	view.ReconciledAt = parseOptionalReminderTime(row.ReconciledAt)
	view.ReconciliationNote = row.ReconcileNote
	if row.DispatchID.Valid {
		var info receivableReminderDispatchInfo
		err := tx.QueryRowContext(ctx, `SELECT status, first_attempt_at, attempt_count, last_attempt_at, completed_at, last_error FROM client_email_dispatches WHERE workspace_id=$1 AND id=$2`, workspace, row.DispatchID.Int64).Scan(
			&info.Status, &info.FirstAttempt, &info.AttemptCount, &info.LastAttempt, &info.Completed, &info.LastError)
		if err == nil {
			view.AttemptCount = info.AttemptCount
			view.LastAttemptAt = parseOptionalReminderTime(info.LastAttempt)
			view.CompletedAt = parseOptionalReminderTime(info.Completed)
			if info.LastError != "" && view.Reason == "" {
				view.Reason = info.LastError
			}
			if info.Status == "reconciliation" {
				view.ReconciliationRequired = true
				view.Status = ReceivableReminderStatusUnknown
				if view.Reason == "" {
					view.Reason = "reconciliation-required"
				}
			} else if info.Status == "unknown" || info.Status == "dispatching" {
				first := parseOptionalReminderTime(info.FirstAttempt)
				if first != nil && !now.Before(first.Add(receivableReminderRetryWindow)) {
					view.ReconciliationRequired = true
					view.Status = ReceivableReminderStatusUnknown
				}
			}
		} else if !errors.Is(err, sql.ErrNoRows) {
			return view, err
		}
	}
	view.CanReconcile = canManage && view.ReconciliationRequired
	return view, nil
}

func (s *Service) receivableReceivableForReminderViewTx(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspace identity.WorkspaceID, receivableID ReceivableID, today string) (Receivable, error) {
	if err := s.receivableAccess(ctx, tx, actor, workspace, "finance_accounts:read"); err != nil {
		return Receivable{}, err
	}
	r, err := receivableScan(tx.QueryRowContext(ctx, `SELECT `+receivableFields+` FROM finance_receivables WHERE workspace_id=$1 AND id=$2`, workspace, receivableID), today)
	if err != nil {
		return r, err
	}
	scope, err := s.receivableScope(ctx, tx, actor, workspace)
	if err != nil {
		return r, err
	}
	visible, err := receivableRelatedVisible(ctx, tx, scope, r.ClientID, r.EngagementID)
	if err != nil {
		return r, err
	}
	if !visible {
		return r, identity.ErrNotFound
	}
	if err := s.receivableApplyBalance(ctx, tx, actor, workspace, &r); err != nil {
		return r, err
	}
	if err := markReceivableReconciliation(ctx, tx, workspace, &r); err != nil {
		return r, err
	}
	return r, nil
}

func (s *Service) GetReceivableReminder(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, receivableID ReceivableID) (ReceivableReminderView, error) {
	ctx = withReadFeatureAccess(ctx)
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ReceivableReminderView{}, err
	}
	defer tx.Rollback()
	canManage := false
	if current, manageErr := s.receivableReminderManageAccess(ctx, tx, actor, workspace); manageErr == nil && current.UserID != 0 {
		canManage = true
	} else if manageErr != nil && !errors.Is(manageErr, identity.ErrForbidden) {
		return ReceivableReminderView{}, manageErr
	}
	view, err := s.receivableReminderViewTx(ctx, tx, actor, workspace, receivableID, canManage)
	if err != nil {
		return ReceivableReminderView{}, err
	}
	if view.Eligible && view.Status == ReceivableReminderStatusPending && s.reminderClients != nil {
		address, reason, err := s.reminderClients.ReceivableReminderRecipientTx(ctx, tx, actor, workspace, clients.ClientID(view.ClientID), s.currentTime())
		if err == nil {
			view.Recipient, view.RecipientReason = address, reason
		} else if !errors.Is(err, identity.ErrForbidden) && !errors.Is(err, identity.ErrNotFound) {
			return ReceivableReminderView{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return ReceivableReminderView{}, err
	}
	return view, nil
}

func (s *Service) ListClientReceivableReminders(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, clientID int64) ([]ReceivableReminderView, error) {
	ctx = withReadFeatureAccess(ctx)
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := s.receivableAccess(ctx, tx, actor, workspace, "finance_accounts:read"); err != nil {
		return nil, err
	}
	scope, err := s.receivableScope(ctx, tx, actor, workspace)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT r.id FROM finance_receivables r WHERE r.workspace_id=$1 AND r.client_id=$7 AND `+receivableVisible+` ORDER BY r.id DESC LIMIT 100`, append(scope, clientID)...)
	if err != nil {
		return nil, err
	}
	var ids []ReceivableID
	for rows.Next() {
		var id ReceivableID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	canManage := false
	if current, manageErr := s.receivableReminderManageAccess(ctx, tx, actor, workspace); manageErr == nil && current.UserID != 0 {
		canManage = true
	} else if manageErr != nil && !errors.Is(manageErr, identity.ErrForbidden) {
		return nil, manageErr
	}
	result := make([]ReceivableReminderView, 0, len(ids))
	for _, id := range ids {
		view, err := s.receivableReminderViewTx(ctx, tx, actor, workspace, id, canManage)
		if errors.Is(err, identity.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		result = append(result, view)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

// ReceivableReminderHandler delivers one automatic overdue reminder through the
// shared client email dispatch boundary. Every attempt rechecks the current
// neighbor state, authorized outstanding balance, settings approval and lawful
// basis, actor authority, verified address and recorded operational withdrawal
// inside the dispatch transaction.
func (s *Service) ReceivableReminderHandler() jobs.Handler {
	return func(ctx context.Context, job jobs.Job) error {
		var payload struct {
			ReminderID   int64 `json:"reminderId"`
			ReceivableID int64 `json:"receivableId"`
		}
		if err := json.Unmarshal([]byte(job.Payload), &payload); err != nil || payload.ReminderID <= 0 || payload.ReceivableID <= 0 {
			return jobs.Failure{Category: "invalid-receivable-reminder"}
		}
		if s.reminderClients == nil {
			return jobs.Failure{Category: "email-delivery"}
		}
		requestKey := fmt.Sprintf("receivable-overdue-reminder:%d", payload.ReceivableID)
		request := clients.EmailDispatchRequest{
			WorkspaceID:   job.WorkspaceID,
			Purpose:       clients.EmailDispatchPurposeOperational,
			Template:      clients.EmailDispatchTemplateReceivableReminder,
			SourceType:    "finance_receivable",
			SourceID:      payload.ReceivableID,
			SourceVersion: fmt.Sprintf("%d", payload.ReminderID),
			RequestKey:    requestKey,
			ResolveClientID: func(ctx context.Context, tx *sql.Tx) (clients.ClientID, error) {
				var clientID int64
				err := tx.QueryRowContext(ctx, `SELECT client_id FROM finance_receivables WHERE workspace_id=$1 AND id=$2`, job.WorkspaceID, payload.ReceivableID).Scan(&clientID)
				if errors.Is(err, sql.ErrNoRows) {
					return 0, nil
				}
				if err != nil {
					return 0, err
				}
				return clients.ClientID(clientID), nil
			},
			Admit: func(ctx context.Context, tx *sql.Tx, snapshot clients.EmailDispatchSnapshot) (clients.EmailDispatchContent, error) {
				return s.admitReceivableReminderTx(ctx, tx, job, payload.ReminderID, payload.ReceivableID, snapshot)
			},
		}
		record, err := s.reminderClients.DeliverClientEmail(ctx, request)
		if err != nil {
			if errors.Is(err, clients.ErrEmailDispatchLeaseLost) {
				return nil
			}
			if errors.Is(err, clients.ErrEmailDispatchSuppressed) {
				if record.ID != "" {
					if syncErr := s.syncReceivableReminderFromDispatch(ctx, job.WorkspaceID, payload.ReminderID, payload.ReceivableID, record, "suppressed", ""); syncErr != nil {
						return syncErr
					}
				} else if syncErr := s.suppressReceivableReminder(ctx, job.WorkspaceID, payload.ReminderID, "receivable-unavailable"); syncErr != nil {
					return syncErr
				}
				return nil
			}
			if record.ID != "" {
				if syncErr := s.syncReceivableReminderFromDispatch(ctx, job.WorkspaceID, payload.ReminderID, payload.ReceivableID, record, "", ""); syncErr != nil {
					return syncErr
				}
			}
			if errors.Is(err, clients.ErrEmailDispatchDelivery) {
				return jobs.Failure{Category: "email-delivery"}
			}
			return err
		}
		if err := s.syncReceivableReminderFromDispatch(ctx, job.WorkspaceID, payload.ReminderID, payload.ReceivableID, record, "", ""); err != nil {
			return err
		}
		return nil
	}
}

func (s *Service) admitReceivableReminderTx(ctx context.Context, tx *sql.Tx, job jobs.Job, reminderID, receivableID int64, snapshot clients.EmailDispatchSnapshot) (clients.EmailDispatchContent, error) {
	result, err := tx.ExecContext(ctx, `UPDATE background_jobs SET status=status WHERE id=$1 AND workspace_id=$2 AND status='running' AND lease_token=$3`, job.ID, job.WorkspaceID, job.LeaseToken)
	if err != nil {
		return clients.EmailDispatchContent{}, err
	}
	if n, err := result.RowsAffected(); err != nil {
		return clients.EmailDispatchContent{}, err
	} else if n != 1 {
		return clients.EmailDispatchContent{}, clients.ErrEmailDispatchLeaseLost
	}
	var reminderStatus, reminderDue string
	err = tx.QueryRowContext(ctx, `UPDATE finance_receivable_reminders SET updated_at=updated_at WHERE workspace_id=$1 AND id=$2 AND receivable_id=$3 RETURNING status, due_on`, job.WorkspaceID, reminderID, receivableID).Scan(&reminderStatus, &reminderDue)
	if errors.Is(err, sql.ErrNoRows) {
		return clients.EmailDispatchContent{}, reminderSuppressed("reminder-unavailable")
	}
	if err != nil {
		return clients.EmailDispatchContent{}, err
	}
	switch reminderStatus {
	case ReceivableReminderStatusPending, ReceivableReminderStatusFailed, ReceivableReminderStatusUnknown:
	default:
		return clients.EmailDispatchContent{}, reminderSuppressed("reminder-already-completed")
	}
	for _, feature := range []string{"clients", "transactions", "finance"} {
		available, err := s.auth.FeatureAvailableInTx(ctx, tx, job.WorkspaceID, feature)
		if err != nil {
			return clients.EmailDispatchContent{}, err
		}
		if !available {
			return clients.EmailDispatchContent{}, reminderSuppressed("feature-unavailable")
		}
	}
	settings, found, err := s.loadReceivableReminderSettingsTx(ctx, tx, job.WorkspaceID)
	if err != nil {
		return clients.EmailDispatchContent{}, err
	}
	if !found || settings.Status != receivableReminderSettingsApproved {
		return clients.EmailDispatchContent{}, reminderSuppressed("reminders-disabled")
	}
	if !settings.ApprovedBy.Valid || validateReceivableReminderTemplate(settings.Subject, settings.Body, settings.LawfulBasis) != nil {
		return clients.EmailDispatchContent{}, reminderSuppressed("settings-invalid")
	}
	approverID := identity.UserID(settings.ApprovedBy.Int64)
	approver := identity.Principal{UserID: approverID, WorkspaceID: job.WorkspaceID, AuthMethod: "session"}
	current, err := s.auth.AuthorizePrincipalInTx(ctx, tx, approver, job.WorkspaceID, "finance_accounts:update")
	if err != nil {
		return clients.EmailDispatchContent{}, reminderSuppressed("authority-revoked")
	}
	if current.Role != identity.Owner && current.Role != identity.Admin {
		return clients.EmailDispatchContent{}, reminderSuppressed("authority-revoked")
	}
	for _, permission := range []identity.Permission{
		"finance_accounts:read", "clients:read", "engagements:read", "transactions:read",
		"currencies:read", "communication_preferences:create",
	} {
		if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, approver, job.WorkspaceID, permission); err != nil {
			return clients.EmailDispatchContent{}, reminderSuppressed("authority-revoked")
		}
	}
	location, _, locale, err := s.workspaceReminderContextTx(ctx, tx, job.WorkspaceID)
	if err != nil {
		return clients.EmailDispatchContent{}, err
	}
	now := s.currentTime()
	today := now.In(location).Format("2006-01-02")
	receivable, err := receivableScan(tx.QueryRowContext(ctx, `SELECT `+receivableFields+` FROM finance_receivables WHERE workspace_id=$1 AND id=$2`, job.WorkspaceID, receivableID), today)
	if errors.Is(err, identity.ErrNotFound) {
		return clients.EmailDispatchContent{}, reminderSuppressed("receivable-unavailable")
	}
	if err != nil {
		return clients.EmailDispatchContent{}, err
	}
	scope, err := s.receivableScope(ctx, tx, current, job.WorkspaceID)
	if err != nil {
		return clients.EmailDispatchContent{}, err
	}
	visible, err := receivableRelatedVisible(ctx, tx, scope, receivable.ClientID, receivable.EngagementID)
	if err != nil {
		return clients.EmailDispatchContent{}, err
	}
	if !visible {
		return clients.EmailDispatchContent{}, reminderSuppressed("authority-revoked")
	}
	if err := s.receivableApplyBalance(ctx, tx, current, job.WorkspaceID, &receivable); errors.Is(err, identity.ErrNotFound) || errors.Is(err, identity.ErrForbidden) {
		return clients.EmailDispatchContent{}, reminderSuppressed("authority-revoked")
	} else if err != nil {
		return clients.EmailDispatchContent{}, err
	}
	if err := markReceivableReconciliation(ctx, tx, job.WorkspaceID, &receivable); err != nil {
		return clients.EmailDispatchContent{}, err
	}
	if receivable.ReconciliationRequired {
		return clients.EmailDispatchContent{}, reminderSuppressed("balance-unavailable")
	}
	if receivable.Status == "canceled" {
		return clients.EmailDispatchContent{}, reminderSuppressed("receivable-canceled")
	}
	if receivable.Status == "paid" || receivable.OutstandingMinor <= 0 {
		return clients.EmailDispatchContent{}, reminderSuppressed("receivable-paid")
	}
	if receivable.DueOn == "" {
		return clients.EmailDispatchContent{}, reminderSuppressed("due-date-missing")
	}
	if receivable.DueOn != reminderDue {
		return clients.EmailDispatchContent{}, reminderSuppressed("due-date-changed")
	}
	if receivable.DueOn >= today {
		return clients.EmailDispatchContent{}, reminderSuppressed("not-overdue")
	}
	content, err := renderReceivableReminderContent(settings.Subject, settings.Body, snapshot.Client.DisplayName, receivable.OutstandingMinor, receivable.Currency, receivable.DueOn, locale)
	if errors.Is(err, ErrInvalidInput) {
		return clients.EmailDispatchContent{}, reminderSuppressed("template-invalid")
	}
	if err != nil {
		return clients.EmailDispatchContent{}, err
	}
	return content, nil
}

func (s *Service) syncReceivableReminderFromDispatch(ctx context.Context, workspace identity.WorkspaceID, reminderID, receivableID int64, record clients.EmailDispatch, forcedStatus, forcedReason string) error {
	status := forcedStatus
	reason := forcedReason
	if status == "" {
		switch record.Status {
		case clients.EmailDispatchStatusAccepted:
			status = ReceivableReminderStatusAccepted
		case clients.EmailDispatchStatusDelivered:
			status = ReceivableReminderStatusDelivered
		case clients.EmailDispatchStatusSuppressed, clients.EmailDispatchStatusCanceled:
			status = ReceivableReminderStatusSuppressed
		case clients.EmailDispatchStatusFailed:
			status = ReceivableReminderStatusFailed
		case clients.EmailDispatchStatusReconciliation:
			status = ReceivableReminderStatusUnknown
			reason = "reconciliation-required"
		case clients.EmailDispatchStatusUnknown, clients.EmailDispatchStatusDispatching:
			status = ReceivableReminderStatusUnknown
		default:
			status = ReceivableReminderStatusPending
		}
	}
	if reason == "" {
		reason = record.LastError
	}
	if status == ReceivableReminderStatusUnknown && record.Status == clients.EmailDispatchStatusReconciliation {
		reason = "reconciliation-required"
	}
	if status == ReceivableReminderStatusSuppressed && reason == "" {
		reason = "suppressed"
	}
	var dispatchID any
	if record.ID != "" {
		parsed, parseErr := strconv.ParseInt(record.ID, 10, 64)
		if parseErr != nil {
			return parseErr
		}
		dispatchID = parsed
	}
	for attempt := 0; attempt < 5; attempt++ {
		tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
		if err != nil {
			return err
		}
		now := s.currentTime().Format(time.RFC3339Nano)
		var completed any
		if status == ReceivableReminderStatusSuppressed || status == ReceivableReminderStatusAccepted || status == ReceivableReminderStatusDelivered {
			completed = now
		}
		result, err := tx.ExecContext(ctx, `UPDATE finance_receivable_reminders SET status=$1, reason=$2, dispatch_id=$3, attempt_count=$4, last_attempt_at=COALESCE($5, last_attempt_at), completed_at=COALESCE($6, completed_at), updated_at=$7
			WHERE workspace_id=$8 AND id=$9 AND receivable_id=$10`,
			status, reason, dispatchID, record.AttemptCount, nullableReminderTime(record.LastAttemptAt), completed, now, workspace, reminderID, receivableID)
		if err == nil {
			var rows int64
			rows, err = result.RowsAffected()
			if err == nil && rows > 0 {
				var approvedBy sql.NullInt64
				if auditErr := tx.QueryRowContext(ctx, `SELECT approved_by_user_id FROM finance_receivable_reminder_settings WHERE workspace_id=$1`, workspace).Scan(&approvedBy); auditErr != nil && !errors.Is(auditErr, sql.ErrNoRows) {
					_ = tx.Rollback()
					return auditErr
				}
				metadata, _ := json.Marshal(map[string]any{"reminderId": reminderID, "receivableId": receivableID, "status": status, "reason": reason})
				if recordErr := s.recordReminderAuditTx(ctx, tx, identity.UserID(approvedBy.Int64), "system", workspace, "finance.receivable_reminder.outcome", "finance.receivable_reminder.dispatch", receivableID, status, string(metadata), s.currentTime(), identity.AuditContext{}); recordErr != nil {
					_ = tx.Rollback()
					return recordErr
				}
				err = tx.Commit()
			} else {
				_ = tx.Rollback()
			}
			if err == nil && rows > 0 {
				return nil
			}
			if err == nil {
				return nil
			}
		} else {
			_ = tx.Rollback()
		}
		if !reminderSerializationFailure(err) {
			return err
		}
		var state interface{ SQLState() string }
		if err != nil && errors.As(err, &state) && state.SQLState() == "23505" {
			continue
		}
	}
	return ErrConflict
}

func nullableReminderTime(value *time.Time) any {
	if value == nil {
		return nil
	}
	return value.UTC().Format(time.RFC3339Nano)
}

func (s *Service) suppressReceivableReminder(ctx context.Context, workspace identity.WorkspaceID, reminderID int64, reason string) error {
	now := s.currentTime().Format(time.RFC3339Nano)
	_, err := s.db.ExecContext(ctx, `UPDATE finance_receivable_reminders SET status='suppressed', reason=$1, completed_at=$2, updated_at=$2 WHERE workspace_id=$3 AND id=$4 AND status IN ('pending','failed','unknown')`, reason, now, workspace, reminderID)
	return err
}

func (s *Service) ReconcileReceivableReminder(ctx context.Context, actor identity.Principal, workspace identity.WorkspaceID, receivableID ReceivableID, input ReceivableReminderReconcileInput, audit identity.AuditContext) (ReceivableReminderView, error) {
	input.Note = strings.TrimSpace(input.Note)
	if receivableID <= 0 || !input.Confirmed || input.Note == "" || !utf8.ValidString(input.Note) || utf8.RuneCountInString(input.Note) > 1000 {
		return ReceivableReminderView{}, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ReceivableReminderView{}, err
	}
	defer tx.Rollback()
	current, err := s.receivableReminderManageAccess(ctx, tx, actor, workspace)
	if err != nil {
		return ReceivableReminderView{}, err
	}
	row, found, err := s.loadReceivableReminderByReceivableTx(ctx, tx, workspace, receivableID)
	if err != nil {
		return ReceivableReminderView{}, err
	}
	if !found {
		return ReceivableReminderView{}, identity.ErrNotFound
	}
	if !row.DispatchID.Valid {
		return ReceivableReminderView{}, ErrConflict
	}
	var dispatchStatus, firstAttempt string
	var reconciliationDue bool
	err = tx.QueryRowContext(ctx, `SELECT status, COALESCE(first_attempt_at,'') FROM client_email_dispatches WHERE workspace_id=$1 AND id=$2`, workspace, row.DispatchID.Int64).Scan(&dispatchStatus, &firstAttempt)
	if err != nil {
		return ReceivableReminderView{}, err
	}
	if dispatchStatus == "reconciliation" {
		reconciliationDue = true
	} else if dispatchStatus == "unknown" || dispatchStatus == "dispatching" || dispatchStatus == "failed" {
		first, parseErr := time.Parse(time.RFC3339Nano, firstAttempt)
		reconciliationDue = parseErr == nil && !s.currentTime().Before(first.Add(receivableReminderRetryWindow))
	}
	if !reconciliationDue {
		return ReceivableReminderView{}, ErrConflict
	}
	now := s.currentTime()
	nowText := now.Format(time.RFC3339Nano)
	result, err := tx.ExecContext(ctx, `UPDATE client_email_dispatches SET status='canceled', last_error='reconciled-not-sent', updated_at=$1, completed_at=$2 WHERE workspace_id=$3 AND id=$4 AND status IN ('reconciliation','unknown','dispatching','failed')`, nowText, nowText, workspace, row.DispatchID.Int64)
	if err != nil {
		return ReceivableReminderView{}, err
	}
	if n, err := result.RowsAffected(); err != nil {
		return ReceivableReminderView{}, err
	} else if n != 1 {
		return ReceivableReminderView{}, ErrConflict
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO client_email_dispatch_events (workspace_id, dispatch_id, kind, status, detail, created_at) VALUES($1,$2,'outcome','canceled','reconciled-not-sent',$3)`, workspace, row.DispatchID.Int64, nowText); err != nil {
		return ReceivableReminderView{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE finance_receivable_reminders SET status='suppressed', reason='reconciled-not-sent', reconciled_at=$1, reconciled_by_user_id=$2, reconciliation_note=$3, completed_at=COALESCE(completed_at,$1), updated_at=$1 WHERE workspace_id=$4 AND id=$5`,
		nowText, current.UserID, input.Note, workspace, row.ID); err != nil {
		return ReceivableReminderView{}, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM background_jobs WHERE workspace_id=$1 AND kind=$2 AND deduplication_key=$3 AND status IN ('pending','running')`, workspace, ReceivableReminderJobKind, int64(receivableID)); err != nil {
		return ReceivableReminderView{}, err
	}
	metadata, _ := json.Marshal(map[string]any{"reminderId": row.ID})
	if err := s.recordReminderAuditTx(ctx, tx, current.UserID, current.AuthMethod, workspace, "finance.receivable_reminder.reconciled", "finance.receivable_reminder.reconcile", int64(receivableID), "success", string(metadata), now, audit); err != nil {
		return ReceivableReminderView{}, err
	}
	view, err := s.receivableReminderViewTx(ctx, tx, current, workspace, receivableID, true)
	if err != nil {
		return ReceivableReminderView{}, err
	}
	if err := tx.Commit(); err != nil {
		return ReceivableReminderView{}, err
	}
	return view, nil
}
