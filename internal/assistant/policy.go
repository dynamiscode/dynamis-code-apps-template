package assistant

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/workspaceai"
)

func policyRuntimeError(policy workspaceai.Policy) error {
	switch {
	case policy.Status == workspaceai.StatusActivationBlocked || !policy.ActivationGateOpen:
		return ErrActivationBlocked
	case !policy.Enabled || policy.Status != workspaceai.StatusEnabled:
		return ErrAIUnavailable
	default:
		return nil
	}
}

func policyReason(policy workspaceai.Policy) string {
	if policy.Status == workspaceai.StatusActivationBlocked || !policy.ActivationGateOpen {
		return string(workspaceai.StatusActivationBlocked)
	}
	if policy.Status == "" {
		return string(workspaceai.StatusDisabled)
	}
	return string(policy.Status)
}

func sanitizeConversationSelection(summary *ConversationSummary, access workspaceai.AccessDecision, policy workspaceai.Policy) {
	if !access.Allowed || !policy.Allows(summary.Model, summary.ReasoningLevel) {
		summary.Model = ""
		summary.ReasoningLevel = ""
		summary.ModelState = ModelStateUnavailable
		return
	}
	summary.ModelState = ModelStateAvailable
}

func (s *Service) effectiveUserSelectionTx(ctx context.Context, queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, workspaceID identity.WorkspaceID, userID identity.UserID, policy workspaceai.Policy) (model, reasoning string, state string, err error) {
	var savedModel, savedReasoning string
	err = s.queryRow(ctx, queryer, `
		SELECT default_model, reasoning_level FROM ai_user_preferences
		WHERE workspace_id = ? AND user_id = ?
	`, workspaceID, userID).Scan(&savedModel, &savedReasoning)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", "", "", err
	}
	if err == nil && strings.TrimSpace(savedModel) != "" {
		if !policy.Allows(savedModel, savedReasoning) {
			return "", "", ModelStateUnavailable, ErrModelSelectionRequired
		}
		return savedModel, savedReasoning, ModelStateAvailable, nil
	}
	defaultModel := policy.DefaultModel
	defaultReasoning := policy.DefaultReasoning(defaultModel)
	if defaultModel == "" || !policy.Allows(defaultModel, defaultReasoning) {
		return "", "", ModelStateUnavailable, ErrModelSelectionRequired
	}
	return defaultModel, defaultReasoning, ModelStateAvailable, nil
}

// resolveRunSelection validates an explicit choice or the member's saved/default
// selection. It never substitutes a different model for an unavailable one.
func (s *Service) resolveRunSelectionTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, userID identity.UserID, policy workspaceai.Policy, explicitModel, explicitReasoning string) (string, string, error) {
	explicitModel = strings.TrimSpace(explicitModel)
	explicitReasoning = strings.TrimSpace(explicitReasoning)
	if explicitModel != "" || explicitReasoning != "" {
		if explicitModel == "" {
			return "", "", ErrModelSelectionRequired
		}
		if !policy.Allows(explicitModel, explicitReasoning) {
			return "", "", ErrModelUnavailable
		}
		return explicitModel, explicitReasoning, nil
	}
	model, reasoning, _, err := s.effectiveUserSelectionTx(ctx, tx, workspaceID, userID, policy)
	if err != nil {
		if errors.Is(err, ErrModelSelectionRequired) {
			return "", "", ErrModelSelectionRequired
		}
		return "", "", err
	}
	return model, reasoning, nil
}

