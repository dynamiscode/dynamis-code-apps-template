// Package workspaceai stores each workspace's optional AI configuration and
// encrypted OpenAI credential. It never calls a provider or exposes secrets.
package workspaceai

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
)

const (
	ProviderOpenAI = "openai"

	StatusDisabled                Status = "disabled"
	StatusConfigurationIncomplete Status = "configuration_incomplete"
	StatusReady                   Status = "ready"
	StatusUnavailable             Status = "unavailable"
	StatusActivationBlocked       Status = "activation_blocked"
	StatusEnabled                 Status = "enabled"

	DefaultWorkspaceMonthlyBudgetCents int64 = 5000
	DefaultUserMonthlyBudgetCents      int64 = 1000
	maxBudgetCents                           = 100_000_000
	maxModelLength                           = 100
	maxAPIKeyLength                          = 1024
)

type Status string

var (
	ErrInvalidInput         = errors.New("workspace AI settings are invalid")
	ErrSettingsStale        = errors.New("workspace AI settings changed; review and save again")
	ErrSecretKey            = errors.New("workspace AI encryption key is unavailable")
	ErrNotConfigured        = errors.New("workspace AI settings are not configured")
	ErrIncomplete           = errors.New("workspace AI configuration is incomplete")
	ErrUnavailable          = errors.New("workspace AI credential is unavailable")
	ErrConfirmationRequired = errors.New("disabling workspace AI requires confirmation")
	ErrDisabled             = errors.New("workspace AI is disabled")
	ErrActivationBlocked    = errors.New("workspace AI activation is blocked pending verification")
)

// InvalidError names the fields that failed validation without echoing values.
type InvalidError struct {
	Fields map[string]string
}

func (e *InvalidError) Error() string { return ErrInvalidInput.Error() }
func (e *InvalidError) Unwrap() error { return ErrInvalidInput }

// Settings is the masked view shown to a workspace owner. The provider key is
// write-only and only its presence is reported.
type Settings struct {
	Configured                  bool   `json:"configured"`
	Provider                    string `json:"provider"`
	Model                       string `json:"model"`
	APIKeySet                   bool   `json:"apiKeySet"`
	WorkspaceMonthlyBudgetCents int64  `json:"workspaceMonthlyBudgetCents"`
	UserMonthlyBudgetCents      int64  `json:"userMonthlyBudgetCents"`
	SavedEnabled                bool   `json:"savedEnabled"`
	Revision                    int64  `json:"revision"`
	Status                      Status `json:"status"`
	ActivationGateOpen          bool   `json:"activationGateOpen"`
}

// SaveInput is the owner's configuration form. A blank APIKey keeps the stored
// key; the key never returns to the browser.
type SaveInput struct {
	Revision                    int64
	Provider                    string
	Model                       string
	WorkspaceMonthlyBudgetCents int64
	UserMonthlyBudgetCents      int64
	APIKey                      string
}

type stored struct {
	provider                    string
	model                       string
	ciphertext                  string
	keyVersion                  int
	workspaceMonthlyBudgetCents int64
	userMonthlyBudgetCents      int64
	enabled                     bool
	revision                    int64
	updatedAt                   time.Time
}

type Service struct {
	db                 *sql.DB
	driver             config.DatabaseDriver
	auth               *identity.Service
	secrets            secretbox.Keyring
	activationVerified bool
	now                func() time.Time
	onDisable          func(context.Context, *sql.Tx, identity.WorkspaceID, time.Time) error
}

func NewService(db *sql.DB, driver config.DatabaseDriver, auth *identity.Service, secrets secretbox.Keyring, activationVerified bool) *Service {
	return &Service{
		db: db, driver: driver, auth: auth, secrets: secrets,
		activationVerified: activationVerified, now: time.Now,
	}
}

func (s *Service) ActivationGateOpen() bool { return s.activationVerified }

// SetDisableHook registers the in-transaction callback that cancels dependent
// pending work when an owner disables AI. It must be set at composition time.
func (s *Service) SetDisableHook(hook func(context.Context, *sql.Tx, identity.WorkspaceID, time.Time) error) {
	s.onDisable = hook
}

// RuntimeStatus reports non-secret runtime availability for a workspace. It is
// called only after the assistant service has authorized the member.
type RuntimeStatus struct {
	Configured         bool
	Provider           string
	Model              string
	Enabled            bool
	ActivationGateOpen bool
	Status             Status
}

