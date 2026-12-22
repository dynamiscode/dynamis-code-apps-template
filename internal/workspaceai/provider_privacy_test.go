package workspaceai

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"example.com/dynamis-code/apps-template/internal/aiproviders"
	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/platform/config"
)

type privacyFixture struct {
	fixture
	now time.Time
}

type privacyRoundTripper func(*http.Request) (*http.Response, error)

func (f privacyRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func newPrivacyFixture(t *testing.T) *privacyFixture {
	t.Helper()
	f := newSQLiteFixture(t, true)
	pf := &privacyFixture{fixture: f, now: time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)}
	pf.service.now = func() time.Time { return pf.now }
	stamp := pf.now.Format(time.RFC3339Nano)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pf.db.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO workspace_ai_settings (workspace_id, provider, model, encrypted_api_key, secret_key_version,
		workspace_monthly_budget_cents, user_monthly_budget_cents, user_requests_per_minute, workspace_requests_per_minute,
		max_output_tokens, enabled, revision, created_at, updated_at)
		VALUES (?, 'openai', 'model-openai', '', 0, 5000, 1000, 20, 100, 4096, 1, 1, ?, ?)`, f.boot.WorkspaceID, stamp, stamp)
	exec(`INSERT INTO ai_catalog_snapshots (id, version, fetched_at, created_at) VALUES (1, 'privacy-test', ?, ?)`, stamp, stamp)
	exec(`INSERT INTO ai_catalog_state (id, current_snapshot_id, updated_at) VALUES (1, 1, ?)`, stamp)
	for _, definition := range aiproviders.Definitions() {
		provider := definition.Provider
		cfg := aiproviders.Config{APIKey: "fake-key"}
		switch provider {
		case aiproviders.ProviderAzureOpenAI:
			cfg.Endpoint = "https://azure.example"
			cfg.Deployment = "deployment"
		case aiproviders.ProviderBedrock:
			cfg.Region = "us-east-1"
			cfg.AccessKeyID = "access"
			cfg.SecretAccessKey = "secret"
		case aiproviders.ProviderOpenAICompatible:
			cfg.BaseURL = "https://custom.example/v1"
			cfg.Region = "eu-west"
		}
		encoded, err := json.Marshal(cfg)
		if err != nil {
			t.Fatal(err)
		}
		sealedConfig, version, err := f.service.secrets.Seal(string(encoded))
		if err != nil {
			t.Fatal(err)
		}
		exec(`INSERT INTO ai_provider_connections (workspace_id, provider, name, config_encrypted, secret_key_version, status, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, 'valid', ?, ?)`, f.boot.WorkspaceID, provider, provider, sealedConfig, version, stamp, stamp)
		model := "model-" + provider
		exec(`INSERT INTO ai_catalog_models (snapshot_id, provider, model, tools, vision, streaming, structured_output, reasoning_levels, checked_at)
			VALUES (1, ?, ?, 1, 0, 1, 0, '["low","high"]', ?)`, provider, model, stamp)
		exec(`INSERT INTO ai_workspace_models (workspace_id, provider, model, enabled, is_default, created_at, updated_at)
			VALUES (?, ?, ?, 1, ?, ?, ?)`, f.boot.WorkspaceID, provider, model, provider == "openai", stamp, stamp)
	}
	return pf
}

func privacyInput(provider string, connectionID int64) ProviderPrivacyInput {
	return ProviderPrivacyInput{
		Provider: provider, Model: "model-" + provider, ConnectionID: connectionID,
		Account: "account-" + provider, EvidenceReference: "https://example.com/evidence/" + provider,
		RetainedContentExcluded: true, TrainingProhibited: true,
	}
}

func connectionIDFor(t *testing.T, f *privacyFixture, provider string) int64 {
	t.Helper()
	var id int64
	if err := f.db.QueryRow(`SELECT id FROM ai_provider_connections WHERE workspace_id = ? AND provider = ? ORDER BY id LIMIT 1`, f.boot.WorkspaceID, provider).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestProviderPrivacyAllSupportedProvidersAndCustomEndpoints(t *testing.T) {
	ctx := context.Background()
	f := newPrivacyFixture(t)
	for _, definition := range aiproviders.Definitions() {
		provider := definition.Provider
		connectionID := connectionIDFor(t, f, provider)
		status, err := f.service.ProviderPrivacyStatus(ctx, f.boot.WorkspaceID, provider, "model-"+provider)
		if err != nil || status != ProviderPrivacyUnreviewed {
			t.Fatalf("%s unreviewed status = %q, %v", provider, status, err)
		}
		if err := f.service.SaveProviderPrivacy(ctx, f.owner, f.boot.WorkspaceID, privacyInput(provider, connectionID)); err != nil {
			t.Fatalf("%s save review: %v", provider, err)
		}
		status, err = f.service.ProviderPrivacyStatus(ctx, f.boot.WorkspaceID, provider, "model-"+provider)
		if err != nil || status != ProviderPrivacyOwnerReviewed {
			t.Fatalf("%s reviewed status = %q, %v", provider, status, err)
		}
		tx, err := f.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
		if err != nil {
			t.Fatal(err)
		}
		runtime, err := f.service.AuthorizeProviderDispatchTx(ctx, tx, f.boot.WorkspaceID, provider, "model-"+provider, "low", f.now)
		if err != nil {
			tx.Rollback()
			t.Fatalf("%s dispatch gate: %v", provider, err)
		}
		if runtime.Provider != provider || runtime.Model != "model-"+provider || runtime.APIKey == "" || !runtime.TraitsKnown {
			tx.Rollback()
			t.Fatalf("%s runtime = %+v", provider, runtime)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	member := insertMemberPrincipal(t, f.fixture, "privacy-member@example.com", identity.Member)
	if _, err := f.service.ListProviderPrivacy(ctx, member, f.boot.WorkspaceID); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("member list privacy error = %v", err)
	}
	if err := f.service.SaveProviderPrivacy(ctx, member, f.boot.WorkspaceID, privacyInput("openai", connectionIDFor(t, f, "openai"))); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("member save privacy error = %v", err)
	}
	reviews, err := f.service.ListProviderPrivacy(ctx, f.owner, f.boot.WorkspaceID)
	if err != nil || len(reviews) != len(aiproviders.Definitions()) {
		t.Fatalf("owner reviews = %d, %v", len(reviews), err)
	}
	encoded, err := json.Marshal(reviews)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"fake-key", "secretAccessKey", "SecretAccessKey"} {
		if strings.Contains(string(encoded), secret) {
			t.Fatalf("privacy reviews leaked credential %q: %s", secret, encoded)
		}
	}
}

func TestProviderPrivacyExpiryBoundaryAndInvalidation(t *testing.T) {
	ctx := context.Background()
	f := newPrivacyFixture(t)
	connectionID := connectionIDFor(t, f, "openai")
	if err := f.service.SaveProviderPrivacy(ctx, f.owner, f.boot.WorkspaceID, privacyInput("openai", connectionID)); err != nil {
		t.Fatal(err)
	}
	f.now = f.now.Add(ProviderPrivacyReviewWindow - time.Nanosecond)
	if status, err := f.service.ProviderPrivacyStatus(ctx, f.boot.WorkspaceID, "openai", "model-openai"); err != nil || status != ProviderPrivacyOwnerReviewed {
		t.Fatalf("before expiry status = %q, %v", status, err)
	}
	f.now = f.now.Add(time.Nanosecond)
	if status, err := f.service.ProviderPrivacyStatus(ctx, f.boot.WorkspaceID, "openai", "model-openai"); err != nil || status != ProviderPrivacyExpired {
		t.Fatalf("at expiry status = %q, %v", status, err)
	}
	tx, err := f.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.AuthorizeProviderDispatchTx(ctx, tx, f.boot.WorkspaceID, "openai", "model-openai", "low", f.now); !errors.Is(err, ErrProviderPrivacyReview) {
		t.Fatalf("expired dispatch error = %v", err)
	}
	tx.Rollback()
	// Restore time and re-review, then change connection configuration through the
	// provider service's serialized invalidation hook.
	f.now = f.now.Add(-ProviderPrivacyReviewWindow - time.Hour)
	if err := f.service.SaveProviderPrivacy(ctx, f.owner, f.boot.WorkspaceID, privacyInput("openai", connectionID)); err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: privacyRoundTripper(func(request *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK, Header: http.Header{"Content-Type": []string{"application/json"}},
			Body: io.NopCloser(strings.NewReader(`{"data":[{"id":"model-openai"}]}`)), Request: request,
		}, nil
	})}
	providers := aiproviders.New(f.db, config.SQLite, f.service.secrets, client, func() time.Time { return f.now })
	providers.SetPrivacyEffects(f.service.InvalidateProviderPrivacyForConnection, f.service.CancelProviderPrivacyRuns)
	_, err = providers.Save(ctx, int64(f.boot.WorkspaceID), aiproviders.SaveInput{
		ID: connectionID, Provider: "openai", Name: "openai", APIKey: "rotated-key",
	})
	if err != nil {
		t.Fatalf("update connection: %v", err)
	}
	if status, err := f.service.ProviderPrivacyStatus(ctx, f.boot.WorkspaceID, "openai", "model-openai"); err != nil || status != ProviderPrivacyInvalid {
		t.Fatalf("connection change status = %q, %v", status, err)
	}
	// Re-review, then change model features through the workspace service.
	if err := f.service.SaveProviderPrivacy(ctx, f.owner, f.boot.WorkspaceID, ProviderPrivacyInput{
		Provider: "openai", Model: "model-openai", ConnectionID: connectionID,
		Account: "account-openai", EvidenceReference: "https://example.com/evidence/openai",
		RetainedContentExcluded: true, TrainingProhibited: true,
	}); err != nil {
		t.Fatalf("rereview: %#v", err)
	}
	if err := f.service.SetWorkspaceModelEnabled(ctx, f.owner, f.boot.WorkspaceID, "openai", "model-openai", false); err != nil {
		t.Fatal(err)
	}
	if status, err := f.service.ProviderPrivacyStatus(ctx, f.boot.WorkspaceID, "openai", "model-openai"); err != nil || status != ProviderPrivacyInvalid {
		t.Fatalf("disabled model status = %q, %v", status, err)
	}
	// Re-enable and re-review; changing only the budget preserves the review.
	if err := f.service.SetWorkspaceModelEnabled(ctx, f.owner, f.boot.WorkspaceID, "openai", "model-openai", true); err != nil {
		t.Fatal(err)
	}
	if err := f.service.SaveProviderPrivacy(ctx, f.owner, f.boot.WorkspaceID, ProviderPrivacyInput{
		Provider: "openai", Model: "model-openai", ConnectionID: connectionID,
		Account: "account-openai", EvidenceReference: "https://example.com/evidence/openai",
		RetainedContentExcluded: true, TrainingProhibited: true,
	}); err != nil {
		t.Fatal(err)
	}
	current, err := f.service.Get(ctx, f.owner, f.boot.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, SaveInput{
		Revision: current.Revision, Provider: current.Provider, Model: current.Model,
		WorkspaceMonthlyBudgetCents: 6000, UserMonthlyBudgetCents: 1000, APIKey: "",
	}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if status, err := f.service.ProviderPrivacyStatus(ctx, f.boot.WorkspaceID, "openai", "model-openai"); err != nil || status != ProviderPrivacyOwnerReviewed {
		t.Fatalf("budget change status = %q, %v", status, err)
	}
	// Credential rotation invalidates the review.
	current, _ = f.service.Get(ctx, f.owner, f.boot.WorkspaceID)
	if _, err := f.service.Save(ctx, f.owner, f.boot.WorkspaceID, SaveInput{
		Revision: current.Revision, Provider: current.Provider, Model: current.Model,
		WorkspaceMonthlyBudgetCents: current.WorkspaceMonthlyBudgetCents, UserMonthlyBudgetCents: current.UserMonthlyBudgetCents,
		APIKey: "placement-key",
	}, identity.AuditContext{}); err != nil {
		t.Fatal(err)
	}
	if status, err := f.service.ProviderPrivacyStatus(ctx, f.boot.WorkspaceID, "openai", "model-openai"); err != nil || status != ProviderPrivacyInvalid {
		t.Fatalf("credential change status = %q, %v", status, err)
	}
}

func TestProviderPrivacyRejectsInvalidInputs(t *testing.T) {
	ctx := context.Background()
	f := newPrivacyFixture(t)
	connectionID := connectionIDFor(t, f, "openai")
	bad := []ProviderPrivacyInput{
		{Provider: "openai", Model: "model-openai", ConnectionID: connectionID, Account: "account", EvidenceReference: "http://example.com/evidence", RetainedContentExcluded: true, TrainingProhibited: true},
		{Provider: "openai", Model: "model-openai", ConnectionID: connectionID, Account: "account", EvidenceReference: "https://example.com/evidence?token=secret", RetainedContentExcluded: true, TrainingProhibited: true},
		{Provider: "openai", Model: "model-openai", ConnectionID: connectionID, Account: "account", EvidenceReference: "https://example.com/evidence", RetainedContentExcluded: false, TrainingProhibited: true},
		{Provider: "openai", Model: "model-openai", ConnectionID: connectionID + 100, Account: "account", EvidenceReference: "https://example.com/evidence", RetainedContentExcluded: true, TrainingProhibited: true},
		{Provider: "unknown", Model: "model-openai", ConnectionID: connectionID, Account: "account", EvidenceReference: "https://example.com/evidence", RetainedContentExcluded: true, TrainingProhibited: true},
	}
	for i, input := range bad {
		if err := f.service.SaveProviderPrivacy(ctx, f.owner, f.boot.WorkspaceID, input); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("invalid input %d error = %v", i, err)
		}
	}
}
