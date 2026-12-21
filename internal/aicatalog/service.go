// Package aicatalog synchronizes normalized model metadata from external
// catalog sources into the application database. It never handles workspace
// provider credentials or user content.
package aicatalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

const (
	SourceModelsDev  = "models.dev"
	SourceOpenRouter = "openrouter"
	SourceAA         = "artificial_analysis"

	StatusReady  = "ready"
	StatusStale  = "stale"
	StatusFailed = "failed"
	SyncInterval = 15 * time.Minute
	StaleAfter   = 30 * time.Minute
	MaxSnapshots = 30

	defaultListLimit = 50
	maxListLimit     = 100
)

type Model struct {
	Provider                         string          `json:"provider"`
	Model                            string          `json:"model"`
	DisplayName                      string          `json:"displayName"`
	Lifecycle                        string          `json:"lifecycle"`
	ContextLimit                     int64           `json:"contextLimit"`
	MaxOutputTokens                  int64           `json:"maxOutputTokens"`
	Tools                            bool            `json:"tools"`
	Vision                           bool            `json:"vision"`
	Streaming                        bool            `json:"streaming"`
	StructuredOutput                 bool            `json:"structuredOutput"`
	ReasoningLevels                  []string        `json:"reasoningLevels"`
	InputPriceMicrosPerMillion       int64           `json:"inputPriceMicrosPerMillion"`
	CachedInputPriceMicrosPerMillion int64           `json:"cachedInputPriceMicrosPerMillion"`
	CacheWritePriceMicrosPerMillion  int64           `json:"cacheWritePriceMicrosPerMillion"`
	OutputPriceMicrosPerMillion      int64           `json:"outputPriceMicrosPerMillion"`
	PriceTiers                       json.RawMessage `json:"priceTiers"`
	Benchmarks                       json.RawMessage `json:"benchmarks"`
	Metadata                         json.RawMessage `json:"metadata"`
	Provenance                       json.RawMessage `json:"provenance"`
	CheckedAt                        time.Time       `json:"checkedAt"`
}

type Snapshot struct {
	ID         int64          `json:"id"`
	Version    string         `json:"version"`
	Status     string         `json:"status"`
	Error      string         `json:"error"`
	ModelCount int            `json:"modelCount"`
	FetchedAt  time.Time      `json:"fetchedAt"`
	Sources    map[string]any `json:"sources"`
}

type State struct {
	CurrentSnapshotID *int64         `json:"currentSnapshotId"`
	PinnedSnapshotID  *int64         `json:"pinnedSnapshotId"`
	LastSyncedAt      *time.Time     `json:"lastSyncedAt"`
	LastAttemptAt     *time.Time     `json:"lastAttemptAt"`
	LastError         string         `json:"lastError"`
	Status            string         `json:"status"`
	Stale             bool           `json:"stale"`
	Sources           map[string]any `json:"sources"`
}

type Query struct {
	Provider string
	// AllowedModels restricts results to connected workspace providers. A nil
	// model slice means the provider cannot enumerate models (show catalog
	// models for that provider); an empty slice exposes nothing for it.
	AllowedModels    map[string][]string
	Q                string
	Lifecycle        string
	Tools            bool
	Vision           bool
	Reasoning        bool
	Streaming        bool
	StructuredOutput bool
	MinContext       int64
	Sort             string
	Offset           int
	Limit            int
}

type Result struct {
	Models     []Model `json:"models"`
	Total      int     `json:"total"`
	NextOffset *int    `json:"nextOffset,omitempty"`
	SnapshotID int64   `json:"snapshotId"`
}

type SyncResult struct {
	SnapshotID int64             `json:"snapshotId"`
	ModelCount int               `json:"modelCount"`
	FetchedAt  time.Time         `json:"fetchedAt"`
	Sources    map[string]any    `json:"sources"`
	Errors     map[string]string `json:"errors,omitempty"`
}

type Options struct {
	Client                *http.Client
	ModelsDevURL          string
	OpenRouterURL         string
	ArtificialAnalysisURL string
	ArtificialAnalysisKey string
	Now                   func() time.Time
	FetchTimeout          time.Duration
}

