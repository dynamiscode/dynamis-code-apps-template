// Package aiproviders stores workspace-owned provider connection settings and
// validates credentials against provider model endpoints. Secrets are encrypted
// with the application keyring and never returned by read operations.
package aiproviders

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
	"example.com/dynamis-code/apps-template/internal/platform/secretbox"
)

const (
	ProviderOpenAI           = "openai"
	ProviderAnthropic        = "anthropic"
	ProviderGemini           = "gemini"
	ProviderAzureOpenAI      = "azure_openai"
	ProviderBedrock          = "bedrock"
	ProviderOpenRouter       = "openrouter"
	ProviderMistral          = "mistral"
	ProviderXAI              = "xai"
	ProviderOpenAICompatible = "openai_compatible"

	StatusValidated   = "valid"
	StatusLimited     = "limited"
	StatusInvalid     = "invalid"
	StatusUnavailable = "unavailable"
	StatusConfigured  = "configured"
	StatusUnverified  = "unverified"
)

var (
	ErrInvalidInput         = errors.New("provider connection is invalid")
	ErrNotFound             = errors.New("provider connection was not found")
	ErrConfirmationRequired = errors.New("removing this provider disables workspace models and requires confirmation")
)

type Definition struct {
	Provider           string `json:"provider"`
	Name               string `json:"name"`
	AuthMode           string `json:"authMode"`
	RequiresKey        bool   `json:"requiresKey"`
	RequiresEndpoint   bool   `json:"requiresEndpoint"`
	RequiresRegion     bool   `json:"requiresRegion"`
	RequiresDeployment bool   `json:"requiresDeployment"`
	RequiresAccessKey  bool   `json:"requiresAccessKey"`
	SupportsBaseURL    bool   `json:"supportsBaseUrl"`
}

var definitions = []Definition{
	{Provider: ProviderOpenAI, Name: "OpenAI", AuthMode: "api_key", RequiresKey: true},
	{Provider: ProviderAnthropic, Name: "Anthropic", AuthMode: "api_key", RequiresKey: true},
	{Provider: ProviderGemini, Name: "Google Gemini", AuthMode: "api_key", RequiresKey: true},
	{Provider: ProviderAzureOpenAI, Name: "Azure OpenAI", AuthMode: "api_key", RequiresKey: true, RequiresEndpoint: true, RequiresDeployment: true},
	{Provider: ProviderBedrock, Name: "AWS Bedrock", AuthMode: "access_key", RequiresRegion: true, RequiresAccessKey: true},
	{Provider: ProviderOpenRouter, Name: "OpenRouter", AuthMode: "api_key", RequiresKey: true},
	{Provider: ProviderMistral, Name: "Mistral", AuthMode: "api_key", RequiresKey: true},
	{Provider: ProviderXAI, Name: "xAI", AuthMode: "api_key", RequiresKey: true},
	{Provider: ProviderOpenAICompatible, Name: "OpenAI-compatible endpoint", AuthMode: "api_key", RequiresKey: true, RequiresEndpoint: true, SupportsBaseURL: true},
}

func Definitions() []Definition {
	return append([]Definition(nil), definitions...)
}

func definitionFor(provider string) (Definition, bool) {
	for _, item := range definitions {
		if item.Provider == provider {
			return item, true
		}
	}
	return Definition{}, false
}

type Config struct {
	APIKey          string `json:"apiKey,omitempty"`
	BaseURL         string `json:"baseUrl,omitempty"`
	Endpoint        string `json:"endpoint,omitempty"`
	Region          string `json:"region,omitempty"`
	Deployment      string `json:"deployment,omitempty"`
	AccessKeyID     string `json:"accessKeyId,omitempty"`
	SecretAccessKey string `json:"secretAccessKey,omitempty"`
}

type Connection struct {
	ID               int64      `json:"id"`
	Provider         string     `json:"provider"`
	ProviderName     string     `json:"providerName"`
	Name             string     `json:"name"`
	Status           string     `json:"status"`
	StatusDetail     string     `json:"statusDetail"`
	ValidatedAt      *time.Time `json:"validatedAt"`
	APIKeySet        bool       `json:"apiKeySet"`
	BaseURL          string     `json:"baseUrl,omitempty"`
	Endpoint         string     `json:"endpoint,omitempty"`
	Region           string     `json:"region,omitempty"`
	Deployment       string     `json:"deployment,omitempty"`
	AccessKeySet     bool       `json:"accessKeySet"`
	AvailableModels  []string   `json:"availableModels,omitempty"`
	ModelsEnumerated bool       `json:"modelsEnumerated"`
	CreatedAt        time.Time  `json:"createdAt"`
	UpdatedAt        time.Time  `json:"updatedAt"`
}

