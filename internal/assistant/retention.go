package assistant

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
)

const TombstoneExportFormat = "dynamis-code.assistant-tombstones/v1"

type tombstoneRow struct {
	ID          int64
	DeletionID  string
	Reason      string
	State       string
	RequestedAt string
	CompletedAt sql.NullString
	ReplayedAt  sql.NullString
}

type deletionRun struct {
	ID                 int64
	AssistantMessageID int64
	Status             string
}

func deletionErrorCode(reason string) string {
	switch reason {
	case DeletionReasonInactivity:
		return "inactivity_expired"
	case DeletionReasonMembership:
		return "membership_removed"
	case DeletionReasonWorkspace:
		return "workspace_deleted"
	case DeletionReasonRestore:
		return "restore_replay"
	default:
		return "deleted_by_user"
	}
}

func isDeletionStopCode(code string) bool {
	switch code {
	case "deleted_by_user", "inactivity_expired", "membership_removed", "workspace_deleted", "restore_replay", "stopped_by_user", "conversation_deleted":
		return true
	default:
		return false
	}
}

func validReason(value string) bool {
	if value == "" || len(value) > 64 {
		return false
	}
	for _, r := range value {
		if !(r == '_' || r == '-' || r == '.' || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')) {
			return false
		}
	}
	return true
}

func (s *Service) recoveryUnresolved(ctx context.Context) (bool, error) {
	if !s.restoreRequired {
		return false, nil
	}
	if s.restoreTokenHash == "" {
		return true, nil
	}
	var tokenHash string
	err := s.queryRow(ctx, s.db, `SELECT token_hash FROM ai_recovery_proofs WHERE id = 1`).Scan(&tokenHash)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return true, err
	}
	return tokenHash != s.restoreTokenHash, nil
}

func (s *Service) recoveryBlocked(ctx context.Context) error {
	unresolved, err := s.recoveryUnresolved(ctx)
	if err != nil || unresolved {
		return ErrRecoveryRequired
	}
	return nil
}

func (s *Service) recoveryBlockedTx(ctx context.Context, tx *sql.Tx) error {
	if !s.restoreRequired {
		return nil
	}
	if s.restoreTokenHash == "" {
		return ErrRecoveryRequired
	}
	var tokenHash string
	err := s.queryRow(ctx, tx, `SELECT token_hash FROM ai_recovery_proofs WHERE id = 1`).Scan(&tokenHash)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrRecoveryRequired
	}
	if err != nil {
		return err
	}
	if tokenHash != s.restoreTokenHash {
		return ErrRecoveryRequired
	}
	return nil
}

// RecoveryState reports the restore replay gate and unresolved deletion work.
func (s *Service) RecoveryState(ctx context.Context) (RecoveryState, error) {
	state := RecoveryState{RestoreReplayRequired: s.restoreRequired, ReplayProven: !s.restoreRequired}
	if err := s.queryRow(ctx, s.db, `SELECT COUNT(*) FROM ai_conversation_tombstones WHERE state = ?`, TombstoneStatePending).Scan(&state.PendingDeletions); err != nil {
		return RecoveryState{}, err
	}
	if err := s.queryRow(ctx, s.db, `SELECT COUNT(*) FROM ai_conversation_tombstones`).Scan(&state.Tombstones); err != nil {
		return RecoveryState{}, err
	}
	var replayedAt string
	if err := s.queryRow(ctx, s.db, `SELECT replayed_at FROM ai_recovery_proofs WHERE id = 1`).Scan(&replayedAt); err == nil {
		state.LastReplayedAt = &replayedAt
		if s.restoreRequired && s.restoreTokenHash != "" {
			var tokenHash string
			if err := s.queryRow(ctx, s.db, `SELECT token_hash FROM ai_recovery_proofs WHERE id = 1`).Scan(&tokenHash); err != nil {
				return RecoveryState{}, err
			}
			state.ReplayProven = tokenHash == s.restoreTokenHash
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return RecoveryState{}, err
	}
	if s.restoreRequired && state.ReplayProven && s.restoreTokenHash == "" {
		state.ReplayProven = false
	}
	state.Unresolved = s.restoreRequired && !state.ReplayProven
	return state, nil
}

// ExportTombstones returns the durable deletion journal without conversation
// content. Operators keep it outside encrypted backups for restore replay.
func (s *Service) ExportTombstones(ctx context.Context) (TombstoneExport, error) {
	rows, err := s.db.QueryContext(ctx, s.bind(`
		SELECT workspace_id, conversation_id, deletion_id, reason, state, requested_at, completed_at
		FROM ai_conversation_tombstones ORDER BY workspace_id, conversation_id, id
	`))
	if err != nil {
		return TombstoneExport{}, err
	}
	defer rows.Close()
	export := TombstoneExport{FormatVersion: TombstoneExportFormat, ExportedAt: stamp(s.now().UTC()), Tombstones: []Tombstone{}}
	for rows.Next() {
		var item Tombstone
		var completed sql.NullString
		if err := rows.Scan(&item.WorkspaceID, &item.ConversationID, &item.DeletionID, &item.Reason, &item.State, &item.RequestedAt, &completed); err != nil {
			return TombstoneExport{}, err
		}
		if completed.Valid {
			value := completed.String
			item.CompletedAt = &value
		}
		export.Tombstones = append(export.Tombstones, item)
	}
	return export, rows.Err()
}

func normalizeReplayRecords(records []Tombstone, now time.Time) ([]Tombstone, error) {
	out := make([]Tombstone, 0, len(records))
	seen := make(map[string]string, len(records))
	seenDeletion := map[string]bool{}
	for _, record := range records {
		record.DeletionID = strings.TrimSpace(record.DeletionID)
		record.Reason = strings.TrimSpace(record.Reason)
		record.State = strings.TrimSpace(record.State)
		record.RequestedAt = strings.TrimSpace(record.RequestedAt)
		if record.WorkspaceID <= 0 || record.ConversationID <= 0 || record.DeletionID == "" || len(record.DeletionID) > 128 ||
			strings.ContainsFunc(record.DeletionID, func(r rune) bool { return r < 0x21 || r > 0x7e }) || !validReason(record.Reason) {
			return nil, &InvalidError{Fields: map[string]string{"tombstone": "The deletion tombstone is invalid."}}
		}
		if record.State != TombstoneStatePending && record.State != TombstoneStateDeleted {
			return nil, &InvalidError{Fields: map[string]string{"state": "The deletion tombstone state is invalid."}}
		}
		requested, err := time.Parse(time.RFC3339Nano, record.RequestedAt)
		if err != nil || requested.IsZero() {
			return nil, &InvalidError{Fields: map[string]string{"requestedAt": "The deletion request time is invalid."}}
		}
		if record.CompletedAt != nil {
			if _, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(*record.CompletedAt)); err != nil {
				return nil, &InvalidError{Fields: map[string]string{"completedAt": "The deletion completion time is invalid."}}
			}
		}
		key := identity.WorkspaceID(record.WorkspaceID).String() + ":" + ConversationIDString(record.ConversationID)
		if existing, ok := seen[key]; ok {
			if existing != record.DeletionID {
				return nil, ErrTombstoneConflict
			}
			continue
		}
		if seenDeletion[record.DeletionID] {
			return nil, ErrTombstoneConflict
		}
		seen[key] = record.DeletionID
		seenDeletion[record.DeletionID] = true
		out = append(out, record)
	}
	return out, nil
}