type Service struct {
	db     *sql.DB
	driver config.DatabaseDriver
	opts   Options

	invalidatePrivacy func(context.Context, *sql.Tx, int64, string, string, time.Time) ([]int64, error)
	cancelPrivacyRuns func(context.Context, int64, []int64)
}

func New(db *sql.DB, driver config.DatabaseDriver, opts Options) *Service {
	if opts.Client == nil {
		opts.Client = &http.Client{Timeout: 20 * time.Second}
	}
	if opts.ModelsDevURL == "" {
		opts.ModelsDevURL = "https://models.dev/api.json"
	}
	if opts.OpenRouterURL == "" {
		opts.OpenRouterURL = "https://openrouter.ai/api/v1/models"
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.FetchTimeout <= 0 {
		opts.FetchTimeout = 25 * time.Second
	}
	return &Service{db: db, driver: driver, opts: opts}
}

func (s *Service) bind(query string) string { return database.Rebind(s.driver, query) }
func (s *Service) now() time.Time           { return s.opts.Now().UTC() }
func stamp(t time.Time) string              { return t.UTC().Format(time.RFC3339Nano) }

// SetPrivacyEffects wires provider-privacy invalidation into catalog snapshot
// switches. Without a hook, affected review rows are still invalidated.
func (s *Service) SetPrivacyEffects(invalidate func(context.Context, *sql.Tx, int64, string, string, time.Time) ([]int64, error), cancel func(context.Context, int64, []int64)) {
	s.invalidatePrivacy = invalidate
	s.cancelPrivacyRuns = cancel
}

type privacyCancelGroup struct {
	workspaceID int64
	runIDs      []int64
}

// invalidateChangedReviewsTx invalidates only reviews whose model metadata or
// features changed between the old and new active snapshots. Sync with identical
// catalog data therefore does not expire owner reviews.
func (s *Service) invalidateChangedReviewsTx(ctx context.Context, tx *sql.Tx, oldActive, newActive int64, now time.Time) ([]privacyCancelGroup, error) {
	if oldActive == 0 || newActive == 0 || oldActive == newActive {
		return nil, nil
	}
	rows, err := tx.QueryContext(ctx, s.bind(`
		SELECT r.workspace_id, r.provider, r.model
		FROM ai_provider_privacy_reviews r
		WHERE NOT EXISTS (
			SELECT 1 FROM ai_catalog_models o
			JOIN ai_catalog_models n ON n.snapshot_id = ? AND n.provider = o.provider AND n.model = o.model
			WHERE o.snapshot_id = ? AND o.provider = r.provider AND o.model = r.model
				AND o.lifecycle = n.lifecycle AND o.context_limit = n.context_limit AND o.max_output_tokens = n.max_output_tokens
				AND o.tools = n.tools AND o.vision = n.vision AND o.streaming = n.streaming AND o.structured_output = n.structured_output
				AND o.reasoning_levels = n.reasoning_levels
				AND o.input_price_micros_per_million = n.input_price_micros_per_million
				AND o.output_price_micros_per_million = n.output_price_micros_per_million
		)
	`), newActive, oldActive)
	if err != nil {
		return nil, err
	}
	type target struct {
		workspaceID     int64
		provider, model string
	}
	targets := make([]target, 0)
	for rows.Next() {
		var item target
		if err := rows.Scan(&item.workspaceID, &item.provider, &item.model); err != nil {
			rows.Close()
			return nil, err
		}
		targets = append(targets, item)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	groups := make([]privacyCancelGroup, 0)
	for _, item := range targets {
		if s.invalidatePrivacy != nil {
			runs, err := s.invalidatePrivacy(ctx, tx, item.workspaceID, item.provider, item.model, now)
			if err != nil {
				return nil, err
			}
			if len(runs) > 0 {
				groups = append(groups, privacyCancelGroup{workspaceID: item.workspaceID, runIDs: runs})
			}
			continue
		}
		if _, err := tx.ExecContext(ctx, s.bind(`UPDATE ai_provider_privacy_reviews SET snapshot = '' WHERE workspace_id = ? AND provider = ? AND model = ?`), item.workspaceID, item.provider, item.model); err != nil {
			return nil, err
		}
	}
	return groups, nil
}

// Start ensures the catalog state row exists, performs an initial sync when no
// snapshot is available, and runs the 15-minute background refresh until ctx is
// canceled.
func (s *Service) Start(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, s.bind(`INSERT INTO ai_catalog_state (id, updated_at) VALUES (1, ?) ON CONFLICT (id) DO NOTHING`), stamp(s.now())); err != nil {
		return err
	}
	state, err := s.Status(ctx)
	if err != nil {
		return err
	}
	if state.CurrentSnapshotID == nil {
		_, _ = s.Sync(ctx, "startup")
	}
	go func() {
		ticker := time.NewTicker(SyncInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_, _ = s.Sync(ctx, "scheduled")
			}
		}
	}()
	return nil
}

