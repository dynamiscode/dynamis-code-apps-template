package workspaceai

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"example.com/dynamis-code/apps-template/internal/aiproviders"
	"example.com/dynamis-code/apps-template/internal/identity"
)

const (
	ProviderPrivacyUnreviewed    = "unreviewed"
	ProviderPrivacyOwnerReviewed = "owner-reviewed"
	ProviderPrivacyExpired       = "expired"
	ProviderPrivacyInvalid       = "invalid"

	// ProviderPrivacyReviewWindow is the fixed owner-review lifetime.
	ProviderPrivacyReviewWindow = 30 * 24 * time.Hour
)

type providerPrivacyReviewError struct{}

func (providerPrivacyReviewError) Error() string { return "provider privacy review is required" }
func (providerPrivacyReviewError) Is(target error) bool {
	_, ok := target.(providerPrivacyReviewError)
	return ok
}
func (providerPrivacyReviewError) HTTPProblem() (int, string, string) {
	return 409, "ai-provider-privacy-review", "The selected model needs a current provider privacy review. Ask a workspace owner or select another eligible model."
}

// ErrProviderPrivacyReview blocks provider access until a current owner review
// covers the actual provider configuration and model features.
var ErrProviderPrivacyReview error = providerPrivacyReviewError{}

// ProviderPrivacyInput records a non-secret owner review for one workspace
// provider model. Credentials, endpoint configuration and features are read
// from the stored configuration; only the evidence references are supplied.
type ProviderPrivacyInput struct {
	Provider                string `json:"provider"`
	Model                   string `json:"model"`
	ConnectionID            int64  `json:"connectionId"`
	Account                 string `json:"account"`
	EvidenceReference       string `json:"evidenceReference"`
	Exceptions              string `json:"exceptions"`
	RetainedContentExcluded bool   `json:"retainedContentExcluded"`
	TrainingProhibited      bool   `json:"trainingProhibited"`
}

type providerPrivacyReviews struct {
	Reviews []ProviderPrivacyReview `json:"reviews"`
}

// ProviderPrivacyReview is the owner-visible review record. It contains no
// credential, secret, or private evidence content beyond the recorded
// non-secret references.
type ProviderPrivacyReview struct {
	Provider            string    `json:"provider"`
	Model               string    `json:"model"`
	ConnectionID        int64     `json:"connectionId"`
	Account             string    `json:"account"`
	Endpoint            string    `json:"endpoint,omitempty"`
	Region              string    `json:"region,omitempty"`
	Features            string    `json:"features,omitempty"`
	EvidenceReference   string    `json:"evidenceReference"`
	Exceptions          string    `json:"exceptions,omitempty"`
	ReviewerUserID      int64     `json:"reviewerUserId"`
	ReviewerEmail       string    `json:"reviewerEmail,omitempty"`
	ReviewerDisplayName string    `json:"reviewerName,omitempty"`
	ReviewedAt          time.Time `json:"reviewedAt"`
	ExpiresAt           time.Time `json:"expiresAt"`
	Status              string    `json:"status"`
}

type providerPrivacySnapshot struct {
	hash         string
	connectionID int64
	endpoint     string
	region       string
	features     string
	option       ModelOption
}

func privacyReferenceValid(value string, optional bool) bool {
	if value == "" {
		return optional
	}
	if len(value) > 1000 || strings.TrimSpace(value) != value {
		return false
	}
	if strings.ContainsFunc(value, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		return false
	}
	if strings.Contains(value, "://") {
		parsed, err := url.Parse(value)
		if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
			return false
		}
		return true
	}
	// Non-URL references are allowed only as plain document identifiers. Reject
	// query and credential-like punctuation so pasted tokens are not accepted.
	for _, r := range value {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(" ._-/#:", r) {
			continue
		}
		return false
	}
	return true
}

func privacyAccountValid(value string) bool {
	if value == "" || len(value) > 120 || strings.TrimSpace(value) != value {
		return false
	}
	for _, r := range value {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(" ._-/:#", r) {
			continue
		}
		return false
	}
	return true
}

