package clients

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

const (
	OutboundMessageChannelEmail = "email"

	EmailDispatchTemplateOutboundOperational = "client-outbound-message-operational"
	EmailDispatchTemplateOutboundPromotional = "client-outbound-message-promotional"

	outboundMessageSourceType          = "client_outbound_message"
	outboundMessageDispatchKeyPrefix   = "client-message:"
	maxOutboundSubjectRunes            = 200
	maxOutboundBodyRunes               = 2000
	maxOutboundRequestKeyBytes         = 128
	maxOutboundReconciliationNoteRunes = 1000
)

var (
	// ErrOutboundMessageBlocked means current permission, contact, authority or
	// a pending ambiguous send prevents a new message.
	ErrOutboundMessageBlocked = errors.New("outbound message blocked")
	// ErrOutboundMessageConflict means a request key already names a different message.
	ErrOutboundMessageConflict = errors.New("outbound message request key conflicts with an earlier message")
	// ErrOutboundMessageNotReconcilable means the dispatch is not awaiting manual reconciliation.
	ErrOutboundMessageNotReconcilable = errors.New("outbound message is not awaiting reconciliation")
	// ErrOutboundMessageUnavailable means the dispatch worker queue is not configured.
	ErrOutboundMessageUnavailable = errors.New("outbound message dispatch is unavailable")
)

// OutboundMessageBlockedError carries the eligibility or pending-send reason.
type OutboundMessageBlockedError struct {
	Reason string
}

func (e *OutboundMessageBlockedError) Error() string {
	return "outbound message blocked: " + e.Reason
}

func (e *OutboundMessageBlockedError) Unwrap() error { return ErrOutboundMessageBlocked }

type OutboundMessage struct {
	ID                    string     `json:"id"`
	ClientID              string     `json:"clientId"`
	Purpose               string     `json:"purpose"`
	Channel               string     `json:"channel"`
	RecipientAddress      string     `json:"recipientAddress"`
	Subject               string     `json:"subject"`
	Body                  string     `json:"body"`
	GrantVersion          int64      `json:"grantVersion"`
	DispatchID            string     `json:"dispatchId"`
	Status                string     `json:"status"`
	AttemptCount          int        `json:"attemptCount"`
	LastError             string     `json:"lastError"`
	ProviderMessageID     string     `json:"providerMessageId"`
	CreatedAt             time.Time  `json:"createdAt"`
	UpdatedAt             time.Time  `json:"updatedAt"`
	FirstAttemptAt        *time.Time `json:"firstAttemptAt"`
	LastAttemptAt         *time.Time `json:"lastAttemptAt"`
	CompletedAt           *time.Time `json:"completedAt"`
	ReconciliationDue     bool       `json:"reconciliationDue"`
	ReconciledAt          *time.Time `json:"reconciledAt"`
	ReconciliationOutcome string     `json:"reconciliationOutcome"`
	ReconciliationNote    string     `json:"reconciliationNote"`
}

type OutboundMessageClient struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
	Email       string `json:"email"`
	Archived    bool   `json:"archived"`
}

type OutboundMessagePurposeState struct {
	Purpose       string                   `json:"purpose"`
	Current       *CommunicationPreference `json:"current"`
	Eligible      bool                     `json:"eligible"`
	Reason        string                   `json:"reason"`
	Blocked       bool                     `json:"blocked"`
	BlockedReason string                   `json:"blockedReason"`
}

type OutboundMessageBlock struct {
	ID               string     `json:"id"`
	Purpose          string     `json:"purpose"`
	Subject          string     `json:"subject"`
	RecipientAddress string     `json:"recipientAddress"`
	Status           string     `json:"status"`
	LastError        string     `json:"lastError"`
	AttemptCount     int        `json:"attemptCount"`
	CreatedAt        time.Time  `json:"createdAt"`
	FirstAttemptAt   *time.Time `json:"firstAttemptAt"`
	Reason           string     `json:"reason"`
	CanReconcile     bool       `json:"canReconcile"`
}

