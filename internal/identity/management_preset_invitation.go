package identity

import (
	"context"
	"database/sql"
)

// CreateManagedWorkspaceInvitationWithPreset snapshots the supplied customized controls.
func (s *Service) CreateManagedWorkspaceInvitationWithPreset(ctx context.Context, actor Principal, email string, controls ManagementPresetControls, audit AuditContext) (ManagedWorkspaceInvitation, error) {
	if !validPresetControls(controls) {
		return ManagedWorkspaceInvitation{}, ErrInvalidProfile
	}
	var grants ManagementGrants
	if controls.Grants != nil {
		grants = *controls.Grants
	}
	return s.createManagedWorkspaceInvitation(ctx, actor, email, grants, &controls, audit)
}

// PreviewManagementPresetInvitation validates an offer and describes its current source connection.
func (s *Service) PreviewManagementPresetInvitation(ctx context.Context, actor Principal, controls ManagementPresetControls) (*PresetConnectionSummary, error) {
	if !validPresetControls(controls) {
		return nil, ErrInvalidProfile
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := s.managedWorkspaceInvitationManager(ctx, tx, actor, "invitations:create"); err != nil {
		return nil, err
	}
	if _, err := s.authorizePrincipal(ctx, tx, actor, actor.WorkspaceID, WorkspaceUpdate); err != nil {
		return nil, err
	}
	if s.singleWorkspace.Load() {
		return nil, ErrWorkspaceCreationDisabled
	}
	if err := s.lockManagedGrantGraph(ctx, tx); err != nil {
		return nil, err
	}
	if err := s.validatePresetProvenance(ctx, tx, actor.WorkspaceID, controls.PresetID); err != nil {
		return nil, err
	}
	var grants ManagementGrants
	if controls.Grants != nil {
		grants = *controls.Grants
	}
	allowed, err := s.managementDelegation(ctx, tx, actor.WorkspaceID)
	if err != nil {
		return nil, err
	}
	if !grants.within(allowed) {
		return nil, ErrForbidden
	}
	snapshot, err := s.validatePresetInvitationInTx(ctx, tx, actor, grants, controls)
	if err != nil {
		return nil, err
	}
	var summary *PresetConnectionSummary
	if controls.Connection == PresetSet {
		value, err := s.presetConnections.DescribePresetConnection(snapshot)
		if err != nil {
			return nil, err
		}
		summary = &value
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return summary, nil
}

func (s *Service) validatePresetInvitationInTx(ctx context.Context, tx *sql.Tx, actor Principal, grants ManagementGrants, controls ManagementPresetControls) ([]byte, error) {
	if (controls.Descendants != nil || controls.Memberships != nil || controls.Clients != nil) && !grants.Limits.Exercise {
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
