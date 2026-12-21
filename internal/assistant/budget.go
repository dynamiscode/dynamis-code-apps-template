package assistant

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/workspaceai"
)

func validModelRequestKey(runID int64, requestKey string) bool {
	prefix := fmt.Sprintf("run:%d:request:", runID)
	if !strings.HasPrefix(requestKey, prefix) {
		return false
	}
	sequence, err := strconv.Atoi(strings.TrimPrefix(requestKey, prefix))
	return err == nil && sequence > 0 && sequence <= 64
}

// WorkerReserveModelRequest reserves a worst-case charge for one additional
// model request in an active run before the worker receives provider
// credentials. Identical retries return the same held reservation; a changed
// request identity or any non-held reservation fails closed.
func (s *Service) WorkerReserveModelRequest(ctx context.Context, req DelegationRequest, requestKey string, promptBytes int64, audit identity.AuditContext) (WorkerProviderConfig, error) {
	req.Operation = OperationBudgetReserve
	requestKey = strings.TrimSpace(requestKey)
	if !validModelRequestKey(req.RunID, requestKey) || promptBytes < 0 {
		return WorkerProviderConfig{}, &workspaceai.BudgetError{Code: "budget_invalid", Scope: workspaceai.BudgetScopeModel}
	}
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
	delegation, run, err := s.verifyDelegationTx(ctx, tx, req, verified.principal.Role, now)
	if err != nil {
		tx.Rollback()
		s.pauseIfAuthorityError(ctx, req, err)
		return WorkerProviderConfig{}, err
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
	reservation, err := s.settings.ReserveBudgetTx(ctx, tx, req.WorkspaceID, delegation.UserID, run.ID, requestKey,
		run.ProviderModel, promptBytes, verified.principal, audit, now)
	if err != nil {
		return WorkerProviderConfig{}, err
	}
	if reservation.Status != workspaceai.BudgetStatusHeld {
		return WorkerProviderConfig{}, workspaceai.ErrBudgetClosed
	}
	if err := tx.Commit(); err != nil {
		return WorkerProviderConfig{}, err
	}
	return WorkerProviderConfig{
		Provider: runtime.Provider, Model: runtime.Model, ReasoningLevel: runtime.ReasoningLevel,
		APIKey: runtime.APIKey, BaseURL: runtime.BaseURL, Endpoint: runtime.Endpoint, Region: runtime.Region,
		Deployment: runtime.Deployment, AccessKeyID: runtime.AccessKeyID, SecretAccessKey: runtime.SecretAccessKey,
		TraitsKnown: runtime.TraitsKnown, Tools: runtime.Tools, Vision: runtime.Vision, StructuredOutput: runtime.StructuredOutput,
		MaxOutputTokens: int(reservation.MaxOutputTokens), RequestKey: requestKey,
	}, nil
}

// WorkerSettleModelRequest records an authoritative outcome for one model
// request. It accepts a previously issued delegation secret even after the run
// is stopped or the delegation was revoked so delayed provider usage is still
// reconciled; unknown outcomes keep quota held.
func (s *Service) WorkerSettleModelRequest(ctx context.Context, req DelegationRequest, requestKey string, settlement workspaceai.BudgetSettlement) error {
	req.Operation = OperationBudgetSettle
	requestKey = strings.TrimSpace(requestKey)
	if strings.TrimSpace(req.Secret) == "" || req.WorkspaceID <= 0 || req.ConversationID <= 0 || req.RunID <= 0 || !validModelRequestKey(req.RunID, requestKey) {
		return ErrDelegationInvalid
	}
	now := s.now().UTC()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	row, err := s.lookupDelegation(ctx, tx, req.Secret)
	if err != nil {
		return err
	}
	if row.WorkspaceID != req.WorkspaceID || row.ConversationID != req.ConversationID || row.RunID != req.RunID {
		return ErrDelegationInvalid
	}
	if !containsOperation(row.allowed(), OperationBudgetSettle) {
		return ErrOperationNotAllowed
	}
	var authorID int64
	err = s.queryRow(ctx, tx, `SELECT author_user_id FROM ai_runs WHERE id = ? AND workspace_id = ? AND conversation_id = ?`,
		req.RunID, req.WorkspaceID, req.ConversationID).Scan(&authorID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && authorID != int64(row.UserID)) {
		return ErrDelegationInvalid
	}
	if err != nil {
		return err
	}
	actor := identity.Principal{UserID: row.UserID, WorkspaceID: req.WorkspaceID, AuthMethod: "assistant_worker"}
	if _, err := s.settings.SettleBudgetTx(ctx, tx, req.WorkspaceID, requestKey, req.RunID, settlement, actor, identity.AuditContext{}, now); err != nil {
		return err
	}
	return tx.Commit()
}

// ReconcileBudget exposes the documented owner-only reconciliation path for
// held or unknown charges and billing corrections.
func (s *Service) ReconcileBudget(ctx context.Context, actor identity.Principal, session identity.Session, workspaceID identity.WorkspaceID, input workspaceai.BudgetReconciliationInput, audit identity.AuditContext) (workspaceai.BudgetReservation, error) {
	principal, err := s.authorizeMember(ctx, actor, session, workspaceID)
	if err != nil {
		return workspaceai.BudgetReservation{}, err
	}
	if principal.Role != identity.Owner {
		return workspaceai.BudgetReservation{}, identity.ErrForbidden
	}
	return s.settings.ReconcileBudget(ctx, principal, workspaceID, input, audit)
}

var _ = time.Second