type OutboundMessageComposeContext struct {
	Client             OutboundMessageClient         `json:"client"`
	Channel            string                        `json:"channel"`
	Verified           bool                          `json:"verified"`
	VerificationMethod string                        `json:"verificationMethod"`
	VerifiedAt         *time.Time                    `json:"verifiedAt"`
	ChallengeState     string                        `json:"challengeState"`
	Purposes           []OutboundMessagePurposeState `json:"purposes"`
	CanSend            bool                          `json:"canSend"`
	Blocking           []OutboundMessageBlock        `json:"blocking"`
}

type OutboundMessageInput struct {
	Purpose    string
	Channel    string
	Subject    string
	Body       string
	RequestKey string
	Confirmed  bool
}

type OutboundMessageReconcileInput struct {
	Note      string
	Confirmed bool
}

type outboundMessageRecord struct {
	OutboundMessage
	IDInt         int64
	ClientIDInt   ClientID
	DispatchIDInt int64
}

const outboundMessageColumns = `m.id, m.client_id, m.purpose, m.channel, m.recipient_address, m.subject, m.body, m.grant_version, m.dispatch_id, m.reconciled_at, m.reconciliation_outcome, m.reconciliation_note, m.created_at, d.status, d.attempt_count, d.last_error, d.provider_message_id, d.updated_at, d.first_attempt_at, d.last_attempt_at, d.completed_at`

const outboundMessageFrom = ` FROM client_outbound_messages m JOIN client_email_dispatches d ON d.id = m.dispatch_id AND d.workspace_id = m.workspace_id`

func validateOutboundMessageInput(input OutboundMessageInput) error {
	if (input.Purpose != EmailDispatchPurposeOperational && input.Purpose != EmailDispatchPurposePromotional) ||
		input.Channel != OutboundMessageChannelEmail || !input.Confirmed {
		return ErrInvalidInput
	}
	if input.RequestKey == "" || strings.TrimSpace(input.RequestKey) != input.RequestKey || len(input.RequestKey) > maxOutboundRequestKeyBytes || !utf8.ValidString(input.RequestKey) {
		return ErrInvalidInput
	}
	if strings.TrimSpace(input.Subject) == "" || strings.ContainsAny(input.Subject, "\r\n") ||
		!utf8.ValidString(input.Subject) || utf8.RuneCountInString(input.Subject) > maxOutboundSubjectRunes {
		return ErrInvalidInput
	}
	if strings.TrimSpace(input.Body) == "" || !utf8.ValidString(input.Body) || utf8.RuneCountInString(input.Body) > maxOutboundBodyRunes {
		return ErrInvalidInput
	}
	return nil
}

