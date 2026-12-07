package identity

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"
)

type ManagementPresetPreview struct {
	Token            string
	Revision         int64
	Controls         ManagementPresetControls
	Connection       *PresetConnectionSummary
	RequiresApproval bool
}

func (s *Service) presetState(ctx context.Context, q rowQueryer, actor Principal, target WorkspaceID, view ManagedGrantView, proposed ManagementGrants, includeSource bool) (string, error) {
	authority, err := s.managementRequestSnapshot(ctx, q, actor.WorkspaceID, target, view.Direct, proposed)
	if err != nil {
		return "", err
	}
	rows, err := q.QueryContext(ctx, s.bind(`WITH RECURSIVE ancestors(id, depth) AS (
		SELECT CAST(? AS BIGINT), 0
		UNION ALL SELECT r.managing_workspace_id, a.depth + 1 FROM managed_workspace_relationships r JOIN ancestors a ON r.workspace_id = a.id
	) SELECT a.id, l.descendant_workspace_limit, l.membership_limit, l.client_limit, l.retained_file_bytes_limit, f.feature,
		(SELECT MAX(e.id) FROM audit_events e WHERE e.target_type = 'workspace' AND e.target_key = a.id AND e.event_type IN ('managed_workspace.limits_updated', 'managed_workspace.feature_restriction', 'managed_email.applied', 'managed_email.removed'))
	FROM ancestors a LEFT JOIN managed_workspace_limits l ON l.workspace_id = a.id
	LEFT JOIN managed_feature_restrictions f ON f.workspace_id = a.id ORDER BY a.depth, f.feature`), target)
	if err != nil {
		return "", err
	}
	type controlState struct {
		Workspace                                        WorkspaceID
		Descendants, Memberships, Clients, RetainedBytes sql.NullInt64
		Feature                                          sql.NullString
		ControlRevision                                  sql.NullInt64
	}
	var controls []controlState
	for rows.Next() {
		var item controlState
		if err := rows.Scan(&item.Workspace, &item.Descendants, &item.Memberships, &item.Clients, &item.RetainedBytes, &item.Feature, &item.ControlRevision); err != nil {
			rows.Close()
			return "", err
		}
		controls = append(controls, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return "", err
	}
	if err := rows.Close(); err != nil {
		return "", err
	}
	var source, local sql.NullString
	if includeSource {
		err = s.queryRow(ctx, q, `SELECT updated_at FROM workspace_email_settings WHERE workspace_id = ?`, actor.WorkspaceID).Scan(&source)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return "", err
		}
	}
	err = s.queryRow(ctx, q, `SELECT updated_at FROM workspace_email_settings WHERE workspace_id = ?`, target).Scan(&local)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	rows, err = q.QueryContext(ctx, s.bind(`SELECT managing_workspace_id, updated_at FROM managed_email_connections WHERE workspace_id = ? ORDER BY managing_workspace_id`), target)
	if err != nil {
		return "", err
	}
	type connectionState struct {
		Manager WorkspaceID
		Updated string
	}
	var connections []connectionState
	for rows.Next() {
		var item connectionState
		if err := rows.Scan(&item.Manager, &item.Updated); err != nil {
			rows.Close()
			return "", err
		}
		connections = append(connections, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return "", err
	}
	if err := rows.Close(); err != nil {
		return "", err
	}
	value, err := json.Marshal([]any{view.Revision, view.Direct, authority, controls, source, local, connections})
	return string(value), err
}

func (s *Service) PreviewManagementPreset(ctx context.Context, actor Principal, target WorkspaceID, controls ManagementPresetControls) (ManagementPresetPreview, error) {
	if !validPresetControls(controls) {
		return ManagementPresetPreview{}, ErrInvalidProfile
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ManagementPresetPreview{}, err
	}
	defer tx.Rollback()
	if err := s.managedWorkspaceInvitationManager(ctx, tx, actor, "invitations:create"); err != nil {
		return ManagementPresetPreview{}, err
	}
	if err := s.validatePresetProvenance(ctx, tx, actor.WorkspaceID, controls.PresetID); err != nil {
		return ManagementPresetPreview{}, err
	}
	if err := s.lockManagedGrantGraph(ctx, tx); err != nil {
		return ManagementPresetPreview{}, err
	}
	view, err := s.managedGrantView(ctx, tx, target)
	if err != nil {
		return ManagementPresetPreview{}, err
	}
	if view.ManagingWorkspaceID != actor.WorkspaceID {
		return ManagementPresetPreview{}, ErrForbidden
	}
	proposed := view.Direct
	if controls.Grants != nil {
		proposed = *controls.Grants
	}
	if controls.Connection == PresetSet && !proposed.Connections.Exercise {
		return ManagementPresetPreview{}, ErrInvalidProfile
	}
	allowed, err := s.managementDelegation(ctx, tx, actor.WorkspaceID)
	if err != nil {
		return ManagementPresetPreview{}, err
	}
	if !proposed.within(view.Direct.union(allowed)) {
		return ManagementPresetPreview{}, ErrForbidden
	}
	state, err := s.presetState(ctx, tx, actor, target, view, proposed, true)
	if err != nil {
		return ManagementPresetPreview{}, err
	}
	var connection []byte
	var connectionSummary *PresetConnectionSummary
	if controls.Connection == PresetSet {
		if s.presetConnections == nil {
			return ManagementPresetPreview{}, ErrInvalidProfile
		}
		connection, err = s.presetConnections.CapturePresetConnection(ctx, tx, actor)
		if err != nil {
			return ManagementPresetPreview{}, err
		}
		summary, err := s.presetConnections.DescribePresetConnection(connection)
		if err != nil {
			return ManagementPresetPreview{}, err
		}
		connectionSummary = &summary
	}
	if _, err := tx.ExecContext(ctx, `SAVEPOINT preset_validation`); err != nil {
		return ManagementPresetPreview{}, err
	}
	if _, err := s.exec(ctx, tx, `UPDATE managed_workspace_relationships SET grants = ? WHERE workspace_id = ?`, encodeManagementGrants(view.Direct.union(proposed)), target); err != nil {
		return ManagementPresetPreview{}, err
	}
	if err := s.applyPresetControlsInTx(ctx, tx, actor, target, controls, connection, AuditContext{}); err != nil {
		return ManagementPresetPreview{}, err
	}
	if _, err := tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT preset_validation`); err != nil {
		return ManagementPresetPreview{}, err
	}
	if _, err := tx.ExecContext(ctx, `RELEASE SAVEPOINT preset_validation`); err != nil {
		return ManagementPresetPreview{}, err
	}
	var memberID MemberID
	var roleRevision int64
	if err := s.queryRow(ctx, tx, `SELECT id, management_role_revision FROM workspace_members WHERE workspace_id = ? AND user_id = ?`, actor.WorkspaceID, actor.UserID).Scan(&memberID, &roleRevision); err != nil {
		return ManagementPresetPreview{}, err
	}
	secret, err := newSecret()
	if err != nil {
		return ManagementPresetPreview{}, err
	}
	encoded, err := json.Marshal(controls)
	if err != nil {
		return ManagementPresetPreview{}, err
	}
	now := s.now().UTC()
	if _, err := s.exec(ctx, tx, `DELETE FROM management_preset_reviews WHERE expires_at <= ?`, timestamp(now)); err != nil {
		return ManagementPresetPreview{}, err
	}
	if _, err := s.exec(ctx, tx, `INSERT INTO management_preset_reviews (secret_hash, workspace_id, managing_workspace_id, actor_user_id, actor_member_id, actor_role_revision, controls, state_snapshot, connection_snapshot, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, hashSecret(secret), target, actor.WorkspaceID, actor.UserID, memberID, roleRevision, string(encoded), state, base64.StdEncoding.EncodeToString(connection), timestamp(now.Add(15*time.Minute))); err != nil {
		return ManagementPresetPreview{}, err
	}
	if err := tx.Commit(); err != nil {
		return ManagementPresetPreview{}, err
	}
	return ManagementPresetPreview{Token: secret, Revision: view.Revision, Controls: controls, Connection: connectionSummary, RequiresApproval: proposed.Expands(view.Direct)}, nil
}
