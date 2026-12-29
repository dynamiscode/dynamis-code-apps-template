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

func normalizeMode(mode string, allowEmpty bool) (string, error) {
	mode = strings.TrimSpace(mode)
	if mode == "" && allowEmpty {
		return ModeRequireApproval, nil
	}
	if mode != ModeRequireApproval && mode != ModeAuto && mode != ModeUnrestricted {
		return "", &InvalidError{Fields: map[string]string{"mode": "Choose Require approval, Auto, or Unrestricted."}}
	}
	return mode, nil
}

func modeFallbackReason(mode string, auto workspaceai.AutoDecision, unrestricted workspaceai.UnrestrictedDecision) string {
	switch mode {
	case ModeAuto:
		if !auto.Allowed {
			return PolicyReasonAutoRevoked
		}
	case ModeUnrestricted:
		if !unrestricted.Allowed {
			if !auto.Allowed {
				return PolicyReasonAutoRevoked
			}
			return PolicyReasonUnrestrictedRevoked
		}
	}
	return ""
}

func sanitizeConversationMode(summary *ConversationSummary, auto workspaceai.AutoDecision, unrestricted workspaceai.UnrestrictedDecision) {
	if summary.Mode != ModeRequireApproval && summary.Mode != ModeAuto && summary.Mode != ModeUnrestricted {
		summary.Mode = ModeRequireApproval
		return
	}
	if reason := modeFallbackReason(summary.Mode, auto, unrestricted); reason != "" {
		summary.Mode = ModeRequireApproval
		if summary.ModeReason == "" {
			summary.ModeReason = reason
		}
	}
}

func automaticModeStopReason(mode, runMode, convMode string, auto workspaceai.AutoDecision, unrestricted workspaceai.UnrestrictedDecision) string {
	if mode != ModeAuto && mode != ModeUnrestricted {
		return PolicyReasonAutoRevoked
	}
	if runMode != mode {
		if reason := modeFallbackReason(mode, auto, unrestricted); reason != "" {
			return reason
		}
		return PolicyReasonAutoRevoked
	}
	if convMode != runMode {
		if mode == ModeUnrestricted && unrestricted.Allowed {
			return PolicyReasonUnrestrictedSwitched
		}
		if reason := modeFallbackReason(mode, auto, unrestricted); reason != "" {
			return reason
		}
		return PolicyReasonAutoRevoked
	}
	return modeFallbackReason(mode, auto, unrestricted)
}

func modeAllowed(auto workspaceai.AutoDecision, unrestricted workspaceai.UnrestrictedDecision, mode string) bool {
	switch mode {
	case ModeRequireApproval:
		return true
	case ModeAuto:
		return auto.Allowed
	case ModeUnrestricted:
		return unrestricted.Allowed
	default:
		return false
	}
}