// OutboundMessageComposeContext returns the current recipient, channel,
// verification, purpose permission and blocking-send state for a compose page.
func (s *Service) OutboundMessageComposeContext(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID ClientID) (OutboundMessageComposeContext, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return OutboundMessageComposeContext{}, err
	}
	defer tx.Rollback()
	client, err := s.preferenceClient(ctx, tx, actor, workspaceID, clientID, "communication_preferences:read")
	if err != nil {
		return OutboundMessageComposeContext{}, err
	}
	createPlan, planErr := s.auth.PlanResourceAccessInTx(ctx, tx, actor, workspaceID, "communication_preferences:create")
	canSend := planErr == nil && createPlan.Allows(clientAttributes(client))
	readMembers, _ := s.clientOutputAccess(ctx, tx, actor, workspaceID)
	now := s.now().UTC()
	verification, err := s.emailVerificationStatusTx(ctx, tx, workspaceID, clientID, client.Email)
	if err != nil {
		return OutboundMessageComposeContext{}, err
	}
	result := OutboundMessageComposeContext{
		Client: OutboundMessageClient{
			ID: client.ID.String(), DisplayName: client.DisplayName, Email: client.Email, Archived: client.ArchivedAt != nil,
		},
		Channel:            OutboundMessageChannelEmail,
		Verified:           verification.Verified,
		VerificationMethod: verification.Method,
		VerifiedAt:         verification.VerifiedAt,
		ChallengeState:     verification.ChallengeState,
		CanSend:            canSend,
		Purposes:           make([]OutboundMessagePurposeState, 0, 2),
		Blocking:           make([]OutboundMessageBlock, 0),
	}
	for _, purpose := range []string{EmailDispatchPurposeOperational, EmailDispatchPurposePromotional} {
		current, err := s.latestCommunicationPreferenceTx(ctx, tx, workspaceID, clientID, purpose, actor, readMembers)
		if err != nil {
			return OutboundMessageComposeContext{}, err
		}
		template := EmailDispatchTemplateOutboundOperational
		if purpose == EmailDispatchPurposePromotional {
			template = EmailDispatchTemplateOutboundPromotional
		}
		_, reason, err := s.emailDispatchSnapshotTx(ctx, tx, workspaceID, clientID, client, purpose, template, now)
		if err != nil {
			return OutboundMessageComposeContext{}, err
		}
		blocks, blockReason, err := s.outboundMessageBlocksTx(ctx, tx, workspaceID, clientID, purpose, now, false)
		if err != nil {
			return OutboundMessageComposeContext{}, err
		}
		result.Blocking = append(result.Blocking, blocks...)
		result.Purposes = append(result.Purposes, OutboundMessagePurposeState{
			Purpose: purpose, Current: current, Eligible: reason == "", Reason: reason,
			Blocked: len(blocks) > 0, BlockedReason: blockReason,
		})
	}
	if err := tx.Commit(); err != nil {
		return OutboundMessageComposeContext{}, err
	}
	return result, nil
}

func (s *Service) latestCommunicationPreferenceTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, clientID ClientID, purpose string, actor identity.Principal, readMembers bool) (*CommunicationPreference, error) {
	var event CommunicationPreference
	var author sql.NullInt64
	var created string
	err := s.queryRow(ctx, tx, `SELECT id, actor_id, purpose, channel, decision, source, policy_version, wording, address, created_at FROM client_communication_preference_events WHERE workspace_id = ? AND client_id = ? AND purpose = ? AND channel = 'email' ORDER BY id DESC LIMIT 1`, workspaceID, clientID, purpose).Scan(&event.Version, &author, &event.Purpose, &event.Channel, &event.Decision, &event.Source, &event.PolicyVersion, &event.Wording, &event.Address, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	event.ClientID = clientID
	if author.Valid && (readMembers || identity.UserID(author.Int64) == actor.UserID) {
		id := identity.UserID(author.Int64)
		event.ActorID = &id
	}
	if event.CreatedAt, err = parseTime(created); err != nil {
		return nil, err
	}
	return &event, nil
}

func (s *Service) emailVerificationStatusTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, clientID ClientID, email string) (EmailVerificationStatus, error) {
	var historyEmail, method, created string
	err := s.queryRow(ctx, tx, `SELECT email, method, created_at FROM client_email_verification_history WHERE workspace_id = ? AND client_id = ? ORDER BY id DESC LIMIT 1`, workspaceID, clientID).Scan(&historyEmail, &method, &created)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (email == "" || historyEmail != email || method == "address_changed")) {
		return s.unverifiedEmailStatus(ctx, tx, workspaceID, clientID, email)
	}
	if err != nil {
		return EmailVerificationStatus{}, err
	}
	at, err := time.Parse(emailVerificationTimeLayout, created)
	if err != nil {
		return EmailVerificationStatus{}, err
	}
	return EmailVerificationStatus{Verified: true, Method: method, VerifiedAt: &at}, nil
}

