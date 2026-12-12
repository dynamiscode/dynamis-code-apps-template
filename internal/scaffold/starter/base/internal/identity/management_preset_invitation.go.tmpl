package identity

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"time"
)

// CreateManagedWorkspaceInvitationWithPreset snapshots the supplied customized controls.
func (s *Service) CreateManagedWorkspaceInvitationWithPreset(ctx context.Context, actor Principal, email string, controls ManagementPresetControls, reviewToken string, audit AuditContext) (ManagedWorkspaceInvitation, error) {
	if !validPresetControls(controls) {
		return ManagedWorkspaceInvitation{}, ErrInvalidProfile
	}
	var grants ManagementGrants
	if controls.Grants != nil {
		grants = *controls.Grants
	}
	return s.createManagedWorkspaceInvitation(ctx, actor, email, grants, &controls, reviewToken, audit)
}

type ManagementPresetInvitationPreview struct {
	Token      string
	Connection *PresetConnectionSummary
}

// PreviewManagementPresetInvitation captures an immutable review for one recipient.
func (s *Service) PreviewManagementPresetInvitation(ctx context.Context, actor Principal, email string, controls ManagementPresetControls) (ManagementPresetInvitationPreview, error) {
	if !validPresetControls(controls) {
		return ManagementPresetInvitationPreview{}, ErrInvalidProfile
	}
	email, err := normalizeEmail(email)
	if err != nil {
		return ManagementPresetInvitationPreview{}, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ManagementPresetInvitationPreview{}, err
	}
	defer tx.Rollback()
	if err := s.managedWorkspaceInvitationManager(ctx, tx, actor, "invitations:create"); err != nil {
		return ManagementPresetInvitationPreview{}, err
	}
	if _, err := s.authorizePrincipal(ctx, tx, actor, actor.WorkspaceID, WorkspaceUpdate); err != nil {
		return ManagementPresetInvitationPreview{}, err
	}
	if s.singleWorkspace.Load() {
		return ManagementPresetInvitationPreview{}, ErrWorkspaceCreationDisabled
	}
	if err := s.lockManagedGrantGraph(ctx, tx); err != nil {
		return ManagementPresetInvitationPreview{}, err
	}
	if err := s.validatePresetProvenance(ctx, tx, actor.WorkspaceID, controls.PresetID); err != nil {
		return ManagementPresetInvitationPreview{}, err
	}
	var grants ManagementGrants
	if controls.Grants != nil {
		grants = *controls.Grants
	}
	allowed, err := s.managementDelegation(ctx, tx, actor.WorkspaceID)
	if err != nil {
		return ManagementPresetInvitationPreview{}, err
	}
	if !grants.within(allowed) {
		return ManagementPresetInvitationPreview{}, ErrForbidden
	}
	snapshot, err := s.validatePresetInvitationInTx(ctx, tx, actor, grants, controls)
	if err != nil {
		return ManagementPresetInvitationPreview{}, err
	}
	var summary *PresetConnectionSummary
	var sourceUpdated string
	if controls.Connection == PresetSet {
		value, err := s.presetConnections.DescribePresetConnection(snapshot)
		if err != nil {
			return ManagementPresetInvitationPreview{}, err
		}
		summary = &value
		if err := s.queryRow(ctx, tx, `SELECT updated_at FROM workspace_email_settings WHERE workspace_id = ?`, actor.WorkspaceID).Scan(&sourceUpdated); err != nil {
			return ManagementPresetInvitationPreview{}, err
		}
	}
	authority, err := s.managementAuthoritySnapshot(ctx, tx, actor.WorkspaceID)
	if err != nil {
		return ManagementPresetInvitationPreview{}, err
	}
	var memberID MemberID
	var roleRevision int64
	if err := s.queryRow(ctx, tx, `SELECT id, management_role_revision FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, actor.WorkspaceID, actor.UserID).Scan(&memberID, &roleRevision); err != nil {
		return ManagementPresetInvitationPreview{}, err
	}
	secret, err := newSecret()
	if err != nil {
		return ManagementPresetInvitationPreview{}, err
	}
	encoded, err := json.Marshal(controls)
	if err != nil {
		return ManagementPresetInvitationPreview{}, err
	}
	now := s.now().UTC()
	if _, err := s.exec(ctx, tx, `DELETE FROM management_preset_invitation_reviews WHERE expires_at <= ?`, timestamp(now)); err != nil {
		return ManagementPresetInvitationPreview{}, err
	}
	if _, err := s.exec(ctx, tx, `INSERT INTO management_preset_invitation_reviews (secret_hash, managing_workspace_id, actor_user_id, actor_member_id, actor_role_revision, email, controls, authority_snapshot, connection_snapshot, source_updated_at, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, hashSecret(secret), actor.WorkspaceID, actor.UserID, memberID, roleRevision, email, string(encoded), authority, base64.StdEncoding.EncodeToString(snapshot), sourceUpdated, timestamp(now.Add(15*time.Minute))); err != nil {
		return ManagementPresetInvitationPreview{}, err
	}
	if err := tx.Commit(); err != nil {
		return ManagementPresetInvitationPreview{}, err
	}
	return ManagementPresetInvitationPreview{Token: secret, Connection: summary}, nil
}

func (s *Service) validatePresetInvitationInTx(ctx context.Context, tx *sql.Tx, actor Principal, grants ManagementGrants, controls ManagementPresetControls) ([]byte, error) {
	if (controls.Descendants != nil || controls.Memberships != nil || controls.Clients != nil || controls.RetainedBytes != nil) && !grants.Limits.Exercise {
		return nil, ErrForbidden
	}
	if len(controls.Features) != 0 && !grants.Features.Exercise {
		return nil, ErrForbidden
	}
	if controls.Connection != "" && !grants.Connections.Exercise {
		return nil, ErrForbidden
	}
	if err := s.validatePresetAvailability(ctx, tx, controls); err != nil {
		return nil, err
	}
	if controls.Connection == PresetSet {
		if s.presetConnections == nil {
			return nil, ErrInvalidProfile
		}
		return s.presetConnections.CapturePresetConnection(ctx, tx, actor)
	}
	return nil, nil
}
