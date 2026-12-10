package identity

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"
)

type ManagedWorkspaceInvitation struct {
	ID                    int64
	ManagingWorkspaceID   WorkspaceID
	ManagingWorkspaceName string
	InvitedBy             UserID
	Email                 string
	Grants                ManagementGrants
	Controls              *ManagementPresetControls
	Connection            *PresetConnectionSummary
	CreatedAt             time.Time
	ExpiresAt             time.Time
	Secret                string
}

func (s *Service) CreateManagedWorkspaceInvitation(ctx context.Context, actor Principal, email string, grants ManagementGrants, audit AuditContext) (ManagedWorkspaceInvitation, error) {
	return s.createManagedWorkspaceInvitation(ctx, actor, email, grants, nil, "", audit)
}

func (s *Service) createManagedWorkspaceInvitation(ctx context.Context, actor Principal, email string, grants ManagementGrants, controls *ManagementPresetControls, reviewToken string, audit AuditContext) (ManagedWorkspaceInvitation, error) {
	email, err := normalizeEmail(email)
	if err != nil {
		return ManagedWorkspaceInvitation{}, err
	}
	secret, err := newSecret()
	if err != nil {
		return ManagedWorkspaceInvitation{}, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ManagedWorkspaceInvitation{}, err
	}
	defer tx.Rollback()
	if err := s.lockOwnershipWorkspace(ctx, tx, actor.WorkspaceID); err != nil {
		return ManagedWorkspaceInvitation{}, err
	}
	current, err := s.authorizePrincipal(ctx, tx, actor, actor.WorkspaceID, "invitations:create")
	if err != nil || (current.Role != Owner && current.Role != Admin) {
		return ManagedWorkspaceInvitation{}, ErrForbidden
	}
	if s.singleWorkspace.Load() {
		return ManagedWorkspaceInvitation{}, ErrWorkspaceCreationDisabled
	}
	if err := s.lockManagedGrantGraph(ctx, tx); err != nil {
		return ManagedWorkspaceInvitation{}, err
	}
	allowed, err := s.managementDelegation(ctx, tx, actor.WorkspaceID)
	if err != nil {
		return ManagedWorkspaceInvitation{}, err
	}
	if controls == nil && !grants.within(allowed) {
		return ManagedWorkspaceInvitation{}, ErrForbidden
	}
	var connection []byte
	if controls != nil {
		if _, err := s.authorizePrincipal(ctx, tx, actor, actor.WorkspaceID, WorkspaceUpdate); err != nil {
			return ManagedWorkspaceInvitation{}, err
		}
		connection, err = s.consumePresetInvitationReviewInTx(ctx, tx, actor, email, grants, *controls, reviewToken)
		if err != nil {
			return ManagedWorkspaceInvitation{}, err
		}
	}
	now := s.now().UTC()
	invitation := ManagedWorkspaceInvitation{ManagingWorkspaceID: actor.WorkspaceID, InvitedBy: actor.UserID, Email: email, Grants: grants, CreatedAt: now, ExpiresAt: now.Add(defaultInvitationLifetime), Secret: secret}
	if err := s.queryRow(ctx, tx, `INSERT INTO managed_workspace_invitations (managing_workspace_id, invited_by_user_id, email, secret_hash, created_at, expires_at, grants, delivery_status) VALUES (?, ?, ?, ?, ?, ?, ?, 'unknown') RETURNING id`, actor.WorkspaceID, actor.UserID, email, hashSecret(secret), timestamp(now), timestamp(invitation.ExpiresAt), encodeManagementGrants(grants)).Scan(&invitation.ID); err != nil {
		return ManagedWorkspaceInvitation{}, err
	}
	if controls != nil {
		encoded, err := json.Marshal(controls)
		if err != nil {
			return ManagedWorkspaceInvitation{}, err
		}
		if _, err := s.exec(ctx, tx, `INSERT INTO management_preset_invitation_offers (invitation_id, controls, connection_snapshot) VALUES (?, ?, ?)`, invitation.ID, string(encoded), base64.StdEncoding.EncodeToString(connection)); err != nil {
			return ManagedWorkspaceInvitation{}, err
		}
		invitation.Controls = controls
		if controls.Connection == PresetSet {
			summary, err := s.presetConnections.DescribePresetConnection(connection)
			if err != nil {
				return ManagedWorkspaceInvitation{}, err
			}
			invitation.Connection = &summary
		}
	}
	if err := s.auditManagedWorkspaceInvitation(ctx, tx, actor, invitation.ID, "created", audit, now); err != nil {
		return ManagedWorkspaceInvitation{}, err
	}
	if err := tx.Commit(); err != nil {
		return ManagedWorkspaceInvitation{}, err
	}
	return invitation, nil
}

