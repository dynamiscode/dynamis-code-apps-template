package clients

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/jobs"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	appmail "example.com/dynamis-code/apps-template/internal/platform/mail"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
	"example.com/dynamis-code/apps-template/internal/workspaceemail"
)

const (
	EmailDispatchJobKind = "client-email-dispatch"

	EmailDispatchPurposeOperational = "operational"
	EmailDispatchPurposePromotional = "promotional"

	EmailDispatchStatusQueued         = "queued"
	EmailDispatchStatusDispatching    = "dispatching"
	EmailDispatchStatusAccepted       = "accepted"
	EmailDispatchStatusDelivered      = "delivered"
	EmailDispatchStatusFailed         = "failed"
	EmailDispatchStatusUnknown        = "unknown"
	EmailDispatchStatusSuppressed     = "suppressed"
	EmailDispatchStatusCanceled       = "canceled"
	EmailDispatchStatusReconciliation = "reconciliation"

	EmailDispatchTemplateBookingReminder          = "booking-reminder"
	EmailDispatchTemplateGroupReservationReminder = "group-reservation-reminder"
	EmailDispatchTemplateReceivableReminder       = "receivable-overdue-reminder"

	emailDispatchRetryWindow = 24 * time.Hour
	maxDispatchRequestKey    = 200
	maxDispatchSourceType    = 100
	maxDispatchTemplate      = 100
	maxDispatchSubject       = 998
	maxDispatchBody          = 100_000
)

var (
	// ErrEmailDispatchSuppressed means current eligibility or source checks
	// require this dispatch not to start. It is not a provider failure.
	ErrEmailDispatchSuppressed = errors.New("email dispatch suppressed")
	// ErrEmailDispatchDelivery means a provider attempt failed or is ambiguous.
	ErrEmailDispatchDelivery = errors.New("email dispatch delivery failed")
	// ErrEmailDispatchConflict means a request key already names another dispatch.
	ErrEmailDispatchConflict = errors.New("email dispatch request key is already used")
	// ErrEmailDispatchLeaseLost means the worker no longer owns the source job.
	ErrEmailDispatchLeaseLost = errors.New("email dispatch source job lease was lost")
)

type EmailDispatchContent struct {
	Subject string
	Body    string
}

// EmailDispatchSnapshot is the current client, verified address and consent
// state observed inside the serialized dispatch transaction.
type EmailDispatchSnapshot struct {
	Client             Client
	Recipient          string
	VerifiedAt         time.Time
	VerificationMethod string
	Preference         CommunicationPreference
	GrantVersion       int64
	Now                time.Time
}

// EmailDispatchTemplate binds an approved template name and purpose to the
// current source-record verification and content rendering for queued send.
type EmailDispatchTemplate struct {
	Purpose string
	Render  func(ctx context.Context, tx *sql.Tx, snapshot EmailDispatchSnapshot, dispatch EmailDispatch) (EmailDispatchContent, error)
}

type EmailDispatchInput struct {
	ClientID      ClientID
	Purpose       string
	Template      string
	SourceType    string
	SourceID      int64
	SourceVersion string
	RequestKey    string
	AvailableAt   time.Time
}

// EmailDispatchRequest is one delivery attempt. ClientID or ResolveClientID
// identifies the recipient; Admit runs inside the serialized transaction after
// the client row is locked and rechecks authority and source eligibility.
type EmailDispatchRequest struct {
	WorkspaceID      identity.WorkspaceID
	ClientID         ClientID
	ResolveClientID  func(ctx context.Context, tx *sql.Tx) (ClientID, error)
	Purpose          string
	Template         string
	SourceType       string
	SourceID         int64
	SourceVersion    string
	RequestKey       string
	RequesterUserID  identity.UserID
	RequesterTokenID identity.APITokenID
	Sender           EmailVerificationDelivery
	Admit            func(ctx context.Context, tx *sql.Tx, snapshot EmailDispatchSnapshot) (EmailDispatchContent, error)
}

type EmailDispatch struct {
	ID                string     `json:"id"`
	ClientID          string     `json:"clientId"`
	Purpose           string     `json:"purpose"`
	Channel           string     `json:"channel"`
	Template          string     `json:"template"`
	SourceType        string     `json:"sourceType"`
	SourceID          int64      `json:"sourceId"`
	SourceVersion     string     `json:"sourceVersion"`
	RecipientAddress  string     `json:"recipientAddress"`
	GrantVersion      int64      `json:"grantVersion"`
	Status            string     `json:"status"`
	AttemptCount      int        `json:"attemptCount"`
	LastError         string     `json:"lastError"`
	ProviderMessageID string     `json:"providerMessageId"`
	CreatedAt         time.Time  `json:"createdAt"`
	UpdatedAt         time.Time  `json:"updatedAt"`
	FirstAttemptAt    *time.Time `json:"firstAttemptAt"`
	LastAttemptAt     *time.Time `json:"lastAttemptAt"`
	CompletedAt       *time.Time `json:"completedAt"`
}

type emailDispatchRecord struct {
	EmailDispatch
	IDInt            int64
	WorkspaceID      identity.WorkspaceID
	ClientIDInt      ClientID
	RequestKey       string
	IdempotencyKey   string
	RequestHash      string
	TokenKeyVersion  int
	RequesterUserID  sql.NullInt64
	RequesterTokenID sql.NullInt64
}

// ConfigureEmailDispatch wires the explicit workspace Resend sender, public
// link origin, encryption keyring and job queue used by the dispatch boundary.
func (s *Service) ConfigureEmailDispatch(delivery EmailVerificationDelivery, publicURL string, keys secretbox.Keyring, queue *jobs.Queue) {
	s.emailDispatchDelivery = delivery
	s.emailDispatchURL = strings.TrimRight(publicURL, "/")
	s.emailDispatchKeys = keys
	s.emailDispatchQueue = queue
	s.emailDispatchTemplatesMu.Lock()
	defer s.emailDispatchTemplatesMu.Unlock()
	if s.emailDispatchTemplates == nil {
		s.emailDispatchTemplates = map[string]EmailDispatchTemplate{}
	}
	if _, exists := s.emailDispatchTemplates[EmailDispatchTemplateBookingReminder]; !exists {
		s.emailDispatchTemplates[EmailDispatchTemplateBookingReminder] = EmailDispatchTemplate{Purpose: EmailDispatchPurposeOperational}
	}
	if _, exists := s.emailDispatchTemplates[EmailDispatchTemplateOutboundOperational]; !exists {
		s.emailDispatchTemplates[EmailDispatchTemplateOutboundOperational] = EmailDispatchTemplate{Purpose: EmailDispatchPurposeOperational, Render: s.renderClientOutboundMessage}
	}
	if _, exists := s.emailDispatchTemplates[EmailDispatchTemplateOutboundPromotional]; !exists {
		s.emailDispatchTemplates[EmailDispatchTemplateOutboundPromotional] = EmailDispatchTemplate{Purpose: EmailDispatchPurposePromotional, Render: s.renderClientOutboundMessage}
	}
	if _, exists := s.emailDispatchTemplates[EmailDispatchTemplateGroupReservationReminder]; !exists {
		s.emailDispatchTemplates[EmailDispatchTemplateGroupReservationReminder] = EmailDispatchTemplate{Purpose: EmailDispatchPurposeOperational}
	}
	if _, exists := s.emailDispatchTemplates[EmailDispatchTemplateReceivableReminder]; !exists {
		s.emailDispatchTemplates[EmailDispatchTemplateReceivableReminder] = EmailDispatchTemplate{Purpose: EmailDispatchPurposeOperational}
	}
	if _, exists := s.emailDispatchTemplates[EmailDispatchTemplateComplimentaryFollowUp]; !exists {
		s.emailDispatchTemplates[EmailDispatchTemplateComplimentaryFollowUp] = EmailDispatchTemplate{Purpose: EmailDispatchPurposePromotional, Render: s.renderComplimentaryFollowUp}
	}
}