func (s *Service) preferencesView(ctx context.Context, queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, workspaceID identity.WorkspaceID, userID identity.UserID, access workspaceai.AccessDecision, policy workspaceai.Policy) (Preferences, error) {
	prefs := Preferences{
		WorkspaceID: int64(workspaceID), AccessGranted: access.Allowed, AccessSource: access.Source,
		CanUse: policy.Enabled && policy.Status == workspaceai.StatusEnabled,
		Models: []workspaceai.ModelOption{}, SelectionState: PreferenceStateNeeded,
		Reason: policyReason(policy),
	}
	if !access.Allowed {
		prefs.Reason = "access_denied"
		return prefs, nil
	}
	if policy.Configured {
		prefs.Models = append([]workspaceai.ModelOption{}, policy.Models...)
		prefs.DefaultModel = policy.DefaultModel
		prefs.DefaultReasoningLevel = policy.DefaultReasoning(policy.DefaultModel)
	}
	var savedModel, savedReasoning string
	err := s.queryRow(ctx, queryer, `
		SELECT default_model, reasoning_level FROM ai_user_preferences
		WHERE workspace_id = ? AND user_id = ?
	`, workspaceID, userID).Scan(&savedModel, &savedReasoning)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && strings.TrimSpace(savedModel) == "") {
		prefs.SelectionState = PreferenceStateUnset
		return prefs, nil
	}
	if err != nil {
		return Preferences{}, err
	}
	if !policy.Allows(savedModel, savedReasoning) {
		prefs.SelectionState = PreferenceStateNeeded
		prefs.Reason = "selection_required"
		return prefs, nil
	}
	prefs.SelectionState = PreferenceStateOK
	prefs.Model = savedModel
	prefs.ReasoningLevel = savedReasoning
	return prefs, nil
}

// GetPreferences returns the caller's own AI default model and reasoning state.
// Members without granted access see no model details.
func (s *Service) GetPreferences(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) (Preferences, error) {
	principal, err := s.auth.Authorize(ctx, actor.UserID, workspaceID, identity.WorkspaceRead)
	if err != nil {
		return Preferences{}, err
	}
	policy, err := s.settings.PolicyFor(ctx, workspaceID)
	if err != nil {
		return Preferences{}, err
	}
	access, err := s.settings.AccessFor(ctx, workspaceID, principal.UserID, principal.Role)
	if err != nil {
		return Preferences{}, err
	}
	return s.preferencesView(ctx, s.db, workspaceID, principal.UserID, access, policy)
}

// SavePreferences explicitly saves the caller's default model and supported
// reasoning choice. It rechecks live membership, access and allowlist.
func (s *Service) SavePreferences(ctx context.Context, actor identity.Principal, session identity.Session, workspaceID identity.WorkspaceID, input PreferencesInput, audit identity.AuditContext) (Preferences, error) {
	principal, err := s.authorizeMember(ctx, actor, session, workspaceID)
	if err != nil {
		return Preferences{}, err
	}
	model := strings.TrimSpace(input.Model)
	reasoning := strings.TrimSpace(input.ReasoningLevel)
	if model == "" {
		return Preferences{}, &InvalidError{Fields: map[string]string{"model": "Choose an approved default model."}}
	}
	now := s.now().UTC()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Preferences{}, err
	}
	defer tx.Rollback()
	if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, principal, workspaceID, identity.WorkspaceRead); err != nil {
		return Preferences{}, err
	}
	access, err := s.authAccessTx(ctx, tx, workspaceID, actor.UserID, principal.Role)
	if err != nil {
		return Preferences{}, err
	}
	if !access.Allowed {
		return Preferences{}, ErrAccessNotGranted
	}
	policy, err := s.settings.PolicyForTx(ctx, tx, workspaceID)
	if err != nil {
		return Preferences{}, err
	}
	if !policy.Allows(model, reasoning) {
		return Preferences{}, ErrModelUnavailable
	}
	if _, err := s.exec(ctx, tx, `
		INSERT INTO ai_user_preferences (workspace_id, user_id, default_model, reasoning_level, updated_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (workspace_id, user_id) DO UPDATE SET
			default_model = excluded.default_model,
			reasoning_level = excluded.reasoning_level,
			updated_at = excluded.updated_at
	`, workspaceID, actor.UserID, model, reasoning, stamp(now)); err != nil {
		return Preferences{}, err
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
		EventType: "assistant.preferences.updated", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod,
		WorkspaceID: workspaceID, TargetType: "workspace", TargetKey: int64(workspaceID),
		Action: "assistant.preferences.update", Outcome: "success", RequestID: audit.RequestID,
		SourceAddress: audit.SourceAddress,
		Metadata:      auditMetadata(map[string]any{"model": model, "reasoningLevel": reasoning}),
		CreatedAt:     now,
	}); err != nil {
		return Preferences{}, err
	}
	if err := tx.Commit(); err != nil {
		return Preferences{}, err
	}
	return s.preferencesView(ctx, s.db, workspaceID, actor.UserID, access, policy)
}

