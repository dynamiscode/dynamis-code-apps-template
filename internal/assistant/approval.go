package assistant

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/id"
	"example.com/dynamis-code/apps-template/internal/workspaceai"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

const maxApprovalArgumentsBytes = 4096

type exceptionUse struct {
	Used           bool
	CatalogVersion string
	GrantVersion   string
}

type approvalRow struct {
	ID                      int64
	WorkspaceID             identity.WorkspaceID
	ConversationID          int64
	RunID                   int64
	AuthorUserID            identity.UserID
	ToolCallID              int64
	CallID                  string
	Operation               string
	ToolName                string
	Title                   string
	Arguments               string
	ArgsHash                string
	TargetType              string
	TargetKey               int64
	TargetSummary           string
	Consequences            string
	PreconditionHash        string
	PreconditionSummary     string
	Status                  string
	Decision                string
	Mode                    string
	RiskClass               string
	RiskCategory            string
	ExceptionUsed           int
	ExceptionCatalogVersion string
	ExceptionGrantVersion   string
	OperationID             string
	DecisionSessionID       string
	DecidedByUserID         sql.NullInt64
	DecidedAt               sql.NullString
	DispatchState           string
	Outcome                 string
	OutcomeState            string
	ErrorCode               string
	CreatedAt               string
	UpdatedAt               string
	FinishedAt              sql.NullString
}

func loadApprovalRow(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, bind func(string) string, workspaceID identity.WorkspaceID, conversationID, approvalKey int64) (approvalRow, error) {
	var row approvalRow
	err := q.QueryRowContext(ctx, bind(`
		SELECT id, workspace_id, conversation_id, run_id, author_user_id, tool_call_id, call_id,
			operation, tool_name, title, arguments, args_hash, target_type, target_key, target_summary,
			consequences, precondition_hash, precondition_summary, status, decision, operation_id,
			decision_session_id, decided_by_user_id, decided_at, dispatch_state, outcome, outcome_state,
			error_code, created_at, updated_at, finished_at, mode, risk_class, risk_category,
			exception_used, exception_catalog_version, exception_grant_version
		FROM ai_approvals WHERE id = ? AND workspace_id = ? AND conversation_id = ?
	`), approvalKey, workspaceID, conversationID).Scan(
		&row.ID, &row.WorkspaceID, &row.ConversationID, &row.RunID, &row.AuthorUserID, &row.ToolCallID, &row.CallID,
		&row.Operation, &row.ToolName, &row.Title, &row.Arguments, &row.ArgsHash, &row.TargetType, &row.TargetKey, &row.TargetSummary,
		&row.Consequences, &row.PreconditionHash, &row.PreconditionSummary, &row.Status, &row.Decision, &row.OperationID,
		&row.DecisionSessionID, &row.DecidedByUserID, &row.DecidedAt, &row.DispatchState, &row.Outcome, &row.OutcomeState,
		&row.ErrorCode, &row.CreatedAt, &row.UpdatedAt, &row.FinishedAt, &row.Mode, &row.RiskClass, &row.RiskCategory,
		&row.ExceptionUsed, &row.ExceptionCatalogVersion, &row.ExceptionGrantVersion,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return approvalRow{}, ErrApprovalNotFound
	}
	return row, err
}

func (s *Service) loadApprovalRowTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, conversationID, approvalKey int64) (approvalRow, error) {
	return loadApprovalRow(ctx, tx, s.bind, workspaceID, conversationID, approvalKey)
}

func (s *Service) loadApprovalRow(ctx context.Context, workspaceID identity.WorkspaceID, conversationID, approvalKey int64) (approvalRow, error) {
	return loadApprovalRow(ctx, s.db, s.bind, workspaceID, conversationID, approvalKey)
}

func approvalFromRow(row approvalRow) Approval {
	arguments := json.RawMessage(row.Arguments)
	if len(arguments) == 0 || !json.Valid(arguments) {
		arguments = json.RawMessage(`{}`)
	}
	view := Approval{
		ID: ApprovalIDString(row.ID), Operation: row.Operation, ToolName: row.ToolName,
		Title: row.Title, Mode: row.Mode, RiskClass: row.RiskClass, RiskCategory: row.RiskCategory,
		ExceptionUsed: row.ExceptionUsed != 0, ExceptionCatalogVersion: row.ExceptionCatalogVersion,
		Arguments: arguments, TargetType: row.TargetType, TargetKey: row.TargetKey,
		TargetSummary: row.TargetSummary, Consequences: row.Consequences,
		PreconditionSummary: row.PreconditionSummary, Status: row.Status, Decision: row.Decision,
		Outcome: row.Outcome, OutcomeState: row.OutcomeState, ErrorCode: row.ErrorCode,
		OperationID: row.OperationID, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
	if view.Mode == "" {
		view.Mode = ModeRequireApproval
	}
	if view.RiskClass == "" {
		view.RiskClass = workspacetools.ActionClassUnclassified
	}
	if view.Title == "" {
		view.Title = row.ToolName
	}
	if row.DecidedAt.Valid {
		value := row.DecidedAt.String
		view.DecidedAt = &value
	}
	if row.FinishedAt.Valid {
		value := row.FinishedAt.String
		view.FinishedAt = &value
	}
	// A crash after the dispatch CAS but before the outcome transaction leaves
	// the row dispatching. It must be shown as unknown and never retried.
	if row.Status == ApprovalStatusDispatching {
		view.Status = ApprovalStatusUnknown
		view.OutcomeState = OutcomeUnknown
		if view.ErrorCode == "" {
			view.ErrorCode = "tool_outcome_unknown"
		}
	}
	return view
}

type approvalRowsQueryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func (s *Service) loadApprovals(ctx context.Context, queryer approvalRowsQueryer, workspaceID identity.WorkspaceID, conversationID int64) ([]Approval, error) {
	rows, err := queryer.QueryContext(ctx, s.bind(`
		SELECT id, workspace_id, conversation_id, run_id, author_user_id, tool_call_id, call_id,
			operation, tool_name, title, arguments, args_hash, target_type, target_key, target_summary,
			consequences, precondition_hash, precondition_summary, status, decision, operation_id,
			decision_session_id, decided_by_user_id, decided_at, dispatch_state, outcome, outcome_state,
			error_code, created_at, updated_at, finished_at, mode, risk_class, risk_category,
			exception_used, exception_catalog_version, exception_grant_version
		FROM ai_approvals WHERE workspace_id = ? AND conversation_id = ? ORDER BY id
	`), workspaceID, conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	approvals := make([]Approval, 0)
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
			return nil, err
		}
		approvals = append(approvals, approvalFromRow(row))
	}
	return approvals, rows.Err()
}

func approvalEventPayload(row approvalRow, status, reason string) map[string]any {
	payload := map[string]any{
		"approvalId": ApprovalIDString(row.ID), "callId": row.CallID,
		"operation": row.Operation, "toolName": row.ToolName,
		"status": status, "targetSummary": row.TargetSummary,
		"mode": row.Mode, "riskClass": row.RiskClass, "riskCategory": row.RiskCategory,
	}
	if reason != "" {
		payload["errorCode"] = reason
	}
	if row.ExceptionUsed != 0 {
		payload["exceptionUsed"] = true
		payload["exceptionCatalogVersion"] = row.ExceptionCatalogVersion
	}
	return payload
}

func approvalAuditMetadata(row approvalRow, extra map[string]any) string {
	metadata := map[string]any{
		"conversationId": row.ConversationID, "runId": row.RunID, "approvalId": row.ID,
		"callId": row.CallID, "operation": row.Operation, "toolName": row.ToolName,
		"targetType": row.TargetType, "targetKey": row.TargetKey, "targetSummary": row.TargetSummary,
		"operationId": row.OperationID, "mode": row.Mode, "riskClass": row.RiskClass, "riskCategory": row.RiskCategory,
		"exceptionUsed": row.ExceptionUsed != 0,
	}
	if row.ExceptionUsed != 0 {
		metadata["exceptionCatalogVersion"] = row.ExceptionCatalogVersion
		metadata["exceptionGrantVersion"] = row.ExceptionGrantVersion
	}
	for key, value := range extra {
		metadata[key] = value
	}
	return auditMetadata(metadata)
}

func (s *Service) insertApprovalTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, conversationID, runID int64, authorUserID identity.UserID, toolCallID int64, callID string, tool workspacetools.Tool, arguments, argsHash string, proposal workspacetools.Proposal, mode string, exception exceptionUse, automatic bool, now time.Time) (approvalRow, error) {
	operationID, err := id.New()
	if err != nil {
		return approvalRow{}, err
	}
	classification := tool.Classify()
	if mode != ModeRequireApproval && mode != ModeAuto && mode != ModeUnrestricted {
		mode = ModeRequireApproval
	}
	status := ApprovalStatusPending
	decision := ""
	dispatchState := DispatchStateNone
	var decidedAt any
	if automatic {
		status = ApprovalStatusApproved
		decision = ApprovalDecisionAuto
		dispatchState = DispatchStatePrepared
		decidedAt = stamp(now)
	}
	var key int64
	err = s.queryRow(ctx, tx, `
		INSERT INTO ai_approvals (
			workspace_id, conversation_id, run_id, author_user_id, tool_call_id, call_id,
			operation, tool_name, title, arguments, args_hash, target_type, target_key, target_summary,
			consequences, precondition_hash, precondition_summary, status, decision, operation_id,
			decision_session_id, dispatch_state, outcome, outcome_state, error_code, mode, risk_class, risk_category,
			exception_used, exception_catalog_version, exception_grant_version,
			created_at, updated_at, decided_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id
	`, workspaceID, conversationID, runID, authorUserID, toolCallID, callID,
		tool.Name, tool.Name, tool.Title, arguments, argsHash, proposal.TargetType, proposal.TargetKey, proposal.TargetSummary,
		proposal.Consequences, proposal.PreconditionHash, proposal.PreconditionSummary, status, decision, operationID,
		"", dispatchState, "", OutcomeKnown, "", mode, classification.Class, classification.Category,
		boolInt(exception.Used), exception.CatalogVersion, exception.GrantVersion, stamp(now), stamp(now), decidedAt).Scan(&key)
	if err != nil {
		return approvalRow{}, err
	}
	row := approvalRow{
		ID: key, WorkspaceID: workspaceID, ConversationID: conversationID, RunID: runID,
		AuthorUserID: authorUserID, ToolCallID: toolCallID, CallID: callID, Operation: tool.Name,
		ToolName: tool.Name, Title: tool.Title, Arguments: arguments, ArgsHash: argsHash, TargetType: proposal.TargetType,
		TargetKey: proposal.TargetKey, TargetSummary: proposal.TargetSummary, Consequences: proposal.Consequences,
		PreconditionHash: proposal.PreconditionHash, PreconditionSummary: proposal.PreconditionSummary,
		Status: status, Decision: decision, Mode: mode, RiskClass: classification.Class, RiskCategory: classification.Category,
		OperationID: operationID, DispatchState: dispatchState,
		ExceptionUsed: boolInt(exception.Used), ExceptionCatalogVersion: exception.CatalogVersion, ExceptionGrantVersion: exception.GrantVersion,
		OutcomeState: OutcomeKnown, CreatedAt: stamp(now), UpdatedAt: stamp(now),
	}
	if automatic {
		row.DecidedAt = sql.NullString{String: stamp(now), Valid: true}
	}
	return row, nil
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func (s *Service) recordAutoApprovalTx(ctx context.Context, tx *sql.Tx, row approvalRow, actorID identity.UserID, authMethod string, now time.Time) error {
	if err := s.insertEventTx(ctx, tx, row.WorkspaceID, row.ConversationID, row.RunID, "approval.auto", approvalEventPayload(row, ApprovalStatusApproved, ""), now); err != nil {
		return err
	}
	if row.ExceptionUsed != 0 {
		if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
			EventType: "assistant.exception.used", ActorUserID: actorID, AuthMethod: authMethod,
			WorkspaceID: row.WorkspaceID, TargetType: "ai_approval", TargetKey: row.ID,
			Action: row.ToolName, Outcome: "pending",
			Metadata:  approvalAuditMetadata(row, map[string]any{"status": ApprovalStatusApproved}),
			CreatedAt: now,
		}); err != nil {
			return err
		}
	}
	return s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
		EventType: "assistant.approval.auto_approved", ActorUserID: actorID, AuthMethod: authMethod,
		WorkspaceID: row.WorkspaceID, TargetType: "ai_approval", TargetKey: row.ID,
		Action: row.ToolName, Outcome: "pending",
		Metadata: approvalAuditMetadata(row, map[string]any{
			"status": ApprovalStatusApproved, "decision": ApprovalDecisionAuto, "automatic": true,
		}),
		CreatedAt: now,
	})
}