// Runtime is the server-side provider configuration for one authorized run.
// APIKey must never be returned to the browser, logged, or placed in workflow
// history.
type Runtime struct {
	Provider                    string
	Model                       string
	APIKey                      string
	WorkspaceMonthlyBudgetCents int64
	UserMonthlyBudgetCents      int64
}

// RuntimeStatus returns the current availability without decrypting or
// exposing the credential.
func (s *Service) RuntimeStatus(ctx context.Context, workspaceID identity.WorkspaceID) (RuntimeStatus, error) {
	row, found, err := s.loadFrom(ctx, s.db, workspaceID)
	if err != nil {
		return RuntimeStatus{}, err
	}
	if !found {
		return RuntimeStatus{Status: StatusDisabled, ActivationGateOpen: s.activationVerified}, nil
	}
	status := s.settings(row, true)
	return RuntimeStatus{
		Configured: status.Configured, Provider: status.Provider, Model: status.Model,
		Enabled: row.enabled, ActivationGateOpen: s.activationVerified, Status: status.Status,
	}, nil
}

// Runtime returns the decrypted provider configuration only when AI is
// enabled, complete, readable, and the installation activation gate is open.
func (s *Service) Runtime(ctx context.Context, workspaceID identity.WorkspaceID) (Runtime, error) {
	row, found, err := s.loadFrom(ctx, s.db, workspaceID)
	if err != nil {
		return Runtime{}, err
	}
	if !found {
		return Runtime{}, ErrNotConfigured
	}
	if !row.enabled {
		return Runtime{}, ErrDisabled
	}
	if !s.activationVerified {
		return Runtime{}, ErrActivationBlocked
	}
	if !s.complete(row) {
		return Runtime{}, ErrIncomplete
	}
	key, err := s.secrets.Open(row.keyVersion, row.ciphertext)
	if err != nil {
		return Runtime{}, ErrUnavailable
	}
	return Runtime{
		Provider: row.provider, Model: row.model, APIKey: key,
		WorkspaceMonthlyBudgetCents: row.workspaceMonthlyBudgetCents,
		UserMonthlyBudgetCents:      row.userMonthlyBudgetCents,
	}, nil
}

// Get returns masked settings and truthful status to a workspace owner.
func (s *Service) Get(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) (Settings, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return Settings{}, err
	}
	defer tx.Rollback()
	if err := s.authorizeOwnerTx(ctx, tx, actor, workspaceID); err != nil {
		return Settings{}, err
	}
	row, found, err := s.loadFrom(ctx, tx, workspaceID)
	if err != nil {
		return Settings{}, err
	}
	if err := tx.Commit(); err != nil {
		return Settings{}, err
	}
	return s.settings(row, found), nil
}