func (s *Service) authAccessTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, userID identity.UserID, role identity.Role) (workspaceai.AccessDecision, error) {
	return s.settings.AccessForTx(ctx, tx, workspaceID, userID, role)
}

// SetConversationSelection explicitly overrides the model and reasoning level
// of one conversation. Disallowed or unavailable models are rejected, never
// substituted, and an active run locks its model.
func (s *Service) SetConversationSelection(ctx context.Context, actor identity.Principal, session identity.Session, workspaceID identity.WorkspaceID, conversationKey int64, input ConversationSelectionInput, audit identity.AuditContext) (ConversationView, error) {
	principal, err := s.authorizeMember(ctx, actor, session, workspaceID)
	if err != nil {
		return ConversationView{}, err
	}
	model := strings.TrimSpace(input.Model)
	reasoning := strings.TrimSpace(input.ReasoningLevel)
	if model == "" {
		return ConversationView{}, &InvalidError{Fields: map[string]string{"model": "Choose an approved model."}}
	}
	now := s.now().UTC()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ConversationView{}, err
	}
	defer tx.Rollback()
	if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, principal, workspaceID, identity.WorkspaceRead); err != nil {
		return ConversationView{}, err
	}
	access, err := s.authAccessTx(ctx, tx, workspaceID, actor.UserID, principal.Role)
	if err != nil {
		return ConversationView{}, err
	}
	if !access.Allowed {
		return ConversationView{}, ErrAccessNotGranted
	}
	policy, err := s.settings.PolicyForTx(ctx, tx, workspaceID)
	if err != nil {
		return ConversationView{}, err
	}
	if !policy.Allows(model, reasoning) {
		return ConversationView{}, ErrModelUnavailable
	}
	if err := s.requireOwnConversationTx(ctx, tx, workspaceID, conversationKey, actor.UserID); err != nil {
		return ConversationView{}, err
	}
	if _, _, active, err := s.latestActiveRunTx(ctx, tx, workspaceID, conversationKey, actor.UserID); err != nil {
		return ConversationView{}, err
	} else if active {
		return ConversationView{}, ErrRunModelLocked
	}
	result, err := s.exec(ctx, tx, `
		UPDATE ai_conversations SET model = ?, reasoning_level = ?, updated_at = ?
		WHERE id = ? AND workspace_id = ? AND author_user_id = ?
	`, model, reasoning, stamp(now), conversationKey, workspaceID, actor.UserID)
	if err != nil {
		return ConversationView{}, err
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		return ConversationView{}, ErrConversationNotFound
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
		EventType: "assistant.conversation.model_updated", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod,
		WorkspaceID: workspaceID, TargetType: "ai_conversation", TargetKey: conversationKey,
		Action: "assistant.conversation.model.update", Outcome: "success", RequestID: audit.RequestID,
		SourceAddress: audit.SourceAddress,
		Metadata:      auditMetadata(map[string]any{"conversationId": conversationKey, "model": model, "reasoningLevel": reasoning}),
		CreatedAt:     now,
	}); err != nil {
		return ConversationView{}, err
	}
	if err := tx.Commit(); err != nil {
		return ConversationView{}, err
	}
	return s.view(ctx, s.db, actor.UserID, workspaceID, conversationKey)
}

