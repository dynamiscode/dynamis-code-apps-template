package identity

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

const ownershipTransferLifetime = 7 * 24 * time.Hour

type OwnershipTransferRequest struct {
	WorkspaceID    WorkspaceID
	OwnerUserID    UserID
	TargetMemberID MemberID
	TargetUserID   UserID
	CreatedAt      time.Time
	ExpiresAt      time.Time
}

var ErrInvalidOwnershipTransfer = errors.New("ownership transfer is invalid or expired")

// ErrOwnershipNotification means the transition committed but its notification failed.
var ErrOwnershipNotification = errors.New("ownership change committed but notification failed")

func (s *Service) ownershipSession(ctx context.Context, secret string, targetRole Role) (Session, error) {
	session, err := s.AuthenticateSession(ctx, secret)
	if err != nil {
		return Session{}, err
	}
	required, err := s.mfaRequiredForRole(ctx, session.UserID, targetRole)
	if err != nil {
		return Session{}, err
	}
	if required && session.AuthLevel < AuthLevelMFA {
		return Session{}, ErrMFARequired
	}
	return session, nil
}

type OwnershipReauthentication struct {
	Password  string
	OIDCProof string
}

func (s *Service) consumeOwnershipReauthentication(ctx context.Context, tx *sql.Tx, session Session, workspaceID WorkspaceID, target MemberID, transferID, operation string, credential OwnershipReauthentication) error {
	var active int
	if err := s.queryRow(ctx, tx, `SELECT 1 FROM sessions WHERE id = ? AND user_id = ? AND revoked_at IS NULL AND expires_at > ?`, session.ID, session.UserID, timestamp(s.now().UTC())).Scan(&active); err != nil {
		return ErrInvalidSession
	}
	if session.AuthMethod == "local" {
		var encoded sql.NullString
		if err := s.queryRow(ctx, tx, `SELECT password_hash FROM users WHERE id = ?`, session.UserID).Scan(&encoded); err != nil || !encoded.Valid || !verifyPassword(credential.Password, encoded.String) {
			return ErrInvalidCredentials
		}
		return nil
	}
	if session.AuthMethod != "oidc" || credential.OIDCProof == "" {
		return ErrInvalidCredentials
	}
	result, err := s.exec(ctx, tx, `DELETE FROM ownership_reauthentication_proofs WHERE secret_hash = ? AND user_id = ? AND session_id = ? AND workspace_id = ? AND target_member_id = ? AND transfer_id = ? AND operation = ? AND expires_at > ?`, hashSecret(credential.OIDCProof), session.UserID, session.ID, workspaceID, target, transferID, operation, timestamp(s.now().UTC()))
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return ErrInvalidCredentials
	}
	return nil
}

func (s *Service) lockOwnershipWorkspace(ctx context.Context, tx *sql.Tx, workspaceID WorkspaceID) error {
	if _, err := s.exec(ctx, tx, `INSERT INTO workspace_role_revisions (workspace_id, revision) VALUES (?, 0) ON CONFLICT(workspace_id) DO NOTHING`, workspaceID); err != nil {
		return err
	}
	_, err := s.exec(ctx, tx, `UPDATE workspace_role_revisions SET revision = revision + 1 WHERE workspace_id = ?`, workspaceID)
	return err
}

func (s *Service) expireOwnershipTransfer(ctx context.Context, tx *sql.Tx, workspace WorkspaceID, actor UserID, audit AuditContext) (bool, error) {
	var target UserID
	err := s.queryRow(ctx, tx, `DELETE FROM workspace_ownership_transfers WHERE workspace_id = ? AND expires_at <= ? AND (owner_user_id = ? OR target_user_id = ?) RETURNING target_user_id`, workspace, timestamp(s.now().UTC()), actor, actor).Scan(&target)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	err = s.audit(ctx, tx, AuditEvent{EventType: "workspace.ownership.expired", ActorUserID: actor, AuthMethod: "system", WorkspaceID: workspace, TargetType: "user", TargetKey: int64(target), Action: "ownership.expire", Outcome: "success", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress, Metadata: "{}", CreatedAt: s.now().UTC()})
	return true, err
}