// Status returns the active snapshot and freshness without calling upstreams.
func (s *Service) Status(ctx context.Context) (State, error) {
	var state State
	var current, pinned sql.NullInt64
	var lastSynced, lastAttempt sql.NullString
	var lastError, sources string
	err := s.db.QueryRowContext(ctx, s.bind(`
		SELECT current_snapshot_id, pinned_snapshot_id, last_synced_at, last_attempt_at, last_error, sources
		FROM ai_catalog_state WHERE id = 1
	`)).Scan(&current, &pinned, &lastSynced, &lastAttempt, &lastError, &sources)
	if errors.Is(err, sql.ErrNoRows) {
		return State{Status: StatusFailed, Sources: map[string]any{}}, nil
	}
	if err != nil {
		return State{}, err
	}
	if current.Valid {
		state.CurrentSnapshotID = &current.Int64
	}
	if pinned.Valid {
		state.PinnedSnapshotID = &pinned.Int64
	}
	if lastSynced.Valid {
		if parsed, parseErr := time.Parse(time.RFC3339Nano, lastSynced.String); parseErr == nil {
			state.LastSyncedAt = &parsed
			state.Stale = s.now().Sub(parsed) > StaleAfter
		}
	}
	if lastAttempt.Valid {
		if parsed, parseErr := time.Parse(time.RFC3339Nano, lastAttempt.String); parseErr == nil {
			state.LastAttemptAt = &parsed
		}
	}
	state.LastError = lastError
	_ = json.Unmarshal([]byte(sources), &state.Sources)
	if state.Sources == nil {
		state.Sources = map[string]any{}
	}
	state.Status = StatusReady
	if state.CurrentSnapshotID == nil || state.LastSyncedAt == nil {
		state.Status = StatusFailed
		state.Stale = true
	} else if state.LastError != "" || state.Stale {
		state.Status = StatusStale
	}
	return state, nil
}

func (s *Service) activeSnapshot(ctx context.Context) (int64, error) {
	var current, pinned sql.NullInt64
	err := s.db.QueryRowContext(ctx, s.bind(`SELECT current_snapshot_id, pinned_snapshot_id FROM ai_catalog_state WHERE id = 1`)).Scan(&current, &pinned)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, nil
		}
		return 0, err
	}
	if pinned.Valid {
		return pinned.Int64, nil
	}
	if current.Valid {
		return current.Int64, nil
	}
	return 0, nil
}

func (s *Service) acquireLease(ctx context.Context, owner string) (bool, error) {
	now := s.now()
	result, err := s.db.ExecContext(ctx, s.bind(`
		UPDATE ai_catalog_state SET lease_owner = ?, lease_until = ?, updated_at = ?
		WHERE id = 1 AND (lease_until IS NULL OR lease_until < ? OR lease_owner = ?)
	`), owner, stamp(now.Add(2*time.Minute)), stamp(now), stamp(now), owner)
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected == 1, nil
}

func (s *Service) releaseLease(ctx context.Context, owner string) {
	_, _ = s.db.ExecContext(ctx, s.bind(`UPDATE ai_catalog_state SET lease_owner = '', lease_until = NULL, updated_at = ? WHERE id = 1 AND lease_owner = ?`), stamp(s.now()), owner)
}