// RegisterEmailDispatchTemplate adds or replaces an approved queued template.
func (s *Service) RegisterEmailDispatchTemplate(name string, template EmailDispatchTemplate) error {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > maxDispatchTemplate || !validDispatchPurpose(template.Purpose) || template.Render == nil {
		return ErrInvalidInput
	}
	s.emailDispatchTemplatesMu.Lock()
	defer s.emailDispatchTemplatesMu.Unlock()
	if s.emailDispatchTemplates == nil {
		s.emailDispatchTemplates = map[string]EmailDispatchTemplate{}
	}
	s.emailDispatchTemplates[name] = template
	return nil
}

func (s *Service) emailDispatchTemplate(name string) (EmailDispatchTemplate, bool) {
	s.emailDispatchTemplatesMu.RLock()
	defer s.emailDispatchTemplatesMu.RUnlock()
	template, ok := s.emailDispatchTemplates[name]
	if !ok && (name == EmailDispatchTemplateBookingReminder || name == EmailDispatchTemplateGroupReservationReminder || name == EmailDispatchTemplateReceivableReminder) {
		return EmailDispatchTemplate{Purpose: EmailDispatchPurposeOperational}, true
	}
	return template, ok
}

func validDispatchPurpose(purpose string) bool {
	return purpose == EmailDispatchPurposeOperational || purpose == EmailDispatchPurposePromotional
}

func (s *Service) requireDispatchTemplate(name, purpose string) (EmailDispatchTemplate, error) {
	template, ok := s.emailDispatchTemplate(name)
	if !ok || template.Purpose != purpose {
		return EmailDispatchTemplate{}, ErrInvalidInput
	}
	return template, nil
}