func privacyFeatures(option ModelOption) string {
	levels := "none"
	if len(option.ReasoningLevels) > 0 {
		levels = strings.Join(option.ReasoningLevels, ",")
	}
	return "tools=" + boolString(option.Tools) +
		",vision=" + boolString(option.Vision) +
		",streaming=" + boolString(option.Streaming) +
		",structured_output=" + boolString(option.StructuredOutput) +
		",reasoning=" + levels +
		",max_input_tokens=" + intString(option.MaxInputTokens)
}

func boolString(value bool) string {
	if value {
		return "true"
	}
	return "false"
}

func intString(value int64) string {
	return strconv.FormatInt(value, 10)
}

func privacyHash(parts ...any) (string, error) {
	encoded, err := json.Marshal(parts)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:]), nil
}

// privacySnapshot reads the exact provider connection, workspace credential,
// model allowlist and catalog features that an owner review covers.
func (s *Service) privacySnapshot(ctx context.Context, queryer queryer, workspaceID identity.WorkspaceID, provider, model string) (providerPrivacySnapshot, error) {
	if !validProvider(provider) || !validModel(model, true) {
		return providerPrivacySnapshot{}, ErrProviderPrivacyReview
	}
	var wsEncrypted string
	var wsKeyVersion int
	if err := s.queryRow(ctx, queryer, `
		SELECT encrypted_api_key, secret_key_version
		FROM workspace_ai_settings WHERE workspace_id = ?
	`, workspaceID).Scan(&wsEncrypted, &wsKeyVersion); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return providerPrivacySnapshot{}, ErrProviderPrivacyReview
		}
		return providerPrivacySnapshot{}, err
	}
	var wmProvider, wmModel, cmDisplay, cmLifecycle, cmLevels string
	var wmEnabled int
	var cmContext, cmMaxOutput, cmInputPrice, cmOutputPrice int64
	var cmTools, cmVision, cmStreaming, cmStructured int
	if err := s.queryRow(ctx, queryer, `
		SELECT wm.provider, wm.model, wm.enabled,
			cm.display_name, cm.lifecycle, cm.context_limit, cm.max_output_tokens,
			cm.tools, cm.vision, cm.streaming, cm.structured_output, cm.reasoning_levels,
			cm.input_price_micros_per_million, cm.output_price_micros_per_million
		FROM ai_workspace_models wm
		JOIN ai_catalog_state st ON st.id = 1
		JOIN ai_catalog_models cm ON cm.snapshot_id = COALESCE(st.pinned_snapshot_id, st.current_snapshot_id)
			AND cm.provider = wm.provider AND cm.model = wm.model
		WHERE wm.workspace_id = ? AND wm.provider = ? AND wm.model = ? AND wm.enabled = 1
	`, workspaceID, provider, model).Scan(
		&wmProvider, &wmModel, &wmEnabled,
		&cmDisplay, &cmLifecycle, &cmContext, &cmMaxOutput,
		&cmTools, &cmVision, &cmStreaming, &cmStructured, &cmLevels,
		&cmInputPrice, &cmOutputPrice,
	); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return providerPrivacySnapshot{}, ErrProviderPrivacyReview
		}
		return providerPrivacySnapshot{}, err
	}
	var levels []string
	if err := json.Unmarshal([]byte(cmLevels), &levels); err != nil {
		levels = nil
	}
	if levels == nil {
		levels = []string{}
	}
	option := ModelOption{
		Provider: wmProvider, Model: wmModel, DisplayName: cmDisplay,
		ReasoningLevels: levels, MaxInputTokens: cmContext,
		InputPriceMicrosPerMillion: cmInputPrice, OutputPriceMicrosPerMillion: cmOutputPrice,
		Tools: cmTools != 0, Vision: cmVision != 0, Streaming: cmStreaming != 0, StructuredOutput: cmStructured != 0,
		Enabled: wmEnabled != 0, Verified: true, Source: "catalog",
	}
	var connectionID int64
	var connEncrypted, connStatus, connUpdated string
	var connVersion int
	var cfg aiproviders.Config
	connectionErr := s.queryRow(ctx, queryer, `
		SELECT id, config_encrypted, secret_key_version, status, updated_at
		FROM ai_provider_connections
		WHERE workspace_id = ? AND provider = ? ORDER BY id LIMIT 1
	`, workspaceID, provider).Scan(&connectionID, &connEncrypted, &connVersion, &connStatus, &connUpdated)
	if err := connectionErr; err != nil && !errors.Is(err, sql.ErrNoRows) {
		return providerPrivacySnapshot{}, err
	}
	payload := []any{
		wmProvider, wmModel, wmEnabled,
		cmDisplay, cmLifecycle, cmContext, cmMaxOutput, cmTools, cmVision, cmStreaming, cmStructured, cmLevels,
		cmInputPrice, cmOutputPrice,
	}
	if connectionErr == nil {
		if connStatus != aiproviders.StatusValidated && connStatus != aiproviders.StatusLimited && connStatus != aiproviders.StatusConfigured {
			return providerPrivacySnapshot{}, ErrProviderPrivacyReview
		}
		plain, err := s.secrets.Open(connVersion, connEncrypted)
		if err != nil {
			return providerPrivacySnapshot{}, ErrProviderPrivacyReview
		}
		if err := json.Unmarshal([]byte(plain), &cfg); err != nil {
			return providerPrivacySnapshot{}, ErrProviderPrivacyReview
		}
		payload = append(payload, "connection", connectionID, connEncrypted, connVersion, connStatus, connUpdated)
	} else {
		if wsEncrypted == "" {
			return providerPrivacySnapshot{}, ErrProviderPrivacyReview
		}
		plain, err := s.secrets.Open(wsKeyVersion, wsEncrypted)
		if err != nil {
			return providerPrivacySnapshot{}, ErrProviderPrivacyReview
		}
		cfg = aiproviders.Config{APIKey: plain}
		connectionID = 0
		payload = append(payload, "workspace_credential", wsEncrypted, wsKeyVersion)
	}
	hash, err := privacyHash(payload...)
	if err != nil {
		return providerPrivacySnapshot{}, err
	}
	endpoint := strings.TrimSpace(cfg.Endpoint)
	if endpoint == "" {
		endpoint = strings.TrimSpace(cfg.BaseURL)
	}
	return providerPrivacySnapshot{
		hash: hash, connectionID: connectionID,
		endpoint: endpoint, region: strings.TrimSpace(cfg.Region),
		features: privacyFeatures(option), option: option,
	}, nil
}

