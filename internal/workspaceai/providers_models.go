package workspaceai

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/identity"
)

type WorkspaceModelDefaults struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
}

func (s *Service) WorkspaceModelDefaults(ctx context.Context, workspaceID identity.WorkspaceID) (WorkspaceModelDefaults, error) {
	var defaults WorkspaceModelDefaults
	err := s.queryRow(ctx, s.db, `SELECT provider, model FROM workspace_ai_settings WHERE workspace_id = ?`, workspaceID).Scan(&defaults.Provider, &defaults.Model)
	if errors.Is(err, sql.ErrNoRows) {
		return WorkspaceModelDefaults{}, nil
	}
	return defaults, err
}

func (s *Service) authorizeAIConfigureTx(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspaceID identity.WorkspaceID) error {
	current, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspaceID, identity.AIConfigure)
	if err != nil {
		if errors.Is(err, identity.ErrForbidden) {
			return identity.ErrForbidden
		}
		return err
	}
	if current.Role == identity.Viewer {
		return identity.ErrForbidden
	}
	return nil
}

// ListWorkspaceModels returns the workspace allowlist with model values read
// from the active shared catalog snapshot. No catalog traits are copied here.
func (s *Service) ListWorkspaceModels(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) ([]ModelOption, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := s.authorizeAIConfigureTx(ctx, tx, actor, workspaceID); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, s.bind(`
		SELECT wm.provider, wm.model, cm.display_name, cm.reasoning_levels, cm.context_limit,
			cm.input_price_micros_per_million, cm.output_price_micros_per_million,
			cm.tools, cm.vision, cm.streaming, cm.structured_output, wm.enabled
		FROM ai_workspace_models wm
		JOIN ai_catalog_state st ON st.id = 1
		JOIN ai_catalog_models cm ON cm.snapshot_id = COALESCE(st.pinned_snapshot_id, st.current_snapshot_id)
			AND cm.provider = wm.provider AND cm.model = wm.model
		WHERE wm.workspace_id = ?
			AND (NOT EXISTS (SELECT 1 FROM ai_provider_connections any_pc WHERE any_pc.workspace_id = wm.workspace_id)
				OR EXISTS (SELECT 1 FROM ai_provider_connections pc WHERE pc.workspace_id = wm.workspace_id AND pc.provider = wm.provider AND pc.status IN ('valid', 'limited', 'configured')))
		ORDER BY wm.enabled DESC, cm.display_name, wm.provider, wm.model
	`), workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]ModelOption, 0)
	for rows.Next() {
		var model ModelOption
		var levelsJSON string
		var tools, vision, streaming, structured, enabled int
		if err := rows.Scan(&model.Provider, &model.Model, &model.DisplayName, &levelsJSON, &model.MaxInputTokens,
			&model.InputPriceMicrosPerMillion, &model.OutputPriceMicrosPerMillion,
			&tools, &vision, &streaming, &structured, &enabled); err != nil {
			return nil, err
		}
		if model.DisplayName == "" {
			model.DisplayName = model.Model
		}
		model.ReasoningLevels = []string{}
		_ = json.Unmarshal([]byte(levelsJSON), &model.ReasoningLevels)
		if model.ReasoningLevels == nil {
			model.ReasoningLevels = []string{}
		}
		model.Tools, model.Vision, model.Streaming, model.StructuredOutput = tools != 0, vision != 0, streaming != 0, structured != 0
		model.Source, model.Verified, model.Enabled = "catalog", true, enabled != 0
		result = append(result, model)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Service) catalogModelAvailableTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, provider, model string) (bool, error) {
	var catalog int
	if err := s.queryRow(ctx, tx, `
		SELECT COUNT(*) FROM ai_catalog_state st
		JOIN ai_catalog_models cm ON cm.snapshot_id = COALESCE(st.pinned_snapshot_id, st.current_snapshot_id)
		WHERE st.id = 1 AND cm.provider = ? AND cm.model = ?
	`, provider, model).Scan(&catalog); err != nil {
		return false, err
	}
	if catalog == 0 {
		return false, nil
	}
	rows, err := tx.QueryContext(ctx, s.bind(`
		SELECT available_models FROM ai_provider_connections
		WHERE workspace_id = ? AND provider = ? AND status IN ('valid', 'limited', 'configured')
	`), workspaceID, provider)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var available sql.NullString
		if err := rows.Scan(&available); err != nil {
			return false, err
		}
		if !available.Valid {
			return true, nil
		}
		var ids []string
		if err := json.Unmarshal([]byte(available.String), &ids); err != nil {
			continue
		}
		for _, id := range ids {
			if id == model {
				return true, nil
			}
		}
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	return false, rows.Err()
}