func (s *Service) loadApprovalTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, approvalID int64) (Approval, identity.UserID, error) {
	var approval Approval
	var userID int64
	var conversationKey, runKey int64
	var decidedAt sql.NullString
	err := s.queryRow(ctx, tx, `
		SELECT id, conversation_id, run_id, user_id, operation, state, cancel_reason, created_at, decided_at
		FROM ai_action_approvals WHERE id = ? AND workspace_id = ?
	`, approvalID, workspaceID).Scan(
		&approval.ID, &conversationKey, &runKey, &userID, &approval.Operation,
		&approval.State, &approval.CancelReason, &approval.CreatedAt, &decidedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Approval{}, 0, ErrConversationNotFound
	}
	if err != nil {
		return Approval{}, 0, err
	}
	approval.ConversationID = ConversationIDString(conversationKey)
	approval.RunID = RunIDString(runKey)
	if decidedAt.Valid {
		value := decidedAt.String
		approval.DecidedAt = &value
	}
	return approval, identity.UserID(userID), nil
}

// RecordPendingApproval stores a durable pending approval for the author's
// active run after rechecking live membership, access, policy and model.
func (s *Service) RecordPendingApproval(ctx context.Context, actor identity.Principal, session identity.Session, workspaceID identity.WorkspaceID, conversationKey, runKey int64, operation, argsHash string) (Approval, error) {
	principal, err := s.authorizeMember(ctx, actor, session, workspaceID)
	if err != nil {
		return Approval{}, err
	}
	operation = strings.TrimSpace(operation)
	argsHash = strings.TrimSpace(argsHash)
	if operation == "" || len(operation) > 128 || len(argsHash) > 128 {
		return Approval{}, &InvalidError{Fields: map[string]string{"operation": "The approval operation is invalid."}}
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Approval{}, err
	}
	defer tx.Rollback()
	if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, principal, workspaceID, identity.WorkspaceRead); err != nil {
		return Approval{}, err
	}
	access, err := s.authAccessTx(ctx, tx, workspaceID, actor.UserID, principal.Role)
	if err != nil {
		return Approval{}, err
	}
	if !access.Allowed {
		return Approval{}, ErrAccessNotGranted
	}
	policy, err := s.settings.PolicyForTx(ctx, tx, workspaceID)
	if err != nil {
		return Approval{}, err
	}
	if err := policyRuntimeError(policy); err != nil {
		return Approval{}, err
	}
	run, err := s.loadRunTx(ctx, tx, workspaceID, conversationKey, runKey)
	if err != nil {
		return Approval{}, err
	}
	if run.AuthorUserID != actor.UserID || !activeRunStatuses[run.Status] {
		return Approval{}, ErrRunNotActive
	}
	if !policy.Allows(run.ProviderModel, run.ProviderReasoning) {
		return Approval{}, ErrModelUnavailable
	}
	now := s.now().UTC()
	var id int64
	if err := s.queryRow(ctx, tx, `
		INSERT INTO ai_action_approvals (
			workspace_id, conversation_id, run_id, user_id, operation, args_hash, state, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?) RETURNING id
	`, workspaceID, conversationKey, runKey, actor.UserID, operation, argsHash, ApprovalStatePending, stamp(now)).Scan(&id); err != nil {
		return Approval{}, err
	}
	if err := tx.Commit(); err != nil {
		return Approval{}, err
	}
	return Approval{ID: id, ConversationID: ConversationIDString(conversationKey), RunID: RunIDString(runKey), Operation: operation, State: ApprovalStatePending, CreatedAt: stamp(now)}, nil
}

