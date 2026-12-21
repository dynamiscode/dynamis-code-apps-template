package assistant

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/workspaceai"
)

type queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

type delegationRow struct {
	ID             int64
	WorkspaceID    identity.WorkspaceID
	ConversationID int64
	RunID          int64
	UserID         identity.UserID
	SessionID      string
	TokenHash      string
	AllowedJSON    string
	ExpiresAt      time.Time
	CreatedAt      time.Time
	RevokedAt      *time.Time
}

type Renewal struct {
	DelegationSecret string    `json:"-"`
	ExpiresAt        time.Time `json:"expiresAt"`
}

type WorkerProviderConfig struct {
	Provider         string `json:"provider"`
	Model            string `json:"model"`
	ReasoningLevel   string `json:"reasoningLevel"`
	APIKey           string `json:"apiKey"`
	BaseURL          string `json:"baseUrl,omitempty"`
	Endpoint         string `json:"endpoint,omitempty"`
	Region           string `json:"region,omitempty"`
	Deployment       string `json:"deployment,omitempty"`
	AccessKeyID      string `json:"accessKeyId,omitempty"`
	SecretAccessKey  string `json:"secretAccessKey,omitempty"`
	TraitsKnown      bool   `json:"traitsKnown,omitempty"`
	Tools            bool   `json:"tools,omitempty"`
	Vision           bool   `json:"vision,omitempty"`
	StructuredOutput bool   `json:"structuredOutput,omitempty"`
	MaxOutputTokens  int    `json:"maxOutputTokens"`
	RequestKey       string `json:"requestKey,omitempty"`
}

type OperationApply func(ctx context.Context, tx *sql.Tx, principal identity.Principal) (AppliedOperation, error)

func DefaultAllowedOperations() []string {
	return []string{
		OperationRunContext, OperationRunEmit, OperationRunComplete, OperationRunFail,
		OperationRunRenew, OperationRunOperation, OperationRunTool, OperationProviderCredential, OperationProviderState,
		OperationBudgetReserve, OperationBudgetSettle,
	}
}

func defaultAllowedOperations() []string { return DefaultAllowedOperations() }

func runProvider(policy workspaceai.Policy, run runRow) string {
	if run.Provider != "" {
		return run.Provider
	}
	if option, ok := policy.ModelOption(run.ProviderModel); ok {
		return modelProvider(policy, option)
	}
	return modelProvider(policy, workspaceai.ModelOption{})
}

func containsOperation(allowed []string, operation string) bool {
	for _, item := range allowed {
		if item == operation {
			return true
		}
	}
	return false
}

func (s *Service) issueDelegationTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, conversationKey, runKey int64, userID identity.UserID, sessionID string, sessionExpires time.Time, allowed []string, now time.Time) (string, Delegation, error) {
	if sessionID == "" {
		return "", Delegation{}, ErrDelegationInvalid
	}
	expires := now.Add(DelegationMaxLifetime)
	if expires.After(sessionExpires) {
		expires = sessionExpires
	}
	if !expires.After(now) {
		return "", Delegation{}, ErrDelegationInvalid
	}
	secret, err := randomSecret()
	if err != nil {
		return "", Delegation{}, err
	}
	encoded, err := json.Marshal(allowed)
	if err != nil {
		return "", Delegation{}, err
	}
	var delegationID int64
	if err := s.queryRow(ctx, tx, `
		INSERT INTO ai_run_delegations (
			workspace_id, conversation_id, run_id, user_id, session_id, token_hash,
			allowed_operations, expires_at, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id
	`, workspaceID, conversationKey, runKey, userID, sessionID, hashSecret(secret), string(encoded), stamp(expires), stamp(now)).Scan(&delegationID); err != nil {
		return "", Delegation{}, err
	}
	return secret, Delegation{
		ID: delegationID, WorkspaceID: workspaceID, ConversationID: conversationKey, RunID: runKey,
		UserID: userID, SessionID: sessionID, Allowed: append([]string(nil), allowed...),
		ExpiresAt: expires, CreatedAt: now,
	}, nil
}

// IssueDelegationForRun issues a scoped delegation for an existing active run.
// It is used by tests and internal orchestration, never exposed to the browser.
func (s *Service) IssueDelegationForRun(ctx context.Context, actor identity.Principal, session identity.Session, workspaceID identity.WorkspaceID, conversationKey, runKey int64, allowed []string) (string, Delegation, error) {
	principal, err := s.authorizeMember(ctx, actor, session, workspaceID)
	if err != nil {
		return "", Delegation{}, err
	}
	now := s.now().UTC()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return "", Delegation{}, err
	}
	defer tx.Rollback()
	if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, principal, workspaceID, identity.WorkspaceRead); err != nil {
		return "", Delegation{}, err
	}
	run, err := s.loadRunTx(ctx, tx, workspaceID, conversationKey, runKey)
	if err != nil {
		return "", Delegation{}, err
	}
	if run.AuthorUserID != actor.UserID || !activeRunStatuses[run.Status] {
		return "", Delegation{}, ErrRunNotActive
	}
	secret, delegation, err := s.issueDelegationTx(ctx, tx, workspaceID, conversationKey, runKey, actor.UserID, session.ID, session.ExpiresAt, allowed, now)
	if err != nil {
		return "", Delegation{}, err
	}
	if err := tx.Commit(); err != nil {
		return "", Delegation{}, err
	}
	return secret, delegation, nil
}

func (s *Service) lookupDelegation(ctx context.Context, queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, secret string) (delegationRow, error) {
	var row delegationRow
	var allowed, expiresAt, createdAt string
	var revokedAt sql.NullString
	err := s.queryRow(ctx, queryer, `
		SELECT id, workspace_id, conversation_id, run_id, user_id, session_id, token_hash,
			allowed_operations, expires_at, revoked_at, created_at
		FROM ai_run_delegations WHERE token_hash = ?
	`, hashSecret(secret)).Scan(
		&row.ID, &row.WorkspaceID, &row.ConversationID, &row.RunID, &row.UserID, &row.SessionID,
		&row.TokenHash, &allowed, &expiresAt, &revokedAt, &createdAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return delegationRow{}, ErrDelegationInvalid
	}
	if err != nil {
		return delegationRow{}, err
	}
	row.AllowedJSON = allowed
	row.ExpiresAt = parseStamp(expiresAt)
	row.CreatedAt = parseStamp(createdAt)
	if revokedAt.Valid {
		stamp := parseStamp(revokedAt.String)
		row.RevokedAt = &stamp
	}
	return row, nil
}

func (r delegationRow) allowed() []string {
	var allowed []string
	_ = json.Unmarshal([]byte(r.AllowedJSON), &allowed)
	return allowed
}

type verifiedContext struct {
	delegation delegationRow
	principal  identity.Principal
	runtime    workspaceai.RuntimeStatus
}