// Save stores validated configuration and its encrypted credential in the same
// serializable transaction as the owner authorization and audit event.
func (s *Service) Save(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input SaveInput, audit identity.AuditContext) (Settings, error) {
	normalized, err := normalizeSave(input)
	if err != nil {
		return Settings{}, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Settings{}, err
	}
	defer tx.Rollback()
	if err := s.authorizeOwnerTx(ctx, tx, actor, workspaceID); err != nil {
		return Settings{}, err
	}
	existing, found, err := s.loadFrom(ctx, tx, workspaceID)
	if err != nil {
		return Settings{}, err
	}
	if !found {
		if normalized.Revision != 0 {
			return Settings{}, ErrSettingsStale
		}
	} else if existing.revision != normalized.Revision {
		return Settings{}, ErrSettingsStale
	}

	ciphertext, keyVersion := existing.ciphertext, existing.keyVersion
	keyChanged := false
	if normalized.APIKey != "" {
		if !s.secrets.Configured() {
			return Settings{}, ErrSecretKey
		}
		sealed, version, sealErr := s.secrets.Seal(normalized.APIKey)
		if sealErr != nil {
			return Settings{}, ErrSecretKey
		}
		ciphertext, keyVersion = sealed, version
		keyChanged = true
	}

	enabled := existing.enabled
	if !found {
		enabled = false
	}
	now := s.now().UTC()
	nextRevision := int64(1)
	if found {
		nextRevision = existing.revision + 1
		result, err := s.exec(ctx, tx, `
			UPDATE workspace_ai_settings SET
				provider = ?, model = ?, encrypted_api_key = ?, secret_key_version = ?,
				workspace_monthly_budget_cents = ?, user_monthly_budget_cents = ?,
				updated_at = ?, revision = ?
			WHERE workspace_id = ? AND revision = ?
		`, normalized.Provider, normalized.Model, ciphertext, keyVersion,
			normalized.WorkspaceMonthlyBudgetCents, normalized.UserMonthlyBudgetCents,
			stamp(now), nextRevision, workspaceID, existing.revision)
		if err != nil {
			return Settings{}, err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return Settings{}, err
		}
		if affected != 1 {
			return Settings{}, ErrSettingsStale
		}
	} else {
		result, err := s.exec(ctx, tx, `
			INSERT INTO workspace_ai_settings (
				workspace_id, provider, model, encrypted_api_key, secret_key_version,
				workspace_monthly_budget_cents, user_monthly_budget_cents, enabled, revision,
				created_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (workspace_id) DO NOTHING
		`, workspaceID, normalized.Provider, normalized.Model, ciphertext, keyVersion,
			normalized.WorkspaceMonthlyBudgetCents, normalized.UserMonthlyBudgetCents,
			boolInt(enabled), nextRevision, stamp(now), stamp(now))
		if err != nil {
			return Settings{}, err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return Settings{}, err
		}
		if affected != 1 {
			return Settings{}, ErrSettingsStale
		}
	}

	next := stored{
		provider: normalized.Provider, model: normalized.Model,
		ciphertext: ciphertext, keyVersion: keyVersion,
		workspaceMonthlyBudgetCents: normalized.WorkspaceMonthlyBudgetCents,
		userMonthlyBudgetCents:      normalized.UserMonthlyBudgetCents,
		enabled:                     enabled, revision: nextRevision, updatedAt: now,
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
		EventType: "workspace_ai.updated", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod,
		WorkspaceID: workspaceID, TargetType: "workspace", TargetKey: int64(workspaceID),
		Action: "workspace_ai.update", Outcome: "success", RequestID: audit.RequestID,
		SourceAddress: audit.SourceAddress,
		Metadata: metadata(map[string]any{
			"provider": normalized.Provider, "model": normalized.Model,
			"workspaceMonthlyBudgetCents": normalized.WorkspaceMonthlyBudgetCents,
			"userMonthlyBudgetCents":      normalized.UserMonthlyBudgetCents,
			"keyChanged":                  keyChanged, "replaced": found,
			"savedEnabled": enabled, "revision": nextRevision,
		}),
		CreatedAt: now,
	}); err != nil {
		return Settings{}, err
	}
	if err := tx.Commit(); err != nil {
		return Settings{}, err
	}
	return s.settings(next, true), nil
}

// Enable records the owner's saved preference only when the required
// configuration is present and readable. It never calls a provider and does not
// bypass the installation activation gate.
func (s *Service) Enable(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, revision int64, audit identity.AuditContext) (Settings, error) {
	if revision < 0 {
		return Settings{}, &InvalidError{Fields: map[string]string{"revision": "The revision is invalid."}}
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Settings{}, err
	}
	defer tx.Rollback()
	if err := s.authorizeOwnerTx(ctx, tx, actor, workspaceID); err != nil {
		return Settings{}, err
	}
	row, found, err := s.loadFrom(ctx, tx, workspaceID)
	if err != nil {
		return Settings{}, err
	}
	if !found {
		return Settings{}, ErrIncomplete
	}
	if row.revision != revision {
		return Settings{}, ErrSettingsStale
	}
	if !s.complete(row) {
		return Settings{}, ErrIncomplete
	}
	if _, err := s.secrets.Open(row.keyVersion, row.ciphertext); err != nil {
		return Settings{}, ErrUnavailable
	}
	if row.enabled {
		if err := tx.Commit(); err != nil {
			return Settings{}, err
		}
		return s.settings(row, true), nil
	}
	now := s.now().UTC()
	nextRevision := row.revision + 1
	result, err := s.exec(ctx, tx, `
		UPDATE workspace_ai_settings SET enabled = 1, revision = ?, updated_at = ?
		WHERE workspace_id = ? AND revision = ?
	`, nextRevision, stamp(now), workspaceID, row.revision)
	if err != nil {
		return Settings{}, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return Settings{}, err
	}
	if affected != 1 {
		return Settings{}, ErrSettingsStale
	}
	row.enabled, row.revision, row.updatedAt = true, nextRevision, now
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
		EventType: "workspace_ai.preference_updated", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod,
		WorkspaceID: workspaceID, TargetType: "workspace", TargetKey: int64(workspaceID),
		Action: "workspace_ai.enable", Outcome: "success", RequestID: audit.RequestID,
		SourceAddress: audit.SourceAddress,
		Metadata: metadata(map[string]any{
			"savedEnabled": true, "activationBlocked": !s.activationVerified, "revision": nextRevision,
		}),
		CreatedAt: now,
	}); err != nil {
		return Settings{}, err
	}
	if err := tx.Commit(); err != nil {
		return Settings{}, err
	}
	return s.settings(row, true), nil
}