type SaveInput struct {
	ID              int64  `json:"id"`
	Provider        string `json:"provider"`
	Name            string `json:"name"`
	APIKey          string `json:"apiKey"`
	BaseURL         string `json:"baseUrl"`
	Endpoint        string `json:"endpoint"`
	Region          string `json:"region"`
	Deployment      string `json:"deployment"`
	AccessKeyID     string `json:"accessKeyId"`
	SecretAccessKey string `json:"secretAccessKey"`
}

type DeleteInput struct {
	Confirmed bool
}

type DeleteResult struct {
	Deleted        bool  `json:"deleted"`
	AffectedModels int64 `json:"affectedModels"`
}

type Service struct {
	db      *sql.DB
	driver  config.DatabaseDriver
	secrets secretbox.Keyring
	client  *http.Client
	now     func() time.Time

	invalidatePrivacy func(context.Context, *sql.Tx, int64, string, string, time.Time) ([]int64, error)
	cancelPrivacyRuns func(context.Context, int64, []int64)
}

func New(db *sql.DB, driver config.DatabaseDriver, secrets secretbox.Keyring, client *http.Client, now func() time.Time) *Service {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	if now == nil {
		now = time.Now
	}
	return &Service{db: db, driver: driver, secrets: secrets, client: client, now: now}
}

// SetPrivacyEffects wires provider-privacy invalidation into the atomic
// connection write transaction. Callers without a hook still invalidate review
// rows directly so tests and standalone composition fail closed.
func (s *Service) SetPrivacyEffects(invalidate func(context.Context, *sql.Tx, int64, string, string, time.Time) ([]int64, error), cancel func(context.Context, int64, []int64)) {
	s.invalidatePrivacy = invalidate
	s.cancelPrivacyRuns = cancel
}

func (s *Service) invalidatePrivacyTx(ctx context.Context, tx *sql.Tx, workspaceID int64, provider string, now time.Time) ([]int64, error) {
	if s.invalidatePrivacy != nil {
		return s.invalidatePrivacy(ctx, tx, workspaceID, provider, "", now)
	}
	_, err := tx.ExecContext(ctx, s.bind(`UPDATE ai_provider_privacy_reviews SET snapshot = '' WHERE workspace_id = ? AND provider = ?`), workspaceID, provider)
	return nil, err
}

func (s *Service) bind(query string) string { return database.Rebind(s.driver, query) }
func (s *Service) timestamp() time.Time     { return s.now().UTC() }
func stamp(t time.Time) string              { return t.UTC().Format(time.RFC3339Nano) }

func (s *Service) List(ctx context.Context, workspaceID int64) ([]Connection, error) {
	rows, err := s.db.QueryContext(ctx, s.bind(`
		SELECT id, provider, name, config_encrypted, secret_key_version, status, status_detail, available_models, validated_at, created_at, updated_at
		FROM ai_provider_connections WHERE workspace_id = ? ORDER BY provider, name, id
	`), workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]Connection, 0)
	for rows.Next() {
		var conn Connection
		var encrypted, statusDetail string
		var version int
		var validated, available sql.NullString
		var created, updated string
		if err := rows.Scan(&conn.ID, &conn.Provider, &conn.Name, &encrypted, &version, &conn.Status, &statusDetail, &available, &validated, &created, &updated); err != nil {
			return nil, err
		}
		if available.Valid {
			conn.ModelsEnumerated = true
			_ = json.Unmarshal([]byte(available.String), &conn.AvailableModels)
			if conn.AvailableModels == nil {
				conn.AvailableModels = []string{}
			}
		}
		if def, ok := definitionFor(conn.Provider); ok {
			conn.ProviderName = def.Name
		} else {
			conn.ProviderName = conn.Provider
		}
		conn.StatusDetail = statusDetail
		conn.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		conn.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated)
		if validated.Valid {
			if parsed, parseErr := time.Parse(time.RFC3339Nano, validated.String); parseErr == nil {
				conn.ValidatedAt = &parsed
			}
		}
		if cfg, err := s.openConfig(encrypted, version); err == nil {
			conn.APIKeySet = cfg.APIKey != ""
			conn.BaseURL = cfg.BaseURL
			conn.Endpoint = cfg.Endpoint
			conn.Region = cfg.Region
			conn.Deployment = cfg.Deployment
			conn.AccessKeySet = cfg.AccessKeyID != "" && cfg.SecretAccessKey != ""
		} else {
			conn.Status = StatusUnavailable
			conn.StatusDetail = "Stored credential cannot be decrypted with the current keyring."
		}
		result = append(result, conn)
	}
	return result, rows.Err()
}

