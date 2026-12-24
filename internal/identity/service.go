package identity

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	webauthnlib "github.com/go-webauthn/webauthn/webauthn"
)

const (
	defaultSessionLifetime    = 24 * time.Hour
	defaultInvitationLifetime = 7 * 24 * time.Hour
	defaultOIDCLifetime       = 10 * time.Minute
)

var (
	dummyHashOnce sync.Once
	dummyHash     string
	dummyHashErr  error
)

type Service struct {
	db              *sql.DB
	driver          config.DatabaseDriver
	logger          *slog.Logger
	now             func() time.Time
	passwordParams  passwordParams
	dummyHash       string
	mfa             MFAConfig
	webauthn        *webauthnlib.WebAuthn
	singleWorkspace atomic.Bool
	// oauthClientLimit bounds MCP OAuth client registrations (see mcp_oauth.go).
	oauthClientLimit        int
	presetConnections       ManagedPresetConnections
	membershipRevoked       func(context.Context, *sql.Tx, WorkspaceID, UserID, time.Time) error
	membershipRevokedEffect func(context.Context, WorkspaceID, UserID)
	workspaceDeleted        func(context.Context, *sql.Tx, WorkspaceID, time.Time) error
	workspaceCleanupCheck   func(context.Context, *sql.Tx, WorkspaceID, time.Time) error
	workspaceDeletedEffect  func(context.Context, WorkspaceID)
	permissionCatalogMu     sync.RWMutex
	permissionCatalog       []RoleCatalogEntry
}

// SetMembershipRevokedHook registers an in-transaction callback for dependent
// capabilities that must revoke pending user work when membership is removed.
func (s *Service) SetMembershipRevokedHook(hook func(context.Context, *sql.Tx, WorkspaceID, UserID, time.Time) error) {
	s.membershipRevoked = hook
}

// SetMembershipRevokedEffect registers the post-commit callback used to request
// remote cancellation and reconcile dependent deletion work.
func (s *Service) SetMembershipRevokedEffect(effect func(context.Context, WorkspaceID, UserID)) {
	s.membershipRevokedEffect = effect
}

// SetWorkspaceDeletedHook registers the in-transaction callback for dependent
// capabilities that must record deletion requests when a workspace is deleted.
func (s *Service) SetWorkspaceDeletedHook(hook func(context.Context, *sql.Tx, WorkspaceID, time.Time) error) {
	s.workspaceDeleted = hook
}

// SetWorkspaceCleanupCheck registers the in-transaction check that blocks
// irreversible workspace cleanup while dependent deletion work is unresolved.
func (s *Service) SetWorkspaceCleanupCheck(check func(context.Context, *sql.Tx, WorkspaceID, time.Time) error) {
	s.workspaceCleanupCheck = check
}

// SetWorkspaceDeletedEffect registers the post-commit callback used to request
// cancellation and reconcile dependent deletion work after workspace deletion.
func (s *Service) SetWorkspaceDeletedEffect(effect func(context.Context, WorkspaceID)) {
	s.workspaceDeletedEffect = effect
}

func NewService(db *sql.DB, driver config.DatabaseDriver) (*Service, error) {
	return NewServiceWithMFA(db, driver, MFAConfig{})
}

func NewServiceWithMFA(db *sql.DB, driver config.DatabaseDriver, mfa MFAConfig) (*Service, error) {
	dummyHashOnce.Do(func() {
		dummyHash, dummyHashErr = hashPassword(
			"not-a-real-account-password",
			defaultPasswordParams,
		)
	})
	if dummyHashErr != nil {
		return nil, dummyHashErr
	}
	service := &Service{
		db:               db,
		driver:           driver,
		logger:           slog.Default(),
		now:              time.Now,
		passwordParams:   defaultPasswordParams,
		dummyHash:        dummyHash,
		mfa:              mfa,
		oauthClientLimit: defaultOAuthClientLimit,
	}
	if !mfa.Enabled {
		return service, nil
	}
	webAuthn, err := webauthnlib.New(&webauthnlib.Config{
		RPID: mfa.RelyingPartyID, RPOrigins: mfa.Origins, RPDisplayName: mfa.DisplayName,
	})
	if err != nil {
		return nil, fmt.Errorf("initialize WebAuthn: %w", err)
	}
	service.webauthn = webAuthn
	return service, nil
}