func (s *Service) precheckDelegation(ctx context.Context, req DelegationRequest) (verifiedContext, error) {
	if err := s.recoveryBlocked(ctx); err != nil {
		return verifiedContext{}, err
	}
	if strings.TrimSpace(req.Secret) == "" || req.WorkspaceID <= 0 || req.ConversationID <= 0 || req.RunID <= 0 || strings.TrimSpace(req.Operation) == "" {
		return verifiedContext{}, ErrDelegationInvalid
	}
	row, err := s.lookupDelegation(ctx, s.db, req.Secret)
	if err != nil {
		return verifiedContext{}, err
	}
	if row.WorkspaceID != req.WorkspaceID || row.ConversationID != req.ConversationID || row.RunID != req.RunID {
		return verifiedContext{}, ErrDelegationInvalid
	}
	if !containsOperation(row.allowed(), req.Operation) {
		return verifiedContext{}, ErrOperationNotAllowed
	}
	now := s.now().UTC()
	if !row.ExpiresAt.After(now) {
		s.pauseAuthority(ctx, row.WorkspaceID, row.ConversationID, row.RunID, "authority_expired")
		return verifiedContext{}, ErrDelegationExpired
	}
	if row.RevokedAt != nil {
		code, err := s.policyStoppedCode(ctx, row)
		if err != nil {
			return verifiedContext{}, err
		}
		switch code {
		case PolicyReasonAIDisabled:
			return verifiedContext{}, ErrAIUnavailable
		case PolicyReasonModelChanged:
			return verifiedContext{}, ErrProviderModelChanged
		case PolicyReasonAccessRevoked:
			return verifiedContext{}, ErrAccessNotGranted
		case "authority_expired":
			return verifiedContext{}, ErrAuthorityRevoked
		default:
			return verifiedContext{}, ErrDelegationInvalid
		}
	}
	session, err := s.auth.ActiveSession(ctx, row.SessionID)
	if err != nil || session.UserID != row.UserID {
		s.pauseAuthority(ctx, row.WorkspaceID, row.ConversationID, row.RunID, "authority_expired")
		return verifiedContext{}, ErrAuthorityRevoked
	}
	if row.ExpiresAt.After(session.ExpiresAt) {
		s.pauseAuthority(ctx, row.WorkspaceID, row.ConversationID, row.RunID, "authority_expired")
		return verifiedContext{}, ErrAuthorityRevoked
	}
	principal, err := s.auth.Authorize(ctx, row.UserID, row.WorkspaceID, identity.WorkspaceRead)
	if err != nil {
		s.pauseAuthority(ctx, row.WorkspaceID, row.ConversationID, row.RunID, "authority_expired")
		return verifiedContext{}, ErrAuthorityRevoked
	}
	policy, err := s.settings.PolicyFor(ctx, row.WorkspaceID)
	if err != nil {
		return verifiedContext{}, err
	}
	if !policy.ActivationGateOpen || policy.Status == workspaceai.StatusActivationBlocked {
		s.pauseAuthority(ctx, row.WorkspaceID, row.ConversationID, row.RunID, PolicyReasonAIDisabled)
		return verifiedContext{}, ErrActivationBlocked
	}
	if !policy.Enabled || policy.Status != workspaceai.StatusEnabled {
		s.pauseAuthority(ctx, row.WorkspaceID, row.ConversationID, row.RunID, PolicyReasonAIDisabled)
		return verifiedContext{}, ErrAIUnavailable
	}
	access, err := s.settings.AccessFor(ctx, row.WorkspaceID, row.UserID, principal.Role)
	if err != nil {
		return verifiedContext{}, err
	}
	if !access.Allowed {
		s.pauseAuthority(ctx, row.WorkspaceID, row.ConversationID, row.RunID, PolicyReasonAccessRevoked)
		return verifiedContext{}, ErrAccessNotGranted
	}
	var run runRow
	err = s.queryRow(ctx, s.db, `
		SELECT id, workspace_id, conversation_id, author_user_id, session_id, assistant_message_id,
			status, error_code, provider, provider_model, provider_reasoning, start_intent_id, outcome_state, budget_state, reserved_budget_cents, mode
		FROM ai_runs WHERE id = ? AND workspace_id = ? AND conversation_id = ?
	`, req.RunID, req.WorkspaceID, req.ConversationID).Scan(
		&run.ID, &run.WorkspaceID, &run.ConversationID, &run.AuthorUserID, &run.SessionID,
		&run.AssistantMessageID, &run.Status, &run.ErrorCode, &run.Provider, &run.ProviderModel, &run.ProviderReasoning, &run.StartIntentID,
		&run.OutcomeState, &run.BudgetState, &run.ReservedBudget, &run.Mode,
	)
	if err != nil || run.AuthorUserID != row.UserID {
		return verifiedContext{}, ErrDelegationInvalid
	}
	if !activeRunStatuses[run.Status] {
		return verifiedContext{}, ErrRunNotActive
	}
	if run.ProviderModel == "" || !policy.Allows(run.ProviderModel, run.ProviderReasoning) {
		s.pauseAuthority(ctx, row.WorkspaceID, row.ConversationID, row.RunID, PolicyReasonModelChanged)
		return verifiedContext{}, ErrProviderModelChanged
	}
	if run.SessionID != row.SessionID {
		s.pauseAuthority(ctx, row.WorkspaceID, row.ConversationID, row.RunID, "authority_expired")
		return verifiedContext{}, ErrAuthorityRevoked
	}
	if run.Mode != ModeRequireApproval && run.Mode != ModeAuto && run.Mode != ModeUnrestricted {
		return verifiedContext{}, ErrModeNotGranted
	}
	if run.Mode == ModeAuto || run.Mode == ModeUnrestricted {
		auto, err := s.settings.AutoFor(ctx, row.WorkspaceID, row.UserID, principal.Role)
		if err != nil {
			return verifiedContext{}, err
		}
		unrestricted, err := s.settings.UnrestrictedFor(ctx, row.WorkspaceID, row.UserID, principal.Role)
		if err != nil {
			return verifiedContext{}, err
		}
		if reason := modeFallbackReason(run.Mode, auto, unrestricted); reason != "" {
			s.pauseAuthority(ctx, row.WorkspaceID, row.ConversationID, row.RunID, reason)
			return verifiedContext{}, ErrModeNotGranted
		}
	}
	return verifiedContext{delegation: row, principal: principal, runtime: workspaceai.RuntimeStatus{
		Configured: policy.Configured, Provider: policy.Provider, Model: policy.DefaultModel,
		Models: policy.Models, Enabled: policy.Enabled, ActivationGateOpen: policy.ActivationGateOpen, Status: policy.Status,
	}}, nil
}

func (s *Service) policyStoppedCode(ctx context.Context, row delegationRow) (string, error) {
	var code string
	err := s.queryRow(ctx, s.db, `SELECT error_code FROM ai_runs WHERE id = ? AND workspace_id = ? AND conversation_id = ?`, row.RunID, row.WorkspaceID, row.ConversationID).Scan(&code)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrDelegationInvalid
	}
	if err != nil {
		return "", err
	}
	return code, nil
}