// SetWorkspaceModelEnabled adds or removes a model from the workspace allowlist.
// Model identifiers and traits come only from the active catalog snapshot.
func (s *Service) SetWorkspaceModelEnabled(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, provider, model string, enabled bool) error {
	return retrySerializable(ctx, func() error {
		return s.setWorkspaceModelEnabled(ctx, actor, workspaceID, provider, model, enabled)
	})
}

func (s *Service) setWorkspaceModelEnabled(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, provider, model string, enabled bool) error {
	provider = strings.TrimSpace(provider)
	model = strings.TrimSpace(model)
	if !validModel(provider, true) || !validModel(model, true) {
		return &InvalidError{Fields: map[string]string{"model": "Choose a model from a connected provider."}}
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.authorizeAIConfigureTx(ctx, tx, actor, workspaceID); err != nil {
		return err
	}
	now := s.now().UTC()
	if enabled {
		available, err := s.catalogModelAvailableTx(ctx, tx, workspaceID, provider, model)
		if err != nil {
			return err
		}
		if !available {
			return ErrModelUnavailable
		}
		if _, err := s.exec(ctx, tx, `
			INSERT INTO ai_workspace_models (workspace_id, provider, model, enabled, is_default, created_at, updated_at)
			VALUES (?, ?, ?, 1, 0, ?, ?)
			ON CONFLICT (workspace_id, provider, model) DO UPDATE SET enabled = 1, updated_at = excluded.updated_at
		`, workspaceID, provider, model, stamp(now), stamp(now)); err != nil {
			return err
		}
	} else {
		if _, err := s.exec(ctx, tx, `UPDATE ai_workspace_models SET enabled = 0, is_default = 0, updated_at = ? WHERE workspace_id = ? AND provider = ? AND model = ?`, stamp(now), workspaceID, provider, model); err != nil {
			return err
		}
	}
	if err := s.syncDefaultAfterModelTx(ctx, tx, workspaceID, provider, model, enabled, false, now); err != nil {
		return err
	}
	if err := s.invalidateProviderPrivacyTx(ctx, tx, workspaceID, provider, model); err != nil {
		return err
	}
	cancelRuns, err := s.reconcileProviderPrivacyTx(ctx, tx, workspaceID, provider, model, now)
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if s.effects != nil && len(cancelRuns) > 0 {
		s.effects.CancelRuns(ctx, workspaceID, cancelRuns)
	}
	return nil
}

func (s *Service) SetWorkspaceModelDefault(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, provider, model string) error {
	return retrySerializable(ctx, func() error {
		return s.setWorkspaceModelDefault(ctx, actor, workspaceID, provider, model)
	})
}

func (s *Service) setWorkspaceModelDefault(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, provider, model string) error {
	provider = strings.TrimSpace(provider)
	model = strings.TrimSpace(model)
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.authorizeAIConfigureTx(ctx, tx, actor, workspaceID); err != nil {
		return err
	}
	var enabled int
	err = s.queryRow(ctx, tx, `SELECT enabled FROM ai_workspace_models WHERE workspace_id = ? AND provider = ? AND model = ?`, workspaceID, provider, model).Scan(&enabled)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && enabled == 0) {
		return &InvalidError{Fields: map[string]string{"model": "Enable a model before making it the workspace default."}}
	}
	if err != nil {
		return err
	}
	if err := s.setDefaultModelTx(ctx, tx, workspaceID, provider, model, s.now().UTC()); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `UPDATE ai_workspace_models SET is_default = CASE WHEN provider = ? AND model = ? THEN 1 ELSE 0 END WHERE workspace_id = ?`, provider, model, workspaceID); err != nil {
		return err
	}
	now := s.now().UTC()
	if err := s.invalidateWorkspaceProviderPrivacyTx(ctx, tx, workspaceID); err != nil {
		return err
	}
	cancelRuns, err := s.reconcileProviderPrivacyTx(ctx, tx, workspaceID, "", "", now)
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if s.effects != nil && len(cancelRuns) > 0 {
		s.effects.CancelRuns(ctx, workspaceID, cancelRuns)
	}
	return nil
}