func (s *Service) Save(ctx context.Context, workspaceID int64, input SaveInput) (Connection, error) {
	input.Provider = strings.TrimSpace(input.Provider)
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" {
		input.Name = input.Provider
	}
	def, ok := definitionFor(input.Provider)
	if !ok || len(input.Name) > 80 || strings.ContainsRune(input.Name, 0) {
		return Connection{}, ErrInvalidInput
	}
	var existing Config
	var existingID int64
	if input.ID > 0 {
		var encrypted string
		var version int
		err := s.db.QueryRowContext(ctx, s.bind(`
			SELECT id, config_encrypted, secret_key_version FROM ai_provider_connections WHERE workspace_id = ? AND id = ? AND provider = ?
		`), workspaceID, input.ID, input.Provider).Scan(&existingID, &encrypted, &version)
		if errors.Is(err, sql.ErrNoRows) {
			return Connection{}, ErrNotFound
		}
		if err != nil {
			return Connection{}, err
		}
		parsed, err := s.openConfig(encrypted, version)
		if err != nil {
			return Connection{}, err
		}
		existing = parsed
	}
	cfg := Config{
		APIKey: strings.TrimSpace(input.APIKey), BaseURL: strings.TrimSpace(input.BaseURL),
		Endpoint: strings.TrimSpace(input.Endpoint), Region: strings.TrimSpace(input.Region),
		Deployment: strings.TrimSpace(input.Deployment), AccessKeyID: strings.TrimSpace(input.AccessKeyID),
		SecretAccessKey: strings.TrimSpace(input.SecretAccessKey),
	}
	if input.ID > 0 {
		if cfg.APIKey == "" {
			cfg.APIKey = existing.APIKey
		}
		if cfg.BaseURL == "" {
			cfg.BaseURL = existing.BaseURL
		}
		if cfg.Endpoint == "" {
			cfg.Endpoint = existing.Endpoint
		}
		if cfg.Region == "" {
			cfg.Region = existing.Region
		}
		if cfg.Deployment == "" {
			cfg.Deployment = existing.Deployment
		}
		if cfg.AccessKeyID == "" {
			cfg.AccessKeyID = existing.AccessKeyID
		}
		if cfg.SecretAccessKey == "" {
			cfg.SecretAccessKey = existing.SecretAccessKey
		}
	}
	if err := validateConfig(def, cfg); err != nil {
		return Connection{}, err
	}
	status, detail, models, enumerated := s.validate(ctx, def, cfg)
	var available any
	if enumerated {
		encodedModels, marshalErr := json.Marshal(models)
		if marshalErr != nil {
			return Connection{}, marshalErr
		}
		available = string(encodedModels)
	}
	now := s.timestamp()
	encoded, err := json.Marshal(cfg)
	if err != nil {
		return Connection{}, err
	}
	sealed, version, err := s.secrets.Seal(string(encoded))
	if err != nil {
		return Connection{}, err
	}
	var id int64
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Connection{}, err
	}
	defer tx.Rollback()
	if input.ID > 0 {
		result, err := tx.ExecContext(ctx, s.bind(`
			UPDATE ai_provider_connections SET name = ?, config_encrypted = ?, secret_key_version = ?, status = ?, status_detail = ?, available_models = ?, validated_at = ?, updated_at = ?
			WHERE workspace_id = ? AND id = ?
		`), input.Name, sealed, version, status, detail, available, stamp(now), stamp(now), workspaceID, input.ID)
		if err != nil {
			return Connection{}, err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return Connection{}, err
		}
		if affected != 1 {
			return Connection{}, ErrNotFound
		}
		id = input.ID
	} else {
		result, err := tx.ExecContext(ctx, s.bind(`
			INSERT INTO ai_provider_connections (
				workspace_id, provider, name, config_encrypted, secret_key_version, status, status_detail, available_models, validated_at, created_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`), workspaceID, input.Provider, input.Name, sealed, version, status, detail, available, stamp(now), stamp(now), stamp(now))
		if err != nil {
			return Connection{}, err
		}
		id, err = result.LastInsertId()
		if err != nil {
			return Connection{}, err
		}
		if s.driver == config.Postgres {
			if err := tx.QueryRowContext(ctx, s.bind(`SELECT id FROM ai_provider_connections WHERE workspace_id = ? AND provider = ? AND name = ?`), workspaceID, input.Provider, input.Name).Scan(&id); err != nil {
				return Connection{}, err
			}
		}
	}
	cancelRuns, err := s.invalidatePrivacyTx(ctx, tx, workspaceID, input.Provider, now)
	if err != nil {
		return Connection{}, err
	}
	if err := tx.Commit(); err != nil {
		return Connection{}, err
	}
	if s.cancelPrivacyRuns != nil && len(cancelRuns) > 0 {
		s.cancelPrivacyRuns(ctx, workspaceID, cancelRuns)
	}
	list, err := s.List(ctx, workspaceID)
	if err != nil {
		return Connection{}, err
	}
	for _, item := range list {
		if item.ID == id {
			return item, nil
		}
	}
	return Connection{}, ErrNotFound
}