// DecideApproval approves or rejects an exact pending approval. A canceled or
// decided approval cannot be revived, and current authority is rechecked.
func (s *Service) DecideApproval(ctx context.Context, actor identity.Principal, session identity.Session, workspaceID identity.WorkspaceID, approvalID int64, approve bool, audit identity.AuditContext) (Approval, error) {
	principal, err := s.authorizeMember(ctx, actor, session, workspaceID)
	if err != nil {
		return Approval{}, err
	}
	now := s.now().UTC()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Approval{}, err
	}
	defer tx.Rollback()
	if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, principal, workspaceID, identity.WorkspaceRead); err != nil {
		return Approval{}, err
	}
	approval, ownerID, err := s.loadApprovalTx(ctx, tx, workspaceID, approvalID)
	if err != nil {
		return Approval{}, err
	}
	if ownerID != actor.UserID {
		return Approval{}, ErrConversationNotFound
	}
	if approval.State != ApprovalStatePending {
		return Approval{}, ErrApprovalNotPending
	}
	access, err := s.authAccessTx(ctx, tx, workspaceID, actor.UserID, principal.Role)
	if err != nil {
		return Approval{}, err
	}
	if !access.Allowed {
		return Approval{}, ErrAccessNotGranted
	}
	policy, err := s.settings.PolicyForTx(ctx, tx, workspaceID)
	if err != nil {
		return Approval{}, err
	}
	if err := policyRuntimeError(policy); err != nil {
		return Approval{}, err
	}
	runKey, err := ParseRunID(approval.RunID)
	if err != nil {
		return Approval{}, ErrRunNotFound
	}
	conversationKey, err := ParseConversationID(approval.ConversationID)
	if err != nil {
		return Approval{}, ErrConversationNotFound
	}
	run, err := s.loadRunTx(ctx, tx, workspaceID, conversationKey, runKey)
	if err != nil {
		return Approval{}, err
	}
	if run.AuthorUserID != actor.UserID || !activeRunStatuses[run.Status] {
		return Approval{}, ErrRunNotActive
	}
	if !policy.Allows(run.ProviderModel, run.ProviderReasoning) {
		return Approval{}, ErrModelUnavailable
	}
	state := ApprovalStateRejected
	if approve {
		state = ApprovalStateApproved
	}
	result, err := s.exec(ctx, tx, `
		UPDATE ai_action_approvals SET state = ?, decided_at = ?
		WHERE id = ? AND workspace_id = ? AND state = ?
	`, state, stamp(now), approvalID, workspaceID, ApprovalStatePending)
	if err != nil {
		return Approval{}, err
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		return Approval{}, ErrApprovalNotPending
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
		EventType: "assistant.approval.decided", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod,
		WorkspaceID: workspaceID, TargetType: "ai_run", TargetKey: runKey,
		Action: "assistant.approval." + state, Outcome: "success", RequestID: audit.RequestID,
		SourceAddress: audit.SourceAddress,
		Metadata:      auditMetadata(map[string]any{"approvalId": approvalID, "conversationId": conversationKey, "runId": runKey, "operation": approval.Operation, "decision": state}),
		CreatedAt:     now,
	}); err != nil {
		return Approval{}, err
	}
	if err := tx.Commit(); err != nil {
		return Approval{}, err
	}
	decided := stamp(now)
	return Approval{ID: approval.ID, ConversationID: approval.ConversationID, RunID: approval.RunID, Operation: approval.Operation, State: state, CreatedAt: approval.CreatedAt, DecidedAt: &decided}, nil
}