// resetOtherUnrestrictedConversationsTx returns the author's other
// Unrestricted conversations to Require approval when they switch
// conversations. New and reopened conversations never inherit Unrestricted.
func (s *Service) resetOtherUnrestrictedConversationsTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, userID identity.UserID, exceptConversationKey int64, actorID identity.UserID, authMethod string, now time.Time) error {
	rows, err := tx.QueryContext(ctx, s.bind(`
		SELECT id FROM ai_conversations
		WHERE workspace_id = ? AND author_user_id = ? AND mode = ? AND deletion_state = ? AND id <> ?
	`), workspaceID, userID, ModeUnrestricted, DeletionStateActive, exceptConversationKey)
	if err != nil {
		return err
	}
	keys := make([]int64, 0)
	for rows.Next() {
		var key int64
		if err := rows.Scan(&key); err != nil {
			rows.Close()
			return err
		}
		keys = append(keys, key)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, key := range keys {
		if err := s.resetUnrestrictedConversationTx(ctx, tx, workspaceID, key, userID, PolicyReasonUnrestrictedSwitched, actorID, authMethod, now); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) resetUnrestrictedConversationTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, conversationKey int64, userID identity.UserID, reason string, actorID identity.UserID, authMethod string, now time.Time) error {
	result, err := s.exec(ctx, tx, `
		UPDATE ai_conversations SET mode = ?, mode_reason = ?, updated_at = ?
		WHERE id = ? AND workspace_id = ? AND author_user_id = ? AND mode = ? AND deletion_state = ?
	`, ModeRequireApproval, reason, stamp(now), conversationKey, workspaceID, userID, ModeUnrestricted, DeletionStateActive)
	if err != nil {
		return err
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		return nil
	}
	if authMethod == "" && actorID != 0 {
		authMethod = "session"
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
		EventType: "assistant.conversation.mode_fallback", ActorUserID: 0, AuthMethod: "system",
		WorkspaceID: workspaceID, TargetType: "ai_conversation", TargetKey: conversationKey,
		Action: "assistant.conversation.mode.fallback", Outcome: "stopped",
		Metadata:  auditMetadata(map[string]any{"conversationId": conversationKey, "fromMode": ModeUnrestricted, "toMode": ModeRequireApproval, "reason": reason}),
		CreatedAt: now,
	}); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, s.bind(`
		SELECT id, assistant_message_id FROM ai_runs
		WHERE workspace_id = ? AND conversation_id = ? AND author_user_id = ? AND status IN (?, ?, ?, ?)
	`), workspaceID, conversationKey, userID, RunStatusConnecting, RunStatusGenerating, RunStatusReconnecting, RunStatusAwaitingApproval)
	if err != nil {
		return err
	}
	type activeRun struct {
		id, assistantMessageID int64
	}
	active := make([]activeRun, 0)
	for rows.Next() {
		var run activeRun
		if err := rows.Scan(&run.id, &run.assistantMessageID); err != nil {
			rows.Close()
			return err
		}
		active = append(active, run)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(active) == 0 {
		return s.cancelPendingApprovalsTx(ctx, tx, workspaceID, conversationKey, 0, reason, actorID, authMethod, now)
	}
	for _, run := range active {
		if err := s.stopRunForPolicyTx(ctx, tx, workspaceID, conversationKey, run.id, userID, run.assistantMessageID, reason, now); err != nil {
			return err
		}
	}
	return nil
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

func modelProvider(policy workspaceai.Policy, option workspaceai.ModelOption) string {
	provider := option.Provider
	if provider == "" {
		provider = policy.Provider
	}
	if provider == "" {
		provider = workspaceai.ProviderOpenAI
	}
	return provider
}

func (s *Service) requireModelPrivacyTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, policy workspaceai.Policy, model string) error {
	option, ok := policy.ModelOption(model)
	if !ok {
		return ErrModelUnavailable
	}
	return s.settings.RequireProviderPrivacyTx(ctx, tx, workspaceID, modelProvider(policy, option), model)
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
		if err := s.requireModelPrivacyTx(ctx, tx, workspaceID, policy, explicitModel); err != nil {
			return "", "", err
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
	if err := s.requireModelPrivacyTx(ctx, tx, workspaceID, policy, model); err != nil {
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
		for i := range prefs.Models {
			status, statusErr := s.settings.ProviderPrivacyStatus(ctx, workspaceID, modelProvider(policy, prefs.Models[i]), prefs.Models[i].Model)
			if statusErr != nil {
				return Preferences{}, statusErr
			}
			prefs.Models[i].PrivacyStatus = status
		}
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
	if err := s.recoveryBlocked(ctx); err != nil {
		return Preferences{}, err
	}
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
	if err := s.recoveryBlocked(ctx); err != nil {
		return Preferences{}, err
	}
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
	if err := s.requireModelPrivacyTx(ctx, tx, workspaceID, policy, model); err != nil {
		return Preferences{}, err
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
	if err := s.recoveryBlocked(ctx); err != nil {
		return ConversationView{}, err
	}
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
	if err := s.requireModelPrivacyTx(ctx, tx, workspaceID, policy, model); err != nil {
		return ConversationView{}, err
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

// SetConversationMode selects Require approval, Auto, or Unrestricted for one
// conversation. Auto requires a live Auto grant; Unrestricted requires both
// Auto and Unrestricted grants plus explicit confirmation. The mode is locked
// while a run is active so a pending proposal cannot change authority mid-flight.
func (s *Service) SetConversationMode(ctx context.Context, actor identity.Principal, session identity.Session, workspaceID identity.WorkspaceID, conversationKey int64, input ConversationModeInput, audit identity.AuditContext) (ConversationView, error) {
	principal, err := s.authorizeMember(ctx, actor, session, workspaceID)
	if err != nil {
		return ConversationView{}, err
	}
	if strings.TrimSpace(input.Mode) == "" {
		return ConversationView{}, &InvalidError{Fields: map[string]string{"mode": "Choose Require approval, Auto, or Unrestricted."}}
	}
	mode, err := normalizeMode(input.Mode, false)
	if err != nil {
		return ConversationView{}, err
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
	if err := s.requireOwnConversationTx(ctx, tx, workspaceID, conversationKey, actor.UserID); err != nil {
		return ConversationView{}, err
	}
	if mode == ModeUnrestricted && !input.Confirmed {
		return ConversationView{}, ErrModeConfirmationRequired
	}
	if mode == ModeAuto || mode == ModeUnrestricted {
		auto, err := s.settings.AutoForTx(ctx, tx, workspaceID, actor.UserID, principal.Role)
		if err != nil {
			return ConversationView{}, err
		}
		if mode == ModeAuto && !auto.Allowed {
			return ConversationView{}, ErrModeNotGranted
		}
		if mode == ModeUnrestricted {
			unrestricted, err := s.settings.UnrestrictedForTx(ctx, tx, workspaceID, actor.UserID, principal.Role)
			if err != nil {
				return ConversationView{}, err
			}
			if !unrestricted.Allowed {
				return ConversationView{}, ErrModeNotGranted
			}
		}
	}
	if err := s.resetOtherUnrestrictedConversationsTx(ctx, tx, workspaceID, actor.UserID, conversationKey, actor.UserID, actor.AuthMethod, now); err != nil {
		return ConversationView{}, err
	}
	var conversationTitle string
	if err := s.queryRow(ctx, tx, `SELECT title FROM ai_conversations WHERE id = ? AND workspace_id = ? AND author_user_id = ?`, conversationKey, workspaceID, actor.UserID).Scan(&conversationTitle); err != nil {
		return ConversationView{}, ErrConversationNotFound
	}
	if _, _, active, err := s.latestActiveRunTx(ctx, tx, workspaceID, conversationKey, actor.UserID); err != nil {
		return ConversationView{}, err
	} else if active {
		return ConversationView{}, ErrModeLocked
	}
	result, err := s.exec(ctx, tx, `
		UPDATE ai_conversations SET mode = ?, mode_reason = '', updated_at = ?
		WHERE id = ? AND workspace_id = ? AND author_user_id = ?
	`, mode, stamp(now), conversationKey, workspaceID, actor.UserID)
	if err != nil {
		return ConversationView{}, err
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		return ConversationView{}, ErrConversationNotFound
	}
	modeMetadata := map[string]any{"conversationId": conversationKey, "conversationTitle": conversationTitle, "mode": mode}
	if mode == ModeUnrestricted {
		modeMetadata["confirmed"] = true
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
		EventType: "assistant.conversation.mode_updated", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod,
		WorkspaceID: workspaceID, TargetType: "ai_conversation", TargetKey: conversationKey,
		Action: "assistant.conversation.mode.update", Outcome: "success", RequestID: audit.RequestID,
		SourceAddress: audit.SourceAddress,
		Metadata:      auditMetadata(modeMetadata),
		CreatedAt:     now,
	}); err != nil {
		return ConversationView{}, err
	}
	if err := tx.Commit(); err != nil {
		return ConversationView{}, err
	}
	return s.view(ctx, s.db, actor.UserID, workspaceID, conversationKey)
}

func (s *Service) loadApprovalTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, approvalID int64) (ActionApproval, identity.UserID, error) {
	var approval ActionApproval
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
		return ActionApproval{}, 0, ErrConversationNotFound
	}
	if err != nil {
		return ActionApproval{}, 0, err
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
func (s *Service) RecordPendingApproval(ctx context.Context, actor identity.Principal, session identity.Session, workspaceID identity.WorkspaceID, conversationKey, runKey int64, operation, argsHash string) (ActionApproval, error) {
	if err := s.recoveryBlocked(ctx); err != nil {
		return ActionApproval{}, err
	}
	principal, err := s.authorizeMember(ctx, actor, session, workspaceID)
	if err != nil {
		return ActionApproval{}, err
	}
	operation = strings.TrimSpace(operation)
	argsHash = strings.TrimSpace(argsHash)
	if operation == "" || len(operation) > 128 || len(argsHash) > 128 {
		return ActionApproval{}, &InvalidError{Fields: map[string]string{"operation": "The approval operation is invalid."}}
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ActionApproval{}, err
	}
	defer tx.Rollback()
	if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, principal, workspaceID, identity.WorkspaceRead); err != nil {
		return ActionApproval{}, err
	}
	access, err := s.authAccessTx(ctx, tx, workspaceID, actor.UserID, principal.Role)
	if err != nil {
		return ActionApproval{}, err
	}
	if !access.Allowed {
		return ActionApproval{}, ErrAccessNotGranted
	}
	policy, err := s.settings.PolicyForTx(ctx, tx, workspaceID)
	if err != nil {
		return ActionApproval{}, err
	}
	if err := policyRuntimeError(policy); err != nil {
		return ActionApproval{}, err
	}
	run, err := s.loadRunTx(ctx, tx, workspaceID, conversationKey, runKey)
	if err != nil {
		return ActionApproval{}, err
	}
	if run.AuthorUserID != actor.UserID || !activeRunStatuses[run.Status] {
		return ActionApproval{}, ErrRunNotActive
	}
	if !policy.Allows(run.ProviderModel, run.ProviderReasoning) {
		return ActionApproval{}, ErrModelUnavailable
	}
	if err := s.settings.RequireProviderPrivacyTx(ctx, tx, workspaceID, runProvider(policy, run), run.ProviderModel); err != nil {
		return ActionApproval{}, err
	}
	now := s.now().UTC()
	var id int64
	if err := s.queryRow(ctx, tx, `
		INSERT INTO ai_action_approvals (
			workspace_id, conversation_id, run_id, user_id, operation, args_hash, state, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?) RETURNING id
	`, workspaceID, conversationKey, runKey, actor.UserID, operation, argsHash, ApprovalStatePending, stamp(now)).Scan(&id); err != nil {
		return ActionApproval{}, err
	}
	if err := tx.Commit(); err != nil {
		return ActionApproval{}, err
	}
	return ActionApproval{ID: id, ConversationID: ConversationIDString(conversationKey), RunID: RunIDString(runKey), Operation: operation, State: ApprovalStatePending, CreatedAt: stamp(now)}, nil
}

// DecideApproval approves or rejects an exact pending approval. A canceled or
// decided approval cannot be revived, and current authority is rechecked.
func (s *Service) DecideActionApproval(ctx context.Context, actor identity.Principal, session identity.Session, workspaceID identity.WorkspaceID, approvalID int64, approve bool, audit identity.AuditContext) (ActionApproval, error) {
	if err := s.recoveryBlocked(ctx); err != nil {
		return ActionApproval{}, err
	}
	principal, err := s.authorizeMember(ctx, actor, session, workspaceID)
	if err != nil {
		return ActionApproval{}, err
	}
	now := s.now().UTC()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ActionApproval{}, err
	}
	defer tx.Rollback()
	if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, principal, workspaceID, identity.WorkspaceRead); err != nil {
		return ActionApproval{}, err
	}
	approval, ownerID, err := s.loadApprovalTx(ctx, tx, workspaceID, approvalID)
	if err != nil {
		return ActionApproval{}, err
	}
	if ownerID != actor.UserID {
		return ActionApproval{}, ErrConversationNotFound
	}
	if approval.State != ApprovalStatePending {
		return ActionApproval{}, ErrApprovalNotPending
	}
	access, err := s.authAccessTx(ctx, tx, workspaceID, actor.UserID, principal.Role)
	if err != nil {
		return ActionApproval{}, err
	}
	if !access.Allowed {
		return ActionApproval{}, ErrAccessNotGranted
	}
	policy, err := s.settings.PolicyForTx(ctx, tx, workspaceID)
	if err != nil {
		return ActionApproval{}, err
	}
	if err := policyRuntimeError(policy); err != nil {
		return ActionApproval{}, err
	}
	runKey, err := ParseRunID(approval.RunID)
	if err != nil {
		return ActionApproval{}, ErrRunNotFound
	}
	conversationKey, err := ParseConversationID(approval.ConversationID)
	if err != nil {
		return ActionApproval{}, ErrConversationNotFound
	}
	run, err := s.loadRunTx(ctx, tx, workspaceID, conversationKey, runKey)
	if err != nil {
		return ActionApproval{}, err
	}
	if run.AuthorUserID != actor.UserID || !activeRunStatuses[run.Status] {
		return ActionApproval{}, ErrRunNotActive
	}
	if !policy.Allows(run.ProviderModel, run.ProviderReasoning) {
		return ActionApproval{}, ErrModelUnavailable
	}
	if err := s.settings.RequireProviderPrivacyTx(ctx, tx, workspaceID, runProvider(policy, run), run.ProviderModel); err != nil {
		return ActionApproval{}, err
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
		return ActionApproval{}, err
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		return ActionApproval{}, ErrApprovalNotPending
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
		EventType: "assistant.approval.decided", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod,
		WorkspaceID: workspaceID, TargetType: "ai_run", TargetKey: runKey,
		Action: "assistant.approval." + state, Outcome: "success", RequestID: audit.RequestID,
		SourceAddress: audit.SourceAddress,
		Metadata:      auditMetadata(map[string]any{"approvalId": approvalID, "conversationId": conversationKey, "runId": runKey, "operation": approval.Operation, "decision": state}),
		CreatedAt:     now,
	}); err != nil {
		return ActionApproval{}, err
	}
	if err := tx.Commit(); err != nil {
		return ActionApproval{}, err
	}
	decided := stamp(now)
	return ActionApproval{ID: approval.ID, ConversationID: approval.ConversationID, RunID: approval.RunID, Operation: approval.Operation, State: state, CreatedAt: approval.CreatedAt, DecidedAt: &decided}, nil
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
		SELECT r.id, r.conversation_id, r.author_user_id, r.provider_model, r.provider_reasoning, r.assistant_message_id, r.mode, c.mode
		FROM ai_runs r
		JOIN ai_conversations c ON c.id = r.conversation_id AND c.workspace_id = r.workspace_id
		WHERE r.workspace_id = ? AND r.status IN (?, ?, ?, ?)
	`), workspaceID, RunStatusConnecting, RunStatusGenerating, RunStatusReconnecting, RunStatusAwaitingApproval)
	if err != nil {
		return nil, err
	}
	type activeRun struct {
		id, conversationID, assistantMessageID, authorID int64
		model, reasoning                                 string
		runMode, convMode                                string
	}
	active := make([]activeRun, 0)
	for rows.Next() {
		var run activeRun
		if err := rows.Scan(&run.id, &run.conversationID, &run.authorID, &run.model, &run.reasoning, &run.assistantMessageID, &run.runMode, &run.convMode); err != nil {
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
				} else if run.runMode == ModeAuto || run.runMode == ModeUnrestricted {
					auto, autoErr := s.settings.AutoForTx(ctx, tx, workspaceID, identity.UserID(run.authorID), role)
					if autoErr != nil {
						return nil, autoErr
					}
					unrestricted, unrestrictedErr := s.settings.UnrestrictedForTx(ctx, tx, workspaceID, identity.UserID(run.authorID), role)
					if unrestrictedErr != nil {
						return nil, unrestrictedErr
					}
					if run.convMode != run.runMode {
						if run.runMode == ModeUnrestricted && unrestricted.Allowed {
							reason = PolicyReasonUnrestrictedSwitched
						} else if reason = modeFallbackReason(run.runMode, auto, unrestricted); reason == "" {
							reason = PolicyReasonAutoRevoked
						}
					} else {
						reason = modeFallbackReason(run.runMode, auto, unrestricted)
					}
				}
				if reason == "" && run.model != "" && !policy.Allows(run.model, run.reasoning) {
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
	// Any Auto or Unrestricted conversation whose author no longer has the
	// required live grants falls back to Require approval with an explanatory
	// reason. Old conversations never silently resume a higher mode after
	// access is restored.
	modeRows, err := tx.QueryContext(ctx, s.bind(`
		SELECT id, author_user_id, mode FROM ai_conversations
		WHERE workspace_id = ? AND mode IN (?, ?)
	`), workspaceID, ModeAuto, ModeUnrestricted)
	if err != nil {
		return nil, err
	}
	type modeConversation struct {
		id, authorID int64
		mode         string
	}
	modeConversations := make([]modeConversation, 0)
	for modeRows.Next() {
		var conv modeConversation
		if err := modeRows.Scan(&conv.id, &conv.authorID, &conv.mode); err != nil {
			modeRows.Close()
			return nil, err
		}
		modeConversations = append(modeConversations, conv)
	}
	if err := modeRows.Close(); err != nil {
		return nil, err
	}
	if err := modeRows.Err(); err != nil {
		return nil, err
	}
	for _, conv := range modeConversations {
		reason := ""
		if !workspaceReady {
			reason = PolicyReasonAIDisabled
		} else {
			role, err := s.currentMemberRoleTx(ctx, tx, workspaceID, identity.UserID(conv.authorID))
			if err != nil {
				return nil, err
			}
			if role == "" {
				reason = PolicyReasonAccessRevoked
			} else {
				access, err := s.authAccessTx(ctx, tx, workspaceID, identity.UserID(conv.authorID), role)
				if err != nil {
					return nil, err
				}
				if !access.Allowed {
					reason = PolicyReasonAccessRevoked
				} else {
					auto, err := s.settings.AutoForTx(ctx, tx, workspaceID, identity.UserID(conv.authorID), role)
					if err != nil {
						return nil, err
					}
					unrestricted, err := s.settings.UnrestrictedForTx(ctx, tx, workspaceID, identity.UserID(conv.authorID), role)
					if err != nil {
						return nil, err
					}
					reason = modeFallbackReason(conv.mode, auto, unrestricted)
				}
			}
		}
		if reason == "" {
			continue
		}
		if _, err := s.exec(ctx, tx, `
			UPDATE ai_conversations SET mode = ?, mode_reason = ?, updated_at = ?
			WHERE id = ? AND workspace_id = ? AND mode = ?
		`, ModeRequireApproval, reason, stamp(now), conv.id, workspaceID, conv.mode); err != nil {
			return nil, err
		}
		if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
			EventType: "assistant.conversation.mode_fallback", ActorUserID: 0, AuthMethod: "system",
			WorkspaceID: workspaceID, TargetType: "ai_conversation", TargetKey: conv.id,
			Action: "assistant.conversation.mode.fallback", Outcome: "stopped",
			Metadata:  auditMetadata(map[string]any{"conversationId": conv.id, "fromMode": conv.mode, "toMode": ModeRequireApproval, "reason": reason}),
			CreatedAt: now,
		}); err != nil {
			return nil, err
		}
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
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return nil, err
			}
			if errors.Is(err, sql.ErrNoRows) || !activeRunStatuses[runStatus] {
				reason = PolicyReasonModelChanged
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
	if err := s.reconcileRichApprovalsTx(ctx, tx, workspaceID, policy, workspaceReady, stoppedReasons, now); err != nil {
		return nil, err
	}
	return cancelIDs, nil
}

func (s *Service) reconcileRichApprovalsTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, policy workspaceai.Policy, workspaceReady bool, stoppedReasons map[int64]string, now time.Time) error {
	rows, err := tx.QueryContext(ctx, s.bind(`
		SELECT id, workspace_id, conversation_id, run_id, author_user_id, tool_call_id, call_id,
			operation, tool_name, title, arguments, args_hash, target_type, target_key, target_summary,
			consequences, precondition_hash, precondition_summary, status, decision, operation_id,
			decision_session_id, decided_by_user_id, decided_at, dispatch_state, outcome, outcome_state,
			error_code, created_at, updated_at, finished_at, mode, risk_class, risk_category,
			exception_used, exception_catalog_version, exception_grant_version
		FROM ai_approvals WHERE workspace_id = ? AND status = ?
	`), workspaceID, ApprovalStatusPending)
	if err != nil {
		return err
	}
	pending := make([]approvalRow, 0)
	for rows.Next() {
		var row approvalRow
		if err := rows.Scan(
			&row.ID, &row.WorkspaceID, &row.ConversationID, &row.RunID, &row.AuthorUserID, &row.ToolCallID, &row.CallID,
			&row.Operation, &row.ToolName, &row.Title, &row.Arguments, &row.ArgsHash, &row.TargetType, &row.TargetKey, &row.TargetSummary,
			&row.Consequences, &row.PreconditionHash, &row.PreconditionSummary, &row.Status, &row.Decision, &row.OperationID,
			&row.DecisionSessionID, &row.DecidedByUserID, &row.DecidedAt, &row.DispatchState, &row.Outcome, &row.OutcomeState,
			&row.ErrorCode, &row.CreatedAt, &row.UpdatedAt, &row.FinishedAt, &row.Mode, &row.RiskClass, &row.RiskCategory,
			&row.ExceptionUsed, &row.ExceptionCatalogVersion, &row.ExceptionGrantVersion,
		); err != nil {
			rows.Close()
			return err
		}
		pending = append(pending, row)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, row := range pending {
		reason := stoppedReasons[row.RunID]
		if reason == "" && !workspaceReady {
			reason = PolicyReasonAIDisabled
		}
		if reason == "" {
			role, err := s.currentMemberRoleTx(ctx, tx, workspaceID, row.AuthorUserID)
			if err != nil {
				return err
			}
			if role == "" {
				reason = PolicyReasonAccessRevoked
			} else {
				access, err := s.authAccessTx(ctx, tx, workspaceID, row.AuthorUserID, role)
				if err != nil {
					return err
				}
				if !access.Allowed {
					reason = PolicyReasonAccessRevoked
				} else if row.Mode == ModeAuto || row.Mode == ModeUnrestricted {
					var convMode string
					err := s.queryRow(ctx, tx, `SELECT mode FROM ai_conversations WHERE id = ? AND workspace_id = ?`, row.ConversationID, workspaceID).Scan(&convMode)
					if err != nil && !errors.Is(err, sql.ErrNoRows) {
						return err
					}
					auto, autoErr := s.settings.AutoForTx(ctx, tx, workspaceID, row.AuthorUserID, role)
					if autoErr != nil {
						return autoErr
					}
					unrestricted, unrestrictedErr := s.settings.UnrestrictedForTx(ctx, tx, workspaceID, row.AuthorUserID, role)
					if unrestrictedErr != nil {
						return unrestrictedErr
					}
					if convMode != row.Mode {
						if row.Mode == ModeUnrestricted && unrestricted.Allowed {
							reason = PolicyReasonUnrestrictedSwitched
						} else if reason = modeFallbackReason(row.Mode, auto, unrestricted); reason == "" {
							reason = PolicyReasonAutoRevoked
						}
					} else {
						reason = modeFallbackReason(row.Mode, auto, unrestricted)
					}
				}
			}
		}
		if reason == "" {
			var runStatus, model, reasoning string
			err := s.queryRow(ctx, tx, `SELECT status, provider_model, provider_reasoning FROM ai_runs WHERE id = ? AND workspace_id = ?`, row.RunID, workspaceID).Scan(&runStatus, &model, &reasoning)
			if errors.Is(err, sql.ErrNoRows) {
				reason = "run_not_active"
			} else if err != nil {
				return err
			} else if runStatus != RunStatusAwaitingApproval {
				reason = "run_not_active"
			} else if !policy.Allows(model, reasoning) {
				reason = PolicyReasonModelChanged
			}
		}
		if reason == "" {
			continue
		}
		if err := s.cancelApprovalRowTx(ctx, tx, row, ApprovalStatusPending, reason, 0, "system", now); err != nil {
			return err
		}
	}
	return nil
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

// ReconcileProviderPrivacyTx stops matching active runs in the same
// transaction that invalidates their provider review. Already-started provider
// work is reported as outcome unknown; it is never presented as recalled.
func (s *Service) ReconcileProviderPrivacyTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, provider, model string, now time.Time) ([]int64, error) {
	policy, err := s.settings.PolicyForTx(ctx, tx, workspaceID)
	if err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, s.bind(`
		SELECT r.id, r.conversation_id, r.author_user_id, r.assistant_message_id, r.provider, r.provider_model
		FROM ai_runs r
		WHERE r.workspace_id = ? AND r.status IN (?, ?, ?, ?)
	`), workspaceID, RunStatusConnecting, RunStatusGenerating, RunStatusReconnecting, RunStatusAwaitingApproval)
	if err != nil {
		return nil, err
	}
	type privacyRun struct {
		id, conversationID, authorID, assistantMessageID int64
		provider, model                                  string
	}
	active := make([]privacyRun, 0)
	for rows.Next() {
		var run privacyRun
		if err := rows.Scan(&run.id, &run.conversationID, &run.authorID, &run.assistantMessageID, &run.provider, &run.model); err != nil {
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
	cancelIDs := make([]int64, 0)
	for _, run := range active {
		runPolicyProvider := providerForRun(policy, run.provider, run.model)
		if provider != "" && runPolicyProvider != provider {
			continue
		}
		if model != "" && run.model != model {
			continue
		}
		if err := s.stopRunForPolicyTx(ctx, tx, workspaceID, run.conversationID, run.id, identity.UserID(run.authorID), run.assistantMessageID, PolicyReasonPrivacyReview, now); err != nil {
			return nil, err
		}
		cancelIDs = append(cancelIDs, run.id)
	}
	return cancelIDs, nil
}

func providerForRun(policy workspaceai.Policy, provider, model string) string {
	if provider != "" {
		return provider
	}
	if option, ok := policy.ModelOption(model); ok {
		return modelProvider(policy, option)
	}
	return modelProvider(policy, workspaceai.ModelOption{})
}

func (s *Service) stopRunForPolicyTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, conversationKey, runKey int64, authorID identity.UserID, assistantMessageID int64, reason string, now time.Time) error {
	result, err := s.exec(ctx, tx, `
		UPDATE ai_runs SET status = ?, error_code = ?, provider_state = '', provider_state_key_version = 0, finished_at = ?, updated_at = ?
		WHERE id = ? AND workspace_id = ? AND conversation_id = ? AND status IN (?, ?, ?, ?)
	`, RunStatusStopped, reason, stamp(now), stamp(now), runKey, workspaceID, conversationKey,
		RunStatusConnecting, RunStatusGenerating, RunStatusReconnecting, RunStatusAwaitingApproval)
	if err != nil {
		return err
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		return nil
	}
	if reason == PolicyReasonPrivacyReview {
		if _, err := s.exec(ctx, tx, `UPDATE ai_runs SET outcome_state = ?, updated_at = ? WHERE id = ?`, OutcomeUnknown, stamp(now), runKey); err != nil {
			return err
		}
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
	if err := s.settings.MarkRunBudgetUnknownTx(ctx, tx, workspaceID, runKey, reason, identity.Principal{AuthMethod: "system"}, identity.AuditContext{}, now); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `
		UPDATE ai_action_approvals SET state = ?, cancel_reason = ?, decided_at = ?
		WHERE workspace_id = ? AND run_id = ? AND state = ?
	`, ApprovalStateCanceled, reason, stamp(now), workspaceID, runKey, ApprovalStatePending); err != nil {
		return err
	}
	if err := s.cancelPendingApprovalsTx(ctx, tx, workspaceID, conversationKey, runKey, reason, 0, "system", now); err != nil {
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

// ReconcileExceptionRevocationsTx cancels pending automatic approvals that
// depended on a revoked grant or disabled workspace exception. The owner's
// exception save runs this in the same transaction as the revocation.
func (s *Service) ReconcileExceptionRevocationsTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, revocations []workspaceai.ExceptionRevocation, now time.Time) ([]int64, error) {
	cancelIDs := make([]int64, 0)
	for _, revocation := range revocations {
		rows, err := tx.QueryContext(ctx, s.bind(`
			SELECT id, conversation_id FROM ai_approvals
			WHERE workspace_id = ? AND author_user_id = ? AND tool_name = ? AND decision = ? AND status = ? AND dispatch_state = ? AND exception_used = 1
		`), workspaceID, revocation.UserID, revocation.Action, ApprovalDecisionAuto, ApprovalStatusApproved, DispatchStatePrepared)
		if err != nil {
			return nil, err
		}
		type pending struct{ id, conversationID int64 }
		items := make([]pending, 0)
		for rows.Next() {
			var item pending
			if err := rows.Scan(&item.id, &item.conversationID); err != nil {
				rows.Close()
				return nil, err
			}
			items = append(items, item)
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		for _, item := range items {
			row, err := loadApprovalRow(ctx, tx, s.bind, workspaceID, item.conversationID, item.id)
			if err != nil {
				return nil, err
			}
			reason := "exception_revoked"
			if revocation.Reason != "" {
				reason = revocation.Reason
			}
			result, err := s.exec(ctx, tx, `
				UPDATE ai_approvals SET status = ?, dispatch_state = ?, outcome = '', outcome_state = ?, error_code = ?, finished_at = ?, updated_at = ?
				WHERE id = ? AND status = ? AND decision = ? AND dispatch_state = ?
			`, ApprovalStatusCanceled, DispatchStateRecorded, OutcomeKnown, reason, stamp(now), stamp(now), row.ID, ApprovalStatusApproved, ApprovalDecisionAuto, DispatchStatePrepared)
			if err != nil {
				return nil, err
			}
			if changed, _ := result.RowsAffected(); changed != 1 {
				continue
			}
			if _, err := s.updateToolCallStatusFromTx(ctx, tx, row.ToolCallID, ToolStatusPending, ToolStatusFailed, "The exception grant is no longer active; nothing ran.", "", reason, now); err != nil {
				return nil, err
			}
			if _, err := s.exec(ctx, tx, `UPDATE ai_conversations SET mode = ?, mode_reason = ?, updated_at = ? WHERE id = ? AND workspace_id = ? AND mode = ?`,
				ModeRequireApproval, reason, stamp(now), row.ConversationID, workspaceID, ModeUnrestricted); err != nil {
				return nil, err
			}
			var runStatus string
			var assistantMessageID int64
			runErr := s.queryRow(ctx, tx, `SELECT status, assistant_message_id FROM ai_runs WHERE id = ? AND workspace_id = ?`, row.RunID, workspaceID).Scan(&runStatus, &assistantMessageID)
			if runErr == nil && activeRunStatuses[runStatus] {
				if err := s.stopRunForPolicyTx(ctx, tx, workspaceID, row.ConversationID, row.RunID, row.AuthorUserID, assistantMessageID, reason, now); err != nil {
					return nil, err
				}
				cancelIDs = append(cancelIDs, row.RunID)
			}
			if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
				EventType: "assistant.approval.executed", ActorUserID: 0, AuthMethod: "system",
				WorkspaceID: workspaceID, TargetType: "ai_approval", TargetKey: row.ID,
				Action: row.ToolName, Outcome: "canceled",
				Metadata: approvalAuditMetadata(row, map[string]any{
					"status": ApprovalStatusCanceled, "decision": ApprovalDecisionAuto, "automatic": true, "errorCode": reason,
				}),
				CreatedAt: now,
			}); err != nil {
				return nil, err
			}
		}
	}
	return cancelIDs, nil
}

// CancelRuns requests dispatch cancellation after policy transaction commit.
func (s *Service) CancelRuns(ctx context.Context, workspaceID identity.WorkspaceID, runIDs []int64) {
	for _, runID := range runIDs {
		s.cancelDispatch(ctx, workspaceID, runID)
	}
}