func (s *Service) recordApprovalProposedTx(ctx context.Context, tx *sql.Tx, row approvalRow, actorID identity.UserID, authMethod string, now time.Time) error {
	if err := s.insertEventTx(ctx, tx, row.WorkspaceID, row.ConversationID, row.RunID, "approval.pending", approvalEventPayload(row, ApprovalStatusPending, ""), now); err != nil {
		return err
	}
	return s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
		EventType: "assistant.approval.proposed", ActorUserID: actorID, AuthMethod: authMethod,
		WorkspaceID: row.WorkspaceID, TargetType: "ai_approval", TargetKey: row.ID,
		Action: row.ToolName, Outcome: "pending",
		Metadata:  approvalAuditMetadata(row, map[string]any{"status": ApprovalStatusPending}),
		CreatedAt: now,
	})
}

func (s *Service) updateToolCallStatusFromTx(ctx context.Context, tx *sql.Tx, id int64, from, status, summary, detail, errorCode string, now time.Time) (bool, error) {
	var finished any
	if status != ToolStatusPending && status != ToolStatusAwaitingApproval {
		finished = stamp(now)
	}
	result, err := s.exec(ctx, tx, `
		UPDATE ai_tool_calls SET status = ?, summary = ?, detail = ?, error_code = ?, updated_at = ?, finished_at = ?
		WHERE id = ? AND status = ?
	`, status, summary, detail, errorCode, stamp(now), finished, id, from)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	return affected == 1, err
}

func (s *Service) auditApprovalCanceledTx(ctx context.Context, tx *sql.Tx, row approvalRow, status, reason string, actorID identity.UserID, authMethod string, now time.Time) error {
	if err := s.insertEventTx(ctx, tx, row.WorkspaceID, row.ConversationID, row.RunID, "approval."+status, approvalEventPayload(row, status, reason), now); err != nil {
		return err
	}
	outcome := "denied"
	if reason == "stopped_by_user" || reason == "record_changed" || reason == "run_rejected" {
		outcome = "failed"
	}
	eventType := "assistant.approval.canceled"
	if status == ApprovalStatusSuperseded {
		eventType = "assistant.approval.superseded"
	}
	return s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
		EventType: eventType, ActorUserID: actorID, AuthMethod: authMethod,
		WorkspaceID: row.WorkspaceID, TargetType: "ai_approval", TargetKey: row.ID,
		Action: row.ToolName, Outcome: outcome,
		Metadata:  approvalAuditMetadata(row, map[string]any{"status": status, "reason": reason}),
		CreatedAt: now,
	})
}

func (s *Service) stopRunForApprovalCancelTx(ctx context.Context, tx *sql.Tx, row approvalRow, reason string, actorID identity.UserID, authMethod string, now time.Time) error {
	var status string
	var assistantMessageID int64
	err := s.queryRow(ctx, tx, `SELECT status, assistant_message_id FROM ai_runs WHERE id = ? AND workspace_id = ?`, row.RunID, row.WorkspaceID).Scan(&status, &assistantMessageID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if status != RunStatusAwaitingApproval {
		return nil
	}
	if _, err := s.exec(ctx, tx, `UPDATE ai_runs SET status = ?, error_code = ?, provider_state = '', provider_state_key_version = 0, finished_at = ?, updated_at = ? WHERE id = ?`,
		RunStatusStopped, reason, stamp(now), stamp(now), row.RunID); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `UPDATE ai_messages SET status = ?, updated_at = ? WHERE id = ?`, "stopped", stamp(now), assistantMessageID); err != nil {
		return err
	}
	if err := s.revokeDelegationsTx(ctx, tx, row.RunID, now); err != nil {
		return err
	}
	if err := s.insertEventTx(ctx, tx, row.WorkspaceID, row.ConversationID, row.RunID, "run.status", map[string]any{
		"status": RunStatusStopped, "reason": reason, "undo": false,
	}, now); err != nil {
		return err
	}
	return s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
		EventType: "assistant.run.paused", ActorUserID: actorID, AuthMethod: authMethod,
		WorkspaceID: row.WorkspaceID, TargetType: "ai_run", TargetKey: row.RunID,
		Action: "assistant.run.pause", Outcome: "stopped",
		Metadata:  auditMetadata(map[string]any{"conversationId": row.ConversationID, "runId": row.RunID, "reason": reason}),
		CreatedAt: now,
	})
}

func (s *Service) cancelApprovalRowTx(ctx context.Context, tx *sql.Tx, row approvalRow, fromStatus, reason string, actorID identity.UserID, authMethod string, now time.Time) error {
	result, err := s.exec(ctx, tx, `
		UPDATE ai_approvals SET status = ?, outcome = '', outcome_state = ?, error_code = ?, finished_at = ?, updated_at = ?
		WHERE id = ? AND status = ?
	`, ApprovalStatusCanceled, OutcomeKnown, reason, stamp(now), stamp(now), row.ID, fromStatus)
	if err != nil {
		return err
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		return nil
	}
	if _, err := s.updateToolCallStatusFromTx(ctx, tx, row.ToolCallID, ToolStatusAwaitingApproval, ToolStatusFailed,
		"The proposed change was canceled before execution.", "", reason, now); err != nil {
		return err
	}
	if err := s.auditApprovalCanceledTx(ctx, tx, row, ApprovalStatusCanceled, reason, actorID, authMethod, now); err != nil {
		return err
	}
	return s.stopRunForApprovalCancelTx(ctx, tx, row, reason, actorID, authMethod, now)
}

func (s *Service) cancelPendingApprovalsTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, conversationID, runID int64, reason string, actorID identity.UserID, authMethod string, now time.Time) error {
	query := `SELECT id, workspace_id, conversation_id, run_id, author_user_id, tool_call_id, call_id,
			operation, tool_name, title, arguments, args_hash, target_type, target_key, target_summary,
			consequences, precondition_hash, precondition_summary, status, decision, operation_id,
			decision_session_id, decided_by_user_id, decided_at, dispatch_state, outcome, outcome_state,
			error_code, created_at, updated_at, finished_at, mode, risk_class, risk_category,
			exception_used, exception_catalog_version, exception_grant_version
		FROM ai_approvals WHERE workspace_id = ? AND status = ?`
	args := []any{workspaceID, ApprovalStatusPending}
	if conversationID > 0 {
		query += ` AND conversation_id = ?`
		args = append(args, conversationID)
	}
	if runID > 0 {
		query += ` AND run_id = ?`
		args = append(args, runID)
	}
	rows, err := tx.QueryContext(ctx, s.bind(query), args...)
	if err != nil {
		return err
	}
	rowsSlice := make([]approvalRow, 0)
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
		rowsSlice = append(rowsSlice, row)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, row := range rowsSlice {
		if err := s.cancelApprovalRowTx(ctx, tx, row, ApprovalStatusPending, reason, actorID, authMethod, now); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) cancelPendingForWorkspaceTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, now time.Time) error {
	return s.cancelPendingApprovalsTx(ctx, tx, workspaceID, 0, 0, "ai_disabled", 0, "system", now)
}