func (s *Service) auditOwnershipFailure(ctx context.Context, session Session, workspace WorkspaceID, action string, audit AuditContext, result *error) {
	if !errors.Is(*result, ErrForbidden) && !errors.Is(*result, ErrInvalidCredentials) && !errors.Is(*result, ErrInvalidOwnershipTransfer) && !errors.Is(*result, ErrInvalidToken) {
		return
	}
	err := s.RecordAudit(ctx, AuditEvent{EventType: "workspace.ownership.denied", ActorUserID: session.UserID, AuthMethod: session.AuthMethod, WorkspaceID: workspace, TargetType: "workspace", TargetKey: int64(workspace), Action: action, Outcome: "denied", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress, Metadata: "{}", CreatedAt: s.now().UTC()})
	*result = errors.Join(*result, err)
}

func (s *Service) ProposeOwnershipTransfer(ctx context.Context, sessionSecret string, workspaceID WorkspaceID, target MemberID, credential OwnershipReauthentication, audit AuditContext) error {
	return s.proposeOwnershipTransfer(ctx, sessionSecret, workspaceID, target, credential, nil, audit)
}

func (s *Service) ProposeOwnershipTransferWithAPIToken(ctx context.Context, apiToken, sessionSecret string, workspaceID WorkspaceID, target MemberID, credential OwnershipReauthentication, audit AuditContext) error {
	actor, err := s.AuthenticateAPIToken(ctx, apiToken, OwnershipTransfer, audit)
	if err != nil {
		return err
	}
	if actor.WorkspaceID != workspaceID {
		return ErrForbidden
	}
	return s.proposeOwnershipTransfer(ctx, sessionSecret, workspaceID, target, credential, &actor, audit)
}