// ReconcilePolicyTx runs inside the owner policy transaction: active runs of
// revoked users, disabled workspaces or removed models stop conservatively and
// pending approvals for those runs/users are canceled permanently.
func (s *Service) ReconcilePolicyTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, now time.Time) ([]int64, error) {
	policy, err := s.settings.PolicyForTx(ctx, tx, workspaceID)
	if err != nil {
		return nil, err
	}
	workspaceReady := policy.Enabled && policy.Status == workspaceai.StatusEnabled
	rows, err := tx.QueryContext(ctx, s.bind(`
		SELECT id, conversation_id, author_user_id, provider_model, provider_reasoning, assistant_message_id
		FROM ai_runs
		WHERE workspace_id = ? AND status IN (?, ?, ?)
	`), workspaceID, RunStatusConnecting, RunStatusGenerating, RunStatusReconnecting)
	if err != nil {
		return nil, err
	}
	type activeRun struct {
		id, conversationID, assistantMessageID, authorID int64
		model, reasoning                                 string
	}
	active := make([]activeRun, 0)
	for rows.Next() {
		var run activeRun
		if err := rows.Scan(&run.id, &run.conversationID, &run.authorID, &run.model, &run.reasoning, &run.assistantMessageID); err != nil {
			rows.Close()
			return nil, err
		}
		active = append(active, run)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	stoppedReasons := make(map[int64]string)
	cancelIDs := make([]int64, 0)
	for _, run := range active {
		reason := ""
		if !workspaceReady {
			reason = PolicyReasonAIDisabled
		} else {
			role, err := s.currentMemberRoleTx(ctx, tx, workspaceID, identity.UserID(run.authorID))
			if err != nil {
				return nil, err
			}
			if role == "" {
				reason = PolicyReasonAccessRevoked
			} else {
				access, err := s.authAccessTx(ctx, tx, workspaceID, identity.UserID(run.authorID), role)
				if err != nil {
					return nil, err
				}
				if !access.Allowed {
					reason = PolicyReasonAccessRevoked
				} else if !policy.Allows(run.model, run.reasoning) {
					reason = PolicyReasonModelChanged
				}
			}
		}
		if reason == "" {
			continue
		}
		if err := s.stopRunForPolicyTx(ctx, tx, workspaceID, run.conversationID, run.id, identity.UserID(run.authorID), run.assistantMessageID, reason, now); err != nil {
			return nil, err
		}
		stoppedReasons[run.id] = reason
		cancelIDs = append(cancelIDs, run.id)
	}
	approvalRows, err := tx.QueryContext(ctx, s.bind(`
		SELECT id, run_id, user_id FROM ai_action_approvals
		WHERE workspace_id = ? AND state = ?
	`), workspaceID, ApprovalStatePending)
	if err != nil {
		return nil, err
	}
	type pendingApproval struct {
		id, runID, userID int64
	}
	pending := make([]pendingApproval, 0)
	for approvalRows.Next() {
		var item pendingApproval
		if err := approvalRows.Scan(&item.id, &item.runID, &item.userID); err != nil {
			approvalRows.Close()
			return nil, err
		}
		pending = append(pending, item)
	}
	if err := approvalRows.Close(); err != nil {
		return nil, err
	}
	if err := approvalRows.Err(); err != nil {
		return nil, err
	}
	for _, item := range pending {
		reason := ""
		if stoppedReason, stopped := stoppedReasons[item.runID]; stopped {
			reason = stoppedReason
		} else if !workspaceReady {
			reason = PolicyReasonAIDisabled
		} else {
			role, err := s.currentMemberRoleTx(ctx, tx, workspaceID, identity.UserID(item.userID))
			if err != nil {
				return nil, err
			}
			if role == "" {
				reason = PolicyReasonAccessRevoked
			} else {
				access, err := s.authAccessTx(ctx, tx, workspaceID, identity.UserID(item.userID), role)
				if err != nil {
					return nil, err
				}
				if !access.Allowed {
					reason = PolicyReasonAccessRevoked
				}
			}
		}
		if reason == "" {
			var runStatus string
			err := s.queryRow(ctx, tx, `SELECT status FROM ai_runs WHERE id = ? AND workspace_id = ?`, item.runID, workspaceID).Scan(&runStatus)
			if errors.Is(err, sql.ErrNoRows) || !activeRunStatuses[runStatus] {
				reason = PolicyReasonModelChanged
			} else if err != nil {
				return nil, err
			}
		}
		if reason == "" {
			continue
		}
		if _, err := s.exec(ctx, tx, `
			UPDATE ai_action_approvals SET state = ?, cancel_reason = ?, decided_at = ?
			WHERE id = ? AND workspace_id = ? AND state = ?
		`, ApprovalStateCanceled, reason, stamp(now), item.id, workspaceID, ApprovalStatePending); err != nil {
			return nil, err
		}
		if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
			EventType: "assistant.approval.canceled", ActorUserID: 0, AuthMethod: "system",
			WorkspaceID: workspaceID, TargetType: "ai_approval", TargetKey: item.id,
			Action: "assistant.approval.cancel", Outcome: "canceled",
			Metadata:  auditMetadata(map[string]any{"approvalId": item.id, "runId": item.runID, "reason": reason}),
			CreatedAt: now,
		}); err != nil {
			return nil, err
		}
	}
	return cancelIDs, nil
}