func (s *Service) Delete(ctx context.Context, workspaceID int64, id int64, input DeleteInput) (DeleteResult, error) {
	var provider string
	err := s.db.QueryRowContext(ctx, s.bind(`SELECT provider FROM ai_provider_connections WHERE workspace_id = ? AND id = ?`), workspaceID, id).Scan(&provider)
	if errors.Is(err, sql.ErrNoRows) {
		return DeleteResult{}, ErrNotFound
	}
	if err != nil {
		return DeleteResult{}, err
	}
	var affected int64
	if err := s.db.QueryRowContext(ctx, s.bind(`SELECT COUNT(*) FROM ai_workspace_models WHERE workspace_id = ? AND provider = ? AND enabled = 1`), workspaceID, provider).Scan(&affected); err != nil {
		return DeleteResult{}, err
	}
	if affected > 0 && !input.Confirmed {
		return DeleteResult{AffectedModels: affected}, ErrConfirmationRequired
	}
	now := s.timestamp()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return DeleteResult{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, s.bind(`UPDATE ai_workspace_models SET enabled = 0, updated_at = ? WHERE workspace_id = ? AND provider = ?`), stamp(now), workspaceID, provider); err != nil {
		return DeleteResult{}, err
	}
	if _, err := tx.ExecContext(ctx, s.bind(`DELETE FROM ai_provider_connections WHERE workspace_id = ? AND id = ?`), workspaceID, id); err != nil {
		return DeleteResult{}, err
	}
	cancelRuns, err := s.invalidatePrivacyTx(ctx, tx, workspaceID, provider, now)
	if err != nil {
		return DeleteResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return DeleteResult{}, err
	}
	if s.cancelPrivacyRuns != nil && len(cancelRuns) > 0 {
		s.cancelPrivacyRuns(ctx, workspaceID, cancelRuns)
	}
	return DeleteResult{Deleted: true, AffectedModels: affected}, nil
}

// Config returns the decrypted connection configuration for a workspace
// provider. Multiple connections for custom providers resolve to the first
// matching connection.
func (s *Service) Config(ctx context.Context, workspaceID int64, provider string) (Config, bool, error) {
	var encrypted, status string
	var version int
	err := s.db.QueryRowContext(ctx, s.bind(`
		SELECT config_encrypted, secret_key_version, status FROM ai_provider_connections
		WHERE workspace_id = ? AND provider = ? ORDER BY id LIMIT 1
	`), workspaceID, provider).Scan(&encrypted, &version, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return Config{}, false, nil
	}
	if err != nil {
		return Config{}, false, err
	}
	cfg, err := s.openConfig(encrypted, version)
	if err != nil {
		return Config{}, false, err
	}
	return cfg, true, nil
}

