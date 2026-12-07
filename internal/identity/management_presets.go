package identity

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
)

type PresetAction string

const (
	PresetSet   PresetAction = "set"
	PresetReset PresetAction = "reset"
)

type PresetLimit struct {
	Action PresetAction `json:"action"`
	Value  int64        `json:"value,omitempty"`
}

func (limit PresetLimit) MarshalJSON() ([]byte, error) {
	value := (*int64)(nil)
	if limit.Action == PresetSet {
		value = &limit.Value
	}
	return json.Marshal(struct {
		Action PresetAction `json:"action"`
		Value  *int64       `json:"value,omitempty"`
	}{Action: limit.Action, Value: value})
}

type ManagementPresetControls struct {
	PresetID      string                  `json:"preset_id,omitempty"`
	Grants        *ManagementGrants       `json:"grants,omitempty"`
	Descendants   *PresetLimit            `json:"descendants,omitempty"`
	Memberships   *PresetLimit            `json:"memberships,omitempty"`
	Clients       *PresetLimit            `json:"clients,omitempty"`
	RetainedBytes *PresetLimit            `json:"retainedBytes,omitempty"`
	Features      map[string]PresetAction `json:"features,omitempty"`
	Connection    PresetAction            `json:"connection,omitempty"`
}

type ManagementPreset struct {
	ID          int64                    `json:"id"`
	Name        string                   `json:"name"`
	Description string                   `json:"description"`
	Controls    ManagementPresetControls `json:"controls"`
}

func validPresetControls(c ManagementPresetControls) bool {
	for _, limit := range []*PresetLimit{c.Descendants, c.Memberships, c.Clients, c.RetainedBytes} {
		if limit != nil && (limit.Action != PresetSet && limit.Action != PresetReset || limit.Action == PresetSet && limit.Value < 0) {
			return false
		}
	}
	if c.Connection != "" && c.Connection != PresetSet && c.Connection != PresetReset {
		return false
	}
	for feature, action := range c.Features {
		if feature != "clients" && feature != "catalog" && feature != "transactions" && feature != "files" || action != PresetSet && action != PresetReset {
			return false
		}
	}
	return true
}

func (s *Service) ListManagementPresets(ctx context.Context, actor Principal) ([]ManagementPreset, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := s.managedWorkspaceInvitationManager(ctx, tx, actor, "invitations:read"); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, s.bind(`SELECT id, name, description, controls FROM management_presets WHERE workspace_id = ? ORDER BY name, id`), actor.WorkspaceID)
	if err != nil {
		return nil, err
	}
	var presets []ManagementPreset
	for rows.Next() {
		var preset ManagementPreset
		var encoded string
		if err := rows.Scan(&preset.ID, &preset.Name, &preset.Description, &encoded); err != nil {
			rows.Close()
			return nil, err
		}
		if err := json.Unmarshal([]byte(encoded), &preset.Controls); err != nil {
			rows.Close()
			return nil, err
		}
		presets = append(presets, preset)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return presets, nil
}

func (s *Service) SaveManagementPreset(ctx context.Context, actor Principal, preset ManagementPreset, audit AuditContext) (ManagementPreset, error) {
	preset.Name = strings.TrimSpace(preset.Name)
	if preset.Name == "" || preset.Controls.PresetID != "" || !validPresetControls(preset.Controls) {
		return ManagementPreset{}, ErrInvalidProfile
	}
	encoded, err := json.Marshal(preset.Controls)
	if err != nil {
		return ManagementPreset{}, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ManagementPreset{}, err
	}
	defer tx.Rollback()
	if err := s.managedWorkspaceInvitationManager(ctx, tx, actor, "invitations:create"); err != nil {
		return ManagementPreset{}, err
	}
	if preset.ID == 0 {
		err = s.queryRow(ctx, tx, `INSERT INTO management_presets (workspace_id, name, description, controls) VALUES (?, ?, ?, ?) RETURNING id`, actor.WorkspaceID, preset.Name, preset.Description, string(encoded)).Scan(&preset.ID)
	} else {
		var result sql.Result
		result, err = s.exec(ctx, tx, `UPDATE management_presets SET name = ?, description = ?, controls = ? WHERE workspace_id = ? AND id = ?`, preset.Name, preset.Description, string(encoded), actor.WorkspaceID, preset.ID)
		if err == nil {
			var n int64
			n, err = result.RowsAffected()
			if err == nil && n != 1 {
				return ManagementPreset{}, ErrForbidden
			}
		}
	}
	if err != nil {
		return ManagementPreset{}, err
	}
	if err := s.audit(ctx, tx, AuditEvent{EventType: "management_preset.saved", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: actor.WorkspaceID, TargetType: "management_preset", TargetKey: preset.ID, Action: "management_preset.saved", Outcome: "success", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress, CreatedAt: s.now().UTC()}); err != nil {
		return ManagementPreset{}, err
	}
	if err := tx.Commit(); err != nil {
		return ManagementPreset{}, err
	}
	return preset, nil
}

func (s *Service) DeleteManagementPreset(ctx context.Context, actor Principal, id int64, audit AuditContext) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.managedWorkspaceInvitationManager(ctx, tx, actor, "invitations:create"); err != nil {
		return err
	}
	result, err := s.exec(ctx, tx, `DELETE FROM management_presets WHERE workspace_id = ? AND id = ?`, actor.WorkspaceID, id)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return ErrForbidden
	}
	if err := s.audit(ctx, tx, AuditEvent{EventType: "management_preset.deleted", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod, WorkspaceID: actor.WorkspaceID, TargetType: "management_preset", TargetKey: id, Action: "management_preset.deleted", Outcome: "success", RequestID: audit.RequestID, SourceAddress: audit.SourceAddress, CreatedAt: s.now().UTC()}); err != nil {
		return err
	}
	return tx.Commit()
}