// verifyDelegationTx rechecks every authority dimension inside the protected
// operation transaction, including session revocation/expiry, membership/role,
// AI enablement, run state, and model identity.
func (s *Service) verifyDelegationTx(ctx context.Context, tx *sql.Tx, req DelegationRequest, expectedRole identity.Role, now time.Time) (delegationRow, runRow, error) {
	if err := s.recoveryBlockedTx(ctx, tx); err != nil {
		return delegationRow{}, runRow{}, err
	}
	row, err := s.lookupDelegation(ctx, tx, req.Secret)
	if err != nil {
		return delegationRow{}, runRow{}, err
	}
	if row.WorkspaceID != req.WorkspaceID || row.ConversationID != req.ConversationID || row.RunID != req.RunID {
		return delegationRow{}, runRow{}, ErrDelegationInvalid
	}
	if !containsOperation(row.allowed(), req.Operation) {
		return delegationRow{}, runRow{}, ErrOperationNotAllowed
	}
	if !row.ExpiresAt.After(now) {
		return delegationRow{}, runRow{}, ErrDelegationExpired
	}
	if row.RevokedAt != nil {
		return delegationRow{}, runRow{}, ErrDelegationInvalid
	}
	var csrfHash string
	_ = csrfHash
	var revokedAt sql.NullString
	var expiresAt string
	var sessionUser int64
	err = s.queryRow(ctx, tx, `SELECT user_id, expires_at, revoked_at FROM sessions WHERE id = ?`, row.SessionID).Scan(&sessionUser, &expiresAt, &revokedAt)
	if errors.Is(err, sql.ErrNoRows) || revokedAt.Valid || sessionUser != int64(row.UserID) || !parseStamp(expiresAt).After(now) {
		return delegationRow{}, runRow{}, ErrAuthorityRevoked
	}
	if row.ExpiresAt.After(parseStamp(expiresAt)) {
		return delegationRow{}, runRow{}, ErrAuthorityRevoked
	}
	var role string
	err = s.queryRow(ctx, tx, `
		SELECT m.role FROM workspace_members m
		JOIN workspaces w ON w.id = m.workspace_id
		WHERE m.workspace_id = ? AND m.user_id = ?
			AND NOT EXISTS (SELECT 1 FROM managed_workspace_deletions d WHERE d.workspace_id = w.id)
	`, row.WorkspaceID, row.UserID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return delegationRow{}, runRow{}, ErrAuthorityRevoked
	}
	if err != nil {
		return delegationRow{}, runRow{}, err
	}
	if expectedRole != "" && role != string(expectedRole) {
		return delegationRow{}, runRow{}, ErrAuthorityRevoked
	}
	if !s.settings.ActivationGateOpen() {
		return delegationRow{}, runRow{}, ErrActivationBlocked
	}
	policy, err := s.settings.PolicyForTx(ctx, tx, row.WorkspaceID)
	if err != nil {
		return delegationRow{}, runRow{}, err
	}
	if !policy.Enabled || policy.Status != workspaceai.StatusEnabled {
		return delegationRow{}, runRow{}, ErrAIUnavailable
	}
	access, err := s.settings.AccessForTx(ctx, tx, row.WorkspaceID, row.UserID, identity.Role(role))
	if err != nil {
		return delegationRow{}, runRow{}, err
	}
	if !access.Allowed {
		return delegationRow{}, runRow{}, ErrAccessNotGranted
	}
	var convAuthor int64
	var deletionState, convMode string
	err = s.queryRow(ctx, tx, `SELECT author_user_id, deletion_state, mode FROM ai_conversations WHERE id = ? AND workspace_id = ?`, row.ConversationID, row.WorkspaceID).Scan(&convAuthor, &deletionState, &convMode)
	if errors.Is(err, sql.ErrNoRows) || convAuthor != int64(row.UserID) || deletionState != DeletionStateActive {
		return delegationRow{}, runRow{}, ErrDelegationInvalid
	}
	if err != nil {
		return delegationRow{}, runRow{}, err
	}
	run, err := s.loadRunTx(ctx, tx, row.WorkspaceID, row.ConversationID, row.RunID)
	if err != nil {
		return delegationRow{}, runRow{}, err
	}
	if run.AuthorUserID != row.UserID || run.SessionID != row.SessionID {
		return delegationRow{}, runRow{}, ErrDelegationInvalid
	}
	if !activeRunStatuses[run.Status] {
		return delegationRow{}, runRow{}, ErrRunNotActive
	}
	if run.ProviderModel == "" || !policy.Allows(run.ProviderModel, run.ProviderReasoning) {
		return delegationRow{}, runRow{}, ErrProviderModelChanged
	}
	if err := s.settings.RequireProviderPrivacyTx(ctx, tx, row.WorkspaceID, runProvider(policy, run), run.ProviderModel); err != nil {
		return delegationRow{}, runRow{}, err
	}
	if run.Mode != ModeRequireApproval && run.Mode != ModeAuto && run.Mode != ModeUnrestricted {
		return delegationRow{}, runRow{}, ErrModeNotGranted
	}
	if run.Mode == ModeAuto || run.Mode == ModeUnrestricted {
		if convMode != run.Mode {
			return delegationRow{}, runRow{}, ErrModeNotGranted
		}
		auto, err := s.settings.AutoForTx(ctx, tx, row.WorkspaceID, row.UserID, identity.Role(role))
		if err != nil {
			return delegationRow{}, runRow{}, err
		}
		unrestricted, err := s.settings.UnrestrictedForTx(ctx, tx, row.WorkspaceID, row.UserID, identity.Role(role))
		if err != nil {
			return delegationRow{}, runRow{}, err
		}
		if modeFallbackReason(run.Mode, auto, unrestricted) != "" {
			return delegationRow{}, runRow{}, ErrModeNotGranted
		}
	}
	return row, run, nil
}

func (s *Service) VerifyDelegation(ctx context.Context, req DelegationRequest) (Delegation, error) {
	verified, err := s.precheckDelegation(ctx, req)
	if err != nil {
		return Delegation{}, err
	}
	row := verified.delegation
	return Delegation{
		ID: row.ID, WorkspaceID: row.WorkspaceID, ConversationID: row.ConversationID,
		RunID: row.RunID, UserID: row.UserID, SessionID: row.SessionID,
		Allowed: row.allowed(), ExpiresAt: row.ExpiresAt, CreatedAt: row.CreatedAt,
	}, nil
}

