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