func (s *Service) openConfig(encrypted string, version int) (Config, error) {
	plain, err := s.secrets.Open(version, encrypted)
	if err != nil {
		return Config{}, err
	}
	var cfg Config
	if err := json.Unmarshal([]byte(plain), &cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func validateConfig(def Definition, cfg Config) error {
	if def.RequiresKey && cfg.APIKey == "" {
		return ErrInvalidInput
	}
	if def.RequiresEndpoint && cfg.Endpoint == "" && cfg.BaseURL == "" {
		return ErrInvalidInput
	}
	if def.RequiresRegion && cfg.Region == "" {
		return ErrInvalidInput
	}
	if def.RequiresDeployment && cfg.Deployment == "" {
		return ErrInvalidInput
	}
	if def.RequiresAccessKey && (cfg.AccessKeyID == "" || cfg.SecretAccessKey == "") {
		return ErrInvalidInput
	}
	if cfg.BaseURL != "" {
		parsed, err := url.Parse(cfg.BaseURL)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil {
			return ErrInvalidInput
		}
	}
	if cfg.Endpoint != "" {
		parsed, err := url.Parse(cfg.Endpoint)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil {
			return ErrInvalidInput
		}
	}
	return nil
}

func (s *Service) validate(ctx context.Context, def Definition, cfg Config) (string, string, []string, bool) {
	if def.Provider == ProviderBedrock {
		return StatusConfigured, "Credentials saved. Verify Bedrock model access in AWS.", nil, false
	}
	if def.Provider == ProviderAzureOpenAI {
		endpoint := strings.TrimRight(cfg.Endpoint, "/") + "/openai/models?api-version=2024-06-01"
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return StatusInvalid, "Azure endpoint is invalid.", nil, false
		}
		request.Header.Set("api-key", cfg.APIKey)
		return s.statusForResponse(request)
	}
	var endpoint string
	headers := map[string]string{}
	switch def.Provider {
	case ProviderAnthropic:
		endpoint = "https://api.anthropic.com/v1/models"
		headers["x-api-key"] = cfg.APIKey
		headers["anthropic-version"] = "2023-06-01"
	case ProviderGemini:
		if cfg.BaseURL == "" {
			endpoint = "https://generativelanguage.googleapis.com/v1beta/models?key=" + url.QueryEscape(cfg.APIKey)
		} else {
			endpoint = strings.TrimRight(cfg.BaseURL, "/") + "/models?key=" + url.QueryEscape(cfg.APIKey)
		}
	case ProviderOpenRouter:
		base := cfg.BaseURL
		if base == "" {
			base = "https://openrouter.ai/api/v1"
		}
		endpoint = strings.TrimRight(base, "/") + "/models"
		headers["Authorization"] = "Bearer " + cfg.APIKey
	case ProviderMistral:
		base := cfg.BaseURL
		if base == "" {
			base = "https://api.mistral.ai/v1"
		}
		endpoint = strings.TrimRight(base, "/") + "/models"
		headers["Authorization"] = "Bearer " + cfg.APIKey
	case ProviderXAI:
		base := cfg.BaseURL
		if base == "" {
			base = "https://api.x.ai/v1"
		}
		endpoint = strings.TrimRight(base, "/") + "/models"
		headers["Authorization"] = "Bearer " + cfg.APIKey
	default:
		base := cfg.BaseURL
		if base == "" {
			base = "https://api.openai.com/v1"
		}
		endpoint = strings.TrimRight(base, "/") + "/models"
		headers["Authorization"] = "Bearer " + cfg.APIKey
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return StatusInvalid, "Provider endpoint is invalid.", nil, false
	}
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	request.Header.Set("Accept", "application/json")
	return s.statusForResponse(request)
}

func (s *Service) statusForResponse(request *http.Request) (string, string, []string, bool) {
	client := s.client
	if client == nil {
		client = http.DefaultClient
	}
	response, err := client.Do(request)
	if err != nil {
		return StatusUnavailable, "Provider validation endpoint is unavailable.", nil, false
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(response.Body, 2<<20))
	switch {
	case response.StatusCode >= 200 && response.StatusCode < 300:
		models := extractModelIDs(body)
		return StatusValidated, "Provider credentials accepted.", models, models != nil
	case response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden:
		return StatusInvalid, "Provider rejected the credentials.", nil, false
	case response.StatusCode == http.StatusNotFound:
		return StatusLimited, "Provider accepted the endpoint but denied model listing; model access is limited.", nil, false
	case response.StatusCode >= 500:
		return StatusUnavailable, "Provider validation endpoint is unavailable.", nil, false
	default:
		return StatusLimited, fmt.Sprintf("Provider returned status %d during validation.", response.StatusCode), nil, false
	}
}

func extractModelIDs(body []byte) []string {
	var payload struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
		Models []struct {
			Name string `json:"name"`
			ID   string `json:"id"`
		} `json:"models"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil
	}
	seen := map[string]bool{}
	result := make([]string, 0)
	add := func(id string) {
		id = strings.TrimPrefix(strings.TrimSpace(id), "models/")
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		result = append(result, id)
	}
	for _, item := range payload.Data {
		add(item.ID)
	}
	for _, item := range payload.Models {
		add(item.Name)
		add(item.ID)
	}
	if len(result) == 0 {
		return nil
	}
	return result
}