func (s *Service) EnqueueEmailDispatch(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input EmailDispatchInput) (EmailDispatch, error) {
	if input.ClientID == 0 || !validDispatchPurpose(input.Purpose) || strings.TrimSpace(input.Template) == "" ||
		strings.TrimSpace(input.SourceType) == "" || input.SourceID <= 0 || strings.TrimSpace(input.RequestKey) == "" ||
		len(input.RequestKey) > maxDispatchRequestKey || len(input.SourceType) > maxDispatchSourceType ||
		len(input.Template) > maxDispatchTemplate || len(input.SourceVersion) > maxDispatchRequestKey ||
		!utf8.ValidString(input.RequestKey) || !utf8.ValidString(input.SourceVersion) {
		return EmailDispatch{}, ErrInvalidInput
	}
	template, err := s.requireDispatchTemplate(input.Template, input.Purpose)
	if err != nil || template.Render == nil || s.emailDispatchQueue == nil {
		return EmailDispatch{}, ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return EmailDispatch{}, err
	}
	defer tx.Rollback()
	if err := s.admitMutation(ctx, tx, workspaceID); err != nil {
		return EmailDispatch{}, err
	}
	client, err := s.preferenceClient(ctx, tx, actor, workspaceID, input.ClientID, "communication_preferences:create")
	if err != nil {
		return EmailDispatch{}, err
	}
	now := s.now().UTC()
	availableAt := input.AvailableAt.UTC()
	if input.AvailableAt.IsZero() {
		availableAt = now
	}
	var grantVersion int64
	if err := s.queryRow(ctx, tx, `SELECT COALESCE(MAX(id), 0) FROM client_communication_preference_events WHERE workspace_id = ? AND client_id = ? AND purpose = ? AND channel = 'email'`, workspaceID, input.ClientID, input.Purpose).Scan(&grantVersion); err != nil {
		return EmailDispatch{}, err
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
	) VALUES (?, ?, ?, 'email', ?, ?, ?, ?, ?, ?, ?, 'queued', '', '', 0, '', '', ?, ?, ?, ?)
	ON CONFLICT (workspace_id, request_key) DO NOTHING RETURNING id`,
		workspaceID, input.ClientID, input.Purpose, input.Template, input.SourceType, input.SourceID,
		input.SourceVersion, input.RequestKey, client.Email, grantVersion, actor.UserID, tokenID,
		formatTime(now), formatTime(now)).Scan(&dispatchID)
	if errors.Is(err, sql.ErrNoRows) {
		existing, loadErr := s.loadEmailDispatchByRequestKey(ctx, tx, workspaceID, input.RequestKey)
		if loadErr != nil {
			return EmailDispatch{}, loadErr
		}
		if existing.ClientIDInt != input.ClientID || existing.Purpose != input.Purpose || existing.Template != input.Template ||
			existing.SourceType != input.SourceType || existing.SourceID != input.SourceID || existing.SourceVersion != input.SourceVersion {
			return EmailDispatch{}, ErrEmailDispatchConflict
		}
		if err := tx.Commit(); err != nil {
			return EmailDispatch{}, err
		}
		return existing.EmailDispatch, nil
	}
	if err != nil {
		return EmailDispatch{}, err
	}
	if _, err := s.exec(ctx, tx, `INSERT INTO client_email_dispatch_events (workspace_id, dispatch_id, kind, status, detail, created_at) VALUES (?, ?, 'queued', 'queued', '', ?)`, workspaceID, dispatchID, formatTime(now)); err != nil {
		return EmailDispatch{}, err
	}
	payload, err := json.Marshal(map[string]int64{"dispatchId": dispatchID})
	if err != nil {
		return EmailDispatch{}, err
	}
	if err := s.emailDispatchQueue.EnqueueTx(ctx, tx, workspaceID, EmailDispatchJobKind, dispatchID, string(payload), availableAt); err != nil {
		return EmailDispatch{}, err
	}
	record, err := s.loadEmailDispatchByID(ctx, tx, dispatchID)
	if err != nil {
		return EmailDispatch{}, err
	}
	if err := tx.Commit(); err != nil {
		return EmailDispatch{}, err
	}
	return record.EmailDispatch, nil
}

// DeliverClientEmail runs one serialized attempt for a logical dispatch. A
// committed withdrawal or address change that crosses the lock first makes
// this attempt suppress without calling the provider.
func (s *Service) DeliverClientEmail(ctx context.Context, req EmailDispatchRequest) (EmailDispatch, error) {
	if req.WorkspaceID == 0 || (req.ClientID == 0 && req.ResolveClientID == nil) || !validDispatchPurpose(req.Purpose) ||
		strings.TrimSpace(req.Template) == "" || strings.TrimSpace(req.SourceType) == "" || req.SourceID <= 0 ||
		strings.TrimSpace(req.RequestKey) == "" || len(req.RequestKey) > maxDispatchRequestKey || req.Admit == nil {
		return EmailDispatch{}, ErrInvalidInput
	}
	if _, err := s.requireDispatchTemplate(req.Template, req.Purpose); err != nil {
		return EmailDispatch{}, err
	}
	var lastErr error
	for attempt := 0; attempt < 5; attempt++ {
		record, err := s.deliverEmailDispatchAttempt(ctx, req)
		if err == nil {
			return record.EmailDispatch, nil
		}
		if !serializationFailure(err) {
			return record.EmailDispatch, err
		}
		lastErr = err
	}
	return EmailDispatch{}, lastErr
}

func serializationFailure(err error) bool {
	var state interface{ SQLState() string }
	if !errors.As(err, &state) {
		return false
	}
	code := state.SQLState()
	return code == "40001" || code == "40P01"
}

func (s *Service) deliverEmailDispatchAttempt(ctx context.Context, req EmailDispatchRequest) (record emailDispatchRecord, err error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return emailDispatchRecord{}, err
	}
	defer tx.Rollback()
	if err := s.admitMutation(ctx, tx, req.WorkspaceID); err != nil {
		return emailDispatchRecord{}, err
	}
	clientID := req.ClientID
	if clientID == 0 {
		clientID, err = req.ResolveClientID(ctx, tx)
		if err != nil {
			return emailDispatchRecord{}, err
		}
		if clientID == 0 {
			return emailDispatchRecord{}, ErrEmailDispatchSuppressed
		}
	}
	result, err := s.exec(ctx, tx, `UPDATE clients SET version = version WHERE workspace_id = ? AND id = ?`, req.WorkspaceID, clientID)
	if err != nil {
		return emailDispatchRecord{}, err
	}
	if changed, err := result.RowsAffected(); err != nil {
		return emailDispatchRecord{}, err
	} else if changed != 1 {
		return emailDispatchRecord{}, ErrEmailDispatchSuppressed
	}
	client, err := s.get(ctx, tx, req.WorkspaceID, clientID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return emailDispatchRecord{}, ErrEmailDispatchSuppressed
		}
		return emailDispatchRecord{}, err
	}
	existing, existingFound, err := s.loadEmailDispatchOptional(ctx, tx, req.WorkspaceID, req.RequestKey)
	if err != nil {
		return emailDispatchRecord{}, err
	}
	if existingFound {
		if existing.ClientIDInt != clientID || existing.Purpose != req.Purpose || existing.Template != req.Template ||
			existing.SourceType != req.SourceType || existing.SourceID != req.SourceID || existing.SourceVersion != req.SourceVersion {
			return emailDispatchRecord{}, ErrEmailDispatchConflict
		}
		switch existing.Status {
		case EmailDispatchStatusAccepted, EmailDispatchStatusDelivered, EmailDispatchStatusSuppressed,
			EmailDispatchStatusCanceled, EmailDispatchStatusReconciliation:
			if err := tx.Commit(); err != nil {
				return existing, err
			}
			return existing, nil
		}
	}
	now := s.now().UTC()
	if client.ArchivedAt != nil {
		record, err := s.suppressDispatchAttemptTx(ctx, tx, req, existing, existingFound, client, now, "client-archived")
		if err != nil {
			return emailDispatchRecord{}, err
		}
		if err := tx.Commit(); err != nil {
			return emailDispatchRecord{}, err
		}
		return record, nil
	}
	snapshot, suppressionReason, err := s.emailDispatchSnapshotTx(ctx, tx, req.WorkspaceID, clientID, client, req.Purpose, req.Template, now)
	if err != nil {
		return emailDispatchRecord{}, err
	}
	if suppressionReason != "" {
		record, suppressErr := s.suppressDispatchAttemptTx(ctx, tx, req, existing, existingFound, client, now, suppressionReason)
		if suppressErr != nil {
			return emailDispatchRecord{}, suppressErr
		}
		if err := tx.Commit(); err != nil {
			return emailDispatchRecord{}, err
		}
		return record, nil
	}
	if existingFound {
		switch existing.Status {
		case EmailDispatchStatusDispatching, EmailDispatchStatusUnknown, EmailDispatchStatusFailed:
			if existing.FirstAttemptAt != nil && !now.Before(existing.FirstAttemptAt.Add(emailDispatchRetryWindow)) {
				record, err := s.markDispatchReconciliationTx(ctx, tx, existing.IDInt, req.WorkspaceID, "retry-window-expired", now)
				if err != nil {
					return emailDispatchRecord{}, err
				}
				if err := tx.Commit(); err != nil {
					return emailDispatchRecord{}, err
				}
				return record, nil
			}
		}
	}
	content, err := req.Admit(ctx, tx, snapshot)
	if err != nil {
		if errors.Is(err, ErrEmailDispatchSuppressed) {
			record, suppressErr := s.suppressDispatchAttemptTx(ctx, tx, req, existing, existingFound, client, now, suppressionReasonOrDefault(err))
			if suppressErr != nil {
				return emailDispatchRecord{}, suppressErr
			}
			if err := tx.Commit(); err != nil {
				return emailDispatchRecord{}, err
			}
			return record, nil
		}
		return emailDispatchRecord{}, err
	}
	if err := validateEmailDispatchContent(content); err != nil {
		return emailDispatchRecord{}, err
	}
	dispatchID := int64(0)
	idempotencyKey, requestHash, tokenKeyVersion := "", "", 0
	firstAttemptAt := now
	if existingFound {
		dispatchID = existing.IDInt
		idempotencyKey = existing.IdempotencyKey
		requestHash = existing.RequestHash
		tokenKeyVersion = existing.TokenKeyVersion
		if existing.FirstAttemptAt != nil {
			firstAttemptAt = *existing.FirstAttemptAt
		}
	} else {
		grantVersion := snapshot.GrantVersion
		err = s.queryRow(ctx, tx, `INSERT INTO client_email_dispatches (
			workspace_id, client_id, purpose, channel, template, source_type, source_id, source_version,
			request_key, recipient_address, grant_version, status, idempotency_key, request_hash,
			token_key_version, provider_message_id, last_error, requester_user_id, requester_token_id,
			created_at, updated_at
		) VALUES (?, ?, ?, 'email', ?, ?, ?, ?, ?, ?, ?, 'queued', '', '', 0, '', '', ?, ?, ?, ?) RETURNING id`,
			req.WorkspaceID, clientID, req.Purpose, req.Template, req.SourceType, req.SourceID, req.SourceVersion,
			req.RequestKey, client.Email, grantVersion, nullableUserID(req.RequesterUserID), nullableTokenID(req.RequesterTokenID),
			formatTime(now), formatTime(now)).Scan(&dispatchID)
		if err != nil {
			return emailDispatchRecord{}, err
		}
	}
	body := content.Body
	if req.Purpose == EmailDispatchPurposePromotional {
		token, version, err := s.issueDispatchWithdrawalTokenTx(ctx, tx, req.WorkspaceID, clientID, snapshot.GrantVersion, client.Email, dispatchID, tokenKeyVersion, now)
		if err != nil && !errors.Is(err, secretbox.ErrUnknownKey) && !errors.Is(err, secretbox.ErrNoPrimaryKey) {
			return emailDispatchRecord{}, err
		}
		if err != nil || s.emailDispatchURL == "" || (!strings.HasPrefix(s.emailDispatchURL, "https://") && !strings.HasPrefix(s.emailDispatchURL, "http://")) {
			record, markErr := s.markDispatchFailedNoProviderTx(ctx, tx, req, existing, existingFound, client, dispatchID, now, "withdrawal-link-unavailable")
			if markErr != nil {
				return emailDispatchRecord{}, markErr
			}
			if commitErr := tx.Commit(); commitErr != nil {
				return emailDispatchRecord{}, commitErr
			}
			return record, fmt.Errorf("%w: withdrawal-link-unavailable", ErrEmailDispatchDelivery)
		}
		tokenKeyVersion = version
		body = strings.TrimRight(body, "\n") + "\n\nTo withdraw promotional email permission, open:\n" + s.emailDispatchURL + "/unsubscribe#" + token
	}
	sum := sha256.Sum256([]byte(content.Subject + "\x00" + body))
	hash := hex.EncodeToString(sum[:])
	if existingFound && requestHash != "" && requestHash != hash {
		record, err := s.markDispatchReconciliationTx(ctx, tx, existing.IDInt, req.WorkspaceID, "request-changed", now)
		if err != nil {
			return emailDispatchRecord{}, err
		}
		if err := tx.Commit(); err != nil {
			return emailDispatchRecord{}, err
		}
		return record, nil
	}
	requestHash = hash
	if idempotencyKey == "" {
		idempotencyKey = fmt.Sprintf("client-email/%d/%d", req.WorkspaceID, dispatchID)
	}
	if _, err := s.exec(ctx, tx, `UPDATE client_email_dispatches SET
		recipient_address = ?, grant_version = ?, status = 'dispatching', attempt_count = attempt_count + 1,
		idempotency_key = ?, request_hash = ?, token_key_version = ?, last_error = '',
		updated_at = ?, first_attempt_at = COALESCE(first_attempt_at, ?), last_attempt_at = ?, completed_at = NULL
		WHERE workspace_id = ? AND id = ?`,
		client.Email, snapshot.GrantVersion, idempotencyKey, requestHash, tokenKeyVersion,
		formatTime(now), formatTime(firstAttemptAt), formatTime(now), req.WorkspaceID, dispatchID); err != nil {
		return emailDispatchRecord{}, err
	}
	if _, err := s.exec(ctx, tx, `INSERT INTO client_email_dispatch_events (workspace_id, dispatch_id, kind, status, detail, created_at) VALUES (?, ?, 'attempt', 'dispatching', '', ?)`, req.WorkspaceID, dispatchID, formatTime(now)); err != nil {
		return emailDispatchRecord{}, err
	}
	record, err = s.loadEmailDispatchByID(ctx, tx, dispatchID)
	if err != nil {
		return emailDispatchRecord{}, err
	}
	if err := tx.Commit(); err != nil {
		return emailDispatchRecord{}, err
	}
	delivery := s.emailDispatchDelivery
	if req.Sender != nil {
		delivery = req.Sender
	}
	if delivery == nil {
		outcome := EmailDispatchStatusFailed
		return s.recordEmailDispatchOutcome(ctx, record, outcome, "", "provider-unavailable", body)
	}
	sender, err := delivery.SecuritySenderFor(ctx, req.WorkspaceID)
	if err != nil || sender == nil {
		outcome := EmailDispatchStatusFailed
		return s.recordEmailDispatchOutcome(ctx, record, outcome, "", "provider-unavailable", body)
	}
	resultSender, ok := sender.(appmail.IdempotentResultSender)
	if !ok {
		return s.recordEmailDispatchOutcome(ctx, record, EmailDispatchStatusFailed, "", "provider-unsupported", body)
	}
	receipt, sendErr := resultSender.SendIdempotentResult(ctx, record.RecipientAddress, content.Subject, body, record.IdempotencyKey)
	switch {
	case sendErr == nil:
		return s.recordEmailDispatchOutcome(ctx, record, EmailDispatchStatusAccepted, receipt.MessageID, "", content.Subject)
	case errors.Is(sendErr, appmail.ErrProviderRejected):
		return s.recordEmailDispatchOutcome(ctx, record, EmailDispatchStatusFailed, receipt.MessageID, "provider-rejected", content.Subject)
	default:
		return s.recordEmailDispatchOutcome(ctx, record, EmailDispatchStatusUnknown, receipt.MessageID, "provider-outcome-unknown", content.Subject)
	}
}

func nullableUserID(id identity.UserID) any {
	if id == 0 {
		return nil
	}
	return id
}

func nullableTokenID(id identity.APITokenID) any {
	if id == 0 {
		return nil
	}
	return id
}

func validateEmailDispatchContent(content EmailDispatchContent) error {
	if strings.TrimSpace(content.Subject) == "" || strings.TrimSpace(content.Body) == "" ||
		len(content.Subject) > maxDispatchSubject || len(content.Body) > maxDispatchBody ||
		strings.ContainsAny(content.Subject, "\r\n") || !utf8.ValidString(content.Subject) || !utf8.ValidString(content.Body) {
		return ErrEmailDispatchSuppressed
	}
	return nil
}

func suppressionReasonOrDefault(err error) string {
	if errors.Is(err, ErrEmailDispatchSuppressed) {
		text := err.Error()
		if index := strings.Index(text, ":"); index >= 0 && index+1 < len(text) {
			value := strings.TrimSpace(text[index+1:])
			if value != "" && len(value) <= 64 {
				return value
			}
		}
	}
	return "suppressed"
}

func (s *Service) issueDispatchWithdrawalTokenTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, clientID ClientID, grantVersion int64, address string, dispatchID int64, keyVersion int, now time.Time) (string, int, error) {
	if keyVersion == 0 {
		keyVersion = s.emailDispatchKeys.PrimaryVersion()
	}
	if keyVersion == 0 {
		return "", 0, secretbox.ErrNoPrimaryKey
	}
	data := fmt.Sprintf("%d:%d:%d:%d", workspaceID, clientID, grantVersion, dispatchID)
	mac, err := s.emailDispatchKeys.MAC(keyVersion, "promotional-withdrawal", []byte(data))
	if err != nil {
		return "", 0, err
	}
	token := base64.RawURLEncoding.EncodeToString(mac)
	if _, err := s.exec(ctx, tx, `INSERT INTO client_promotional_withdrawal_tokens (token_hash, workspace_id, client_id, address, grant_version, created_at) VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT (token_hash) DO NOTHING`, identity.SecretHash(token), workspaceID, clientID, address, grantVersion, formatTime(now)); err != nil {
		return "", 0, err
	}
	return token, keyVersion, nil
}

func (s *Service) suppressDispatchAttemptTx(ctx context.Context, tx *sql.Tx, req EmailDispatchRequest, existing emailDispatchRecord, existingFound bool, client Client, now time.Time, reason string) (emailDispatchRecord, error) {
	if existingFound {
		if existing.Status == EmailDispatchStatusDispatching || existing.Status == EmailDispatchStatusUnknown ||
			existing.Status == EmailDispatchStatusAccepted || existing.Status == EmailDispatchStatusDelivered {
			return existing, nil
		}
		result, err := s.exec(ctx, tx, `UPDATE client_email_dispatches SET status = 'suppressed', last_error = ?, updated_at = ?, completed_at = ? WHERE workspace_id = ? AND id = ? AND status IN ('queued', 'failed', 'suppressed', 'reconciliation')`, reason, formatTime(now), formatTime(now), req.WorkspaceID, existing.IDInt)
		if err != nil {
			return emailDispatchRecord{}, err
		}
		if rows, err := result.RowsAffected(); err != nil {
			return emailDispatchRecord{}, err
		} else if rows > 0 {
			if _, err := s.exec(ctx, tx, `INSERT INTO client_email_dispatch_events (workspace_id, dispatch_id, kind, status, detail, created_at) VALUES (?, ?, 'suppressed', 'suppressed', ?, ?)`, req.WorkspaceID, existing.IDInt, reason, formatTime(now)); err != nil {
				return emailDispatchRecord{}, err
			}
		}
		record, err := s.loadEmailDispatchByID(ctx, tx, existing.IDInt)
		if err != nil {
			return emailDispatchRecord{}, err
		}
		return record, nil
	}
	var grantVersion int64
	if err := s.queryRow(ctx, tx, `SELECT COALESCE(MAX(id), 0) FROM client_communication_preference_events WHERE workspace_id = ? AND client_id = ? AND purpose = ? AND channel = 'email'`, req.WorkspaceID, client.ID, req.Purpose).Scan(&grantVersion); err != nil {
		return emailDispatchRecord{}, err
	}
	var dispatchID int64
	if err := s.queryRow(ctx, tx, `INSERT INTO client_email_dispatches (
		workspace_id, client_id, purpose, channel, template, source_type, source_id, source_version,
		request_key, recipient_address, grant_version, status, idempotency_key, request_hash,
		token_key_version, provider_message_id, last_error, requester_user_id, requester_token_id,
		created_at, updated_at, completed_at
	) VALUES (?, ?, ?, 'email', ?, ?, ?, ?, ?, ?, ?, 'suppressed', '', '', 0, '', ?, ?, ?, ?, ?, ?)
	ON CONFLICT (workspace_id, request_key) DO NOTHING RETURNING id`,
		req.WorkspaceID, client.ID, req.Purpose, req.Template, req.SourceType, req.SourceID, req.SourceVersion,
		req.RequestKey, client.Email, grantVersion, reason, nullableUserID(req.RequesterUserID), nullableTokenID(req.RequesterTokenID),
		formatTime(now), formatTime(now), formatTime(now)).Scan(&dispatchID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			record, loadErr := s.loadEmailDispatchByRequestKey(ctx, tx, req.WorkspaceID, req.RequestKey)
			if loadErr != nil {
				return emailDispatchRecord{}, loadErr
			}
			return record, nil
		}
		return emailDispatchRecord{}, err
	}
	if _, err := s.exec(ctx, tx, `INSERT INTO client_email_dispatch_events (workspace_id, dispatch_id, kind, status, detail, created_at) VALUES (?, ?, 'suppressed', 'suppressed', ?, ?)`, req.WorkspaceID, dispatchID, reason, formatTime(now)); err != nil {
		return emailDispatchRecord{}, err
	}
	record, err := s.loadEmailDispatchByID(ctx, tx, dispatchID)
	if err != nil {
		return emailDispatchRecord{}, err
	}
	return record, nil
}

func (s *Service) markDispatchFailedNoProviderTx(ctx context.Context, tx *sql.Tx, req EmailDispatchRequest, existing emailDispatchRecord, existingFound bool, client Client, dispatchID int64, now time.Time, reason string) (emailDispatchRecord, error) {
	if existingFound && (existing.Status == EmailDispatchStatusDispatching || existing.Status == EmailDispatchStatusUnknown) {
		return s.loadEmailDispatchByID(ctx, tx, dispatchID)
	}
	if dispatchID == 0 {
		return emailDispatchRecord{}, ErrNotFound
	}
	if _, err := s.exec(ctx, tx, `UPDATE client_email_dispatches SET status = 'failed', last_error = ?, updated_at = ? WHERE workspace_id = ? AND id = ?`, reason, formatTime(now), req.WorkspaceID, dispatchID); err != nil {
		return emailDispatchRecord{}, err
	}
	if _, err := s.exec(ctx, tx, `INSERT INTO client_email_dispatch_events (workspace_id, dispatch_id, kind, status, detail, created_at) VALUES (?, ?, 'outcome', 'failed', ?, ?)`, req.WorkspaceID, dispatchID, reason, formatTime(now)); err != nil {
		return emailDispatchRecord{}, err
	}
	return s.loadEmailDispatchByID(ctx, tx, dispatchID)
}

func (s *Service) markDispatchReconciliationTx(ctx context.Context, tx *sql.Tx, dispatchID int64, workspaceID identity.WorkspaceID, reason string, now time.Time) (emailDispatchRecord, error) {
	if _, err := s.exec(ctx, tx, `UPDATE client_email_dispatches SET status = 'reconciliation', last_error = ?, updated_at = ?, completed_at = ? WHERE workspace_id = ? AND id = ?`, reason, formatTime(now), formatTime(now), workspaceID, dispatchID); err != nil {
		return emailDispatchRecord{}, err
	}
	if _, err := s.exec(ctx, tx, `INSERT INTO client_email_dispatch_events (workspace_id, dispatch_id, kind, status, detail, created_at) VALUES (?, ?, 'outcome', 'reconciliation', ?, ?)`, workspaceID, dispatchID, reason, formatTime(now)); err != nil {
		return emailDispatchRecord{}, err
	}
	record, err := s.loadEmailDispatchByID(ctx, tx, dispatchID)
	if err != nil {
		return emailDispatchRecord{}, err
	}
	return record, nil
}

func (s *Service) recordEmailDispatchOutcome(ctx context.Context, record emailDispatchRecord, status, receiptID, reason, _ string) (emailDispatchRecord, error) {
	now := s.now().UTC()
	for attempt := 0; attempt < 5; attempt++ {
		tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
		if err != nil {
			return record, fmt.Errorf("%w: outcome-not-recorded", ErrEmailDispatchDelivery)
		}
		var completed any
		if status == EmailDispatchStatusAccepted || status == EmailDispatchStatusDelivered || status == EmailDispatchStatusSuppressed || status == EmailDispatchStatusCanceled || status == EmailDispatchStatusReconciliation {
			completed = formatTime(now)
		}
		result, err := s.exec(ctx, tx, `UPDATE client_email_dispatches SET
			status = ?, provider_message_id = CASE WHEN ? <> '' THEN ? ELSE provider_message_id END,
			last_error = ?, updated_at = ?, completed_at = COALESCE(?, completed_at)
			WHERE workspace_id = ? AND id = ? AND status IN ('dispatching', 'unknown', 'failed')`,
			status, receiptID, receiptID, reason, formatTime(now), completed, record.WorkspaceID, record.IDInt)
		var affected int64
		if err == nil {
			affected, err = result.RowsAffected()
		}
		if err == nil && affected > 0 {
			_, err = s.exec(ctx, tx, `INSERT INTO client_email_dispatch_events (workspace_id, dispatch_id, kind, status, detail, created_at) VALUES (?, ?, 'outcome', ?, ?, ?)`, record.WorkspaceID, record.IDInt, status, reason, formatTime(now))
		}
		if err == nil {
			err = tx.Commit()
		} else {
			_ = tx.Rollback()
		}
		if err == nil {
			updated, loadErr := s.loadEmailDispatchByID(ctx, s.db, record.IDInt)
			if loadErr != nil {
				return record, loadErr
			}
			if updated.Status == EmailDispatchStatusFailed || updated.Status == EmailDispatchStatusUnknown {
				return updated, fmt.Errorf("%w: %s", ErrEmailDispatchDelivery, updated.LastError)
			}
			return updated, nil
		}
		if !serializationFailure(err) {
			break
		}
	}
	return record, fmt.Errorf("%w: outcome-not-recorded", ErrEmailDispatchDelivery)
}

func (s *Service) EmailDispatchHandler() jobs.Handler {
	return func(ctx context.Context, job jobs.Job) error {
		var payload struct {
			DispatchID int64 `json:"dispatchId"`
		}
		if err := json.Unmarshal([]byte(job.Payload), &payload); err != nil || payload.DispatchID <= 0 {
			return jobs.Failure{Category: "email-dispatch-invalid"}
		}
		_, err := s.deliverQueuedEmailDispatch(ctx, payload.DispatchID, job)
		if err == nil {
			return nil
		}
		if errors.Is(err, ErrEmailDispatchLeaseLost) {
			return nil
		}
		if errors.Is(err, ErrEmailDispatchDelivery) {
			return jobs.Failure{Category: "email-delivery"}
		}
		if errors.Is(err, identity.ErrForbidden) {
			if suppressErr := s.suppressQueuedEmailDispatch(ctx, payload.DispatchID, "authority-revoked"); suppressErr != nil {
				return suppressErr
			}
			return nil
		}
		return err
	}
}

// suppressQueuedEmailDispatch records that a not-yet-attempted dispatch cannot
// proceed because the requester no longer has current authority. It never
// overrides an in-flight or ambiguous attempt that needs reconciliation.
func (s *Service) suppressQueuedEmailDispatch(ctx context.Context, dispatchID int64, reason string) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var workspaceID identity.WorkspaceID
	var status string
	err = s.queryRow(ctx, tx, `SELECT workspace_id, status FROM client_email_dispatches WHERE id = ?`, dispatchID).Scan(&workspaceID, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if status != EmailDispatchStatusQueued && status != EmailDispatchStatusFailed {
		return nil
	}
	now := s.now().UTC()
	result, err := s.exec(ctx, tx, `UPDATE client_email_dispatches SET status = 'suppressed', last_error = ?, updated_at = ?, completed_at = ? WHERE workspace_id = ? AND id = ? AND status IN ('queued', 'failed')`, reason, formatTime(now), formatTime(now), workspaceID, dispatchID)
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed == 1 {
		if _, err := s.exec(ctx, tx, `INSERT INTO client_email_dispatch_events (workspace_id, dispatch_id, kind, status, detail, created_at) VALUES (?, ?, 'suppressed', 'suppressed', ?, ?)`, workspaceID, dispatchID, reason, formatTime(now)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Service) EmailDispatchExhaustedHandler() jobs.Handler {
	return func(ctx context.Context, job jobs.Job) error {
		var payload struct {
			DispatchID int64 `json:"dispatchId"`
		}
		if err := json.Unmarshal([]byte(job.Payload), &payload); err != nil || payload.DispatchID <= 0 {
			return nil
		}
		tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
		if err != nil {
			return err
		}
		defer tx.Rollback()
		record, err := s.loadEmailDispatchByID(ctx, tx, payload.DispatchID)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				return nil
			}
			return err
		}
		if record.Status == EmailDispatchStatusUnknown || record.Status == EmailDispatchStatusDispatching {
			if _, err := s.exec(ctx, tx, `UPDATE client_email_dispatches SET status = 'reconciliation', last_error = 'attempts-exhausted', updated_at = ?, completed_at = ? WHERE workspace_id = ? AND id = ?`, formatTime(s.now().UTC()), formatTime(s.now().UTC()), record.WorkspaceID, payload.DispatchID); err != nil {
				return err
			}
		}
		return tx.Commit()
	}
}

func (s *Service) deliverQueuedEmailDispatch(ctx context.Context, dispatchID int64, job jobs.Job) (EmailDispatch, error) {
	record, err := s.loadEmailDispatchByID(ctx, s.db, dispatchID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return EmailDispatch{}, nil
		}
		return EmailDispatch{}, err
	}
	switch record.Status {
	case EmailDispatchStatusAccepted, EmailDispatchStatusDelivered, EmailDispatchStatusSuppressed,
		EmailDispatchStatusCanceled, EmailDispatchStatusReconciliation:
		return record.EmailDispatch, nil
	}
	template, ok := s.emailDispatchTemplate(record.Template)
	if !ok || template.Render == nil || template.Purpose != record.Purpose {
		tx, txErr := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
		if txErr != nil {
			return EmailDispatch{}, txErr
		}
		defer tx.Rollback()
		reason := "template-unavailable"
		if _, err := s.exec(ctx, tx, `UPDATE client_email_dispatches SET status = 'suppressed', last_error = ?, updated_at = ?, completed_at = ? WHERE workspace_id = ? AND id = ? AND status IN ('queued', 'failed')`, reason, formatTime(s.now().UTC()), formatTime(s.now().UTC()), record.WorkspaceID, record.IDInt); err != nil {
			return EmailDispatch{}, err
		}
		if err := tx.Commit(); err != nil {
			return EmailDispatch{}, err
		}
		updated, loadErr := s.loadEmailDispatchByID(ctx, s.db, record.IDInt)
		if loadErr != nil {
			return EmailDispatch{}, loadErr
		}
		return updated.EmailDispatch, nil
	}
	recordView := record.EmailDispatch
	request := EmailDispatchRequest{
		WorkspaceID:      record.WorkspaceID,
		ClientID:         record.ClientIDInt,
		Purpose:          record.Purpose,
		Template:         record.Template,
		SourceType:       record.SourceType,
		SourceID:         record.SourceID,
		SourceVersion:    record.SourceVersion,
		RequestKey:       record.RequestKey,
		RequesterUserID:  identity.UserID(record.RequesterUserID.Int64),
		RequesterTokenID: identity.APITokenID(record.RequesterTokenID.Int64),
	}
	request.Admit = func(ctx context.Context, tx *sql.Tx, snapshot EmailDispatchSnapshot) (EmailDispatchContent, error) {
		result, err := s.exec(ctx, tx, `UPDATE background_jobs SET status = status WHERE id = ? AND workspace_id = ? AND status = 'running' AND lease_token = ?`, job.ID, record.WorkspaceID, job.LeaseToken)
		if err != nil {
			return EmailDispatchContent{}, err
		}
		if rows, err := result.RowsAffected(); err != nil {
			return EmailDispatchContent{}, err
		} else if rows != 1 {
			return EmailDispatchContent{}, ErrEmailDispatchLeaseLost
		}
		if request.RequesterUserID == 0 {
			return EmailDispatchContent{}, identity.ErrForbidden
		}
		var actor identity.Principal
		if request.RequesterTokenID != 0 {
			actor, err = s.auth.BackgroundPrincipalInTx(ctx, tx, record.WorkspaceID, request.RequesterUserID, request.RequesterTokenID)
		} else {
			actor = identity.Principal{UserID: request.RequesterUserID, WorkspaceID: record.WorkspaceID, AuthMethod: "session"}
		}
		if err != nil {
			return EmailDispatchContent{}, err
		}
		plan, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, record.WorkspaceID, "communication_preferences:create")
		if err != nil || !plan.Allows(clientAttributes(snapshot.Client)) {
			return EmailDispatchContent{}, identity.ErrForbidden
		}
		if record.SourceType == followUpSourceType {
			followUpPlan, followUpErr := s.auth.PlanResourceAccessInTx(ctx, tx, actor, record.WorkspaceID, "client_followups:create")
			if followUpErr != nil || !followUpPlan.Allows(clientAttributes(snapshot.Client)) {
				return EmailDispatchContent{}, identity.ErrForbidden
			}
		}
		read, err := s.auth.PlanResourceAccessInTx(ctx, tx, actor, record.WorkspaceID, clientRead)
		if err != nil || !read.Allows(clientAttributes(snapshot.Client)) {
			return EmailDispatchContent{}, identity.ErrForbidden
		}
		return template.Render(ctx, tx, snapshot, recordView)
	}
	dispatch, err := s.DeliverClientEmail(ctx, request)
	if err != nil {
		if errors.Is(err, ErrEmailDispatchLeaseLost) || errors.Is(err, ErrEmailDispatchSuppressed) {
			return dispatch, nil
		}
		return dispatch, err
	}
	return dispatch, nil
}

// ListEmailDispatches returns a bounded newest-first history for one client.
func (s *Service) ListEmailDispatches(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, clientID ClientID, limit, page int) ([]EmailDispatch, error) {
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
	rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, `SELECT `+emailDispatchColumns+` FROM client_email_dispatches WHERE workspace_id = ? AND client_id = ? ORDER BY id DESC LIMIT ? OFFSET ?`), workspaceID, clientID, limit, (page-1)*limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]EmailDispatch, 0)
	for rows.Next() {
		record, err := scanEmailDispatch(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, record.EmailDispatch)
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

// RecordEmailDispatchDelivery records verified provider delivery evidence and
// deduplicates repeated provider event identifiers.
func (s *Service) RecordEmailDispatchDelivery(ctx context.Context, workspaceID identity.WorkspaceID, providerMessageID, providerEventID string, at time.Time) error {
	if workspaceID == 0 || strings.TrimSpace(providerMessageID) == "" || strings.TrimSpace(providerEventID) == "" {
		return ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var dispatchID int64
	err = s.queryRow(ctx, tx, `SELECT id FROM client_email_dispatches WHERE workspace_id = ? AND provider_message_id = ? ORDER BY id DESC LIMIT 1`, workspaceID, providerMessageID).Scan(&dispatchID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	result, err := s.exec(ctx, tx, `INSERT INTO client_email_dispatch_events (workspace_id, dispatch_id, kind, status, detail, provider_event_id, created_at) VALUES (?, ?, 'outcome', 'delivered', 'provider-delivered', ?, ?) ON CONFLICT (workspace_id, provider_event_id) DO NOTHING`, workspaceID, dispatchID, providerEventID, formatTime(at.UTC()))
	if err != nil {
		return err
	}
	if rows, err := result.RowsAffected(); err != nil {
		return err
	} else if rows == 0 {
		return nil
	}
	_, err = s.exec(ctx, tx, `UPDATE client_email_dispatches SET status = 'delivered', updated_at = ?, completed_at = COALESCE(completed_at, ?) WHERE workspace_id = ? AND id = ? AND status IN ('accepted', 'delivered')`, formatTime(at.UTC()), formatTime(at.UTC()), workspaceID, dispatchID)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) emailDispatchSnapshotTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, clientID ClientID, client Client, purpose, template string, now time.Time) (EmailDispatchSnapshot, string, error) {
	snapshot := EmailDispatchSnapshot{Client: client, Recipient: client.Email, Now: now}
	if client.ArchivedAt != nil {
		return snapshot, "client-archived", nil
	}
	historyEmail, historyMethod, historyCreated := "", "", ""
	err := s.queryRow(ctx, tx, `SELECT email, method, created_at FROM client_email_verification_history WHERE workspace_id = ? AND client_id = ? ORDER BY id DESC LIMIT 1`, workspaceID, clientID).Scan(&historyEmail, &historyMethod, &historyCreated)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (client.Email == "" || historyEmail != client.Email || historyMethod == "address_changed")) {
		return snapshot, "email-unverified", nil
	}
	if err != nil {
		return EmailDispatchSnapshot{}, "", err
	}
	verifiedAt, err := time.Parse(emailVerificationTimeLayout, historyCreated)
	if err != nil {
		return EmailDispatchSnapshot{}, "", err
	}
	snapshot.VerifiedAt, snapshot.VerificationMethod = verifiedAt, historyMethod
	if purpose == EmailDispatchPurposeOperational {
		var preference CommunicationPreference
		var actorID sql.NullInt64
		var prefCreated string
		err = s.queryRow(ctx, tx, `SELECT id, actor_id, purpose, channel, decision, source, policy_version, wording, address, created_at FROM client_communication_preference_events WHERE workspace_id = ? AND client_id = ? AND purpose = ? AND channel = 'email' ORDER BY id DESC LIMIT 1`, workspaceID, clientID, purpose).Scan(&preference.Version, &actorID, &preference.Purpose, &preference.Channel, &preference.Decision, &preference.Source, &preference.PolicyVersion, &preference.Wording, &preference.Address, &prefCreated)
		if err == nil {
			if preference.CreatedAt, err = parseTime(prefCreated); err != nil {
				return EmailDispatchSnapshot{}, "", err
			}
			if actorID.Valid {
				id := identity.UserID(actorID.Int64)
				preference.ActorID = &id
			}
			preference.ClientID = clientID
			snapshot.Preference = preference
			snapshot.GrantVersion = preference.Version
			// A recorded operational withdrawal still suppresses operational mail.
			if preference.Decision != "granted" {
				return snapshot, "consent-withdrawn", nil
			}
		} else if !errors.Is(err, sql.ErrNoRows) {
			return EmailDispatchSnapshot{}, "", err
		}
		// Receivable reminders carry their own owner/admin-approved template and
		// lawful-basis settings, rechecked inside the finance dispatch admission.
		if template == EmailDispatchTemplateReceivableReminder {
			return snapshot, "", nil
		}
		approval, err := workspaceemail.LoadOperationalApprovalTx(ctx, tx, s.driver, workspaceID)
		if err != nil {
			return EmailDispatchSnapshot{}, "", err
		}
		if !approval.Effective {
			reason := approval.Reason
			if reason == "" {
				reason = workspaceemail.OperationalBasisReasonMissing
			}
			return snapshot, reason, nil
		}
		return snapshot, "", nil
	}
	var preference CommunicationPreference
	var actorID sql.NullInt64
	var prefCreated string
	err = s.queryRow(ctx, tx, `SELECT id, actor_id, purpose, channel, decision, source, policy_version, wording, address, created_at FROM client_communication_preference_events WHERE workspace_id = ? AND client_id = ? AND purpose = ? AND channel = 'email' ORDER BY id DESC LIMIT 1`, workspaceID, clientID, purpose).Scan(&preference.Version, &actorID, &preference.Purpose, &preference.Channel, &preference.Decision, &preference.Source, &preference.PolicyVersion, &preference.Wording, &preference.Address, &prefCreated)
	if errors.Is(err, sql.ErrNoRows) {
		return snapshot, "consent-missing", nil
	}
	if err != nil {
		return EmailDispatchSnapshot{}, "", err
	}
	if preference.CreatedAt, err = parseTime(prefCreated); err != nil {
		return EmailDispatchSnapshot{}, "", err
	}
	if actorID.Valid {
		id := identity.UserID(actorID.Int64)
		preference.ActorID = &id
	}
	preference.ClientID = clientID
	snapshot.Preference = preference
	snapshot.GrantVersion = preference.Version
	switch {
	case preference.Decision != "granted":
		return snapshot, "consent-withdrawn", nil
	case strings.TrimSpace(preference.Address) == "" || preference.Address != client.Email:
		return snapshot, "address-mismatch", nil
	case strings.TrimSpace(preference.PolicyVersion) == "" || strings.TrimSpace(preference.Wording) == "":
		return snapshot, "consent-missing", nil
	}
	var changed int
	if err := s.queryRow(ctx, tx, `SELECT COUNT(*) FROM client_email_verification_history WHERE workspace_id = ? AND client_id = ? AND method = 'address_changed' AND created_at >= ?`, workspaceID, clientID, prefCreated).Scan(&changed); err != nil {
		return EmailDispatchSnapshot{}, "", err
	}
	if changed > 0 {
		return snapshot, "address-changed-after-grant", nil
	}
	return snapshot, "", nil
}

func (s *Service) suppressPendingEmailDispatchesTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, clientID ClientID, purpose, reason string, now time.Time) error {
	query := `SELECT id FROM client_email_dispatches WHERE workspace_id = ? AND client_id = ? AND channel = 'email' AND status = 'queued'`
	args := []any{workspaceID, clientID}
	if purpose != "" {
		query += ` AND purpose = ?`
		args = append(args, purpose)
	}
	if err := s.suppressFollowUpsTx(ctx, tx, workspaceID, clientID, purpose, "", 0, reason, now); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, database.Rebind(s.driver, query), args...)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, id := range ids {
		result, err := s.exec(ctx, tx, `UPDATE client_email_dispatches SET status = 'suppressed', last_error = ?, updated_at = ?, completed_at = ? WHERE workspace_id = ? AND id = ? AND status = 'queued'`, reason, formatTime(now), formatTime(now), workspaceID, id)
		if err != nil {
			return err
		}
		if changed, err := result.RowsAffected(); err != nil {
			return err
		} else if changed == 0 {
			continue
		}
		if _, err := s.exec(ctx, tx, `INSERT INTO client_email_dispatch_events (workspace_id, dispatch_id, kind, status, detail, created_at) VALUES (?, ?, 'suppressed', 'suppressed', ?, ?)`, workspaceID, id, reason, formatTime(now)); err != nil {
			return err
		}
	}
	return nil
}

const emailDispatchColumns = `id, workspace_id, client_id, purpose, channel, template, source_type, source_id, source_version, request_key, recipient_address, grant_version, status, attempt_count, idempotency_key, request_hash, token_key_version, provider_message_id, last_error, requester_user_id, requester_token_id, created_at, updated_at, first_attempt_at, last_attempt_at, completed_at`

func scanEmailDispatch(row scanner) (emailDispatchRecord, error) {
	var record emailDispatchRecord
	var created, updated string
	var firstAttempt, lastAttempt, completed sql.NullString
	if err := row.Scan(
		&record.IDInt, &record.WorkspaceID, &record.ClientIDInt, &record.Purpose, &record.Channel,
		&record.Template, &record.SourceType, &record.SourceID, &record.SourceVersion, &record.RequestKey,
		&record.RecipientAddress, &record.GrantVersion, &record.Status, &record.AttemptCount,
		&record.IdempotencyKey, &record.RequestHash, &record.TokenKeyVersion, &record.ProviderMessageID,
		&record.LastError, &record.RequesterUserID, &record.RequesterTokenID,
		&created, &updated, &firstAttempt, &lastAttempt, &completed,
	); err != nil {
		return emailDispatchRecord{}, err
	}
	var err error
	if record.CreatedAt, err = parseTime(created); err != nil {
		return emailDispatchRecord{}, err
	}
	if record.UpdatedAt, err = parseTime(updated); err != nil {
		return emailDispatchRecord{}, err
	}
	if firstAttempt.Valid {
		value, err := parseTime(firstAttempt.String)
		if err != nil {
			return emailDispatchRecord{}, err
		}
		record.FirstAttemptAt = &value
	}
	if lastAttempt.Valid {
		value, err := parseTime(lastAttempt.String)
		if err != nil {
			return emailDispatchRecord{}, err
		}
		record.LastAttemptAt = &value
	}
	if completed.Valid {
		value, err := parseTime(completed.String)
		if err != nil {
			return emailDispatchRecord{}, err
		}
		record.CompletedAt = &value
	}
	record.EmailDispatch.ID = fmt.Sprintf("%d", record.IDInt)
	record.EmailDispatch.ClientID = record.ClientIDInt.String()
	return record, nil
}

func (s *Service) loadEmailDispatchByID(ctx context.Context, queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, id int64) (emailDispatchRecord, error) {
	record, err := scanEmailDispatch(s.queryRow(ctx, queryer, `SELECT `+emailDispatchColumns+` FROM client_email_dispatches WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return emailDispatchRecord{}, ErrNotFound
	}
	return record, err
}

func (s *Service) loadEmailDispatchByRequestKey(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, requestKey string) (emailDispatchRecord, error) {
	record, err := scanEmailDispatch(s.queryRow(ctx, tx, `SELECT `+emailDispatchColumns+` FROM client_email_dispatches WHERE workspace_id = ? AND request_key = ?`, workspaceID, requestKey))
	if errors.Is(err, sql.ErrNoRows) {
		return emailDispatchRecord{}, ErrNotFound
	}
	return record, err
}

func (s *Service) loadEmailDispatchOptional(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, requestKey string) (emailDispatchRecord, bool, error) {
	record, err := scanEmailDispatch(s.queryRow(ctx, tx, `SELECT `+emailDispatchColumns+` FROM client_email_dispatches WHERE workspace_id = ? AND request_key = ?`, workspaceID, requestKey))
	if errors.Is(err, sql.ErrNoRows) {
		return emailDispatchRecord{}, false, nil
	}
	if err != nil {
		return emailDispatchRecord{}, false, err
	}
	return record, true, nil
}