// ReplayTombstones applies an authoritative deletion journal to a restored
// database before private conversations or workers are made available. It
// never revives content and uses the existing deletion identity for retries.
func (s *Service) ReplayTombstones(ctx context.Context, token string, records []Tombstone) (ReplayResult, error) {
	token = strings.TrimSpace(token)
	if token == "" || (s.restoreRequired && s.restoreTokenHash == "") || (s.restoreTokenHash != "" && hashSecret(token) != s.restoreTokenHash) {
		return ReplayResult{}, ErrRecoveryToken
	}
	now := s.now().UTC()
	normalized, err := normalizeReplayRecords(records, now)
	if err != nil {
		return ReplayResult{}, err
	}
	result := ReplayResult{}
	for _, record := range normalized {
		result.Applied++
		deleted, err := s.replayTombstone(ctx, record, now)
		if err != nil {
			return result, err
		}
		if deleted {
			result.Deleted++
		} else {
			result.Pending++
		}
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	if _, err := s.exec(ctx, tx, `
		INSERT INTO ai_recovery_proofs (id, token_hash, replayed_at) VALUES (1, ?, ?)
		ON CONFLICT (id) DO UPDATE SET token_hash = excluded.token_hash, replayed_at = excluded.replayed_at
	`, hashSecret(token), stamp(now)); err != nil {
		return ReplayResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return ReplayResult{}, err
	}
	result.ReplayProven = true
	return result, nil
}

func (s *Service) replayTombstone(ctx context.Context, record Tombstone, now time.Time) (bool, error) {
	workspaceID := identity.WorkspaceID(record.WorkspaceID)
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var existing tombstoneRow
	err = s.queryRow(ctx, tx, `
		SELECT id, deletion_id, reason, state, requested_at, completed_at
		FROM ai_conversation_tombstones WHERE workspace_id = ? AND conversation_id = ?
	`, workspaceID, record.ConversationID).Scan(&existing.ID, &existing.DeletionID, &existing.Reason, &existing.State, &existing.RequestedAt, &existing.CompletedAt)
	exists := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	var conflictWorkspace identity.WorkspaceID
	var conflictConversation int64
	if err := s.queryRow(ctx, tx, `SELECT workspace_id, conversation_id FROM ai_conversation_tombstones WHERE deletion_id = ?`, record.DeletionID).Scan(&conflictWorkspace, &conflictConversation); err == nil {
		if conflictWorkspace != workspaceID || conflictConversation != record.ConversationID {
			return false, ErrTombstoneConflict
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	if exists && existing.DeletionID != record.DeletionID {
		return false, ErrTombstoneConflict
	}
	var convState string
	var authorID identity.UserID
	err = s.queryRow(ctx, tx, `
		SELECT deletion_state, author_user_id FROM ai_conversations WHERE id = ? AND workspace_id = ?
	`, record.ConversationID, workspaceID).Scan(&convState, &authorID)
	conversationExists := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	if !conversationExists {
		if !exists {
			completedAt := sql.NullString{}
			state := record.State
			if state == TombstoneStateDeleted {
				if record.CompletedAt != nil {
					completedAt = sql.NullString{String: strings.TrimSpace(*record.CompletedAt), Valid: true}
				} else {
					completedAt = sql.NullString{String: stamp(now), Valid: true}
				}
			}
			if err := s.insertTombstoneTx(ctx, tx, workspaceID, record.ConversationID, record.DeletionID, record.Reason, state, record.RequestedAt, completedAt, now); err != nil {
				return false, err
			}
		}
		if err := tx.Commit(); err != nil {
			return false, err
		}
		if exists && existing.State == TombstoneStateDeleted {
			return true, nil
		}
		return record.State == TombstoneStateDeleted, nil
	}
	if !exists {
		if err := s.insertTombstoneTx(ctx, tx, workspaceID, record.ConversationID, record.DeletionID, record.Reason, TombstoneStatePending, record.RequestedAt, sql.NullString{}, now); err != nil {
			return false, err
		}
		existing.Reason, existing.DeletionID, existing.State = record.Reason, record.DeletionID, TombstoneStatePending
	} else if existing.State == TombstoneStateDeleted && convState == DeletionStateDeleted {
		if err := tx.Commit(); err != nil {
			return false, err
		}
		return true, nil
	} else if existing.State == TombstoneStateDeleted {
		if _, err := s.exec(ctx, tx, `
			UPDATE ai_conversation_tombstones SET state = ?, completed_at = NULL, replayed_at = ?, updated_at = ?
			WHERE workspace_id = ? AND conversation_id = ?
		`, TombstoneStatePending, stamp(now), stamp(now), workspaceID, record.ConversationID); err != nil {
			return false, err
		}
		existing.State = TombstoneStatePending
	}
	reason := existing.Reason
	if !exists {
		reason = record.Reason
	}
	wasActive := convState == DeletionStateActive
	if convState != DeletionStateDeleted {
		if _, err := s.exec(ctx, tx, `
			UPDATE ai_conversations SET deletion_state = ?, deletion_requested_at = COALESCE(deletion_requested_at, ?), updated_at = ?
			WHERE id = ? AND workspace_id = ?
		`, DeletionStatePending, existing.RequestedAt, stamp(now), record.ConversationID, workspaceID); err != nil {
			return false, err
		}
		if _, err := s.exec(ctx, tx, `
			UPDATE ai_conversation_tombstones SET replayed_at = ?, updated_at = ?
			WHERE workspace_id = ? AND conversation_id = ? AND state = ?
		`, stamp(now), stamp(now), workspaceID, record.ConversationID, TombstoneStatePending); err != nil {
			return false, err
		}
		if _, err := s.applyDeletionTx(ctx, tx, workspaceID, record.ConversationID, reason, 0, "system", now); err != nil {
			return false, err
		}
		blocked, err := s.deletionBlockedTx(ctx, tx, workspaceID, record.ConversationID)
		if err != nil {
			return false, err
		}
		if !blocked {
			if convState != DeletionStateDeleted {
				if err := s.finalizeConversationDeletionTx(ctx, tx, workspaceID, record.ConversationID, now); err != nil {
					return false, err
				}
				if err := s.recordConversationDeletionAuditTx(ctx, tx, identity.Principal{AuthMethod: "system"}, workspaceID, record.ConversationID, "success", identity.AuditContext{}, now); err != nil {
					return false, err
				}
			}
			if err := tx.Commit(); err != nil {
				return false, err
			}
			return true, nil
		}
		if wasActive {
			if err := s.recordConversationDeletionAuditTx(ctx, tx, identity.Principal{AuthMethod: "system"}, workspaceID, record.ConversationID, "pending", identity.AuditContext{}, now); err != nil {
				return false, err
			}
		}
		if err := tx.Commit(); err != nil {
			return false, err
		}
		result, err := s.finishPendingDeletion(ctx, workspaceID, record.ConversationID, authorID, 0, "system", identity.AuditContext{}, nil, s.now().UTC(), "")
		if err != nil {
			return false, err
		}
		return result.DeletionState == DeletionStateDeleted, nil
	}
	if err := s.finalizeConversationDeletionTx(ctx, tx, workspaceID, record.ConversationID, now); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Service) insertTombstoneTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, conversationKey int64, deletionID, reason, state, requestedAt string, completedAt sql.NullString, now time.Time) error {
	if reason == "" {
		reason = DeletionReasonUser
	}
	if requestedAt == "" {
		requestedAt = stamp(now)
	}
	var completed any
	if completedAt.Valid {
		completed = completedAt.String
	}
	_, err := s.exec(ctx, tx, `
		INSERT INTO ai_conversation_tombstones (
			workspace_id, conversation_id, deletion_id, reason, state,
			requested_at, completed_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, workspaceID, conversationKey, deletionID, reason, state, requestedAt, completed, stamp(now))
	return err
}

func (s *Service) loadTombstoneTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, conversationKey int64) (tombstoneRow, bool, error) {
	var row tombstoneRow
	err := s.queryRow(ctx, tx, `
		SELECT id, deletion_id, reason, state, requested_at, completed_at, replayed_at
		FROM ai_conversation_tombstones WHERE workspace_id = ? AND conversation_id = ?
	`, workspaceID, conversationKey).Scan(&row.ID, &row.DeletionID, &row.Reason, &row.State, &row.RequestedAt, &row.CompletedAt, &row.ReplayedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return tombstoneRow{}, false, nil
	}
	if err != nil {
		return tombstoneRow{}, false, err
	}
	return row, true, nil
}

func (s *Service) ensureTombstoneTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, conversationKey int64, reason string, now time.Time) (tombstoneRow, error) {
	row, found, err := s.loadTombstoneTx(ctx, tx, workspaceID, conversationKey)
	if err != nil {
		return tombstoneRow{}, err
	}
	if found {
		return row, nil
	}
	deletionID, err := id.New()
	if err != nil {
		return tombstoneRow{}, err
	}
	if reason == "" {
		reason = DeletionReasonUser
	}
	if err := s.insertTombstoneTx(ctx, tx, workspaceID, conversationKey, deletionID, reason, TombstoneStatePending, stamp(now), sql.NullString{}, now); err != nil {
		return tombstoneRow{}, err
	}
	return tombstoneRow{DeletionID: deletionID, Reason: reason, State: TombstoneStatePending, RequestedAt: stamp(now)}, nil
}

func (s *Service) ensureDeletedTombstoneTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, conversationKey int64, now time.Time) error {
	row, found, err := s.loadTombstoneTx(ctx, tx, workspaceID, conversationKey)
	if err != nil {
		return err
	}
	if found {
		if row.State == TombstoneStateDeleted {
			return nil
		}
		_, err = s.exec(ctx, tx, `
			UPDATE ai_conversation_tombstones SET state = ?, completed_at = COALESCE(completed_at, ?), updated_at = ?
			WHERE workspace_id = ? AND conversation_id = ?
		`, TombstoneStateDeleted, stamp(now), stamp(now), workspaceID, conversationKey)
		return err
	}
	deletionID, err := id.New()
	if err != nil {
		return err
	}
	return s.insertTombstoneTx(ctx, tx, workspaceID, conversationKey, deletionID, "legacy_deleted", TombstoneStateDeleted, stamp(now), sql.NullString{String: stamp(now), Valid: true}, now)
}

// applyDeletionTx records cancellation of pending approvals and active tool
// work, revokes delegations, and marks runs requiring remote cancellation.
// It is idempotent and never deletes conversation content.
func (s *Service) applyDeletionTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, conversationKey int64, reason string, actorID identity.UserID, authMethod string, now time.Time) (string, error) {
	code := deletionErrorCode(reason)
	rows, err := tx.QueryContext(ctx, s.bind(`
		SELECT id, assistant_message_id, status FROM ai_runs
		WHERE workspace_id = ? AND conversation_id = ? AND status IN (?, ?, ?, ?)
		ORDER BY id
	`), workspaceID, conversationKey, RunStatusConnecting, RunStatusGenerating, RunStatusReconnecting, RunStatusAwaitingApproval)
	if err != nil {
		return "", err
	}
	runs := make([]deletionRun, 0)
	for rows.Next() {
		var run deletionRun
		if err := rows.Scan(&run.ID, &run.AssistantMessageID, &run.Status); err != nil {
			rows.Close()
			return "", err
		}
		runs = append(runs, run)
	}
	if err := rows.Close(); err != nil {
		return "", err
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	if _, err := s.exec(ctx, tx, `
		UPDATE ai_conversations SET deletion_state = ?, deletion_requested_at = COALESCE(deletion_requested_at, ?), updated_at = ?
		WHERE id = ? AND workspace_id = ? AND deletion_state <> ?
	`, DeletionStatePending, stamp(now), stamp(now), conversationKey, workspaceID, DeletionStateDeleted); err != nil {
		return "", err
	}
	if err := s.cancelPendingApprovalsTx(ctx, tx, workspaceID, conversationKey, 0, code, actorID, authMethod, now); err != nil {
		return "", err
	}
	approvalIDs := make([]int64, 0)
	approvalRows, err := tx.QueryContext(ctx, s.bind(`
		SELECT id FROM ai_approvals
		WHERE workspace_id = ? AND conversation_id = ? AND status = ? AND dispatch_state IN (?, ?)
		ORDER BY id
	`), workspaceID, conversationKey, ApprovalStatusApproved, DispatchStateNone, DispatchStatePrepared)
	if err != nil {
		return "", err
	}
	for approvalRows.Next() {
		var key int64
		if err := approvalRows.Scan(&key); err != nil {
			approvalRows.Close()
			return "", err
		}
		approvalIDs = append(approvalIDs, key)
	}
	if err := approvalRows.Close(); err != nil {
		return "", err
	}
	if err := approvalRows.Err(); err != nil {
		return "", err
	}
	for _, key := range approvalIDs {
		row, err := s.loadApprovalRowTx(ctx, tx, workspaceID, conversationKey, key)
		if err != nil {
			if errors.Is(err, ErrApprovalNotFound) {
				continue
			}
			return "", err
		}
		if err := s.cancelApprovalRowTx(ctx, tx, row, row.Status, code, actorID, authMethod, now); err != nil {
			return "", err
		}
	}
	if _, err := s.exec(ctx, tx, `
		UPDATE ai_action_approvals SET state = ?, cancel_reason = ?, decided_at = COALESCE(decided_at, ?)
		WHERE workspace_id = ? AND conversation_id = ? AND state = ?
	`, ApprovalStateCanceled, code, stamp(now), workspaceID, conversationKey, ApprovalStatePending); err != nil {
		return "", err
	}
	lastActive := ""
	for _, run := range runs {
		if run.Status == RunStatusAwaitingApproval {
			if lastActive == "" {
				lastActive = RunIDString(run.ID)
			}
			continue
		}
		result, err := s.exec(ctx, tx, `
			UPDATE ai_runs SET status = ?, error_code = ?, provider_state = '', provider_state_key_version = 0, finished_at = ?, updated_at = ?
			WHERE id = ? AND workspace_id = ? AND status = ?
		`, RunStatusStopped, code, stamp(now), stamp(now), run.ID, workspaceID, run.Status)
		if err != nil {
			return "", err
		}
		if changed, _ := result.RowsAffected(); changed != 1 {
			continue
		}
		lastActive = RunIDString(run.ID)
		if _, err := s.exec(ctx, tx, `UPDATE ai_messages SET status = ?, updated_at = ? WHERE id = ? AND status = ?`,
			"stopped", stamp(now), run.AssistantMessageID, "generating"); err != nil {
			return "", err
		}
		if err := s.revokeDelegationsTx(ctx, tx, run.ID, now); err != nil {
			return "", err
		}
		if err := s.resolvePendingToolsTx(ctx, tx, workspaceID, conversationKey, run.ID, code, "The conversation was deleted before this tool reported a result.", now); err != nil {
			return "", err
		}
		if err := s.settings.MarkRunBudgetUnknownTx(ctx, tx, workspaceID, run.ID, code, identity.Principal{UserID: actorID, AuthMethod: authMethod}, identity.AuditContext{}, now); err != nil {
			return "", err
		}
		if err := s.insertEventTx(ctx, tx, workspaceID, conversationKey, run.ID, "run.status", map[string]any{
			"status": RunStatusStopped, "reason": code, "undo": false,
		}, now); err != nil {
			return "", err
		}
		if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
			EventType: "assistant.run.stopped", ActorUserID: actorID, AuthMethod: authMethod,
			WorkspaceID: workspaceID, TargetType: "ai_run", TargetKey: run.ID,
			Action: "assistant.run.stop", Outcome: "success",
			Metadata:  auditMetadata(map[string]any{"conversationId": conversationKey, "runId": run.ID, "reason": code}),
			CreatedAt: now,
		}); err != nil {
			return "", err
		}
	}
	capturedIDs := make([]int64, 0, len(runs))
	for _, run := range runs {
		capturedIDs = append(capturedIDs, run.ID)
	}
	for _, runID := range capturedIDs {
		if _, err := s.exec(ctx, tx, `
			UPDATE ai_runs SET cancel_required = 1 WHERE id = ? AND workspace_id = ? AND cancel_confirmed_at IS NULL
		`, runID, workspaceID); err != nil {
			return "", err
		}
	}
	if _, err := s.exec(ctx, tx, `
		UPDATE ai_runs SET cancel_required = 1
		WHERE workspace_id = ? AND conversation_id = ? AND cancel_confirmed_at IS NULL AND status = ?
	`, workspaceID, conversationKey, RunStatusStopped); err != nil {
		return "", err
	}
	pendingRunRows, err := tx.QueryContext(ctx, s.bind(`
		SELECT DISTINCT r.id FROM ai_runs r
		JOIN ai_tool_calls t ON t.run_id = r.id AND t.workspace_id = r.workspace_id
		WHERE r.workspace_id = ? AND r.conversation_id = ? AND t.status = ?
	`), workspaceID, conversationKey, ToolStatusPending)
	if err != nil {
		return "", err
	}
	pendingRunIDs := make([]int64, 0)
	for pendingRunRows.Next() {
		var runID int64
		if err := pendingRunRows.Scan(&runID); err != nil {
			pendingRunRows.Close()
			return "", err
		}
		pendingRunIDs = append(pendingRunIDs, runID)
	}
	if err := pendingRunRows.Close(); err != nil {
		return "", err
	}
	if err := pendingRunRows.Err(); err != nil {
		return "", err
	}
	for _, runID := range pendingRunIDs {
		if err := s.resolvePendingToolsTx(ctx, tx, workspaceID, conversationKey, runID, code, "The conversation was deleted before this tool reported a result.", now); err != nil {
			return "", err
		}
	}
	return lastActive, nil
}

func (s *Service) deletionBlockedTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, conversationKey int64) (bool, error) {
	var count int
	// Future DCS-489 budget reservations must also keep this check closed until
	// their billable outcome is known; unknown state values fail closed here.
	if err := s.queryRow(ctx, tx, `
		SELECT COUNT(*) FROM ai_runs
		WHERE workspace_id = ? AND conversation_id = ? AND (
			status IN (?, ?, ?, ?) OR status = ? OR outcome_state <> ?
			OR budget_state NOT IN (?, ?) OR reserved_budget_cents <> 0
			OR (cancel_required = 1 AND cancel_confirmed_at IS NULL)
		)
	`, workspaceID, conversationKey, RunStatusConnecting, RunStatusGenerating, RunStatusReconnecting, RunStatusAwaitingApproval,
		RunStatusOutcomeUnknown, OutcomeKnown, BudgetNone, BudgetClosed).Scan(&count); err != nil {
		return false, err
	}
	if count > 0 {
		return true, nil
	}
	// Unknown or still-awaiting tool outcomes mean an external effect may or may
	// not have happened; keep deletion pending until reconciled.
	if err := s.queryRow(ctx, tx, `
		SELECT COUNT(*) FROM ai_tool_calls
		WHERE workspace_id = ? AND conversation_id = ? AND status IN (?, ?, ?)
	`, workspaceID, conversationKey, ToolStatusPending, ToolStatusUnknown, ToolStatusAwaitingApproval).Scan(&count); err != nil {
		return false, err
	}
	if count > 0 {
		return true, nil
	}
	if err := s.queryRow(ctx, tx, `
		SELECT COUNT(*) FROM ai_approvals
		WHERE workspace_id = ? AND conversation_id = ? AND (
			status IN (?, ?, ?) OR outcome_state <> ? OR (status = ? AND dispatch_state = ?)
		)
	`, workspaceID, conversationKey, ApprovalStatusPending, ApprovalStatusApproved, ApprovalStatusDispatching, OutcomeKnown,
		ApprovalStatusApproved, DispatchStateExecuting).Scan(&count); err != nil {
		return false, err
	}
	if count > 0 {
		return true, nil
	}
	if err := s.queryRow(ctx, tx, `
		SELECT COUNT(*) FROM ai_operations o
		JOIN ai_runs r ON r.id = o.run_id AND r.workspace_id = o.workspace_id
		WHERE o.workspace_id = ? AND r.conversation_id = ? AND o.state = ?
	`, workspaceID, conversationKey, OperationStateUnknown).Scan(&count); err != nil {
		return false, err
	}
	if count > 0 {
		return true, nil
	}
	if err := s.queryRow(ctx, tx, `
		SELECT COUNT(*) FROM ai_action_approvals
		WHERE workspace_id = ? AND conversation_id = ? AND state = ?
	`, workspaceID, conversationKey, ApprovalStatePending).Scan(&count); err != nil {
		return false, err
	}
	return count > 0, nil
}

func (s *Service) finalizeConversationDeletionTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, conversationKey int64, now time.Time) error {
	statements := []string{
		`DELETE FROM ai_operations WHERE workspace_id = ? AND run_id IN (SELECT id FROM ai_runs WHERE workspace_id = ? AND conversation_id = ?)`,
		`DELETE FROM ai_approvals WHERE workspace_id = ? AND conversation_id = ?`,
		`DELETE FROM ai_action_approvals WHERE workspace_id = ? AND conversation_id = ?`,
		`DELETE FROM ai_tool_calls WHERE workspace_id = ? AND conversation_id = ?`,
		`DELETE FROM ai_run_events WHERE workspace_id = ? AND conversation_id = ?`,
		`DELETE FROM ai_run_delegations WHERE workspace_id = ? AND conversation_id = ?`,
		`DELETE FROM ai_runs WHERE workspace_id = ? AND conversation_id = ?`,
		`DELETE FROM ai_messages WHERE workspace_id = ? AND conversation_id = ?`,
	}
	for index, statement := range statements {
		var err error
		if index == 0 {
			_, err = s.exec(ctx, tx, statement, workspaceID, workspaceID, conversationKey)
		} else {
			_, err = s.exec(ctx, tx, statement, workspaceID, conversationKey)
		}
		if err != nil {
			return err
		}
	}
	if _, err := s.exec(ctx, tx, `
		UPDATE ai_conversations SET title = '', model = '', reasoning_level = '', deletion_state = ?, deleted_at = ?, updated_at = ?
		WHERE id = ? AND workspace_id = ?
	`, DeletionStateDeleted, stamp(now), stamp(now), conversationKey, workspaceID); err != nil {
		return err
	}
	_, err := s.exec(ctx, tx, `
		UPDATE ai_conversation_tombstones SET state = ?, completed_at = COALESCE(completed_at, ?), updated_at = ?
		WHERE workspace_id = ? AND conversation_id = ?
	`, TombstoneStateDeleted, stamp(now), stamp(now), workspaceID, conversationKey)
	return err
}

func (s *Service) recordConversationDeletionAuditTx(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspaceID identity.WorkspaceID, conversationKey int64, outcome string, audit identity.AuditContext, now time.Time) error {
	return s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
		EventType: "assistant.conversation.deleted", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod,
		WorkspaceID: workspaceID, TargetType: "ai_conversation", TargetKey: conversationKey,
		Action: "assistant.conversation.delete", Outcome: outcome, RequestID: audit.RequestID, SourceAddress: audit.SourceAddress,
		Metadata:  auditMetadata(map[string]any{"conversationId": conversationKey}),
		CreatedAt: now,
	})
}

func (s *Service) confirmDeletionCancels(ctx context.Context, workspaceID identity.WorkspaceID, conversationKey int64, now time.Time) (bool, error) {
	if s.dispatcher == nil {
		var pending int
		if err := s.queryRow(ctx, s.db, `
			SELECT COUNT(*) FROM ai_runs
			WHERE workspace_id = ? AND conversation_id = ? AND cancel_required = 1 AND cancel_confirmed_at IS NULL
		`, workspaceID, conversationKey).Scan(&pending); err != nil {
			return false, err
		}
		return pending == 0, nil
	}
	rows, err := s.db.QueryContext(ctx, s.bind(`
		SELECT id FROM ai_runs
		WHERE workspace_id = ? AND conversation_id = ? AND cancel_required = 1 AND cancel_confirmed_at IS NULL
		ORDER BY id
	`), workspaceID, conversationKey)
	if err != nil {
		return false, err
	}
	runIDs := make([]int64, 0)
	for rows.Next() {
		var runID int64
		if err := rows.Scan(&runID); err != nil {
			rows.Close()
			return false, err
		}
		runIDs = append(runIDs, runID)
	}
	if err := rows.Close(); err != nil {
		return false, err
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	allConfirmed := true
	for _, runID := range runIDs {
		cancelErr := s.requestCancel(ctx, workspaceID, runID)
		if cancelErr == nil {
			if _, err := s.exec(ctx, s.db, `
				UPDATE ai_runs SET cancel_requested_at = COALESCE(cancel_requested_at, ?), cancel_confirmed_at = ?, updated_at = ?
				WHERE id = ? AND workspace_id = ? AND cancel_confirmed_at IS NULL
			`, stamp(now), stamp(now), stamp(now), runID, workspaceID); err != nil {
				return false, err
			}
		} else {
			allConfirmed = false
			if _, err := s.exec(ctx, s.db, `
				UPDATE ai_runs SET cancel_requested_at = COALESCE(cancel_requested_at, ?), updated_at = ?
				WHERE id = ? AND workspace_id = ?
			`, stamp(now), stamp(now), runID, workspaceID); err != nil {
				return false, err
			}
		}
	}
	return allConfirmed, nil
}

func (s *Service) finishPendingDeletion(
	ctx context.Context,
	workspaceID identity.WorkspaceID,
	conversationKey int64,
	expectedAuthor identity.UserID,
	actorID identity.UserID,
	authMethod string,
	audit identity.AuditContext,
	principal *identity.Principal,
	now time.Time,
	activeRunID string,
) (ConversationDeletion, error) {
	result := ConversationDeletion{ID: ConversationIDString(conversationKey), ActiveRunID: activeRunID}
	if _, err := s.confirmDeletionCancels(ctx, workspaceID, conversationKey, now); err != nil {
		return ConversationDeletion{}, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ConversationDeletion{}, err
	}
	defer tx.Rollback()
	if principal != nil {
		if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, *principal, workspaceID, identity.WorkspaceRead); err != nil {
			return ConversationDeletion{}, err
		}
	}
	var state string
	var author identity.UserID
	err = s.queryRow(ctx, tx, `
		SELECT deletion_state, author_user_id FROM ai_conversations WHERE id = ? AND workspace_id = ?
	`, conversationKey, workspaceID).Scan(&state, &author)
	if errors.Is(err, sql.ErrNoRows) {
		return ConversationDeletion{}, ErrConversationNotFound
	}
	if err != nil {
		return ConversationDeletion{}, err
	}
	if expectedAuthor != 0 && author != expectedAuthor {
		return ConversationDeletion{}, ErrConversationNotFound
	}
	if state == DeletionStateDeleted {
		if err := s.ensureDeletedTombstoneTx(ctx, tx, workspaceID, conversationKey, now); err != nil {
			return ConversationDeletion{}, err
		}
		if err := tx.Commit(); err != nil {
			return ConversationDeletion{}, err
		}
		result.DeletionState = DeletionStateDeleted
		return result, nil
	}
	blocked, err := s.deletionBlockedTx(ctx, tx, workspaceID, conversationKey)
	if err != nil {
		return ConversationDeletion{}, err
	}
	if blocked {
		if err := tx.Commit(); err != nil {
			return ConversationDeletion{}, err
		}
		result.DeletionState = DeletionStatePending
		result.ReconciliationRequired = true
		return result, nil
	}
	if err := s.finalizeConversationDeletionTx(ctx, tx, workspaceID, conversationKey, now); err != nil {
		return ConversationDeletion{}, err
	}
	actor := identity.Principal{UserID: actorID, AuthMethod: authMethod}
	if err := s.recordConversationDeletionAuditTx(ctx, tx, actor, workspaceID, conversationKey, "success", audit, now); err != nil {
		return ConversationDeletion{}, err
	}
	if err := tx.Commit(); err != nil {
		return ConversationDeletion{}, err
	}
	result.DeletionState = DeletionStateDeleted
	return result, nil
}

func (s *Service) resumePendingConversationDeletion(
	ctx context.Context,
	workspaceID identity.WorkspaceID,
	conversationKey int64,
	authorID identity.UserID,
	actorID identity.UserID,
	authMethod string,
	audit identity.AuditContext,
	principal *identity.Principal,
	now time.Time,
	activeRunID string,
) (ConversationDeletion, error) {
	return s.finishPendingDeletion(ctx, workspaceID, conversationKey, authorID, actorID, authMethod, audit, principal, now, activeRunID)
}

// membershipRemovedTx runs in the identity membership-removal transaction. It
// cancels approvals and requests deletion of the departing member's private
// conversations; content is removed only when no active/unknown work blocks it.
func (s *Service) membershipRemovedTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, userID identity.UserID, now time.Time) error {
	if err := s.cancelPendingForUserTx(ctx, tx, workspaceID, userID, now); err != nil {
		return err
	}
	return s.markConversationsForDeletionTx(ctx, tx, workspaceID, userID, DeletionReasonMembership, 0, "system", identity.AuditContext{}, now)
}

func (s *Service) workspaceDeletedTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, now time.Time) error {
	return s.markConversationsForDeletionTx(ctx, tx, workspaceID, 0, DeletionReasonWorkspace, 0, "system", identity.AuditContext{}, now)
}

func (s *Service) workspaceCleanupCheckTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, now time.Time) error {
	if err := s.workspaceDeletedTx(ctx, tx, workspaceID, now); err != nil {
		return err
	}
	var pending, remaining int
	if err := s.queryRow(ctx, tx, `
		SELECT
			(SELECT COUNT(*) FROM ai_conversation_tombstones WHERE workspace_id = ? AND state <> ?) +
			(SELECT COUNT(*) FROM ai_conversations WHERE workspace_id = ? AND deletion_state <> ?)
	`, workspaceID, TombstoneStateDeleted, workspaceID, DeletionStateDeleted).Scan(&pending); err != nil {
		return err
	}
	if pending != 0 {
		return identity.ErrWorkspaceCleanupPending
	}
	if err := s.queryRow(ctx, tx, `
		SELECT
			(SELECT COUNT(*) FROM ai_messages WHERE workspace_id = ?) +
			(SELECT COUNT(*) FROM ai_runs WHERE workspace_id = ?) +
			(SELECT COUNT(*) FROM ai_tool_calls WHERE workspace_id = ?) +
			(SELECT COUNT(*) FROM ai_run_events WHERE workspace_id = ?) +
			(SELECT COUNT(*) FROM ai_run_delegations WHERE workspace_id = ?) +
			(SELECT COUNT(*) FROM ai_operations WHERE workspace_id = ?) +
			(SELECT COUNT(*) FROM ai_approvals WHERE workspace_id = ?) +
			(SELECT COUNT(*) FROM ai_action_approvals WHERE workspace_id = ?)
	`, workspaceID, workspaceID, workspaceID, workspaceID, workspaceID, workspaceID, workspaceID, workspaceID).Scan(&remaining); err != nil {
		return err
	}
	if remaining != 0 {
		return identity.ErrWorkspaceCleanupPending
	}
	return nil
}

func (s *Service) markConversationsForDeletionTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, authorID identity.UserID, reason string, actorID identity.UserID, authMethod string, audit identity.AuditContext, now time.Time) error {
	query := `SELECT id, author_user_id, deletion_state FROM ai_conversations WHERE workspace_id = ? AND deletion_state <> ?`
	args := []any{workspaceID, DeletionStateDeleted}
	if authorID != 0 {
		query += ` AND author_user_id = ?`
		args = append(args, authorID)
	}
	query += ` ORDER BY id`
	rows, err := tx.QueryContext(ctx, s.bind(query), args...)
	if err != nil {
		return err
	}
	type conversationRef struct {
		id     int64
		author identity.UserID
		state  string
	}
	refs := make([]conversationRef, 0)
	for rows.Next() {
		var ref conversationRef
		if err := rows.Scan(&ref.id, &ref.author, &ref.state); err != nil {
			rows.Close()
			return err
		}
		refs = append(refs, ref)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, ref := range refs {
		tomb, err := s.ensureTombstoneTx(ctx, tx, workspaceID, ref.id, reason, now)
		if err != nil {
			return err
		}
		if _, err := s.exec(ctx, tx, `
			UPDATE ai_conversations SET deletion_state = ?, deletion_requested_at = COALESCE(deletion_requested_at, ?), updated_at = ?
			WHERE id = ? AND workspace_id = ? AND deletion_state = ?
		`, DeletionStatePending, stamp(now), stamp(now), ref.id, workspaceID, DeletionStateActive); err != nil {
			return err
		}
		wasActive := ref.state == DeletionStateActive
		if _, err := s.applyDeletionTx(ctx, tx, workspaceID, ref.id, tomb.Reason, actorID, authMethod, now); err != nil {
			return err
		}
		blocked, err := s.deletionBlockedTx(ctx, tx, workspaceID, ref.id)
		if err != nil {
			return err
		}
		actor := identity.Principal{UserID: actorID, AuthMethod: authMethod}
		if !blocked {
			if err := s.finalizeConversationDeletionTx(ctx, tx, workspaceID, ref.id, now); err != nil {
				return err
			}
			if err := s.recordConversationDeletionAuditTx(ctx, tx, actor, workspaceID, ref.id, "success", audit, now); err != nil {
				return err
			}
			continue
		}
		if wasActive {
			if err := s.recordConversationDeletionAuditTx(ctx, tx, actor, workspaceID, ref.id, "pending", audit, now); err != nil {
				return err
			}
		}
	}
	return nil
}

// membershipRemovedEffect runs after a membership removal commits.
func (s *Service) membershipRemovedEffect(ctx context.Context, workspaceID identity.WorkspaceID, _ identity.UserID) {
	s.reconcileWorkspaceAfterCommit(ctx, workspaceID)
}

// reconcileWorkspaceAfterCommit performs cancellation requests and finalization
// after a membership or workspace lifecycle transaction commits. Failures stay
// deletion pending for the background reconciliation loop.
func (s *Service) reconcileWorkspaceAfterCommit(ctx context.Context, workspaceID identity.WorkspaceID) {
	workCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	_, _ = s.reconcilePendingDeletions(workCtx, workspaceID, s.now().UTC(), false)
}

func (s *Service) reconcilePendingDeletions(ctx context.Context, onlyWorkspace identity.WorkspaceID, now time.Time, countPending bool) (RetentionResult, error) {
	result := RetentionResult{}
	var cursor int64
	for {
		query := `SELECT id, workspace_id, conversation_id FROM ai_conversation_tombstones WHERE state = ? AND id > ?`
		args := []any{TombstoneStatePending, cursor}
		if onlyWorkspace != 0 {
			query += ` AND workspace_id = ?`
			args = append(args, onlyWorkspace)
		}
		query += ` ORDER BY id LIMIT 100`
		rows, err := s.db.QueryContext(ctx, s.bind(query), args...)
		if err != nil {
			return result, err
		}
		type pendingRef struct {
			id           int64
			workspace    identity.WorkspaceID
			conversation int64
		}
		refs := make([]pendingRef, 0)
		for rows.Next() {
			var ref pendingRef
			if err := rows.Scan(&ref.id, &ref.workspace, &ref.conversation); err != nil {
				rows.Close()
				return result, err
			}
			refs = append(refs, ref)
		}
		if err := rows.Close(); err != nil {
			return result, err
		}
		if err := rows.Err(); err != nil {
			return result, err
		}
		if len(refs) == 0 {
			break
		}
		for _, ref := range refs {
			cursor = ref.id
			deleted, err := s.reconcilePendingTombstone(ctx, ref.workspace, ref.conversation, now)
			if err != nil {
				return result, err
			}
			result.Reconciled++
			if deleted {
				result.Deleted++
			} else {
				result.Pending++
			}
		}
		if len(refs) < 100 {
			break
		}
	}
	if countPending {
		var remaining int
		if err := s.queryRow(ctx, s.db, `SELECT COUNT(*) FROM ai_conversation_tombstones WHERE state = ?`, TombstoneStatePending).Scan(&remaining); err != nil {
			return result, err
		}
		result.Pending = remaining
	}
	return result, nil
}

func (s *Service) reconcilePendingTombstone(ctx context.Context, workspaceID identity.WorkspaceID, conversationKey int64, now time.Time) (bool, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	tomb, found, err := s.loadTombstoneTx(ctx, tx, workspaceID, conversationKey)
	if err != nil {
		return false, err
	}
	if !found || tomb.State == TombstoneStateDeleted {
		return true, tx.Commit()
	}
	var state string
	var author identity.UserID
	err = s.queryRow(ctx, tx, `
		SELECT deletion_state, author_user_id FROM ai_conversations WHERE id = ? AND workspace_id = ?
	`, conversationKey, workspaceID).Scan(&state, &author)
	if errors.Is(err, sql.ErrNoRows) {
		if _, err := s.exec(ctx, tx, `
			UPDATE ai_conversation_tombstones SET state = ?, completed_at = COALESCE(completed_at, ?), updated_at = ?
			WHERE workspace_id = ? AND conversation_id = ? AND state = ?
		`, TombstoneStateDeleted, stamp(now), stamp(now), workspaceID, conversationKey, TombstoneStatePending); err != nil {
			return false, err
		}
		if err := tx.Commit(); err != nil {
			return false, err
		}
		return true, nil
	}
	if err != nil {
		return false, err
	}
	if state != DeletionStateDeleted {
		if _, err := s.exec(ctx, tx, `
			UPDATE ai_conversations SET deletion_state = ?, deletion_requested_at = COALESCE(deletion_requested_at, ?), updated_at = ?
			WHERE id = ? AND workspace_id = ?
		`, DeletionStatePending, tomb.RequestedAt, stamp(now), conversationKey, workspaceID); err != nil {
			return false, err
		}
		if _, err := s.applyDeletionTx(ctx, tx, workspaceID, conversationKey, tomb.Reason, 0, "system", now); err != nil {
			return false, err
		}
	}
	if state == DeletionStateDeleted {
		if err := s.finalizeConversationDeletionTx(ctx, tx, workspaceID, conversationKey, now); err != nil {
			return false, err
		}
		if err := tx.Commit(); err != nil {
			return false, err
		}
		return true, nil
	}
	blocked, err := s.deletionBlockedTx(ctx, tx, workspaceID, conversationKey)
	if err != nil {
		return false, err
	}
	if !blocked {
		if err := s.finalizeConversationDeletionTx(ctx, tx, workspaceID, conversationKey, now); err != nil {
			return false, err
		}
		if err := s.recordConversationDeletionAuditTx(ctx, tx, identity.Principal{AuthMethod: "system"}, workspaceID, conversationKey, "success", identity.AuditContext{}, now); err != nil {
			return false, err
		}
		if err := tx.Commit(); err != nil {
			return false, err
		}
		return true, nil
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	result, err := s.finishPendingDeletion(ctx, workspaceID, conversationKey, author, 0, "system", identity.AuditContext{}, nil, s.now().UTC(), "")
	if err != nil {
		return false, err
	}
	return result.DeletionState == DeletionStateDeleted, nil
}

// ReconcileRetention enforces the fixed 90-day inactivity expiry, cancels and
// reconciles pending deletions, and reports remaining deletion-pending work.
func (s *Service) ReconcileRetention(ctx context.Context) (RetentionResult, error) {
	now := s.now().UTC()
	cutoff := now.Add(-ConversationInactivityRetention)
	result := RetentionResult{}
	var lastID int64
	for {
		// Query with a one-second margin, then compare parsed instants below, so
		// RFC3339Nano fractional-second text ordering cannot misfire at the edge.
		rows, err := s.db.QueryContext(ctx, s.bind(`
			SELECT id, workspace_id, author_user_id FROM ai_conversations
			WHERE deletion_state = ? AND last_activity_at <= ? AND id > ?
			ORDER BY id LIMIT 100
		`), DeletionStateActive, stamp(cutoff.Add(time.Second)), lastID)
		if err != nil {
			return result, err
		}
		type expiredRef struct {
			id        int64
			workspace identity.WorkspaceID
			author    identity.UserID
		}
		refs := make([]expiredRef, 0)
		for rows.Next() {
			var ref expiredRef
			if err := rows.Scan(&ref.id, &ref.workspace, &ref.author); err != nil {
				rows.Close()
				return result, err
			}
			refs = append(refs, ref)
		}
		if err := rows.Close(); err != nil {
			return result, err
		}
		if err := rows.Err(); err != nil {
			return result, err
		}
		if len(refs) == 0 {
			break
		}
		for _, ref := range refs {
			lastID = ref.id
			expired, deleted, err := s.expireConversation(ctx, ref.workspace, ref.id, ref.author, cutoff, now)
			if err != nil {
				return result, err
			}
			if expired {
				result.Expired++
			}
			if deleted {
				result.Deleted++
			}
		}
		if len(refs) < 100 {
			break
		}
	}
	pending, err := s.reconcilePendingDeletions(ctx, 0, now, true)
	if err != nil {
		return result, err
	}
	result.Reconciled += pending.Reconciled
	result.Deleted += pending.Deleted
	result.Pending = pending.Pending
	return result, nil
}

func (s *Service) expireConversation(ctx context.Context, workspaceID identity.WorkspaceID, conversationKey int64, authorID identity.UserID, cutoff, now time.Time) (bool, bool, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return false, false, err
	}
	defer tx.Rollback()
	var state, lastActivity string
	err = s.queryRow(ctx, tx, `
		SELECT deletion_state, last_activity_at FROM ai_conversations
		WHERE id = ? AND workspace_id = ? AND author_user_id = ?
	`, conversationKey, workspaceID, authorID).Scan(&state, &lastActivity)
	if errors.Is(err, sql.ErrNoRows) || err == nil && (state != DeletionStateActive || parseStamp(lastActivity).After(cutoff)) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	if _, err := s.ensureTombstoneTx(ctx, tx, workspaceID, conversationKey, DeletionReasonInactivity, now); err != nil {
		return false, false, err
	}
	if _, err := s.exec(ctx, tx, `
		UPDATE ai_conversations SET deletion_state = ?, deletion_requested_at = COALESCE(deletion_requested_at, ?), updated_at = ?
		WHERE id = ? AND workspace_id = ? AND deletion_state = ?
	`, DeletionStatePending, stamp(now), stamp(now), conversationKey, workspaceID, DeletionStateActive); err != nil {
		return false, false, err
	}
	if _, err := s.applyDeletionTx(ctx, tx, workspaceID, conversationKey, DeletionReasonInactivity, 0, "system", now); err != nil {
		return false, false, err
	}
	blocked, err := s.deletionBlockedTx(ctx, tx, workspaceID, conversationKey)
	if err != nil {
		return false, false, err
	}
	actor := identity.Principal{AuthMethod: "system"}
	if !blocked {
		if err := s.finalizeConversationDeletionTx(ctx, tx, workspaceID, conversationKey, now); err != nil {
			return false, false, err
		}
		if err := s.recordConversationDeletionAuditTx(ctx, tx, actor, workspaceID, conversationKey, "success", identity.AuditContext{}, now); err != nil {
			return false, false, err
		}
		if err := tx.Commit(); err != nil {
			return false, false, err
		}
		return true, true, nil
	}
	if err := s.recordConversationDeletionAuditTx(ctx, tx, actor, workspaceID, conversationKey, "pending", identity.AuditContext{}, now); err != nil {
		return false, false, err
	}
	if err := tx.Commit(); err != nil {
		return false, false, err
	}
	return true, false, nil
}