// SendOutboundMessage validates a reviewed staff message, rechecks authority,
// current contact verification and promotional consent or approved operational
// eligibility, then queues one serialized dispatch through the shared email
// boundary with a stable request key.
func (s *Service) SendOutboundMessage(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID ClientID, input OutboundMessageInput, audit identity.AuditContext) (OutboundMessage, bool, error) {
	if clientID == 0 || validateOutboundMessageInput(input) != nil {
		return OutboundMessage{}, false, ErrInvalidInput
	}
	if s.emailDispatchQueue == nil {
		return OutboundMessage{}, false, ErrOutboundMessageUnavailable
	}
	var lastErr error
	for attempt := 0; attempt < 5; attempt++ {
		message, created, err := s.sendOutboundMessageOnce(ctx, actor, workspaceID, clientID, input, audit)
		if err == nil || !serializationFailure(err) {
			return message, created, err
		}
		lastErr = err
	}
	return OutboundMessage{}, false, lastErr
}

func (s *Service) sendOutboundMessageOnce(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID ClientID, input OutboundMessageInput, audit identity.AuditContext) (OutboundMessage, bool, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return OutboundMessage{}, false, err
	}
	defer tx.Rollback()
	if err := s.admitMutation(ctx, tx, workspaceID); err != nil {
		return OutboundMessage{}, false, err
	}
	if _, err := s.preferenceClient(ctx, tx, actor, workspaceID, clientID, "communication_preferences:create"); err != nil {
		return OutboundMessage{}, false, err
	}
	if err := s.lockClientTx(ctx, tx, workspaceID, clientID); err != nil {
		return OutboundMessage{}, false, err
	}
	client, err := s.get(ctx, tx, workspaceID, clientID)
	if err != nil {
		return OutboundMessage{}, false, err
	}
	now := s.now().UTC()
	existing, found, err := s.loadOutboundMessageByRequestKeyTx(ctx, tx, workspaceID, input.RequestKey, now)
	if err != nil {
		return OutboundMessage{}, false, err
	}
	if found {
		if existing.ClientIDInt != clientID || existing.Purpose != input.Purpose || existing.Channel != input.Channel ||
			existing.Subject != input.Subject || existing.Body != input.Body {
			return OutboundMessage{}, false, ErrOutboundMessageConflict
		}
		if err := tx.Commit(); err != nil {
			return OutboundMessage{}, false, err
		}
		return existing.OutboundMessage, false, nil
	}
	template := EmailDispatchTemplateOutboundOperational
	if input.Purpose == EmailDispatchPurposePromotional {
		template = EmailDispatchTemplateOutboundPromotional
	}
	snapshot, reason, err := s.emailDispatchSnapshotTx(ctx, tx, workspaceID, clientID, client, input.Purpose, template, now)
	if err != nil {
		return OutboundMessage{}, false, err
	}
	if reason != "" {
		return OutboundMessage{}, false, &OutboundMessageBlockedError{Reason: reason}
	}
	_, blockReason, err := s.outboundMessageBlocksTx(ctx, tx, workspaceID, clientID, input.Purpose, now, true)
	if err != nil {
		return OutboundMessage{}, false, err
	}
	if blockReason != "" {
		if err := tx.Commit(); err != nil {
			return OutboundMessage{}, false, err
		}
		return OutboundMessage{}, false, &OutboundMessageBlockedError{Reason: blockReason}
	}
	var messageID int64
	if err := s.queryRow(ctx, tx, `INSERT INTO client_outbound_messages (workspace_id, client_id, purpose, channel, recipient_address, subject, body, request_key, grant_version, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
		workspaceID, clientID, input.Purpose, input.Channel, snapshot.Recipient, input.Subject, input.Body, input.RequestKey, snapshot.GrantVersion, formatTime(now), formatTime(now)).Scan(&messageID); err != nil {
		return OutboundMessage{}, false, err
	}
	var tokenID any
	if actor.TokenKind != "" && actor.TokenKey != 0 {
		tokenID = actor.TokenKey
	}
	dispatchRequestKey := outboundMessageDispatchKeyPrefix + input.RequestKey
	var dispatchID int64
	if err := s.queryRow(ctx, tx, `INSERT INTO client_email_dispatches (
		workspace_id, client_id, purpose, channel, template, source_type, source_id, source_version,
		request_key, recipient_address, grant_version, status, idempotency_key, request_hash,
		token_key_version, provider_message_id, last_error, requester_user_id, requester_token_id,
		created_at, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'queued', '', '', 0, '', '', ?, ?, ?, ?) RETURNING id`,
		workspaceID, clientID, input.Purpose, input.Channel, template, outboundMessageSourceType, messageID,
		strconv.FormatInt(messageID, 10), dispatchRequestKey, snapshot.Recipient, snapshot.GrantVersion,
		actor.UserID, tokenID, formatTime(now), formatTime(now)).Scan(&dispatchID); err != nil {
		return OutboundMessage{}, false, err
	}
	if _, err := s.exec(ctx, tx, `UPDATE client_outbound_messages SET dispatch_id = ?, updated_at = ? WHERE workspace_id = ? AND client_id = ? AND id = ?`, dispatchID, formatTime(now), workspaceID, clientID, messageID); err != nil {
		return OutboundMessage{}, false, err
	}
	if _, err := s.exec(ctx, tx, `INSERT INTO client_email_dispatch_events (workspace_id, dispatch_id, kind, status, detail, created_at) VALUES (?, ?, 'queued', 'queued', '', ?)`, workspaceID, dispatchID, formatTime(now)); err != nil {
		return OutboundMessage{}, false, err
	}
	payload, err := json.Marshal(map[string]int64{"dispatchId": dispatchID})
	if err != nil {
		return OutboundMessage{}, false, err
	}
	if err := s.emailDispatchQueue.EnqueueTx(ctx, tx, workspaceID, EmailDispatchJobKind, dispatchID, string(payload), now); err != nil {
		return OutboundMessage{}, false, err
	}
	if err := s.recordAudit(ctx, tx, actor, workspaceID, audit, auditRecord{
		eventType: "client.outbound_message_queued", action: "client.outbound_message.send", targetType: "client",
		targetKey: int64(clientID), metadata: fmt.Sprintf(`{"messageId":%d}`, messageID), at: now,
	}); err != nil {
		return OutboundMessage{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return OutboundMessage{}, false, err
	}
	created, err := s.loadOutboundMessageByID(ctx, s.db, workspaceID, clientID, messageID, now)
	if err != nil {
		return OutboundMessage{}, false, err
	}
	return created.OutboundMessage, true, nil
}

func (s *Service) lockClientTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, clientID ClientID) error {
	result, err := s.exec(ctx, tx, `UPDATE clients SET version = version WHERE workspace_id = ? AND id = ?`, workspaceID, clientID)
	if err != nil {
		return err
	}
	if changed, err := result.RowsAffected(); err != nil {
		return err
	} else if changed != 1 {
		return ErrNotFound
	}
	return nil
}

// ListOutboundMessages returns a bounded newest-first message history.
func (s *Service) ListOutboundMessages(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID ClientID, limit, page int) ([]OutboundMessage, error) {
	if limit < 1 || limit > 100 || page < 1 || page > 1000000 {
		return nil, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := s.preferenceClient(ctx, tx, actor, workspaceID, clientID, "communication_preferences:read"); err != nil {
		return nil, err
	}
	now := s.now().UTC()
	rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, `SELECT `+outboundMessageColumns+outboundMessageFrom+` WHERE m.workspace_id = ? AND m.client_id = ? ORDER BY m.id DESC LIMIT ? OFFSET ?`), workspaceID, clientID, limit, (page-1)*limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]OutboundMessage, 0)
	for rows.Next() {
		record, err := scanOutboundMessage(rows, now)
		if err != nil {
			return nil, err
		}
		result = append(result, record.OutboundMessage)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

// ReconcileOutboundMessage lets authorized staff record that they checked an
// ambiguous older provider outcome and confirmed the message was not sent.
func (s *Service) ReconcileOutboundMessage(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID ClientID, messageID int64, input OutboundMessageReconcileInput, audit identity.AuditContext) (OutboundMessage, error) {
	input.Note = strings.TrimSpace(input.Note)
	if messageID <= 0 || !input.Confirmed || input.Note == "" || !utf8.ValidString(input.Note) || utf8.RuneCountInString(input.Note) > maxOutboundReconciliationNoteRunes {
		return OutboundMessage{}, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return OutboundMessage{}, err
	}
	defer tx.Rollback()
	if err := s.admitMutation(ctx, tx, workspaceID); err != nil {
		return OutboundMessage{}, err
	}
	if _, err := s.preferenceClient(ctx, tx, actor, workspaceID, clientID, "communication_preferences:create"); err != nil {
		return OutboundMessage{}, err
	}
	if err := s.lockClientTx(ctx, tx, workspaceID, clientID); err != nil {
		return OutboundMessage{}, err
	}
	now := s.now().UTC()
	record, err := s.loadOutboundMessageByID(ctx, tx, workspaceID, clientID, messageID, now)
	if err != nil {
		return OutboundMessage{}, err
	}
	if record.ReconciliationOutcome != "" {
		return record.OutboundMessage, nil
	}
	reconcilable := record.Status == EmailDispatchStatusReconciliation ||
		((record.Status == EmailDispatchStatusDispatching || record.Status == EmailDispatchStatusUnknown) && record.ReconciliationDue)
	if !reconcilable {
		return OutboundMessage{}, ErrOutboundMessageNotReconcilable
	}
	result, err := s.exec(ctx, tx, `UPDATE client_email_dispatches SET status = 'canceled', last_error = 'reconciled-not-sent', updated_at = ?, completed_at = ? WHERE workspace_id = ? AND id = ? AND status IN ('reconciliation', 'unknown', 'dispatching')`,
		formatTime(now), formatTime(now), workspaceID, record.DispatchIDInt)
	if err != nil {
		return OutboundMessage{}, err
	}
	if changed, err := result.RowsAffected(); err != nil {
		return OutboundMessage{}, err
	} else if changed != 1 {
		return OutboundMessage{}, ErrOutboundMessageNotReconcilable
	}
	if _, err := s.exec(ctx, tx, `INSERT INTO client_email_dispatch_events (workspace_id, dispatch_id, kind, status, detail, created_at) VALUES (?, ?, 'outcome', 'canceled', 'reconciled-not-sent', ?)`, workspaceID, record.DispatchIDInt, formatTime(now)); err != nil {
		return OutboundMessage{}, err
	}
	if _, err := s.exec(ctx, tx, `UPDATE client_outbound_messages SET reconciled_at = ?, reconciled_by_user_id = ?, reconciliation_outcome = 'not-sent', reconciliation_note = ?, updated_at = ? WHERE workspace_id = ? AND client_id = ? AND id = ?`,
		formatTime(now), actor.UserID, input.Note, formatTime(now), workspaceID, clientID, messageID); err != nil {
		return OutboundMessage{}, err
	}
	if err := s.recordAudit(ctx, tx, actor, workspaceID, audit, auditRecord{
		eventType: "client.outbound_message_reconciled", action: "client.outbound_message.reconcile", targetType: "client",
		targetKey: int64(clientID), metadata: fmt.Sprintf(`{"messageId":%d}`, messageID), at: now,
	}); err != nil {
		return OutboundMessage{}, err
	}
	if err := tx.Commit(); err != nil {
		return OutboundMessage{}, err
	}
	updated, err := s.loadOutboundMessageByID(ctx, s.db, workspaceID, clientID, messageID, now)
	if err != nil {
		return OutboundMessage{}, err
	}
	return updated.OutboundMessage, nil
}

func (s *Service) outboundMessageBlocksTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, clientID ClientID, purpose string, now time.Time, mutate bool) ([]OutboundMessageBlock, string, error) {
	rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, `SELECT `+outboundMessageColumns+outboundMessageFrom+` WHERE m.workspace_id = ? AND m.client_id = ? AND m.purpose = ? AND m.channel = 'email' AND (d.status IN ('queued', 'dispatching', 'unknown', 'reconciliation') OR (d.status = 'failed' AND EXISTS (SELECT 1 FROM background_jobs j WHERE j.workspace_id = d.workspace_id AND j.kind = ? AND j.deduplication_key = d.id AND j.status IN ('pending', 'running')))) ORDER BY m.id DESC LIMIT 20`), workspaceID, clientID, purpose, EmailDispatchJobKind)
	if err != nil {
		return nil, "", err
	}
	records := make([]outboundMessageRecord, 0)
	for rows.Next() {
		record, err := scanOutboundMessage(rows, now)
		if err != nil {
			rows.Close()
			return nil, "", err
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, "", err
	}
	if err := rows.Close(); err != nil {
		return nil, "", err
	}
	blocks := make([]OutboundMessageBlock, 0, len(records))
	blockReason := ""
	for _, record := range records {
		reason := ""
		canReconcile := false
		switch record.Status {
		case EmailDispatchStatusQueued, EmailDispatchStatusFailed:
			reason = "message-pending"
		case EmailDispatchStatusDispatching, EmailDispatchStatusUnknown:
			if record.ReconciliationDue {
				reason = "reconciliation-required"
				canReconcile = true
				if mutate && record.Status != EmailDispatchStatusReconciliation {
					if _, err := s.markDispatchReconciliationTx(ctx, tx, record.DispatchIDInt, workspaceID, "retry-window-expired", now); err != nil {
						return nil, "", err
					}
					record.Status = EmailDispatchStatusReconciliation
					record.LastError = "retry-window-expired"
				}
			} else {
				reason = "message-pending"
			}
		case EmailDispatchStatusReconciliation:
			reason = "reconciliation-required"
			canReconcile = true
		}
		if reason == "" {
			continue
		}
		if blockReason != "reconciliation-required" {
			blockReason = reason
		}
		blocks = append(blocks, OutboundMessageBlock{
			ID: record.ID, Purpose: record.Purpose, Subject: record.Subject, RecipientAddress: record.RecipientAddress,
			Status: record.Status, LastError: record.LastError, AttemptCount: record.AttemptCount,
			CreatedAt: record.CreatedAt, FirstAttemptAt: record.FirstAttemptAt, Reason: reason, CanReconcile: canReconcile,
		})
	}
	return blocks, blockReason, nil
}

func (s *Service) renderClientOutboundMessage(ctx context.Context, tx *sql.Tx, snapshot EmailDispatchSnapshot, dispatch EmailDispatch) (EmailDispatchContent, error) {
	if dispatch.SourceType != outboundMessageSourceType {
		return EmailDispatchContent{}, fmt.Errorf("%w: message-unavailable", ErrEmailDispatchSuppressed)
	}
	var recipient, purpose, channel, subject, body string
	err := s.queryRow(ctx, tx, `SELECT recipient_address, purpose, channel, subject, body FROM client_outbound_messages WHERE workspace_id = ? AND client_id = ? AND id = ?`,
		snapshot.Client.WorkspaceID, snapshot.Client.ID, dispatch.SourceID).Scan(&recipient, &purpose, &channel, &subject, &body)
	if errors.Is(err, sql.ErrNoRows) {
		return EmailDispatchContent{}, fmt.Errorf("%w: message-unavailable", ErrEmailDispatchSuppressed)
	}
	if err != nil {
		return EmailDispatchContent{}, err
	}
	if purpose != dispatch.Purpose || channel != OutboundMessageChannelEmail ||
		(dispatch.Purpose == EmailDispatchPurposePromotional && snapshot.Preference.Purpose != purpose) {
		return EmailDispatchContent{}, fmt.Errorf("%w: message-unavailable", ErrEmailDispatchSuppressed)
	}
	if recipient != snapshot.Recipient {
		return EmailDispatchContent{}, fmt.Errorf("%w: address-changed", ErrEmailDispatchSuppressed)
	}
	return EmailDispatchContent{Subject: subject, Body: body}, nil
}

func scanOutboundMessage(row scanner, now time.Time) (outboundMessageRecord, error) {
	var record outboundMessageRecord
	var id, clientID, dispatchID int64
	var created, updated string
	var reconciledAt, firstAttempt, lastAttempt, completed sql.NullString
	if err := row.Scan(
		&id, &clientID, &record.Purpose, &record.Channel, &record.RecipientAddress, &record.Subject, &record.Body,
		&record.GrantVersion, &dispatchID, &reconciledAt, &record.ReconciliationOutcome, &record.ReconciliationNote,
		&created, &record.Status, &record.AttemptCount, &record.LastError, &record.ProviderMessageID, &updated,
		&firstAttempt, &lastAttempt, &completed,
	); err != nil {
		return outboundMessageRecord{}, err
	}
	record.IDInt = id
	record.ClientIDInt = ClientID(clientID)
	record.DispatchIDInt = dispatchID
	record.ID = strconv.FormatInt(id, 10)
	record.ClientID = ClientID(clientID).String()
	record.DispatchID = strconv.FormatInt(dispatchID, 10)
	var err error
	if record.CreatedAt, err = parseTime(created); err != nil {
		return outboundMessageRecord{}, err
	}
	if record.UpdatedAt, err = parseTime(updated); err != nil {
		return outboundMessageRecord{}, err
	}
	if reconciledAt.Valid {
		value, err := parseTime(reconciledAt.String)
		if err != nil {
			return outboundMessageRecord{}, err
		}
		record.ReconciledAt = &value
	}
	if firstAttempt.Valid {
		value, err := parseTime(firstAttempt.String)
		if err != nil {
			return outboundMessageRecord{}, err
		}
		record.FirstAttemptAt = &value
	}
	if lastAttempt.Valid {
		value, err := parseTime(lastAttempt.String)
		if err != nil {
			return outboundMessageRecord{}, err
		}
		record.LastAttemptAt = &value
	}
	if completed.Valid {
		value, err := parseTime(completed.String)
		if err != nil {
			return outboundMessageRecord{}, err
		}
		record.CompletedAt = &value
	}
	record.ReconciliationDue = record.Status == EmailDispatchStatusReconciliation ||
		((record.Status == EmailDispatchStatusDispatching || record.Status == EmailDispatchStatusUnknown) &&
			record.FirstAttemptAt != nil && !now.Before(record.FirstAttemptAt.Add(emailDispatchRetryWindow)))
	return record, nil
}

func (s *Service) loadOutboundMessageByID(ctx context.Context, queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, workspaceID identity.WorkspaceID, clientID ClientID, messageID int64, now time.Time) (outboundMessageRecord, error) {
	record, err := scanOutboundMessage(s.queryRow(ctx, queryer, `SELECT `+outboundMessageColumns+outboundMessageFrom+` WHERE m.workspace_id = ? AND m.client_id = ? AND m.id = ?`, workspaceID, clientID, messageID), now)
	if errors.Is(err, sql.ErrNoRows) {
		return outboundMessageRecord{}, ErrNotFound
	}
	return record, err
}

func (s *Service) loadOutboundMessageByRequestKeyTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, requestKey string, now time.Time) (outboundMessageRecord, bool, error) {
	record, err := scanOutboundMessage(s.queryRow(ctx, tx, `SELECT `+outboundMessageColumns+outboundMessageFrom+` WHERE m.workspace_id = ? AND m.request_key = ?`, workspaceID, requestKey), now)
	if errors.Is(err, sql.ErrNoRows) {
		return outboundMessageRecord{}, false, nil
	}
	if err != nil {
		return outboundMessageRecord{}, false, err
	}
	return record, true, nil
}