func (s *Service) BeginManagedWorkspaceInvitationReturn(ctx context.Context, secret string) (InvitationReturnHandoff, error) {
	if secret == "" {
		return InvitationReturnHandoff{}, ErrInvalidInvitation
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return InvitationReturnHandoff{}, err
	}
	defer tx.Rollback()
	now := s.now().UTC()
	var id int64
	var expiresAt string
	if err := s.queryRow(ctx, tx, `SELECT id, expires_at FROM managed_workspace_invitations WHERE secret_hash = ? AND accepted_at IS NULL AND declined_at IS NULL AND revoked_at IS NULL AND expires_at > ?`, hashSecret(secret), timestamp(now)).Scan(&id, &expiresAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return InvitationReturnHandoff{}, ErrInvalidInvitation
		}
		return InvitationReturnHandoff{}, err
	}
	expires, err := parseTimestamp(expiresAt)
	if err != nil {
		return InvitationReturnHandoff{}, err
	}
	if max := now.Add(invitationReturnLifetime); expires.After(max) {
		expires = max
	}
	token, err := newSecret()
	if err != nil {
		return InvitationReturnHandoff{}, err
	}
	binding, err := newSecret()
	if err != nil {
		return InvitationReturnHandoff{}, err
	}
	if _, err := s.exec(ctx, tx, `INSERT INTO managed_workspace_invitation_handoffs (token_hash, binding_hash, invitation_id, created_at, expires_at) VALUES (?, ?, ?, ?, ?)`, hashSecret(token), hashSecret(binding), id, timestamp(now), timestamp(expires)); err != nil {
		return InvitationReturnHandoff{}, err
	}
	if err := tx.Commit(); err != nil {
		return InvitationReturnHandoff{}, err
	}
	return InvitationReturnHandoff{Token: token, Binding: binding, ExpiresAt: expires}, nil
}

func (s *Service) managedWorkspaceInvitationOffer(ctx context.Context, queryer rowQueryer, session Session, token, binding string) (ManagedWorkspaceInvitation, error) {
	if token == "" || binding == "" {
		return ManagedWorkspaceInvitation{}, ErrInvalidInvitation
	}
	var inv ManagedWorkspaceInvitation
	var createdAt, expiresAt, bindingHash, grants string
	err := s.queryRow(ctx, queryer, `SELECT i.id, i.managing_workspace_id, w.name, i.invited_by_user_id, i.email, i.created_at, i.expires_at, h.binding_hash, i.grants
		FROM managed_workspace_invitation_handoffs h
		JOIN managed_workspace_invitations i ON i.id = h.invitation_id
		JOIN workspaces w ON w.id = i.managing_workspace_id
		JOIN users u ON u.id = ? AND u.email = i.email AND u.email_verified_at IS NOT NULL
		JOIN sessions s ON s.id = ? AND s.user_id = u.id AND s.revoked_at IS NULL AND s.expires_at > ?
		WHERE h.token_hash = ? AND h.consumed_at IS NULL AND h.expires_at > ? AND i.expires_at > ?
		AND i.secret_hash IS NOT NULL AND i.accepted_at IS NULL AND i.declined_at IS NULL AND i.revoked_at IS NULL`, session.UserID, session.ID, timestamp(s.now().UTC()), hashSecret(token), timestamp(s.now().UTC()), timestamp(s.now().UTC())).Scan(&inv.ID, &inv.ManagingWorkspaceID, &inv.ManagingWorkspaceName, &inv.InvitedBy, &inv.Email, &createdAt, &expiresAt, &bindingHash, &grants)
	if errors.Is(err, sql.ErrNoRows) {
		return ManagedWorkspaceInvitation{}, ErrInvalidInvitation
	}
	if err != nil {
		return ManagedWorkspaceInvitation{}, err
	}
	if !equalSecretHash(binding, bindingHash) {
		return ManagedWorkspaceInvitation{}, ErrInvalidInvitation
	}
	if inv.Grants, err = decodeManagementGrants(grants); err != nil {
		return ManagedWorkspaceInvitation{}, err
	}
	var controls, connectionSnapshot string
	err = s.queryRow(ctx, queryer, `SELECT controls, connection_snapshot FROM management_preset_invitation_offers WHERE invitation_id = ?`, inv.ID).Scan(&controls, &connectionSnapshot)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return ManagedWorkspaceInvitation{}, err
	}
	if err == nil {
		inv.Controls = &ManagementPresetControls{}
		if err := json.Unmarshal([]byte(controls), inv.Controls); err != nil {
			return ManagedWorkspaceInvitation{}, err
		}
		inv.Connection, err = s.describePresetConnection(inv.Controls, connectionSnapshot)
		if err != nil {
			return ManagedWorkspaceInvitation{}, err
		}
	}
	if inv.CreatedAt, err = parseTimestamp(createdAt); err != nil {
		return ManagedWorkspaceInvitation{}, err
	}
	if inv.ExpiresAt, err = parseTimestamp(expiresAt); err != nil {
		return ManagedWorkspaceInvitation{}, err
	}
	return inv, nil
}