func (s *Service) cancelPendingForUserTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, userID identity.UserID, now time.Time) error {
	if _, err := s.exec(ctx, tx, `
		UPDATE ai_conversations SET mode = ?, mode_reason = ?, updated_at = ?
		WHERE workspace_id = ? AND author_user_id = ? AND mode IN (?, ?)
	`, ModeRequireApproval, PolicyReasonAccessRevoked, stamp(now), workspaceID, userID, ModeAuto, ModeUnrestricted); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, s.bind(`
		SELECT id, workspace_id, conversation_id, run_id, author_user_id, tool_call_id, call_id,
			operation, tool_name, title, arguments, args_hash, target_type, target_key, target_summary,
			consequences, precondition_hash, precondition_summary, status, decision, operation_id,
			decision_session_id, decided_by_user_id, decided_at, dispatch_state, outcome, outcome_state,
			error_code, created_at, updated_at, finished_at, mode, risk_class, risk_category,
			exception_used, exception_catalog_version, exception_grant_version
		FROM ai_approvals WHERE workspace_id = ? AND author_user_id = ? AND status = ?
	`), workspaceID, userID, ApprovalStatusPending)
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
		if err := s.cancelApprovalRowTx(ctx, tx, row, ApprovalStatusPending, "membership_removed", 0, "system", now); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) cancelInaccessiblePending(ctx context.Context, workspaceID identity.WorkspaceID, conversationID int64, userID identity.UserID) {
	rows, err := s.db.QueryContext(ctx, s.bind(`
		SELECT id, tool_name FROM ai_approvals
		WHERE workspace_id = ? AND conversation_id = ? AND author_user_id = ? AND status = ?
	`), workspaceID, conversationID, userID, ApprovalStatusPending)
	if err != nil {
		return
	}
	type pendingRef struct {
		id       int64
		toolName string
	}
	pending := make([]pendingRef, 0)
	for rows.Next() {
		var ref pendingRef
		if err := rows.Scan(&ref.id, &ref.toolName); err != nil {
			rows.Close()
			return
		}
		pending = append(pending, ref)
	}
	rows.Close()
	if len(pending) == 0 {
		return
	}
	aiAvailable := s.settings.ActivationGateOpen()
	if aiAvailable {
		status, err := s.settings.RuntimeStatus(ctx, workspaceID)
		aiAvailable = err == nil && status.Status == workspaceai.StatusEnabled && status.Enabled && status.ActivationGateOpen
	}
	var roleText, conversationMode string
	_ = s.queryRow(ctx, s.db, `SELECT role FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, workspaceID, userID).Scan(&roleText)
	_ = s.queryRow(ctx, s.db, `SELECT mode FROM ai_conversations WHERE id = ? AND workspace_id = ?`, conversationID, workspaceID).Scan(&conversationMode)
	modeReason := ""
	if conversationMode == ModeAuto || conversationMode == ModeUnrestricted {
		if roleText == "" {
			modeReason = PolicyReasonAccessRevoked
		} else {
			auto, autoErr := s.settings.AutoFor(ctx, workspaceID, userID, identity.Role(roleText))
			unrestricted, restrictedErr := s.settings.UnrestrictedFor(ctx, workspaceID, userID, identity.Role(roleText))
			if autoErr == nil && restrictedErr == nil {
				modeReason = modeFallbackReason(conversationMode, auto, unrestricted)
			}
		}
	}
	for _, ref := range pending {
		reason := ""
		if !aiAvailable {
			reason = "ai_disabled"
		} else if modeReason != "" {
			reason = modeReason
		} else {
			tool, found := s.registeredTool(ref.toolName)
			if !found || !tool.Writable() {
				reason = "tool_not_allowed"
			} else if _, err := s.auth.PlanResourceAccess(ctx, identity.Principal{UserID: userID, WorkspaceID: workspaceID}, workspaceID, tool.Permission); err != nil {
				reason = "permission_revoked"
			}
		}
		if reason == "" {
			continue
		}
		now := s.now().UTC()
		tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
		if err != nil {
			return
		}
		row, err := s.loadApprovalRowTx(ctx, tx, workspaceID, conversationID, ref.id)
		if err != nil || row.Status != ApprovalStatusPending {
			tx.Rollback()
			continue
		}
		if modeReason != "" {
			if _, err := s.exec(ctx, tx, `UPDATE ai_conversations SET mode = ?, mode_reason = ?, updated_at = ? WHERE id = ? AND workspace_id = ? AND mode = ?`,
				ModeRequireApproval, modeReason, stamp(now), conversationID, workspaceID, conversationMode); err != nil {
				tx.Rollback()
				continue
			}
		}
		if err := s.cancelApprovalRowTx(ctx, tx, row, ApprovalStatusPending, reason, 0, "system", now); err != nil {
			tx.Rollback()
			continue
		}
		_ = tx.Commit()
	}
}

func (s *Service) ListApprovals(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, conversationKey int64) ([]Approval, error) {
	if err := s.recoveryBlocked(ctx); err != nil {
		return nil, err
	}
	if _, err := s.auth.Authorize(ctx, actor.UserID, workspaceID, identity.WorkspaceRead); err != nil {
		return nil, err
	}
	if err := s.requireOwnConversation(ctx, workspaceID, conversationKey, actor.UserID); err != nil {
		return nil, err
	}
	s.cancelInaccessiblePending(ctx, workspaceID, conversationKey, actor.UserID)
	return s.loadApprovals(ctx, s.db, workspaceID, conversationKey)
}

func checkLiveSessionTx(ctx context.Context, tx *sql.Tx, bind func(string) string, sessionID string, userID identity.UserID, now time.Time) (string, error) {
	if strings.TrimSpace(sessionID) == "" {
		return "", identity.ErrInvalidSession
	}
	var sessionUser int64
	var authMethod, expiresAt string
	var revokedAt sql.NullString
	err := tx.QueryRowContext(ctx, bind(`SELECT user_id, auth_method, expires_at, revoked_at FROM sessions WHERE id = ?`), sessionID).Scan(&sessionUser, &authMethod, &expiresAt, &revokedAt)
	if errors.Is(err, sql.ErrNoRows) || err != nil {
		if err == nil || errors.Is(err, sql.ErrNoRows) {
			return "", identity.ErrInvalidSession
		}
		return "", err
	}
	if revokedAt.Valid || sessionUser != int64(userID) || !parseStamp(expiresAt).After(now) {
		return "", identity.ErrInvalidSession
	}
	return authMethod, nil
}

func (s *Service) approvalAIEnabledTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID) (bool, error) {
	if !s.settings.ActivationGateOpen() {
		return false, nil
	}
	var enabled int
	var model, key string
	err := s.queryRow(ctx, tx, `SELECT enabled, model, encrypted_api_key FROM workspace_ai_settings WHERE workspace_id = ?`, workspaceID).Scan(&enabled, &model, &key)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return enabled == 1 && model != "" && key != "", nil
}

func (s *Service) verifyApprovalAuthorityTx(ctx context.Context, tx *sql.Tx, row approvalRow, sessionID string, tool workspacetools.Tool, now time.Time) (identity.Principal, error) {
	authMethod, err := checkLiveSessionTx(ctx, tx, s.bind, sessionID, row.AuthorUserID, now)
	if err != nil {
		return identity.Principal{}, err
	}
	if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, identity.Principal{
		UserID: row.AuthorUserID, WorkspaceID: row.WorkspaceID, AuthMethod: authMethod,
	}, row.WorkspaceID, tool.Permission); err != nil {
		return identity.Principal{}, err
	}
	enabled, err := s.approvalAIEnabledTx(ctx, tx, row.WorkspaceID)
	if err != nil {
		return identity.Principal{}, err
	}
	if !enabled {
		return identity.Principal{}, ErrAIUnavailable
	}
	var author int64
	var mode string
	err = s.queryRow(ctx, tx, `SELECT author_user_id, mode FROM ai_conversations WHERE id = ? AND workspace_id = ?`, row.ConversationID, row.WorkspaceID).Scan(&author, &mode)
	if errors.Is(err, sql.ErrNoRows) || author != int64(row.AuthorUserID) {
		return identity.Principal{}, ErrConversationNotFound
	}
	if err != nil {
		return identity.Principal{}, err
	}
	if mode != ModeRequireApproval && mode != ModeAuto && mode != ModeUnrestricted {
		return identity.Principal{}, ErrModeNotGranted
	}
	run, err := s.loadRunTx(ctx, tx, row.WorkspaceID, row.ConversationID, row.RunID)
	if err != nil {
		return identity.Principal{}, err
	}
	if run.AuthorUserID != row.AuthorUserID || run.Status != RunStatusAwaitingApproval {
		return identity.Principal{}, ErrRunNotActive
	}
	if mode != ModeRequireApproval && run.Mode != mode {
		return identity.Principal{}, ErrModeNotGranted
	}
	if workspacetools.ValidateArguments(tool, json.RawMessage(row.Arguments)) != nil {
		return identity.Principal{}, &InvalidError{Fields: map[string]string{"arguments": "The proposed arguments are invalid."}}
	}
	probe := identity.Principal{UserID: row.AuthorUserID, WorkspaceID: row.WorkspaceID, AuthMethod: authMethod}
	principal, err := s.auth.AuthorizePrincipalInTx(ctx, tx, probe, row.WorkspaceID, tool.Permission)
	if err != nil {
		return identity.Principal{}, err
	}
	if mode == ModeAuto || mode == ModeUnrestricted {
		auto, err := s.settings.AutoForTx(ctx, tx, row.WorkspaceID, row.AuthorUserID, principal.Role)
		if err != nil {
			return identity.Principal{}, err
		}
		if mode == ModeAuto && !auto.Allowed {
			return identity.Principal{}, ErrModeNotGranted
		}
		if mode == ModeUnrestricted {
			unrestricted, err := s.settings.UnrestrictedForTx(ctx, tx, row.WorkspaceID, row.AuthorUserID, principal.Role)
			if err != nil {
				return identity.Principal{}, err
			}
			if !unrestricted.Allowed {
				return identity.Principal{}, ErrModeNotGranted
			}
		}
	}
	return principal, nil
}

func approvalAuthorityReason(err error) string {
	switch {
	case errors.Is(err, identity.ErrInvalidSession):
		return "authority_revoked"
	case errors.Is(err, identity.ErrForbidden):
		return "permission_revoked"
	case errors.Is(err, ErrAIUnavailable), errors.Is(err, ErrActivationBlocked):
		return "ai_disabled"
	case errors.Is(err, ErrModeNotGranted):
		return "mode_changed"
	case errors.Is(err, ErrRunNotActive):
		return "run_not_active"
	default:
		return "authority_revoked"
	}
}

func approvalDispatchError(err error) error {
	switch {
	case errors.Is(err, identity.ErrInvalidSession):
		return identity.ErrInvalidSession
	case errors.Is(err, identity.ErrForbidden):
		return identity.ErrForbidden
	case errors.Is(err, ErrAIUnavailable), errors.Is(err, ErrActivationBlocked):
		return ErrAIUnavailable
	case errors.Is(err, ErrModeNotGranted):
		return ErrModeNotGranted
	case errors.Is(err, ErrRunNotActive):
		return ErrRunNotActive
	default:
		var invalid *InvalidError
		if errors.As(err, &invalid) {
			return ErrInvalidInput
		}
		return err
	}
}

// DecideApproval records an explicit human decision for one exact proposal. An
// approve decision and its dispatch run in separate transactions: the decision
// binds the live session, and dispatch rechecks session, membership, role,
// permission, AI enablement, mode, run state and the record precondition before
// executing. Any changed precondition supersedes the stale proposal and creates
// a fresh pending proposal. Retries and duplicate decisions never execute twice.
func (s *Service) DecideApproval(ctx context.Context, actor identity.Principal, session identity.Session, workspaceID identity.WorkspaceID, conversationKey, approvalKey int64, decision string, audit identity.AuditContext) (ConversationView, error) {
	if err := s.recoveryBlocked(ctx); err != nil {
		return ConversationView{}, err
	}
	decision = strings.TrimSpace(decision)
	if decision != ApprovalDecisionApprove && decision != ApprovalDecisionReject {
		return ConversationView{}, &InvalidError{Fields: map[string]string{"decision": "Choose Approve or Reject."}}
	}
	principal, err := s.authorizeMember(ctx, actor, session, workspaceID)
	if err != nil {
		return ConversationView{}, err
	}
	now := s.now().UTC()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ConversationView{}, err
	}
	defer tx.Rollback()
	if _, err := checkLiveSessionTx(ctx, tx, s.bind, session.ID, actor.UserID, now); err != nil {
		return ConversationView{}, err
	}
	if err := s.requireOwnConversationTx(ctx, tx, workspaceID, conversationKey, actor.UserID); err != nil {
		return ConversationView{}, err
	}
	row, err := s.loadApprovalRowTx(ctx, tx, workspaceID, conversationKey, approvalKey)
	if errors.Is(err, ErrApprovalNotFound) {
		return ConversationView{}, ErrApprovalNotFound
	}
	if err != nil {
		return ConversationView{}, err
	}
	if row.AuthorUserID != actor.UserID {
		return ConversationView{}, ErrApprovalNotFound
	}
	if row.Status != ApprovalStatusPending {
		if err := tx.Commit(); err != nil {
			return ConversationView{}, err
		}
		return s.view(ctx, s.db, actor.UserID, workspaceID, conversationKey)
	}
	tool, found := s.registeredTool(row.ToolName)
	if !found || !tool.Writable() {
		if err := s.cancelPendingApprovalsTx(ctx, tx, workspaceID, conversationKey, 0, "tool_not_allowed", actor.UserID, actor.AuthMethod, now); err != nil {
			return ConversationView{}, err
		}
		if err := tx.Commit(); err != nil {
			return ConversationView{}, err
		}
		return ConversationView{}, identity.ErrForbidden
	}
	enabled, err := s.approvalAIEnabledTx(ctx, tx, workspaceID)
	if err != nil {
		return ConversationView{}, err
	}
	if !enabled {
		if err := s.cancelPendingApprovalsTx(ctx, tx, workspaceID, conversationKey, 0, "ai_disabled", actor.UserID, actor.AuthMethod, now); err != nil {
			return ConversationView{}, err
		}
		if err := tx.Commit(); err != nil {
			return ConversationView{}, err
		}
		return ConversationView{}, ErrAIUnavailable
	}
	if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, principal, workspaceID, tool.Permission); err != nil {
		if errors.Is(err, identity.ErrForbidden) {
			if cancelErr := s.cancelPendingApprovalsTx(ctx, tx, workspaceID, conversationKey, 0, "permission_revoked", actor.UserID, actor.AuthMethod, now); cancelErr != nil {
				return ConversationView{}, cancelErr
			}
			if commitErr := tx.Commit(); commitErr != nil {
				return ConversationView{}, commitErr
			}
			return ConversationView{}, identity.ErrForbidden
		}
		return ConversationView{}, err
	}
	if workspacetools.ValidateArguments(tool, json.RawMessage(row.Arguments)) != nil {
		if err := s.cancelPendingApprovalsTx(ctx, tx, workspaceID, conversationKey, 0, "invalid_arguments", actor.UserID, actor.AuthMethod, now); err != nil {
			return ConversationView{}, err
		}
		if err := tx.Commit(); err != nil {
			return ConversationView{}, err
		}
		return ConversationView{}, ErrInvalidInput
	}
	var author int64
	var assistantMessageID int64
	err = s.queryRow(ctx, tx, `SELECT author_user_id FROM ai_conversations WHERE id = ? AND workspace_id = ?`, conversationKey, workspaceID).Scan(&author)
	if err != nil || author != int64(actor.UserID) {
		return ConversationView{}, ErrConversationNotFound
	}
	var mode string
	if err := s.queryRow(ctx, tx, `SELECT mode FROM ai_conversations WHERE id = ? AND workspace_id = ?`, conversationKey, workspaceID).Scan(&mode); err != nil {
		return ConversationView{}, err
	}
	if mode != ModeRequireApproval && mode != ModeAuto && mode != ModeUnrestricted {
		if err := s.cancelPendingApprovalsTx(ctx, tx, workspaceID, conversationKey, 0, "mode_changed", actor.UserID, actor.AuthMethod, now); err != nil {
			return ConversationView{}, err
		}
		if err := tx.Commit(); err != nil {
			return ConversationView{}, err
		}
		return ConversationView{}, ErrModeNotGranted
	}
	if mode == ModeAuto || mode == ModeUnrestricted {
		auto, err := s.settings.AutoForTx(ctx, tx, workspaceID, actor.UserID, principal.Role)
		if err != nil {
			return ConversationView{}, err
		}
		unrestricted, err := s.settings.UnrestrictedForTx(ctx, tx, workspaceID, actor.UserID, principal.Role)
		if err != nil {
			return ConversationView{}, err
		}
		if reason := modeFallbackReason(mode, auto, unrestricted); reason != "" {
			if _, err := s.exec(ctx, tx, `UPDATE ai_conversations SET mode = ?, mode_reason = ?, updated_at = ? WHERE id = ? AND workspace_id = ? AND mode = ?`,
				ModeRequireApproval, reason, stamp(now), conversationKey, workspaceID, mode); err != nil {
				return ConversationView{}, err
			}
			if err := s.cancelPendingApprovalsTx(ctx, tx, workspaceID, conversationKey, 0, reason, actor.UserID, actor.AuthMethod, now); err != nil {
				return ConversationView{}, err
			}
			if err := tx.Commit(); err != nil {
				return ConversationView{}, err
			}
			return ConversationView{}, ErrModeNotGranted
		}
	}
	run, err := s.loadRunTx(ctx, tx, workspaceID, conversationKey, row.RunID)
	if err != nil || run.AuthorUserID != actor.UserID || run.Status != RunStatusAwaitingApproval {
		if cancelErr := s.cancelPendingApprovalsTx(ctx, tx, workspaceID, conversationKey, 0, "run_not_active", actor.UserID, actor.AuthMethod, now); cancelErr != nil {
			return ConversationView{}, cancelErr
		}
		if commitErr := tx.Commit(); commitErr != nil {
			return ConversationView{}, commitErr
		}
		return ConversationView{}, ErrRunNotActive
	}
	if run.Mode != mode {
		if err := s.cancelPendingApprovalsTx(ctx, tx, workspaceID, conversationKey, 0, "mode_changed", actor.UserID, actor.AuthMethod, now); err != nil {
			return ConversationView{}, err
		}
		if err := tx.Commit(); err != nil {
			return ConversationView{}, err
		}
		return ConversationView{}, ErrModeNotGranted
	}
	assistantMessageID = run.AssistantMessageID
	if decision == ApprovalDecisionReject {
		result, err := s.exec(ctx, tx, `
			UPDATE ai_approvals SET status = ?, decision = ?, decided_by_user_id = ?, decision_session_id = ?,
				decided_at = ?, finished_at = ?, outcome = 'rejected', outcome_state = ?, error_code = 'rejected', updated_at = ?
			WHERE id = ? AND status = ?
		`, ApprovalStatusRejected, ApprovalDecisionReject, actor.UserID, session.ID,
			stamp(now), stamp(now), OutcomeKnown, stamp(now), row.ID, ApprovalStatusPending)
		if err != nil {
			return ConversationView{}, err
		}
		if changed, _ := result.RowsAffected(); changed != 1 {
			if err := tx.Commit(); err != nil {
				return ConversationView{}, err
			}
			return s.view(ctx, s.db, actor.UserID, workspaceID, conversationKey)
		}
		if _, err := s.updateToolCallStatusFromTx(ctx, tx, row.ToolCallID, ToolStatusAwaitingApproval, ToolStatusFailed, "Rejected by you.", "", "rejected", now); err != nil {
			return ConversationView{}, err
		}
		row.Status = ApprovalStatusRejected
		if err := s.insertEventTx(ctx, tx, workspaceID, conversationKey, row.RunID, "approval.rejected", approvalEventPayload(row, ApprovalStatusRejected, "rejected"), now); err != nil {
			return ConversationView{}, err
		}
		if _, err := s.exec(ctx, tx, `UPDATE ai_runs SET status = ?, error_code = ?, provider_state = '', provider_state_key_version = 0, finished_at = ?, updated_at = ? WHERE id = ?`,
			RunStatusStopped, "approval_rejected", stamp(now), stamp(now), row.RunID); err != nil {
			return ConversationView{}, err
		}
		if _, err := s.exec(ctx, tx, `UPDATE ai_messages SET status = ?, updated_at = ? WHERE id = ?`, "stopped", stamp(now), assistantMessageID); err != nil {
			return ConversationView{}, err
		}
		if err := s.revokeDelegationsTx(ctx, tx, row.RunID, now); err != nil {
			return ConversationView{}, err
		}
		if err := s.insertEventTx(ctx, tx, workspaceID, conversationKey, row.RunID, "run.status", map[string]any{
			"status": RunStatusStopped, "reason": "approval_rejected", "undo": false,
		}, now); err != nil {
			return ConversationView{}, err
		}
		if _, err := s.exec(ctx, tx, `UPDATE ai_conversations SET updated_at = ?, last_activity_at = ? WHERE id = ?`, stamp(now), stamp(now), conversationKey); err != nil {
			return ConversationView{}, err
		}
		if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
			EventType: "assistant.approval.decided", ActorUserID: actor.UserID, AuthMethod: principal.AuthMethod,
			WorkspaceID: workspaceID, TargetType: "ai_approval", TargetKey: row.ID,
			Action: "assistant.approval.reject", Outcome: "denied", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress,
			Metadata:  approvalAuditMetadata(row, map[string]any{"status": ApprovalStatusRejected, "decision": ApprovalDecisionReject}),
			CreatedAt: now,
		}); err != nil {
			return ConversationView{}, err
		}
		if err := tx.Commit(); err != nil {
			return ConversationView{}, err
		}
		return s.view(ctx, s.db, actor.UserID, workspaceID, conversationKey)
	}
	result, err := s.exec(ctx, tx, `
		UPDATE ai_approvals SET status = ?, decision = ?, decided_by_user_id = ?, decision_session_id = ?,
			decided_at = ?, dispatch_state = ?, updated_at = ?
		WHERE id = ? AND status = ?
	`, ApprovalStatusApproved, ApprovalDecisionApprove, actor.UserID, session.ID,
		stamp(now), DispatchStatePrepared, stamp(now), row.ID, ApprovalStatusPending)
	if err != nil {
		return ConversationView{}, err
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		if err := tx.Commit(); err != nil {
			return ConversationView{}, err
		}
		return s.view(ctx, s.db, actor.UserID, workspaceID, conversationKey)
	}
	row.Status = ApprovalStatusApproved
	row.Decision = ApprovalDecisionApprove
	row.DecisionSessionID = session.ID
	row.DispatchState = DispatchStatePrepared
	if err := s.insertEventTx(ctx, tx, workspaceID, conversationKey, row.RunID, "approval.decided", approvalEventPayload(row, ApprovalStatusApproved, ""), now); err != nil {
		return ConversationView{}, err
	}
	if _, err := s.exec(ctx, tx, `UPDATE ai_conversations SET updated_at = ?, last_activity_at = ? WHERE id = ?`, stamp(now), stamp(now), conversationKey); err != nil {
		return ConversationView{}, err
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
		EventType: "assistant.approval.decided", ActorUserID: actor.UserID, AuthMethod: principal.AuthMethod,
		WorkspaceID: workspaceID, TargetType: "ai_approval", TargetKey: row.ID,
		Action: "assistant.approval.approve", Outcome: "pending", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress,
		Metadata:  approvalAuditMetadata(row, map[string]any{"status": ApprovalStatusApproved, "decision": ApprovalDecisionApprove}),
		CreatedAt: now,
	}); err != nil {
		return ConversationView{}, err
	}
	if err := tx.Commit(); err != nil {
		return ConversationView{}, err
	}
	return s.dispatchApprovedApproval(ctx, workspaceID, conversationKey, approvalKey, audit)
}

func (s *Service) finalizeApprovedCancelTx(ctx context.Context, row approvalRow, fromStatus, reason string, now time.Time) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := s.exec(ctx, tx, `
		UPDATE ai_approvals SET status = ?, outcome = '', outcome_state = ?, error_code = ?, finished_at = ?, updated_at = ?
		WHERE id = ? AND status = ?
	`, ApprovalStatusCanceled, OutcomeKnown, reason, stamp(now), stamp(now), row.ID, fromStatus)
	if err != nil {
		return err
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		return tx.Commit()
	}
	if _, err := s.updateToolCallStatusFromTx(ctx, tx, row.ToolCallID, ToolStatusAwaitingApproval, ToolStatusFailed,
		"The approved change was canceled before execution.", "", reason, now); err != nil {
		return err
	}
	if err := s.auditApprovalCanceledTx(ctx, tx, row, ApprovalStatusCanceled, reason, 0, "system", now); err != nil {
		return err
	}
	if err := s.stopRunForApprovalCancelTx(ctx, tx, row, reason, 0, "system", now); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) replaceStaleApprovalTx(ctx context.Context, row approvalRow, fromStatus string, proposal workspacetools.Proposal, proposalErr error, tool workspacetools.Tool, actorID identity.UserID, authMethod string, now time.Time) (bool, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	current, err := s.loadApprovalRowTx(ctx, tx, row.WorkspaceID, row.ConversationID, row.ID)
	if err != nil || current.Status != fromStatus {
		return false, nil
	}
	summary := "The record changed; this proposal was replaced."
	errorCode := "record_changed"
	if proposalErr != nil {
		errorCode = "record_unavailable"
		summary = "The record changed or is no longer available; this proposal was replaced."
	}
	// The old proposal is superseded and can never execute.
	result, err := s.exec(ctx, tx, `
		UPDATE ai_approvals SET status = ?, outcome = 'stale', outcome_state = ?, error_code = ?, finished_at = ?, updated_at = ?
		WHERE id = ? AND status = ?
	`, ApprovalStatusSuperseded, OutcomeKnown, errorCode, stamp(now), stamp(now), row.ID, fromStatus)
	if err != nil {
		return false, err
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		return false, nil
	}
	if proposalErr == nil {
		arguments := row.Arguments
		argsHash := row.ArgsHash
		if len(proposal.Arguments) > 0 {
			if value, ok := canonicalJSON(string(proposal.Arguments)); ok {
				if hash, hashErr := canonicalArgsHash(json.RawMessage(value)); hashErr == nil {
					arguments, argsHash = value, hash
				}
			}
		}
		operationID, err := id.New()
		if err != nil {
			return false, err
		}
		var newKey int64
		if err := s.queryRow(ctx, tx, `
			INSERT INTO ai_approvals (
				workspace_id, conversation_id, run_id, author_user_id, tool_call_id, call_id,
				operation, tool_name, title, arguments, args_hash, target_type, target_key, target_summary,
				consequences, precondition_hash, precondition_summary, status, decision, operation_id,
				decision_session_id, dispatch_state, outcome, outcome_state, error_code, mode, risk_class, risk_category,
				exception_used, exception_catalog_version, exception_grant_version,
				created_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id
		`, row.WorkspaceID, row.ConversationID, row.RunID, row.AuthorUserID, row.ToolCallID, row.CallID,
			row.Operation, row.ToolName, row.Title, arguments, argsHash, proposal.TargetType, proposal.TargetKey, proposal.TargetSummary,
			proposal.Consequences, proposal.PreconditionHash, proposal.PreconditionSummary, ApprovalStatusPending, "", operationID,
			"", DispatchStateNone, "", OutcomeKnown, "", row.Mode, row.RiskClass, row.RiskCategory, 0, "", "", stamp(now), stamp(now)).Scan(&newKey); err != nil {
			return false, err
		}
		// Keep the shared tool call visibly waiting for the fresh approval.
		if _, err := s.exec(ctx, tx, `UPDATE ai_tool_calls SET status = ?, summary = ?, error_code = '', updated_at = ? WHERE id = ?`,
			ToolStatusAwaitingApproval, "Waiting for your approval.", stamp(now), row.ToolCallID); err != nil {
			return false, err
		}
		fresh := row
		fresh.ID = newKey
		fresh.Arguments, fresh.ArgsHash = arguments, argsHash
		fresh.TargetType, fresh.TargetKey, fresh.TargetSummary = proposal.TargetType, proposal.TargetKey, proposal.TargetSummary
		fresh.Consequences, fresh.PreconditionHash, fresh.PreconditionSummary = proposal.Consequences, proposal.PreconditionHash, proposal.PreconditionSummary
		fresh.Status, fresh.Decision, fresh.OperationID, fresh.DispatchState = ApprovalStatusPending, "", operationID, DispatchStateNone
		fresh.DecidedByUserID, fresh.DecidedAt, fresh.DecisionSessionID = sql.NullInt64{}, sql.NullString{}, ""
		fresh.Outcome, fresh.OutcomeState, fresh.ErrorCode, fresh.FinishedAt = "", OutcomeKnown, "", sql.NullString{}
		fresh.CreatedAt, fresh.UpdatedAt = stamp(now), stamp(now)
		if err := s.recordApprovalProposedTx(ctx, tx, fresh, actorID, authMethod, now); err != nil {
			return false, err
		}
	} else {
		if _, err := s.updateToolCallStatusFromTx(ctx, tx, row.ToolCallID, ToolStatusAwaitingApproval, ToolStatusFailed, summary, "", errorCode, now); err != nil {
			return false, err
		}
		if err := s.stopRunForApprovalCancelTx(ctx, tx, row, errorCode, 0, "system", now); err != nil {
			return false, err
		}
	}
	if err := s.auditApprovalCanceledTx(ctx, tx, row, ApprovalStatusSuperseded, errorCode, 0, "system", now); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return proposalErr == nil, nil
}

func (s *Service) dispatchApprovedApproval(ctx context.Context, workspaceID identity.WorkspaceID, conversationKey, approvalKey int64, audit identity.AuditContext) (ConversationView, error) {
	now := s.now().UTC()
	row, err := s.loadApprovalRow(ctx, workspaceID, conversationKey, approvalKey)
	if errors.Is(err, ErrApprovalNotFound) {
		return ConversationView{}, err
	}
	if err != nil {
		return ConversationView{}, err
	}
	if row.Status != ApprovalStatusApproved {
		return s.view(ctx, s.db, row.AuthorUserID, workspaceID, conversationKey)
	}
	tool, found := s.registeredTool(row.ToolName)
	if !found || !tool.Writable() {
		if err := s.finalizeApprovedCancelTx(ctx, row, ApprovalStatusApproved, "tool_not_allowed", now); err != nil {
			return ConversationView{}, err
		}
		return ConversationView{}, identity.ErrForbidden
	}
	// Recheck authority and preconditions with a fresh principal before the
	// dispatch transaction. The tool's Propose callback reads current state.
	probe := identity.Principal{UserID: row.AuthorUserID, WorkspaceID: workspaceID, AuthMethod: "session"}
	fresh, err := s.auth.AuthorizePrincipal(ctx, probe, workspaceID, tool.Permission)
	if err != nil {
		if cancelErr := s.finalizeApprovedCancelTx(ctx, row, ApprovalStatusApproved, approvalAuthorityReason(err), now); cancelErr != nil {
			return ConversationView{}, cancelErr
		}
		return ConversationView{}, approvalDispatchError(err)
	}
	enabled, err := s.approvalAIEnabled(ctx, workspaceID)
	if err != nil {
		return ConversationView{}, err
	}
	if !enabled {
		if cancelErr := s.finalizeApprovedCancelTx(ctx, row, ApprovalStatusApproved, "ai_disabled", now); cancelErr != nil {
			return ConversationView{}, cancelErr
		}
		return ConversationView{}, ErrAIUnavailable
	}
	proposeCtx, proposeCancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	proposal, proposeErr := tool.Propose(proposeCtx, fresh, workspaceID, json.RawMessage(row.Arguments))
	proposeCancel()
	if proposeErr != nil {
		if errors.Is(proposeErr, identity.ErrForbidden) {
			if cancelErr := s.finalizeApprovedCancelTx(ctx, row, ApprovalStatusApproved, "permission_revoked", now); cancelErr != nil {
				return ConversationView{}, cancelErr
			}
			return ConversationView{}, identity.ErrForbidden
		}
		if _, err := s.replaceStaleApprovalTx(ctx, row, ApprovalStatusApproved, workspacetools.Proposal{}, proposeErr, tool, 0, "system", now); err != nil {
			return ConversationView{}, err
		}
		return s.view(ctx, s.db, row.AuthorUserID, workspaceID, conversationKey)
	}
	if proposal.PreconditionHash != row.PreconditionHash {
		if _, err := s.replaceStaleApprovalTx(ctx, row, ApprovalStatusApproved, proposal, nil, tool, 0, "system", now); err != nil {
			return ConversationView{}, err
		}
		return s.view(ctx, s.db, row.AuthorUserID, workspaceID, conversationKey)
	}
	// Dispatch transaction: recheck every live authority dimension and claim the
	// single dispatch slot. The stored decision session must still be live.
	now = s.now().UTC()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ConversationView{}, err
	}
	defer tx.Rollback()
	principal, err := s.verifyApprovalAuthorityTx(ctx, tx, row, row.DecisionSessionID, tool, now)
	if err != nil {
		tx.Rollback()
		reason := approvalAuthorityReason(err)
		if cancelErr := s.finalizeApprovedCancelTx(ctx, row, ApprovalStatusApproved, reason, now); cancelErr != nil {
			return ConversationView{}, cancelErr
		}
		return ConversationView{}, approvalDispatchError(err)
	}
	result, err := s.exec(ctx, tx, `
		UPDATE ai_approvals SET status = ?, dispatch_state = ?, updated_at = ?
		WHERE id = ? AND status = ? AND dispatch_state = ?
	`, ApprovalStatusDispatching, DispatchStateExecuting, stamp(now), row.ID, ApprovalStatusApproved, DispatchStatePrepared)
	if err != nil {
		return ConversationView{}, err
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		return s.view(ctx, s.db, row.AuthorUserID, workspaceID, conversationKey)
	}
	if err := tx.Commit(); err != nil {
		return ConversationView{}, err
	}
	row.Status, row.DispatchState = ApprovalStatusDispatching, DispatchStateExecuting

	execCtx, execCancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	toolResult, execErr := executeAssistantTool(execCtx, tool, principal, workspaceID, json.RawMessage(row.Arguments))
	execCancel()
	if errors.Is(execErr, workspacetools.ErrPreconditionFailed) {
		proposeCtx, proposeCancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
		freshProposal, freshErr := tool.Propose(proposeCtx, principal, workspaceID, json.RawMessage(row.Arguments))
		proposeCancel()
		if _, err := s.replaceStaleApprovalTx(ctx, row, ApprovalStatusDispatching, freshProposal, freshErr, tool, 0, "system", s.now().UTC()); err != nil {
			return ConversationView{}, err
		}
		return s.view(ctx, s.db, row.AuthorUserID, workspaceID, conversationKey)
	}

	recordNow := s.now().UTC()
	outcomeStatus := ApprovalStatusCompleted
	auditOutcome := "success"
	eventType := "approval.completed"
	errorCode := ""
	outcomeState := OutcomeKnown
	outcome := "succeeded"
	summary := strings.TrimSpace(toolResult.Summary)
	if summary == "" {
		summary = "The change completed."
	}
	detail := ""
	toolStatus := ToolStatusCompleted
	runStatus := RunStatusCompleted
	runError := ""
	messageStatus := "complete"
	switch {
	case execErr == nil:
		if encoded, err := json.Marshal(toolResult.Output); err == nil && len(encoded) > 0 {
			if len(encoded) > maxToolOutputBytes {
				encoded, _ = json.Marshal(map[string]any{"truncated": true, "summary": summary})
			}
			detail = string(encoded)
		}
	case errors.Is(execErr, workspacetools.ErrOutcomeUnknown), errors.Is(execErr, context.DeadlineExceeded), errors.Is(execErr, context.Canceled):
		outcomeStatus = ApprovalStatusUnknown
		auditOutcome = "unknown"
		eventType = "approval.unknown"
		errorCode = "tool_outcome_unknown"
		outcomeState = OutcomeUnknown
		outcome = "unknown"
		summary = "The action did not report a result; its outcome is unknown."
		toolStatus = ToolStatusUnknown
		runStatus = RunStatusOutcomeUnknown
		runError = "approval_outcome_unknown"
		messageStatus = "outcome_unknown"
	case errors.Is(execErr, identity.ErrForbidden):
		outcomeStatus = ApprovalStatusFailed
		auditOutcome = "denied"
		eventType = "approval.failed"
		errorCode = "denied"
		outcome = "failed"
		summary = "You no longer have access to perform this change."
		toolStatus = ToolStatusFailed
		runStatus = RunStatusFailed
		runError = "approval_denied"
		messageStatus = "failed"
	case errors.Is(execErr, workspacetools.ErrNotFound):
		outcomeStatus = ApprovalStatusFailed
		auditOutcome = "failed"
		eventType = "approval.failed"
		errorCode = "not_found"
		outcome = "failed"
		summary = "The target record was not found."
		toolStatus = ToolStatusFailed
		runStatus = RunStatusFailed
		runError = "approval_not_found"
		messageStatus = "failed"
	case errors.Is(execErr, workspacetools.ErrInvalidArguments):
		outcomeStatus = ApprovalStatusFailed
		auditOutcome = "failed"
		eventType = "approval.failed"
		errorCode = "invalid_arguments"
		outcome = "failed"
		summary = "The change was invalid; nothing ran."
		toolStatus = ToolStatusFailed
		runStatus = RunStatusFailed
		runError = "approval_invalid_arguments"
		messageStatus = "failed"
	default:
		outcomeStatus = ApprovalStatusFailed
		auditOutcome = "failed"
		eventType = "approval.failed"
		errorCode = "failed"
		outcome = "failed"
		summary = "The change could not be completed."
		toolStatus = ToolStatusFailed
		runStatus = RunStatusFailed
		runError = "approval_failed"
		messageStatus = "failed"
	}

	recordCtx, recordCancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer recordCancel()
	outcomeTx, err := s.db.BeginTx(recordCtx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ConversationView{}, err
	}
	defer outcomeTx.Rollback()
	result, err = s.exec(recordCtx, outcomeTx, `
		UPDATE ai_approvals SET status = ?, dispatch_state = ?, outcome = ?, outcome_state = ?, error_code = ?,
			finished_at = ?, updated_at = ?
		WHERE id = ? AND status = ?
	`, outcomeStatus, DispatchStateRecorded, outcome, outcomeState, errorCode, stamp(recordNow), stamp(recordNow), row.ID, ApprovalStatusDispatching)
	if err != nil {
		return ConversationView{}, err
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		return s.view(recordCtx, s.db, row.AuthorUserID, workspaceID, conversationKey)
	}
	if _, err := s.updateToolCallStatusFromTx(recordCtx, outcomeTx, row.ToolCallID, ToolStatusAwaitingApproval, toolStatus, summary, detail, errorCode, recordNow); err != nil {
		return ConversationView{}, err
	}
	row.Status, row.Outcome, row.OutcomeState, row.ErrorCode = outcomeStatus, outcome, outcomeState, errorCode
	if err := s.insertEventTx(recordCtx, outcomeTx, workspaceID, conversationKey, row.RunID, eventType, approvalEventPayload(row, outcomeStatus, errorCode), recordNow); err != nil {
		return ConversationView{}, err
	}
	if _, err := s.exec(recordCtx, outcomeTx, `
		UPDATE ai_runs SET status = ?, error_code = ?, outcome_state = ?, provider_state = '', provider_state_key_version = 0, finished_at = ?, updated_at = ? WHERE id = ?
	`, runStatus, runError, outcomeState, stamp(recordNow), stamp(recordNow), row.RunID); err != nil {
		return ConversationView{}, err
	}
	if _, err := s.exec(recordCtx, outcomeTx, `UPDATE ai_messages SET status = ?, updated_at = ? WHERE conversation_id = ? AND workspace_id = ? AND role = 'assistant' AND status = 'generating'`,
		messageStatus, stamp(recordNow), conversationKey, workspaceID); err != nil {
		return ConversationView{}, err
	}
	if _, err := s.exec(recordCtx, outcomeTx, `UPDATE ai_conversations SET updated_at = ?, last_activity_at = ? WHERE id = ?`,
		stamp(recordNow), stamp(recordNow), conversationKey); err != nil {
		return ConversationView{}, err
	}
	if err := s.insertEventTx(recordCtx, outcomeTx, workspaceID, conversationKey, row.RunID, "run.status", map[string]any{
		"status": runStatus, "error": runError, "reason": "approval_decided", "outcome": outcome,
	}, recordNow); err != nil {
		return ConversationView{}, err
	}
	if err := s.auth.RecordAuditInTx(recordCtx, outcomeTx, identity.AuditEvent{
		EventType: "assistant.approval.executed", ActorUserID: row.AuthorUserID, AuthMethod: principal.AuthMethod,
		WorkspaceID: workspaceID, TargetType: "ai_approval", TargetKey: row.ID,
		Action: row.ToolName, Outcome: auditOutcome, RequestID: audit.RequestID, SourceAddress: audit.SourceAddress,
		Metadata: approvalAuditMetadata(row, map[string]any{
			"status": outcomeStatus, "decision": ApprovalDecisionApprove, "outcome": outcome,
			"outcomeState": outcomeState, "errorCode": errorCode,
		}),
		CreatedAt: recordNow,
	}); err != nil {
		return ConversationView{}, err
	}
	if err := outcomeTx.Commit(); err != nil {
		return ConversationView{}, err
	}
	return s.view(recordCtx, s.db, row.AuthorUserID, workspaceID, conversationKey)
}

func (s *Service) approvalAIEnabled(ctx context.Context, workspaceID identity.WorkspaceID) (bool, error) {
	if !s.settings.ActivationGateOpen() {
		return false, nil
	}
	status, err := s.settings.RuntimeStatus(ctx, workspaceID)
	if err != nil {
		return false, err
	}
	return status.Status == workspaceai.StatusEnabled && status.Enabled && status.ActivationGateOpen, nil
}

func (s *Service) loadToolCallByCallID(ctx context.Context, workspaceID identity.WorkspaceID, runID int64, callID string) (toolCallRow, error) {
	var row toolCallRow
	err := s.queryRow(ctx, s.db, `
		SELECT id, call_id, tool_name, title, arguments, status, summary, detail, error_code,
			created_at, updated_at, finished_at
		FROM ai_tool_calls WHERE workspace_id = ? AND run_id = ? AND call_id = ?
	`, workspaceID, runID, callID).Scan(
		&row.ID, &row.CallID, &row.ToolName, &row.Title, &row.Arguments, &row.Status, &row.Summary,
		&row.Detail, &row.ErrorCode, &row.CreatedAt, &row.UpdatedAt, &row.FinishedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return toolCallRow{}, ErrToolCallNotFound
	}
	return row, err
}

func autoAuthorityReason(err error) string {
	switch {
	case errors.Is(err, ErrModeNotGranted):
		return PolicyReasonAutoRevoked
	case errors.Is(err, ErrAccessNotGranted):
		return PolicyReasonAccessRevoked
	case errors.Is(err, ErrAIUnavailable), errors.Is(err, ErrActivationBlocked):
		return PolicyReasonAIDisabled
	case errors.Is(err, identity.ErrForbidden):
		return "permission_revoked"
	case errors.Is(err, ErrRunNotActive):
		return "run_not_active"
	default:
		return "authority_revoked"
	}
}

func (s *Service) failAutomaticBeforeExecution(ctx context.Context, req DelegationRequest, row approvalRow, errorCode, summary, auditOutcome, authMethod string, audit identity.AuditContext) (ToolCallResult, error) {
	now := s.now().UTC()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ToolCallResult{}, err
	}
	defer tx.Rollback()
	current, err := s.loadApprovalRowTx(ctx, tx, req.WorkspaceID, req.ConversationID, row.ID)
	if err != nil {
		return ToolCallResult{}, err
	}
	if current.Status != ApprovalStatusApproved || current.Decision != ApprovalDecisionAuto {
		tx.Rollback()
		existing, loadErr := s.loadToolCallByCallID(ctx, req.WorkspaceID, req.RunID, row.CallID)
		if loadErr != nil {
			return ToolCallResult{}, loadErr
		}
		return toolResultFromRow(existing), nil
	}
	result, err := s.exec(ctx, tx, `
		UPDATE ai_approvals SET status = ?, dispatch_state = ?, outcome = 'failed', outcome_state = ?,
			error_code = ?, finished_at = ?, updated_at = ?
		WHERE id = ? AND status = ? AND decision = ?
	`, ApprovalStatusFailed, DispatchStateRecorded, OutcomeKnown, errorCode, stamp(now), stamp(now), row.ID, ApprovalStatusApproved, ApprovalDecisionAuto)
	if err != nil {
		return ToolCallResult{}, err
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		return ToolCallResult{}, nil
	}
	if _, err := s.updateToolCallStatusFromTx(ctx, tx, row.ToolCallID, ToolStatusPending, ToolStatusFailed, summary, "", errorCode, now); err != nil {
		return ToolCallResult{}, err
	}
	if err := s.insertEventTx(ctx, tx, req.WorkspaceID, req.ConversationID, req.RunID, "approval.failed", approvalEventPayload(row, ApprovalStatusFailed, errorCode), now); err != nil {
		return ToolCallResult{}, err
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
		EventType: "assistant.approval.executed", ActorUserID: row.AuthorUserID, AuthMethod: authMethod,
		WorkspaceID: req.WorkspaceID, TargetType: "ai_approval", TargetKey: row.ID,
		Action: row.ToolName, Outcome: auditOutcome, RequestID: audit.RequestID, SourceAddress: audit.SourceAddress,
		Metadata: approvalAuditMetadata(row, map[string]any{
			"status": ApprovalStatusFailed, "decision": ApprovalDecisionAuto, "automatic": true,
			"outcome": "failed", "outcomeState": OutcomeKnown, "errorCode": errorCode,
		}),
		CreatedAt: now,
	}); err != nil {
		return ToolCallResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return ToolCallResult{}, err
	}
	return ToolCallResult{CallID: row.CallID, ToolName: row.ToolName, Status: ToolStatusFailed, Summary: summary, ErrorCode: errorCode}, nil
}

func (s *Service) cancelAutomaticBeforeExecution(ctx context.Context, req DelegationRequest, row approvalRow, reason, summary, authMethod string, audit identity.AuditContext) (ToolCallResult, error) {
	now := s.now().UTC()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ToolCallResult{}, err
	}
	defer tx.Rollback()
	current, err := s.loadApprovalRowTx(ctx, tx, req.WorkspaceID, req.ConversationID, row.ID)
	if err != nil {
		return ToolCallResult{}, err
	}
	if current.Status != ApprovalStatusApproved || current.Decision != ApprovalDecisionAuto {
		tx.Rollback()
		existing, loadErr := s.loadToolCallByCallID(ctx, req.WorkspaceID, req.RunID, row.CallID)
		if loadErr != nil {
			return ToolCallResult{}, loadErr
		}
		return toolResultFromRow(existing), nil
	}
	result, err := s.exec(ctx, tx, `
		UPDATE ai_approvals SET status = ?, dispatch_state = ?, outcome = '', outcome_state = ?,
			error_code = ?, finished_at = ?, updated_at = ?
		WHERE id = ? AND status = ? AND decision = ?
	`, ApprovalStatusCanceled, DispatchStateRecorded, OutcomeKnown, reason, stamp(now), stamp(now), row.ID, ApprovalStatusApproved, ApprovalDecisionAuto)
	if err != nil {
		return ToolCallResult{}, err
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		return ToolCallResult{}, nil
	}
	if _, err := s.updateToolCallStatusFromTx(ctx, tx, row.ToolCallID, ToolStatusPending, ToolStatusFailed, summary, "", reason, now); err != nil {
		return ToolCallResult{}, err
	}
	if err := s.auditApprovalCanceledTx(ctx, tx, row, ApprovalStatusCanceled, reason, row.AuthorUserID, authMethod, now); err != nil {
		return ToolCallResult{}, err
	}
	// Authority loss blocks further work and returns the conversation to the
	// safe Require approval mode; restored access never revives this action.
	if reason == PolicyReasonAutoRevoked || reason == PolicyReasonUnrestrictedRevoked || reason == PolicyReasonUnrestrictedSwitched || reason == PolicyReasonAccessRevoked || reason == PolicyReasonAIDisabled || reason == "permission_revoked" || reason == "authority_revoked" {
		mode := row.Mode
		if mode != ModeAuto && mode != ModeUnrestricted {
			mode = ModeAuto
		}
		if _, err := s.exec(ctx, tx, `
			UPDATE ai_conversations SET mode = ?, mode_reason = ?, updated_at = ?
			WHERE id = ? AND workspace_id = ? AND mode = ?
		`, ModeRequireApproval, reason, stamp(now), req.ConversationID, req.WorkspaceID, mode); err != nil {
			return ToolCallResult{}, err
		}
		var runStatus string
		var assistantMessageID int64
		err := s.queryRow(ctx, tx, `SELECT status, assistant_message_id FROM ai_runs WHERE id = ? AND workspace_id = ?`, req.RunID, req.WorkspaceID).Scan(&runStatus, &assistantMessageID)
		if err == nil && activeRunStatuses[runStatus] {
			if _, err := s.exec(ctx, tx, `UPDATE ai_runs SET status = ?, error_code = ?, provider_state = '', provider_state_key_version = 0, finished_at = ?, updated_at = ? WHERE id = ?`,
				RunStatusStopped, reason, stamp(now), stamp(now), req.RunID); err != nil {
				return ToolCallResult{}, err
			}
			if _, err := s.exec(ctx, tx, `UPDATE ai_messages SET status = ?, updated_at = ? WHERE id = ?`, "stopped", stamp(now), assistantMessageID); err != nil {
				return ToolCallResult{}, err
			}
			if err := s.revokeDelegationsTx(ctx, tx, req.RunID, now); err != nil {
				return ToolCallResult{}, err
			}
			if err := s.insertEventTx(ctx, tx, req.WorkspaceID, req.ConversationID, req.RunID, "run.status", map[string]any{
				"status": RunStatusStopped, "reason": reason, "undo": false,
			}, now); err != nil {
				return ToolCallResult{}, err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return ToolCallResult{}, err
	}
	return ToolCallResult{CallID: row.CallID, ToolName: row.ToolName, Status: ToolStatusFailed, Summary: summary, ErrorCode: reason}, nil
}

func (s *Service) dispatchAutomaticApproval(ctx context.Context, req DelegationRequest, approvalKey int64, initial verifiedContext, audit identity.AuditContext) (ToolCallResult, error) {
	req.Operation = OperationRunTool
	row, err := s.loadApprovalRow(ctx, req.WorkspaceID, req.ConversationID, approvalKey)
	if err != nil {
		return ToolCallResult{}, err
	}
	if row.Decision != ApprovalDecisionAuto || row.Status != ApprovalStatusApproved {
		if row.Status == ApprovalStatusDispatching {
			return ToolCallResult{CallID: row.CallID, ToolName: row.ToolName, Status: ToolStatusUnknown, Summary: "The action did not report a result; its outcome is unknown.", ErrorCode: "outcome_unknown"}, nil
		}
		existing, err := s.loadToolCallByCallID(ctx, req.WorkspaceID, req.RunID, row.CallID)
		if err != nil {
			return ToolCallResult{}, err
		}
		return toolResultFromRow(existing), nil
	}
	tool, found := s.registeredTool(row.ToolName)
	if !found || !tool.Writable() {
		return s.cancelAutomaticBeforeExecution(ctx, req, row, "tool_not_allowed", "The action was canceled before execution.", initial.principal.AuthMethod, audit)
	}
	authMethod := initial.principal.AuthMethod
	probe := identity.Principal{UserID: row.AuthorUserID, WorkspaceID: row.WorkspaceID, AuthMethod: authMethod}
	fresh, err := s.auth.AuthorizePrincipal(ctx, probe, req.WorkspaceID, tool.Permission)
	if err != nil {
		return s.cancelAutomaticBeforeExecution(ctx, req, row, autoAuthorityReason(err), "You no longer have authority to run this action.", authMethod, audit)
	}
	auto, err := s.settings.AutoFor(ctx, req.WorkspaceID, row.AuthorUserID, fresh.Role)
	if err != nil {
		return ToolCallResult{}, err
	}
	unrestricted, err := s.settings.UnrestrictedFor(ctx, req.WorkspaceID, row.AuthorUserID, fresh.Role)
	if err != nil {
		return ToolCallResult{}, err
	}
	var runMode, conversationMode string
	if err := s.queryRow(ctx, s.db, `SELECT mode FROM ai_runs WHERE id = ? AND workspace_id = ?`, req.RunID, req.WorkspaceID).Scan(&runMode); err != nil {
		return ToolCallResult{}, err
	}
	if err := s.queryRow(ctx, s.db, `SELECT mode FROM ai_conversations WHERE id = ? AND workspace_id = ?`, req.ConversationID, req.WorkspaceID).Scan(&conversationMode); err != nil {
		return ToolCallResult{}, err
	}
	if reason := automaticModeStopReason(row.Mode, runMode, conversationMode, auto, unrestricted); reason != "" {
		return s.cancelAutomaticBeforeExecution(ctx, req, row, reason, "The selected action mode is no longer available. The action was canceled before execution.", authMethod, audit)
	}
	if row.ExceptionUsed != 0 || row.Mode == ModeUnrestricted {
		decision, decisionErr := s.settings.ExceptionFor(ctx, req.WorkspaceID, row.AuthorUserID, fresh.Role, row.ToolName)
		if decisionErr != nil {
			return ToolCallResult{}, decisionErr
		}
		if !decision.Allowed || decision.GrantVersion != row.ExceptionGrantVersion || decision.CatalogVersion != row.ExceptionCatalogVersion {
			reason := decision.Reason
			if reason == "" {
				reason = "exception_stale"
			}
			return s.cancelAutomaticBeforeExecution(ctx, req, row, reason, "The approved exception is no longer active. The action was canceled before execution.", authMethod, audit)
		}
	}
	proposeCtx, proposeCancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	proposal, proposeErr := tool.Propose(proposeCtx, fresh, req.WorkspaceID, json.RawMessage(row.Arguments))
	proposeCancel()
	if proposeErr != nil {
		if errors.Is(proposeErr, identity.ErrForbidden) {
			return s.cancelAutomaticBeforeExecution(ctx, req, row, "permission_revoked", "You no longer have authority to run this action.", authMethod, audit)
		}
		return s.failAutomaticBeforeExecution(ctx, req, row, "record_unavailable", "The record is no longer available; nothing ran.", "failed", authMethod, audit)
	}
	if proposal.PreconditionHash != row.PreconditionHash {
		return s.failAutomaticBeforeExecution(ctx, req, row, "record_changed", "The record changed; nothing ran.", "failed", authMethod, audit)
	}
	now := s.now().UTC()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ToolCallResult{}, err
	}
	defer tx.Rollback()
	_, run, err := s.verifyDelegationTx(ctx, tx, req, initial.principal.Role, now)
	if err != nil {
		tx.Rollback()
		return s.cancelAutomaticBeforeExecution(ctx, req, row, autoAuthorityReason(err), "The action was canceled before execution.", authMethod, audit)
	}
	if run.Mode != row.Mode || (run.Mode != ModeAuto && run.Mode != ModeUnrestricted) {
		tx.Rollback()
		return s.cancelAutomaticBeforeExecution(ctx, req, row, PolicyReasonAutoRevoked, "The selected action mode is no longer available. The action was canceled before execution.", authMethod, audit)
	}
	var conversationModeTx string
	if err := s.queryRow(ctx, tx, `SELECT mode FROM ai_conversations WHERE id = ? AND workspace_id = ?`, req.ConversationID, req.WorkspaceID).Scan(&conversationModeTx); err != nil {
		return ToolCallResult{}, err
	}
	principal, err := s.auth.AuthorizePrincipalInTx(ctx, tx, identity.Principal{
		UserID: row.AuthorUserID, WorkspaceID: row.WorkspaceID, AuthMethod: authMethod,
	}, req.WorkspaceID, tool.Permission)
	if err != nil {
		tx.Rollback()
		return s.cancelAutomaticBeforeExecution(ctx, req, row, autoAuthorityReason(err), "You no longer have authority to run this action.", authMethod, audit)
	}
	auto, err = s.settings.AutoForTx(ctx, tx, req.WorkspaceID, row.AuthorUserID, principal.Role)
	if err != nil {
		return ToolCallResult{}, err
	}
	unrestricted, err = s.settings.UnrestrictedForTx(ctx, tx, req.WorkspaceID, row.AuthorUserID, principal.Role)
	if err != nil {
		return ToolCallResult{}, err
	}
	if reason := automaticModeStopReason(row.Mode, run.Mode, conversationModeTx, auto, unrestricted); reason != "" {
		tx.Rollback()
		return s.cancelAutomaticBeforeExecution(ctx, req, row, reason, "The selected action mode is no longer available. The action was canceled before execution.", authMethod, audit)
	}
	if row.ExceptionUsed != 0 || row.Mode == ModeUnrestricted {
		decision, decisionErr := s.settings.ExceptionForTx(ctx, tx, req.WorkspaceID, row.AuthorUserID, principal.Role, row.ToolName)
		if decisionErr != nil {
			return ToolCallResult{}, decisionErr
		}
		if !decision.Allowed || decision.GrantVersion != row.ExceptionGrantVersion || decision.CatalogVersion != row.ExceptionCatalogVersion {
			reason := decision.Reason
			if reason == "" {
				reason = "exception_stale"
			}
			tx.Rollback()
			return s.cancelAutomaticBeforeExecution(ctx, req, row, reason, "The approved exception is no longer active. The action was canceled before execution.", authMethod, audit)
		}
	}
	if workspacetools.ValidateArguments(tool, json.RawMessage(row.Arguments)) != nil {
		tx.Rollback()
		return s.failAutomaticBeforeExecution(ctx, req, row, "invalid_arguments", "The change was invalid; nothing ran.", "failed", authMethod, audit)
	}
	current, err := s.loadApprovalRowTx(ctx, tx, req.WorkspaceID, req.ConversationID, approvalKey)
	if err != nil {
		return ToolCallResult{}, err
	}
	if current.Status != ApprovalStatusApproved || current.Decision != ApprovalDecisionAuto || current.DispatchState != DispatchStatePrepared {
		tx.Rollback()
		existing, loadErr := s.loadToolCallByCallID(ctx, req.WorkspaceID, req.RunID, row.CallID)
		if loadErr != nil {
			return ToolCallResult{CallID: row.CallID, ToolName: row.ToolName, Status: ToolStatusUnknown, Summary: "The action did not report a result; its outcome is unknown.", ErrorCode: "outcome_unknown"}, nil
		}
		return toolResultFromRow(existing), nil
	}
	if current.Arguments != row.Arguments {
		tx.Rollback()
		return s.failAutomaticBeforeExecution(ctx, req, row, "arguments_changed", "The proposed change no longer matches; nothing ran.", "failed", authMethod, audit)
	}
	result, err := s.exec(ctx, tx, `
		UPDATE ai_approvals SET status = ?, dispatch_state = ?, updated_at = ?
		WHERE id = ? AND status = ? AND decision = ? AND dispatch_state = ?
	`, ApprovalStatusDispatching, DispatchStateExecuting, stamp(now), current.ID, ApprovalStatusApproved, ApprovalDecisionAuto, DispatchStatePrepared)
	if err != nil {
		return ToolCallResult{}, err
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		tx.Rollback()
		existing, loadErr := s.loadToolCallByCallID(ctx, req.WorkspaceID, req.RunID, row.CallID)
		if loadErr == nil && existing.Status != ToolStatusPending {
			return toolResultFromRow(existing), nil
		}
		return ToolCallResult{CallID: row.CallID, ToolName: row.ToolName, Status: ToolStatusUnknown, Summary: "The action did not report a result; its outcome is unknown.", ErrorCode: "outcome_unknown"}, nil
	}
	if err := tx.Commit(); err != nil {
		return ToolCallResult{}, err
	}
	row.Status, row.DispatchState = ApprovalStatusDispatching, DispatchStateExecuting
	execCtx, execCancel := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	toolResult, execErr := executeAssistantTool(execCtx, tool, principal, req.WorkspaceID, json.RawMessage(row.Arguments))
	execCancel()

	recordNow := s.now().UTC()
	outcomeStatus := ApprovalStatusCompleted
	auditOutcome := "success"
	eventType := "approval.completed"
	errorCode := ""
	outcomeState := OutcomeKnown
	outcome := "succeeded"
	summary := strings.TrimSpace(toolResult.Summary)
	if summary == "" {
		summary = "The change completed."
	}
	detail := ""
	toolStatus := ToolStatusCompleted
	var output json.RawMessage
	stopRun := false
	runUnknown := false
	switch {
	case execErr == nil:
		if encoded, err := json.Marshal(toolResult.Output); err == nil && len(encoded) > 0 {
			if len(encoded) > maxToolOutputBytes {
				encoded, _ = json.Marshal(map[string]any{"truncated": true, "summary": summary})
			}
			detail = string(encoded)
			output = json.RawMessage(encoded)
		}
	case errors.Is(execErr, workspacetools.ErrPreconditionFailed):
		outcomeStatus = ApprovalStatusFailed
		auditOutcome = "failed"
		eventType = "approval.failed"
		errorCode = "record_changed"
		outcome = "failed"
		summary = "The record changed; nothing ran."
		toolStatus = ToolStatusFailed
	case errors.Is(execErr, workspacetools.ErrOutcomeUnknown), errors.Is(execErr, context.DeadlineExceeded), errors.Is(execErr, context.Canceled):
		outcomeStatus = ApprovalStatusUnknown
		auditOutcome = "unknown"
		eventType = "approval.unknown"
		errorCode = "tool_outcome_unknown"
		outcomeState = OutcomeUnknown
		outcome = "unknown"
		summary = "The action did not report a result; its outcome is unknown."
		toolStatus = ToolStatusUnknown
		runUnknown = true
	case errors.Is(execErr, identity.ErrForbidden):
		outcomeStatus = ApprovalStatusFailed
		auditOutcome = "denied"
		eventType = "approval.failed"
		errorCode = "denied"
		outcome = "failed"
		summary = "You no longer have access to perform this change."
		toolStatus = ToolStatusFailed
		stopRun = true
	case errors.Is(execErr, workspacetools.ErrNotFound):
		outcomeStatus = ApprovalStatusFailed
		auditOutcome = "failed"
		eventType = "approval.failed"
		errorCode = "not_found"
		outcome = "failed"
		summary = "The target record was not found."
		toolStatus = ToolStatusFailed
	case errors.Is(execErr, workspacetools.ErrInvalidArguments):
		outcomeStatus = ApprovalStatusFailed
		auditOutcome = "failed"
		eventType = "approval.failed"
		errorCode = "invalid_arguments"
		outcome = "failed"
		summary = "The change was invalid; nothing ran."
		toolStatus = ToolStatusFailed
	default:
		outcomeStatus = ApprovalStatusFailed
		auditOutcome = "failed"
		eventType = "approval.failed"
		errorCode = "failed"
		outcome = "failed"
		summary = "The change could not be completed."
		toolStatus = ToolStatusFailed
	}

	recordCtx, recordCancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer recordCancel()
	outcomeTx, err := s.db.BeginTx(recordCtx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ToolCallResult{}, err
	}
	defer outcomeTx.Rollback()
	result, err = s.exec(recordCtx, outcomeTx, `
		UPDATE ai_approvals SET status = ?, dispatch_state = ?, outcome = ?, outcome_state = ?, error_code = ?,
			finished_at = ?, updated_at = ?
		WHERE id = ? AND status = ?
	`, outcomeStatus, DispatchStateRecorded, outcome, outcomeState, errorCode, stamp(recordNow), stamp(recordNow), row.ID, ApprovalStatusDispatching)
	if err != nil {
		return ToolCallResult{}, err
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		return ToolCallResult{CallID: row.CallID, ToolName: row.ToolName, Status: ToolStatusUnknown, Summary: "The action did not report a result; its outcome is unknown.", ErrorCode: "outcome_unknown"}, nil
	}
	if _, err := s.updateToolCallStatusFromTx(recordCtx, outcomeTx, row.ToolCallID, ToolStatusPending, toolStatus, summary, detail, errorCode, recordNow); err != nil {
		return ToolCallResult{}, err
	}
	row.Status, row.Outcome, row.OutcomeState, row.ErrorCode = outcomeStatus, outcome, outcomeState, errorCode
	if err := s.insertEventTx(recordCtx, outcomeTx, req.WorkspaceID, req.ConversationID, row.RunID, eventType, approvalEventPayload(row, outcomeStatus, errorCode), recordNow); err != nil {
		return ToolCallResult{}, err
	}
	if _, err := s.exec(recordCtx, outcomeTx, `UPDATE ai_conversations SET updated_at = ?, last_activity_at = ? WHERE id = ?`,
		stamp(recordNow), stamp(recordNow), req.ConversationID); err != nil {
		return ToolCallResult{}, err
	}
	switch {
	case runUnknown:
		if _, err := s.exec(recordCtx, outcomeTx, `
			UPDATE ai_runs SET status = ?, error_code = ?, outcome_state = ?, budget_state = ?, provider_state = '', provider_state_key_version = 0, finished_at = ?, updated_at = ?
			WHERE id = ?
		`, RunStatusOutcomeUnknown, "approval_outcome_unknown", OutcomeUnknown, BudgetHeld, stamp(recordNow), stamp(recordNow), req.RunID); err != nil {
			return ToolCallResult{}, err
		}
		if _, err := s.exec(recordCtx, outcomeTx, `UPDATE ai_messages SET status = ?, updated_at = ? WHERE conversation_id = ? AND workspace_id = ? AND role = 'assistant' AND status = 'generating'`,
			"outcome_unknown", stamp(recordNow), req.ConversationID, req.WorkspaceID); err != nil {
			return ToolCallResult{}, err
		}
		if err := s.insertEventTx(recordCtx, outcomeTx, req.WorkspaceID, req.ConversationID, req.RunID, "run.status", map[string]any{
			"status": RunStatusOutcomeUnknown, "error": "approval_outcome_unknown", "reason": "automatic_outcome_unknown", "outcome": outcome,
		}, recordNow); err != nil {
			return ToolCallResult{}, err
		}
	case stopRun:
		if _, err := s.exec(recordCtx, outcomeTx, `
			UPDATE ai_runs SET status = ?, error_code = ?, provider_state = '', provider_state_key_version = 0, finished_at = ?, updated_at = ? WHERE id = ?
		`, RunStatusStopped, "permission_revoked", stamp(recordNow), stamp(recordNow), req.RunID); err != nil {
			return ToolCallResult{}, err
		}
		if _, err := s.exec(recordCtx, outcomeTx, `UPDATE ai_messages SET status = ?, updated_at = ? WHERE conversation_id = ? AND workspace_id = ? AND role = 'assistant' AND status = 'generating'`,
			"stopped", stamp(recordNow), req.ConversationID, req.WorkspaceID); err != nil {
			return ToolCallResult{}, err
		}
		if err := s.revokeDelegationsTx(recordCtx, outcomeTx, req.RunID, recordNow); err != nil {
			return ToolCallResult{}, err
		}
		if err := s.insertEventTx(recordCtx, outcomeTx, req.WorkspaceID, req.ConversationID, req.RunID, "run.status", map[string]any{
			"status": RunStatusStopped, "reason": "permission_revoked", "undo": false,
		}, recordNow); err != nil {
			return ToolCallResult{}, err
		}
	default:
		if _, err := s.exec(recordCtx, outcomeTx, `UPDATE ai_runs SET updated_at = ? WHERE id = ?`, stamp(recordNow), req.RunID); err != nil {
			return ToolCallResult{}, err
		}
	}
	if err := s.auth.RecordAuditInTx(recordCtx, outcomeTx, identity.AuditEvent{
		EventType: "assistant.approval.executed", ActorUserID: row.AuthorUserID, AuthMethod: principal.AuthMethod,
		WorkspaceID: req.WorkspaceID, TargetType: "ai_approval", TargetKey: row.ID,
		Action: row.ToolName, Outcome: auditOutcome, RequestID: audit.RequestID, SourceAddress: audit.SourceAddress,
		Metadata: approvalAuditMetadata(row, map[string]any{
			"status": outcomeStatus, "decision": ApprovalDecisionAuto, "automatic": true,
			"outcome": outcome, "outcomeState": outcomeState, "errorCode": errorCode,
		}),
		CreatedAt: recordNow,
	}); err != nil {
		return ToolCallResult{}, err
	}
	if err := outcomeTx.Commit(); err != nil {
		return ToolCallResult{}, err
	}
	resultErrorCode := errorCode
	if toolStatus == ToolStatusUnknown && resultErrorCode == "tool_outcome_unknown" {
		resultErrorCode = "outcome_unknown"
	}
	return ToolCallResult{CallID: row.CallID, ToolName: row.ToolName, Status: toolStatus, Summary: summary, ErrorCode: resultErrorCode, Output: output}, nil
}

func canonicalJSON(raw string) (string, bool) {
	var value any
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		return "", false
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", false
	}
	return string(encoded), true
}