func (s *Service) providerPrivacyStatusAt(ctx context.Context, queryer queryer, workspaceID identity.WorkspaceID, provider, model string, now time.Time) (string, error) {
	var snapshot, reviewed string
	err := s.queryRow(ctx, queryer, `
		SELECT snapshot, reviewed_at FROM ai_provider_privacy_reviews
		WHERE workspace_id = ? AND provider = ? AND model = ?
	`, workspaceID, provider, model).Scan(&snapshot, &reviewed)
	if errors.Is(err, sql.ErrNoRows) {
		return ProviderPrivacyUnreviewed, nil
	}
	if err != nil {
		return "", err
	}
	reviewedAt, err := time.Parse(time.RFC3339Nano, reviewed)
	if err != nil {
		return ProviderPrivacyInvalid, nil
	}
	now = now.UTC()
	if !now.Before(reviewedAt.Add(ProviderPrivacyReviewWindow)) {
		return ProviderPrivacyExpired, nil
	}
	current, err := s.privacySnapshot(ctx, queryer, workspaceID, provider, model)
	if errors.Is(err, ErrProviderPrivacyReview) {
		return ProviderPrivacyInvalid, nil
	}
	if err != nil {
		return "", err
	}
	if snapshot == "" || snapshot != current.hash {
		return ProviderPrivacyInvalid, nil
	}
	return ProviderPrivacyOwnerReviewed, nil
}

func (s *Service) ProviderPrivacyStatusTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, provider, model string) (string, error) {
	return s.providerPrivacyStatusAt(ctx, tx, workspaceID, provider, model, s.now())
}