func (s *Service) proposeOwnershipTransfer(ctx context.Context, sessionSecret string, workspaceID WorkspaceID, target MemberID, credential OwnershipReauthentication, token *Principal, audit AuditContext) (resultErr error) {
	session, err := s.ownershipSession(ctx, sessionSecret, Owner)
	if err != nil {
		return err
	}
	defer s.auditOwnershipFailure(ctx, session, workspaceID, "ownership.propose", audit, &resultErr)
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.lockOwnershipWorkspace(ctx, tx, workspaceID); err != nil {
		return err
	}
	if token != nil {
		if token.UserID != session.UserID {
			return ErrForbidden
		}
		var scopes string
		var expires, revoked sql.NullString
		if err := s.queryRow(ctx, tx, `SELECT scopes, expires_at, revoked_at FROM api_tokens WHERE id = ? AND user_id = ? AND workspace_id = ?`, token.TokenKey, session.UserID, workspaceID).Scan(&scopes, &expires, &revoked); err != nil || revoked.Valid || isExpired(s.now().UTC(), expires) {
			return ErrInvalidToken
		}
		allowed := false
		for _, scope := range decodeScopes(scopes) {
			if scope == OwnershipTransfer {
				allowed = true
			}
		}
		if !allowed {
			return ErrForbidden
		}
	}
	var role Role
	if err := s.queryRow(ctx, tx, `SELECT role FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, workspaceID, session.UserID).Scan(&role); err != nil || role != Owner {
		return ErrForbidden
	}
	var targetUser UserID
	if err := s.queryRow(ctx, tx, `SELECT user_id FROM workspace_members WHERE workspace_id = ? AND id = ?`, workspaceID, target).Scan(&targetUser); err != nil {
		return ErrNotFound
	}
	if targetUser == session.UserID {
		return ErrForbidden
	}
	if err := s.consumeOwnershipReauthentication(ctx, tx, session, workspaceID, target, "", "propose", credential); err != nil {
		return err
	}
	now := s.now().UTC()
	transferID, err := newSecret()
	if err != nil {
		return err
	}
	if _, err := s.expireOwnershipTransfer(ctx, tx, workspaceID, session.UserID, audit); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `INSERT INTO workspace_ownership_transfers (workspace_id, transfer_id, owner_user_id, target_member_id, target_user_id, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?)`, workspaceID, transferID, session.UserID, target, targetUser, timestamp(now), timestamp(now.Add(ownershipTransferLifetime))); err != nil {
		return ErrInvalidOwnershipTransfer
	}
	authMethod := session.AuthMethod
	if token != nil {
		authMethod = "api_token"
	}
	if err := s.audit(ctx, tx, AuditEvent{EventType: "workspace.ownership.proposed", ActorUserID: session.UserID, AuthMethod: authMethod, WorkspaceID: workspaceID, TargetType: "user", TargetKey: int64(targetUser), Action: "ownership.propose", Outcome: "success", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress, Metadata: "{}", CreatedAt: now}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return s.notifyOwnership(ctx, targetUser, workspaceID, "Ownership transfer proposed", "Open the workspace selector to review the ownership transfer.")
}

func (s *Service) AcceptOwnershipTransfer(ctx context.Context, sessionSecret string, workspaceID WorkspaceID, credential OwnershipReauthentication, audit AuditContext) (resultErr error) {
	session, err := s.ownershipSession(ctx, sessionSecret, Owner)
	if err != nil {
		return err
	}
	defer s.auditOwnershipFailure(ctx, session, workspaceID, "ownership.accept", audit, &resultErr)
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.lockOwnershipWorkspace(ctx, tx, workspaceID); err != nil {
		return err
	}
	expired, err := s.expireOwnershipTransfer(ctx, tx, workspaceID, session.UserID, audit)
	if err != nil {
		return err
	}
	if expired {
		if err := tx.Commit(); err != nil {
			return err
		}
		return ErrInvalidOwnershipTransfer
	}
	var owner UserID
	var member MemberID
	var transferID string
	now := s.now().UTC()
	if err := s.queryRow(ctx, tx, `SELECT owner_user_id, target_member_id, transfer_id FROM workspace_ownership_transfers WHERE workspace_id = ? AND target_user_id = ? AND expires_at > ?`, workspaceID, session.UserID, timestamp(now)).Scan(&owner, &member, &transferID); err != nil {
		return ErrInvalidOwnershipTransfer
	}
	var targetRole Role
	if err := s.queryRow(ctx, tx, `SELECT role FROM workspace_members WHERE workspace_id = ? AND id = ? AND user_id = ?`, workspaceID, member, session.UserID).Scan(&targetRole); err != nil {
		return ErrInvalidOwnershipTransfer
	}
	if err := s.consumeOwnershipReauthentication(ctx, tx, session, workspaceID, member, transferID, "accept", credential); err != nil {
		return err
	}
	result, err := s.exec(ctx, tx, `UPDATE workspace_members SET role = ?, management_role_revision = management_role_revision + 1 WHERE workspace_id = ? AND user_id = ? AND role = ?`, Admin, workspaceID, owner, Owner)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return ErrInvalidOwnershipTransfer
	}
	if _, err := s.exec(ctx, tx, `UPDATE workspace_members SET role = ?, management_role_revision = management_role_revision + CASE WHEN role <> ? THEN 1 ELSE 0 END WHERE workspace_id = ? AND id = ?`, Owner, Owner, workspaceID, member); err != nil {
		return err
	}
	if err := s.ensureSCIMMembership(ctx, tx, workspaceID, owner, Admin, true, timestamp(now)); err != nil {
		return err
	}
	if err := s.ensureSCIMMembership(ctx, tx, workspaceID, session.UserID, Owner, true, timestamp(now)); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `DELETE FROM workspace_ownership_transfers WHERE workspace_id = ?`, workspaceID); err != nil {
		return err
	}
	if err := s.audit(ctx, tx, AuditEvent{EventType: "workspace.ownership.transferred", ActorUserID: session.UserID, AuthMethod: session.AuthMethod, WorkspaceID: workspaceID, TargetType: "user", TargetKey: int64(session.UserID), Action: "ownership.transfer", Outcome: "success", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress, Metadata: metadata(map[string]any{"previous_owner": owner, "previous_role": targetRole}), CreatedAt: now}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	ownerErr := s.notifyOwnership(ctx, owner, workspaceID, "Ownership transferred", "The ownership transfer was accepted. You are now an admin.")
	targetErr := s.notifyOwnership(ctx, session.UserID, workspaceID, "Ownership transferred", "You are now the workspace owner.")
	return errors.Join(ownerErr, targetErr)
}

func (s *Service) CancelOwnershipTransfer(ctx context.Context, sessionSecret string, workspaceID WorkspaceID, audit AuditContext) (resultErr error) {
	session, err := s.ownershipSession(ctx, sessionSecret, Owner)
	if err != nil {
		return err
	}
	defer s.auditOwnershipFailure(ctx, session, workspaceID, "ownership.cancel", audit, &resultErr)
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.lockOwnershipWorkspace(ctx, tx, workspaceID); err != nil {
		return err
	}
	expired, err := s.expireOwnershipTransfer(ctx, tx, workspaceID, session.UserID, audit)
	if err != nil {
		return err
	}
	if expired {
		if err := tx.Commit(); err != nil {
			return err
		}
		return ErrInvalidOwnershipTransfer
	}
	var target UserID
	if err := s.queryRow(ctx, tx, `SELECT t.target_user_id FROM workspace_ownership_transfers t JOIN workspace_members m ON m.workspace_id = t.workspace_id AND m.user_id = t.owner_user_id WHERE t.workspace_id = ? AND t.owner_user_id = ? AND m.role = ?`, workspaceID, session.UserID, Owner).Scan(&target); err != nil {
		return ErrInvalidOwnershipTransfer
	}
	if _, err := s.exec(ctx, tx, `DELETE FROM workspace_ownership_transfers WHERE workspace_id = ?`, workspaceID); err != nil {
		return err
	}
	if err := s.audit(ctx, tx, AuditEvent{EventType: "workspace.ownership.cancelled", ActorUserID: session.UserID, AuthMethod: session.AuthMethod, WorkspaceID: workspaceID, TargetType: "user", TargetKey: int64(target), Action: "ownership.cancel", Outcome: "success", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress, Metadata: "{}", CreatedAt: s.now().UTC()}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return s.notifyOwnership(ctx, target, workspaceID, "Ownership transfer cancelled", "Contact the current owner if you need assistance.")
}

func (s *Service) ListPendingOwnershipTransfersForUser(ctx context.Context, userID UserID) ([]OwnershipTransferRequest, error) {
	expiredRows, err := s.db.QueryContext(ctx, s.bind(`SELECT t.workspace_id FROM workspace_ownership_transfers t JOIN workspace_members m ON m.workspace_id = t.workspace_id AND m.user_id = ? WHERE (t.target_user_id = ? OR t.owner_user_id = ?) AND t.expires_at <= ? ORDER BY t.workspace_id`), userID, userID, userID, timestamp(s.now().UTC()))
	if err != nil {
		return nil, err
	}
	var expiredWorkspaces []WorkspaceID
	for expiredRows.Next() {
		var workspace WorkspaceID
		if err := expiredRows.Scan(&workspace); err != nil {
			expiredRows.Close()
			return nil, err
		}
		expiredWorkspaces = append(expiredWorkspaces, workspace)
	}
	err = expiredRows.Err()
	expiredRows.Close()
	if err != nil {
		return nil, err
	}
	for _, workspace := range expiredWorkspaces {
		tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
		if err != nil {
			return nil, err
		}
		if err := s.lockOwnershipWorkspace(ctx, tx, workspace); err != nil {
			tx.Rollback()
			return nil, err
		}
		if _, err := s.expireOwnershipTransfer(ctx, tx, workspace, userID, AuditContext{}); err != nil {
			tx.Rollback()
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
	}
	rows, err := s.db.QueryContext(ctx, s.bind(`SELECT t.workspace_id, t.owner_user_id, t.target_member_id, t.target_user_id, t.created_at, t.expires_at FROM workspace_ownership_transfers t JOIN workspace_members m ON m.workspace_id = t.workspace_id AND m.user_id = ? WHERE (t.target_user_id = ? OR t.owner_user_id = ?) AND t.expires_at > ? ORDER BY t.created_at`), userID, userID, userID, timestamp(s.now().UTC()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []OwnershipTransferRequest
	for rows.Next() {
		var item OwnershipTransferRequest
		var created, expires string
		if err := rows.Scan(&item.WorkspaceID, &item.OwnerUserID, &item.TargetMemberID, &item.TargetUserID, &created, &expires); err != nil {
			return nil, err
		}
		item.CreatedAt, err = parseTimestamp(created)
		if err != nil {
			return nil, err
		}
		item.ExpiresAt, err = parseTimestamp(expires)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (s *Service) PendingOwnershipTransfer(ctx context.Context, userID UserID, workspaceID WorkspaceID) (OwnershipTransferRequest, error) {
	items, err := s.ListPendingOwnershipTransfersForUser(ctx, userID)
	if err != nil {
		return OwnershipTransferRequest{}, err
	}
	for _, item := range items {
		if item.WorkspaceID == workspaceID {
			return item, nil
		}
	}
	return OwnershipTransferRequest{}, ErrNotFound
}

func (s *Service) notifyOwnership(ctx context.Context, user UserID, workspace WorkspaceID, title, body string) error {
	_, err := s.CreateNotification(ctx, Principal{AuthMethod: "system"}, NotificationInput{RecipientUserID: user, WorkspaceID: workspace, NotificationType: "ownership_transfer", Title: title, Body: body}, AuditContext{})
	if err != nil {
		return errors.Join(ErrOwnershipNotification, err)
	}
	return nil
}
