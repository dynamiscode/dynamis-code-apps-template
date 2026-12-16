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

type WorkspaceModelInput struct {
	Provider                    string   `json:"provider"`
	Model                       string   `json:"model"`
	DisplayName                 string   `json:"displayName"`
	ReasoningLevels             []string `json:"reasoningLevels"`
	MaxInputTokens              int64    `json:"maxInputTokens"`
	InputPriceMicrosPerMillion  int64    `json:"inputPriceMicrosPerMillion"`
	OutputPriceMicrosPerMillion int64    `json:"outputPriceMicrosPerMillion"`
	Tools                       bool     `json:"tools"`
	Vision                      bool     `json:"vision"`
	Streaming                   bool     `json:"streaming"`
	StructuredOutput            bool     `json:"structuredOutput"`
	Source                      string   `json:"source"`
	Verified                    bool     `json:"verified"`
	Enabled                     bool     `json:"enabled"`
	MakeDefault                 bool     `json:"makeDefault"`
}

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

// ListWorkspaceModels returns every catalog-managed model row for an advanced
// AI administrator, including disabled and incomplete rows.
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
		SELECT provider, model, display_name, reasoning_levels, max_input_tokens,
			input_price_micros_per_million, output_price_micros_per_million,
			tools, vision, streaming, structured_output, source, verified, enabled
		FROM ai_workspace_models WHERE workspace_id = ? ORDER BY provider, display_name, model
	`), workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]ModelOption, 0)
	for rows.Next() {
		var model ModelOption
		var levelsJSON string
		var tools, vision, streaming, structured, verified, enabled int
		if err := rows.Scan(&model.Provider, &model.Model, &model.DisplayName, &levelsJSON, &model.MaxInputTokens,
			&model.InputPriceMicrosPerMillion, &model.OutputPriceMicrosPerMillion,
			&tools, &vision, &streaming, &structured, &model.Source, &verified, &enabled); err != nil {
			return nil, err
		}
		if model.Provider == "" {
			model.Provider = ProviderOpenAI
		}
		if model.DisplayName == "" {
			model.DisplayName = model.Model
		}
		model.Tools, model.Vision, model.Streaming, model.StructuredOutput = tools != 0, vision != 0, streaming != 0, structured != 0
		model.Verified, model.Enabled = verified != 0, enabled != 0
		_ = json.Unmarshal([]byte(levelsJSON), &model.ReasoningLevels)
		if model.ReasoningLevels == nil {
			model.ReasoningLevels = []string{}
		}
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

func (s *Service) SaveWorkspaceModel(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input WorkspaceModelInput) ([]ModelOption, error) {
	fields := map[string]string{}
	input.Provider = strings.TrimSpace(input.Provider)
	input.Model = strings.TrimSpace(input.Model)
	if !validModel(input.Provider, true) {
		fields["provider"] = "Choose a provider."
	}
	if !validModel(input.Model, true) {
		fields["model"] = "Enter a valid model identifier."
	}
	levels, ok := normalizeReasoningStrict(input.ReasoningLevels)
	if !ok {
		fields["reasoningLevels"] = "Choose only low, medium, or high."
	}
	if input.MaxInputTokens < 0 || input.MaxInputTokens > maxInputTokens {
		fields["maxInputTokens"] = "Enter a valid input token limit."
	}
	if input.InputPriceMicrosPerMillion < 0 || input.InputPriceMicrosPerMillion > maxPriceMicrosPerMillion {
		fields["inputPriceMicrosPerMillion"] = "Enter a valid input price."
	}
	if input.OutputPriceMicrosPerMillion < 0 || input.OutputPriceMicrosPerMillion > maxPriceMicrosPerMillion {
		fields["outputPriceMicrosPerMillion"] = "Enter a valid output price."
	}
	if len(fields) > 0 {
		return nil, &InvalidError{Fields: fields}
	}
	input.ReasoningLevels = levels
	input.DisplayName = strings.TrimSpace(input.DisplayName)
	if input.DisplayName == "" {
		input.DisplayName = input.Model
	}
	input.Source = strings.TrimSpace(input.Source)
	if input.Source == "" {
		input.Source = "catalog"
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := s.authorizeAIConfigureTx(ctx, tx, actor, workspaceID); err != nil {
		return nil, err
	}
	var providerExists int
	if err := s.queryRow(ctx, tx, `SELECT COUNT(*) FROM ai_provider_connections WHERE workspace_id = ? AND provider = ? AND status IN ('valid', 'limited', 'configured')`, workspaceID, input.Provider).Scan(&providerExists); err != nil {
		return nil, err
	}
	if providerExists == 0 {
		return nil, &InvalidError{Fields: map[string]string{"provider": "Validate this provider connection before enabling its models."}}
	}
	now := s.now().UTC()
	encoded, err := json.Marshal(input.ReasoningLevels)
	if err != nil {
		return nil, err
	}
	if _, err := s.exec(ctx, tx, `
		INSERT INTO ai_workspace_models (
			workspace_id, provider, model, display_name, reasoning_levels, max_input_tokens,
			input_price_micros_per_million, output_price_micros_per_million,
			tools, vision, streaming, structured_output, enabled, verified, source, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (workspace_id, model) DO UPDATE SET
			provider = excluded.provider, display_name = excluded.display_name, reasoning_levels = excluded.reasoning_levels,
			max_input_tokens = excluded.max_input_tokens, input_price_micros_per_million = excluded.input_price_micros_per_million,
			output_price_micros_per_million = excluded.output_price_micros_per_million,
			tools = excluded.tools, vision = excluded.vision, streaming = excluded.streaming, structured_output = excluded.structured_output,
			enabled = excluded.enabled, verified = excluded.verified, source = excluded.source, updated_at = excluded.updated_at
	`, workspaceID, input.Provider, input.Model, input.DisplayName, string(encoded), input.MaxInputTokens,
		input.InputPriceMicrosPerMillion, input.OutputPriceMicrosPerMillion,
		boolInt(input.Tools), boolInt(input.Vision), boolInt(input.Streaming), boolInt(input.StructuredOutput),
		boolInt(input.Enabled), boolInt(input.Verified), input.Source, stamp(now), stamp(now)); err != nil {
		return nil, err
	}
	if err := s.syncDefaultAfterModelTx(ctx, tx, workspaceID, input.Provider, input.Model, input.Enabled, input.MakeDefault, now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.ListWorkspaceModels(ctx, actor, workspaceID)
}

func (s *Service) SetWorkspaceModelDefault(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, provider, model string) error {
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
	return tx.Commit()
}

func (s *Service) SetWorkspaceModelEnabled(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, provider, model string, enabled bool) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.authorizeAIConfigureTx(ctx, tx, actor, workspaceID); err != nil {
		return err
	}
	result, err := s.exec(ctx, tx, `UPDATE ai_workspace_models SET enabled = ?, updated_at = ? WHERE workspace_id = ? AND provider = ? AND model = ?`, boolInt(enabled), stamp(s.now().UTC()), workspaceID, provider, model)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrModelUnavailable
	}
	if err := s.syncDefaultAfterModelTx(ctx, tx, workspaceID, provider, model, enabled, false, s.now().UTC()); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) DeleteWorkspaceModel(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, provider, model string) error {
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
	if err := s.clearDefaultIfMatchesTx(ctx, tx, workspaceID, provider, model, s.now().UTC()); err != nil {
		return err
	}
	return tx.Commit()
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
		return s.setDefaultModelTx(ctx, tx, workspaceID, provider, model, now)
	}
	return err
}

func (s *Service) clearDefaultIfMatchesTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, provider, model string, now time.Time) error {
	_, err := s.exec(ctx, tx, `UPDATE workspace_ai_settings SET model = '', revision = revision + 1, updated_at = ? WHERE workspace_id = ? AND (model = ? OR (provider = ? AND model = ?))`, stamp(now), workspaceID, model, provider, model)
	return err
}