func (s *Service) ManagedWorkspaceInvitationOffer(ctx context.Context, sessionSecret, token, binding string) (ManagedWorkspaceInvitation, error) {
	session, err := s.AuthenticateSession(ctx, sessionSecret)
	if err != nil {
		return ManagedWorkspaceInvitation{}, ErrInvalidInvitation
	}
	return s.managedWorkspaceInvitationOffer(ctx, s.db, session, token, binding)
}

func (s *Service) AcceptManagedWorkspaceInvitation(ctx context.Context, sessionSecret, token, binding string, input WorkspaceCreateInput, audit AuditContext) (WorkspaceID, error) {
	return retryWorkspaceAdmission(ctx, func() (WorkspaceID, error) {
		return s.acceptManagedWorkspaceInvitation(ctx, sessionSecret, token, binding, input, audit)
	})
}

func (s *Service) acceptManagedWorkspaceInvitation(ctx context.Context, sessionSecret, token, binding string, input WorkspaceCreateInput, audit AuditContext) (WorkspaceID, error) {
	session, err := s.ownershipSession(ctx, sessionSecret, Owner)
	if err != nil {
		return 0, err
	}
	name, err := validateWorkspaceName(input.Name)
	if err != nil {
		return 0, err
	}
	locale, err := defaultLocale(input.Locale)
	if err != nil {
		return 0, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	inv, err := s.managedWorkspaceInvitationOffer(ctx, tx, session, token, binding)
	if err != nil {
		return 0, err
	}
	if s.singleWorkspace.Load() {
		return 0, ErrWorkspaceCreationDisabled
	}
	if err := s.lockOwnershipWorkspace(ctx, tx, inv.ManagingWorkspaceID); err != nil {
		return 0, err
	}
	var role Role
	if err := s.queryRow(ctx, tx, `SELECT m.role FROM workspace_members m WHERE m.workspace_id = ? AND m.user_id = ? AND NOT EXISTS (SELECT 1 FROM managed_workspace_deletions d WHERE d.workspace_id = m.workspace_id)`, inv.ManagingWorkspaceID, inv.InvitedBy).Scan(&role); err != nil || (role != Owner && role != Admin) {
		return 0, ErrForbidden
	}
	if err := s.admitManagedWorkspaceGrowth(ctx, tx, inv.ManagingWorkspaceID, 1, 1); err != nil {
		if errors.Is(err, ErrManagedWorkspaceCapacityUncertain) {
			_ = tx.Rollback()
			actor := Principal{UserID: session.UserID, WorkspaceID: inv.ManagingWorkspaceID, AuthMethod: session.AuthMethod}
			return 0, s.reportManagedCapacityUncertainty(ctx, actor, audit, err)
		}
		return 0, err
	}
	allowed, err := s.managementDelegation(ctx, tx, inv.ManagingWorkspaceID)
	if err != nil {
		return 0, err
	}
	if !inv.Grants.within(allowed) {
		return 0, ErrForbidden
	}
	if err := s.checkWorkspaceCreatorAllowance(ctx, tx, session.UserID); err != nil {
		if errors.Is(err, ErrWorkspaceCreatorUnknown) {
			_ = tx.Rollback()
			actor := Principal{UserID: session.UserID, WorkspaceID: inv.ManagingWorkspaceID, AuthMethod: session.AuthMethod}
			return 0, s.reportManagedCapacityUncertainty(ctx, actor, audit, err)
		}
		return 0, err
	}
	now := s.now().UTC()
	result, err := s.exec(ctx, tx, `UPDATE managed_workspace_invitations SET accepted_at = ?, secret_hash = NULL WHERE id = ? AND secret_hash IS NOT NULL AND accepted_at IS NULL AND declined_at IS NULL AND revoked_at IS NULL AND expires_at > ?`, timestamp(now), inv.ID, timestamp(now))
	if err != nil {
		return 0, err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return 0, ErrInvalidInvitation
	}
	var workspaceID WorkspaceID
	if err := s.queryRow(ctx, tx, `INSERT INTO workspaces (name, locale, created_at) VALUES (?, ?, ?) RETURNING id`, name, locale, timestamp(now)).Scan(&workspaceID); err != nil {
		return 0, err
	}
	if err := s.recordWorkspaceCreator(ctx, tx, workspaceID, session.UserID); err != nil {
		return 0, err
	}
	if _, err := s.exec(ctx, tx, `INSERT INTO workspace_members (workspace_id, user_id, role, created_at) VALUES (?, ?, ?, ?)`, workspaceID, session.UserID, Owner, timestamp(now)); err != nil {
		return 0, err
	}
	if err := s.ensureSCIMMembership(ctx, tx, workspaceID, session.UserID, Owner, true, timestamp(now)); err != nil {
		return 0, err
	}
	actor := Principal{UserID: session.UserID, WorkspaceID: workspaceID, AuthMethod: session.AuthMethod, AuthLevel: session.AuthLevel}
	if err := s.ensureSCIMGroups(ctx, tx, workspaceID, actor, audit); err != nil {
		return 0, err
	}
	if err := s.audit(ctx, tx, AuditEvent{
		EventType: "workspace.created", ActorUserID: session.UserID,
		AuthMethod: session.AuthMethod, WorkspaceID: workspaceID,
		TargetType: "workspace", TargetKey: int64(workspaceID),
		Action: "workspace.create", Outcome: "success",
		RequestID: audit.RequestID, SourceAddress: audit.SourceAddress,
		Metadata: "{}", CreatedAt: now,
	}); err != nil {
		return 0, err
	}
	if _, err := s.exec(ctx, tx, `INSERT INTO managed_workspace_relationships (workspace_id, managing_workspace_id, created_at, grants) VALUES (?, ?, ?, ?)`, workspaceID, inv.ManagingWorkspaceID, timestamp(now), encodeManagementGrants(inv.Grants)); err != nil {
		return 0, err
	}
	if inv.Controls != nil {
		var captured string
		if err := s.queryRow(ctx, tx, `SELECT connection_snapshot FROM management_preset_invitation_offers WHERE invitation_id = ?`, inv.ID).Scan(&captured); err != nil {
			return 0, err
		}
		connection, err := base64.StdEncoding.DecodeString(captured)
		if err != nil {
			return 0, err
		}
		controls := *inv.Controls
		if controls.Connection == PresetReset {
			controls.Connection = ""
		}
		manager := Principal{UserID: inv.InvitedBy, WorkspaceID: inv.ManagingWorkspaceID}
		if err := s.applyPresetControlsInTx(ctx, tx, manager, workspaceID, controls, connection, audit); err != nil {
			return 0, err
		}
		if err := s.auditPresetApplication(ctx, tx, actor, inv.ManagingWorkspaceID, workspaceID, *inv.Controls, "applied", audit); err != nil {
			return 0, err
		}
		if _, err := s.exec(ctx, tx, `DELETE FROM management_preset_invitation_offers WHERE invitation_id = ?`, inv.ID); err != nil {
			return 0, err
		}
	}
	if _, err := s.exec(ctx, tx, `UPDATE managed_workspace_invitations SET accepted_workspace_id = ? WHERE id = ?`, workspaceID, inv.ID); err != nil {
		return 0, err
	}
	if _, err := s.exec(ctx, tx, `DELETE FROM managed_workspace_invitation_handoffs WHERE invitation_id = ?`, inv.ID); err != nil {
		return 0, err
	}
	if _, err := s.exec(ctx, tx, `DELETE FROM managed_workspace_invitation_verifications WHERE invitation_id = ?`, inv.ID); err != nil {
		return 0, err
	}
	actor.WorkspaceID = inv.ManagingWorkspaceID
	if err := s.auditManagedWorkspaceInvitation(ctx, tx, actor, inv.ID, "accepted", audit, now); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return workspaceID, nil
}

func (s *Service) auditManagedWorkspaceInvitation(ctx context.Context, tx *sql.Tx, actor Principal, id int64, action string, audit AuditContext, now time.Time) error {
	return s.audit(ctx, tx, AuditEvent{EventType: "managed_workspace_invitation." + action, ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: actor.WorkspaceID, TargetType: "managed_workspace_invitation", TargetKey: id, Action: "managed_workspace_invitation." + action, Outcome: "success", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress, CreatedAt: now})
}