func (s *Service) BootstrapFirstOwner(
	ctx context.Context,
	input BootstrapInput,
	audit AuditContext,
) (BootstrapResult, error) {
	email, err := normalizeEmail(input.Email)
	if err != nil {
		return BootstrapResult{}, fmt.Errorf("%w: %v", ErrInvalidBootstrap, err)
	}
	workspaceName, err := validateWorkspaceName(input.WorkspaceName)
	if err != nil {
		return BootstrapResult{}, fmt.Errorf("%w: %v", ErrInvalidBootstrap, err)
	}
	workspaceLocale, err := defaultLocale(input.WorkspaceLocale)
	if err != nil {
		return BootstrapResult{}, fmt.Errorf("%w: %v", ErrInvalidBootstrap, err)
	}
	if len(input.Password) < 12 || len(input.Password) > 1024 {
		return BootstrapResult{}, fmt.Errorf(
			"%w: password must be 12 to 1024 characters", ErrInvalidBootstrap,
		)
	}
	passwordHash, err := hashPassword(input.Password, s.passwordParams)
	if err != nil {
		return BootstrapResult{}, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return BootstrapResult{}, fmt.Errorf("begin bootstrap: %w", err)
	}
	defer tx.Rollback()

	now := s.now().UTC()
	if _, err := s.exec(ctx, tx,
		"INSERT INTO bootstrap_state (id, completed_at) VALUES (?, ?)",
		1, timestamp(now),
	); err != nil {
		return BootstrapResult{}, ErrAlreadyBootstrapped
	}
	var userID UserID
	if err := s.queryRow(ctx, tx,
		"INSERT INTO users (email, password_hash, email_verified_at, created_at) VALUES (?, ?, ?, ?) RETURNING id",
		email, passwordHash, timestamp(now), timestamp(now),
	).Scan(&userID); err != nil {
		return BootstrapResult{}, fmt.Errorf("create first user: %w", err)
	}
	var workspaceID WorkspaceID
	if err := s.queryRow(ctx, tx,
		"INSERT INTO workspaces (name, locale, created_at) VALUES (?, ?, ?) RETURNING id",
		workspaceName, workspaceLocale, timestamp(now),
	).Scan(&workspaceID); err != nil {
		return BootstrapResult{}, fmt.Errorf("create first workspace: %w", err)
	}
	if err := s.recordWorkspaceCreator(ctx, tx, workspaceID, userID); err != nil {
		return BootstrapResult{}, err
	}
	if _, err := s.exec(ctx, tx, `
		INSERT INTO workspace_members (workspace_id, user_id, role, created_at)
		VALUES (?, ?, ?, ?)
	`, workspaceID, userID, Owner, timestamp(now)); err != nil {
		return BootstrapResult{}, fmt.Errorf("create first owner: %w", err)
	}
	if err := s.ensureSCIMMembership(ctx, tx, workspaceID, userID, Owner, true, timestamp(now)); err != nil {
		return BootstrapResult{}, err
	}
	if err := s.ensureSCIMGroups(ctx, tx, workspaceID, Principal{
		UserID: userID, WorkspaceID: workspaceID, AuthMethod: "bootstrap",
	}, audit); err != nil {
		return BootstrapResult{}, err
	}
	if _, err := s.exec(ctx, tx,
		"INSERT INTO instance_admins (user_id, created_at) VALUES (?, ?)",
		userID, timestamp(now),
	); err != nil {
		return BootstrapResult{}, fmt.Errorf("create instance administrator: %w", err)
	}
	if err := s.audit(ctx, tx, AuditEvent{
		EventType:     "identity.bootstrap.completed",
		ActorUserID:   userID,
		AuthMethod:    "bootstrap",
		WorkspaceID:   workspaceID,
		TargetType:    "workspace",
		TargetKey:     int64(workspaceID),
		Action:        "bootstrap",
		Outcome:       "success",
		RequestID:     audit.RequestID,
		SourceAddress: audit.SourceAddress,
		Metadata:      metadata(map[string]any{"instance_admin": true}),
		CreatedAt:     now,
	}); err != nil {
		return BootstrapResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return BootstrapResult{}, fmt.Errorf("commit bootstrap: %w", err)
	}
	return BootstrapResult{UserID: userID, WorkspaceID: workspaceID}, nil
}

