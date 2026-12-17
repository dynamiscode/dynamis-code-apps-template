package aicatalog

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"testing"

	"example.com/dynamis-code/apps-template/internal/platform/config"
	"example.com/dynamis-code/apps-template/internal/platform/database"
)

func newCatalogTestDB(t *testing.T) *sql.DB {
	t.Helper()
	ctx := context.Background()
	cfg, err := config.LoadSharedFrom(func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.Database.SQLitePath = ":memory:"
	cfg.Database.MaxOpenConns, cfg.Database.MaxIdleConns = 1, 1
	db, err := database.Open(ctx, cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := database.Migrate(ctx, db, config.SQLite); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestSyncNormalizesSourcesAndServesSearchableSnapshot(t *testing.T) {
	db := newCatalogTestDB(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/models":
			_, _ = w.Write([]byte(`{"openai":{"name":"OpenAI","models":{"gpt-test":{"id":"gpt-test","name":"GPT Test","reasoning":true,"reasoning_options":[{"type":"effort","values":["low","high"]}],"tool_call":true,"structured_output":true,"modalities":{"input":["text","image"],"output":["text"]},"limit":{"context":100000,"output":8192},"cost":{"input":2,"output":10,"cache_read":0.2,"cache_write":2.5}}}}}`))
		case "/openrouter":
			_, _ = w.Write([]byte(`{"data":[{"id":"anthropic/claude-test","name":"Anthropic: Claude Test","context_length":200000,"pricing":{"prompt":"0.000002","completion":"0.00001","input_cache_read":"0.0000002","input_cache_write":"0.0000025"},"architecture":{"input_modalities":["text","image"],"output_modalities":["text"],"modality":"text+image->text"},"supported_parameters":["tools","tool_choice","reasoning","structured_outputs"],"top_provider":{"context_length":200000,"max_completion_tokens":64000}}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	service := New(db, config.SQLite, Options{ModelsDevURL: server.URL + "/models", OpenRouterURL: server.URL + "/openrouter", Client: server.Client()})
	result, err := service.Sync(context.Background(), "test")
	if err != nil {
		t.Fatal(err)
	}
	if result.ModelCount != 2 {
		t.Fatalf("model count = %d, want 2", result.ModelCount)
	}
	models, err := service.List(context.Background(), Query{Provider: "openai", Tools: true, Vision: true, Reasoning: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(models.Models) != 1 || models.Models[0].Model != "gpt-test" || models.Models[0].InputPriceMicrosPerMillion != 2_000_000 || models.Models[0].MaxOutputTokens != 8192 {
		t.Fatalf("unexpected normalized model: %+v", models.Models)
	}
	if len(models.Models[0].ReasoningLevels) != 2 || models.Models[0].ReasoningLevels[0] != "low" || models.Models[0].ReasoningLevels[1] != "high" {
		t.Fatalf("reasoning levels = %+v", models.Models[0].ReasoningLevels)
	}
	search, err := service.List(context.Background(), Query{Q: "claude"})
	if err != nil {
		t.Fatal(err)
	}
	if search.Total != 1 || search.Models[0].Provider != "openrouter" {
		t.Fatalf("search result = %+v", search)
	}
	status, err := service.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if status.CurrentSnapshotID == nil || status.Status != StatusReady {
		t.Fatalf("status = %+v", status)
	}
}

func TestListClampsOversizedLimit(t *testing.T) {
	db := newCatalogTestDB(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"openai":{"models":{"gpt-test":{"id":"gpt-test","limit":{"context":1000},"cost":{"input":1,"output":1}}}}}`))
	}))
	defer server.Close()
	service := New(db, config.SQLite, Options{ModelsDevURL: server.URL + "/models", Client: server.Client()})
	if _, err := service.Sync(context.Background(), "test"); err != nil {
		t.Fatal(err)
	}
	for _, limit := range []int{1 << 30, -1, 0} {
		result, err := service.List(context.Background(), Query{Limit: limit})
		if err != nil {
			t.Fatalf("limit %d: %v", limit, err)
		}
		if len(result.Models) > maxListLimit {
			t.Fatalf("limit %d returned %d models, want at most %d", limit, len(result.Models), maxListLimit)
		}
	}
}

func TestFailedSyncKeepsPreviousSnapshot(t *testing.T) {
	db := newCatalogTestDB(t)
	ok := true
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if !ok {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		switch r.URL.Path {
		case "/models":
			_, _ = w.Write([]byte(`{"openai":{"models":{"gpt-test":{"id":"gpt-test","name":"GPT Test","limit":{"context":1000},"cost":{"input":1,"output":1}}}}}`))
		default:
			_, _ = w.Write([]byte(`{"data":[]}`))
		}
	}))
	defer server.Close()
	service := New(db, config.SQLite, Options{ModelsDevURL: server.URL + "/models", OpenRouterURL: server.URL + "/openrouter", Client: server.Client()})
	first, err := service.Sync(context.Background(), "test")
	if err != nil {
		t.Fatal(err)
	}
	ok = false
	if _, err := service.Sync(context.Background(), "test"); err == nil {
		t.Fatal("expected sync failure")
	}
	models, err := service.List(context.Background(), Query{})
	if err != nil {
		t.Fatal(err)
	}
	if models.SnapshotID != first.SnapshotID || len(models.Models) != 1 {
		t.Fatalf("last good snapshot was not retained: %+v", models)
	}
	status, err := service.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if status.LastError == "" || status.Status != StatusStale {
		t.Fatalf("failure status = %+v", status)
	}
}