func (s *Service) ProviderPrivacyStatus(ctx context.Context, workspaceID identity.WorkspaceID, provider, model string) (string, error) {
	return s.providerPrivacyStatusAt(ctx, s.db, workspaceID, provider, model, s.now())
}

// RequireProviderPrivacyTx verifies a current owner review inside the caller's
// transaction. It never returns review evidence or credentials.
func (s *Service) RequireProviderPrivacyTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, provider, model string) error {
	status, err := s.providerPrivacyStatusAt(ctx, tx, workspaceID, provider, model, s.now())
	if err != nil {
		return err
	}
	if status != ProviderPrivacyOwnerReviewed {
		return ErrProviderPrivacyReview
	}
	return nil
}

// AuthorizeProviderDispatchTx is the atomic outbound dispatch boundary. It
// verifies the owner review, locks the review row so a concurrent invalidation
// serializes with dispatch, and returns the decrypted provider configuration
// only after the gate passes.
func (s *Service) AuthorizeProviderDispatchTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, provider, model, reasoning string, now time.Time) (Runtime, error) {
	policy, err := s.PolicyForTx(ctx, tx, workspaceID)
	if err != nil {
		return Runtime{}, err
	}
	if !policy.AllowsFor(provider, model, reasoning) {
		return Runtime{}, ErrModelUnavailable
	}
	status, err := s.providerPrivacyStatusAt(ctx, tx, workspaceID, provider, model, now)
	if err != nil {
		return Runtime{}, err
	}
	if status != ProviderPrivacyOwnerReviewed {
		return Runtime{}, ErrProviderPrivacyReview
	}
	current, err := s.privacySnapshot(ctx, tx, workspaceID, provider, model)
	if err != nil {
		if errors.Is(err, ErrProviderPrivacyReview) {
			return Runtime{}, ErrProviderPrivacyReview
		}
		return Runtime{}, err
	}
	result, err := s.exec(ctx, tx, `
		UPDATE ai_provider_privacy_reviews SET last_dispatch_at = ?
		WHERE workspace_id = ? AND provider = ? AND model = ? AND snapshot = ?
	`, stamp(now), workspaceID, provider, model, current.hash)
	if err != nil {
		return Runtime{}, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return Runtime{}, err
	}
	if affected != 1 {
		return Runtime{}, ErrProviderPrivacyReview
	}
	return s.runtimeForPolicyTx(ctx, tx, workspaceID, policy, provider, model, reasoning)
}

// CheckProviderPrivacy verifies a previously loaded runtime still matches a
// current owner-reviewed provider configuration.
func (s *Service) CheckProviderPrivacy(ctx context.Context, workspaceID identity.WorkspaceID, runtime Runtime) error {
	if !runtime.TraitsKnown {
		return ErrProviderPrivacyReview
	}
	status, err := s.ProviderPrivacyStatus(ctx, workspaceID, runtime.Provider, runtime.Model)
	if err != nil {
		return err
	}
	if status != ProviderPrivacyOwnerReviewed {
		return ErrProviderPrivacyReview
	}
	policy, err := s.PolicyFor(ctx, workspaceID)
	if err != nil {
		return err
	}
	option, ok := policy.ModelOptionFor(runtime.Provider, runtime.Model)
	if !ok || option.Tools != runtime.Tools || option.Vision != runtime.Vision || option.Streaming != runtime.Streaming || option.StructuredOutput != runtime.StructuredOutput {
		return ErrProviderPrivacyReview
	}
	cfg, found, err := s.providerConfig(ctx, s.db, workspaceID, runtime.Provider)
	if err != nil {
		return err
	}
	if found {
		if cfg.APIKey != runtime.APIKey || cfg.BaseURL != runtime.BaseURL || cfg.Endpoint != runtime.Endpoint || cfg.Region != runtime.Region || cfg.Deployment != runtime.Deployment || cfg.AccessKeyID != runtime.AccessKeyID || cfg.SecretAccessKey != runtime.SecretAccessKey {
			return ErrProviderPrivacyReview
		}
		return nil
	}
	row, foundRow, err := s.loadFrom(ctx, s.db, workspaceID)
	if err != nil {
		return err
	}
	if !foundRow {
		return ErrProviderPrivacyReview
	}
	key, err := s.secrets.Open(row.keyVersion, row.ciphertext)
	if err != nil || runtime.APIKey != key {
		return ErrProviderPrivacyReview
	}
	return nil
}

