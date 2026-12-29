package assistant

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/id"
	"example.com/dynamis-code/apps-template/internal/workspaceai"
	"example.com/dynamis-code/apps-template/internal/workspacetools"
)

const (
	maxContentBytes       = 32 * 1024
	maxAssistantBytes     = 1 << 20
	maxClientRequestIDLen = 128
	maxTitleRunes         = 80
	defaultListLimit      = 20
	maxListLimit          = 100
	maxListPage           = 10000
	maxSearchRunes        = 200
)

var activeRunStatuses = map[string]bool{
	RunStatusConnecting: true, RunStatusGenerating: true, RunStatusReconnecting: true,
}

var conversationActiveRunStatuses = map[string]bool{
	RunStatusConnecting: true, RunStatusGenerating: true, RunStatusReconnecting: true, RunStatusAwaitingApproval: true,
}

// DispatchRequest contains only opaque identifiers plus the one-time delegation
// secret delivered over the private service boundary. It must never be put in
// Temporal workflow history.
type DispatchRequest struct {
	WorkspaceID      identity.WorkspaceID
	ConversationID   int64
	RunID            int64
	StartIntentID    string
	DelegationSecret string
}

type Dispatcher interface {
	Dispatch(ctx context.Context, request DispatchRequest) error
	Cancel(ctx context.Context, workspaceID identity.WorkspaceID, runID int64) error
}

// ReferenceResolver resolves compact references against current workspace
// authorization. Implementations return safe unavailable results per target.
type ReferenceResolver interface {
	Resolve(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, refs []ReferenceInput) ([]ResolvedReference, error)
}

type Service struct {
	db               *sql.DB
	driver           config.DatabaseDriver
	auth             *identity.Service
	settings         *workspaceai.Service
	dispatcher       Dispatcher
	references       ReferenceResolver
	tools            []workspacetools.Tool
	now              func() time.Time
	restoreRequired  bool
	restoreTokenHash string
}

type Option func(*Service)

func WithDispatcher(dispatcher Dispatcher) Option {
	return func(s *Service) { s.dispatcher = dispatcher }
}

func WithReferenceResolver(resolver ReferenceResolver) Option {
	return func(s *Service) { s.references = resolver }
}

// SetReferenceResolver attaches the optional cross-capability resolver after
// composition; references are always resolved again at use.
func (s *Service) SetReferenceResolver(resolver ReferenceResolver) {
	s.references = resolver
}

func WithClock(now func() time.Time) Option {
	return func(s *Service) { s.now = now }
}

// WithRestoreReplay configures the restore-time gate. When required, AI and
// private conversations stay unavailable until ReplayTombstones proves replay
// with the matching token on this restored database.
func WithRestoreReplay(required bool, token string) Option {
	return func(s *Service) {
		s.restoreRequired = required
		s.restoreTokenHash = ""
		if required && strings.TrimSpace(token) != "" {
			s.restoreTokenHash = hashSecret(strings.TrimSpace(token))
		}
	}
}

func NewService(db *sql.DB, driver config.DatabaseDriver, auth *identity.Service, settings *workspaceai.Service, opts ...Option) *Service {
	s := &Service{db: db, driver: driver, auth: auth, settings: settings, now: time.Now}
	for _, opt := range opts {
		opt(s)
	}
	if settings != nil {
		settings.SetDisableHook(s.cancelPendingForWorkspaceTx)
	}
	if auth != nil {
		auth.SetMembershipRevokedHook(s.membershipRemovedTx)
		auth.SetMembershipRevokedEffect(s.membershipRemovedEffect)
		auth.SetWorkspaceDeletedHook(s.workspaceDeletedTx)
		auth.SetWorkspaceCleanupCheck(s.workspaceCleanupCheckTx)
		auth.SetWorkspaceDeletedEffect(s.reconcileWorkspaceAfterCommit)
	}
	return s
}

func (s *Service) Context(ctx context.Context, actor identity.Principal, session identity.Session, workspaceID identity.WorkspaceID) (Context, error) {
	principal, err := s.authorizeMember(ctx, actor, session, workspaceID)
	if err != nil {
		return Context{}, err
	}
	if unresolved, err := s.recoveryUnresolved(ctx); err != nil {
		return Context{}, err
	} else if unresolved {
		return Context{
			Available: true, CanUse: false, Models: []workspaceai.ModelOption{},
			ModelState: ModelStateUnavailable, Mode: ModeRequireApproval,
			Status: workspaceai.StatusUnavailable, ActivationGateOpen: s.settings.ActivationGateOpen(),
			Reason: RecoveryReasonRestore,
		}, nil
	}
	policy, err := s.settings.PolicyFor(ctx, workspaceID)
	if err != nil {
		return Context{}, err
	}
	access, err := s.settings.AccessFor(ctx, workspaceID, actor.UserID, principal.Role)
	if err != nil {
		return Context{}, err
	}
	result := Context{
		Available: true, Models: []workspaceai.ModelOption{}, ModelState: ModelStateUnavailable,
		Mode: ModeRequireApproval, Status: policy.Status, ActivationGateOpen: policy.ActivationGateOpen,
	}
	if !access.Allowed {
		result.Reason = "access_denied"
		result.UnrestrictedReason = "access_denied"
		return result, nil
	}
	auto, err := s.settings.AutoFor(ctx, workspaceID, actor.UserID, principal.Role)
	if err != nil {
		return Context{}, err
	}
	result.AutoAllowed = auto.Allowed
	if !auto.Allowed {
		result.AutoReason = "auto_not_granted"
	}
	unrestricted, err := s.settings.UnrestrictedFor(ctx, workspaceID, actor.UserID, principal.Role)
	if err != nil {
		return Context{}, err
	}
	result.UnrestrictedAllowed = unrestricted.Allowed
	if !unrestricted.Allowed {
		if !auto.Allowed {
			result.UnrestrictedReason = "auto_not_granted"
		} else {
			result.UnrestrictedReason = "unrestricted_not_granted"
		}
	} else {
		scope, scopeErr := s.settings.ExceptionScope(ctx, workspaceID, actor.UserID, principal.Role)
		if scopeErr != nil {
			return Context{}, scopeErr
		}
		for _, entry := range scope {
			result.ExceptionScope = append(result.ExceptionScope, ExceptionScopeEntry{
				Action: entry.Action, Title: entry.Title,
				RiskClass: entry.RiskClass, RiskCategory: entry.RiskCategory,
			})
		}
	}
	if policy.Configured {
		result.Provider = policy.Provider
		result.Models = append([]workspaceai.ModelOption{}, policy.Models...)
		for i := range result.Models {
			provider := modelProvider(policy, result.Models[i])
			status, statusErr := s.settings.ProviderPrivacyStatus(ctx, workspaceID, provider, result.Models[i].Model)
			if statusErr != nil {
				return Context{}, statusErr
			}
			result.Models[i].PrivacyStatus = status
		}
	}
	result.CanUse = policy.Enabled && policy.Status == workspaceai.StatusEnabled && policy.ActivationGateOpen
	model, reasoning, state, selectionErr := s.effectiveUserSelectionTx(ctx, s.db, workspaceID, actor.UserID, policy)
	if selectionErr == nil {
		result.Model = model
		result.ReasoningLevel = reasoning
		result.ModelState = state
	}
	if !result.CanUse {
		result.Reason = policyReason(policy)
	}
	if access.Allowed && policy.Configured {
		usage, usageErr := s.settings.BudgetUsageFor(ctx, workspaceID, actor.UserID, s.now())
		if usageErr != nil {
			return Context{}, usageErr
		}
		result.Budget = &usage
	}
	return result, nil
}

func normalizeListInput(input ListConversationsInput) (string, int, int, error) {
	search := strings.TrimSpace(input.Search)
	if utf8.RuneCountInString(search) > maxSearchRunes {
		return "", 0, 0, &InvalidError{Fields: map[string]string{"q": "The search is too long."}}
	}
	page := input.Page
	if page == 0 {
		page = 1
	}
	if page < 1 || page > maxListPage {
		return "", 0, 0, &InvalidError{Fields: map[string]string{"page": "The page is invalid."}}
	}
	limit := input.Limit
	if limit == 0 {
		limit = defaultListLimit
	}
	if limit < 1 || limit > maxListLimit {
		return "", 0, 0, &InvalidError{Fields: map[string]string{"limit": "The page size is invalid."}}
	}
	return search, page, limit, nil
}