// Disable clears the owner's saved preference without a deployment. It requires
// explicit confirmation from the caller.
func (s *Service) Disable(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, revision int64, confirmed bool, audit identity.AuditContext) (Settings, error) {
	if !confirmed {
		return Settings{}, ErrConfirmationRequired
	}
	if revision < 0 {
		return Settings{}, &InvalidError{Fields: map[string]string{"revision": "The revision is invalid."}}
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Settings{}, err
	}
	defer tx.Rollback()
	if err := s.authorizeOwnerTx(ctx, tx, actor, workspaceID); err != nil {
		return Settings{}, err
	}
	row, found, err := s.loadFrom(ctx, tx, workspaceID)
	if err != nil {
		return Settings{}, err
	}
	if !found {
		if revision != 0 {
			return Settings{}, ErrSettingsStale
		}
		if err := tx.Commit(); err != nil {
			return Settings{}, err
		}
		return s.settings(stored{}, false), nil
	}
	if row.revision != revision {
		return Settings{}, ErrSettingsStale
	}
	if !row.enabled {
		if err := tx.Commit(); err != nil {
			return Settings{}, err
		}
		return s.settings(row, true), nil
	}
	now := s.now().UTC()
	nextRevision := row.revision + 1
	result, err := s.exec(ctx, tx, `
		UPDATE workspace_ai_settings SET enabled = 0, revision = ?, updated_at = ?
		WHERE workspace_id = ? AND revision = ?
	`, nextRevision, stamp(now), workspaceID, row.revision)
	if err != nil {
		return Settings{}, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return Settings{}, err
	}
	if affected != 1 {
		return Settings{}, ErrSettingsStale
	}
	row.enabled, row.revision, row.updatedAt = false, nextRevision, now
	if s.onDisable != nil {
		if err := s.onDisable(ctx, tx, workspaceID, now); err != nil {
			return Settings{}, err
		}
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
		EventType: "workspace_ai.preference_updated", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod,
		WorkspaceID: workspaceID, TargetType: "workspace", TargetKey: int64(workspaceID),
		Action: "workspace_ai.disable", Outcome: "success", RequestID: audit.RequestID,
		SourceAddress: audit.SourceAddress,
		Metadata: metadata(map[string]any{
			"confirmed": true, "savedEnabled": false, "revision": nextRevision,
		}),
		CreatedAt: now,
	}); err != nil {
		return Settings{}, err
	}
	if err := tx.Commit(); err != nil {
		return Settings{}, err
	}
	return s.settings(row, true), nil
}

func (s *Service) authorizeOwnerTx(ctx context.Context, tx *sql.Tx, actor identity.Principal, workspaceID identity.WorkspaceID) error {
	current, err := s.auth.AuthorizePrincipalInTx(ctx, tx, actor, workspaceID, identity.WorkspaceRead)
	if err != nil {
		if errors.Is(err, identity.ErrForbidden) {
			return identity.ErrForbidden
		}
		return err
	}
	if current.Role != identity.Owner {
		return identity.ErrForbidden
	}
	return nil
}

func (s *Service) complete(row stored) bool {
	return row.provider == ProviderOpenAI && strings.TrimSpace(row.model) != "" &&
		row.ciphertext != "" && row.workspaceMonthlyBudgetCents > 0 && row.userMonthlyBudgetCents > 0
}