func (s *Service) IsBootstrapped(ctx context.Context) (bool, error) {
	var one int
	err := s.queryRow(ctx, s.db,
		"SELECT 1 FROM bootstrap_state WHERE id = 1",
	).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (s *Service) CreateWorkspace(
	ctx context.Context,
	actor Principal,
	input WorkspaceCreateInput,
	audit AuditContext,
) (WorkspaceID, error) {
	return retryWorkspaceAdmission(ctx, func() (WorkspaceID, error) {
		return s.createWorkspace(ctx, actor, input, audit)
	})
}

func (s *Service) createWorkspace(ctx context.Context, actor Principal, input WorkspaceCreateInput, audit AuditContext) (WorkspaceID, error) {
	if actor.UserID == 0 || actor.AuthMethod == "" {
		return 0, ErrForbidden
	}
	if s.singleWorkspace.Load() {
		return 0, ErrWorkspaceCreationDisabled
	}
	if actor.AuthLevel < AuthLevelMFA {
		required, err := s.mfaRequiredForRole(ctx, actor.UserID, Owner)
		if err != nil {
			return 0, err
		}
		if required {
			return 0, ErrMFARequired
		}
	}
	name, err := validateWorkspaceName(input.Name)
	if err != nil {
		return 0, err
	}
	workspaceLocale, err := defaultLocale(input.Locale)
	if err != nil {
		return 0, err
	}
	var exists int
	if err := s.queryRow(ctx, s.db,
		"SELECT 1 FROM users WHERE id = ?", actor.UserID,
	).Scan(&exists); err != nil {
		return 0, ErrForbidden
	}
	now := s.now().UTC()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if err := s.checkWorkspaceCreatorAllowance(ctx, tx, actor.UserID); err != nil {
		if errors.Is(err, ErrWorkspaceCreatorUnknown) {
			_ = tx.Rollback()
			return 0, s.reportManagedCapacityUncertainty(ctx, actor, audit, err)
		}
		return 0, err
	}
	var workspaceID WorkspaceID
	if err := s.queryRow(ctx, tx,
		"INSERT INTO workspaces (name, locale, created_at) VALUES (?, ?, ?) RETURNING id",
		name, workspaceLocale, timestamp(now),
	).Scan(&workspaceID); err != nil {
		return 0, fmt.Errorf("create workspace: %w", err)
	}
	if err := s.recordWorkspaceCreator(ctx, tx, workspaceID, actor.UserID); err != nil {
		return 0, err
	}
	if _, err := s.exec(ctx, tx, `
		INSERT INTO workspace_members (workspace_id, user_id, role, created_at)
		VALUES (?, ?, ?, ?)
	`, workspaceID, actor.UserID, Owner, timestamp(now)); err != nil {
		return 0, fmt.Errorf("create workspace owner: %w", err)
	}
	if err := s.ensureSCIMMembership(ctx, tx, workspaceID, actor.UserID, Owner, true, timestamp(now)); err != nil {
		return 0, err
	}
	if err := s.ensureSCIMGroups(ctx, tx, workspaceID, actor, audit); err != nil {
		return 0, err
	}
	if err := s.audit(ctx, tx, AuditEvent{
		EventType: "workspace.created", ActorUserID: actor.UserID,
		AuthMethod: actor.AuthMethod, WorkspaceID: workspaceID,
		TargetType: "workspace", TargetKey: int64(workspaceID),
		Action: "workspace.create", Outcome: "success",
		RequestID: audit.RequestID, SourceAddress: audit.SourceAddress,
		Metadata: "{}", CreatedAt: now,
	}); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return workspaceID, nil
}

func (s *Service) AuthenticateLocal(
	ctx context.Context,
	email string,
	password string,
) (UserID, error) {
	normalized, normalizeErr := normalizeEmail(email)
	var userID UserID
	var encoded string
	err := sql.ErrNoRows
	if normalizeErr == nil {
		err = s.queryRow(ctx, s.db,
			"SELECT id, password_hash FROM users WHERE email = ?",
			normalized,
		).Scan(&userID, &encoded)
	}
	if err != nil {
		encoded = s.dummyHash
	}
	valid := verifyPassword(password, encoded)
	if err != nil || !valid {
		return 0, ErrInvalidCredentials
	}
	return userID, nil
}

func (s *Service) ReauthenticateLocal(
	ctx context.Context,
	userID UserID,
	password string,
) error {
	var encoded string
	if err := s.queryRow(ctx, s.db,
		"SELECT password_hash FROM users WHERE id = ?", userID,
	).Scan(&encoded); err != nil || encoded == "" || !verifyPassword(password, encoded) {
		return ErrInvalidCredentials
	}
	return nil
}

func (s *Service) Authorize(
	ctx context.Context,
	userID UserID,
	workspaceID WorkspaceID,
	permission Permission,
) (Principal, error) {
	if permission == "" {
		return Principal{}, ErrForbidden
	}
	return s.authorize(ctx, s.db, userID, workspaceID, permission)
}

func (s *Service) authorize(
	ctx context.Context,
	queryer rowQueryer,
	userID UserID,
	workspaceID WorkspaceID,
	permission Permission,
) (Principal, error) {
	var memberID MemberID
	var role Role
	if err := s.queryRow(ctx, queryer, `
		SELECT m.id, m.role FROM workspace_members m
		WHERE m.workspace_id = ? AND m.user_id = ?
		AND NOT EXISTS (SELECT 1 FROM managed_workspace_deletions d WHERE d.workspace_id = m.workspace_id)
	`, workspaceID, userID).Scan(&memberID, &role); err != nil {
		return Principal{}, ErrForbidden
	}
	permissions, err := s.workspaceMemberPermissions(ctx, queryer, workspaceID, memberID, role)
	if err != nil {
		return Principal{}, err
	}
	if permission != "" && !permissions[permission] {
		return Principal{}, ErrForbidden
	}
	if feature := featureForPermission(permission); feature != "" {
		allowed, err := s.featureAvailable(ctx, queryer, workspaceID, feature)
		if err != nil {
			return Principal{}, err
		}
		if !allowed {
			return Principal{}, ErrForbidden
		}
	}
	return Principal{
		UserID:      userID,
		WorkspaceID: workspaceID,
		Role:        role,
		Permissions: permissions,
		AuthMethod:  "session",
	}, nil
}

func (s *Service) AuthorizePrincipal(
	ctx context.Context,
	actor Principal,
	workspaceID WorkspaceID,
	permission Permission,
) (Principal, error) {
	return s.authorizePrincipal(ctx, s.db, actor, workspaceID, permission)
}

func (s *Service) AuthorizePrincipalInTx(
	ctx context.Context,
	tx *sql.Tx,
	actor Principal,
	workspaceID WorkspaceID,
	permission Permission,
) (Principal, error) {
	return s.authorizePrincipal(ctx, tx, actor, workspaceID, permission)
}

func (s *Service) ListWorkspaces(
	ctx context.Context,
	userID UserID,
) ([]WorkspaceSummary, error) {
	rows, err := s.db.QueryContext(ctx, s.bind(`
		SELECT w.id, w.name, m.role, w.locale
		FROM workspace_members m
		JOIN workspaces w ON w.id = m.workspace_id
		WHERE m.user_id = ? AND NOT EXISTS (SELECT 1 FROM managed_workspace_deletions d WHERE d.workspace_id = w.id)
		ORDER BY lower(w.name), w.id
	`), userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	workspaces := make([]WorkspaceSummary, 0)
	for rows.Next() {
		var workspace WorkspaceSummary
		if err := rows.Scan(&workspace.ID, &workspace.Name, &workspace.Role, &workspace.Locale); err != nil {
			return nil, err
		}
		workspaces = append(workspaces, workspace)
	}
	return workspaces, rows.Err()
}

// ListWorkspacesWithDefault returns the accessible workspaces in display order
// plus the oldest accessible membership, derived in the same query so callers
// avoid a second default-workspace read.
func (s *Service) ListWorkspacesWithDefault(
	ctx context.Context,
	userID UserID,
) ([]WorkspaceSummary, WorkspaceID, bool, error) {
	rows, err := s.db.QueryContext(ctx, s.bind(`
		SELECT w.id, w.name, m.role, w.locale,
			m.workspace_id = (
				SELECT m2.workspace_id FROM workspace_members m2
				WHERE m2.user_id = m.user_id
				AND NOT EXISTS (SELECT 1 FROM managed_workspace_deletions d WHERE d.workspace_id = m2.workspace_id)
				ORDER BY m2.created_at, m2.workspace_id LIMIT 1
			)
		FROM workspace_members m
		JOIN workspaces w ON w.id = m.workspace_id
		WHERE m.user_id = ? AND NOT EXISTS (SELECT 1 FROM managed_workspace_deletions d WHERE d.workspace_id = w.id)
		ORDER BY lower(w.name), w.id
	`), userID)
	if err != nil {
		return nil, 0, false, err
	}
	defer rows.Close()
	workspaces := make([]WorkspaceSummary, 0)
	var defaultID WorkspaceID
	hasDefault := false
	for rows.Next() {
		var workspace WorkspaceSummary
		var isDefault bool
		if err := rows.Scan(&workspace.ID, &workspace.Name, &workspace.Role, &workspace.Locale, &isDefault); err != nil {
			return nil, 0, false, err
		}
		workspaces = append(workspaces, workspace)
		if isDefault {
			defaultID = workspace.ID
			hasDefault = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, 0, false, err
	}
	return workspaces, defaultID, hasDefault, nil
}

// DefaultWorkspaceID returns the workspace a user lands in by default: their
// oldest membership. The boolean is false when the user has no memberships.
func (s *Service) DefaultWorkspaceID(
	ctx context.Context,
	userID UserID,
) (WorkspaceID, bool, error) {
	var workspaceID WorkspaceID
	err := s.db.QueryRowContext(ctx, s.bind(`
		SELECT m.workspace_id FROM workspace_members m
		WHERE m.user_id = ? AND NOT EXISTS (SELECT 1 FROM managed_workspace_deletions d WHERE d.workspace_id = m.workspace_id)
		ORDER BY m.created_at, m.workspace_id LIMIT 1
	`), userID).Scan(&workspaceID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return workspaceID, true, nil
}

func (s *Service) ListMembers(
	ctx context.Context,
	actor Principal,
) ([]MemberSummary, error) {
	if s.require(ctx, actor, MembersRead) != nil {
		return nil, ErrForbidden
	}
	rows, err := s.db.QueryContext(ctx, s.bind(`
		SELECT m.id, m.user_id, u.email, m.role, m.created_at
		FROM workspace_members m JOIN users u ON u.id = m.user_id
		WHERE m.workspace_id = ? ORDER BY lower(u.email), m.user_id
	`), actor.WorkspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	members := make([]MemberSummary, 0)
	for rows.Next() {
		var member MemberSummary
		var createdAt string
		if err := rows.Scan(&member.ID, &member.UserID, &member.Email, &member.Role, &createdAt); err != nil {
			return nil, err
		}
		member.CreatedAt, err = parseTimestamp(createdAt)
		if err != nil {
			return nil, err
		}
		members = append(members, member)
	}
	return members, rows.Err()
}

func (s *Service) ListAuditHistory(
	ctx context.Context,
	actor Principal,
	workspaceID WorkspaceID,
) ([]AuditHistoryEntry, error) {
	current, err := s.AuthorizePrincipal(ctx, actor, workspaceID, AuditRead)
	if err != nil {
		return nil, ErrForbidden
	}
	rows, err := s.db.QueryContext(ctx, s.bind(`
		SELECT event_type, actor_user_id, auth_method, target_type,
			action, outcome, created_at, CASE
				WHEN event_type IN ('transactions.category.create', 'transactions.category.rename', 'transactions.category.archive') AND target_type = 'transactions_category' THEN metadata
				WHEN event_type IN ('transactions.method.created', 'transactions.method.updated') AND target_type = 'transactions_method' THEN metadata
				WHEN event_type LIKE 'assistant.%' THEN metadata
				ELSE '{}' END
		FROM audit_events
		WHERE workspace_id = ?
		ORDER BY created_at DESC, id DESC
		LIMIT ?
	`), workspaceID, AuditHistoryLimit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	history := make([]AuditHistoryEntry, 0, AuditHistoryLimit)
	for rows.Next() {
		var entry AuditHistoryEntry
		var actorUserID sql.NullInt64
		var createdAt string
		var safeMetadata string
		if err := rows.Scan(
			&entry.EventType, &actorUserID, &entry.AuthMethod, &entry.TargetType,
			&entry.Action, &entry.Outcome, &createdAt, &safeMetadata,
		); err != nil {
			return nil, err
		}
		if current.Permissions["payment_methods:read"] && entry.TargetType == "transactions_method" && (entry.EventType == "transactions.method.created" || entry.EventType == "transactions.method.updated") {
			var detail struct {
				MethodID string `json:"methodId"`
			}
			if json.Unmarshal([]byte(safeMetadata), &detail) == nil && safeTransactionsMethodID(detail.MethodID) {
				entry.TargetLabel = detail.MethodID
			}
		}
		if actorUserID.Valid {
			// A stored actor key must be a positive user key; anything else is corrupt.
			if actorUserID.Int64 <= 0 {
				return nil, ErrInvalidShortID
			}
			if current.Permissions[MembersRead] {
				entry.ActorUserID = UserID(actorUserID.Int64)
			}
		}
		if current.Permissions["expense_categories:read"] && (entry.EventType == "transactions.category.create" || entry.EventType == "transactions.category.rename" || entry.EventType == "transactions.category.archive") && entry.TargetType == "transactions_category" {
			var names struct {
				Name   string `json:"name"`
				Before string `json:"before"`
				After  string `json:"after"`
			}
			if json.Unmarshal([]byte(safeMetadata), &names) == nil {
				if entry.EventType != "transactions.category.rename" {
					entry.CategoryName = names.Name
				}
				entry.CategoryPreviousName, entry.CategoryNewName = names.Before, names.After
			}
		}
		if strings.HasPrefix(entry.EventType, "assistant.") {
			projectAssistantAuditEntry(&entry, safeMetadata)
		}
		entry.CreatedAt, err = parseTimestamp(createdAt)
		if err != nil {
			return nil, err
		}
		history = append(history, entry)
	}
	return history, rows.Err()
}

// projectAssistantAuditEntry reads only allowlisted metadata keys for
// assistant.* events. Stored metadata is untrusted JSON: strings are bounded,
// control characters are removed, and operations, decisions, and modes must
// match known identifier/enum forms. Prompt, completion, arguments, and other
// stored metadata never reach the browser projection.
func projectAssistantAuditEntry(entry *AuditHistoryEntry, raw string) {
	entry.AIAction = true
	var metadata map[string]json.RawMessage
	if json.Unmarshal([]byte(raw), &metadata) == nil {
		entry.Operation = firstAuditIdentifier(metadata, "operation", "toolName")
		entry.TargetLabel = firstAuditText(metadata, "targetSummary", "targetLabel")
		entry.ApprovalDecision = projectedApprovalDecision(metadata)
		entry.ActionMode = firstAuditMode(metadata, "mode", "toMode", "fromMode")
		entry.ExceptionUsed = projectedExceptionUse(metadata)
	}
	if entry.Operation == "" && safeAuditIdentifier(entry.Action) {
		entry.Operation = entry.Action
	}
}

func auditMetadataString(metadata map[string]json.RawMessage, key string) (string, bool) {
	raw, ok := metadata[key]
	if !ok {
		return "", false
	}
	var value string
	if json.Unmarshal(raw, &value) != nil {
		return "", false
	}
	return value, true
}

func safeAuditIdentifier(value string) bool {
	if value == "" || len(value) > 128 {
		return false
	}
	for _, r := range value {
		if r == '-' || r == '_' || r == '.' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			continue
		}
		return false
	}
	return true
}

func firstAuditIdentifier(metadata map[string]json.RawMessage, keys ...string) string {
	for _, key := range keys {
		if value, ok := auditMetadataString(metadata, key); ok && safeAuditIdentifier(value) {
			return value
		}
	}
	return ""
}

func safeAuditText(value string) string {
	value = strings.ToValidUTF8(value, "")
	value = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, value)
	value = strings.Join(strings.Fields(value), " ")
	if value == "" {
		return ""
	}
	runes := []rune(value)
	if len(runes) > 200 {
		value = string(runes[:200])
	}
	return value
}

func firstAuditText(metadata map[string]json.RawMessage, keys ...string) string {
	for _, key := range keys {
		if value, ok := auditMetadataString(metadata, key); ok {
			if sanitized := safeAuditText(value); sanitized != "" {
				return sanitized
			}
		}
	}
	return ""
}

func normalizeAuditApprovalDecision(value string) string {
	switch value {
	case "approve", "approved":
		return "approved"
	case "reject", "rejected":
		return "rejected"
	case "auto":
		return "auto"
	case "pending":
		return "pending"
	case "cancel", "canceled", "cancelled":
		return "canceled"
	case "supersede", "superseded":
		return "superseded"
	default:
		return ""
	}
}

func projectedApprovalDecision(metadata map[string]json.RawMessage) string {
	if value, ok := auditMetadataString(metadata, "decision"); ok {
		if normalized := normalizeAuditApprovalDecision(value); normalized != "" {
			return normalized
		}
	}
	if value, ok := auditMetadataString(metadata, "status"); ok {
		switch value {
		case "pending", "canceled", "superseded":
			return value
		}
	}
	return ""
}

func normalizeAuditMode(value string) string {
	switch value {
	case "require_approval", "auto", "unrestricted":
		return value
	default:
		return ""
	}
}

func firstAuditMode(metadata map[string]json.RawMessage, keys ...string) string {
	for _, key := range keys {
		if value, ok := auditMetadataString(metadata, key); ok {
			if normalized := normalizeAuditMode(value); normalized != "" {
				return normalized
			}
		}
	}
	return ""
}

func projectedExceptionUse(metadata map[string]json.RawMessage) bool {
	if raw, ok := metadata["exceptionUsed"]; ok {
		var used bool
		if json.Unmarshal(raw, &used) == nil {
			return used
		}
	}
	return firstAuditIdentifier(metadata, "exception", "exceptionName") != ""
}

func safeTransactionsMethodID(value string) bool {
	switch value {
	case "check", "transfer", "cash", "card":
		return true
	}
	suffix, ok := strings.CutPrefix(value, "method-")
	if !ok || len(suffix) == 0 || len(suffix) > 3 {
		return false
	}
	for _, digit := range suffix {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	return true
}

func (s *Service) authorizePrincipal(
	ctx context.Context,
	queryer rowQueryer,
	actor Principal,
	workspaceID WorkspaceID,
	permission Permission,
) (Principal, error) {
	if actor.WorkspaceID != workspaceID {
		return Principal{}, ErrForbidden
	}
	current, err := s.authorize(ctx, queryer, actor.UserID, workspaceID, permission)
	if err != nil {
		return Principal{}, err
	}
	current.AuthMethod = actor.AuthMethod
	current.AuthLevel = actor.AuthLevel
	current.TokenKind, current.TokenKey = actor.TokenKind, actor.TokenKey
	current.sessionID, current.oauthTokenID, current.credentialScopes = actor.sessionID, actor.oauthTokenID, actor.credentialScopes
	if permission != "" && !s.credentialAllows(ctx, queryer, actor, permission) {
		return Principal{}, ErrForbidden
	}
	if actor.TokenKind != "" || actor.AuthMethod == "api_token" || actor.AuthMethod == "scim_token" || actor.AuthMethod == "mcp_oauth" {
		for granted := range current.Permissions {
			if !s.credentialAllows(ctx, queryer, actor, granted) {
				delete(current.Permissions, granted)
			}
		}
	}
	return current, nil
}

func (s *Service) IsInstanceAdmin(ctx context.Context, userID UserID) bool {
	var one int
	return s.queryRow(ctx, s.db,
		"SELECT 1 FROM instance_admins WHERE user_id = ?",
		userID,
	).Scan(&one) == nil
}

func (s *Service) AddMember(
	ctx context.Context,
	actor Principal,
	userID UserID,
	role Role,
	audit AuditContext,
	roleIDs ...WorkspaceRoleID,
) error {
	_, err := retryMembershipAdmission(ctx, func() (WorkspaceID, error) {
		return 0, s.addMember(ctx, actor, userID, role, audit, roleIDs...)
	})
	return err
}

func (s *Service) addMember(
	ctx context.Context,
	actor Principal,
	userID UserID,
	role Role,
	audit AuditContext,
	roleIDs ...WorkspaceRoleID,
) (resultErr error) {
	defer func() {
		if errors.Is(resultErr, ErrForbidden) {
			s.auditMembershipDenial(ctx, actor, "user", int64(userID), "member.add", audit)
		}
	}()
	if s.require(ctx, actor, MembersCreate) != nil || (role != Admin && role != Member) || (role != Admin && len(roleIDs) == 0) {
		return ErrForbidden
	}
	seen := make(map[WorkspaceRoleID]bool, len(roleIDs))
	for _, roleID := range roleIDs {
		if roleID == "" || seen[roleID] {
			return ErrInvalidRole
		}
		seen[roleID] = true
	}
	now := s.now().UTC()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.lockOwnershipWorkspace(ctx, tx, actor.WorkspaceID); err != nil {
		return err
	}
	if err := s.lockInvitationRoles(ctx, tx, actor.WorkspaceID); err != nil {
		return err
	}
	currentActor, err := s.authorizePrincipal(ctx, tx, actor, actor.WorkspaceID, MembersCreate)
	if err != nil {
		return err
	}
	if role == Admin && currentActor.Role != Owner {
		return ErrForbidden
	}
	graph, err := s.loadWorkspaceRoleGraph(ctx, tx, actor.WorkspaceID)
	if err != nil {
		return err
	}
	for _, roleID := range roleIDs {
		if _, ok := graph[roleID]; !ok {
			return ErrInvalidRole
		}
	}
	if currentActor.Role != Owner && currentActor.Role != Admin || currentActor.TokenKind != "" || currentActor.AuthMethod == "api_token" || currentActor.AuthMethod == "scim_token" {
		grants, err := effectiveWorkspaceRoleGrants(graph, roleIDs)
		if err != nil {
			return err
		}
		for _, grant := range grants {
			if !currentActor.Permissions[grant.Permission] {
				return ErrForbidden
			}
		}
	}
	var userExists, alreadyMember bool
	if err := s.queryRow(ctx, tx, `SELECT EXISTS(SELECT 1 FROM users WHERE id = ?), EXISTS(SELECT 1 FROM workspace_members WHERE workspace_id = ? AND user_id = ?)`, userID, actor.WorkspaceID, userID).Scan(&userExists, &alreadyMember); err != nil {
		return err
	}
	if !userExists || alreadyMember {
		if !currentActor.Permissions[MembersRead] {
			return nil
		}
		if !userExists {
			return ErrNotFound
		}
		return errors.New("user is already a workspace member")
	}
	if err := s.admitManagedWorkspaceGrowth(ctx, tx, actor.WorkspaceID, 0, 1); err != nil {
		if errors.Is(err, ErrManagedWorkspaceCapacityUncertain) {
			_ = tx.Rollback()
			return s.reportManagedCapacityUncertainty(ctx, actor, audit, err)
		}
		return err
	}
	var memberID MemberID
	if err := s.queryRow(ctx, tx, `
		INSERT INTO workspace_members (workspace_id, user_id, role, created_at)
		VALUES (?, ?, ?, ?) RETURNING id
	`, actor.WorkspaceID, userID, role, timestamp(now)).Scan(&memberID); err != nil {
		return fmt.Errorf("add workspace member: %w", err)
	}
	for _, roleID := range roleIDs {
		if _, err := s.exec(ctx, tx, `INSERT INTO workspace_role_assignments (workspace_id, member_id, role_id) VALUES (?, ?, ?)`, actor.WorkspaceID, memberID, roleID); err != nil {
			return err
		}
	}
	if err := s.ensureSCIMMembership(ctx, tx, actor.WorkspaceID, userID, role, true, timestamp(now)); err != nil {
		return err
	}
	if err := s.audit(ctx, tx, AuditEvent{
		EventType: "workspace.member.added", ActorUserID: actor.UserID,
		AuthMethod: actor.AuthMethod, WorkspaceID: actor.WorkspaceID,
		TargetType: "user", TargetKey: int64(userID), Action: "member.add",
		Outcome: "success", RequestID: audit.RequestID,
		SourceAddress: audit.SourceAddress,
		Metadata:      metadata(map[string]any{"role": role, "roles": roleIDs}), CreatedAt: now,
	}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	notificationErr := s.notifyMembershipChange(ctx, actor.WorkspaceID, userID, "Workspace membership added")
	if notificationErr != nil && !currentActor.Permissions[MembersRead] {
		s.logger.Error("workspace membership notification failed", "workspace_id", actor.WorkspaceID.String())
		return nil
	}
	return notificationErr
}

func (s *Service) ChangeMemberRole(
	ctx context.Context,
	actor Principal,
	memberID MemberID,
	role Role,
	audit AuditContext,
) (resultErr error) {
	defer func() {
		if errors.Is(resultErr, ErrForbidden) || errors.Is(resultErr, ErrLastOwner) {
			s.auditMembershipDenial(ctx, actor, "workspace_member", int64(memberID), "member.role.change", audit)
		}
	}()
	if s.require(ctx, actor, MembersManage) != nil || (role != Admin && role != Member) {
		return ErrForbidden
	}
	now := s.now().UTC()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.lockOwnershipWorkspace(ctx, tx, actor.WorkspaceID); err != nil {
		return err
	}
	currentActor, err := s.authorizePrincipal(ctx, tx, actor, actor.WorkspaceID, MembersManage)
	if err != nil {
		return ErrForbidden
	}
	var userID UserID
	var current Role
	if err := s.queryRow(ctx, tx, `
		SELECT user_id, role FROM workspace_members
		WHERE workspace_id = ? AND id = ?
	`, actor.WorkspaceID, memberID).Scan(&userID, &current); err != nil {
		return ErrNotFound
	}
	if current == Owner {
		return ErrLastOwner
	}
	if (current == Admin || role == Admin) && currentActor.Role != Owner {
		return ErrForbidden
	}
	if _, err := s.exec(ctx, tx, `
		UPDATE workspace_members SET role = ?, management_role_revision = management_role_revision + CASE WHEN role <> ? THEN 1 ELSE 0 END
		WHERE workspace_id = ? AND user_id = ?
	`, role, role, actor.WorkspaceID, userID); err != nil {
		return err
	}
	if err := s.ensureSCIMMembership(ctx, tx, actor.WorkspaceID, userID, role, true, timestamp(now)); err != nil {
		return err
	}
	if err := s.audit(ctx, tx, AuditEvent{
		EventType: "workspace.member.role_changed", ActorUserID: actor.UserID,
		AuthMethod: actor.AuthMethod, WorkspaceID: actor.WorkspaceID,
		TargetType: "user", TargetKey: int64(userID), Action: "member.role.change",
		Outcome: "success", RequestID: audit.RequestID,
		SourceAddress: audit.SourceAddress,
		Metadata:      metadata(map[string]any{"from": current, "to": role}), CreatedAt: now,
	}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return s.notifyMembershipChange(ctx, actor.WorkspaceID, userID, "Workspace admin status changed")
}

func (s *Service) RemoveMember(
	ctx context.Context,
	actor Principal,
	memberID MemberID,
	audit AuditContext,
) (resultErr error) {
	concealedDenial := false
	defer func() {
		if concealedDenial || errors.Is(resultErr, ErrForbidden) || errors.Is(resultErr, ErrLastOwner) {
			s.auditMembershipDenial(ctx, actor, "workspace_member", int64(memberID), "member.remove", audit)
		}
	}()
	now := s.now().UTC()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.lockOwnershipWorkspace(ctx, tx, actor.WorkspaceID); err != nil {
		return err
	}
	currentActor, err := s.authorizePrincipal(ctx, tx, actor, actor.WorkspaceID, "")
	if err != nil {
		return err
	}
	if actor.sessionID != "" && !s.credentialAllows(ctx, tx, actor, "") {
		return ErrForbidden
	}
	_, deleteErr := s.authorizePrincipal(ctx, tx, actor, actor.WorkspaceID, MembersDelete)
	if deleteErr != nil && !errors.Is(deleteErr, ErrForbidden) {
		return deleteErr
	}
	canDelete := deleteErr == nil
	conceal := func(err error) error {
		concealedDenial = true
		if canDelete && !currentActor.Permissions[MembersRead] {
			return nil
		}
		return err
	}
	var userID UserID
	var role Role
	if err := s.queryRow(ctx, tx, `
		SELECT user_id, role FROM workspace_members
		WHERE workspace_id = ? AND id = ?
	`, actor.WorkspaceID, memberID).Scan(&userID, &role); err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if !canDelete {
			return ErrForbidden
		}
		return conceal(ErrNotFound)
	}
	self := actor.UserID == userID && actor.TokenKind == "" && actor.AuthMethod != "api_token" && actor.AuthMethod != "scim_token"
	if !self && !canDelete {
		return ErrForbidden
	}
	if role == Owner {
		return conceal(ErrLastOwner)
	}
	if role == Admin && currentActor.Role != Owner && !self {
		return conceal(ErrForbidden)
	}
	if err := s.removeWorkspaceMembershipTx(ctx, tx, actor, userID, audit, now); err != nil {
		return err
	}
	if err := s.syncSCIMMembership(ctx, tx, actor.WorkspaceID, userID, role, false, timestamp(now)); err != nil {
		return err
	}
	var ownerID UserID
	if err := s.queryRow(ctx, tx, `SELECT user_id FROM workspace_members WHERE workspace_id = ? AND role = ?`, actor.WorkspaceID, Owner).Scan(&ownerID); err != nil {
		return err
	}
	if err := s.audit(ctx, tx, AuditEvent{
		EventType: "workspace.member.removed", ActorUserID: actor.UserID,
		AuthMethod: actor.AuthMethod, WorkspaceID: actor.WorkspaceID,
		TargetType: "user", TargetKey: int64(userID), Action: "member.remove",
		Outcome: "success", RequestID: audit.RequestID,
		SourceAddress: audit.SourceAddress, Metadata: "{}", CreatedAt: now,
	}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if s.membershipRevokedEffect != nil {
		s.membershipRevokedEffect(ctx, actor.WorkspaceID, userID)
	}
	notificationErr := s.notifyMembershipRemoval(ctx, actor.WorkspaceID, ownerID, userID, self)
	if notificationErr != nil && !self && !currentActor.Permissions[MembersRead] {
		s.logger.Error("workspace membership notification failed", "workspace_id", actor.WorkspaceID.String())
		return nil
	}
	return notificationErr
}

func (s *Service) removeWorkspaceMembershipTx(ctx context.Context, tx *sql.Tx, actor Principal, userID UserID, audit AuditContext, now time.Time) error {
	result, err := s.exec(ctx, tx, `DELETE FROM workspace_ownership_transfers WHERE workspace_id = ? AND target_user_id = ?`, actor.WorkspaceID, userID)
	if err != nil {
		return err
	}
	if changed, _ := result.RowsAffected(); changed != 0 {
		if err := s.audit(ctx, tx, AuditEvent{EventType: "workspace.ownership.cancelled", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: actor.WorkspaceID, TargetType: "user", TargetKey: int64(userID), Action: "ownership.cancel", Outcome: "success", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress, Metadata: "{}", CreatedAt: now}); err != nil {
			return err
		}
	}
	if _, err := s.exec(ctx, tx, `UPDATE api_tokens SET revoked_at = ? WHERE workspace_id = ? AND user_id = ? AND revoked_at IS NULL`, timestamp(now), actor.WorkspaceID, userID); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `UPDATE oauth_tokens SET revoked_at = ? WHERE revoked_at IS NULL AND grant_id IN (SELECT id FROM oauth_grants WHERE workspace_id = ? AND user_id = ?)`, timestamp(now), actor.WorkspaceID, userID); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `UPDATE oauth_grants SET revoked_at = ? WHERE workspace_id = ? AND user_id = ? AND revoked_at IS NULL`, timestamp(now), actor.WorkspaceID, userID); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `UPDATE scim_tokens SET revoked_at = ? WHERE created_by_user_id = ? AND workspace_id = ? AND revoked_at IS NULL`, timestamp(now), userID, actor.WorkspaceID); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `DELETE FROM workspace_role_previews WHERE workspace_id = ? AND actor_user_id = ?`, actor.WorkspaceID, userID); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `DELETE FROM ownership_reauthentication_proofs WHERE workspace_id = ? AND user_id = ?`, actor.WorkspaceID, userID); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `DELETE FROM ownership_oidc_requests WHERE workspace_id = ? AND state_hash IN (SELECT state_hash FROM oidc_transactions WHERE user_id = ?)`, actor.WorkspaceID, userID); err != nil {
		return err
	}
	if err := s.clearMemberAssignments(ctx, tx, actor.WorkspaceID, userID); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `INSERT INTO workspace_role_revisions (workspace_id, revision) VALUES (?, 1) ON CONFLICT(workspace_id) DO UPDATE SET revision = workspace_role_revisions.revision + 1`, actor.WorkspaceID); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `UPDATE managed_workspace_grant_proposals SET proposer_role_revision = -1 WHERE managing_workspace_id = ? AND proposed_by_user_id = ? AND resolved_at IS NULL`, actor.WorkspaceID, userID); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `DELETE FROM managed_workspace_grant_reviews WHERE managing_workspace_id = ? AND actor_user_id = ?`, actor.WorkspaceID, userID); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `DELETE FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, actor.WorkspaceID, userID); err != nil {
		return err
	}
	if s.membershipRevoked != nil {
		if err := s.membershipRevoked(ctx, tx, actor.WorkspaceID, userID, now); err != nil {
			return err
		}
	}
	_, err = s.exec(ctx, tx, `DELETE FROM workspace_notification_preferences WHERE workspace_id = ? AND user_id = ?`, actor.WorkspaceID, userID)
	return err
}

func (s *Service) clearMemberAssignments(ctx context.Context, tx *sql.Tx, workspaceID WorkspaceID, userID UserID) error {
	if _, err := s.exec(ctx, tx, "UPDATE engagements SET assignee_id = NULL WHERE workspace_id = ? AND assignee_id = ?", workspaceID, userID); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, "UPDATE engagements SET action_version = CASE WHEN action_version = 9223372036854775807 THEN NULL ELSE action_version + 1 END WHERE workspace_id = ? AND id IN (SELECT engagement_id FROM engagement_next_actions WHERE workspace_id = ? AND owner_id = ?)", workspaceID, workspaceID, userID); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, "UPDATE engagement_next_actions SET owner_id = NULL, version = (SELECT action_version FROM engagements WHERE engagements.workspace_id = engagement_next_actions.workspace_id AND engagements.id = engagement_next_actions.engagement_id) WHERE workspace_id = ? AND owner_id = ?", workspaceID, userID); err != nil {
		return err
	}
	_, err := s.exec(ctx, tx, "UPDATE scheduling_resources SET user_id = NULL WHERE workspace_id = ? AND user_id = ?", workspaceID, userID)
	return err
}

func normalizeEmail(raw string) (string, error) {
	value := strings.ToLower(strings.TrimSpace(raw))
	if value == "" || len(value) > 320 {
		return "", errors.New("email is invalid")
	}
	parsed, err := mail.ParseAddress(value)
	if err != nil || parsed.Address != value {
		return "", errors.New("email is invalid")
	}
	return value, nil
}

var ErrInvalidWorkspaceName = errors.New("workspace name must be 1 to 120 characters")

func validateWorkspaceName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" || len(name) > 120 {
		return "", ErrInvalidWorkspaceName
	}
	return name, nil
}

func timestamp(value time.Time) string {
	return value.UTC().Format("2006-01-02T15:04:05.000000000Z")
}

func parseTimestamp(value string) (time.Time, error) {
	return time.Parse(time.RFC3339Nano, value)
}

func metadata(value map[string]any) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "{}"
	}
	return string(encoded)
}

func (s *Service) bind(query string) string {
	return database.Rebind(s.driver, query)
}

type queryExecutor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

type rowQueryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func (s *Service) exec(
	ctx context.Context,
	executor queryExecutor,
	query string,
	args ...any,
) (sql.Result, error) {
	return executor.ExecContext(ctx, s.bind(query), args...)
}

func (s *Service) queryRow(
	ctx context.Context,
	queryer rowQueryer,
	query string,
	args ...any,
) *sql.Row {
	return queryer.QueryRowContext(ctx, s.bind(query), args...)
}

func (s *Service) audit(
	ctx context.Context,
	executor queryExecutor,
	event AuditEvent,
) error {
	if event.Metadata == "" {
		event.Metadata = "{}"
	}
	// The database assigns the integer key, which is never reused on SQLite.
	_, err := s.exec(ctx, executor, `
		INSERT INTO audit_events (
			event_type, actor_user_id, auth_method, workspace_id,
			target_type, target_key, action, outcome, request_id,
			source_address, metadata, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, event.EventType, nullableUserID(event.ActorUserID), event.AuthMethod,
		nullableWorkspaceID(event.WorkspaceID), event.TargetType, nullableTargetKey(event.TargetKey),
		event.Action, event.Outcome, nullable(event.RequestID),
		nullable(event.SourceAddress), event.Metadata, timestamp(event.CreatedAt))
	if err != nil {
		return fmt.Errorf("record audit event: %w", err)
	}
	return nil
}

func (s *Service) RecordAuditInTx(
	ctx context.Context,
	tx *sql.Tx,
	event AuditEvent,
) error {
	return s.audit(ctx, tx, event)
}

func (s *Service) RecordAudit(ctx context.Context, event AuditEvent) error {
	return s.audit(ctx, s.db, event)
}

func nullable(value string) any {
	if value == "" {
		return nil
	}
	return value
}

// nullableTargetKey stores a key-less target as SQL NULL.
func nullableTargetKey(key int64) any {
	if key <= 0 {
		return nil
	}
	return key
}

func (s *Service) require(
	ctx context.Context,
	actor Principal,
	permission Permission,
) error {
	if _, err := s.AuthorizePrincipal(
		ctx, actor, actor.WorkspaceID, permission,
	); err != nil {
		return ErrForbidden
	}
	return nil
}

func (s *Service) requireTx(
	ctx context.Context,
	tx *sql.Tx,
	actor Principal,
	permission Permission,
) error {
	if _, err := s.authorizePrincipal(
		ctx, tx, actor, actor.WorkspaceID, permission,
	); err != nil {
		return ErrForbidden
	}
	return nil
}