func (s *Service) ListConversations(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input ListConversationsInput) (ConversationList, error) {
	if err := s.recoveryBlocked(ctx); err != nil {
		return ConversationList{}, err
	}
	search, page, limit, err := normalizeListInput(input)
	if err != nil {
		return ConversationList{}, err
	}
	principal, err := s.auth.Authorize(ctx, actor.UserID, workspaceID, identity.WorkspaceRead)
	if err != nil {
		return ConversationList{}, err
	}
	policy, err := s.settings.PolicyFor(ctx, workspaceID)
	if err != nil {
		return ConversationList{}, err
	}
	access, err := s.settings.AccessFor(ctx, workspaceID, actor.UserID, principal.Role)
	if err != nil {
		return ConversationList{}, err
	}
	auto, err := s.settings.AutoFor(ctx, workspaceID, actor.UserID, principal.Role)
	if err != nil {
		return ConversationList{}, err
	}
	unrestricted, err := s.settings.UnrestrictedFor(ctx, workspaceID, actor.UserID, principal.Role)
	if err != nil {
		return ConversationList{}, err
	}
	where := `workspace_id = ? AND author_user_id = ? AND deletion_state <> ?`
	args := []any{workspaceID, actor.UserID, DeletionStateDeleted}
	if search != "" {
		// Pending-deletion titles are not searchable or disclosed.
		where += ` AND deletion_state = ? AND LOWER(title) LIKE ? ESCAPE '!'`
		args = append(args, DeletionStateActive, "%"+escapeLike(strings.ToLower(search))+"%")
	}
	var total int
	if err := s.queryRow(ctx, s.db, `SELECT COUNT(*) FROM ai_conversations WHERE `+where, args...).Scan(&total); err != nil {
		return ConversationList{}, err
	}
	rows, err := s.db.QueryContext(ctx, s.bind(`
		SELECT id, title, mode, mode_reason, model, reasoning_level, deletion_state, created_at, updated_at, last_activity_at
		FROM ai_conversations
		WHERE `+where+`
		ORDER BY last_activity_at DESC, id DESC
		LIMIT ? OFFSET ?
	`), append(append([]any{}, args...), limit, (page-1)*limit)...)
	if err != nil {
		return ConversationList{}, err
	}
	type listedRow struct {
		key     int64
		summary ConversationSummary
	}
	listed := make([]listedRow, 0)
	for rows.Next() {
		var key int64
		var title, mode, modeReason, model, reasoning, deletionState, createdAt, updatedAt, lastActivity string
		if err := rows.Scan(&key, &title, &mode, &modeReason, &model, &reasoning, &deletionState, &createdAt, &updatedAt, &lastActivity); err != nil {
			rows.Close()
			return ConversationList{}, err
		}
		summary := ConversationSummary{
			ID: ConversationIDString(key), Title: title, Mode: mode, ModeReason: modeReason, Model: model,
			ReasoningLevel: reasoning, ModelState: ModelStateUnavailable, DeletionState: deletionState,
			CreatedAt: createdAt, UpdatedAt: updatedAt, LastActivityAt: lastActivity,
		}
		sanitizeConversationSelection(&summary, access, policy)
		sanitizeConversationMode(&summary, auto, unrestricted)
		if deletionState != DeletionStateActive {
			summary.Title = ""
			summary.Model = ""
			summary.ReasoningLevel = ""
			summary.ModelState = ModelStateUnavailable
			summary.ActiveRunID = ""
			summary.ActiveStatus = ""
			summary.RunStatus = ""
		}
		listed = append(listed, listedRow{key: key, summary: summary})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return ConversationList{}, err
	}
	if err := rows.Close(); err != nil {
		return ConversationList{}, err
	}
	summaries := make([]ConversationSummary, 0, len(listed))
	for _, item := range listed {
		summary := item.summary
		runID, status, found, err := s.latestRun(ctx, workspaceID, item.key, actor.UserID)
		if err != nil {
			return ConversationList{}, err
		}
		if found {
			summary.RunStatus = status
			if activeRunStatuses[status] {
				summary.ActiveRunID = RunIDString(runID)
				summary.ActiveStatus = status
			}
		}
		summaries = append(summaries, summary)
	}
	return ConversationList{Conversations: summaries, Total: total, Page: page, Limit: limit}, nil
}

func escapeLike(value string) string {
	var b strings.Builder
	for _, r := range value {
		switch r {
		case '!', '%', '_':
			b.WriteRune('!')
		}
		b.WriteRune(r)
	}
	return b.String()
}

func (s *Service) RenameConversation(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, conversationKey int64, input RenameConversationInput, audit identity.AuditContext) (ConversationSummary, error) {
	if err := s.recoveryBlocked(ctx); err != nil {
		return ConversationSummary{}, err
	}
	principal, err := s.auth.Authorize(ctx, actor.UserID, workspaceID, identity.WorkspaceRead)
	if err != nil {
		return ConversationSummary{}, err
	}
	title := strings.TrimSpace(input.Title)
	if title == "" || utf8.RuneCountInString(title) > maxTitleRunes || len(title) > 512 || !validUnicode(title) ||
		strings.ContainsFunc(title, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		return ConversationSummary{}, &InvalidError{Fields: map[string]string{"title": "Enter a title between 1 and 80 characters."}}
	}
	now := s.now().UTC()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ConversationSummary{}, err
	}
	defer tx.Rollback()
	if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, principal, workspaceID, identity.WorkspaceRead); err != nil {
		return ConversationSummary{}, err
	}
	result, err := s.exec(ctx, tx, `
		UPDATE ai_conversations SET title = ?, updated_at = ?
		WHERE id = ? AND workspace_id = ? AND author_user_id = ? AND deletion_state = ?
	`, title, stamp(now), conversationKey, workspaceID, actor.UserID, DeletionStateActive)
	if err != nil {
		return ConversationSummary{}, err
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		return ConversationSummary{}, ErrConversationNotFound
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
		EventType: "assistant.conversation.renamed", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod,
		WorkspaceID: workspaceID, TargetType: "ai_conversation", TargetKey: conversationKey,
		Action: "assistant.conversation.rename", Outcome: "success", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress,
		Metadata:  auditMetadata(map[string]any{"conversationId": conversationKey}),
		CreatedAt: now,
	}); err != nil {
		return ConversationSummary{}, err
	}
	if err := tx.Commit(); err != nil {
		return ConversationSummary{}, err
	}
	return s.conversationSummary(ctx, s.db, workspaceID, actor.UserID, conversationKey)
}