// Sync fetches every enabled catalog source and stores one normalized snapshot.
// A failed sync never replaces the last good snapshot.
func (s *Service) Sync(ctx context.Context, trigger string) (SyncResult, error) {
	if _, err := s.db.ExecContext(ctx, s.bind(`INSERT INTO ai_catalog_state (id, updated_at) VALUES (1, ?) ON CONFLICT (id) DO NOTHING`), stamp(s.now())); err != nil {
		return SyncResult{}, err
	}
	owner := fmt.Sprintf("sync-%d", s.now().UnixNano())
	acquired, err := s.acquireLease(ctx, owner)
	if err != nil {
		return SyncResult{}, err
	}
	if !acquired {
		return SyncResult{}, errors.New("catalog sync is already running")
	}
	defer s.releaseLease(ctx, owner)
	now := s.now()
	_ = trigger
	models := map[string]Model{}
	errorsBySource := map[string]string{}
	sources := map[string]any{}

	devModels, devErr := s.fetchModelsDev(ctx, now)
	if devErr != nil {
		errorsBySource[SourceModelsDev] = devErr.Error()
	} else {
		sources[SourceModelsDev] = map[string]any{"ok": true, "count": len(devModels)}
		for _, model := range devModels {
			mergeModel(models, model, SourceModelsDev)
		}
	}
	orModels, orErr := s.fetchOpenRouter(ctx, now)
	if orErr != nil {
		errorsBySource[SourceOpenRouter] = orErr.Error()
	} else {
		sources[SourceOpenRouter] = map[string]any{"ok": true, "count": len(orModels)}
		for _, model := range orModels {
			mergeModel(models, model, SourceOpenRouter)
		}
	}
	if len(errorsBySource) > 0 {
		encodedErrors, _ := json.Marshal(errorsBySource)
		_, _ = s.db.ExecContext(ctx, s.bind(`
			UPDATE ai_catalog_state SET last_attempt_at = ?, last_error = ?, updated_at = ? WHERE id = 1
		`), stamp(now), string(encodedErrors), stamp(now))
	}
	list := make([]Model, 0, len(models))
	for _, model := range models {
		list = append(list, model)
	}
	if len(list) == 0 {
		errText := "all catalog sources failed"
		if len(errorsBySource) > 0 {
			if encoded, marshalErr := json.Marshal(errorsBySource); marshalErr == nil {
				errText = string(encoded)
			}
		}
		_, _ = s.db.ExecContext(ctx, s.bind(`UPDATE ai_catalog_state SET last_attempt_at = ?, last_error = ?, updated_at = ? WHERE id = 1`), stamp(now), errText, stamp(now))
		return SyncResult{}, errors.New(errText)
	}
	sourcesJSON, _ := json.Marshal(sources)
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return SyncResult{}, err
	}
	defer tx.Rollback()
	version := fmt.Sprintf("%s-%d", now.Format("20060102150405"), len(list))
	result, err := tx.ExecContext(ctx, s.bind(`
		INSERT INTO ai_catalog_snapshots (version, sources, status, error, model_count, fetched_at, created_at)
		VALUES (?, ?, ?, '', ?, ?, ?)
	`), version, string(sourcesJSON), StatusReady, len(list), stamp(now), stamp(now))
	if err != nil {
		return SyncResult{}, err
	}
	snapshotID, err := result.LastInsertId()
	if err != nil {
		return SyncResult{}, err
	}
	if s.driver == config.Postgres {
		if err := tx.QueryRowContext(ctx, s.bind(`SELECT id FROM ai_catalog_snapshots WHERE version = ?`), version).Scan(&snapshotID); err != nil {
			return SyncResult{}, err
		}
	}
	for _, model := range list {
		levels, _ := json.Marshal(model.ReasoningLevels)
		tiers := model.PriceTiers
		if len(tiers) == 0 {
			tiers = json.RawMessage("[]")
		}
		benchmarks := model.Benchmarks
		if len(benchmarks) == 0 {
			benchmarks = json.RawMessage("{}")
		}
		metadata := model.Metadata
		if len(metadata) == 0 {
			metadata = json.RawMessage("{}")
		}
		provenance := model.Provenance
		if len(provenance) == 0 {
			provenance = json.RawMessage("{}")
		}
		if _, err := tx.ExecContext(ctx, s.bind(`
			INSERT INTO ai_catalog_models (
				snapshot_id, provider, model, display_name, lifecycle, context_limit, max_output_tokens,
				tools, vision, streaming, structured_output, reasoning_levels,
				input_price_micros_per_million, cached_input_price_micros_per_million,
				cache_write_price_micros_per_million, output_price_micros_per_million,
				price_tiers, benchmarks, metadata, provenance, checked_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`), snapshotID, model.Provider, model.Model, model.DisplayName, model.Lifecycle,
			model.ContextLimit, model.MaxOutputTokens, boolInt(model.Tools), boolInt(model.Vision),
			boolInt(model.Streaming), boolInt(model.StructuredOutput), string(levels),
			model.InputPriceMicrosPerMillion, model.CachedInputPriceMicrosPerMillion,
			model.CacheWritePriceMicrosPerMillion, model.OutputPriceMicrosPerMillion,
			string(tiers), string(benchmarks), string(metadata), string(provenance), stamp(model.CheckedAt)); err != nil {
			return SyncResult{}, err
		}
	}
	var oldCurrent sql.NullInt64
	var pinned sql.NullInt64
	if err := tx.QueryRowContext(ctx, s.bind(`SELECT current_snapshot_id, pinned_snapshot_id FROM ai_catalog_state WHERE id = 1`)).Scan(&oldCurrent, &pinned); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return SyncResult{}, err
	}
	oldActive := int64(0)
	if pinned.Valid {
		oldActive = pinned.Int64
	} else if oldCurrent.Valid {
		oldActive = oldCurrent.Int64
	}
	newActive := snapshotID
	if pinned.Valid {
		newActive = pinned.Int64
	}
	cancelGroups, err := s.invalidateChangedReviewsTx(ctx, tx, oldActive, newActive, now)
	if err != nil {
		return SyncResult{}, err
	}
	if _, err := tx.ExecContext(ctx, s.bind(`
		UPDATE ai_catalog_state SET current_snapshot_id = ?, last_synced_at = ?, last_attempt_at = ?, last_error = '', sources = ?, updated_at = ?
		WHERE id = 1
	`), snapshotID, stamp(now), stamp(now), string(sourcesJSON), stamp(now)); err != nil {
		return SyncResult{}, err
	}
	if _, err := tx.ExecContext(ctx, s.bind(`
		DELETE FROM ai_catalog_snapshots WHERE id NOT IN (
			SELECT id FROM ai_catalog_snapshots ORDER BY id DESC LIMIT ?
		)
		AND id NOT IN (SELECT catalog_snapshot_id FROM ai_runs WHERE catalog_snapshot_id IS NOT NULL)
		AND id NOT IN (SELECT current_snapshot_id FROM ai_catalog_state WHERE current_snapshot_id IS NOT NULL)
		AND id NOT IN (SELECT pinned_snapshot_id FROM ai_catalog_state WHERE pinned_snapshot_id IS NOT NULL)
	`), MaxSnapshots); err != nil {
		return SyncResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return SyncResult{}, err
	}
	if s.cancelPrivacyRuns != nil {
		for _, group := range cancelGroups {
			s.cancelPrivacyRuns(ctx, group.workspaceID, group.runIDs)
		}
	}
	return SyncResult{SnapshotID: snapshotID, ModelCount: len(list), FetchedAt: now, Sources: sources, Errors: errorsBySource}, nil
}