// RenewDelegation rotates the delegation secret and extends expiry for the
// same active session, capped at 15 minutes and never beyond session expiry.
// An expired delegation cannot be renewed: the same user must explicitly
// resume from a fresh authenticated session.
func (s *Service) RenewDelegation(ctx context.Context, req DelegationRequest) (Renewal, error) {
	req.Operation = OperationRunRenew
	verified, err := s.precheckDelegation(ctx, req)
	if err != nil {
		return Renewal{}, err
	}
	now := s.now().UTC()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Renewal{}, err
	}
	defer tx.Rollback()
	row, _, err := s.verifyDelegationTx(ctx, tx, req, verified.principal.Role, now)
	if err != nil {
		tx.Rollback()
		s.pauseIfAuthorityError(ctx, req, err)
		return Renewal{}, err
	}
	var expiresAt string
	if err := s.queryRow(ctx, tx, `SELECT expires_at FROM sessions WHERE id = ?`, row.SessionID).Scan(&expiresAt); err != nil {
		return Renewal{}, err
	}
	sessionExpires := parseStamp(expiresAt)
	newExpiry := now.Add(DelegationMaxLifetime)
	if newExpiry.After(sessionExpires) {
		newExpiry = sessionExpires
	}
	if !newExpiry.After(now) {
		return Renewal{}, ErrDelegationExpired
	}
	secret, err := randomSecret()
	if err != nil {
		return Renewal{}, err
	}
	result, err := s.exec(ctx, tx, `UPDATE ai_run_delegations SET token_hash = ?, expires_at = ? WHERE id = ? AND revoked_at IS NULL`,
		hashSecret(secret), stamp(newExpiry), row.ID)
	if err != nil {
		return Renewal{}, err
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		return Renewal{}, ErrDelegationInvalid
	}
	if err := tx.Commit(); err != nil {
		return Renewal{}, err
	}
	return Renewal{DelegationSecret: secret, ExpiresAt: newExpiry}, nil
}

