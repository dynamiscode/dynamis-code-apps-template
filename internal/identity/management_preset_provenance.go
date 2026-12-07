package identity

import (
	"context"
	"database/sql"
	"errors"

	"example.com/dynamis-code/apps-template/internal/platform/id"
)

func (s *Service) validatePresetProvenance(ctx context.Context, tx *sql.Tx, workspace WorkspaceID, publicID string) error {
	if publicID == "" {
		return nil
	}
	key, err := id.DecodeKey(id.TypeManagementPreset, publicID)
	if err != nil {
		return ErrInvalidProfile
	}
	var found int
	err = s.queryRow(ctx, tx, `SELECT 1 FROM management_presets WHERE workspace_id = ? AND id = ?`, workspace, key).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrForbidden
	}
	return err
}

func (s *Service) auditPresetApplication(ctx context.Context, tx *sql.Tx, actor Principal, manager, target WorkspaceID, controls ManagementPresetControls, action string, audit AuditContext) error {
	return s.audit(ctx, tx, AuditEvent{EventType: "management_preset." + action, ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: manager, TargetType: "workspace", TargetKey: int64(target), Action: "management_preset." + action, Outcome: "success", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress, Metadata: metadata(map[string]any{"preset_id": controls.PresetID, "controls": controls}), CreatedAt: s.now().UTC()})
}