func (s *Service) snapshotModels(ctx context.Context, snapshotID int64) ([]Snapshot, error) {
	rows, err := s.db.QueryContext(ctx, s.bind(`SELECT id, version, status, error, model_count, fetched_at FROM ai_catalog_snapshots ORDER BY id DESC LIMIT 30`))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Snapshot
	for rows.Next() {
		var snap Snapshot
		var fetched string
		if err := rows.Scan(&snap.ID, &snap.Version, &snap.Status, &snap.Error, &snap.ModelCount, &fetched); err != nil {
			return nil, err
		}
		snap.FetchedAt, _ = time.Parse(time.RFC3339Nano, fetched)
		out = append(out, snap)
	}
	return out, rows.Err()
}

// List returns the active snapshot's models with server-side filtering and
// pagination.
func (s *Service) List(ctx context.Context, query Query) (Result, error) {
	snapshotID, err := s.activeSnapshot(ctx)
	if err != nil {
		return Result{}, err
	}
	if snapshotID == 0 {
		return Result{Models: []Model{}, SnapshotID: 0}, nil
	}
	if query.Limit <= 0 {
		query.Limit = defaultListLimit
	}
	if query.Limit > maxListLimit {
		query.Limit = maxListLimit
	}
	if query.Offset < 0 {
		query.Offset = 0
	}
	var conditions []string
	var args []any
	conditions = append(conditions, "snapshot_id = ?")
	args = append(args, snapshotID)
	if query.AllowedModels != nil {
		if len(query.AllowedModels) == 0 {
			return Result{Models: []Model{}, SnapshotID: snapshotID}, nil
		}
		providers := make([]string, 0, len(query.AllowedModels))
		for provider := range query.AllowedModels {
			providers = append(providers, provider)
		}
		sort.Strings(providers)
		allowedParts := make([]string, 0, len(providers))
		for _, provider := range providers {
			models := query.AllowedModels[provider]
			if models == nil {
				allowedParts = append(allowedParts, "provider = ?")
				args = append(args, provider)
				continue
			}
			if len(models) == 0 {
				continue
			}
			placeholders := strings.TrimSuffix(strings.Repeat("?,", len(models)), ",")
			allowedParts = append(allowedParts, "(provider = ? AND model IN ("+placeholders+"))")
			args = append(args, provider)
			for _, model := range models {
				args = append(args, model)
			}
		}
		if len(allowedParts) == 0 {
			return Result{Models: []Model{}, SnapshotID: snapshotID}, nil
		}
		conditions = append(conditions, "("+strings.Join(allowedParts, " OR ")+")")
	}
	if query.Provider != "" {
		conditions = append(conditions, "provider = ?")
		args = append(args, query.Provider)
	}
	if query.Q != "" {
		conditions = append(conditions, "(lower(display_name) LIKE ? OR lower(model) LIKE ?)")
		needle := "%" + strings.ToLower(strings.TrimSpace(query.Q)) + "%"
		args = append(args, needle, needle)
	}
	if query.Lifecycle != "" {
		conditions = append(conditions, "lifecycle = ?")
		args = append(args, query.Lifecycle)
	}
	if query.Tools {
		conditions = append(conditions, "tools = 1")
	}
	if query.Vision {
		conditions = append(conditions, "vision = 1")
	}
	if query.Reasoning {
		conditions = append(conditions, "reasoning_levels NOT IN ('[]', '')")
	}
	if query.Streaming {
		conditions = append(conditions, "streaming = 1")
	}
	if query.StructuredOutput {
		conditions = append(conditions, "structured_output = 1")
	}
	if query.MinContext > 0 {
		conditions = append(conditions, "context_limit >= ?")
		args = append(args, query.MinContext)
	}
	where := strings.Join(conditions, " AND ")
	var total int
	if err := s.db.QueryRowContext(ctx, s.bind(`SELECT COUNT(*) FROM ai_catalog_models WHERE `+where), args...).Scan(&total); err != nil {
		return Result{}, err
	}
	order := "provider ASC, display_name ASC, model ASC"
	switch query.Sort {
	case "name":
		order = "display_name ASC, provider ASC, model ASC"
	case "context":
		order = "context_limit DESC, display_name ASC"
	case "input_price":
		order = "input_price_micros_per_million ASC, display_name ASC"
	case "output_price":
		order = "output_price_micros_per_million ASC, display_name ASC"
	}
	pageArgs := append(append([]any{}, args...), query.Limit, query.Offset)
	rows, err := s.db.QueryContext(ctx, s.bind(`
		SELECT provider, model, display_name, lifecycle, context_limit, max_output_tokens,
			tools, vision, streaming, structured_output, reasoning_levels,
			input_price_micros_per_million, cached_input_price_micros_per_million,
			cache_write_price_micros_per_million, output_price_micros_per_million,
			price_tiers, benchmarks, metadata, provenance, checked_at
		FROM ai_catalog_models WHERE `+where+` ORDER BY `+order+` LIMIT ? OFFSET ?
	`), pageArgs...)
	if err != nil {
		return Result{}, err
	}
	defer rows.Close()
	var models []Model
	for rows.Next() {
		var model Model
		var tools, vision, streaming, structured int
		var levels, tiers, benchmarks, metadata, provenance, checked string
		if err := rows.Scan(&model.Provider, &model.Model, &model.DisplayName, &model.Lifecycle,
			&model.ContextLimit, &model.MaxOutputTokens, &tools, &vision, &streaming, &structured,
			&levels, &model.InputPriceMicrosPerMillion, &model.CachedInputPriceMicrosPerMillion,
			&model.CacheWritePriceMicrosPerMillion, &model.OutputPriceMicrosPerMillion,
			&tiers, &benchmarks, &metadata, &provenance, &checked); err != nil {
			return Result{}, err
		}
		model.Tools, model.Vision, model.Streaming, model.StructuredOutput = tools == 1, vision == 1, streaming == 1, structured == 1
		_ = json.Unmarshal([]byte(levels), &model.ReasoningLevels)
		if model.ReasoningLevels == nil {
			model.ReasoningLevels = []string{}
		}
		model.PriceTiers, model.Benchmarks, model.Metadata, model.Provenance = json.RawMessage(tiers), json.RawMessage(benchmarks), json.RawMessage(metadata), json.RawMessage(provenance)
		model.CheckedAt, _ = time.Parse(time.RFC3339Nano, checked)
		models = append(models, model)
	}
	if err := rows.Err(); err != nil {
		return Result{}, err
	}
	if models == nil {
		models = []Model{}
	}
	result := Result{Models: models, Total: total, SnapshotID: snapshotID}
	if query.Offset+len(models) < total {
		next := query.Offset + len(models)
		result.NextOffset = &next
	}
	return result, nil
}