func (s *Service) conversationSummary(ctx context.Context, queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, workspaceID identity.WorkspaceID, userID identity.UserID, conversationKey int64) (ConversationSummary, error) {
	var title, mode, modeReason, model, reasoning, deletionState, createdAt, updatedAt, lastActivity string
	err := s.queryRowQ(ctx, queryer, `
		SELECT title, mode, mode_reason, model, reasoning_level, deletion_state, created_at, updated_at, last_activity_at
		FROM ai_conversations WHERE id = ? AND workspace_id = ? AND author_user_id = ?
	`, conversationKey, workspaceID, userID).Scan(&title, &mode, &modeReason, &model, &reasoning, &deletionState, &createdAt, &updatedAt, &lastActivity)
	if errors.Is(err, sql.ErrNoRows) {
		return ConversationSummary{}, ErrConversationNotFound
	}
	if err != nil {
		return ConversationSummary{}, err
	}
	summary := ConversationSummary{
		ID: ConversationIDString(conversationKey), Title: title, Mode: mode, ModeReason: modeReason, Model: model,
		ReasoningLevel: reasoning, ModelState: ModelStateUnavailable, DeletionState: deletionState,
		CreatedAt: createdAt, UpdatedAt: updatedAt, LastActivityAt: lastActivity,
	}
	policy, err := s.settings.PolicyFor(ctx, workspaceID)
	if err != nil {
		return ConversationSummary{}, err
	}
	var roleText string
	_ = s.queryRowQ(ctx, queryer, `SELECT role FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, workspaceID, userID).Scan(&roleText)
	access := workspaceai.AccessDecision{Allowed: false, Source: workspaceai.AccessSourceNone}
	auto := workspaceai.AutoDecision{Allowed: false, Source: workspaceai.AccessSourceNone}
	unrestricted := workspaceai.UnrestrictedDecision{Allowed: false, Source: workspaceai.AccessSourceNone}
	if roleText != "" {
		access, err = s.settings.AccessFor(ctx, workspaceID, userID, identity.Role(roleText))
		if err != nil {
			return ConversationSummary{}, err
		}
		auto, err = s.settings.AutoFor(ctx, workspaceID, userID, identity.Role(roleText))
		if err != nil {
			return ConversationSummary{}, err
		}
		unrestricted, err = s.settings.UnrestrictedFor(ctx, workspaceID, userID, identity.Role(roleText))
		if err != nil {
			return ConversationSummary{}, err
		}
	}
	sanitizeConversationSelection(&summary, access, policy)
	sanitizeConversationMode(&summary, auto, unrestricted)
	runID, status, found, err := s.latestRunQuery(ctx, queryer, workspaceID, conversationKey, userID)
	if err != nil {
		return ConversationSummary{}, err
	}
	if found {
		summary.RunStatus = status
		if activeRunStatuses[status] {
			summary.ActiveRunID = RunIDString(runID)
			summary.ActiveStatus = status
		}
	}
	return summary, nil
}

func (s *Service) DeleteConversation(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, conversationKey int64, audit identity.AuditContext) (ConversationDeletion, error) {
	if err := s.recoveryBlocked(ctx); err != nil {
		return ConversationDeletion{}, err
	}
	principal, err := s.auth.Authorize(ctx, actor.UserID, workspaceID, identity.WorkspaceRead)
	if err != nil {
		return ConversationDeletion{}, err
	}
	now := s.now().UTC()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ConversationDeletion{}, err
	}
	defer tx.Rollback()
	if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, principal, workspaceID, identity.WorkspaceRead); err != nil {
		return ConversationDeletion{}, err
	}
	var deletionState string
	var authorID identity.UserID
	err = s.queryRow(ctx, tx, `
		SELECT deletion_state, author_user_id FROM ai_conversations
		WHERE id = ? AND workspace_id = ? AND author_user_id = ?
	`, conversationKey, workspaceID, actor.UserID).Scan(&deletionState, &authorID)
	if errors.Is(err, sql.ErrNoRows) {
		return ConversationDeletion{}, ErrConversationNotFound
	}
	if err != nil {
		return ConversationDeletion{}, err
	}
	result := ConversationDeletion{ID: ConversationIDString(conversationKey)}
	if deletionState == DeletionStateDeleted {
		if err := s.ensureDeletedTombstoneTx(ctx, tx, workspaceID, conversationKey, now); err != nil {
			return ConversationDeletion{}, err
		}
		if err := tx.Commit(); err != nil {
			return ConversationDeletion{}, err
		}
		result.DeletionState = DeletionStateDeleted
		return result, nil
	}
	wasActive := deletionState == DeletionStateActive
	tombstone, err := s.ensureTombstoneTx(ctx, tx, workspaceID, conversationKey, DeletionReasonUser, now)
	if err != nil {
		return ConversationDeletion{}, err
	}
	if wasActive {
		if _, err := s.exec(ctx, tx, `
			UPDATE ai_conversations SET deletion_state = ?, deletion_requested_at = COALESCE(deletion_requested_at, ?), updated_at = ?
			WHERE id = ? AND workspace_id = ? AND author_user_id = ? AND deletion_state = ?
		`, DeletionStatePending, stamp(now), stamp(now), conversationKey, workspaceID, actor.UserID, DeletionStateActive); err != nil {
			return ConversationDeletion{}, err
		}
	}
	activeRunID, err := s.applyDeletionTx(ctx, tx, workspaceID, conversationKey, tombstone.Reason, actor.UserID, actor.AuthMethod, now)
	if err != nil {
		return ConversationDeletion{}, err
	}
	if activeRunID != "" {
		result.ActiveRunID = activeRunID
	}
	blocked, err := s.deletionBlockedTx(ctx, tx, workspaceID, conversationKey)
	if err != nil {
		return ConversationDeletion{}, err
	}
	if !blocked {
		if err := s.finalizeConversationDeletionTx(ctx, tx, workspaceID, conversationKey, now); err != nil {
			return ConversationDeletion{}, err
		}
		if err := s.recordConversationDeletionAuditTx(ctx, tx, actor, workspaceID, conversationKey, "success", audit, now); err != nil {
			return ConversationDeletion{}, err
		}
		if err := tx.Commit(); err != nil {
			return ConversationDeletion{}, err
		}
		result.DeletionState = DeletionStateDeleted
		result.ReconciliationRequired = false
		return result, nil
	}
	if wasActive {
		if err := s.recordConversationDeletionAuditTx(ctx, tx, actor, workspaceID, conversationKey, "pending", audit, now); err != nil {
			return ConversationDeletion{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return ConversationDeletion{}, err
	}
	return s.resumePendingConversationDeletion(ctx, workspaceID, conversationKey, authorID, actor.UserID, actor.AuthMethod, audit, &principal, now, result.ActiveRunID)
}

func (s *Service) requestCancel(ctx context.Context, workspaceID identity.WorkspaceID, runKey int64) error {
	if s.dispatcher == nil {
		return errors.New("assistant worker is not configured")
	}
	cancelCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	return s.dispatcher.Cancel(cancelCtx, workspaceID, runKey)
}

func (s *Service) CreateConversation(ctx context.Context, actor identity.Principal, session identity.Session, workspaceID identity.WorkspaceID, input CreateConversationInput) (ConversationSummary, error) {
	if err := s.recoveryBlocked(ctx); err != nil {
		return ConversationSummary{}, err
	}
	principal, err := s.authorizeMember(ctx, actor, session, workspaceID)
	if err != nil {
		return ConversationSummary{}, err
	}
	title := strings.TrimSpace(input.Title)
	if utf8.RuneCountInString(title) > maxTitleRunes {
		title = string([]rune(title)[:maxTitleRunes])
	}
	if strings.ContainsFunc(title, func(r rune) bool { return r < 0x20 && r != '\n' && r != '\t' }) || len(title) > 512 {
		return ConversationSummary{}, &InvalidError{Fields: map[string]string{"title": "The conversation title is invalid."}}
	}
	mode, err := normalizeMode(input.Mode, true)
	if err != nil {
		return ConversationSummary{}, err
	}
	if mode == ModeUnrestricted {
		return ConversationSummary{}, ErrModeNotGranted
	}
	now := s.now().UTC()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ConversationSummary{}, err
	}
	defer tx.Rollback()
	if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, principal, workspaceID, identity.WorkspaceRead); err != nil {
		return ConversationSummary{}, err
	}
	access, err := s.authAccessTx(ctx, tx, workspaceID, actor.UserID, principal.Role)
	if err != nil {
		return ConversationSummary{}, err
	}
	if !access.Allowed {
		return ConversationSummary{}, ErrAccessNotGranted
	}
	if mode == ModeAuto {
		auto, err := s.settings.AutoForTx(ctx, tx, workspaceID, actor.UserID, principal.Role)
		if err != nil {
			return ConversationSummary{}, err
		}
		if !auto.Allowed {
			return ConversationSummary{}, ErrModeNotGranted
		}
	}
	if err := s.resetOtherUnrestrictedConversationsTx(ctx, tx, workspaceID, actor.UserID, 0, actor.UserID, actor.AuthMethod, now); err != nil {
		return ConversationSummary{}, err
	}
	policy, err := s.settings.PolicyForTx(ctx, tx, workspaceID)
	if err != nil {
		return ConversationSummary{}, err
	}
	if err := policyRuntimeError(policy); err != nil {
		return ConversationSummary{}, err
	}
	model, reasoning, err := s.resolveRunSelectionTx(ctx, tx, workspaceID, actor.UserID, policy, input.Model, input.ReasoningLevel)
	if err != nil {
		return ConversationSummary{}, err
	}
	key, err := s.insertConversationTx(ctx, tx, workspaceID, actor.UserID, title, model, reasoning, mode, now)
	if err != nil {
		return ConversationSummary{}, err
	}
	if _, err := s.exec(ctx, tx, `UPDATE ai_conversations SET updated_at = ?, last_activity_at = ? WHERE id = ?`, stamp(now), stamp(now), key); err != nil {
		return ConversationSummary{}, err
	}
	if err := tx.Commit(); err != nil {
		return ConversationSummary{}, err
	}
	return ConversationSummary{
		ID: ConversationIDString(key), Title: title, Mode: mode, Model: model,
		ReasoningLevel: reasoning, ModelState: ModelStateAvailable, DeletionState: DeletionStateActive,
		CreatedAt: stamp(now), UpdatedAt: stamp(now), LastActivityAt: stamp(now),
	}, nil
}

func (s *Service) GetConversation(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, conversationKey int64) (ConversationView, error) {
	if err := s.recoveryBlocked(ctx); err != nil {
		return ConversationView{}, err
	}
	principal, err := s.auth.Authorize(ctx, actor.UserID, workspaceID, identity.WorkspaceRead)
	if err != nil {
		return ConversationView{}, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ConversationView{}, err
	}
	defer tx.Rollback()
	if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, principal, workspaceID, identity.WorkspaceRead); err != nil {
		return ConversationView{}, err
	}
	now := s.now().UTC()
	if err := s.resetOtherUnrestrictedConversationsTx(ctx, tx, workspaceID, actor.UserID, conversationKey, actor.UserID, actor.AuthMethod, now); err != nil {
		return ConversationView{}, err
	}
	if err := tx.Commit(); err != nil {
		return ConversationView{}, err
	}
	s.cancelInaccessiblePending(ctx, workspaceID, conversationKey, actor.UserID)
	return s.view(ctx, s.db, actor.UserID, workspaceID, conversationKey)
}

// ResolveReferences resolves unsent composer references against current
// authorization without storing them or sending a message.
func (s *Service) ResolveReferences(ctx context.Context, actor identity.Principal, session identity.Session, workspaceID identity.WorkspaceID, refs []ReferenceInput) ([]ReferenceView, error) {
	if err := s.recoveryBlocked(ctx); err != nil {
		return nil, err
	}
	principal, err := s.authorizeMember(ctx, actor, session, workspaceID)
	if err != nil {
		return nil, err
	}
	normalized, err := normalizeReferences(refs)
	if err != nil {
		return nil, err
	}
	if len(normalized) == 0 {
		return []ReferenceView{}, nil
	}
	return s.safeReferenceViews(ctx, principal, workspaceID, normalized), nil
}

func (s *Service) SendMessage(ctx context.Context, actor identity.Principal, session identity.Session, workspaceID identity.WorkspaceID, conversationKey int64, input SendInput, audit identity.AuditContext) (ConversationView, error) {
	if err := s.recoveryBlocked(ctx); err != nil {
		return ConversationView{}, err
	}
	content, requestID, err := normalizeSend(input)
	if err != nil {
		return ConversationView{}, err
	}
	references, err := normalizeReferences(input.References)
	if err != nil {
		return ConversationView{}, err
	}
	principal, err := s.authorizeMember(ctx, actor, session, workspaceID)
	if err != nil {
		return ConversationView{}, err
	}
	if len(references) > 0 {
		resolved, resolveErr := s.resolveReferences(ctx, principal, workspaceID, references)
		if resolveErr != nil {
			return ConversationView{}, resolveErr
		}
		if !referencesAvailable(resolved) {
			return ConversationView{}, ErrReferenceUnavailable
		}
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
	if err := policyRuntimeError(policy); err != nil {
		return ConversationView{}, err
	}
	if requestID != "" {
		var existingRun, existingConv int64
		query := `SELECT r.id, r.conversation_id FROM ai_runs r
			JOIN ai_conversations c ON c.id = r.conversation_id AND c.workspace_id = r.workspace_id AND c.author_user_id = r.author_user_id
			WHERE r.workspace_id = ? AND r.author_user_id = ? AND r.client_request_id = ? AND c.deletion_state = ?`
		err := s.queryRow(ctx, tx, query, workspaceID, actor.UserID, requestID, DeletionStateActive).Scan(&existingRun, &existingConv)
		if err == nil {
			if err := tx.Commit(); err != nil {
				return ConversationView{}, err
			}
			return s.view(ctx, s.db, actor.UserID, workspaceID, existingConv)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return ConversationView{}, err
		}
	}
	var conversationID int64
	var mode, modeReason, model, reasoning string
	if conversationKey == 0 {
		title := titleFromContent(content)
		mode, err = normalizeMode(input.Mode, true)
		if err != nil {
			return ConversationView{}, err
		}
		if mode == ModeUnrestricted {
			return ConversationView{}, ErrModeNotGranted
		}
		model, reasoning, err = s.resolveRunSelectionTx(ctx, tx, workspaceID, actor.UserID, policy, input.Model, input.ReasoningLevel)
		if err != nil {
			return ConversationView{}, err
		}
		conversationID, err = s.insertConversationTx(ctx, tx, workspaceID, actor.UserID, title, model, reasoning, mode, now)
		if err != nil {
			return ConversationView{}, err
		}
	} else {
		err = s.queryRow(ctx, tx, `SELECT mode, mode_reason, model, reasoning_level FROM ai_conversations WHERE id = ? AND workspace_id = ? AND author_user_id = ? AND deletion_state = ?`, conversationKey, workspaceID, actor.UserID, DeletionStateActive).Scan(&mode, &modeReason, &model, &reasoning)
		if errors.Is(err, sql.ErrNoRows) {
			return ConversationView{}, ErrConversationNotFound
		}
		if err != nil {
			return ConversationView{}, err
		}
		if mode != ModeRequireApproval && mode != ModeAuto && mode != ModeUnrestricted {
			mode = ModeRequireApproval
		}
		conversationID = conversationKey
		explicit := strings.TrimSpace(input.Model) != "" || strings.TrimSpace(input.ReasoningLevel) != ""
		if explicit {
			model, reasoning, err = s.resolveRunSelectionTx(ctx, tx, workspaceID, actor.UserID, policy, input.Model, input.ReasoningLevel)
			if err != nil {
				return ConversationView{}, err
			}
		} else if !policy.Allows(model, reasoning) {
			return ConversationView{}, ErrModelSelectionRequired
		}
	}
	if err := s.requireModelPrivacyTx(ctx, tx, workspaceID, policy, model); err != nil {
		return ConversationView{}, err
	}
	auto, err := s.settings.AutoForTx(ctx, tx, workspaceID, actor.UserID, principal.Role)
	if err != nil {
		return ConversationView{}, err
	}
	unrestricted, err := s.settings.UnrestrictedForTx(ctx, tx, workspaceID, actor.UserID, principal.Role)
	if err != nil {
		return ConversationView{}, err
	}
	if conversationKey != 0 {
		originalMode := mode
		if mode == ModeAuto || mode == ModeUnrestricted {
			if reason := modeFallbackReason(mode, auto, unrestricted); reason != "" {
				mode = ModeRequireApproval
				modeReason = reason
			}
		}
		if strings.TrimSpace(input.Mode) != "" {
			requested, err := normalizeMode(input.Mode, false)
			if err != nil {
				return ConversationView{}, err
			}
			if requested != mode {
				if requested == ModeUnrestricted {
					return ConversationView{}, ErrModeNotGranted
				}
				if requested == ModeAuto && !auto.Allowed {
					return ConversationView{}, ErrModeNotGranted
				}
				mode = requested
				modeReason = ""
			}
		}
		if mode != originalMode && (originalMode == ModeAuto || originalMode == ModeUnrestricted) {
			reason := modeReason
			if reason == "" {
				reason = "mode_changed"
			}
			if err := s.cancelPendingApprovalsTx(ctx, tx, workspaceID, conversationID, 0, reason, actor.UserID, principal.AuthMethod, now); err != nil {
				return ConversationView{}, err
			}
		}
		if err := s.resetOtherUnrestrictedConversationsTx(ctx, tx, workspaceID, actor.UserID, conversationID, actor.UserID, principal.AuthMethod, now); err != nil {
			return ConversationView{}, err
		}
	} else {
		if err := s.resetOtherUnrestrictedConversationsTx(ctx, tx, workspaceID, actor.UserID, 0, actor.UserID, principal.AuthMethod, now); err != nil {
			return ConversationView{}, err
		}
	}
	if mode == ModeAuto && !auto.Allowed {
		return ConversationView{}, ErrModeNotGranted
	}
	if mode == ModeUnrestricted && !unrestricted.Allowed {
		return ConversationView{}, ErrModeNotGranted
	}
	// One active run per conversation prevents interleaved replies. Reconnect and
	// idempotent retries reuse the existing run instead of starting a second one.
	if _, _, active, err := s.latestActiveRunTx(ctx, tx, workspaceID, conversationID, actor.UserID); err != nil {
		return ConversationView{}, err
	} else if active {
		return ConversationView{}, ErrRunActive
	}
	referencesJSON := "[]"
	if len(references) > 0 {
		encoded, encodeErr := json.Marshal(references)
		if encodeErr != nil {
			return ConversationView{}, encodeErr
		}
		referencesJSON = string(encoded)
	}
	userMessageID, err := s.insertMessageTx(ctx, tx, workspaceID, conversationID, actor.UserID, "user", content, "complete", referencesJSON, now)
	if err != nil {
		return ConversationView{}, err
	}
	assistantMessageID, err := s.insertMessageTx(ctx, tx, workspaceID, conversationID, actor.UserID, "assistant", "", "generating", "[]", now)
	if err != nil {
		return ConversationView{}, err
	}
	startIntent, err := id.New()
	if err != nil {
		return ConversationView{}, err
	}
	var clientRequest any
	if requestID != "" {
		clientRequest = requestID
	}
	var snapshotID sql.NullInt64
	_ = s.queryRow(ctx, tx, `SELECT COALESCE(pinned_snapshot_id, current_snapshot_id) FROM ai_catalog_state WHERE id = 1`).Scan(&snapshotID)
	provider := modelProvider(policy, workspaceai.ModelOption{Model: model})
	if option, ok := policy.ModelOption(model); ok {
		provider = modelProvider(policy, option)
	}
	var runID int64
	query := `INSERT INTO ai_runs (
		workspace_id, conversation_id, author_user_id, session_id, user_message_id, assistant_message_id,
		status, dispatch_state, start_intent_id, idempotency_key, client_request_id, provider, provider_model, provider_reasoning,
		catalog_snapshot_id, mode, error_code, outcome_state, budget_state, reserved_budget_cents, created_at, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`
	args := []any{
		workspaceID, conversationID, actor.UserID, session.ID, userMessageID, assistantMessageID,
		RunStatusConnecting, DispatchPending, startIntent, clientRequest, clientRequest, provider, model, reasoning, snapshotID,
		mode, "", OutcomeKnown, BudgetNone, int64(0), stamp(now), stamp(now),
	}
	if s.driver == config.SQLite {
		// SQLite can reuse a deleted max rowid; retained budget and audit rows
		// reference run IDs, so allocate from the durable sequence.
		if err := s.queryRow(ctx, tx, `INSERT INTO ai_run_id_sequence (id) VALUES (NULL) RETURNING id`).Scan(&runID); err != nil {
			return ConversationView{}, err
		}
		query = `INSERT INTO ai_runs (
			id, workspace_id, conversation_id, author_user_id, session_id, user_message_id, assistant_message_id,
			status, dispatch_state, start_intent_id, idempotency_key, client_request_id, provider, provider_model, provider_reasoning,
			catalog_snapshot_id, mode, error_code, outcome_state, budget_state, reserved_budget_cents, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`
		args = append([]any{runID}, args...)
	}
	if err := s.queryRow(ctx, tx, query, args...).Scan(&runID); err != nil {
		return ConversationView{}, err
	}
	if _, err := s.settings.ReserveBudgetTx(ctx, tx, workspaceID, actor.UserID, runID, ModelRequestKey(runID, 1), model,
		int64(len(content)+len(referencesJSON)), actor, audit, now); err != nil {
		return ConversationView{}, err
	}
	secret, delegation, err := s.issueDelegationTx(ctx, tx, workspaceID, conversationID, runID, actor.UserID, session.ID, session.ExpiresAt, defaultAllowedOperations(), now)
	if err != nil {
		return ConversationView{}, err
	}
	if err := s.insertEventTx(ctx, tx, workspaceID, conversationID, runID, "run.status", map[string]any{"status": RunStatusConnecting}, now); err != nil {
		return ConversationView{}, err
	}
	if _, err := s.exec(ctx, tx, `UPDATE ai_conversations SET mode = ?, mode_reason = ?, model = ?, reasoning_level = ?, updated_at = ?, last_activity_at = ? WHERE id = ?`, mode, modeReason, model, reasoning, stamp(now), stamp(now), conversationID); err != nil {
		return ConversationView{}, err
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
		EventType: "assistant.run.started", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod,
		WorkspaceID: workspaceID, TargetType: "ai_run", TargetKey: runID,
		Action: "assistant.run.start", Outcome: "success", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress,
		Metadata:  auditMetadata(map[string]any{"conversationId": conversationID, "runId": runID, "mode": mode}),
		CreatedAt: now,
	}); err != nil {
		return ConversationView{}, err
	}
	if err := tx.Commit(); err != nil {
		return ConversationView{}, err
	}
	s.dispatchRun(ctx, workspaceID, conversationID, runID, delegation.ID, startIntent, secret, audit)
	return s.view(ctx, s.db, actor.UserID, workspaceID, conversationID)
}

func (s *Service) StopRun(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, conversationKey, runKey int64, audit identity.AuditContext) (ConversationView, error) {
	if err := s.recoveryBlocked(ctx); err != nil {
		return ConversationView{}, err
	}
	if _, err := s.auth.Authorize(ctx, actor.UserID, workspaceID, identity.WorkspaceRead); err != nil {
		return ConversationView{}, err
	}
	principal, err := s.auth.Authorize(ctx, actor.UserID, workspaceID, identity.WorkspaceRead)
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
	if err := s.requireOwnConversationTx(ctx, tx, workspaceID, conversationKey, actor.UserID); err != nil {
		return ConversationView{}, err
	}
	run, err := s.loadRunTx(ctx, tx, workspaceID, conversationKey, runKey)
	if err != nil {
		return ConversationView{}, err
	}
	if run.AuthorUserID != actor.UserID {
		return ConversationView{}, ErrRunNotFound
	}
	if run.Status == RunStatusStopped || run.Status == RunStatusFailed || run.Status == RunStatusCompleted || run.Status == RunStatusOutcomeUnknown {
		if err := tx.Commit(); err != nil {
			return ConversationView{}, err
		}
		// An ambiguous outcome stays unknown; Stop never claims it was undone.
		if run.Status == RunStatusStopped || activeRunStatuses[run.Status] {
			s.cancelDispatch(ctx, workspaceID, runKey)
		}
		return s.view(ctx, s.db, actor.UserID, workspaceID, conversationKey)
	}
	if _, err := s.exec(ctx, tx, `UPDATE ai_runs SET status = ?, error_code = ?, provider_state = '', provider_state_key_version = 0, finished_at = ?, updated_at = ? WHERE id = ?`,
		RunStatusStopped, "stopped_by_user", stamp(now), stamp(now), runKey); err != nil {
		return ConversationView{}, err
	}
	if _, err := s.exec(ctx, tx, `UPDATE ai_messages SET status = ?, updated_at = ? WHERE id = ? AND status = ?`,
		"stopped", stamp(now), run.AssistantMessageID, "generating"); err != nil {
		return ConversationView{}, err
	}
	if err := s.revokeDelegationsTx(ctx, tx, runKey, now); err != nil {
		return ConversationView{}, err
	}
	if err := s.resolvePendingToolsTx(ctx, tx, workspaceID, conversationKey, runKey, "run_stopped", "The run stopped before this tool reported a result.", now); err != nil {
		return ConversationView{}, err
	}
	if err := s.cancelPendingApprovalsTx(ctx, tx, workspaceID, conversationKey, runKey, "stopped_by_user", actor.UserID, actor.AuthMethod, now); err != nil {
		return ConversationView{}, err
	}
	if err := s.settings.MarkRunBudgetUnknownTx(ctx, tx, workspaceID, runKey, "run_stopped", actor, audit, now); err != nil {
		return ConversationView{}, err
	}
	if err := s.insertEventTx(ctx, tx, workspaceID, conversationKey, runKey, "run.status", map[string]any{"status": RunStatusStopped, "reason": "stopped_by_user", "undo": false}, now); err != nil {
		return ConversationView{}, err
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
		EventType: "assistant.run.stopped", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod,
		WorkspaceID: workspaceID, TargetType: "ai_run", TargetKey: runKey,
		Action: "assistant.run.stop", Outcome: "success", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress,
		Metadata:  auditMetadata(map[string]any{"conversationId": conversationKey, "runId": runKey}),
		CreatedAt: now,
	}); err != nil {
		return ConversationView{}, err
	}
	if err := tx.Commit(); err != nil {
		return ConversationView{}, err
	}
	s.cancelDispatch(ctx, workspaceID, runKey)
	return s.view(ctx, s.db, actor.UserID, workspaceID, conversationKey)
}

func (s *Service) ResumeRun(ctx context.Context, actor identity.Principal, session identity.Session, workspaceID identity.WorkspaceID, conversationKey, runKey int64, audit identity.AuditContext) (ConversationView, error) {
	if err := s.recoveryBlocked(ctx); err != nil {
		return ConversationView{}, err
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
	if _, err := s.auth.AuthorizePrincipalInTx(ctx, tx, principal, workspaceID, identity.WorkspaceRead); err != nil {
		return ConversationView{}, err
	}
	if err := s.requireOwnConversationTx(ctx, tx, workspaceID, conversationKey, actor.UserID); err != nil {
		return ConversationView{}, err
	}
	run, err := s.loadRunTx(ctx, tx, workspaceID, conversationKey, runKey)
	if err != nil {
		return ConversationView{}, err
	}
	if run.AuthorUserID != actor.UserID || run.Status != RunStatusStopped ||
		(run.ErrorCode != "authority_expired" && run.ErrorCode != "ai_disabled") {
		return ConversationView{}, ErrRunNotResumable
	}
	// Resume requires an explicit fresh authenticated session, never the
	// original session or another user's session.
	if run.SessionID == session.ID {
		return ConversationView{}, ErrRunNotResumable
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
	if err := policyRuntimeError(policy); err != nil {
		return ConversationView{}, err
	}
	if !policy.Allows(run.ProviderModel, run.ProviderReasoning) {
		return ConversationView{}, ErrProviderModelChanged
	}
	if err := s.settings.RequireProviderPrivacyTx(ctx, tx, workspaceID, runProvider(policy, run), run.ProviderModel); err != nil {
		return ConversationView{}, err
	}
	var conversationMode string
	if err := s.queryRow(ctx, tx, `SELECT mode FROM ai_conversations WHERE id = ? AND workspace_id = ?`, conversationKey, workspaceID).Scan(&conversationMode); err != nil {
		return ConversationView{}, err
	}
	if run.Mode != "" && run.Mode != ModeRequireApproval && run.Mode != ModeAuto && run.Mode != ModeUnrestricted {
		return ConversationView{}, ErrRunNotResumable
	}
	if run.Mode != "" && conversationMode != run.Mode {
		return ConversationView{}, ErrRunNotResumable
	}
	if run.Mode == ModeAuto || run.Mode == ModeUnrestricted {
		auto, err := s.settings.AutoForTx(ctx, tx, workspaceID, actor.UserID, principal.Role)
		if err != nil {
			return ConversationView{}, err
		}
		if run.Mode == ModeAuto && !auto.Allowed {
			return ConversationView{}, ErrModeNotGranted
		}
		if run.Mode == ModeUnrestricted {
			unrestricted, err := s.settings.UnrestrictedForTx(ctx, tx, workspaceID, actor.UserID, principal.Role)
			if err != nil {
				return ConversationView{}, err
			}
			if !unrestricted.Allowed {
				return ConversationView{}, ErrModeNotGranted
			}
		}
	}
	if _, err := s.exec(ctx, tx, `UPDATE ai_runs SET status = ?, dispatch_state = ?, error_code = '', finished_at = NULL, session_id = ?, updated_at = ? WHERE id = ?`,
		RunStatusReconnecting, DispatchPending, session.ID, stamp(now), runKey); err != nil {
		return ConversationView{}, err
	}
	if _, err := s.exec(ctx, tx, `UPDATE ai_messages SET status = ?, updated_at = ? WHERE id = ?`, "generating", stamp(now), run.AssistantMessageID); err != nil {
		return ConversationView{}, err
	}
	if err := s.revokeDelegationsTx(ctx, tx, runKey, now); err != nil {
		return ConversationView{}, err
	}
	resumeKey, err := s.settings.NextRunRequestKey(ctx, tx, workspaceID, runKey)
	if err != nil {
		return ConversationView{}, err
	}
	if _, err := s.settings.ReserveBudgetTx(ctx, tx, workspaceID, actor.UserID, runKey, resumeKey, run.ProviderModel, 0, principal, audit, now); err != nil {
		return ConversationView{}, err
	}
	secret, delegation, err := s.issueDelegationTx(ctx, tx, workspaceID, conversationKey, runKey, actor.UserID, session.ID, session.ExpiresAt, defaultAllowedOperations(), now)
	if err != nil {
		return ConversationView{}, err
	}
	if err := s.insertEventTx(ctx, tx, workspaceID, conversationKey, runKey, "run.status", map[string]any{"status": RunStatusReconnecting}, now); err != nil {
		return ConversationView{}, err
	}
	if _, err := s.exec(ctx, tx, `UPDATE ai_conversations SET updated_at = ?, last_activity_at = ? WHERE id = ?`, stamp(now), stamp(now), conversationKey); err != nil {
		return ConversationView{}, err
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
		EventType: "assistant.run.resumed", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod,
		WorkspaceID: workspaceID, TargetType: "ai_run", TargetKey: runKey,
		Action: "assistant.run.resume", Outcome: "success", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress,
		Metadata:  auditMetadata(map[string]any{"conversationId": conversationKey, "runId": runKey}),
		CreatedAt: now,
	}); err != nil {
		return ConversationView{}, err
	}
	if err := tx.Commit(); err != nil {
		return ConversationView{}, err
	}
	s.dispatchRun(ctx, workspaceID, conversationKey, runKey, delegation.ID, run.StartIntentID, secret, audit)
	return s.view(ctx, s.db, actor.UserID, workspaceID, conversationKey)
}

func (s *Service) EventsAfter(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, conversationKey, after int64) ([]RunEvent, error) {
	if err := s.recoveryBlocked(ctx); err != nil {
		return nil, err
	}
	if _, err := s.auth.Authorize(ctx, actor.UserID, workspaceID, identity.WorkspaceRead); err != nil {
		return nil, err
	}
	if err := s.requireOwnConversation(ctx, workspaceID, conversationKey, actor.UserID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, s.bind(`
		SELECT e.id, e.run_id, e.event_type, e.payload, e.created_at
		FROM ai_run_events e
		WHERE e.workspace_id = ? AND e.conversation_id = ? AND e.id > ?
		ORDER BY e.id LIMIT 100
	`), workspaceID, conversationKey, after)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := make([]RunEvent, 0)
	for rows.Next() {
		var key, runID int64
		var eventType, payload, createdAt string
		if err := rows.Scan(&key, &runID, &eventType, &payload, &createdAt); err != nil {
			return nil, err
		}
		events = append(events, RunEvent{ID: key, RunID: RunIDString(runID), Type: eventType, Payload: json.RawMessage(payload), CreatedAt: createdAt})
	}
	return events, rows.Err()
}

func (s *Service) dispatchRun(ctx context.Context, workspaceID identity.WorkspaceID, conversationKey, runKey, delegationID int64, startIntent, secret string, audit identity.AuditContext) {
	// Resume revokes previous delegations; renewal keeps the current delegation ID.
	const pendingAttempt = `id = ? AND dispatch_state = ? AND EXISTS (
		SELECT 1 FROM ai_run_delegations WHERE id = ? AND run_id = ai_runs.id AND revoked_at IS NULL
	)`
	dispatchCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	var dispatchErr error
	if s.dispatcher == nil {
		dispatchErr = &DispatchError{Code: "dispatch_unavailable", Ambiguous: false}
	} else {
		dispatchErr = s.dispatcher.Dispatch(dispatchCtx, DispatchRequest{
			WorkspaceID: workspaceID, ConversationID: conversationKey, RunID: runKey,
			StartIntentID: startIntent, DelegationSecret: secret,
		})
	}
	now := s.now().UTC()
	if dispatchErr == nil {
		tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
		if err != nil {
			return
		}
		defer tx.Rollback()
		if _, err := s.exec(ctx, tx, `UPDATE ai_runs SET dispatch_state = ?, updated_at = ? WHERE `+pendingAttempt,
			DispatchDispatched, stamp(now), runKey, DispatchPending, delegationID); err != nil {
			return
		}
		_ = tx.Commit()
		return
	}
	code := "dispatch_failed"
	ambiguous := true
	var typed *DispatchError
	if errors.As(dispatchErr, &typed) {
		if typed.Code != "" {
			code = safeCode(typed.Code)
		}
		ambiguous = typed.Ambiguous
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return
	}
	defer tx.Rollback()
	status := RunStatusFailed
	outcomeState := OutcomeKnown
	budgetState := BudgetClosed
	messageStatus := "failed"
	eventPayload := map[string]any{"status": status, "error": code, "ambiguous": false}
	if ambiguous {
		status = RunStatusOutcomeUnknown
		outcomeState = OutcomeUnknown
		budgetState = BudgetHeld
		messageStatus = "outcome_unknown"
		eventPayload = map[string]any{"status": status, "error": code, "ambiguous": true}
	}
	var assistantMessageID int64
	if err := s.queryRow(ctx, tx, `
		UPDATE ai_runs SET status = ?, dispatch_state = ?, error_code = ?, outcome_state = ?, budget_state = ?, provider_state = '', provider_state_key_version = 0, finished_at = ?, updated_at = ?
		WHERE `+pendingAttempt+` AND status IN (?, ?) RETURNING assistant_message_id`,
		status, DispatchUnknown, code, outcomeState, budgetState, stamp(now), stamp(now), runKey, DispatchPending, delegationID, RunStatusConnecting, RunStatusReconnecting).Scan(&assistantMessageID); err != nil {
		return
	}
	if _, err := s.exec(ctx, tx, `UPDATE ai_messages SET status = ?, updated_at = ? WHERE id = ?`, messageStatus, stamp(now), assistantMessageID); err != nil {
		return
	}
	actor := identity.Principal{AuthMethod: "system"}
	if ambiguous {
		if err := s.settings.MarkRunBudgetUnknownTx(ctx, tx, workspaceID, runKey, code, actor, audit, now); err != nil {
			return
		}
	} else {
		if err := s.settings.ReleaseRunBudgetNoChargeTx(ctx, tx, workspaceID, runKey, code, actor, audit, now); err != nil {
			return
		}
	}
	if err := s.revokeDelegationsTx(ctx, tx, runKey, now); err != nil {
		return
	}
	if err := s.insertEventTx(ctx, tx, workspaceID, conversationKey, runKey, "run.status", eventPayload, now); err != nil {
		return
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
		EventType: "assistant.run.dispatch_failed", ActorUserID: 0, AuthMethod: "system",
		WorkspaceID: workspaceID, TargetType: "ai_run", TargetKey: runKey,
		Action: "assistant.run.dispatch", Outcome: map[bool]string{true: "unknown", false: "failed"}[ambiguous],
		RequestID: audit.RequestID, SourceAddress: audit.SourceAddress,
		Metadata:  auditMetadata(map[string]any{"conversationId": conversationKey, "runId": runKey, "code": code, "ambiguous": ambiguous}),
		CreatedAt: now,
	}); err != nil {
		return
	}
	_ = tx.Commit()
}

func (s *Service) cancelDispatch(ctx context.Context, workspaceID identity.WorkspaceID, runKey int64) {
	if s.dispatcher == nil {
		return
	}
	cancelCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	_ = s.dispatcher.Cancel(cancelCtx, workspaceID, runKey)
}

func (s *Service) view(ctx context.Context, queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, userID identity.UserID, workspaceID identity.WorkspaceID, conversationKey int64) (ConversationView, error) {
	var title, mode, modeReason, model, reasoning, deletionState, createdAt, updatedAt, lastActivity string
	err := s.queryRowQ(ctx, queryer, `
		SELECT title, mode, mode_reason, model, reasoning_level, deletion_state, created_at, updated_at, last_activity_at
		FROM ai_conversations WHERE id = ? AND workspace_id = ? AND author_user_id = ?
	`, conversationKey, workspaceID, userID).Scan(&title, &mode, &modeReason, &model, &reasoning, &deletionState, &createdAt, &updatedAt, &lastActivity)
	if errors.Is(err, sql.ErrNoRows) {
		return ConversationView{}, ErrConversationNotFound
	}
	if err != nil {
		return ConversationView{}, err
	}
	if deletionState != DeletionStateActive {
		return ConversationView{}, ErrConversationNotFound
	}
	policy, err := s.settings.PolicyFor(ctx, workspaceID)
	if err != nil {
		return ConversationView{}, err
	}
	var role identity.Role
	var roleText string
	_ = s.queryRowQ(ctx, queryer, `SELECT role FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, workspaceID, userID).Scan(&roleText)
	role = identity.Role(roleText)
	access := workspaceai.AccessDecision{Allowed: false, Source: workspaceai.AccessSourceNone}
	auto := workspaceai.AutoDecision{Allowed: false, Source: workspaceai.AccessSourceNone}
	unrestricted := workspaceai.UnrestrictedDecision{Allowed: false, Source: workspaceai.AccessSourceNone}
	if role != "" {
		access, err = s.settings.AccessFor(ctx, workspaceID, userID, role)
		if err != nil {
			return ConversationView{}, err
		}
		auto, err = s.settings.AutoFor(ctx, workspaceID, userID, role)
		if err != nil {
			return ConversationView{}, err
		}
		unrestricted, err = s.settings.UnrestrictedFor(ctx, workspaceID, userID, role)
		if err != nil {
			return ConversationView{}, err
		}
	}
	summary := ConversationSummary{
		ID: ConversationIDString(conversationKey), Title: title, Mode: mode, ModeReason: modeReason, Model: model,
		ReasoningLevel: reasoning, DeletionState: deletionState, CreatedAt: createdAt, UpdatedAt: updatedAt, LastActivityAt: lastActivity,
	}
	sanitizeConversationSelection(&summary, access, policy)
	sanitizeConversationMode(&summary, auto, unrestricted)
	view := ConversationView{Conversation: summary, Messages: make([]Message, 0), StopDoesNotUndo: true}
	messageRows, err := queryer.QueryContext(ctx, s.bind(`
		SELECT id, role, content, status, created_at, references_json FROM ai_messages
		WHERE conversation_id = ? AND workspace_id = ? ORDER BY id
	`), conversationKey, workspaceID)
	if err != nil {
		return ConversationView{}, err
	}
	type storedMessageReferences struct {
		index int
		refs  []ReferenceInput
	}
	pendingReferences := []storedMessageReferences{}
	for messageRows.Next() {
		var key int64
		var msgRole, content, status, created, rawReferences string
		if err := messageRows.Scan(&key, &msgRole, &content, &status, &created, &rawReferences); err != nil {
			messageRows.Close()
			return ConversationView{}, err
		}
		message := Message{ID: MessageIDString(key), Role: msgRole, Content: content, Status: status, CreatedAt: created}
		view.Messages = append(view.Messages, message)
		if refs := parseStoredReferences(rawReferences); len(refs) > 0 {
			pendingReferences = append(pendingReferences, storedMessageReferences{index: len(view.Messages) - 1, refs: refs})
		}
	}
	if err := messageRows.Close(); err != nil {
		return ConversationView{}, err
	}
	if err := messageRows.Err(); err != nil {
		return ConversationView{}, err
	}
	if len(pendingReferences) > 0 {
		principal, authErr := s.auth.Authorize(ctx, userID, workspaceID, identity.WorkspaceRead)
		if authErr != nil {
			for _, pending := range pendingReferences {
				view.Messages[pending.index].References = unavailableViews(pending.refs)
			}
		} else {
			for _, pending := range pendingReferences {
				view.Messages[pending.index].References = s.safeReferenceViews(ctx, principal, workspaceID, pending.refs)
			}
		}
	}
	toolCalls, err := s.loadToolCalls(ctx, queryer, workspaceID, conversationKey)
	if err != nil {
		return ConversationView{}, err
	}
	view.ToolCalls = toolCalls
	approvals, err := s.loadApprovals(ctx, queryer, workspaceID, conversationKey)
	if err != nil {
		return ConversationView{}, err
	}
	view.Approvals = approvals
	var run Run
	var runKey int64
	var finishedAt sql.NullString
	err = s.queryRowQ(ctx, queryer, `
		SELECT id, status, dispatch_state, error_code, outcome_state, budget_state, reserved_budget_cents,
			created_at, updated_at, finished_at
		FROM ai_runs WHERE conversation_id = ? AND workspace_id = ? AND author_user_id = ?
		ORDER BY id DESC LIMIT 1
	`, conversationKey, workspaceID, userID).Scan(
		&runKey, &run.Status, &run.DispatchState, &run.ErrorCode, &run.OutcomeState, &run.BudgetState,
		&run.ReservedBudgetCents, &run.CreatedAt, &run.UpdatedAt, &finishedAt,
	)
	if err == nil {
		run.ID = RunIDString(runKey)
		if finishedAt.Valid {
			value := finishedAt.String
			run.FinishedAt = &value
		}
		view.Run = &run
		view.Conversation.RunStatus = run.Status
		if conversationActiveRunStatuses[run.Status] {
			view.Conversation.ActiveRunID = run.ID
			view.Conversation.ActiveStatus = run.Status
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return ConversationView{}, err
	}
	if err := queryer.QueryRowContext(ctx, s.bind(`SELECT COALESCE(MAX(id), 0) FROM ai_run_events WHERE conversation_id = ? AND workspace_id = ?`), conversationKey, workspaceID).Scan(&view.LastEventID); err != nil {
		return ConversationView{}, err
	}
	return view, nil
}

func (s *Service) latestRun(ctx context.Context, workspaceID identity.WorkspaceID, conversationKey int64, userID identity.UserID) (int64, string, bool, error) {
	return s.latestRunQuery(ctx, s.db, workspaceID, conversationKey, userID)
}

func (s *Service) latestRunQuery(ctx context.Context, queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, workspaceID identity.WorkspaceID, conversationKey int64, userID identity.UserID) (int64, string, bool, error) {
	var key int64
	var status string
	err := s.queryRowQ(ctx, queryer, `
		SELECT id, status FROM ai_runs
		WHERE workspace_id = ? AND conversation_id = ? AND author_user_id = ?
		ORDER BY id DESC LIMIT 1
	`, workspaceID, conversationKey, userID).Scan(&key, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", false, nil
	}
	if err != nil {
		return 0, "", false, err
	}
	return key, status, true, nil
}

func (s *Service) latestActiveRun(ctx context.Context, workspaceID identity.WorkspaceID, conversationKey int64, userID identity.UserID) (int64, string, bool, error) {
	var key int64
	var status string
	err := s.queryRow(ctx, s.db, `
		SELECT id, status FROM ai_runs
		WHERE workspace_id = ? AND conversation_id = ? AND author_user_id = ?
			AND status IN (?, ?, ?, ?)
		ORDER BY id DESC LIMIT 1
	`, workspaceID, conversationKey, userID, RunStatusConnecting, RunStatusGenerating, RunStatusReconnecting, RunStatusAwaitingApproval).Scan(&key, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", false, nil
	}
	if err != nil {
		return 0, "", false, err
	}
	return key, status, true, nil
}

func (s *Service) latestActiveRunTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, conversationKey int64, userID identity.UserID) (int64, string, bool, error) {
	var key int64
	var status string
	err := s.queryRow(ctx, tx, `
		SELECT id, status FROM ai_runs
		WHERE workspace_id = ? AND conversation_id = ? AND author_user_id = ?
			AND status IN (?, ?, ?, ?)
		ORDER BY id DESC LIMIT 1
	`, workspaceID, conversationKey, userID, RunStatusConnecting, RunStatusGenerating, RunStatusReconnecting, RunStatusAwaitingApproval).Scan(&key, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", false, nil
	}
	if err != nil {
		return 0, "", false, err
	}
	return key, status, true, nil
}

func (s *Service) authorizeMember(ctx context.Context, actor identity.Principal, session identity.Session, workspaceID identity.WorkspaceID) (identity.Principal, error) {
	if session.ID == "" {
		return identity.Principal{}, identity.ErrInvalidSession
	}
	active, err := s.auth.ActiveSession(ctx, session.ID)
	if err != nil || active.UserID != session.UserID {
		return identity.Principal{}, identity.ErrInvalidSession
	}
	if actor.UserID != 0 && actor.UserID != session.UserID {
		return identity.Principal{}, identity.ErrForbidden
	}
	return s.auth.Authorize(ctx, session.UserID, workspaceID, identity.WorkspaceRead)
}

func (s *Service) insertConversationTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, userID identity.UserID, title, model, reasoning, mode string, now time.Time) (int64, error) {
	var key int64
	err := s.queryRow(ctx, tx, `
		INSERT INTO ai_conversations (workspace_id, author_user_id, title, mode, model, reasoning_level, created_at, updated_at, last_activity_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id
	`, workspaceID, userID, title, mode, model, reasoning, stamp(now), stamp(now), stamp(now)).Scan(&key)
	return key, err
}

func (s *Service) insertMessageTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, conversationKey int64, userID identity.UserID, role, content, status, referencesJSON string, now time.Time) (int64, error) {
	if referencesJSON == "" {
		referencesJSON = "[]"
	}
	var key int64
	err := s.queryRow(ctx, tx, `
		INSERT INTO ai_messages (workspace_id, conversation_id, author_user_id, role, content, status, references_json, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id
	`, workspaceID, conversationKey, userID, role, content, status, referencesJSON, stamp(now), stamp(now)).Scan(&key)
	return key, err
}

