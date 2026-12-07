package identity

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
)

func (s *Service) consumePresetInvitationReviewInTx(ctx context.Context, tx *sql.Tx, actor Principal, email string, grants ManagementGrants, controls ManagementPresetControls, token string) ([]byte, error) {
	if token == "" {
		return nil, ErrManagedGrantStale
	}
	encoded, err := json.Marshal(controls)
	if err != nil {
		return nil, err
	}
	var authority, captured, sourceUpdated string
	err = s.queryRow(ctx, tx, `SELECT r.authority_snapshot, r.connection_snapshot, r.source_updated_at FROM management_preset_invitation_reviews r JOIN workspace_members m ON m.id = r.actor_member_id AND m.workspace_id = r.managing_workspace_id AND m.user_id = r.actor_user_id AND m.management_role_revision = r.actor_role_revision WHERE r.secret_hash = ? AND r.managing_workspace_id = ? AND r.actor_user_id = ? AND r.email = ? AND r.controls = ? AND r.expires_at > ?`, hashSecret(token), actor.WorkspaceID, actor.UserID, email, string(encoded), timestamp(s.now().UTC())).Scan(&authority, &captured, &sourceUpdated)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrManagedGrantStale
	}
	if err != nil {
		return nil, err
	}
	currentAuthority, err := s.managementAuthoritySnapshot(ctx, tx, actor.WorkspaceID)
	if err != nil {
		return nil, err
	}
	if authority != currentAuthority {
		return nil, ErrManagedGrantStale
	}
	allowed, err := s.managementDelegation(ctx, tx, actor.WorkspaceID)
	if err != nil {
		return nil, err
	}
	if !grants.within(allowed) {
		return nil, ErrManagedGrantStale
	}
	if controls.Connection == PresetSet {
		var updated string
		err := s.queryRow(ctx, tx, `SELECT updated_at FROM workspace_email_settings WHERE workspace_id = ?`, actor.WorkspaceID).Scan(&updated)
		if errors.Is(err, sql.ErrNoRows) || err == nil && updated != sourceUpdated {
			return nil, ErrManagedGrantStale
		}
		if err != nil {
			return nil, err
		}
	}
	snapshot, err := base64.StdEncoding.DecodeString(captured)
	if err != nil {
		return nil, err
	}
	current, err := s.validatePresetInvitationInTx(ctx, tx, actor, grants, controls)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(snapshot, current) {
		return nil, ErrManagedGrantStale
	}
	result, err := s.exec(ctx, tx, `DELETE FROM management_preset_invitation_reviews WHERE secret_hash = ?`, hashSecret(token))
	if err != nil {
		return nil, err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return nil, ErrManagedGrantStale
	}
	return snapshot, nil
}