func (s *Service) Snapshots(ctx context.Context) ([]Snapshot, error) {
	return s.snapshotModels(ctx, 0)
}

// Pin selects a previous snapshot as the active catalog, or nil to follow the
// newest successful snapshot again.
func (s *Service) Pin(ctx context.Context, snapshotID int64) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if snapshotID > 0 {
		var exists int
		if err := tx.QueryRowContext(ctx, s.bind(`SELECT COUNT(*) FROM ai_catalog_snapshots WHERE id = ?`), snapshotID).Scan(&exists); err != nil {
			return err
		}
		if exists == 0 {
			return sql.ErrNoRows
		}
	}
	var current, pinned sql.NullInt64
	if err := tx.QueryRowContext(ctx, s.bind(`SELECT current_snapshot_id, pinned_snapshot_id FROM ai_catalog_state WHERE id = 1`)).Scan(&current, &pinned); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	oldActive := int64(0)
	if pinned.Valid {
		oldActive = pinned.Int64
	} else if current.Valid {
		oldActive = current.Int64
	}
	newActive := int64(0)
	if snapshotID > 0 {
		newActive = snapshotID
	} else if current.Valid {
		newActive = current.Int64
	}
	now := s.now()
	cancelGroups, err := s.invalidateChangedReviewsTx(ctx, tx, oldActive, newActive, now)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, s.bind(`UPDATE ai_catalog_state SET pinned_snapshot_id = ?, updated_at = ? WHERE id = 1`), sql.NullInt64{Int64: snapshotID, Valid: snapshotID > 0}, stamp(now)); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if s.cancelPrivacyRuns != nil {
		for _, group := range cancelGroups {
			s.cancelPrivacyRuns(ctx, group.workspaceID, group.runIDs)
		}
	}
	return nil
}