// PerformOperation atomically checks delegated authority, rejects reuse with
// different arguments, applies the supplied local mutation in the same
// serializable transaction, records the outcome, and audits it. Identical
// retries return the recorded outcome without applying the mutation again.
// Unknown outcomes are recorded and never automatically repeated.
func (s *Service) PerformOperation(ctx context.Context, req DelegationRequest, input OperationInput, apply OperationApply) (OperationResult, error) {
	operationID := strings.TrimSpace(input.OperationID)
	operation := strings.TrimSpace(input.Operation)
	if operationID == "" || len(operationID) > 128 || strings.ContainsFunc(operationID, func(r rune) bool {
		return !(r == '-' || r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9'))
	}) || operation == "" || len(operation) > 128 {
		return OperationResult{}, &InvalidError{Fields: map[string]string{"operation": "The operation identity is invalid."}}
	}
	argsHash, err := canonicalArgsHash(input.Arguments)
	if err != nil {
		return OperationResult{}, &InvalidError{Fields: map[string]string{"arguments": "The operation arguments are invalid."}}
	}
	if req.Operation == "" {
		req.Operation = OperationRunOperation
	}
	verified, err := s.precheckDelegation(ctx, req)
	if err != nil {
		return OperationResult{}, err
	}
	now := s.now().UTC()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return OperationResult{}, err
	}
	defer tx.Rollback()
	delegation, run, err := s.verifyDelegationTx(ctx, tx, req, verified.principal.Role, now)
	if err != nil {
		tx.Rollback()
		s.pauseIfAuthorityError(ctx, req, err)
		return OperationResult{}, err
	}
	var existingOp, existingArgs, existingState, existingOutcome string
	err = s.queryRow(ctx, tx, `SELECT operation, args_hash, state, outcome FROM ai_operations WHERE workspace_id = ? AND operation_id = ?`,
		req.WorkspaceID, operationID).Scan(&existingOp, &existingArgs, &existingState, &existingOutcome)
	if err == nil {
		if existingOp != operation || existingArgs != argsHash {
			return OperationResult{}, ErrOperationConflict
		}
		return OperationResult{OperationID: operationID, State: existingState, Outcome: existingOutcome, Replayed: true}, tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return OperationResult{}, err
	}
	if apply == nil {
		return OperationResult{}, ErrOperationNotAllowed
	}
	applied, err := apply(ctx, tx, verified.principal)
	if err != nil {
		return OperationResult{}, err
	}
	state := applied.State
	if state == "" {
		state = OperationStateRecorded
	}
	if state != OperationStateRecorded && state != OperationStateUnknown {
		return OperationResult{}, ErrInvalidInput
	}
	if _, err := s.exec(ctx, tx, `
		INSERT INTO ai_operations (workspace_id, run_id, operation_id, operation, args_hash, state, outcome, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, req.WorkspaceID, delegation.RunID, operationID, operation, argsHash, state, applied.Outcome, stamp(now), stamp(now)); err != nil {
		return OperationResult{}, err
	}
	if state == OperationStateUnknown {
		if _, err := s.exec(ctx, tx, `
			UPDATE ai_runs SET outcome_state = ?, budget_state = CASE WHEN reserved_budget_cents > 0 THEN ? ELSE budget_state END, updated_at = ?
			WHERE id = ?
		`, OutcomeUnknown, BudgetHeld, stamp(now), run.ID); err != nil {
			return OperationResult{}, err
		}
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
		EventType: "assistant.operation", ActorUserID: delegation.UserID, AuthMethod: verified.principal.AuthMethod,
		WorkspaceID: req.WorkspaceID, TargetType: "ai_run", TargetKey: run.ID,
		Action: operation, Outcome: map[bool]string{true: "success", false: "unknown"}[state == OperationStateRecorded],
		Metadata: auditMetadata(map[string]any{
			"conversationId": req.ConversationID, "runId": req.RunID, "operationId": operationID, "operation": operation,
			"toolName": operation, "mode": run.Mode, "state": state,
		}),
		CreatedAt: now,
	}); err != nil {
		return OperationResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return OperationResult{}, err
	}
	return OperationResult{OperationID: operationID, State: state, Outcome: applied.Outcome}, nil
}

func canonicalArgsHash(raw json.RawMessage) (string, error) {
	if len(raw) == 0 {
		raw = json.RawMessage(`{}`)
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return "", err
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:]), nil
}

func (s *Service) withDelegationTx(ctx context.Context, req DelegationRequest, fn func(context.Context, *sql.Tx, verifiedContext, runRow) error) error {
	verified, err := s.precheckDelegation(ctx, req)
	if err != nil {
		return err
	}
	now := s.now().UTC()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, run, err := s.verifyDelegationTx(ctx, tx, req, verified.principal.Role, now)
	if err != nil {
		tx.Rollback()
		s.pauseIfAuthorityError(ctx, req, err)
		return err
	}
	if err := fn(ctx, tx, verified, run); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) WorkerRunContext(ctx context.Context, req DelegationRequest) (WorkerRunContext, error) {
	req.Operation = OperationRunContext
	verified, err := s.precheckDelegation(ctx, req)
	if err != nil {
		return WorkerRunContext{}, err
	}
	var provider, model, reasoning, runMode, mode string
	var providerState string
	var providerStateKeyVersion int
	if err := s.queryRow(ctx, s.db, `SELECT provider, provider_model, provider_reasoning, mode, provider_state, provider_state_key_version FROM ai_runs WHERE id = ?`, req.RunID).Scan(&provider, &model, &reasoning, &runMode, &providerState, &providerStateKeyVersion); err != nil {
		return WorkerRunContext{}, err
	}
	var providerStateJSON json.RawMessage
	if providerState != "" {
		if s.settings == nil {
			return WorkerRunContext{}, ErrProviderStateUnavailable
		}
		plain, openErr := s.settings.OpenOpaque(providerStateKeyVersion, providerState)
		if openErr != nil || !json.Valid([]byte(plain)) {
			return WorkerRunContext{}, ErrProviderStateUnavailable
		}
		providerStateJSON = json.RawMessage(plain)
	}
	if err := s.queryRow(ctx, s.db, `SELECT mode FROM ai_conversations WHERE id = ?`, req.ConversationID).Scan(&mode); err != nil {
		return WorkerRunContext{}, err
	}
	if runMode != ModeRequireApproval && runMode != ModeAuto && runMode != ModeUnrestricted || mode != runMode {
		return WorkerRunContext{}, ErrModeNotGranted
	}
	if runMode == ModeAuto || runMode == ModeUnrestricted {
		auto, err := s.settings.AutoFor(ctx, req.WorkspaceID, verified.delegation.UserID, verified.principal.Role)
		if err != nil {
			return WorkerRunContext{}, err
		}
		unrestricted, err := s.settings.UnrestrictedFor(ctx, req.WorkspaceID, verified.delegation.UserID, verified.principal.Role)
		if err != nil {
			return WorkerRunContext{}, err
		}
		if reason := modeFallbackReason(runMode, auto, unrestricted); reason != "" {
			s.pauseAuthority(ctx, req.WorkspaceID, req.ConversationID, req.RunID, reason)
			return WorkerRunContext{}, ErrModeNotGranted
		}
	}
	mode = runMode
	rows, err := s.db.QueryContext(ctx, s.bind(`
		SELECT id, role, content, status, created_at, references_json FROM ai_messages
		WHERE conversation_id = ? AND workspace_id = ? ORDER BY id
	`), req.ConversationID, req.WorkspaceID)
	if err != nil {
		return WorkerRunContext{}, err
	}
	messages := make([]Message, 0)
	allReferences := make([]ReferenceInput, 0)
	for rows.Next() {
		var key int64
		var role, content, status, created, rawReferences string
		if err := rows.Scan(&key, &role, &content, &status, &created, &rawReferences); err != nil {
			rows.Close()
			return WorkerRunContext{}, err
		}
		messages = append(messages, Message{ID: MessageIDString(key), Role: role, Content: content, Status: status, CreatedAt: created})
		if refs := parseStoredReferences(rawReferences); len(refs) > 0 {
			allReferences = append(allReferences, refs...)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return WorkerRunContext{}, err
	}
	if err := rows.Close(); err != nil {
		return WorkerRunContext{}, err
	}
	workerReferences := make([]WorkerReference, 0, len(allReferences))
	if len(allReferences) > 0 {
		if s.references == nil {
			for _, ref := range allReferences {
				workerReferences = append(workerReferences, WorkerReference{Kind: ref.Kind, Type: ref.Type})
			}
		} else {
			resolved, resolveErr := s.references.Resolve(ctx, verified.principal, req.WorkspaceID, allReferences)
			if resolveErr != nil {
				return WorkerRunContext{}, resolveErr
			}
			for i, ref := range allReferences {
				if i >= len(resolved) || !resolved[i].Available {
					workerReferences = append(workerReferences, WorkerReference{Kind: ref.Kind, Type: ref.Type})
					continue
				}
				workerReferences = append(workerReferences, WorkerReference{
					Kind: ref.Kind, Type: ref.Type, Available: true,
					Label: resolved[i].Label, Summary: resolved[i].Summary,
					Query: resolved[i].Query, Context: resolved[i].Context,
				})
			}
		}
	}
	tools, err := s.discoveredTools(ctx, verified.principal, req.WorkspaceID)
	if err != nil {
		return WorkerRunContext{}, mapRuntimeError(err)
	}
	skills, err := s.settings.EnabledSkills(ctx, req.WorkspaceID)
	if err != nil {
		return WorkerRunContext{}, err
	}
	guidance := skillGuidance(skills)
	toolDefs := providerToolDefs(tools)
	policy, err := s.settings.PolicyFor(ctx, req.WorkspaceID)
	if err != nil {
		return WorkerRunContext{}, err
	}
	option, ok := policy.ModelOption(model)
	if !ok {
		return WorkerRunContext{}, ErrModelUnavailable
	}
	if option.MaxInputTokens <= 0 {
		return WorkerRunContext{}, &workspaceai.BudgetError{Code: "budget_input_limit_unknown", Scope: workspaceai.BudgetScopeModel}
	}
	encodedMessages, marshalErr := json.Marshal(messages)
	if marshalErr != nil {
		return WorkerRunContext{}, marshalErr
	}
	encodedTools, _ := json.Marshal(toolDefs)
	encodedReferences, _ := json.Marshal(workerReferences)
	encodedGuidance, _ := json.Marshal(guidance)
	upperBound := int64(len(encodedMessages) + len(encodedTools) + len(encodedReferences) + len(encodedGuidance) + len(AssistantPolicy) + len(providerStateJSON))
	if upperBound > option.MaxInputTokens {
		return WorkerRunContext{}, &workspaceai.BudgetError{Code: "budget_context_exceeded", Scope: workspaceai.BudgetScopeModel}
	}
	return WorkerRunContext{
		WorkspaceID: int64(req.WorkspaceID), ConversationID: ConversationIDString(req.ConversationID),
		RunID: RunIDString(req.RunID), Provider: provider, Model: model, ReasoningLevel: reasoning, Messages: messages, Mode: mode,
		Policy: AssistantPolicy, Guidance: guidance, Tools: toolDefs,
		References: workerReferences, ProviderState: providerStateJSON,
	}, nil
}

func (s *Service) applyPinnedTraits(ctx context.Context, queryer queryer, workspaceID identity.WorkspaceID, runID int64, runtime workspaceai.Runtime) (workspaceai.Runtime, error) {
	var snapshotID sql.NullInt64
	var provider string
	if err := s.queryRow(ctx, queryer, `SELECT catalog_snapshot_id, provider FROM ai_runs WHERE id = ? AND workspace_id = ?`, runID, workspaceID).Scan(&snapshotID, &provider); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return runtime, ErrRunNotFound
		}
		return runtime, err
	}
	if !snapshotID.Valid {
		return runtime, nil
	}
	if provider != "" && provider != runtime.Provider {
		return runtime, workspaceai.ErrProviderPrivacyReview
	}
	var tools, vision, streaming, structured int
	if err := s.queryRow(ctx, queryer, `
		SELECT tools, vision, streaming, structured_output FROM ai_catalog_models
		WHERE snapshot_id = ? AND provider = ? AND model = ?
	`, snapshotID.Int64, provider, runtime.Model).Scan(&tools, &vision, &streaming, &structured); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return runtime, nil
		}
		return runtime, err
	}
	runtime.TraitsKnown = true
	runtime.Tools = tools != 0
	runtime.Vision = vision != 0
	runtime.Streaming = streaming != 0
	runtime.StructuredOutput = structured != 0
	return runtime, nil
}

func (s *Service) WorkerProviderConfig(ctx context.Context, req DelegationRequest) (WorkerProviderConfig, error) {
	req.Operation = OperationProviderCredential
	verified, err := s.precheckDelegation(ctx, req)
	if err != nil {
		return WorkerProviderConfig{}, err
	}
	now := s.now().UTC()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return WorkerProviderConfig{}, err
	}
	defer tx.Rollback()
	_, run, err := s.verifyDelegationTx(ctx, tx, req, verified.principal.Role, now)
	if err != nil {
		tx.Rollback()
		s.pauseIfAuthorityError(ctx, req, err)
		return WorkerProviderConfig{}, err
	}
	reservation, found, err := s.settings.LatestHeldReservationForRunTx(ctx, tx, req.WorkspaceID, req.RunID)
	if err != nil {
		return WorkerProviderConfig{}, err
	}
	if !found || reservation.RunID != req.RunID || reservation.Status != workspaceai.BudgetStatusHeld {
		return WorkerProviderConfig{}, &workspaceai.BudgetError{Code: "budget_unavailable", Scope: workspaceai.BudgetScopeWorkspace}
	}
	runtime, err := s.settings.AuthorizeProviderDispatchTx(ctx, tx, req.WorkspaceID, run.Provider, run.ProviderModel, run.ProviderReasoning, now)
	if err != nil {
		return WorkerProviderConfig{}, mapRuntimeError(err)
	}
	pinned, err := s.applyPinnedTraits(ctx, tx, req.WorkspaceID, req.RunID, runtime)
	if err != nil {
		return WorkerProviderConfig{}, err
	}
	if pinned.Tools != runtime.Tools || pinned.Vision != runtime.Vision || pinned.Streaming != runtime.Streaming || pinned.StructuredOutput != runtime.StructuredOutput {
		return WorkerProviderConfig{}, workspaceai.ErrProviderPrivacyReview
	}
	runtime = pinned
	maxOutput := reservation.MaxOutputTokens
	if maxOutput <= 0 || maxOutput > workspaceai.DefaultMaxOutputTokens {
		return WorkerProviderConfig{}, &workspaceai.BudgetError{Code: "budget_output_bound_unknown", Scope: workspaceai.BudgetScopeWorkspace}
	}
	if err := tx.Commit(); err != nil {
		return WorkerProviderConfig{}, err
	}
	return WorkerProviderConfig{
		Provider: runtime.Provider, Model: runtime.Model, ReasoningLevel: runtime.ReasoningLevel,
		APIKey: runtime.APIKey, BaseURL: runtime.BaseURL, Endpoint: runtime.Endpoint, Region: runtime.Region,
		Deployment: runtime.Deployment, AccessKeyID: runtime.AccessKeyID, SecretAccessKey: runtime.SecretAccessKey,
		TraitsKnown: runtime.TraitsKnown, Tools: runtime.Tools, Vision: runtime.Vision, StructuredOutput: runtime.StructuredOutput,
		MaxOutputTokens: int(maxOutput), RequestKey: reservation.RequestKey,
	}, nil
}

func (s *Service) WorkerAppendText(ctx context.Context, req DelegationRequest, text string) error {
	if len(text) == 0 || len(text) > 16*1024 {
		return &InvalidError{Fields: map[string]string{"text": "The streamed text is invalid."}}
	}
	req.Operation = OperationRunEmit
	return s.withDelegationTx(ctx, req, func(ctx context.Context, tx *sql.Tx, verified verifiedContext, run runRow) error {
		now := s.now().UTC()
		var content string
		if err := s.queryRow(ctx, tx, `SELECT content FROM ai_messages WHERE id = ?`, run.AssistantMessageID).Scan(&content); err != nil {
			return err
		}
		if len(content)+len(text) > maxAssistantBytes {
			return &InvalidError{Fields: map[string]string{"text": "The assistant response is too long."}}
		}
		if _, err := s.exec(ctx, tx, `UPDATE ai_messages SET content = ?, status = ?, updated_at = ? WHERE id = ?`, content+text, "generating", stamp(now), run.AssistantMessageID); err != nil {
			return err
		}
		if _, err := s.exec(ctx, tx, `UPDATE ai_runs SET status = ?, updated_at = ? WHERE id = ?`, RunStatusGenerating, stamp(now), run.ID); err != nil {
			return err
		}
		if _, err := s.exec(ctx, tx, `UPDATE ai_conversations SET updated_at = ?, last_activity_at = ? WHERE id = ?`, stamp(now), stamp(now), req.ConversationID); err != nil {
			return err
		}
		return s.insertEventTx(ctx, tx, req.WorkspaceID, req.ConversationID, run.ID, "message.delta", map[string]any{"text": text}, now)
	})
}

func (s *Service) WorkerAppendThinking(ctx context.Context, req DelegationRequest, requestKey, text string) error {
	if len(text) == 0 || len(text) > 16*1024 || !validModelRequestKey(req.RunID, requestKey) {
		return &InvalidError{Fields: map[string]string{"text": "The streamed thinking is invalid."}}
	}
	sourceKey := requestKey + ":thinking"
	req.Operation = OperationRunEmit
	return s.withDelegationTx(ctx, req, func(ctx context.Context, tx *sql.Tx, verified verifiedContext, run runRow) error {
		now := s.now().UTC()
		var messageID int64
		var content string
		err := s.queryRow(ctx, tx, `
			SELECT id, content FROM ai_messages
			WHERE conversation_id = ? AND workspace_id = ? AND role = 'thinking' AND source_key = ?
		`, req.ConversationID, req.WorkspaceID, sourceKey).Scan(&messageID, &content)
		if errors.Is(err, sql.ErrNoRows) {
			if insertErr := s.queryRow(ctx, tx, `
				INSERT INTO ai_messages (workspace_id, conversation_id, author_user_id, role, content, status, references_json, source_key, created_at, updated_at)
				VALUES (?, ?, ?, 'thinking', ?, 'generating', '[]', ?, ?, ?) RETURNING id
			`, req.WorkspaceID, req.ConversationID, run.AuthorUserID, text, sourceKey, stamp(now), stamp(now)).Scan(&messageID); insertErr != nil {
				return insertErr
			}
		} else if err != nil {
			return err
		} else {
			if len(content)+len(text) > maxAssistantBytes {
				return &InvalidError{Fields: map[string]string{"text": "The thinking content is too long."}}
			}
			if _, err := s.exec(ctx, tx, `UPDATE ai_messages SET content = ?, status = 'generating', updated_at = ? WHERE id = ?`, content+text, stamp(now), messageID); err != nil {
				return err
			}
		}
		if _, err := s.exec(ctx, tx, `UPDATE ai_runs SET status = ?, updated_at = ? WHERE id = ?`, RunStatusGenerating, stamp(now), run.ID); err != nil {
			return err
		}
		if _, err := s.exec(ctx, tx, `UPDATE ai_conversations SET updated_at = ?, last_activity_at = ? WHERE id = ?`, stamp(now), stamp(now), req.ConversationID); err != nil {
			return err
		}
		return s.insertEventTx(ctx, tx, req.WorkspaceID, req.ConversationID, run.ID, "thinking.delta", map[string]any{"messageId": MessageIDString(messageID), "text": text}, now)
	})
}

func (s *Service) WorkerCompleteThinking(ctx context.Context, req DelegationRequest, requestKey string) error {
	if !validModelRequestKey(req.RunID, requestKey) {
		return &InvalidError{Fields: map[string]string{"text": "The thinking key is invalid."}}
	}
	sourceKey := requestKey + ":thinking"
	req.Operation = OperationRunEmit
	return s.withDelegationTx(ctx, req, func(ctx context.Context, tx *sql.Tx, verified verifiedContext, run runRow) error {
		now := s.now().UTC()
		var messageID int64
		err := s.queryRow(ctx, tx, `
			SELECT id FROM ai_messages
			WHERE conversation_id = ? AND workspace_id = ? AND role = 'thinking' AND source_key = ?
		`, req.ConversationID, req.WorkspaceID, sourceKey).Scan(&messageID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if _, err := s.exec(ctx, tx, `UPDATE ai_messages SET status = 'complete', updated_at = ? WHERE id = ?`, stamp(now), messageID); err != nil {
			return err
		}
		return s.insertEventTx(ctx, tx, req.WorkspaceID, req.ConversationID, run.ID, "thinking.complete", map[string]any{"messageId": MessageIDString(messageID)}, now)
	})
}

func (s *Service) WorkerSaveProviderState(ctx context.Context, req DelegationRequest, state json.RawMessage) error {
	if len(state) > 2<<20 || (len(state) > 0 && !json.Valid(state)) {
		return &InvalidError{Fields: map[string]string{"state": "The provider state is invalid."}}
	}
	req.Operation = OperationProviderState
	return s.withDelegationTx(ctx, req, func(ctx context.Context, tx *sql.Tx, verified verifiedContext, run runRow) error {
		now := s.now().UTC()
		if len(state) == 0 {
			_, err := s.exec(ctx, tx, `UPDATE ai_runs SET provider_state = '', provider_state_key_version = 0, updated_at = ? WHERE id = ?`, stamp(now), run.ID)
			return err
		}
		if s.settings == nil {
			return ErrProviderStateUnavailable
		}
		sealed, version, err := s.settings.SealOpaque(string(state))
		if err != nil {
			return ErrProviderStateUnavailable
		}
		_, err = s.exec(ctx, tx, `UPDATE ai_runs SET provider_state = ?, provider_state_key_version = ?, updated_at = ? WHERE id = ?`, sealed, version, stamp(now), run.ID)
		return err
	})
}

func (s *Service) WorkerComplete(ctx context.Context, req DelegationRequest, finalText string) error {
	if len(finalText) > maxAssistantBytes {
		return &InvalidError{Fields: map[string]string{"content": "The assistant response is too long."}}
	}
	req.Operation = OperationRunComplete
	return s.withDelegationTx(ctx, req, func(ctx context.Context, tx *sql.Tx, verified verifiedContext, run runRow) error {
		now := s.now().UTC()
		if finalText != "" {
			if _, err := s.exec(ctx, tx, `UPDATE ai_messages SET content = ?, status = ?, updated_at = ? WHERE id = ?`, finalText, "complete", stamp(now), run.AssistantMessageID); err != nil {
				return err
			}
		} else if _, err := s.exec(ctx, tx, `UPDATE ai_messages SET status = ?, updated_at = ? WHERE id = ?`, "complete", stamp(now), run.AssistantMessageID); err != nil {
			return err
		}
		if _, err := s.exec(ctx, tx, `
			UPDATE ai_runs SET status = ?, dispatch_state = ?, error_code = '', outcome_state = ?,
				provider_state = '', provider_state_key_version = 0, finished_at = ?, updated_at = ?
			WHERE id = ?
		`, RunStatusCompleted, DispatchDispatched, OutcomeKnown, stamp(now), stamp(now), run.ID); err != nil {
			return err
		}
		if err := s.settings.MarkRunBudgetUnknownTx(ctx, tx, req.WorkspaceID, run.ID, "usage_not_reported", identity.Principal{AuthMethod: "system"}, identity.AuditContext{}, now); err != nil {
			return err
		}
		if err := s.settings.RefreshRunBudgetTx(ctx, tx, req.WorkspaceID, run.ID, now); err != nil {
			return err
		}
		if err := s.revokeDelegationsTx(ctx, tx, run.ID, now); err != nil {
			return err
		}
		if err := s.resolvePendingToolsTx(ctx, tx, req.WorkspaceID, req.ConversationID, run.ID, "run_completed", "The run completed before this tool reported a result.", now); err != nil {
			return err
		}
		if err := s.insertEventTx(ctx, tx, req.WorkspaceID, req.ConversationID, run.ID, "run.status", map[string]any{"status": RunStatusCompleted}, now); err != nil {
			return err
		}
		if _, err := s.exec(ctx, tx, `UPDATE ai_conversations SET updated_at = ?, last_activity_at = ? WHERE id = ?`, stamp(now), stamp(now), req.ConversationID); err != nil {
			return err
		}
		return s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
			EventType: "assistant.run.completed", ActorUserID: verified.delegation.UserID, AuthMethod: verified.principal.AuthMethod,
			WorkspaceID: req.WorkspaceID, TargetType: "ai_run", TargetKey: run.ID,
			Action: "assistant.run.complete", Outcome: "success",
			Metadata:  auditMetadata(map[string]any{"conversationId": req.ConversationID, "runId": req.RunID}),
			CreatedAt: now,
		})
	})
}

func (s *Service) WorkerFail(ctx context.Context, req DelegationRequest, code string, ambiguous bool) error {
	code = safeCode(code)
	req.Operation = OperationRunFail
	return s.withDelegationTx(ctx, req, func(ctx context.Context, tx *sql.Tx, verified verifiedContext, run runRow) error {
		now := s.now().UTC()
		status := RunStatusFailed
		outcome := OutcomeKnown
		budget := BudgetClosed
		messageStatus := "failed"
		auditOutcome := "failed"
		if ambiguous {
			status = RunStatusOutcomeUnknown
			outcome = OutcomeUnknown
			budget = BudgetHeld
			messageStatus = "outcome_unknown"
			auditOutcome = "unknown"
		}
		if _, err := s.exec(ctx, tx, `UPDATE ai_messages SET status = ?, updated_at = ? WHERE id = ?`, messageStatus, stamp(now), run.AssistantMessageID); err != nil {
			return err
		}
		if _, err := s.exec(ctx, tx, `
			UPDATE ai_runs SET status = ?, error_code = ?, outcome_state = ?, budget_state = ?,
				provider_state = '', provider_state_key_version = 0, finished_at = ?, updated_at = ? WHERE id = ?
		`, status, code, outcome, budget, stamp(now), stamp(now), run.ID); err != nil {
			return err
		}
		if err := s.settings.MarkRunBudgetUnknownTx(ctx, tx, req.WorkspaceID, run.ID, code, identity.Principal{AuthMethod: "system"}, identity.AuditContext{}, now); err != nil {
			return err
		}
		if err := s.settings.RefreshRunBudgetTx(ctx, tx, req.WorkspaceID, run.ID, now); err != nil {
			return err
		}
		if err := s.revokeDelegationsTx(ctx, tx, run.ID, now); err != nil {
			return err
		}
		if err := s.resolvePendingToolsTx(ctx, tx, req.WorkspaceID, req.ConversationID, run.ID, code, "The run ended before this tool reported a result.", now); err != nil {
			return err
		}
		if err := s.insertEventTx(ctx, tx, req.WorkspaceID, req.ConversationID, run.ID, "run.status", map[string]any{
			"status": status, "error": code, "ambiguous": ambiguous,
		}, now); err != nil {
			return err
		}
		if _, err := s.exec(ctx, tx, `UPDATE ai_conversations SET updated_at = ?, last_activity_at = ? WHERE id = ?`, stamp(now), stamp(now), req.ConversationID); err != nil {
			return err
		}
		return s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
			EventType: "assistant.run.failed", ActorUserID: verified.delegation.UserID, AuthMethod: verified.principal.AuthMethod,
			WorkspaceID: req.WorkspaceID, TargetType: "ai_run", TargetKey: run.ID,
			Action: "assistant.run.fail", Outcome: auditOutcome,
			Metadata:  auditMetadata(map[string]any{"conversationId": req.ConversationID, "runId": req.RunID, "code": code, "ambiguous": ambiguous}),
			CreatedAt: now,
		})
	})
}

// WorkerRecordOperation records an external effect outcome under the same
// operation-ID idempotency and canonical-argument binding as local actions.
func (s *Service) WorkerRecordOperation(ctx context.Context, req DelegationRequest, input OperationInput, outcome string, unknown bool) (OperationResult, error) {
	if len(outcome) > 4096 {
		return OperationResult{}, &InvalidError{Fields: map[string]string{"outcome": "The operation outcome is too long."}}
	}
	if req.Operation == "" {
		req.Operation = OperationRunOperation
	}
	return s.PerformOperation(ctx, req, input, func(context.Context, *sql.Tx, identity.Principal) (AppliedOperation, error) {
		state := OperationStateRecorded
		if unknown {
			state = OperationStateUnknown
		}
		return AppliedOperation{Outcome: outcome, State: state}, nil
	})
}

func (s *Service) pauseIfAuthorityError(ctx context.Context, req DelegationRequest, err error) {
	switch {
	case errors.Is(err, ErrDelegationExpired):
		s.pauseAuthority(ctx, req.WorkspaceID, req.ConversationID, req.RunID, "authority_expired")
	case errors.Is(err, ErrAuthorityRevoked):
		s.pauseAuthority(ctx, req.WorkspaceID, req.ConversationID, req.RunID, "authority_expired")
	case errors.Is(err, ErrAIUnavailable), errors.Is(err, ErrActivationBlocked):
		s.pauseAuthority(ctx, req.WorkspaceID, req.ConversationID, req.RunID, "ai_disabled")
	case errors.Is(err, ErrAccessNotGranted):
		s.pauseAuthority(ctx, req.WorkspaceID, req.ConversationID, req.RunID, PolicyReasonAccessRevoked)
	case errors.Is(err, ErrProviderModelChanged), errors.Is(err, ErrModelUnavailable):
		s.pauseAuthority(ctx, req.WorkspaceID, req.ConversationID, req.RunID, PolicyReasonModelChanged)
	case errors.Is(err, workspaceai.ErrProviderPrivacyReview):
		s.pauseAuthority(ctx, req.WorkspaceID, req.ConversationID, req.RunID, PolicyReasonPrivacyReview)
	case errors.Is(err, ErrModeNotGranted):
		s.pauseAuthority(ctx, req.WorkspaceID, req.ConversationID, req.RunID, PolicyReasonAutoRevoked)
	}
}

func (s *Service) pauseAuthority(ctx context.Context, workspaceID identity.WorkspaceID, conversationKey, runKey int64, reason string) {
	now := s.now().UTC()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return
	}
	defer tx.Rollback()
	var status, authorSession, runMode string
	var assistantMessageID int64
	err = s.queryRow(ctx, tx, `SELECT status, session_id, assistant_message_id, mode FROM ai_runs WHERE id = ? AND workspace_id = ? AND conversation_id = ?`,
		runKey, workspaceID, conversationKey).Scan(&status, &authorSession, &assistantMessageID, &runMode)
	if err != nil || !activeRunStatuses[status] {
		return
	}
	if _, err := s.exec(ctx, tx, `UPDATE ai_runs SET status = ?, error_code = ?, outcome_state = CASE WHEN ? = ? THEN ? ELSE outcome_state END, finished_at = ?, updated_at = ? WHERE id = ?`,
		RunStatusStopped, reason, reason, PolicyReasonPrivacyReview, OutcomeUnknown, stamp(now), stamp(now), runKey); err != nil {
		return
	}
	if _, err := s.exec(ctx, tx, `UPDATE ai_messages SET status = ?, updated_at = ? WHERE id = ?`, "stopped", stamp(now), assistantMessageID); err != nil {
		return
	}
	if err := s.revokeDelegationsTx(ctx, tx, runKey, now); err != nil {
		return
	}
	if _, err := s.exec(ctx, tx, `
		UPDATE ai_action_approvals SET state = ?, cancel_reason = ?, decided_at = ?
		WHERE workspace_id = ? AND run_id = ? AND state = ?
	`, ApprovalStateCanceled, reason, stamp(now), workspaceID, runKey, ApprovalStatePending); err != nil {
		return
	}
	if runMode != ModeAuto && runMode != ModeUnrestricted {
		runMode = ModeAuto
	}
	if reason == PolicyReasonAutoRevoked || reason == PolicyReasonUnrestrictedRevoked || reason == PolicyReasonUnrestrictedSwitched || reason == PolicyReasonAccessRevoked || reason == PolicyReasonAIDisabled {
		if _, err := s.exec(ctx, tx, `UPDATE ai_conversations SET mode = ?, mode_reason = ?, updated_at = ? WHERE id = ? AND workspace_id = ? AND mode = ?`,
			ModeRequireApproval, reason, stamp(now), conversationKey, workspaceID, runMode); err != nil {
			return
		}
	}
	if err := s.cancelPendingApprovalsTx(ctx, tx, workspaceID, conversationKey, runKey, reason, 0, "system", now); err != nil {
		return
	}
	if err := s.resolvePendingToolsTx(ctx, tx, workspaceID, conversationKey, runKey, reason, "The run paused before this tool reported a result.", now); err != nil {
		return
	}
	if err := s.settings.MarkRunBudgetUnknownTx(ctx, tx, workspaceID, runKey, reason, identity.Principal{AuthMethod: "system"}, identity.AuditContext{}, now); err != nil {
		return
	}
	if err := s.insertEventTx(ctx, tx, workspaceID, conversationKey, runKey, "run.status", map[string]any{
		"status": RunStatusStopped, "reason": reason, "undo": false,
	}, now); err != nil {
		return
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
		EventType: "assistant.run.paused", ActorUserID: 0, AuthMethod: "system",
		WorkspaceID: workspaceID, TargetType: "ai_run", TargetKey: runKey,
		Action: "assistant.run.pause", Outcome: "stopped",
		Metadata:  auditMetadata(map[string]any{"conversationId": conversationKey, "runId": runKey, "reason": reason}),
		CreatedAt: now,
	}); err != nil {
		return
	}
	_ = tx.Commit()
	_ = authorSession
}
