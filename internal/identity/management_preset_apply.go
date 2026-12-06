package identity

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
)

// ApplyManagementPreset applies a reviewed snapshot or requests approval for the entire snapshot.
func (s *Service) ApplyManagementPreset(ctx context.Context, actor Principal, target WorkspaceID, controls ManagementPresetControls, previewToken string, audit AuditContext) (*ManagedGrantProposal, error) {
	if !validPresetControls(controls) || previewToken == "" {
		return nil, ErrInvalidProfile
	}
	encoded, err := json.Marshal(controls)
	if err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := s.managedWorkspaceInvitationManager(ctx, tx, actor, "invitations:create"); err != nil {
		return nil, err
	}
	if err := s.lockManagedGrantGraph(ctx, tx); err != nil {
		return nil, err
	}
	view, err := s.managedGrantView(ctx, tx, target)
	if err != nil {
		return nil, err
	}
	if view.ManagingWorkspaceID != actor.WorkspaceID {
		return nil, ErrForbidden
	}
	proposed := view.Direct
	if controls.Grants != nil {
		proposed = *controls.Grants
	}
	allowed, err := s.managementDelegation(ctx, tx, actor.WorkspaceID)
	if err != nil {
		return nil, err
	}
	if !proposed.within(view.Direct.union(allowed)) {
		return nil, ErrForbidden
	}
	var storedState, captured string
	err = s.queryRow(ctx, tx, `SELECT r.state_snapshot, r.connection_snapshot FROM management_preset_reviews r JOIN workspace_members m ON m.id = r.actor_member_id AND m.workspace_id = r.managing_workspace_id AND m.user_id = r.actor_user_id AND m.management_role_revision = r.actor_role_revision WHERE r.secret_hash = ? AND r.workspace_id = ? AND r.managing_workspace_id = ? AND r.actor_user_id = ? AND r.controls = ? AND r.expires_at > ?`, hashSecret(previewToken), target, actor.WorkspaceID, actor.UserID, string(encoded), timestamp(s.now().UTC())).Scan(&storedState, &captured)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrManagedGrantStale
	}
	if err != nil {
		return nil, err
	}
	state, err := s.presetState(ctx, tx, actor, target, view, proposed, true)
	if err != nil {
		return nil, err
	}
	if state != storedState {
		return nil, ErrManagedGrantStale
	}
	connection, err := base64.StdEncoding.DecodeString(captured)
	if err != nil {
		return nil, err
	}
	if _, err := s.exec(ctx, tx, `DELETE FROM management_preset_reviews WHERE secret_hash = ?`, hashSecret(previewToken)); err != nil {
		return nil, err
	}
	var proposal *ManagedGrantProposal
	if proposed.Expands(view.Direct) {
		proposal, err = s.updateManagedWorkspaceGrantsInTx(ctx, tx, actor, target, view.Revision, proposed, nil, audit)
		if err != nil {
			return nil, err
		}
		updated, err := s.managedGrantView(ctx, tx, target)
		if err != nil {
			return nil, err
		}
		state, err = s.presetState(ctx, tx, actor, target, updated, proposed, false)
		if err != nil {
			return nil, err
		}
		proposal.ExpiresAt = proposal.CreatedAt.Add(defaultInvitationLifetime)
		if _, err := s.exec(ctx, tx, `INSERT INTO management_preset_proposals (proposal_id, controls, state_snapshot, connection_snapshot, expires_at) VALUES (?, ?, ?, ?, ?)`, proposal.ID, string(encoded), state, captured, timestamp(proposal.ExpiresAt)); err != nil {
			return nil, err
		}
	} else {
		if err := s.applyPresetControlsInTx(ctx, tx, actor, target, controls, connection, audit); err != nil {
			return nil, err
		}
		if controls.Grants != nil {
			proposal, err = s.updateManagedWorkspaceGrantsInTx(ctx, tx, actor, target, view.Revision, proposed, nil, audit)
			if err != nil {
				return nil, err
			}
		}
	}
	action := "applied"
	if proposal != nil {
		action = "requested"
	}
	if err := s.auditPresetApplication(ctx, tx, actor, actor.WorkspaceID, target, controls, action, audit); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return proposal, nil
}