func (s *Service) DeleteWorkspaceModel(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, provider, model string) error {
	return retrySerializable(ctx, func() error {
		return s.deleteWorkspaceModel(ctx, actor, workspaceID, provider, model)
	})
}

func (s *Service) deleteWorkspaceModel(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, provider, model string) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.authorizeAIConfigureTx(ctx, tx, actor, workspaceID); err != nil {
		return err
	}
	if _, err := s.exec(ctx, tx, `DELETE FROM ai_workspace_models WHERE workspace_id = ? AND provider = ? AND model = ?`, workspaceID, provider, model); err != nil {
		return err
	}
	now := s.now().UTC()
	if err := s.clearDefaultIfMatchesTx(ctx, tx, workspaceID, provider, model, now); err != nil {
		return err
	}
	if err := s.invalidateWorkspaceProviderPrivacyTx(ctx, tx, workspaceID); err != nil {
		return err
	}
	cancelRuns, err := s.reconcileProviderPrivacyTx(ctx, tx, workspaceID, provider, model, now)
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if s.effects != nil && len(cancelRuns) > 0 {
		s.effects.CancelRuns(ctx, workspaceID, cancelRuns)
	}
	return nil
}

func (s *Service) setDefaultModelTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, provider, model string, now time.Time) error {
	if _, err := s.exec(ctx, tx, `INSERT INTO workspace_ai_settings (workspace_id, provider, model, workspace_monthly_budget_cents, user_monthly_budget_cents, enabled, revision, created_at, updated_at) VALUES (?, ?, ?, ?, ?, 0, 1, ?, ?) ON CONFLICT (workspace_id) DO NOTHING`, workspaceID, provider, model, DefaultWorkspaceMonthlyBudgetCents, DefaultUserMonthlyBudgetCents, stamp(now), stamp(now)); err != nil {
		return err
	}
	_, err := s.exec(ctx, tx, `UPDATE workspace_ai_settings SET provider = ?, model = ?, revision = revision + 1, updated_at = ? WHERE workspace_id = ?`, provider, model, stamp(now), workspaceID)
	return err
}

func (s *Service) syncDefaultAfterModelTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, provider, model string, enabled, makeDefault bool, now time.Time) error {
	if !enabled {
		return s.clearDefaultIfMatchesTx(ctx, tx, workspaceID, provider, model, now)
	}
	if makeDefault {
		return s.setDefaultModelTx(ctx, tx, workspaceID, provider, model, now)
	}
	var currentProvider, currentModel string
	err := s.queryRow(ctx, tx, `SELECT provider, model FROM workspace_ai_settings WHERE workspace_id = ?`, workspaceID).Scan(&currentProvider, &currentModel)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && strings.TrimSpace(currentModel) == "") {
		if _, err := s.exec(ctx, tx, `UPDATE ai_workspace_models SET is_default = CASE WHEN provider = ? AND model = ? THEN 1 ELSE 0 END WHERE workspace_id = ?`, provider, model, workspaceID); err != nil {
			return err
		}
		return s.setDefaultModelTx(ctx, tx, workspaceID, provider, model, now)
	}
	return err
}

func (s *Service) clearDefaultIfMatchesTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, provider, model string, now time.Time) error {
	_, err := s.exec(ctx, tx, `UPDATE workspace_ai_settings SET model = '', revision = revision + 1, updated_at = ? WHERE workspace_id = ? AND (model = ? OR (provider = ? AND model = ?))`, stamp(now), workspaceID, model, provider, model)
	return err
}