func (s *Service) insertEventTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, conversationKey, runKey int64, eventType string, payload any, now time.Time) error {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	var seq int64
	if err := s.queryRow(ctx, tx, `SELECT COALESCE(MAX(seq), 0) + 1 FROM ai_run_events WHERE run_id = ?`, runKey).Scan(&seq); err != nil {
		return err
	}
	_, err = s.exec(ctx, tx, `
		INSERT INTO ai_run_events (workspace_id, conversation_id, run_id, seq, event_type, payload, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, workspaceID, conversationKey, runKey, seq, eventType, string(encoded), stamp(now))
	return err
}

func (s *Service) requireOwnConversationTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, conversationKey int64, userID identity.UserID) error {
	var found int64
	err := s.queryRow(ctx, tx, `SELECT id FROM ai_conversations WHERE id = ? AND workspace_id = ? AND author_user_id = ? AND deletion_state = ?`, conversationKey, workspaceID, userID, DeletionStateActive).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrConversationNotFound
	}
	return err
}

func (s *Service) requireOwnConversation(ctx context.Context, workspaceID identity.WorkspaceID, conversationKey int64, userID identity.UserID) error {
	var found int64
	err := s.queryRow(ctx, s.db, `SELECT id FROM ai_conversations WHERE id = ? AND workspace_id = ? AND author_user_id = ? AND deletion_state = ?`, conversationKey, workspaceID, userID, DeletionStateActive).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrConversationNotFound
	}
	return err
}

func (s *Service) revokeDelegationsTx(ctx context.Context, tx *sql.Tx, runKey int64, now time.Time) error {
	_, err := s.exec(ctx, tx, `UPDATE ai_run_delegations SET revoked_at = ? WHERE run_id = ? AND revoked_at IS NULL`, stamp(now), runKey)
	return err
}

type runRow struct {
	ID                 int64
	WorkspaceID        identity.WorkspaceID
	ConversationID     int64
	AuthorUserID       identity.UserID
	SessionID          string
	AssistantMessageID int64
	Status             string
	ErrorCode          string
	Provider           string
	ProviderModel      string
	ProviderReasoning  string
	StartIntentID      string
	OutcomeState       string
	BudgetState        string
	ReservedBudget     int64
	Mode               string
}

func (s *Service) loadRunTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, conversationKey, runKey int64) (runRow, error) {
	var row runRow
	err := s.queryRow(ctx, tx, `
		SELECT id, workspace_id, conversation_id, author_user_id, session_id, assistant_message_id,
			status, error_code, provider, provider_model, provider_reasoning, start_intent_id, outcome_state, budget_state, reserved_budget_cents, mode
		FROM ai_runs WHERE id = ? AND workspace_id = ? AND conversation_id = ?
	`, runKey, workspaceID, conversationKey).Scan(
		&row.ID, &row.WorkspaceID, &row.ConversationID, &row.AuthorUserID, &row.SessionID,
		&row.AssistantMessageID, &row.Status, &row.ErrorCode, &row.Provider, &row.ProviderModel, &row.ProviderReasoning, &row.StartIntentID,
		&row.OutcomeState, &row.BudgetState, &row.ReservedBudget, &row.Mode,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return runRow{}, ErrRunNotFound
	}
	return row, err
}

const (
	maxReferences        = 8
	maxReferenceIDBytes  = 64
	maxReferenceQueryLen = 2048
)

func invalidReferenceText(value string) bool {
	if !utf8.ValidString(value) || strings.IndexFunc(value, func(r rune) bool { return r < 0x20 || r == 0x7f }) >= 0 {
		return true
	}
	return false
}

func normalizeReferences(inputs []ReferenceInput) ([]ReferenceInput, error) {
	if len(inputs) == 0 {
		return nil, nil
	}
	if len(inputs) > maxReferences {
		return nil, &InvalidError{Fields: map[string]string{"references": "Too many references; attach at most 8."}}
	}
	out := make([]ReferenceInput, 0, len(inputs))
	for _, input := range inputs {
		ref := ReferenceInput{Kind: strings.TrimSpace(input.Kind), Type: strings.TrimSpace(input.Type)}
		if invalidReferenceText(ref.Kind) || invalidReferenceText(ref.Type) {
			return nil, &InvalidError{Fields: map[string]string{"references": "The reference is invalid."}}
		}
		switch ref.Kind {
		case ReferenceKindRecord:
			ref.ID = strings.TrimSpace(input.ID)
			if strings.TrimSpace(input.Query) != "" {
				return nil, &InvalidError{Fields: map[string]string{"references": "A record reference cannot include a list query."}}
			}
			if ref.ID == "" || len(ref.ID) > maxReferenceIDBytes || invalidReferenceText(ref.ID) {
				return nil, &InvalidError{Fields: map[string]string{"references": "The record reference is invalid."}}
			}
			switch ref.Type {
			case ReferenceTypeClient, ReferenceTypeEngagement, ReferenceTypeFile:
			default:
				return nil, &InvalidError{Fields: map[string]string{"references": "The record reference type is not supported."}}
			}
		case ReferenceKindList:
			if strings.TrimSpace(input.ID) != "" {
				return nil, &InvalidError{Fields: map[string]string{"references": "A list reference cannot include a record ID."}}
			}
			ref.Query = strings.TrimSpace(input.Query)
			if len(ref.Query) > maxReferenceQueryLen || invalidReferenceText(ref.Query) {
				return nil, &InvalidError{Fields: map[string]string{"references": "The list reference query is invalid."}}
			}
			switch ref.Type {
			case ReferenceTypeClients, ReferenceTypeEngagements, ReferenceTypeFiles, ReferenceTypeTransactions:
			default:
				return nil, &InvalidError{Fields: map[string]string{"references": "The list reference type is not supported."}}
			}
		default:
			return nil, &InvalidError{Fields: map[string]string{"references": "The reference kind is invalid."}}
		}
		out = append(out, ref)
	}
	return out, nil
}

func parseStoredReferences(raw string) []ReferenceInput {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "[]" {
		return nil
	}
	var refs []ReferenceInput
	if err := json.Unmarshal([]byte(raw), &refs); err != nil {
		return nil
	}
	normalized, err := normalizeReferences(refs)
	if err != nil {
		return nil
	}
	return normalized
}

func (s *Service) resolveReferences(ctx context.Context, principal identity.Principal, workspaceID identity.WorkspaceID, refs []ReferenceInput) ([]ResolvedReference, error) {
	if len(refs) == 0 {
		return nil, nil
	}
	if s.references == nil {
		return nil, ErrReferenceUnavailable
	}
	resolved, err := s.references.Resolve(ctx, principal, workspaceID, refs)
	if err != nil {
		return nil, err
	}
	if len(resolved) != len(refs) {
		return nil, ErrReferenceUnavailable
	}
	return resolved, nil
}

func referencesAvailable(resolved []ResolvedReference) bool {
	for _, item := range resolved {
		if !item.Available {
			return false
		}
	}
	return true
}

func publicReferenceView(ref ReferenceInput, resolved ResolvedReference) ReferenceView {
	view := ReferenceView{Kind: ref.Kind, Type: ref.Type, Available: resolved.Available}
	if resolved.Available {
		view.Label = resolved.Label
		view.Summary = resolved.Summary
	}
	return view
}

func unavailableViews(refs []ReferenceInput) []ReferenceView {
	views := make([]ReferenceView, 0, len(refs))
	for _, ref := range refs {
		views = append(views, ReferenceView{Kind: ref.Kind, Type: ref.Type, Available: false})
	}
	return views
}

func (s *Service) safeReferenceViews(ctx context.Context, principal identity.Principal, workspaceID identity.WorkspaceID, refs []ReferenceInput) []ReferenceView {
	if len(refs) == 0 {
		return nil
	}
	resolved, err := s.resolveReferences(ctx, principal, workspaceID, refs)
	if err != nil {
		return unavailableViews(refs)
	}
	views := make([]ReferenceView, 0, len(resolved))
	for i, ref := range refs {
		views = append(views, publicReferenceView(ref, resolved[i]))
	}
	return views
}

func normalizeSend(input SendInput) (string, string, error) {
	fields := make(map[string]string)
	content := input.Content
	if strings.TrimSpace(content) == "" {
		fields["content"] = "Write a message before sending."
	} else if len(content) > maxContentBytes {
		fields["content"] = "The message is too long."
	}
	requestID := strings.TrimSpace(input.ClientRequestID)
	if requestID != "" && (len(requestID) > maxClientRequestIDLen || strings.ContainsFunc(requestID, func(r rune) bool {
		return !(r == '-' || r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9'))
	})) {
		fields["clientRequestId"] = "The request identifier is invalid."
	}
	if len(fields) > 0 {
		return "", "", &InvalidError{Fields: fields}
	}
	return content, requestID, nil
}

func titleFromContent(content string) string {
	line := strings.TrimSpace(strings.Split(strings.TrimSpace(content), "\n")[0])
	if runes := []rune(line); len(runes) > maxTitleRunes {
		line = string(runes[:maxTitleRunes])
	}
	if line == "" {
		return "New conversation"
	}
	return line
}

func mapRuntimeError(err error) error {
	switch {
	case errors.Is(err, workspaceai.ErrActivationBlocked):
		return ErrActivationBlocked
	case errors.Is(err, workspaceai.ErrNotConfigured), errors.Is(err, workspaceai.ErrIncomplete),
		errors.Is(err, workspaceai.ErrDisabled), errors.Is(err, workspaceai.ErrUnavailable):
		return ErrAIUnavailable
	default:
		return err
	}
}

func safeCode(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 64 {
		value = value[:64]
	}
	if value == "" {
		return "unknown"
	}
	for _, r := range value {
		if !(r == '_' || r == '-' || r == '.' || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')) {
			return "unknown"
		}
	}
	return value
}

func auditMetadata(value map[string]any) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "{}"
	}
	return string(encoded)
}

func stamp(value time.Time) string { return value.UTC().Format(time.RFC3339Nano) }

// ModelRequestKey is the unique reservation identity for one model request
// attempted within a run. Sequence starts at 1 for the initial request.
func ModelRequestKey(runID int64, sequence int) string {
	return fmt.Sprintf("run:%d:request:%d", runID, sequence)
}

func parseStamp(value string) time.Time {
	parsed, _ := time.Parse(time.RFC3339Nano, value)
	return parsed
}

func (s *Service) bind(query string) string { return database.Rebind(s.driver, query) }

func (s *Service) exec(ctx context.Context, executor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, query string, args ...any) (sql.Result, error) {
	return executor.ExecContext(ctx, s.bind(query), args...)
}

func (s *Service) queryRow(ctx context.Context, queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, query string, args ...any) *sql.Row {
	return queryer.QueryRowContext(ctx, s.bind(query), args...)
}

func (s *Service) queryRowQ(ctx context.Context, queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, query string, args ...any) *sql.Row {
	return queryer.QueryRowContext(ctx, s.bind(query), args...)
}

func randomSecret() (string, error) {
	var value [32]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(value[:]), nil
}

func hashSecret(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func validUnicode(value string) bool {
	for _, r := range value {
		if !unicode.IsPrint(r) && r != '\n' && r != '\t' && r != '\r' {
			return false
		}
	}
	return true
}