func (s *Service) settings(row stored, found bool) Settings {
	settings := Settings{ActivationGateOpen: s.activationVerified}
	if !found {
		settings.Status = StatusDisabled
		return settings
	}
	settings.Configured = true
	settings.Provider = row.provider
	settings.Model = row.model
	settings.APIKeySet = row.ciphertext != ""
	settings.WorkspaceMonthlyBudgetCents = row.workspaceMonthlyBudgetCents
	settings.UserMonthlyBudgetCents = row.userMonthlyBudgetCents
	settings.SavedEnabled = row.enabled
	settings.Revision = row.revision
	readable := true
	if row.ciphertext != "" {
		if _, err := s.secrets.Open(row.keyVersion, row.ciphertext); err != nil {
			readable = false
		}
	}
	switch {
	case row.ciphertext != "" && !readable:
		settings.Status = StatusUnavailable
	case !s.complete(row):
		settings.Status = StatusConfigurationIncomplete
	case !row.enabled:
		settings.Status = StatusReady
	case !s.activationVerified:
		settings.Status = StatusActivationBlocked
	default:
		settings.Status = StatusEnabled
	}
	return settings
}

func (s *Service) loadFrom(ctx context.Context, queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, workspaceID identity.WorkspaceID) (stored, bool, error) {
	var row stored
	var enabled int
	var updated string
	err := s.queryRow(ctx, queryer, `
		SELECT provider, model, encrypted_api_key, secret_key_version,
			workspace_monthly_budget_cents, user_monthly_budget_cents, enabled, revision, updated_at
		FROM workspace_ai_settings WHERE workspace_id = ?
	`, workspaceID).Scan(&row.provider, &row.model, &row.ciphertext, &row.keyVersion,
		&row.workspaceMonthlyBudgetCents, &row.userMonthlyBudgetCents, &enabled, &row.revision, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return stored{}, false, nil
	}
	if err != nil {
		return stored{}, false, err
	}
	row.enabled = enabled != 0
	row.updatedAt, _ = time.Parse(time.RFC3339Nano, updated)
	return row, true, nil
}

func normalizeSave(input SaveInput) (SaveInput, error) {
	fields := make(map[string]string)
	input.Provider = strings.TrimSpace(input.Provider)
	if input.Provider == "" {
		input.Provider = ProviderOpenAI
	}
	if input.Provider != ProviderOpenAI {
		fields["provider"] = "Choose OpenAI, the approved provider."
	}
	input.Model = strings.TrimSpace(input.Model)
	if len(input.Model) > maxModelLength || strings.ContainsFunc(input.Model, func(r rune) bool {
		return r < 0x20 || r == 0x7f || unicode.IsSpace(r)
	}) {
		fields["model"] = "Enter a model identifier with 100 characters or fewer and no spaces."
	}
	if input.WorkspaceMonthlyBudgetCents < 0 || input.WorkspaceMonthlyBudgetCents > maxBudgetCents {
		fields["workspaceMonthlyBudgetCents"] = "Enter a workspace budget between 0 and 1000000 USD."
	}
	if input.UserMonthlyBudgetCents < 0 || input.UserMonthlyBudgetCents > maxBudgetCents {
		fields["userMonthlyBudgetCents"] = "Enter a user budget between 0 and 1000000 USD."
	}
	if input.Revision < 0 {
		fields["revision"] = "The revision is invalid."
	}
	if strings.TrimSpace(input.APIKey) == "" {
		input.APIKey = ""
	} else if len(input.APIKey) > maxAPIKeyLength || strings.ContainsFunc(input.APIKey, func(r rune) bool {
		return r < 0x20 || r == 0x7f
	}) {
		fields["apiKey"] = "Enter a valid provider API key of 1024 characters or fewer."
	}
	if len(fields) > 0 {
		return SaveInput{}, &InvalidError{Fields: fields}
	}
	return input, nil
}

func (s *Service) exec(ctx context.Context, executor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, query string, args ...any) (sql.Result, error) {
	return executor.ExecContext(ctx, s.bind(query), args...)
}

func (s *Service) queryRow(ctx context.Context, queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, query string, args ...any) *sql.Row {
	return queryer.QueryRowContext(ctx, s.bind(query), args...)
}

func (s *Service) bind(query string) string { return database.Rebind(s.driver, query) }

func stamp(value time.Time) string { return value.UTC().Format(time.RFC3339Nano) }

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func metadata(value map[string]any) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "{}"
	}
	return string(encoded)
}