func (s *Service) fetchJSON(ctx context.Context, url string, headers map[string]string) ([]byte, error) {
	reqCtx, cancel := context.WithTimeout(ctx, s.opts.FetchTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "dynamis-code-model-catalog/1")
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	response, err := s.opts.Client.Do(request)
	if err != nil {
		return nil, errors.New("catalog source unavailable")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 1024))
		return nil, fmt.Errorf("catalog source returned status %d", response.StatusCode)
	}
	return io.ReadAll(io.LimitReader(response.Body, 32<<20))
}

func mergeModel(target map[string]Model, incoming Model, source string) {
	key := incoming.Provider + "\x00" + incoming.Model
	existing, ok := target[key]
	provenance := existing.Provenance
	if !ok {
		existing = incoming
		provenance = json.RawMessage(`{"sources":[]}`)
	} else {
		// models.dev is the primary source; fill only missing fields from lower
		// priority sources.
		if existing.DisplayName == "" {
			existing.DisplayName = incoming.DisplayName
		}
		if existing.ContextLimit == 0 {
			existing.ContextLimit = incoming.ContextLimit
		}
		if existing.MaxOutputTokens == 0 {
			existing.MaxOutputTokens = incoming.MaxOutputTokens
		}
		if !existing.Tools {
			existing.Tools = incoming.Tools
		}
		if !existing.Vision {
			existing.Vision = incoming.Vision
		}
		if !existing.Streaming {
			existing.Streaming = incoming.Streaming
		}
		if !existing.StructuredOutput {
			existing.StructuredOutput = incoming.StructuredOutput
		}
		if len(existing.ReasoningLevels) == 0 {
			existing.ReasoningLevels = incoming.ReasoningLevels
		}
		if existing.InputPriceMicrosPerMillion == 0 {
			existing.InputPriceMicrosPerMillion = incoming.InputPriceMicrosPerMillion
		}
		if existing.CachedInputPriceMicrosPerMillion == 0 {
			existing.CachedInputPriceMicrosPerMillion = incoming.CachedInputPriceMicrosPerMillion
		}
		if existing.CacheWritePriceMicrosPerMillion == 0 {
			existing.CacheWritePriceMicrosPerMillion = incoming.CacheWritePriceMicrosPerMillion
		}
		if existing.OutputPriceMicrosPerMillion == 0 {
			existing.OutputPriceMicrosPerMillion = incoming.OutputPriceMicrosPerMillion
		}
		if string(existing.PriceTiers) == "" || string(existing.PriceTiers) == "[]" {
			existing.PriceTiers = incoming.PriceTiers
		}
		if string(existing.Benchmarks) == "" || string(existing.Benchmarks) == "{}" {
			existing.Benchmarks = incoming.Benchmarks
		}
		if string(existing.Metadata) == "" || string(existing.Metadata) == "{}" {
			existing.Metadata = incoming.Metadata
		}
	}
	var prov struct {
		Sources []string          `json:"sources"`
		Fields  map[string]string `json:"fields,omitempty"`
	}
	_ = json.Unmarshal(provenance, &prov)
	found := false
	for _, item := range prov.Sources {
		if item == source {
			found = true
			break
		}
	}
	if !found {
		prov.Sources = append(prov.Sources, source)
	}
	if prov.Fields == nil {
		prov.Fields = map[string]string{}
	}
	encoded, _ := json.Marshal(prov)
	existing.Provenance = encoded
	if existing.CheckedAt.IsZero() || incoming.CheckedAt.After(existing.CheckedAt) {
		existing.CheckedAt = incoming.CheckedAt
	}
	target[key] = existing
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func reasoningLevels(raw []string) []string {
	has := map[string]bool{}
	for _, value := range raw {
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "low", "minimal":
			has["low"] = true
		case "medium":
			has["medium"] = true
		case "high", "xhigh", "max":
			has["high"] = true
		}
	}
	result := make([]string, 0, 3)
	for _, level := range []string{"low", "medium", "high"} {
		if has[level] {
			result = append(result, level)
		}
	}
	return result
}

func microsFromUSDPerMillion(value float64) int64 {
	if value <= 0 {
		return 0
	}
	return int64(value * 1_000_000)
}

func microsFromUSDPerToken(value float64) int64 {
	if value <= 0 {
		return 0
	}
	return int64(value * 1_000_000 * 1_000_000)
}