func (s *Service) currentMemberRoleTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, userID identity.UserID) (identity.Role, error) {
	var role string
	err := s.queryRow(ctx, tx, `
		SELECT m.role FROM workspace_members m
		JOIN workspaces w ON w.id = m.workspace_id
		WHERE m.workspace_id = ? AND m.user_id = ?
			AND NOT EXISTS (SELECT 1 FROM managed_workspace_deletions d WHERE d.workspace_id = w.id)
	`, workspaceID, userID).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return identity.Role(role), nil
}

func (s *Service) stopRunForPolicyTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, conversationKey, runKey int64, authorID identity.UserID, assistantMessageID int64, reason string, now time.Time) error {
	result, err := s.exec(ctx, tx, `
		UPDATE ai_runs SET status = ?, error_code = ?, finished_at = ?, updated_at = ?
		WHERE id = ? AND workspace_id = ? AND conversation_id = ? AND status IN (?, ?, ?)
	`, RunStatusStopped, reason, stamp(now), stamp(now), runKey, workspaceID, conversationKey,
		RunStatusConnecting, RunStatusGenerating, RunStatusReconnecting)
	if err != nil {
		return err
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		return nil
	}
	if _, err := s.exec(ctx, tx, `UPDATE ai_messages SET status = ?, updated_at = ? WHERE id = ?`, "stopped", stamp(now), assistantMessageID); err != nil {
		return err
	}
	if err := s.revokeDelegationsTx(ctx, tx, runKey, now); err != nil {
		return err
	}
	if err := s.resolvePendingToolsTx(ctx, tx, workspaceID, conversationKey, runKey, reason, "The run paused before this tool reported a result.", now); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `
		UPDATE ai_action_approvals SET state = ?, cancel_reason = ?, decided_at = ?
		WHERE workspace_id = ? AND run_id = ? AND state = ?
	`, ApprovalStateCanceled, reason, stamp(now), workspaceID, runKey, ApprovalStatePending); err != nil {
		return err
	}
	if err := s.insertEventTx(ctx, tx, workspaceID, conversationKey, runKey, "run.status", map[string]any{
		"status": RunStatusStopped, "reason": reason, "undo": false,
	}, now); err != nil {
		return err
	}
	return s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
		EventType: "assistant.run.paused", ActorUserID: 0, AuthMethod: "system",
		WorkspaceID: workspaceID, TargetType: "ai_run", TargetKey: runKey,
		Action: "assistant.run.pause", Outcome: "stopped",
		Metadata:  auditMetadata(map[string]any{"conversationId": conversationKey, "runId": runKey, "authorUserId": authorID, "reason": reason}),
		CreatedAt: now,
	})
}

// CancelRuns requests dispatch cancellation after policy transaction commit.
func (s *Service) CancelRuns(ctx context.Context, workspaceID identity.WorkspaceID, runIDs []int64) {
	for _, runID := range runIDs {
		s.cancelDispatch(ctx, workspaceID, runID)
	}
}