// SaveProviderPrivacy records an owner review for the exact active connection
// or workspace credential, model and enabled features.
func (s *Service) SaveProviderPrivacy(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input ProviderPrivacyInput) error {
	return retrySerializable(ctx, func() error {
		return s.saveProviderPrivacy(ctx, actor, workspaceID, input)
	})
}

func (s *Service) saveProviderPrivacy(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID, input ProviderPrivacyInput) error {
	input.Provider = strings.TrimSpace(input.Provider)
	input.Model = strings.TrimSpace(input.Model)
	input.Account = strings.TrimSpace(input.Account)
	input.EvidenceReference = strings.TrimSpace(input.EvidenceReference)
	input.Exceptions = strings.TrimSpace(input.Exceptions)
	if !validProvider(input.Provider) || !validModel(input.Model, true) || !privacyAccountValid(input.Account) ||
		!privacyReferenceValid(input.EvidenceReference, false) || !privacyReferenceValid(input.Exceptions, true) ||
		!input.RetainedContentExcluded || !input.TrainingProhibited {
		return ErrInvalidInput
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := s.authorizeOwnerTx(ctx, tx, actor, workspaceID); err != nil {
		return err
	}
	snapshot, err := s.privacySnapshot(ctx, tx, workspaceID, input.Provider, input.Model)
	if err != nil {
		if errors.Is(err, ErrProviderPrivacyReview) {
			return &InvalidError{Fields: map[string]string{"model": "Choose an enabled model with a readable provider configuration."}}
		}
		return err
	}
	if input.ConnectionID != snapshot.connectionID {
		return &InvalidError{Fields: map[string]string{"connectionId": "Review the actual active provider connection and model."}}
	}
	now := s.now().UTC()
	if _, err := s.exec(ctx, tx, `
		INSERT INTO ai_provider_privacy_reviews (
			workspace_id, provider, model, connection_id, endpoint, region, features,
			evidence_reference, account, exceptions, reviewer_user_id, reviewed_at, snapshot, last_dispatch_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '')
		ON CONFLICT (workspace_id, provider, model) DO UPDATE SET
			connection_id = excluded.connection_id, endpoint = excluded.endpoint, region = excluded.region,
			features = excluded.features, evidence_reference = excluded.evidence_reference,
			account = excluded.account, exceptions = excluded.exceptions,
			reviewer_user_id = excluded.reviewer_user_id, reviewed_at = excluded.reviewed_at,
			snapshot = excluded.snapshot, last_dispatch_at = ''
	`, workspaceID, input.Provider, input.Model, snapshot.connectionID, snapshot.endpoint, snapshot.region, snapshot.features,
		input.EvidenceReference, input.Account, input.Exceptions, actor.UserID, stamp(now), snapshot.hash); err != nil {
		return err
	}
	if err := s.auth.RecordAuditInTx(ctx, tx, identity.AuditEvent{
		EventType: "workspace_ai.provider_privacy_reviewed", ActorUserID: actor.UserID, AuthMethod: actor.AuthMethod,
		WorkspaceID: workspaceID, TargetType: "workspace", TargetKey: int64(workspaceID),
		Action: "workspace_ai.provider_privacy.review", Outcome: "success",
		Metadata: metadata(map[string]any{
			"provider": input.Provider, "model": input.Model, "connectionId": snapshot.connectionID,
			"reviewedAt": stamp(now), "expiresAt": stamp(now.Add(ProviderPrivacyReviewWindow)),
		}),
		CreatedAt: now,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

// ListProviderPrivacy returns owner-only review records with current status.
func (s *Service) ListProviderPrivacy(ctx context.Context, actor identity.Principal, workspaceID identity.WorkspaceID) ([]ProviderPrivacyReview, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err := s.authorizeOwnerTx(ctx, tx, actor, workspaceID); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, s.bind(`
		SELECT r.provider, r.model, r.connection_id, r.endpoint, r.region, r.features,
			r.evidence_reference, r.account, r.exceptions, r.reviewer_user_id,
			COALESCE(u.email, ''), COALESCE(u.display_name, ''), r.reviewed_at
		FROM ai_provider_privacy_reviews r
		LEFT JOIN users u ON u.id = r.reviewer_user_id
		WHERE r.workspace_id = ? ORDER BY r.provider, r.model
	`), workspaceID)
	if err != nil {
		return nil, err
	}
	result := make([]ProviderPrivacyReview, 0)
	for rows.Next() {
		var item ProviderPrivacyReview
		var reviewed string
		if err := rows.Scan(&item.Provider, &item.Model, &item.ConnectionID, &item.Endpoint, &item.Region,
			&item.Features, &item.EvidenceReference, &item.Account, &item.Exceptions, &item.ReviewerUserID,
			&item.ReviewerEmail, &item.ReviewerDisplayName, &reviewed); err != nil {
			rows.Close()
			return nil, err
		}
		item.ReviewedAt, err = time.Parse(time.RFC3339Nano, reviewed)
		if err != nil {
			rows.Close()
			return nil, err
		}
		item.ExpiresAt = item.ReviewedAt.Add(ProviderPrivacyReviewWindow)
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	for i := range result {
		result[i].Status, err = s.providerPrivacyStatusAt(ctx, tx, workspaceID, result[i].Provider, result[i].Model, s.now())
		if err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Service) invalidateProviderPrivacyTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, provider, model string) error {
	query := `UPDATE ai_provider_privacy_reviews SET snapshot = '' WHERE workspace_id = ?`
	args := []any{workspaceID}
	if provider != "" {
		query += ` AND provider = ?`
		args = append(args, provider)
	}
	if model != "" {
		query += ` AND model = ?`
		args = append(args, model)
	}
	_, err := s.exec(ctx, tx, query, args...)
	return err
}

func (s *Service) invalidateWorkspaceProviderPrivacyTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID) error {
	return s.invalidateProviderPrivacyTx(ctx, tx, workspaceID, "", "")
}

func (s *Service) reconcileProviderPrivacyTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, provider, model string, now time.Time) ([]int64, error) {
	if s.effects == nil {
		return nil, nil
	}
	return s.effects.ReconcileProviderPrivacyTx(ctx, tx, workspaceID, provider, model, now)
}

// InvalidateProviderPrivacy aborts matching active runs after a provider or
// review change commits. It is used by provider and catalog services through
// composition hooks.
func (s *Service) InvalidateProviderPrivacyTx(ctx context.Context, tx *sql.Tx, workspaceID identity.WorkspaceID, provider, model string, now time.Time) ([]int64, error) {
	if err := s.invalidateProviderPrivacyTx(ctx, tx, workspaceID, provider, model); err != nil {
		return nil, err
	}
	if s.effects == nil {
		return nil, nil
	}
	return s.effects.ReconcileProviderPrivacyTx(ctx, tx, workspaceID, provider, model, now)
}

// InvalidateProviderPrivacyForConnection adapts the workspace AI invalidation
// hook for the provider connection service.
func (s *Service) InvalidateProviderPrivacyForConnection(ctx context.Context, tx *sql.Tx, workspaceID int64, provider, model string, now time.Time) ([]int64, error) {
	return s.InvalidateProviderPrivacyTx(ctx, tx, identity.WorkspaceID(workspaceID), provider, model, now)
}

// CancelProviderPrivacyRuns cancels remote worker dispatch after commit.
func (s *Service) CancelProviderPrivacyRuns(ctx context.Context, workspaceID int64, runIDs []int64) {
	if s.effects != nil && len(runIDs) > 0 {
		s.effects.CancelRuns(ctx, identity.WorkspaceID(workspaceID), runIDs)
	}
}
